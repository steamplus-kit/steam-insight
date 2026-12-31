package view

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"github.com/steamplus-kit/steam-insight/internal/analytics"
	"github.com/steamplus-kit/steam-insight/internal/session"
	"github.com/steamplus-kit/steam-insight/internal/state"
)

func gamePage(cx *core.Scope, st *state.State, appid uint32, back func()) base.NavPage {
	body := core.Scroll{
		Style: core.Style{FlexGrow: 1},
		Children: []core.Node{
			core.VStack(core.Style{Width: core.Pct(100), MaxWidth: core.Pt(1180), Padding: core.All(pagePad(cx)), Gap: sp4},
				core.Dynamic(func(cx *core.Scope) core.Node { return gameBody(cx, st, appid) }),
			),
		},
	}
	return navPage(cx, "游戏详情", "page-game", back, nil, body)
}

func gameBody(cx *core.Scope, st *state.State, appid uint32) core.Node {
	merged := st.Merged()
	sessions := sessionList(st)

	var m analytics.Merged
	found := false
	for _, x := range merged {
		if x.AppID == appid {
			m = x
			found = true
			break
		}
	}

	if !found {
		return emptyCard(lucide.Gamepad2, "没有这个游戏的记录",
			fmt.Sprintf("AppID %d 不在库、云端时长或会话记录里。", appid))
	}

	name := GameName(appid, m.Name)
	children := []core.Node{
		core.Text{TestID: "game-title", Content: name, Style: core.Style{
			FontSize: fs3xl, FontWeight: core.FontWeightBold, Color: colInk(),
		}},
		core.Text{Content: "AppID " + fmt.Sprint(appid), Style: core.Style{FontSize: fsSm, Color: colMuted}},
	}

	// 时长对账
	localText := MinutesInt(m.LocalMinutes)
	if m.LocalSessions == 0 {
		localText = "无本机会话"
	}
	deltaText := "只有一侧有数据"
	switch m.Status {
	case analytics.MergeDiverged:
		deltaText = fmt.Sprintf("本机比云端多 %d 分钟（云端滞后）", m.Delta)
	case analytics.MergeBoth:
		deltaText = fmt.Sprintf("本机累计 %d 分钟 · 云端 %d 分钟", m.TotalMinutes(), int(*m.CloudMinutes))
	case analytics.MergeCloudOnly:
		deltaText = "只有云端累计时长（本机客户端没有记录）"
	case analytics.MergeLibraryOnly:
		deltaText = "只有本机 Steam 客户端的累计时长"
	case analytics.MergeLocalOnly:
		deltaText = "只有本应用记的会话"
	}

	children = append(children, core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: sp3}, Children: []core.Node{
		kpiTile("game-cloud", "云端累计时长", Playtime(m.CloudMinutes), "Steam Web API 官方数据", lucide.Cloud, colAccent),
		kpiTile("game-library", "本机客户端累计", Playtime(m.LibraryMinutes), "localconfig.vdf 离线兜底", lucide.HardDrive, colGold()),
		kpiTile("game-local", "本机会话时长", localText, fmt.Sprintf("%d 次会话", m.LocalSessions), lucide.Clock, colAcc2()),
		kpiTile("game-last", "最后游玩", Date(m.LastPlayed), deltaText, lucide.CalendarDays, colOK()),
	}})

	// 平台分布
	if len(m.ByPlatform) > 0 {
		rows := make([]core.Node, 0, len(m.ByPlatform))
		for _, p := range m.PlatformMinutes() {
			rows = append(rows, core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter},
				core.Text{Content: PlatformLabel(p.Platform), Style: core.Style{FontSize: fsSm, Color: colMuted, Width: core.Pt(80)}},
				core.Text{Content: Minutes(p.Minutes), Style: core.Style{FontSize: fsSm, FontWeight: core.FontWeightMedium, Color: colText}},
			))
		}
		children = append(children, sectionCard("云端分平台时长", nil, core.VStack(core.Style{Gap: sp2}, rows...)))
	}

	// 该游戏的会话
	var mine []session.Session
	for _, s := range sessions {
		if s.AppID == appid {
			mine = append(mine, s)
		}
	}
	if len(mine) > 0 {
		rows := make([]core.Node, 0, len(mine))
		for i := len(mine) - 1; i >= 0 && i >= len(mine)-30; i-- {
			s := mine[i]
			rows = append(rows, core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter},
				core.Text{Content: DateTime(&s.Start), Style: core.Style{FontSize: fsXs, Color: colMuted, Width: core.Pt(130)}},
				core.Text{Content: MinutesInt(s.Minutes()), Style: core.Style{
					FontSize: fsSm, FontWeight: core.FontWeightMedium, Color: colText,
				}},
			))
		}
		children = append(children, sectionCard(fmt.Sprintf("本机会话（%d 次）", len(mine)), nil,
			core.VStack(core.Style{Gap: sp2}, rows...)))
	} else {
		children = append(children, sectionCard("本机会话", nil, muted("还没有记录到这个游戏的会话。")))
	}

	return core.VStack(core.Style{Gap: sp5}, children...)
}
