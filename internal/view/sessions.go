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

// sessionsPageSize 是每页渲染的会话数。
const sessionsPageSize = 80

func sessionsPage(cx *core.Scope, st *state.State) base.NavPage {
	limit := core.NewSignal(cx, sessionsPageSize)
	body := core.Scroll{
		Style: core.Style{FlexGrow: 1},
		Children: []core.Node{
			core.VStack(core.Style{Width: core.Pct(100), MaxWidth: core.Pt(1180), Padding: core.All(pagePad(cx)), Gap: sp4},
				core.Dynamic(func(cx *core.Scope) core.Node {
					return sessionsList(cx, st, limit)
				}),
			),
		},
	}
	return navPage(cx, "会话记录", "page-sessions", nil, nil, body)
}

func sessionsList(cx *core.Scope, st *state.State, limit *core.Signal[int]) core.Node {
	if err := st.Sessions.Err(); err != nil {
		return errorCard(err, func() { st.Sessions.Refetch() })
	}
	list := sessionList(st)
	if len(list) == 0 {
		return emptyCard(lucide.Clock, "还没有会话记录",
			"应用会每隔几秒扫一次本机进程，发现 Steam 游戏在运行时开始计时。")
	}

	merged := st.Merged()
	total := len(list)
	shown := limit.Get()
	if shown > total {
		shown = total
	}

	children := []core.Node{
		core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter, Wrap: core.Wrap},
			core.Text{TestID: "sessions-count", Content: fmt.Sprintf("共 %d 次会话", total),
				Style: core.Style{FontSize: fsSm, FontWeight: core.FontWeightMedium, Color: colMuted}},
			chip(fmt.Sprintf("合计 %s", MinutesInt(totalMinutes(list))), colAccent, colAccSoft()),
			secondaryButton("清空全部", "sessions-clear", func() {
				_ = st.ClearSessions()
			}),
		),
	}

	rows := make([]core.Node, 0, shown)
	for i := 0; i < shown; i++ {
		sess := list[i]
		idx := i
		rows = append(rows, sessionRow(sess, merged, idx, st))
	}
	children = append(children, core.VStack(core.Style{Gap: sp2}, rows...))

	if shown < total {
		children = append(children, core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter},
			secondaryButton(fmt.Sprintf("加载更多（还有 %d 条）", total-shown), "sessions-more", func() {
				limit.Set(shown + sessionsPageSize)
			}),
		))
	}
	return core.VStack(core.Style{Gap: sp3}, children...)
}

// sessionRow 是一次会话。
func sessionRow(sess session.Session, merged []analytics.Merged, idx int, st *state.State) core.Node {
	source := "本机进程"
	tone := colAccent
	switch sess.Source {
	case session.SourceAPI:
		source = "Web API"
		tone = colAcc2()
	case session.SourceManual:
		source = "手动"
		tone = colGold()
	}
	return core.View{
		Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter, Gap: sp3,
			Padding: core.All(sp3), CornerRadius: 10,
			Background: colBG2(), BorderWidth: 1, BorderColor: colBorder.Faded(0.6),
		},
		Children: []core.Node{
			core.VStack(core.Style{Gap: 2, FlexGrow: 1, FlexShrink: core.Shrink(1)},
				core.Text{Content: mergedName(sess.AppID, merged), MaxLines: 1, Style: core.Style{
					FontSize: fsBase, FontWeight: core.FontWeightMedium, Color: colInk(),
				}},
				core.Text{Content: DateTime(&sess.Start), Style: core.Style{FontSize: fsXs, Color: colMuted}},
			),
			chip(source, tone, tone.Faded(0.14)),
			core.Text{Content: MinutesInt(sess.Minutes()), Style: core.Style{
				FontSize: fsSm, FontWeight: core.FontWeightMedium, Color: colText, Width: core.Pt(80),
			}},
			secondaryButton("删除", fmt.Sprintf("session-del-%d", idx), func() {
				_ = st.DeleteSession(idx)
			}),
		},
	}
}

// totalMinutes 是一组会话的总分钟数。
func totalMinutes(list []session.Session) int {
	sum := 0
	for _, s := range list {
		sum += s.Minutes()
	}
	return sum
}
