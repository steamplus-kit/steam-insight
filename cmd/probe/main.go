// Command probe 打印本机 Steam 的真实快照：根目录、账号、库、本机时长。
//
// 用法：
//
//	go run ./cmd/probe            # 只读本机文件
//	go run ./cmd/probe -cloud     # 再拉一次 Steam 云端时长并对账
//	go run ./cmd/probe -friends   # 再拉一次好友状态
//
// 它只读文件，不写文件 —— 用来确认解析口径在这台机器上是对的。
//
// ★ 云端与好友查询要 Steam Web API Key：优先读环境变量 GV_STEAM_API_KEY，
//
//	再读 .local/steam_api_key.txt（该目录已 gitignore）。没有 Key 就跳过云端部分。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/steamplus-kit/steam-insight/internal/analytics"
	"github.com/steamplus-kit/steam-insight/internal/friends"
	"github.com/steamplus-kit/steam-insight/internal/steam"
	"github.com/steamplus-kit/steam-insight/internal/steamapi"
)

func main() {
	cloud := flag.Bool("cloud", false, "拉一次 Steam 云端时长并与本机对账")
	friendFlag := flag.Bool("friends", false, "拉一次好友状态")
	flag.Parse()

	if err := run(*cloud, *friendFlag); err != nil {
		fmt.Fprintln(os.Stderr, "probe:", err)
		os.Exit(1)
	}
}

func run(cloud, withFriends bool) error {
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

	key := apiKey()
	if key == "" {
		fmt.Println("\n（没有 Steam Web API Key：跳过云端与好友部分。设 GV_STEAM_API_KEY 或写 .local/steam_api_key.txt）")
		return nil
	}
	if cloud {
		if err := cloudCheck(key, lib); err != nil {
			fmt.Printf("\n云端查询失败：%v\n", err)
		}
	}
	if withFriends {
		if err := friendsCheck(key, lib); err != nil {
			fmt.Printf("\n好友查询失败：%v\n", err)
		}
	}
	return nil
}

// apiKey 读 API Key：环境变量优先，再读 .local/steam_api_key.txt。
func apiKey() string {
	if k := strings.TrimSpace(os.Getenv("GV_STEAM_API_KEY")); k != "" {
		return k
	}
	data, err := os.ReadFile(filepath.Join(".local", "steam_api_key.txt"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// cloudCheck 拉云端时长并与本机数据对账。
func cloudCheck(key string, lib steam.Library) error {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	c := steamapi.New(key)
	games, err := c.OwnedGames(ctx, lib.Active.SteamID64)
	if err != nil {
		return err
	}
	fmt.Printf("\n云端：%d 款游戏\n", len(games))

	merged := analytics.Merge(nil, games, lib)
	summary := analytics.Summarize(merged)
	fmt.Printf("  云端合计 %d 分钟 · 本机客户端 %d 款 / %d 分钟 · 两边都没有 %d 款\n",
		summary.CloudMinutes, summary.LibraryGames, summary.LibraryMinutes, summary.Unknown)

	// 有玩法的游戏按云端时长排前 12。
	var withTime []analytics.Merged
	for _, m := range merged {
		if m.CloudMinutes != nil && *m.CloudMinutes > 0 {
			withTime = append(withTime, m)
		}
	}
	sort.Slice(withTime, func(i, j int) bool {
		return *withTime[i].CloudMinutes > *withTime[j].CloudMinutes
	})
	if len(withTime) > 12 {
		withTime = withTime[:12]
	}
	fmt.Println("\n  云端时长 Top：")
	for _, m := range withTime {
		local := "本机无记录"
		if m.LibraryMinutes != nil {
			local = fmt.Sprintf("本机 %d 分钟", *m.LibraryMinutes)
		}
		fmt.Printf("    %-8d %-38s 云端 %-7d %s\n", m.AppID, m.Name, *m.CloudMinutes, local)
	}

	// 对不上的（云端滞后）要如实报出来。
	var diverged []analytics.Merged
	for _, m := range merged {
		if m.Status == analytics.MergeDiverged {
			diverged = append(diverged, m)
		}
	}
	fmt.Printf("\n  云端滞后（本机累计超过云端）的游戏：%d 款\n", len(diverged))
	for _, m := range diverged {
		fmt.Printf("    %-8d %-38s 本机 %d 分钟 · 云端 %d 分钟 · 差 %+d 分钟\n",
			m.AppID, m.Name, m.TotalMinutes(), int(*m.CloudMinutes), m.Delta)
	}
	return nil
}

// friendsCheck 拉一次好友状态（验证批量查询这条路径）。
func friendsCheck(key string, lib steam.Library) error {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	c := steamapi.New(key)
	list, err := c.Friends(ctx, lib.Active.SteamID64)
	if err != nil {
		return err
	}
	fmt.Printf("\nSteam 好友列表：%d 人\n", len(list))

	ids := make([]string, 0, len(list))
	for _, f := range list {
		ids = append(ids, f.SteamID64)
	}
	if len(ids) == 0 {
		return nil
	}
	if len(ids) > 100 {
		ids = ids[:100]
	}
	players, err := c.PlayerSummaries(ctx, ids)
	if err != nil {
		return err
	}
	fmt.Printf("  批量状态查询返回 %d 人\n", len(players))
	online := 0
	playing := 0
	for _, p := range players {
		if p.Online() {
			online++
		}
		if id := p.CurrentGame(); id != 0 {
			playing++
			fmt.Printf("    %-20s %-16s 在玩 %d\n", p.SteamID64, p.PersonaName, id)
		}
	}
	fmt.Printf("  在线 %d 人 · 在玩游戏 %d 人\n", online, playing)

	// 状态机的推演（同一批数据喂进去，应该没有事件：第一轮只建基线）。
	tr := friends.NewTracker(nil, nil)
	tr.Observe(time.Now().UTC(), nil)
	return nil
}
