package view

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/steamplus-kit/steam-insight/internal/state"
	"github.com/steamplus-kit/steam-insight/internal/theme"
)

// ApplyTheme 把主题模式应用到 root scope（语义色随之原地重绘）。
func ApplyTheme(cx *core.Scope, mode string) {
	th, appearance := theme.Resolve(mode)
	cx.SetAppearance(appearance)
	cx.SetTheme(th)
}

// route 是页面路由。
type route struct {
	// Name 是页面名。
	Name string
	// AppID 是游戏详情页的游戏 ID。
	AppID uint32
}

// Shell 返回应用外壳：五个顶级分区在宽窗下是侧边栏，窄窗下是标签栏。
func Shell(cx *core.Scope, st *state.State) core.Node {
	tabs := []ui.ShellTab{
		{
			Text: "概览", Icon: lucide.LayoutGrid, TestID: "tab-dashboard", SectionTestID: "section-dashboard",
			Content: func(cx *core.Scope) core.Node { return stack(cx, st, "dashboard") },
		},
		{
			Text: "分析", Icon: lucide.ChartColumn, TestID: "tab-analytics", SectionTestID: "section-analytics",
			Content: func(cx *core.Scope) core.Node { return stack(cx, st, "analytics") },
		},
		{
			Text: "库", Icon: lucide.Library, TestID: "tab-library", SectionTestID: "section-library",
			Content: func(cx *core.Scope) core.Node { return stack(cx, st, "library") },
		},
		{
			Text: "会话", Icon: lucide.Clock, TestID: "tab-sessions", SectionTestID: "section-sessions",
			Content: func(cx *core.Scope) core.Node { return stack(cx, st, "sessions") },
		},
		{
			Text: "好友", Icon: lucide.Users, TestID: "tab-friends", SectionTestID: "section-friends",
			Content: func(cx *core.Scope) core.Node { return stack(cx, st, "friends") },
		},
		{
			Text: "设置", Icon: lucide.Settings, TestID: "tab-settings", SectionTestID: "section-settings",
			Content: func(cx *core.Scope) core.Node { return stack(cx, st, "settings") },
		},
	}
	return ui.TabShell{
		Tabs:     tabs,
		Selected: func() int { return st.Tab.Get() },
		OnChange: func(i int) { st.Tab.Set(i) },
		// 宽窗用侧边栏，窄窗用标签栏。
		Widths:        []ui.TabShellWidth{{MinWidth: 900, Form: ui.TabShellSidebar}},
		Label:         "主导航",
		TestID:        "shell",
		SidebarFooter: []core.Node{sidebarFooter(cx, st)},
	}
}

// sidebarFooter 显示数据源状态（本机 Steam 根 / 账号 / 云端）。
func sidebarFooter(cx *core.Scope, st *state.State) core.Node {
	status := core.Dynamic(func(cx *core.Scope) core.Node {
		if err := st.Root.Err(); err != nil {
			code, _, _ := errorText(err)
			return core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter},
				core.View{Style: core.Style{
					Width: core.Pt(8), Height: core.Pt(8), CornerRadius: 999, Background: colWarn(),
				}},
				txt("未找到 Steam · "+code, fs2xs, core.FontWeightMedium, colWarn()),
			)
		}
		if r, ok := st.Root.Get(); ok {
			return core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter},
				core.View{Style: core.Style{
					Width: core.Pt(8), Height: core.Pt(8), CornerRadius: 999, Background: colOK(),
				}},
				txt("Steam · "+r.Source, fs2xs, core.FontWeightMedium, colMuted),
			)
		}
		return txt("探测 Steam 中…", fs2xs, core.FontWeightNormal, colMuted)
	})
	return core.VStack(core.Style{Padding: core.All(sp4), Gap: sp1},
		core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter},
			icon(lucide.Activity, 16, colGold(), ""),
			txt("Steam 时长洞察", fsBase, core.FontWeightSemibold, colInk()),
		),
		txt("数据只存本机 · 不上传", fs2xs, core.FontWeightNormal, colFaint()),
		status,
	)
}

// stack 是每个分区自己的导航栈（切走再切回仍停在原来的页面）。
func stack(cx *core.Scope, st *state.State, root string) core.Node {
	nav := base.NewNav[route](cx, route{Name: root})
	return nav.Stack(core.Style{FlexGrow: 1}, func(cx *core.Scope, r route, depth func() int) base.NavPage {
		back := func() { nav.Pop(1) }
		switch r.Name {
		case "dashboard":
			return dashboardPage(cx, st, nav)
		case "analytics":
			return analyticsPage(cx, st, back)
		case "library":
			return libraryPage(cx, st, nav)
		case "sessions":
			return sessionsPage(cx, st)
		case "friends":
			return friendsPage(cx, st)
		case "settings":
			return settingsPage(cx, st)
		case "game":
			return gamePage(cx, st, r.AppID, back)
		}
		return navPage(cx, "未知页面", "page-unknown", back, nil,
			core.VStack(core.Style{Padding: core.All(sp6)},
				emptyCard(lucide.Compass, "页面不存在", "路由 "+r.Name+" 未注册")))
	})
}
