package friends

import (
	"time"
)

// 默认确认窗。
const (
	// DefaultQuitWindow 是「假退出」的确认窗：同一局游戏在这个窗内又出现，
	// 视为没退出过，不推结束事件。
	DefaultQuitWindow = 180 * time.Second
	// DefaultOfflineWindow 是下线的确认窗：窗内重新上线不算下线。
	DefaultOfflineWindow = 180 * time.Second
)

// TrackerState 是一个被监控账号的状态机。
type TrackerState struct {
	// Known 表示已经见过这个账号（第一次见到只建基线，不发事件）。
	Known bool `json:"known"`
	// Online 是上一次观测时是否在线。
	Online bool `json:"online"`
	// Game 是上一次观测到的游戏 appid。
	Game uint32 `json:"game"`
	// InGame 表示上一次观测时是否在游戏里。
	InGame bool `json:"inGame"`
	// GameSince 是当前这一局开始的时刻。
	GameSince time.Time `json:"gameSince,omitempty"`
	// OnlineSince 是这次上线的时刻。
	OnlineSince time.Time `json:"onlineSince,omitempty"`
	// PersonaName 是最近见到的昵称。
	PersonaName string `json:"personaName,omitempty"`
	// AvatarURL 是最近见到的头像。
	AvatarURL string `json:"avatarUrl,omitempty"`
	// LastLogoff 是接口给的最后下线时间。
	LastLogoff int64 `json:"lastLogoff,omitempty"`
	// PendingQuit 是待确认的退出。
	PendingQuit *pendingQuit `json:"pendingQuit,omitempty"`
	// PendingOffline 是待确认的下线。
	PendingOffline *pendingOffline `json:"pendingOffline,omitempty"`
}

// pendingQuit 是待确认的退出。
type pendingQuit struct {
	// Game 是退出的那款游戏。
	Game uint32 `json:"game"`
	// GameName 是那款游戏的名字。
	GameName string `json:"gameName,omitempty"`
	// Since 是进入待确认的时刻。
	Since time.Time `json:"since"`
	// GameSince 是这一局开始的时刻。
	GameSince time.Time `json:"gameSince,omitempty"`
}

// pendingOffline 是待确认的下线。
type pendingOffline struct {
	// Since 是进入待确认的时刻。
	Since time.Time `json:"since"`
	// OnlineSince 是这次上线的时刻（算在线时长用）。
	OnlineSince time.Time `json:"onlineSince,omitempty"`
}

// Tracker 把「每个账号此刻的状态」变成「动态」。
//
// ★ 纯函数层：不读文件、不出网、不碰 goroutine —— 输入给定就能算出结果。
// ★ 只在引擎 goroutine 上调用（它不是并发安全的）。
type Tracker struct {
	// QuitWindow 是「假退出」的确认窗。
	QuitWindow time.Duration
	// OfflineWindow 是下线的确认窗。
	OfflineWindow time.Duration
	// states 是每个账号的状态机。
	states map[string]*TrackerState
	// names 是 appid → 游戏名（用于结束事件里的名字）。
	names map[uint32]string
}

// NewTracker 构造追踪器（states 可以是上一轮留下的）。
func NewTracker(states map[string]*TrackerState, names map[uint32]string) *Tracker {
	if states == nil {
		states = map[string]*TrackerState{}
	}
	if names == nil {
		names = map[uint32]string{}
	}
	return &Tracker{
		QuitWindow:    DefaultQuitWindow,
		OfflineWindow: DefaultOfflineWindow,
		states:        states,
		names:         names,
	}
}

// States 返回状态机快照（落盘用）。
func (t *Tracker) States() map[string]*TrackerState {
	out := make(map[string]*TrackerState, len(t.states))
	for k, v := range t.states {
		cp := *v
		out[k] = &cp
	}
	return out
}

// SetName 记住一个游戏名（云端时长表里带来的）。
func (t *Tracker) SetName(appid uint32, name string) {
	if appid != 0 && name != "" {
		t.names[appid] = name
	}
}

// Name 返回游戏名。
func (t *Tracker) Name(appid uint32) string { return t.names[appid] }

// State 返回某账号的状态机（没有就返回 nil）。
func (t *Tracker) State(steamID string) *TrackerState { return t.states[steamID] }

func (t *Tracker) quitWindow() time.Duration {
	if t.QuitWindow <= 0 {
		return DefaultQuitWindow
	}
	return t.QuitWindow
}

func (t *Tracker) offlineWindow() time.Duration {
	if t.OfflineWindow <= 0 {
		return DefaultOfflineWindow
	}
	return t.OfflineWindow
}

// Observe 比对一轮观测，返回这一轮产生的动态。
//
// ★ 第一次见到某个账号时**只建基线不发事件**：重启后不会把停机期间
//
//	的陈旧变化当成新动态推一遍。
func (t *Tracker) Observe(now time.Time, snapshots []Snapshot) []Event {
	var events []Event
	for _, snap := range snapshots {
		if snap.SteamID64 == "" {
			continue
		}
		events = append(events, t.observeOne(now, snap)...)
	}
	return events
}

// observeOne 是单个账号的状态机推演。
func (t *Tracker) observeOne(now time.Time, snap Snapshot) []Event {
	var events []Event
	st, ok := t.states[snap.SteamID64]
	if !ok {
		st = &TrackerState{}
		t.states[snap.SteamID64] = st
	}

	// 名字与头像总是跟着最新观测走。
	if snap.PersonaName != "" {
		st.PersonaName = snap.PersonaName
	}
	if snap.AvatarURL != "" {
		st.AvatarURL = snap.AvatarURL
	}
	if snap.LastLogoff != 0 {
		st.LastLogoff = snap.LastLogoff
	}

	// ── 第一次见到：只建基线 ──
	if !st.Known {
		st.Known = true
		st.Online = snap.Online
		st.Game = snap.GameID
		st.InGame = snap.GameID > 0
		if snap.GameID > 0 {
			st.GameSince = now
			t.SetName(snap.GameID, snap.GameName)
		}
		if snap.Online {
			st.OnlineSince = now
		}
		return nil
	}

	// ── 待确认的退出 ──
	if st.PendingQuit != nil {
		switch {
		case snap.GameID == st.PendingQuit.Game:
			// 同一局又出现了 → 假退出，取消确认，不发事件。
			st.PendingQuit = nil
			st.InGame = true
		case snap.GameID > 0:
			// 换成了另一款游戏 → 立即结算上一局，不等确认窗
			//（一局游戏只有一个所有者：切走就算结束）。
			events = append(events, t.stopEvent(st, snap.SteamID64, st.PendingQuit.Game, st.PendingQuit.GameName, now))
			st.PendingQuit = nil
			st.InGame = false
			st.GameSince = time.Time{}
		case now.Sub(st.PendingQuit.Since) >= t.quitWindow():
			// 确认退出 → 结算这一局。
			events = append(events, t.stopEvent(st, snap.SteamID64, st.PendingQuit.Game, st.PendingQuit.GameName, now))
			st.PendingQuit = nil
			st.InGame = false
			st.GameSince = time.Time{}
		}
	}

	// ── 待确认的下线 ──
	if st.PendingOffline != nil {
		switch {
		case snap.Online:
			// 窗内又上线了 → 不算下线。
			st.PendingOffline = nil
		case now.Sub(st.PendingOffline.Since) >= t.offlineWindow():
			events = append(events, Event{
				Kind:        EventOffline,
				SteamID64:   snap.SteamID64,
				PersonaName: st.PersonaName,
				At:          now,
				Duration:    now.Sub(st.PendingOffline.OnlineSince),
				Minutes:     int(now.Sub(st.PendingOffline.OnlineSince).Minutes()),
			})
			st.PendingOffline = nil
			st.Online = false
		}
	}

	// ── 在线状态 ──
	if snap.Online && !st.Online {
		st.Online = true
		st.OnlineSince = now
		events = append(events, Event{
			Kind:        EventOnline,
			SteamID64:   snap.SteamID64,
			PersonaName: st.PersonaName,
			At:          now,
		})
	} else if !snap.Online && st.Online && st.PendingOffline == nil {
		st.PendingOffline = &pendingOffline{Since: now, OnlineSince: st.OnlineSince}
	}

	// ── 游戏状态 ──
	switch {
	case snap.GameID > 0:
		t.SetName(snap.GameID, snap.GameName)
		switch {
		case !st.InGame:
			// 开始新的一局。
			st.GameSince = now
			st.Game = snap.GameID
			st.InGame = true
			events = append(events, t.startEvent(st, snap.SteamID64, snap.GameID, snap.GameName, now))
		case st.Game != snap.GameID:
			// 切换游戏：立即结算上一局，再开新的一局。
			events = append(events, t.stopEvent(st, snap.SteamID64, st.Game, t.Name(st.Game), now))
			st.GameSince = now
			st.Game = snap.GameID
			events = append(events, t.startEvent(st, snap.SteamID64, snap.GameID, snap.GameName, now))
		default:
			// 同一局继续，gameSince 不动。
		}
	case st.InGame:
		// 游戏没了 → 进入待确认（确认窗内又出现就不算退出）。
		st.PendingQuit = &pendingQuit{
			Game:      st.Game,
			GameName:  t.Name(st.Game),
			Since:     now,
			GameSince: st.GameSince,
		}
		st.InGame = false
	}

	return events
}

// startEvent 造一个「开始游戏」事件。
func (t *Tracker) startEvent(st *TrackerState, steamID string, appid uint32, name string, now time.Time) Event {
	if name == "" {
		name = t.Name(appid)
	}
	return Event{
		Kind:        EventGameStart,
		SteamID64:   steamID,
		PersonaName: st.PersonaName,
		AppID:       appid,
		GameName:    name,
		At:          now,
	}
}

// stopEvent 造一个「结束游戏」事件（带这一局的时长）。
func (t *Tracker) stopEvent(st *TrackerState, steamID string, appid uint32, name string, now time.Time) Event {
	if name == "" {
		name = t.Name(appid)
	}
	since := st.GameSince
	if st.PendingQuit != nil && !st.PendingQuit.GameSince.IsZero() {
		since = st.PendingQuit.GameSince
	}
	d := now.Sub(since)
	if d < 0 {
		d = 0
	}
	return Event{
		Kind:        EventGameStop,
		SteamID64:   steamID,
		PersonaName: st.PersonaName,
		AppID:       appid,
		GameName:    name,
		At:          now,
		Duration:    d,
		Minutes:     int(d.Minutes()),
	}
}
