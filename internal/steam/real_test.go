package steam

import (
	"os"
	"testing"
)

// TestRealSteamLibrary 读这台机器真实的 Steam 数据。
//
// ★ 本机没装 Steam 时**显式跳过**（不是「通过」）：输出里会写明跳过了什么。
//
//	装了 Steam 的机器上，这条断言解析口径是否与真机数据一致。
func TestRealSteamLibrary(t *testing.T) {
	root, err := DetectRoot()
	if err != nil {
		t.Skipf("跳过：这台机器没有 Steam 根目录 —— %v", err)
	}
	t.Logf("Steam 根：%s（来源 %s）", root.Path, root.Source)

	lib, err := LoadLibrary(root.Path)
	if err != nil {
		t.Fatalf("LoadLibrary: %v", err)
	}
	for _, n := range lib.Notes {
		t.Logf("提示：%s", n)
	}
	if len(lib.Folders) == 0 {
		t.Skipf("跳过：%s 下没有读到任何库目录", root.Path)
	}
	if len(lib.Accounts) == 0 {
		t.Skipf("跳过：%s 下没有读到登录过的账号", root.Path)
	}

	// 账号 → userdata 目录必须存在（账号序号算错了就会指向不存在的目录）。
	for _, a := range lib.Accounts {
		dir := root.Path + string(os.PathSeparator) + "userdata" + string(os.PathSeparator) + a.AccountID32
		if _, err := os.Stat(dir); err != nil {
			t.Errorf("账号 %s 的 userdata 目录不存在：%s", a.SteamID64, dir)
		}
	}

	// 有时长记录时，时长不能超过荒谬的上限（分钟）。
	for id, p := range lib.Playtime {
		if p.Minutes == nil {
			continue
		}
		if *p.Minutes > 100*365*24*60 {
			t.Errorf("appid %d 的时长 %d 分钟明显不合理", id, *p.Minutes)
		}
	}

	t.Logf("库 %d 个 · 账号 %d 个 · 已安装 %d 个 · 时长记录 %d 条",
		len(lib.Folders), len(lib.Accounts), len(lib.Installed), len(lib.Playtime))
}
