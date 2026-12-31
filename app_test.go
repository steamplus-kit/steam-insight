package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// TestMain gives the platform the main thread under nsgo test -target.
func TestMain(m *testing.M) { nsgotest.Main(m) }

// vdfEscape 转义 VDF 里的反斜杠与引号。
func vdfEscape(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	return strings.ReplaceAll(s, `"`, `\"`)
}

// mustWrite 写一个文件（测试用）。
func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("建目录: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("写文件 %s: %v", path, err)
	}
}

// fakeSteamRoot 造一个假的 Steam 根目录（结构照抄真机 Steam）。
func fakeSteamRoot(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	mustWrite(t, filepath.Join(dir, "config", "libraryfolders.vdf"), `"libraryfolders"
{
	"0"
	{
		"path"		"`+vdfEscape(dir)+`"
		"apps"
		{
			"730"		"1"
		}
	}
}
`)
	mustWrite(t, filepath.Join(dir, "config", "loginusers.vdf"), `"users"
{
	"76561198142011559"
	{
		"AccountName"		"tester"
		"PersonaName"		"测试者"
		"MostRecent"		"1"
	}
}
`)
	mustWrite(t, filepath.Join(dir, "steamapps", "appmanifest_730.acf"), `"AppState"
{
	"appid"		"730"
	"name"		"Counter-Strike 2"
	"installdir"		"Counter-Strike Global Offensive"
	"StateFlags"		"4"
}
`)
	mustWrite(t, filepath.Join(dir, "userdata", "181745831", "config", "localconfig.vdf"), `"UserLocalConfigStore"
{
	"Software"
	{
		"Valve"
		{
			"Steam"
			{
				"apps"
				{
					"730"
					{
						"LastPlayed"		"1759397618"
						"Playtime"		"1200"
					}
				}
			}
		}
	}
}
`)
	return dir
}

// fixtureOpts 返回测试用的应用选项。
//
// pollSeconds 设成 3600：测试期间不要真的去扫本机进程。
func fixtureOpts() []nsgotest.Option {
	return []nsgotest.Option{
		nsgotest.Storage(map[string]string{
			"settings": `{"version":0,"value":{"steamRoot":"","accountId64":"","theme":"dark","pollSeconds":3600,"minSessionMinutes":1,"useCloud":true,"friendMonitor":false,"friendPollSeconds":3600,"pushEnabled":true,"pushOnline":true,"pushOffline":true,"pushGame":true,"quietStartHour":-1,"quietEndHour":-1}}`,
		}),
		nsgotest.Environment(core.Environment{Idiom: core.IdiomDesktop}),
		nsgotest.Size(1280, 860),
	}
}

// TestDashboardReadsLocalLibrary 概览页要读到本机 Steam 客户端记的累计时长。
func TestDashboardReadsLocalLibrary(t *testing.T) {
	dir := fakeSteamRoot(t)
	t.Setenv("STEAM_ROOT", dir)

	app := nsgotest.Start(t, Root, fixtureOpts()...)
	app.WaitFor("id:page-dashboard", 5*time.Second)
	// 等本机库加载完（资源是异步的）：先等时长文本出现。
	app.WaitFor("text:20.0 小时", 10*time.Second)

	// 1200 分钟 = 20 小时。
	if got := app.Find("id:kpi-library").Text; got != "20.0 小时" {
		t.Fatalf("kpi-library = %q, want 20.0 小时", got)
	}
	// 没有 API Key 时云端时长是「未知」，不是 0。
	if got := app.Find("id:kpi-cloud").Text; got != "未知" {
		t.Fatalf("kpi-cloud = %q, want 未知", got)
	}
	// 还没记录到会话。
	if got := app.Find("id:kpi-local").Text; got != "未知" {
		t.Fatalf("kpi-local = %q, want 未知", got)
	}
	// Steam 根要显示出来。
	if dump := app.Dump(); !strings.Contains(dump, "Steam 根") {
		t.Fatalf("概览页没有显示 Steam 根：%s", dump)
	}
}

// TestLibraryListsGameAndOpensDetail 库页能列出本机游戏并进详情。
func TestLibraryListsGameAndOpensDetail(t *testing.T) {
	dir := fakeSteamRoot(t)
	t.Setenv("STEAM_ROOT", dir)

	app := nsgotest.Start(t, Root, fixtureOpts()...)
	app.Press("id:tab-library")
	app.WaitFor("id:page-library", 5*time.Second)
	app.WaitFor("text:Counter-Strike 2", 10*time.Second)

	if got := app.Find("id:library-count").Text; got != "共 1 款 · 匹配 1" {
		t.Fatalf("library-count = %q", got)
	}

	// 搜索能过滤。
	app.Type("id:library-search", "不存在的游戏")
	app.WaitFor("text:共 1 款 · 匹配 0", 5*time.Second)
	app.Clear("id:library-search")
	app.WaitFor("text:共 1 款 · 匹配 1", 5*time.Second)

	// 进详情页。
	app.Press("id:game-card-730")
	app.WaitFor("id:page-game", 5*time.Second)
	if got := app.Find("id:game-title").Text; got != "Counter-Strike 2" {
		t.Fatalf("game-title = %q", got)
	}
	// 本机客户端累计 = 1200 分钟。
	app.WaitFor("id:game-library", 5*time.Second)
	if got := app.Find("id:game-library").Text; got != "20.0 小时" {
		t.Fatalf("game-library = %q, want 20.0 小时", got)
	}
}

// TestAnalyticsShowsReconciliation 分析页要能看到三个来源的汇总。
func TestAnalyticsShowsReconciliation(t *testing.T) {
	dir := fakeSteamRoot(t)
	t.Setenv("STEAM_ROOT", dir)

	app := nsgotest.Start(t, Root, fixtureOpts()...)
	app.Press("id:tab-analytics")
	app.WaitFor("id:page-analytics", 5*time.Second)
	app.WaitFor("text:云端 ↔ 本机 对账", 10*time.Second)
	// 等本机库加载完（资源是异步的）。
	app.WaitFor("text:本机客户端 1 款 / 20.0 小时", 10*time.Second)
}

// TestSessionsPageEmptyWithoutSessions 没有会话时给空态，不给假数据。
func TestSessionsPageEmptyWithoutSessions(t *testing.T) {
	dir := fakeSteamRoot(t)
	t.Setenv("STEAM_ROOT", dir)

	app := nsgotest.Start(t, Root, fixtureOpts()...)
	app.Press("id:tab-sessions")
	app.WaitFor("id:page-sessions", 5*time.Second)
	app.WaitFor("text:还没有会话记录", 10*time.Second)
}

// TestFriendsPageShowsControls 好友页要能看到监控开关与添加入口。
func TestFriendsPageShowsControls(t *testing.T) {
	dir := fakeSteamRoot(t)
	t.Setenv("STEAM_ROOT", dir)

	app := nsgotest.Start(t, Root, fixtureOpts()...)
	app.Press("id:tab-friends")
	app.WaitFor("id:page-friends", 5*time.Second)
	app.WaitFor("id:friend-add-id", 10*time.Second)
	app.WaitFor("id:friends-monitor-switch", 5*time.Second)
	if dump := app.Dump(); !strings.Contains(dump, "还没有监控的好友") {
		t.Fatalf("好友页没有空态提示：%s", dump)
	}
}

// TestSettingsPageShowsPushControls 设置页要有推送开关。
func TestSettingsPageShowsPushControls(t *testing.T) {
	dir := fakeSteamRoot(t)
	t.Setenv("STEAM_ROOT", dir)

	app := nsgotest.Start(t, Root, fixtureOpts()...)
	app.Press("id:tab-settings")
	app.WaitFor("id:page-settings", 5*time.Second)
	app.WaitFor("id:settings-push", 10*time.Second)
	app.WaitFor("id:settings-push-game", 5*time.Second)
}

// TestSettingsPageShowsSteamRoot 设置页要显示探测到的 Steam 根。
func TestSettingsPageShowsSteamRoot(t *testing.T) {
	dir := fakeSteamRoot(t)
	t.Setenv("STEAM_ROOT", dir)

	app := nsgotest.Start(t, Root, fixtureOpts()...)
	app.Press("id:tab-settings")
	app.WaitFor("id:page-settings", 5*time.Second)
	app.WaitFor("id:settings-root", 10*time.Second)
	if dump := app.Dump(); !strings.Contains(dump, "已连接") {
		t.Fatalf("设置页没有显示 Steam 根状态：%s", dump)
	}
}
