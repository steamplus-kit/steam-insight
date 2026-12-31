package view

import (
	"fmt"
	"sort"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/steamplus-kit/steam-insight/internal/analytics"
	"github.com/steamplus-kit/steam-insight/internal/state"
)

// libraryPageSize 是每页渲染的游戏数（不一次渲染上千张卡）。
const libraryPageSize = 60

func libraryPage(cx *core.Scope, st *state.State, nav *base.Nav[route]) base.NavPage {
	query := core.NewSignal(cx, "")
	limit := core.NewSignal(cx, libraryPageSize)

	search := core.View{Style: core.Style{Gap: sp2}, Children: []core.Node{
		ui.Input{
			Value: query.Get, OnChange: query.Set,
			TestID: "library-search", Label: "搜索游戏",
			Placeholder: "按名字或 AppID 搜索…", NoAutoCorrect: true,
			Style: core.Style{Width: core.Pct(100)},
		},
	}}

	body := core.Scroll{
		Style: core.Style{FlexGrow: 1},
		Children: []core.Node{
			core.VStack(core.Style{Width: core.Pct(100), MaxWidth: core.Pt(1180), Padding: core.All(pagePad(cx)), Gap: sp4},
				search,
				core.Dynamic(func(cx *core.Scope) core.Node {
					return libraryList(cx, st, nav, query.Get(), limit)
				}),
			),
		},
	}
	return navPage(cx, "游戏库", "page-library", nil, nil, body)
}

func libraryList(cx *core.Scope, st *state.State, nav *base.Nav[route], query string, limit *core.Signal[int]) core.Node {
	merged := st.Merged()
	if err := st.Cloud.Err(); err != nil && len(merged) == 0 {
		return errorCard(err, func() { st.Cloud.Refetch() })
	}
	if len(merged) == 0 {
		return emptyCard(lucide.Library, "还没有游戏数据",
			"没读到 Steam 库：请确认 Steam 根目录，或到设置里手动填写。")
	}

	q := strings.ToLower(strings.TrimSpace(query))
	var filtered []analytics.Merged
	for _, m := range merged {
		if q == "" || strings.Contains(strings.ToLower(m.Name), q) || strings.Contains(fmt.Sprint(m.AppID), q) {
			filtered = append(filtered, m)
		}
	}
	// 按时长排（多的在前），其次按 AppID 稳定排序。
	sort.SliceStable(filtered, func(i, j int) bool {
		if filtered[i].TotalMinutes() != filtered[j].TotalMinutes() {
			return filtered[i].TotalMinutes() > filtered[j].TotalMinutes()
		}
		return filtered[i].AppID < filtered[j].AppID
	})

	total := len(merged)
	matched := len(filtered)
	shown := limit.Get()
	// 先按匹配数夹住 —— 过滤后为空时不能去切 filtered[:shown]。
	if shown > matched {
		shown = matched
	}
	rows := make([]core.Node, 0, shown)
	for _, m := range filtered[:shown] {
		rows = append(rows, libraryRow(m, nav))
	}

	children := []core.Node{
		core.Text{TestID: "library-count", Content: fmt.Sprintf("共 %d 款 · 匹配 %d", total, matched),
			Style: core.Style{FontSize: fsSm, FontWeight: core.FontWeightMedium, Color: colMuted}},
	}
	if len(rows) == 0 {
		children = append(children, emptyCard(lucide.Search, "没有匹配的游戏", "换个关键字试试。"))
	} else {
		children = append(children, core.VStack(core.Style{Gap: sp2}, rows...))
	}
	if shown < matched {
		children = append(children, core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter},
			secondaryButton(fmt.Sprintf("加载更多（还有 %d 款）", matched-shown), "library-more", func() {
				limit.Set(shown + libraryPageSize)
			}),
		))
	}
	return core.VStack(core.Style{Gap: sp3}, children...)
}

// libraryRow 是库里的一行。
func libraryRow(m analytics.Merged, nav *base.Nav[route]) core.Node {
	return pressableCard(
		fmt.Sprintf("game-card-%d", m.AppID),
		"打开 "+GameName(m.AppID, m.Name),
		func() { nav.Push(route{Name: "game", AppID: m.AppID}) },
		core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter, Gap: sp3,
			Padding: core.All(sp3), CornerRadius: 10,
			Background: colBG2(), BorderWidth: 1, BorderColor: colBorder.Faded(0.6),
		},
		core.VStack(core.Style{Gap: 2, FlexGrow: 1, FlexShrink: core.Shrink(1)},
			core.Text{Content: GameName(m.AppID, m.Name), MaxLines: 1, Style: core.Style{
				FontSize: fsBase, FontWeight: core.FontWeightMedium, Color: colInk(),
			}},
			core.Text{Content: fmt.Sprintf("AppID %d · 最后 %s", m.AppID, Date(m.LastPlayed)), Style: core.Style{
				FontSize: fsXs, Color: colMuted,
			}},
		),
		core.VStack(core.Style{Gap: 2, AlignItems: core.AlignEnd},
			core.Text{Content: MainPlaytime(m), Style: core.Style{
				FontSize: fsSm, FontWeight: core.FontWeightMedium, Color: colAccent,
			}},
			core.Text{Content: SubPlaytime(m), Style: core.Style{
				FontSize: fsXs, Color: colFaint(),
			}},
		),
	)
}
