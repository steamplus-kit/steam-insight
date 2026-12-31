// Command steam-insight 是 Steam 游戏数据分析与时长跟踪客户端（Go + NSGo）。
//
// 同一份 Go 代码同时构建 Windows、macOS 与 Linux 客户端。
//
// 定位：Steam 自己只保存一个累计时长总数，不保存「每次玩了多久」的历史。
// 本应用在本机补出会话明细（进程扫描计时），再用 Steam Web API 的官方累计时长
// 做锚点与对账 —— 数据只存本机，不登录、不上传。
package main

import (
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/steamplus-kit/steam-insight/internal/state"
	"github.com/steamplus-kit/steam-insight/internal/view"
)

func main() {
	nsgo.Run(Root,
		nsgo.WindowSize(1280, 860),
		nsgo.WindowConstraints(core.WindowConstraints{MinWidth: 900, MinHeight: 560}),
	)
}

// Root 是应用根组件（测试用 nsgotest.Start(t, Root) 直接启动）。
func Root(cx *core.Scope) core.Node {
	// 桌面端为主：小窗口用标签栏，宽窗口用侧边栏；Apple 平台用系统开关。
	ui.SetAdapt(cx, ui.Adapt{Touch: ui.TouchAuto, Compact: ui.CompactAuto, System: ui.SystemAuto})

	st := state.New(cx)

	view.ApplyTheme(cx, st.Settings.Get().Theme)
	// 主题切换：语义色原地重绘（不重建页面，Tab 与导航栈保持）。
	core.Watch(cx, st.Settings.Get, func(cfg state.Settings) {
		if !cx.Disposed() {
			view.ApplyTheme(cx, cfg.Theme)
		}
	})

	// 会话追踪：后台 goroutine 扫描本机进程，结果经 cx.Post 回到引擎线程。
	st.StartPoller(cx.Context(), cx)

	// 好友监控：后台 goroutine 轮询 Steam Web API 的好友状态，产出动态并推送。
	st.StartFriendPoller(cx.Context(), cx)

	return view.Shell(cx, st)
}
