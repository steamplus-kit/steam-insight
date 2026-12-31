// Package state 持有客户端的响应式状态与后台资源。
//
// 口径：拿不到就是 nil（界面显示「未知」），绝不补 0、绝不编造；
// 没有数据就显示错误或空态，不返回 mock。
package state

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"github.com/steamplus-kit/steam-insight/internal/analytics"
	"github.com/steamplus-kit/steam-insight/internal/friends"
	"github.com/steamplus-kit/steam-insight/internal/session"
	"github.com/steamplus-kit/steam-insight/internal/steam"
	"github.com/steamplus-kit/steam-insight/internal/steamapi"
)

// Settings 是用户可改的设置（整体存在应用存储里）。
type Settings struct {
	// SteamRoot 是手动指定的 Steam 根目录；空 = 自动探测。
	SteamRoot string `json:"steamRoot"`
	// AccountID64 是选中的账号（64 位 Steam ID）；空 = 本机最近使用的账号。
	AccountID64 string `json:"accountId64"`
	// Theme 是皮肤 ID（dark / light / blue / system）。
	Theme string `json:"theme"`
	// PollSeconds 是会话检测间隔（秒）。
	PollSeconds int `json:"pollSeconds"`
	// MinSessionMinutes 是要记录的最短会话（分钟）。
	MinSessionMinutes int `json:"minSessionMinutes"`
	// UseCloud 是是否调用 Steam Web API 取云端时长。
	UseCloud bool `json:"useCloud"`

	// ── 好友监控 ──
	// FriendMonitor 是是否监控好友动态。
	FriendMonitor bool `json:"friendMonitor"`
	// FriendPollSeconds 是好友轮询的基础间隔（秒）。
	FriendPollSeconds int `json:"friendPollSeconds"`
	// PushEnabled 是是否推送系统通知（总开关）。
	PushEnabled bool `json:"pushEnabled"`
	// PushOnline 是是否推送上线动态。
	PushOnline bool `json:"pushOnline"`
	// PushOffline 是是否推送下线动态。
	PushOffline bool `json:"pushOffline"`
	// PushGame 是是否推送开始/结束游戏动态。
	PushGame bool `json:"pushGame"`
	// QuietStartHour 是免打扰起始整点（0..23）。
	QuietStartHour int `json:"quietStartHour"`
	// QuietEndHour 是免打扰结束整点（0..23）；与起始相同 = 关闭。
	QuietEndHour int `json:"quietEndHour"`
}

// DefaultSettings 返回默认设置。
func DefaultSettings() Settings {
	return Settings{
		Theme:             "dark",
		PollSeconds:       5,
		MinSessionMinutes: 1,
		UseCloud:          true,
		FriendMonitor:     false,
		FriendPollSeconds: 60,
		PushEnabled:       true,
		PushOnline:        true,
		PushOffline:       true,
		PushGame:          true,
		QuietStartHour:    -1,
		QuietEndHour:      -1,
	}
}

// SecretAPIKey 是 API Key 在系统钥匙串里的账号名。
const SecretAPIKey = "steam-web-api-key"

// cloudSource 是云端资源的来源（必须是可比较的值）。
type cloudSource struct {
	SteamID string
	Key     string
}

// State 是整个应用的响应式状态（全部挂在 root scope 上）。
type State struct {
	Cx *core.Scope

	// Settings 是持久化的设置。
	Settings *core.Persisted[Settings]
	// Tab 是当前选中的顶级 Tab。
	Tab *core.Signal[int]
	// RefreshTick 在数据变化时递增，供派生资源当作 source 键。
	RefreshTick *core.Signal[uint64]
	// Current 是当前正在运行的游戏（appid → 进程路径）。
	//
	// 用 Resource 而不是 Signal：map 不可比较，装不进 Signal。
	Current *core.Resource[map[uint32]string]
	// CurrentTick 在「正在玩的游戏」变化时递增（Resource 的 source 键）。
	CurrentTick *core.Signal[uint64]
	// APIKey 是 Steam Web API Key（从系统钥匙串读出，只在本机内存里）。
	APIKey *core.Signal[string]

	// Root 是 Steam 根目录。
	Root *core.Resource[steam.Root]
	// Library 是本机 Steam 快照。
	Library *core.Resource[steam.Library]
	// Cloud 是 Steam Web API 的云端时长。
	Cloud *core.Resource[[]steamapi.OwnedGame]
	// Sessions 是本机会话日志。
	Sessions *core.Resource[[]session.Session]
	// FriendList 是被监控的账号名单。
	FriendList *core.Resource[[]friends.Friend]
	// FriendState 是每个账号的当前状态。
	FriendState *core.Resource[[]friends.Snapshot]
	// FriendEvents 是好友动态流水。
	FriendEvents *core.Resource[[]friends.Event]
	// FriendTick 在好友状态变化时递增。
	FriendTick *core.Signal[uint64]
	// LibraryTick 在本机库加载完时递增（用来触发配置快照刷新）。
	LibraryTick *core.Signal[uint64]
	// CloudTick 在云端时长加载完时递增。
	CloudTick *core.Signal[uint64]

	// store 是会话日志的落盘位置。
	store *session.Store
	// friendStore 是好友监控数据的落盘位置。
	friendStore *friends.Store
	// tracker 把「现在在跑什么」变成会话。
	tracker *session.Tracker
	// friendTracker 把好友状态变成动态。
	friendTracker *friends.Tracker

	// mu 保护跨 goroutine 读写的快照（进程扫描与 API 回退在后台 goroutine 里跑）。
	mu sync.Mutex
	// index 是安装目录索引（后台 goroutine 读）。
	index *session.InstallIndex
	// current 是当前正在运行的游戏（后台 goroutine 写，界面读）。
	current map[uint32]string
	// pollConfig 是后台 goroutine 需要的配置快照。
	pollConfig pollConfig
	// nextPoll 是每个好友下次该查的时刻（后台 goroutine 用）。
	nextPoll map[string]time.Time
	// friendCancel 停掉好友监控循环用。
	friendCancel context.CancelFunc
	// friendCfg 是好友轮询的配置快照（后台 goroutine 读）。
	friendCfg friendConfig
	// cloudNames 是云端游戏名表（appid → 名字）。
	cloudNames map[uint32]string
	// activeID 是本机最近使用的账号（后台 goroutine 读）。
	activeID string
}

// pollConfig 是后台轮询需要的配置快照。
type pollConfig struct {
	apiKey  string
	steamID string
}

// friendConfig 是好友轮询在后台 goroutine 里需要的**全部**输入。
//
// ★ 后台 goroutine 不能读 Signal / Resource（NSGo 的响应式图只属于引擎 goroutine，
//
//	dev 与 test 构建会直接 panic）。所以引擎线程把要用的东西整理成一份快照，
//	后台只读这份快照。
type friendConfig struct {
	// enabled 是是否监控好友动态。
	enabled bool
	// apiKey 是 Steam Web API Key。
	apiKey string
	// steamID 是要查询的账号。
	steamID string
	// base 是轮询的基础间隔。
	base time.Duration
	// tracked 是被监控的账号。
	tracked []friends.Friend
	// names 是云端游戏名表（appid → name）。
	names map[uint32]string
}

// New 在 root scope 上创建状态并启动资源加载。
func New(cx *core.Scope) *State {
	s := &State{
		Cx:       cx,
		Settings: core.NewPersisted(cx, "settings", DefaultSettings(), core.PersistOptions{}),
		Tab:      core.NewSignal(cx, 0),
		APIKey:   core.NewSignal(cx, ""),
	}
	s.RefreshTick = core.NewSignal(cx, uint64(0))
	s.CurrentTick = core.NewSignal(cx, uint64(0))
	s.FriendTick = core.NewSignal(cx, uint64(0))
	s.LibraryTick = core.NewSignal(cx, uint64(0))
	s.CloudTick = core.NewSignal(cx, uint64(0))

	// 钥匙串读取是异步的（要等系统），放后台。
	if v, ok, err := cx.Secrets().Get(SecretAPIKey); err == nil && ok {
		s.APIKey.Set(v)
	}

	s.store = session.NewStore(cx.DataDir())
	open, _ := s.store.LoadOpen()
	s.tracker = session.NewTracker(open, session.SourceProcess)

	s.friendStore = friends.NewStore(cx.DataDir())
	fstates, _ := s.friendStore.LoadStates()
	s.friendTracker = friends.NewTracker(fstates, nil)
	s.nextPoll = map[string]time.Time{}

	s.Root = core.NewResource(cx,
		func() (string, bool) { return strings.TrimSpace(s.Settings.Get().SteamRoot), true },
		func(ctx context.Context, override string, _ core.ResourceInfo) (steam.Root, error) {
			if override != "" {
				return steam.Root{Path: override, Source: "manual"}, nil
			}
			r, err := steam.DetectRoot()
			if err != nil {
				return steam.Root{}, err
			}
			return r, nil
		})

	s.Library = core.NewResource(cx,
		func() (string, bool) {
			root, ok := s.Root.Get()
			if !ok || s.Root.Err() != nil {
				return "", false
			}
			return root.Path, true
		},
		func(ctx context.Context, path string, _ core.ResourceInfo) (steam.Library, error) {
			lib, err := steam.LoadLibrary(path)
			if err != nil {
				return lib, err
			}
			s.setIndex(session.BuildIndex(&lib))
			s.setActiveSteamID(lib.Active.SteamID64)
			// ★ 资源取数跑在后台 goroutine 里：Signal 只能在引擎 goroutine 上写，
			//   所以用 cx.Post 绕回去（互斥量保护的状态可以在这里直接写）。
			cx.Post(func() {
				if !cx.Disposed() {
					s.LibraryTick.Update(func(n uint64) uint64 { return n + 1 })
				}
			})
			return lib, nil
		})

	s.Cloud = core.NewResource(cx,
		func() (cloudSource, bool) {
			cfg := s.Settings.Get()
			if !cfg.UseCloud {
				return cloudSource{}, false
			}
			key := s.APIKey.Get()
			if key == "" {
				return cloudSource{}, false
			}
			return cloudSource{SteamID: s.activeSteamID(), Key: key}, true
		},
		func(ctx context.Context, src cloudSource, _ core.ResourceInfo) ([]steamapi.OwnedGame, error) {
			games, err := steamapi.New(src.Key).OwnedGames(ctx, src.SteamID)
			if err != nil {
				return games, err
			}
			names := make(map[uint32]string, len(games))
			for _, g := range games {
				if g.AppID != 0 && g.Name != "" {
					names[g.AppID] = g.Name
				}
			}
			s.setCloudNames(names)
			cx.Post(func() {
				if !cx.Disposed() {
					s.CloudTick.Update(func(n uint64) uint64 { return n + 1 })
				}
			})
			return games, nil
		})

	s.Sessions = core.NewResource(cx,
		func() (uint64, bool) { return s.RefreshTick.Get(), true },
		func(ctx context.Context, _ uint64, _ core.ResourceInfo) ([]session.Session, error) {
			list, err := s.store.Load()
			if err != nil {
				return nil, err
			}
			return list, nil
		})

	s.Current = core.NewResource(cx,
		func() (uint64, bool) { return s.CurrentTick.Get(), true },
		func(ctx context.Context, _ uint64, _ core.ResourceInfo) (map[uint32]string, error) {
			return s.currentGames(), nil
		})

	s.initFriends(cx)

	// 库与云端数据到位后刷新配置快照（Watch 回调在引擎 goroutine 上跑）。
	core.Watch(cx, s.LibraryTick.Get, func(uint64) { s.syncFriendConfig() })
	core.Watch(cx, s.CloudTick.Get, func(uint64) { s.syncFriendConfig() })
	s.syncFriendConfig()

	return s
}

// apiClient 造一个带 API Key 的 Steam Web API 客户端。
func (s *State) apiClient(key string) *steamapi.Client {
	return steamapi.New(strings.TrimSpace(key))
}

// nextPollAt 返回某个好友下次该查的时刻。
func (s *State) nextPollAt(steamID string) (time.Time, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.nextPoll[steamID]
	return t, ok
}

// setNextPollAt 安排某个好友下次查询的时刻。
func (s *State) setNextPollAt(steamID string, at time.Time) {
	s.mu.Lock()
	s.nextPoll[steamID] = at
	s.mu.Unlock()
}

// setActiveSteamID 记下本机最近使用的账号（后台 goroutine 读）。
func (s *State) setActiveSteamID(id string) {
	s.mu.Lock()
	s.activeID = id
	s.mu.Unlock()
}

// getActiveSteamID 读本机最近使用的账号。
func (s *State) getActiveSteamID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.activeID
}

// setCloudNames 记下云端游戏名表（云端资源加载完后调用）。
func (s *State) setCloudNames(names map[uint32]string) {
	s.mu.Lock()
	s.cloudNames = names
	s.mu.Unlock()
}

// getCloudNames 读云端游戏名表（副本）。
func (s *State) getCloudNames() map[uint32]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[uint32]string, len(s.cloudNames))
	for k, v := range s.cloudNames {
		out[k] = v
	}
	return out
}

// withTracker 在锁里操作好友状态机。
//
// ★ 状态机同时被后台轮询 goroutine 与资源加载 goroutine 碰到 —— 必须加锁。
func (s *State) withTracker(fn func(*friends.Tracker)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(s.friendTracker)
}

// syncFriendConfig 把好友轮询需要的输入整理成一份快照。
//
// ★ **必须在引擎 goroutine 上调用**：它要读 Signal 与 Resource
//
//	（后台 goroutine 读那些会 panic）。
func (s *State) syncFriendConfig() {
	cfg := s.Settings.Get()
	key := strings.TrimSpace(s.APIKey.Get())
	steamID := strings.TrimSpace(cfg.AccountID64)
	if steamID == "" {
		steamID = s.getActiveSteamID()
	}
	base := time.Duration(cfg.FriendPollSeconds) * time.Second
	if base < 30*time.Second {
		base = 30 * time.Second
	}

	var tracked []friends.Friend
	if list, ok := s.FriendList.Get(); ok && s.FriendList.Err() == nil {
		for _, f := range list {
			if f.Tracked {
				tracked = append(tracked, f)
			}
		}
	}

	s.mu.Lock()
	s.friendCfg = friendConfig{
		enabled: cfg.FriendMonitor,
		apiKey:  key,
		steamID: steamID,
		base:    base,
		tracked: tracked,
		names:   s.getCloudNamesLocked(),
	}
	s.mu.Unlock()
}

// getCloudNamesLocked 是 getCloudNames 的加锁版本（调用方已持锁）。
func (s *State) getCloudNamesLocked() map[uint32]string {
	out := make(map[uint32]string, len(s.cloudNames))
	for k, v := range s.cloudNames {
		out[k] = v
	}
	return out
}

// getFriendConfig 读好友轮询的配置快照（副本）。
func (s *State) getFriendConfig() friendConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg := s.friendCfg
	cfg.tracked = append([]friends.Friend(nil), s.friendCfg.tracked...)
	cfg.names = s.getCloudNamesLocked()
	return cfg
}

// currentGames 返回当前正在运行的游戏（副本）。
func (s *State) currentGames() map[uint32]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[uint32]string, len(s.current))
	for k, v := range s.current {
		out[k] = v
	}
	return out
}

// activeSteamID 返回要查询的账号：用户选的优先，否则本机最近使用的。
func (s *State) activeSteamID() string {
	if id := strings.TrimSpace(s.Settings.Get().AccountID64); id != "" {
		return id
	}
	if lib, ok := s.Library.Get(); ok && s.Library.Err() == nil {
		return lib.Active.SteamID64
	}
	return ""
}

// setIndex 更新安装目录索引（后台 goroutine 读）。
func (s *State) setIndex(ix *session.InstallIndex) {
	s.mu.Lock()
	s.index = ix
	s.mu.Unlock()
}

// getIndex 读安装目录索引（后台 goroutine 用）。
func (s *State) getIndex() *session.InstallIndex {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.index
}

// setPollConfig 更新后台轮询的配置快照。
func (s *State) setPollConfig(apiKey, steamID string) {
	s.mu.Lock()
	s.pollConfig = pollConfig{apiKey: apiKey, steamID: steamID}
	s.mu.Unlock()
}

// getPollConfig 读后台轮询的配置快照。
func (s *State) getPollConfig() pollConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pollConfig
}

// SaveSettings 持久化设置。
func (s *State) SaveSettings(cfg Settings) error {
	if cfg.PollSeconds < 1 {
		cfg.PollSeconds = 1
	}
	if cfg.MinSessionMinutes < 0 {
		cfg.MinSessionMinutes = 0
	}
	if err := s.Settings.Set(cfg); err != nil {
		return err
	}
	s.setPollConfig(s.APIKey.Get(), s.activeSteamID())
	s.syncFriendConfig()
	return nil
}

// SaveAPIKey 把 API Key 写进系统钥匙串（只存本机，不入库、不上日志）。
func (s *State) SaveAPIKey(key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		if err := s.Cx.Secrets().Delete(SecretAPIKey); err != nil {
			return err
		}
		s.APIKey.Set("")
		s.setPollConfig("", s.activeSteamID())
		s.syncFriendConfig()
		return nil
	}
	if err := s.Cx.Secrets().Set(SecretAPIKey, key); err != nil {
		return err
	}
	s.APIKey.Set(key)
	s.setPollConfig(key, s.activeSteamID())
	s.syncFriendConfig()
	return nil
}

// HasAPIKey 返回是否已经配置了 API Key。
func (s *State) HasAPIKey() bool { return strings.TrimSpace(s.APIKey.Get()) != "" }

// RefreshAll 重新拉取全部资源。
func (s *State) RefreshAll() {
	s.RefreshTick.Update(func(n uint64) uint64 { return n + 1 })
	s.Root.Refetch()
	s.Library.Refetch()
	s.Cloud.Refetch()
	s.Sessions.Refetch()
	s.FriendList.Refetch()
	s.FriendEvents.Refetch()
}

// DeleteSession 删除第 i 条会话（按当前列表顺序，新的在前）。
func (s *State) DeleteSession(i int) error {
	list, ok := s.Sessions.Get()
	if !ok || s.Sessions.Err() != nil {
		return errors.New("没有可删除的会话列表")
	}
	if i < 0 || i >= len(list) {
		return errors.New("会话序号越界")
	}
	out := make([]session.Session, 0, len(list)-1)
	out = append(out, list[:i]...)
	out = append(out, list[i+1:]...)
	if err := s.store.Replace(out); err != nil {
		return err
	}
	s.RefreshTick.Update(func(n uint64) uint64 { return n + 1 })
	s.Sessions.Refetch()
	return nil
}

// ClearSessions 清空全部会话记录。
func (s *State) ClearSessions() error {
	if err := s.store.Replace(nil); err != nil {
		return err
	}
	s.RefreshTick.Update(func(n uint64) uint64 { return n + 1 })
	s.Sessions.Refetch()
	return nil
}

// Merged 合并三个来源的时长：云端官方累计、本机 Steam 客户端累计、本应用会话明细。
//
// 两边都没有的显示「未知」，绝不补 0。
func (s *State) Merged() []analytics.Merged {
	var local []session.Session
	if list, ok := s.Sessions.Get(); ok && s.Sessions.Err() == nil {
		local = list
	}
	var cloud []steamapi.OwnedGame
	if list, ok := s.Cloud.Get(); ok && s.Cloud.Err() == nil {
		cloud = list
	}
	var lib steam.Library
	if l, ok := s.Library.Get(); ok && s.Library.Err() == nil {
		lib = l
	}
	return analytics.Merge(local, cloud, lib)
}

// StartPoller 启动会话追踪。
//
// 轮询在后台 goroutine 里跑（不阻塞界面），结果通过 cx.Post 回到引擎线程。
func (s *State) StartPoller(rootCtx context.Context, cx *core.Scope) {
	var cancel context.CancelFunc
	core.Watch(cx, func() int { return s.Settings.Get().PollSeconds }, func(sec int) {
		if cancel != nil {
			cancel()
		}
		if sec < 1 {
			sec = 5
		}
		ctx, c := context.WithCancel(rootCtx)
		cancel = c
		s.setPollConfig(s.APIKey.Get(), s.activeSteamID())
		go s.pollLoop(ctx, cx, time.Duration(sec)*time.Second)
	})
}

// pollLoop 是后台轮询循环：扫进程 → 有结果就更新；没有就退到 Web API。
func (s *State) pollLoop(ctx context.Context, cx *core.Scope, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()

	apiTicker := time.NewTicker(time.Minute)
	defer apiTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			running := s.scanRunning()
			if len(running) == 0 {
				running = s.apiRunning(ctx)
			}
			cx.Post(func() {
				if !cx.Disposed() {
					s.applyRunning(running)
				}
			})
		case <-apiTicker.C:
			// 云端兜底：即使本机扫到了别的游戏，也定期校准一次「正在玩的游戏」。
			running := s.apiRunning(ctx)
			if len(running) == 0 {
				continue
			}
			cx.Post(func() {
				if !cx.Disposed() {
					s.mergeAPIRunning(running)
				}
			})
		}
	}
}

// scanRunning 用本机进程扫描找正在运行的游戏。
func (s *State) scanRunning() map[uint32]string {
	ix := s.getIndex()
	if ix == nil {
		return map[uint32]string{}
	}
	out, err := session.Detect(ix)
	if err != nil {
		return map[uint32]string{}
	}
	return out
}

// apiRunning 用 Steam Web API 的「正在玩」字段兜底。
//
// GetPlayerSummaries 的 player.gameid 是当前游戏的 appid；
// 没有在玩时是空串。账号隐私不是公开时接口会拒绝 —— 那时如实当「拿不到」。
func (s *State) apiRunning(ctx context.Context) map[uint32]string {
	cfg := s.getPollConfig()
	if cfg.apiKey == "" || cfg.steamID == "" {
		return map[uint32]string{}
	}
	players, err := steamapi.New(cfg.apiKey).PlayerSummaries(ctx, []string{cfg.steamID})
	if err != nil {
		return map[uint32]string{}
	}
	out := map[uint32]string{}
	for _, p := range players {
		if id := p.CurrentGame(); id > 0 {
			out[id] = "steam-api"
			break
		}
	}
	return out
}

// applyRunning 把「现在在跑什么」并入会话记录。
func (s *State) applyRunning(running map[uint32]string) {
	s.tracker.MinMinutes = s.Settings.Get().MinSessionMinutes
	closed := s.tracker.Observe(time.Now().UTC(), running)
	changed := false
	for _, c := range closed {
		if err := s.store.Append(c); err == nil {
			changed = true
		}
	}
	_ = s.store.SaveOpen(s.tracker.Open())

	s.mu.Lock()
	s.current = running
	s.mu.Unlock()
	s.CurrentTick.Update(func(n uint64) uint64 { return n + 1 })

	if changed {
		s.RefreshTick.Update(func(n uint64) uint64 { return n + 1 })
		s.Sessions.Refetch()
	}
}

// mergeAPIRunning 把 Web API 报告的「正在玩」并进当前状态（不覆盖本机扫描的结果）。
func (s *State) mergeAPIRunning(running map[uint32]string) {
	cur, _ := s.Current.Get()
	if len(cur) > 0 {
		return // 本机扫到了，优先信本机
	}
	s.applyRunning(running)
}
