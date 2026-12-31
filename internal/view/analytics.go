package view

import (
	"fmt"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/steamplus-kit/steam-insight/internal/analytics"
	"github.com/steamplus-kit/steam-insight/internal/state"
)

func analyticsPage(cx *core.Scope, st *state.State, back func()) base.NavPage {
	body := core.Scroll{
		Style: core.Style{FlexGrow: 1},
		Children: []core.Node{
			core.Dynamic(func(cx *core.Scope) core.Node { return analyticsBody(cx, st) }),
		},
	}
	return navPage(cx, "数据分析", "page-analytics", back, nil, body)
}

func analyticsBody(cx *core.Scope, st *state.State) core.Node {
	sessions := sessionList(st)
	merged := st.Merged()
	summary := analytics.Summarize(merged)

	children := []core.Node{}

	if len(sessions) == 0 {
		children = append(children, sectionCard("还没有会话数据", nil,
			muted("本机会话是按天统计的来源。先让应用跑一会儿（或到设置里填 Steam 根目录），这里就会出现每日时长、时段分布与热力图。"),
		))
	} else {
		daily := analytics.Aggregate(sessions)
		heat := analytics.Heatmap(sessions)
		hours := analytics.HourHistogram(sessions)

		// 近 30 天
		children = append(children, sectionCard("近 30 天 · 每日时长",
			[]core.Node{txt("没记录的日期按 0 画", fs2xs, core.FontWeightNormal, colFaint())},
			barChart(lastDays(daily, 30, time.Now()), chartHeight, func(i int) core.Color { return colChart(i) }),
		))

		// 热力图
		children = append(children, sectionCard("近 26 周 · 每日热力图",
			[]core.Node{heatLegend(maxOf(heat))},
			heatmap(heat, time.Now(), 26),
			muted("颜色越深当天玩得越久；没有格子的日期是没记录到的日期。"),
		))

		// 时段分布
		children = append(children, sectionCard("时段分布 · 一天里什么时候在玩",
			nil,
			barChart(hours[:], chartHeight, func(i int) core.Color { return colChart(i) }),
			core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter},
				txt("0 点", fs2xs, core.FontWeightNormal, colFaint()),
				txt("23 点", fs2xs, core.FontWeightNormal, colFaint()),
			),
		))

		// 月度汇总
		months := analytics.Monthly(sessions)
		if len(months) > 6 {
			months = months[len(months)-6:]
		}
		if len(months) > 0 {
			rows := make([]core.Node, 0, len(months))
			for _, m := range months {
				rows = append(rows, core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter},
					core.Text{Content: m.Label, Style: core.Style{FontSize: fsBase, FontWeight: core.FontWeightMedium, Color: colInk(), Width: core.Pt(80)}},
					core.Text{Content: MinutesInt(m.Minutes), Style: core.Style{FontSize: fsBase, Color: colAccent, FlexGrow: 1}},
					txt(fmt.Sprintf("%d 次", m.Sessions), fsXs, core.FontWeightNormal, colMuted),
				))
			}
			children = append(children, sectionCard("近 6 个月", nil, core.VStack(core.Style{Gap: sp2}, rows...)))
		}
	}

	// ── 云端 / 本机对账 ──
	children = append(children, reconcileCard(merged, summary))

	return core.View{
		Style: core.Style{Width: core.Pct(100), AlignItems: core.AlignCenter},
		Children: []core.Node{
			core.VStack(core.Style{Width: core.Pct(100), MaxWidth: core.Pt(1180), Padding: core.All(pagePad(cx)), Gap: sp5}, children...),
		},
	}
}

// reconcileCard 对账云端累计与本机会话。
//
// 这是本应用的核心价值：Steam 只给一个总数，本地补出明细；
// 两边对不上时如实标出来，不猜。
func reconcileCard(merged []analytics.Merged, summary analytics.Summary) core.Node {
	children := []core.Node{
		core.HStack(core.Style{Gap: sp3, AlignItems: core.AlignCenter, Wrap: core.Wrap},
			chip(fmt.Sprintf("云端 %d 款 / %s", summary.CloudGames, Minutes(summary.CloudMinutes)), colAccent, colAccSoft()),
			chip(fmt.Sprintf("本机客户端 %d 款 / %s", summary.LibraryGames, Minutes(summary.LibraryMinutes)), colGold(), colGold().Faded(0.14)),
			chip(fmt.Sprintf("本机会话 %d 次 / %s", summary.LocalSessions, MinutesInt(summary.LocalMinutes)), colAcc2(), colAcc2().Faded(0.14)),
			chip(fmt.Sprintf("未知 %d 款", summary.Unknown), colFaint(), colLine().Faded(0.4)),
		),
	}

	var diverged []analytics.Merged
	for _, m := range merged {
		if m.Status == analytics.MergeDiverged {
			diverged = append(diverged, m)
		}
	}
	if len(diverged) == 0 {
		children = append(children, muted("没有对不上的游戏：本机累计时长没有超过 Steam 云端累计。"))
	} else {
		rows := make([]core.Node, 0, len(diverged))
		for _, m := range diverged {
			rows = append(rows, core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter},
				core.Text{Content: GameName(m.AppID, m.Name), MaxLines: 1, Style: core.Style{
					FontSize: fsBase, Color: colInk(), FlexGrow: 1, FlexShrink: core.Shrink(1),
				}},
				txt(fmt.Sprintf("本机 %s", Playtime(m.LibraryMinutes)), fsSm, core.FontWeightMedium, colText),
				txt(fmt.Sprintf("云端 %s", Playtime(m.CloudMinutes)), fsSm, core.FontWeightNormal, colMuted),
				chip(fmt.Sprintf("+%d 分钟", m.Delta), colWarn(), colWarn().Faded(0.14)),
			))
		}
		children = append(children,
			muted("这些游戏的本机累计时长已经超过 Steam 云端累计：云端数据还没同步到本机的最新记录。"),
			core.VStack(core.Style{Gap: sp2}, rows...),
		)
	}

	return sectionCard("云端 ↔ 本机 对账", nil, children...)
}

// maxOf 返回 map 里的最大值（空 map 返回 0）。
func maxOf(m map[string]int) int {
	max := 0
	for _, v := range m {
		if v > max {
			max = v
		}
	}
	return max
}
