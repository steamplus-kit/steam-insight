// Command probe 打印本机 Steam 的真实快照：根目录、账号、库、本机时长。
//
// 用法：
//
//	go run ./cmd/probe
//
// 它只读文件，不出网、不写文件 —— 用来确认解析口径在这台机器上是对的。
package main

import (
	"fmt"
	"os"
	"sort"
	"time"

	"github.com/steamplus-kit/steam-insight/internal/steam"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "probe:", err)
		os.Exit(1)
	}
}

func run() error {
	root, err := steam.DetectRoot()
	if err != nil {
		return err
	}
	fmt.Printf("Steam 根：%s（来源 %s）\n", root.Path, root.Source)

	lib, err := steam.LoadLibrary(root.Path)
	if err != nil {
		return err
	}
	for _, n := range lib.Notes {
		fmt.Printf("  提示：%s\n", n)
	}

	fmt.Printf("\n库目录 %d 个\n", len(lib.Folders))
	for _, f := range lib.Folders {
		fmt.Printf("  %s（%d 个 appid）\n", f.Path, len(f.Apps))
	}

	fmt.Printf("\n账号 %d 个\n", len(lib.Accounts))
	for _, a := range lib.Accounts {
		mark := ""
		if a.MostRecent {
			mark = "（最近使用）"
		}
		fmt.Printf("  %s  %s  %s%s\n", a.SteamID64, a.AccountName, a.PersonaName, mark)
	}
	if lib.Active.AccountName != "" {
		fmt.Printf("当前账号：%s（userdata/%s）\n", lib.Active.AccountName, lib.Active.AccountID32)
	}

	fmt.Printf("\n已安装 %d 个\n", len(lib.Installed))
	ids := make([]uint32, 0, len(lib.Installed))
	for id := range lib.Installed {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		m := lib.Installed[id]
		fmt.Printf("  %-8d %-40s %s\n", id, m.Name, m.InstallDir)
	}

	fmt.Printf("\n本机时长记录 %d 条\n", len(lib.Playtime))
	pids := make([]uint32, 0, len(lib.Playtime))
	for id := range lib.Playtime {
		pids = append(pids, id)
	}
	sort.Slice(pids, func(i, j int) bool { return pids[i] < pids[j] })
	for _, id := range pids {
		p := lib.Playtime[id]
		minutes := "未知"
		if p.Minutes != nil {
			minutes = fmt.Sprintf("%d 分钟", *p.Minutes)
		}
		last := "未知"
		if p.LastPlayed != nil {
			last = p.LastPlayed.Local().Format("2006-01-02 15:04")
		}
		name := ""
		if m, ok := lib.Installed[id]; ok {
			name = m.Name
		}
		fmt.Printf("  %-8d %-40s %-12s 最后 %s\n", id, name, minutes, last)
	}
	_ = time.Now()
	return nil
}
