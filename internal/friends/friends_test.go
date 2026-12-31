package friends

import (
	"testing"
	"time"
)

const friendID = "76561197960296929"

func at(min int) time.Time {
	return time.Date(2026, 12, 30, 20, min, 0, 0, time.UTC)
}

// snap 造一个观测。
func snap(online bool, game uint32) Snapshot {
	return Snapshot{SteamID64: friendID, PersonaName: "SHO", Online: online, GameID: game}
}

func kinds(events []Event) []EventKind {
	out := make([]EventKind, 0, len(events))
	for _, e := range events {
		out = append(out, e.Kind)
	}
	return out
}

func hasKind(events []Event, kind EventKind) bool {
	for _, e := range events {
		if e.Kind == kind {
			return true
		}
	}
	return false
}

// 第一次见到只建基线，不发任何事件（重启后不重复播报陈旧变化）。
func TestFirstSightingIsBaselineOnly(t *testing.T) {
	tr := NewTracker(nil, nil)
	events := tr.Observe(at(0), []Snapshot{snap(true, 730)})
	if len(events) != 0 {
		t.Fatalf("第一次见到不该有事件: %v", kinds(events))
	}
}

// 开始游戏 → 一条 game_start。
func TestGameStartEmitsEvent(t *testing.T) {
	tr := NewTracker(nil, nil)
	tr.Observe(at(0), []Snapshot{snap(true, 0)}) // 基线：在线但没在玩
	events := tr.Observe(at(1), []Snapshot{snap(true, 730)})
	if len(events) != 1 || events[0].Kind != EventGameStart {
		t.Fatalf("事件 = %v, want [game_start]", kinds(events))
	}
	if events[0].AppID != 730 {
		t.Fatalf("appid = %d, want 730", events[0].AppID)
	}
}

// 退出游戏：先进确认窗，窗过了才结算（带时长）。
func TestGameStopAfterQuitWindow(t *testing.T) {
	tr := NewTracker(nil, nil)
	tr.Observe(at(0), []Snapshot{snap(true, 730)}) // 基线：在玩

	// 第一次看到没在玩 → 进入待确认，不发事件。
	events := tr.Observe(at(1), []Snapshot{snap(true, 0)})
	if len(events) != 0 {
		t.Fatalf("刚没在玩不该立刻发事件: %v", kinds(events))
	}

	// 确认窗没过 → 仍不发。
	events = tr.Observe(at(2), []Snapshot{snap(true, 0)})
	if len(events) != 0 {
		t.Fatalf("确认窗内不该发事件: %v", kinds(events))
	}

	// 确认窗过了 → 结算。
	events = tr.Observe(at(5), []Snapshot{snap(true, 0)})
	if len(events) != 1 || events[0].Kind != EventGameStop {
		t.Fatalf("事件 = %v, want [game_stop]", kinds(events))
	}
	if events[0].AppID != 730 {
		t.Fatalf("appid = %d, want 730", events[0].AppID)
	}
	if events[0].Minutes != 5 {
		t.Fatalf("时长 = %d 分钟, want 5", events[0].Minutes)
	}
}

// ★ 假退出：同一局在确认窗内又出现 → 不发结束事件。
func TestFakeExitWithinWindowDoesNotSettle(t *testing.T) {
	tr := NewTracker(nil, nil)
	tr.Observe(at(0), []Snapshot{snap(true, 730)})

	// 看到没在玩 → 待确认。
	tr.Observe(at(1), []Snapshot{snap(true, 0)})

	// 40 秒后又在玩同一局 → 假退出，取消确认。
	events := tr.Observe(at(1), []Snapshot{snap(true, 730)})
	if len(events) != 0 {
		t.Fatalf("假退出不该发事件: %v", kinds(events))
	}

	// 之后真的不玩了，且过了确认窗 → 这时才算结束。
	tr.Observe(at(2), []Snapshot{snap(true, 0)})
	events = tr.Observe(at(6), []Snapshot{snap(true, 0)})
	if len(events) != 1 || events[0].Kind != EventGameStop {
		t.Fatalf("事件 = %v, want [game_stop]", kinds(events))
	}
}

// ★ 切换游戏：立即结算上一局，再开新的一局。
func TestSwitchGameSettlesPreviousImmediately(t *testing.T) {
	tr := NewTracker(nil, nil)
	tr.Observe(at(0), []Snapshot{snap(true, 730)})

	events := tr.Observe(at(10), []Snapshot{snap(true, 440)})
	if len(events) != 2 {
		t.Fatalf("事件数 = %d, want 2（结算旧的 + 开新的）", len(events))
	}
	if events[0].Kind != EventGameStop || events[0].AppID != 730 {
		t.Fatalf("第一个事件 = %s/%d, want game_stop/730", events[0].Kind, events[0].AppID)
	}
	if events[1].Kind != EventGameStart || events[1].AppID != 440 {
		t.Fatalf("第二个事件 = %s/%d, want game_start/440", events[1].Kind, events[1].AppID)
	}
	if events[0].Minutes != 10 {
		t.Fatalf("上一局时长 = %d 分钟, want 10", events[0].Minutes)
	}
}

// 切换游戏时，即使上一局还在确认窗里，也要立即结算。
func TestSwitchGameDuringQuitWindowSettlesImmediately(t *testing.T) {
	tr := NewTracker(nil, nil)
	tr.Observe(at(0), []Snapshot{snap(true, 730)})
	tr.Observe(at(1), []Snapshot{snap(true, 0)}) // 进入待确认

	events := tr.Observe(at(2), []Snapshot{snap(true, 440)})
	if len(events) != 2 {
		t.Fatalf("事件数 = %d, want 2", len(events))
	}
	if events[0].Kind != EventGameStop || events[0].AppID != 730 {
		t.Fatalf("第一个事件 = %s/%d, want game_stop/730", events[0].Kind, events[0].AppID)
	}
	if events[1].Kind != EventGameStart || events[1].AppID != 440 {
		t.Fatalf("第二个事件 = %s/%d, want game_start/440", events[1].Kind, events[1].AppID)
	}
}

// 上线 → 一条 online。
func TestOnlineEvent(t *testing.T) {
	tr := NewTracker(nil, nil)
	tr.Observe(at(0), []Snapshot{snap(false, 0)}) // 基线：离线
	events := tr.Observe(at(5), []Snapshot{snap(true, 0)})
	if len(events) != 1 || events[0].Kind != EventOnline {
		t.Fatalf("事件 = %v, want [online]", kinds(events))
	}
}

// 下线要过确认窗；窗内重新上线不算下线。
func TestOfflineNeedsConfirmationWindow(t *testing.T) {
	tr := NewTracker(nil, nil)
	tr.Observe(at(0), []Snapshot{snap(true, 0)})

	// 看到离线 → 待确认。
	events := tr.Observe(at(1), []Snapshot{snap(false, 0)})
	if len(events) != 0 {
		t.Fatalf("刚离线不该立刻发事件: %v", kinds(events))
	}
	// 窗内又上线 → 不算下线。
	events = tr.Observe(at(2), []Snapshot{snap(true, 0)})
	if len(events) != 0 {
		t.Fatalf("窗内重新上线不该发事件: %v", kinds(events))
	}
	// 真的离线且过了窗 → 发出。
	tr.Observe(at(3), []Snapshot{snap(false, 0)})
	events = tr.Observe(at(7), []Snapshot{snap(false, 0)})
	if len(events) != 1 || events[0].Kind != EventOffline {
		t.Fatalf("事件 = %v, want [offline]", kinds(events))
	}
}

// 状态机在多账号之间互不串味。
func TestMultipleFriendsAreIndependent(t *testing.T) {
	tr := NewTracker(nil, nil)
	other := "76561197962207556"
	tr.Observe(at(0), []Snapshot{snap(true, 0), {SteamID64: other, PersonaName: "Jil", Online: true, GameID: 440}})

	events := tr.Observe(at(1), []Snapshot{snap(true, 730), {SteamID64: other, Online: true, GameID: 440}})
	if len(events) != 1 || events[0].SteamID64 != friendID {
		t.Fatalf("事件 = %+v, want 只给 %s 发一条", events, friendID)
	}
}

// 事件带昵称与游戏名。
func TestEventCarriesNames(t *testing.T) {
	tr := NewTracker(nil, nil)
	tr.Observe(at(0), []Snapshot{snap(true, 0)})

	s := snap(true, 730)
	s.GameName = "Counter-Strike 2"
	events := tr.Observe(at(1), []Snapshot{s})
	if len(events) != 1 {
		t.Fatalf("事件数 = %d, want 1", len(events))
	}
	e := events[0]
	if e.PersonaName != "SHO" {
		t.Fatalf("昵称 = %q", e.PersonaName)
	}
	if e.GameName != "Counter-Strike 2" {
		t.Fatalf("游戏名 = %q", e.GameName)
	}
	if label := e.Label(); label == "" {
		t.Fatal("事件标题不能为空")
	}
}

// 智能轮询间隔表。
func TestPollIntervalTable(t *testing.T) {
	now := at(0)
	// 在游戏里 → 1 分钟。
	if got := PollInterval(Snapshot{GameID: 730}, now); got != time.Minute {
		t.Fatalf("游戏中间隔 = %v, want 1m", got)
	}
	// 离线：按最后下线时间分档。
	for _, tc := range []struct {
		ago  time.Duration
		want time.Duration
	}{
		{5 * time.Minute, 3 * time.Minute},
		{time.Hour, 5 * time.Minute},
		{12 * time.Hour, 10 * time.Minute},
		{36 * time.Hour, 20 * time.Minute},
		{72 * time.Hour, 30 * time.Minute},
	} {
		s := Snapshot{Online: false, LastLogoff: now.Add(-tc.ago).Unix()}
		if got := PollInterval(s, now); got != tc.want {
			t.Fatalf("离线 %v 前 → 间隔 %v, want %v", tc.ago, got, tc.want)
		}
	}
	// 没有下线时间 → 最长的间隔。
	if got := PollInterval(Snapshot{}, now); got != 30*time.Minute {
		t.Fatalf("未知 → 间隔 %v, want 30m", got)
	}
}

// 间隔夹在上下限之间。
func TestClampInterval(t *testing.T) {
	if got := ClampInterval(time.Second); got != MinPollInterval {
		t.Fatalf("太短 → %v, want %v", got, MinPollInterval)
	}
	if got := ClampInterval(time.Hour); got != MaxPollInterval {
		t.Fatalf("太长 → %v, want %v", got, MaxPollInterval)
	}
	if got := ClampInterval(5 * time.Minute); got != 5*time.Minute {
		t.Fatalf("正常值被改了: %v", got)
	}
}

// 存储往返。
func TestStoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	st := NewStore(dir)

	friends := []Friend{{SteamID64: friendID, Note: "SHO", Tracked: true}}
	if err := st.SaveFriends(friends); err != nil {
		t.Fatalf("SaveFriends: %v", err)
	}
	got, err := st.LoadFriends()
	if err != nil {
		t.Fatalf("LoadFriends: %v", err)
	}
	if len(got) != 1 || got[0].Note != "SHO" || !got[0].Tracked {
		t.Fatalf("读回 = %+v", got)
	}

	events := []Event{
		{Kind: EventOnline, SteamID64: friendID, PersonaName: "SHO", At: at(0)},
		{Kind: EventGameStart, SteamID64: friendID, PersonaName: "SHO", AppID: 730, At: at(1)},
	}
	if err := st.AppendEvents(events); err != nil {
		t.Fatalf("AppendEvents: %v", err)
	}
	evs, err := st.LoadEvents()
	if err != nil {
		t.Fatalf("LoadEvents: %v", err)
	}
	if len(evs) != 2 {
		t.Fatalf("事件数 = %d, want 2", len(evs))
	}
	// 新的在前。
	if evs[0].Kind != EventGameStart {
		t.Fatalf("顺序错误: %+v", evs)
	}
}

// 状态机快照能存能读。
func TestStatesRoundTrip(t *testing.T) {
	dir := t.TempDir()
	st := NewStore(dir)

	tr := NewTracker(nil, nil)
	tr.Observe(at(0), []Snapshot{snap(true, 730)})
	if err := st.SaveStates(tr.States()); err != nil {
		t.Fatalf("SaveStates: %v", err)
	}
	back, err := st.LoadStates()
	if err != nil {
		t.Fatalf("LoadStates: %v", err)
	}
	stt, ok := back[friendID]
	if !ok {
		t.Fatal("读回没有这个账号")
	}
	if !stt.Online || stt.Game != 730 {
		t.Fatalf("状态 = %+v", stt)
	}
}
