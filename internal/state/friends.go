package state

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"github.com/steamplus-kit/steam-insight/internal/friends"
)

// 好友监控相关的状态与循环。
//
// 轮询在后台 goroutine 里跑（不阻塞界面），结果经 cx.Post 回到引擎线程。

// FriendList 是被监控的账号名单。
//
// FriendState 是每个账号的当前状态（轮询结果）。
//
// FriendEvents 是动态流水。
func (s *State) initFriends(cx *core.Scope) {
	s.FriendList = core.NewResource(cx,
		func() (uint64, bool) { return s.RefreshTick.Get(), true },
		func(ctx context.Context, _ uint64, _ core.ResourceInfo) ([]friends.Friend, error) {
			return s.friendStore.LoadFriends()
		})

	s.FriendState = core.NewResource(cx,
		func() (uint64, bool) { return s.FriendTick.Get(), true },
		func(ctx context.Context, _ uint64, _ core.ResourceInfo) ([]friends.Snapshot, error) {
			return s.friendSnapshots(), nil
		})

	s.FriendEvents = core.NewResource(cx,
		func() (uint64, bool) { return s.RefreshTick.Get(), true },
		func(ctx context.Context, _ uint64, _ core.ResourceInfo) ([]friends.Event, error) {
			return s.friendStore.LoadEvents()
		})
}

// friendSnapshots 返回每个被监控账号的当前状态。
func (s *State) friendSnapshots() []friends.Snapshot {
	var out []friends.Snapshot
	s.withTracker(func(tr *friends.Tracker) {
		states := tr.States()
		for id, st := range states {
			out = append(out, friends.Snapshot{
				SteamID64:   id,
				PersonaName: st.PersonaName,
				AvatarURL:   st.AvatarURL,
				Online:      st.Online,
				GameID:      st.Game,
				GameName:    tr.Name(st.Game),
				LastLogoff:  st.LastLogoff,
			})
		}
	})
	return out
}

// StartFriendPoller 启动好友监控循环。
//
// 每 baseInterval 醒一次，挑出「该轮该查」的账号批量查一次；
// 每个账号下次该查的时刻按智能间隔算（参考 astrbot 插件的间隔表）。
func (s *State) StartFriendPoller(rootCtx context.Context, cx *core.Scope) {
	base := time.Duration(s.Settings.Get().FriendPollSeconds) * time.Second
	if base < 30*time.Second {
		base = 30 * time.Second
	}
	ctx, cancel := context.WithCancel(rootCtx)
	s.mu.Lock()
	s.friendCancel = cancel
	s.mu.Unlock()
	go s.friendLoop(ctx, cx, base)
}

// StopFriendPoller 停掉好友监控循环。
func (s *State) StopFriendPoller() {
	s.mu.Lock()
	cancel := s.friendCancel
	s.friendCancel = nil
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// friendLoop 是好友监控的后台循环。
func (s *State) friendLoop(ctx context.Context, cx *core.Scope, base time.Duration) {
	t := time.NewTicker(base)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.pollFriends(ctx, cx, base)
		}
	}
}

// pollFriends 查一轮该查的好友，产出动态并推送。
//
// ★ 这一整个函数跑在**后台 goroutine** 里：不能读 Signal / Resource，
//
//	所以只读引擎线程整理好的快照（getFriendConfig）。
func (s *State) pollFriends(ctx context.Context, cx *core.Scope, base time.Duration) {
	cfg := s.getFriendConfig()
	if !cfg.enabled {
		return
	}
	if strings.TrimSpace(cfg.apiKey) == "" {
		return
	}
	if len(cfg.tracked) == 0 {
		return
	}

	now := time.Now().UTC()
	due := s.dueFriends(now, cfg.tracked)
	if len(due) == 0 {
		return
	}

	poller := friends.NewPoller(s.apiClient(cfg.apiKey), s.friendTracker, cfg.names)

	// ── 网络请求：不持锁 ──
	snapshots, err := poller.Query(ctx, due)
	if err != nil {
		return // 网络失败 ≠ 没有动态；不推、不改状态
	}

	// ── 状态机推演：持锁（状态机还被资源 goroutine 读）──
	var events []friends.Event
	s.withTracker(func(tr *friends.Tracker) { events = tr.Observe(now, snapshots) })

	// 每个被查的账号安排下次查询的时刻。
	s.scheduleNext(now, due, base, snapshots)

	if len(events) == 0 {
		return
	}
	_ = s.friendStore.AppendEvents(events)
	_ = s.friendStore.SaveStates(s.friendTrackerStates())

	cx.Post(func() {
		if cx.Disposed() {
			return
		}
		s.FriendTick.Update(func(n uint64) uint64 { return n + 1 })
		s.RefreshTick.Update(func(n uint64) uint64 { return n + 1 })
		s.pushFriendEvents(events)
	})
}

// friendTrackerStates 读状态机快照（加锁）。
func (s *State) friendTrackerStates() map[string]*friends.TrackerState {
	var out map[string]*friends.TrackerState
	s.withTracker(func(tr *friends.Tracker) { out = tr.States() })
	return out
}

// dueFriends 挑出这一轮该查的账号。
//
// ★ 智能间隔：每个账号按自己的状态决定多久查一次，
//
//	不是所有人一起按固定间隔打接口（那会白撞限流）。
func (s *State) dueFriends(now time.Time, list []friends.Friend) []friends.Friend {
	var due []friends.Friend
	for _, f := range list {
		if !f.Tracked {
			continue
		}
		next, ok := s.nextPollAt(f.SteamID64)
		if ok && next.After(now) {
			continue
		}
		due = append(due, f)
	}
	return due
}

// scheduleNext 给刚查过的账号安排下次查询的时刻。
//
// ★ 间隔按**这一轮观测到的状态**算（而不是去读状态机 —— 那是加锁的东西）。
func (s *State) scheduleNext(now time.Time, due []friends.Friend, base time.Duration, snapshots []friends.Snapshot) {
	byID := make(map[string]friends.Snapshot, len(snapshots))
	for _, sn := range snapshots {
		byID[sn.SteamID64] = sn
	}
	for _, f := range due {
		snap := byID[f.SteamID64]
		interval := friends.ClampInterval(friends.PollInterval(snap, now))
		if interval < base {
			interval = base
		}
		s.setNextPollAt(f.SteamID64, now.Add(interval))
	}
}

// gameNames 返回 appid → 游戏名（从云端时长表来的）。
func (s *State) gameNames() map[uint32]string {
	out := map[uint32]string{}
	if games, ok := s.Cloud.Get(); ok && s.Cloud.Err() == nil {
		for _, g := range games {
			if g.AppID != 0 && g.Name != "" {
				out[g.AppID] = g.Name
			}
		}
	}
	return out
}

// pushFriendEvents 把动态推成系统通知。
//
// ★ 免打扰时段：只跳过通知，动态照常记录（不丢数据）。
// ★ 每类动态有独立开关。
func (s *State) pushFriendEvents(events []friends.Event) {
	cfg := s.Settings.Get()
	if !cfg.PushEnabled {
		return
	}
	if inQuietHours(cfg.QuietStartHour, cfg.QuietEndHour, time.Now()) {
		return
	}
	for _, e := range events {
		if !pushEnabledFor(cfg, e.Kind) {
			continue
		}
		s.showFriendNotification(e)
	}
}

// pushEnabledFor 判断这类动态要不要推。
func pushEnabledFor(cfg Settings, kind friends.EventKind) bool {
	switch kind {
	case friends.EventOnline:
		return cfg.PushOnline
	case friends.EventOffline:
		return cfg.PushOffline
	case friends.EventGameStart, friends.EventGameStop:
		return cfg.PushGame
	default:
		return false
	}
}

// showFriendNotification 发一条系统通知。
func (s *State) showFriendNotification(e friends.Event) {
	n := core.Notification{
		// ID 里带上类型与账号：同一账号同一类动态会互相替换，不会堆一排。
		ID:    "friend:" + string(e.Kind) + ":" + e.SteamID64,
		Title: e.Label(),
		Body:  e.PersonaName,
	}
	if e.Kind == friends.EventGameStart || e.Kind == friends.EventGameStop {
		n.Body = e.GameName
	}
	_ = s.Cx.ShowNotification(n, func(shown bool) {})
}

// inQuietHours 判断当前是否在免打扰时段。
//
// ★ 跨零点：`23,8` = 23:00–次日 07:59；起止相同或非法 = 关闭。
func inQuietHours(startHour, endHour int, now time.Time) bool {
	if startHour < 0 || startHour > 23 || endHour < 0 || endHour > 23 {
		return false
	}
	if startHour == endHour {
		return false
	}
	h := now.Hour()
	if startHour < endHour {
		return h >= startHour && h < endHour
	}
	return h >= startHour || h < endHour
}

// ── 好友名单管理 ──

// AddFriend 把一个账号加入监控名单（已存在则更新备注）。
func (s *State) AddFriend(steamID64, note string) error {
	steamID64 = strings.TrimSpace(steamID64)
	if steamID64 == "" {
		return errors.New("SteamID64 不能为空")
	}
	list, err := s.friendStore.LoadFriends()
	if err != nil {
		return err
	}
	found := false
	for i := range list {
		if list[i].SteamID64 == steamID64 {
			list[i].Note = strings.TrimSpace(note)
			list[i].Tracked = true
			found = true
			break
		}
	}
	if !found {
		list = append(list, friends.Friend{
			SteamID64: steamID64,
			Note:      strings.TrimSpace(note),
			Tracked:   true,
			AddedAt:   time.Now().UTC(),
		})
	}
	friends.SortFriends(list)
	if err := s.friendStore.SaveFriends(list); err != nil {
		return err
	}
	s.RefreshTick.Update(func(n uint64) uint64 { return n + 1 })
	return nil
}

// RemoveFriend 把一个账号移出监控名单。
func (s *State) RemoveFriend(steamID64 string) error {
	list, err := s.friendStore.LoadFriends()
	if err != nil {
		return err
	}
	out := make([]friends.Friend, 0, len(list))
	for _, f := range list {
		if f.SteamID64 != steamID64 {
			out = append(out, f)
		}
	}
	if err := s.friendStore.SaveFriends(out); err != nil {
		return err
	}
	s.RefreshTick.Update(func(n uint64) uint64 { return n + 1 })
	return nil
}

// SetFriendTracked 开关某个账号的监控。
func (s *State) SetFriendTracked(steamID64 string, tracked bool) error {
	list, err := s.friendStore.LoadFriends()
	if err != nil {
		return err
	}
	for i := range list {
		if list[i].SteamID64 == steamID64 {
			list[i].Tracked = tracked
		}
	}
	if err := s.friendStore.SaveFriends(list); err != nil {
		return err
	}
	s.RefreshTick.Update(func(n uint64) uint64 { return n + 1 })
	return nil
}

// ImportSteamFriends 把 Steam 好友列表拉进来（默认不监控，由用户逐个开）。
//
// 返回新加的账号数。
func (s *State) ImportSteamFriends(ctx context.Context) (int, error) {
	key := strings.TrimSpace(s.APIKey.Get())
	if key == "" {
		return 0, errors.New("还没有配置 Steam Web API Key")
	}
	steamID := s.activeSteamID()
	if steamID == "" {
		return 0, errors.New("还没有选中 Steam 账号")
	}
	remote, err := s.apiClient(key).Friends(ctx, steamID)
	if err != nil {
		return 0, err
	}
	list, err := s.friendStore.LoadFriends()
	if err != nil {
		return 0, err
	}
	known := map[string]bool{}
	for _, f := range list {
		known[f.SteamID64] = true
	}
	added := 0
	for _, f := range remote {
		if f.SteamID64 == "" || known[f.SteamID64] {
			continue
		}
		list = append(list, friends.Friend{
			SteamID64: f.SteamID64,
			Note:      "",
			Tracked:   false,
			AddedAt:   time.Now().UTC(),
		})
		known[f.SteamID64] = true
		added++
	}
	friends.SortFriends(list)
	if err := s.friendStore.SaveFriends(list); err != nil {
		return 0, err
	}
	s.RefreshTick.Update(func(n uint64) uint64 { return n + 1 })
	return added, nil
}
