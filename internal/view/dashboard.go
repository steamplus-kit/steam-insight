package view

import (
	"fmt"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"github.com/steamplus-kit/steam-insight/internal/analytics"
	"github.com/steamplus-kit/steam-insight/internal/session"
	"github.com/steamplus-kit/steam-insight/internal/state"
)

func dashboardPage(cx *core.Scope, st *state.State, nav *base.Nav[route]) base.NavPage {
	body := core.Scroll{
		Style: core.Style{FlexGrow: 1},
		Children: []core.Node{
			core.Dynamic(func(cx *core.Scope) core.Node { return dashboardBody(cx, st, nav) }),
		},
	}
	return navPage(cx, "概览", "page-dashboard", nil, nil, body)
}

func dashboardBody(cx *core.Scope, st *state.State, nav *base.Nav[route]) core.Node {
	merged := st.Merged()
	summary := analytics.Summarize(merged)
	sessions := sessionList(st)
	current, _ := st.Current.Get()

	// ── KPI ──
	cloudVal := unknownText
	cloudSub := "未接入 Steam Web API"
	if summary.CloudGames > 0 {
		cloudVal = Minutes(summary.CloudMinutes)
		cloudSub = fmt.Sprintf("云端 %d 款游戏", summary.CloudGames)
	} else if st.Cloud.Err() != nil {
		cloudVal = "读取失败"
	}

	libVal := unknownText
	libSub := "没读到本机客户端的累计时长"
	if summary.LibraryGames > 0 {
		libVal = Minutes(summary.LibraryMinutes)
		libSub = fmt.Sprintf("本机 %d 款游戏", summary.LibraryGames)
	}

	sessVal := unknownText
	sessSub := "还没有记录到会话"
	if summary.LocalSessions > 0 {
		sessVal = MinutesInt(summary.LocalMinutes)
		sessSub = fmt.Sprintf("%d 次会话", summary.LocalSessions)
	}

	playingVal := "未在玩"
	playingSub := "本机进程扫描未发现运行中的游戏"
	if len(current) > 0 {
		playingVal = playingName(current, merged)
		playingSub = fmt.Sprintf("检测到 %d 个运行中的游戏", len(current))
	}

	divergedVal := "0"
	divergedSub := "本机累计没有超过云端累计"
	if summary.Diverged > 0 {
		divergedVal = fmt.Sprintf("%d", summary.Diverged)
		divergedSub = "这些游戏的云端时长落后于本机记录"
	}

	// ── 头部横幅 ──
	badges := []core.Node{}
	if r, ok := st.Root.Get(); ok && st.Root.Err() == nil {
		badges = append(badges, chip("Steam 根："+r.Path, colOK(), colOK().Faded(0.12)))
	}
	if lib, ok := st.Library.Get(); ok && st.Library.Err() == nil {
		name := lib.Active.PersonaName
		if name == "" {
			name = lib.Active.AccountName
		}
		if name != "" {
			badges = append(badges, chip("账号："+name, colAccent, colAccSoft()))
		}
		badges = append(badges, chip(fmt.Sprintf("%d 款库 · %d 已安装", len(lib.Owned), len(lib.Installed)), colAcc2(), colAcc2().Faded(0.14)))
	}
	if st.HasAPIKey() {
		badges = append(badges, chip("API Key 已配置", colGold(), colGold().Faded(0.14)))
	} else {
		badges = append(badges, chip("未配置 API Key", colWarn(), colWarn().Faded(0.14)))
	}

	hero := core.VStack(core.Style{
		Background: colSurface, BorderWidth: 1, BorderColor: colBorder, CornerRadius: 16,
		Padding: core.All(sp6), Gap: sp3,
		Gradients: []core.Gradient{core.LinearGradient(135, colAccent.Faded(0.16), colAcc2().Faded(0.10), core.Transparent)},
	},
		core.Text{Content: "Steam 时长洞察", Style: core.Style{FontSize: fs3xl, FontWeight: core.FontWeightBold, Color: colInk()}},
		txt("本机会话记录 + Steam 云端累计时长聚合 · Windows / macOS / Linux · 数据只存本机", fsSm, core.FontWeightNormal, colMuted),
		core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: sp2, AlignItems: core.AlignCenter}, Children: badges},
		core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: sp2, AlignItems: core.AlignCenter}, Children: []core.Node{
			uiButton("数据分析", lucide.ChartColumn, "dash-analytics", func() { nav.Push(route{Name: "analytics"}) }),
			uiButton("游戏库", lucide.Library, "dash-library", func() { nav.Push(route{Name: "library"}) }),
			uiButton("刷新全部", lucide.RefreshCw, "dash-refresh", func() { st.RefreshAll() }),
		}},
	)

	kpis := core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: sp3}, Children: []core.Node{
		kpiTile("kpi-cloud", "云端累计时长", cloudVal, cloudSub, lucide.Cloud, colAccent),
		kpiTile("kpi-library", "本机客户端累计", libVal, libSub, lucide.HardDrive, colGold()),
		kpiTile("kpi-local", "本机会话时长", sessVal, sessSub, lucide.Clock, colAcc2()),
		kpiTile("kpi-playing", "正在玩", playingVal, playingSub, lucide.Gamepad2, colOK()),
		kpiTile("kpi-diverged", "云端滞后", divergedVal, divergedSub, lucide.TriangleAlert, colWarn()),
	}}

	children := []core.Node{hero}
	if err := st.Root.Err(); err != nil {
		children = append(children, errorCard(err, func() { st.Root.Refetch() }))
	}
	children = append(children, kpis)

	if len(current) > 0 {
		children = append(children, playingCard(current, merged))
	}

	// 近 14 天
	if len(sessions) > 0 {
		daily := analytics.Aggregate(sessions)
		days := lastDays(daily, 14, time.Now())
		children = append(children, sectionCard("近 14 天 · 本机会话时长",
			[]core.Node{txt("没记录的日期按 0 画", fs2xs, core.FontWeightNormal, colFaint())},
			barChart(days, chartHeight, func(i int) core.Color { return colChart(i) }),
			core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter},
				txt(fmt.Sprintf("%s → %s", todayLabel(14), todayLabel(0)), fs2xs, core.FontWeightNormal, colFaint()),
			),
		))
	}

	// 时长 Top 5
	if len(sessions) > 0 {
		rank := analytics.Rank(sessions)
		if len(rank) > 5 {
			rank = rank[:5]
		}
		children = append(children, sectionCard("本机会话时长 Top 5", nil,
			rankBars(appRankRows(rank, func(id uint32) string { return mergedName(id, merged) }), func(i int) core.Color { return colChart(i) }),
		))
	}

	if len(sessions) == 0 && st.Sessions.Err() == nil {
		children = append(children, sectionCard("还没有会话记录", nil,
			muted("应用会每隔几秒扫一次本机进程，发现 Steam 游戏在运行时就开始计时。也可以到「设置」里填写 Steam Web API Key，用云端累计时长补上历史。"),
		))
	}

	return core.View{
		Style: core.Style{Width: core.Pct(100), AlignItems: core.AlignCenter},
		Children: []core.Node{
			core.VStack(core.Style{Width: core.Pct(100), MaxWidth: core.Pt(1180), Padding: core.All(pagePad(cx)), Gap: sp5}, children...),
		},
	}
}

// playingCard 显示当前正在运行的游戏。
func playingCard(current map[uint32]string, merged []analytics.Merged) core.Node {
	ids := make([]uint32, 0, len(current))
	for id := range current {
		ids = append(ids, id)
	}
	rows := make([]core.Node, 0, len(ids))
	for _, id := range ids {
		rows = append(rows, core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter},
			core.View{Style: core.Style{
				Width: core.Pt(8), Height: core.Pt(8), CornerRadius: 999, Background: colOK(),
			}},
			core.Text{Content: mergedName(id, merged), Style: core.Style{FontSize: fsBase, FontWeight: core.FontWeightMedium, Color: colInk()}},
			txt("AppID "+fmt.Sprint(id), fsXs, core.FontWeightNormal, colFaint()),
		))
	}
	return sectionCard("正在玩", nil, rows...)
}

// playingName 返回正在玩的游戏名（多个时取第一个）。
func playingName(current map[uint32]string, merged []analytics.Merged) string {
	for id := range current {
		return mergedName(id, merged)
	}
	return unknownText
}

// mergedName 从合并结果里取游戏名；没有名字时退回 AppID。
func mergedName(appid uint32, merged []analytics.Merged) string {
	for _, m := range merged {
		if m.AppID == appid {
			return GameName(appid, m.Name)
		}
	}
	return GameName(appid, "")
}

// sessionList 返回本机会话（出错时返回空）。
func sessionList(st *state.State) []session.Session {
	list, ok := st.Sessions.Get()
	if !ok || st.Sessions.Err() != nil {
		return nil
	}
	return list
}

// lastDays 返回最近 n 天的每日分钟数（没有记录的日期按 0 画）。
func lastDays(daily []analytics.Daily, n int, now time.Time) []int {
	byDate := map[string]int{}
	for _, d := range daily {
		byDate[d.Date] = d.Minutes
	}
	out := make([]int, 0, n)
	for i := n - 1; i >= 0; i-- {
		day := now.AddDate(0, 0, -i)
		out = append(out, byDate[day.Format("2006-01-02")])
	}
	return out
}

// todayLabel 返回 n 天前的日期标签（n=0 是今天）。
func todayLabel(n int) string {
	return time.Now().AddDate(0, 0, -n).Format("2006-01-02")
}
