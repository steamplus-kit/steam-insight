package session

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/steamplus-kit/steam-insight/internal/steam"
)

func at(t *testing.T, y int, m time.Month, d, h, min int) time.Time {
	t.Helper()
	return time.Date(y, m, d, h, min, 0, 0, time.UTC)
}

func TestTrackerOpensAndClosesSessions(t *testing.T) {
	tr := NewTracker(nil, SourceProcess)
	tr.MinMinutes = 1

	start := at(t, 2026, 12, 30, 20, 0)
	// 第一次看到 730 → 开一个会话，但还不结束。
	if closed := tr.Observe(start, map[uint32]string{730: "cs2.exe"}); len(closed) != 0 {
		t.Fatalf("刚开不该有结束的会话: %+v", closed)
	}
	if len(tr.Open()) != 1 {
		t.Fatalf("进行中的会话 = %d, want 1", len(tr.Open()))
	}

	// 游戏还在跑 → 仍无结束。
	mid := at(t, 2026, 12, 30, 20, 30)
	if closed := tr.Observe(mid, map[uint32]string{730: "cs2.exe"}); len(closed) != 0 {
		t.Fatalf("还在跑不该结束会话: %+v", closed)
	}

	// 游戏退出 → 结束一个 30 分钟的会话。
	end := at(t, 2026, 12, 30, 20, 45)
	closed := tr.Observe(end, map[uint32]string{})
	if len(closed) != 1 {
		t.Fatalf("结束的会话 = %d, want 1", len(closed))
	}
	if closed[0].AppID != 730 {
		t.Fatalf("AppID = %d, want 730", closed[0].AppID)
	}
	if closed[0].Minutes() != 45 {
		t.Fatalf("时长 = %d 分钟, want 45", closed[0].Minutes())
	}
	if closed[0].Source != SourceProcess {
		t.Fatalf("来源 = %q, want %q", closed[0].Source, SourceProcess)
	}
	if len(tr.Open()) != 0 {
		t.Fatalf("结束后不该还有进行中的会话")
	}
}

func TestTrackerDropsTooShortSessions(t *testing.T) {
	tr := NewTracker(nil, SourceProcess)
	tr.MinMinutes = 5

	start := at(t, 2026, 12, 30, 10, 0)
	tr.Observe(start, map[uint32]string{440: "tf.exe"})
	closed := tr.Observe(at(t, 2026, 12, 30, 10, 2), map[uint32]string{})
	if len(closed) != 0 {
		t.Fatalf("2 分钟的会话不该被记录: %+v", closed)
	}
}

func TestTrackerSwitchesBetweenGames(t *testing.T) {
	tr := NewTracker(nil, SourceProcess)
	tr.MinMinutes = 1

	var closed []Session
	closed = append(closed, tr.Observe(at(t, 2026, 12, 30, 10, 0), map[uint32]string{730: "cs2.exe"})...)
	closed = append(closed, tr.Observe(at(t, 2026, 12, 30, 10, 10), map[uint32]string{440: "tf.exe"})...)
	closed = append(closed, tr.Observe(at(t, 2026, 12, 30, 10, 20), map[uint32]string{})...)

	if len(closed) != 2 {
		t.Fatalf("结束的会话 = %d, want 2", len(closed))
	}
	total := 0
	for _, c := range closed {
		total += c.Minutes()
	}
	if total != 20 {
		t.Fatalf("合计时长 = %d, want 20", total)
	}
}

func TestStoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	st := NewStore(dir)

	want := []Session{
		{AppID: 730, Start: at(t, 2026, 12, 30, 20, 0), End: at(t, 2026, 12, 30, 21, 0), Source: SourceProcess},
		{AppID: 440, Start: at(t, 2026, 12, 29, 20, 0), End: at(t, 2026, 12, 29, 20, 30), Source: SourceAPI},
	}
	for _, s := range want {
		if err := st.Append(s); err != nil {
			t.Fatalf("Append: %v", err)
		}
	}
	got, err := st.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("读回 = %d 条, want 2", len(got))
	}
	// Load 按开始时间倒序。
	if got[0].AppID != 730 {
		t.Fatalf("顺序错误: %d", got[0].AppID)
	}
	if got[0].Minutes() != 60 {
		t.Fatalf("时长 = %d, want 60", got[0].Minutes())
	}
	if got[1].Source != SourceAPI {
		t.Fatalf("来源 = %q", got[1].Source)
	}
}

func TestStoreSkipsBrokenLines(t *testing.T) {
	dir := t.TempDir()
	st := NewStore(dir)
	if err := st.Append(Session{AppID: 1, Start: at(t, 2026, 1, 1, 0, 0), End: at(t, 2026, 1, 1, 0, 5), Source: SourceManual}); err != nil {
		t.Fatalf("Append: %v", err)
	}
	// 塞一行坏的。
	f, err := os.OpenFile(filepath.Join(dir, "sessions.jsonl"), os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatalf("打开日志: %v", err)
	}
	if _, err := f.WriteString("{这不是 JSON}\n"); err != nil {
		t.Fatalf("写坏行: %v", err)
	}
	f.Close()

	got, err := st.Load()
	if err != nil {
		t.Fatalf("坏行不该让整个读取失败: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("读回 = %d 条, want 1", len(got))
	}
}

func TestStoreOpenSessionsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	st := NewStore(dir)
	open := map[uint32]time.Time{730: at(t, 2026, 12, 30, 20, 0)}
	if err := st.SaveOpen(open); err != nil {
		t.Fatalf("SaveOpen: %v", err)
	}
	got, err := st.LoadOpen()
	if err != nil {
		t.Fatalf("LoadOpen: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("进行中的会话 = %d, want 1", len(got))
	}
	if !got[730].Equal(open[730]) {
		t.Fatalf("时间 = %v, want %v", got[730], open[730])
	}
}

func TestInstallIndexMatchesOnlyInsideInstallDir(t *testing.T) {
	// ★ 路径要用 filepath.Join 拼：Windows 下匹配不区分大小写，
	//   Linux 下区分 —— 写死反斜杠的路径在 Linux 上永远不匹配（CI 踩过）。
	lib := steam.Library{
		Folders: []steam.LibraryFolder{{Path: filepath.Join("srv", "steam")}},
		Installed: map[uint32]steam.Manifest{
			730: {AppID: 730, InstallDir: "Counter-Strike Global Offensive"},
		},
	}
	ix := BuildIndex(&lib)
	common := filepath.Join("srv", "steam", "steamapps", "common")

	if id, ok := ix.Match(filepath.Join(common, "Counter-Strike Global Offensive", "game", "cs2.exe")); !ok || id != 730 {
		t.Fatalf("应命中 730, got (%d,%v)", id, ok)
	}
	// 同前缀的兄弟目录不能命中。
	if _, ok := ix.Match(filepath.Join(common, "Counter-Strike Global Offensive Old", "game", "cs2.exe")); ok {
		t.Fatal("兄弟目录不该命中")
	}
	// 库外的路径不该命中。
	if _, ok := ix.Match(filepath.Join("elsewhere", "cs2.exe")); ok {
		t.Fatal("库外路径不该命中")
	}
	if _, ok := ix.Match(""); ok {
		t.Fatal("空路径不该命中")
	}
}

func TestParseAppID(t *testing.T) {
	if id, ok := parseAppID("730"); !ok || id != 730 {
		t.Fatalf("parseAppID(730) = (%d,%v)", id, ok)
	}
	if _, ok := parseAppID(""); ok {
		t.Fatal("空串不该被接受")
	}
	if _, ok := parseAppID("abc"); ok {
		t.Fatal("非数字不该被接受")
	}
}
