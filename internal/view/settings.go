package view

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/steamplus-kit/steam-insight/internal/state"
	"github.com/steamplus-kit/steam-insight/internal/theme"
)

func settingsPage(cx *core.Scope, st *state.State) base.NavPage {
	return navPage(cx, "设置", "page-settings", nil, nil, settingsBody(cx, st))
}

func settingsBody(cx *core.Scope, st *state.State) core.Node {
	cfg := st.Settings.Get()

	rootInput := core.NewSignal(cx, cfg.SteamRoot)
	apiKeyInput := core.NewSignal(cx, "")
	pollInput := core.NewSignal(cx, float64(cfg.PollSeconds))
	minInput := core.NewSignal(cx, float64(cfg.MinSessionMinutes))
	msg := core.NewSignal(cx, "")

	save := func(note string) {
		next := cfg
		next.SteamRoot = strings.TrimSpace(rootInput.Get())
		next.PollSeconds = int(pollInput.Get())
		if next.PollSeconds < 1 {
			next.PollSeconds = 1
		}
		next.MinSessionMinutes = int(minInput.Get())
		if next.MinSessionMinutes < 0 {
			next.MinSessionMinutes = 0
		}
		if err := st.SaveSettings(next); err != nil {
			msg.Set("保存失败：" + err.Error())
			return
		}
		msg.Set(note)
		st.RefreshAll()
	}

	// ── 本机 Steam ──
	rootStatus := core.Dynamic(func(cx *core.Scope) core.Node {
		if err := st.Root.Err(); err != nil {
			code, _, _ := errorText(err)
			return core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter},
				chip("未找到 · "+code, colWarn(), colWarn().Faded(0.14)),
			)
		}
		if r, ok := st.Root.Get(); ok {
			return core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter, Wrap: core.Wrap},
				chip("已连接 · "+r.Source, colOK(), colOK().Faded(0.12)),
				txt(r.Path, fsXs, core.FontWeightNormal, colMuted),
			)
		}
		return core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter},
			ui.Spinner{Size: 14, Label: "探测中"},
			txt("探测 Steam 根目录中…", fsSm, core.FontWeightNormal, colMuted),
		)
	})

	accountOptions := []ui.Option[string]{}
	accountDetail := core.Text{Content: "本机没有登录过的 Steam 账号", Style: core.Style{FontSize: fsSm, Color: colMuted}}
	if lib, ok := st.Library.Get(); ok && st.Library.Err() == nil {
		accountOptions = append(accountOptions, ui.Option[string]{Value: "", Label: "本机最近使用的账号"})
		for _, a := range lib.Accounts {
			name := a.PersonaName
			if name == "" {
				name = a.AccountName
			}
			label := name
			if a.MostRecent {
				label += "（最近使用）"
			}
			accountOptions = append(accountOptions, ui.Option[string]{Value: a.SteamID64, Label: label})
		}
		accountDetail = core.Text{Content: fmt.Sprintf("本机 %d 个账号", len(lib.Accounts)), Style: core.Style{FontSize: fsSm, Color: colMuted}}
	}

	steamCard := core.VStack(cardStyle(),
		core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter},
			icon(lucide.FolderOpen, 18, colAccent, ""),
			txt("本机 Steam", fsLg, core.FontWeightSemibold, colInk()),
		),
		rootStatus,
		core.Text{Content: "Steam 根目录（留空 = 自动探测）", Style: core.Style{FontSize: fsSm, FontWeight: core.FontWeightMedium, Color: colMuted}},
		ui.Input{
			Value: rootInput.Get, OnChange: rootInput.Set,
			TestID: "settings-root", Label: "Steam 根目录",
			Placeholder: "留空自动探测 · 例如 C:\\Program Files (x86)\\Steam", NoAutoCorrect: true,
			Style: core.Style{Width: core.Pct(100)},
		},
		core.Text{Content: "查询用账号", Style: core.Style{FontSize: fsSm, FontWeight: core.FontWeightMedium, Color: colMuted}},
		core.View{Style: core.Style{Gap: sp2}, Children: []core.Node{
			ui.Tabs[string]{
				Options: accountOptions,
				Value:   func() string { return cfg.AccountID64 },
				OnChange: func(v string) {
					next := cfg
					next.AccountID64 = v
					_ = st.SaveSettings(next)
					st.RefreshAll()
				},
				Label:  "查询用账号",
				TestID: "settings-account",
			},
			accountDetail,
		}},
		core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter},
			secondaryButton("保存并重载", "settings-save-root", func() { save("已保存，正在重新读取本机数据…") }),
			secondaryButton("自动探测", "settings-auto-root", func() {
				rootInput.Set("")
				next := cfg
				next.SteamRoot = ""
				_ = st.SaveSettings(next)
				st.RefreshAll()
				msg.Set("已改回自动探测")
			}),
		),
	)

	// ── 云端 ──
	cloudCard := core.VStack(cardStyle(),
		core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter},
			icon(lucide.Cloud, 18, colAcc2(), ""),
			txt("Steam 云端时长", fsLg, core.FontWeightSemibold, colInk()),
		),
		muted("Steam 官方只给一个累计总数，本应用用它做「历史云同步时长」的权威锚点，再与本机会话明细对账。API Key 只写进系统钥匙串，不入库、不上日志。"),
		core.Text{Content: "Steam Web API Key", Style: core.Style{FontSize: fsSm, FontWeight: core.FontWeightMedium, Color: colMuted}},
		ui.Input{
			Value: apiKeyInput.Get, OnChange: apiKeyInput.Set, Masked: true,
			TestID: "settings-apikey", Label: "Steam Web API Key",
			Placeholder: "在 steamcommunity.com/dev/apikey 申请", NoAutoCorrect: true,
			Style: core.Style{Width: core.Pct(100)},
		},
		core.View{Style: core.Style{Gap: sp2}, Children: []core.Node{
			core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter},
				ui.Switch{
					Checked:  func() bool { return cfg.UseCloud },
					OnChange: func(v bool) { next := cfg; next.UseCloud = v; _ = st.SaveSettings(next); st.RefreshAll() },
					Label:    "调用 Steam Web API 取云端时长",
					TestID:   "settings-usecloud",
				},
				txt("调用 Steam Web API 取云端时长", fsSm, core.FontWeightNormal, colMuted),
			),
			core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter},
				ui.Switch{
					Checked:  func() bool { return st.HasAPIKey() },
					OnChange: func(v bool) { _ = st.SaveAPIKey(apiKeyInput.Get()) },
					Label:    "保存 API Key 到钥匙串",
					TestID:   "settings-savekey",
				},
				txt("保存 API Key 到钥匙串", fsSm, core.FontWeightNormal, colMuted),
			),
		}},
		core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter},
			secondaryButton("保存 API Key", "settings-apikey-save", func() {
				if err := st.SaveAPIKey(apiKeyInput.Get()); err != nil {
					msg.Set("保存 API Key 失败：" + err.Error())
					return
				}
				apiKeyInput.Set("")
				st.RefreshAll()
				msg.Set("API Key 已存进系统钥匙串")
			}),
			secondaryButton("清除 API Key", "settings-apikey-clear", func() {
				_ = st.SaveAPIKey("")
				apiKeyInput.Set("")
				st.RefreshAll()
				msg.Set("API Key 已清除")
			}),
			secondaryButton("测试连接", "settings-apikey-test", func() {
				if !st.HasAPIKey() {
					msg.Set("还没配置 API Key")
					return
				}
				st.Cloud.Refetch()
				msg.Set("已发起一次云端查询")
			}),
		),
		core.Dynamic(func(cx *core.Scope) core.Node {
			if err := st.Cloud.Err(); err != nil {
				code, detail, hint := errorText(err)
				return core.VStack(core.Style{Gap: sp1},
					chip(code, colDanger, colDanger.Faded(0.12)),
					txt(detail, fsXs, core.FontWeightNormal, colMuted),
					muted(hint),
				)
			}
			if games, ok := st.Cloud.Get(); ok {
				return txt(fmt.Sprintf("云端返回 %d 款游戏", len(games)), fsSm, core.FontWeightMedium, colOK())
			}
			return txt("未查询云端数据", fsSm, core.FontWeightNormal, colMuted)
		}),
	)

	// ── 追踪 ──
	trackCard := core.VStack(cardStyle(),
		core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter},
			icon(lucide.Activity, 18, colGold(), ""),
			txt("会话追踪", fsLg, core.FontWeightSemibold, colInk()),
		),
		muted("每轮扫描本机进程，命中 Steam 游戏安装目录即开始计时；游戏退出时结算成一次会话，写进本机 JSONL 日志。"),
		core.Text{Content: "检测间隔（秒）", Style: core.Style{FontSize: fsSm, FontWeight: core.FontWeightMedium, Color: colMuted}},
		ui.NumberInput{
			Value: pollInput.Get, OnChange: pollInput.Set,
			Min: 1, Max: 60, Step: 1, Precision: 0,
			TestID: "settings-poll", Label: "检测间隔（秒）",
			Style: core.Style{Width: core.Pt(160)},
		},
		core.Text{Content: "最短记录会话（分钟）", Style: core.Style{FontSize: fsSm, FontWeight: core.FontWeightMedium, Color: colMuted}},
		ui.NumberInput{
			Value: minInput.Get, OnChange: minInput.Set,
			Min: 0, Max: 60, Step: 1, Precision: 0,
			TestID: "settings-minminutes", Label: "最短记录会话（分钟）",
			Style: core.Style{Width: core.Pt(160)},
		},
		core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter},
			secondaryButton("保存追踪设置", "settings-save-track", func() { save("已保存追踪设置") }),
		),
	)

	// ── 推送 ──
	quietStart := core.NewSignal(cx, float64(cfg.QuietStartHour))
	quietEnd := core.NewSignal(cx, float64(cfg.QuietEndHour))
	friendPoll := core.NewSignal(cx, float64(cfg.FriendPollSeconds))

	pushCard := core.VStack(cardStyle(),
		core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter},
			icon(lucide.Bell, 18, colGold(), ""),
			txt("消息推送", fsLg, core.FontWeightSemibold, colInk()),
		),
		muted("好友动态变化时发系统通知。免打扰时段只跳过通知，动态照常记录。"),
		core.View{Style: core.Style{Gap: sp2}, Children: []core.Node{
			pushSwitch("启用系统通知", "settings-push", func() bool { return cfg.PushEnabled }, func(v bool) {
				next := st.Settings.Get()
				next.PushEnabled = v
				_ = st.SaveSettings(next)
			}),
			pushSwitch("上线通知", "settings-push-online", func() bool { return cfg.PushOnline }, func(v bool) {
				next := st.Settings.Get()
				next.PushOnline = v
				_ = st.SaveSettings(next)
			}),
			pushSwitch("下线通知", "settings-push-offline", func() bool { return cfg.PushOffline }, func(v bool) {
				next := st.Settings.Get()
				next.PushOffline = v
				_ = st.SaveSettings(next)
			}),
			pushSwitch("开始/结束游戏通知", "settings-push-game", func() bool { return cfg.PushGame }, func(v bool) {
				next := st.Settings.Get()
				next.PushGame = v
				_ = st.SaveSettings(next)
			}),
		}},
		core.Text{Content: "免打扰起始整点（0..23，-1 = 关闭）", Style: core.Style{FontSize: fsSm, FontWeight: core.FontWeightMedium, Color: colMuted}},
		ui.NumberInput{
			Value: quietStart.Get, OnChange: quietStart.Set,
			Min: -1, Max: 23, Step: 1, Precision: 0,
			TestID: "settings-quiet-start", Label: "免打扰起始整点",
			Style: core.Style{Width: core.Pt(160)},
		},
		core.Text{Content: "免打扰结束整点（0..23，-1 = 关闭；23 → 8 表示跨零点）", Style: core.Style{FontSize: fsSm, FontWeight: core.FontWeightMedium, Color: colMuted}},
		ui.NumberInput{
			Value: quietEnd.Get, OnChange: quietEnd.Set,
			Min: -1, Max: 23, Step: 1, Precision: 0,
			TestID: "settings-quiet-end", Label: "免打扰结束整点",
			Style: core.Style{Width: core.Pt(160)},
		},
		core.Text{Content: "好友轮询基础间隔（秒，最小 30）", Style: core.Style{FontSize: fsSm, FontWeight: core.FontWeightMedium, Color: colMuted}},
		ui.NumberInput{
			Value: friendPoll.Get, OnChange: friendPoll.Set,
			Min: 30, Max: 1800, Step: 30, Precision: 0,
			TestID: "settings-friend-poll", Label: "好友轮询基础间隔（秒）",
			Style: core.Style{Width: core.Pt(160)},
		},
		core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter},
			secondaryButton("保存推送设置", "settings-save-push", func() {
				next := st.Settings.Get()
				next.QuietStartHour = int(quietStart.Get())
				next.QuietEndHour = int(quietEnd.Get())
				next.FriendPollSeconds = int(friendPoll.Get())
				if next.FriendPollSeconds < 30 {
					next.FriendPollSeconds = 30
				}
				if err := st.SaveSettings(next); err != nil {
					msg.Set("保存失败：" + err.Error())
					return
				}
				msg.Set("已保存推送设置")
			}),
		),
	)

	// ── 外观 ──
	var themeOptions []core.Node
	for _, m := range theme.Modes {
		mode := m
		c1, c2 := theme.Swatch(mode.ID)
		selected := func() bool { return st.Settings.Get().Theme == mode.ID }
		themeOptions = append(themeOptions, core.View{
			TestID: "theme-" + mode.ID,
			Label:  "切换到主题：" + mode.Label,
			OnPress: func(core.PressEvent) {
				next := st.Settings.Get()
				next.Theme = mode.ID
				_ = st.SaveSettings(next)
			},
			StyleFunc: func() core.Style {
				s := core.Style{
					Width: core.Pt(156), Background: colSurface, CornerRadius: 10,
					Padding: core.All(sp3), Gap: sp2, BorderWidth: 1, BorderColor: colBorder,
				}
				if selected() {
					s.BorderColor = colAccent
					s.BorderWidth = 2
					s.Background = colAccSoft()
				}
				return s
			},
			Children: []core.Node{
				core.View{Style: core.Style{
					Width: core.Pct(100), Height: core.Pt(24), CornerRadius: 6, Background: c1,
					Gradients: []core.Gradient{core.LinearGradient(135, c1, c2)},
				}},
				core.Text{Content: mode.Label, Style: core.Style{FontSize: fsBase, FontWeight: core.FontWeightSemibold, Color: colInk()}},
				core.Text{Content: mode.Hint, Style: core.Style{FontSize: fsXs, Color: colMuted}},
			},
		})
	}
	themeCard := core.VStack(cardStyle(),
		core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter},
			icon(lucide.Palette, 18, colAccent, ""),
			txt("外观主题", fsLg, core.FontWeightSemibold, colInk()),
		),
		core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: sp3}, Children: themeOptions},
	)

	// ── 关于 ──
	aboutCard := core.VStack(cardStyle(),
		core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter},
			icon(lucide.Info, 18, colAccent, ""),
			txt("关于 Steam 时长洞察", fsLg, core.FontWeightSemibold, colInk()),
		),
		kvRow("版本", "steam-insight 0.1.0 · Go + NSGo", colText),
		kvRow("平台", platformText(), colText),
		kvRow("数据目录", st.Cx.DataDir(), colText),
		kvRow("会话日志", st.Cx.DataDir()+string(filepathSeparator())+"sessions.jsonl", colText),
		kvRow("存储", "会话只存本机 JSONL；API Key 存系统钥匙串；不上传、不登录", colText),
		kvRow("运行库", runtime.Version(), colText),
		muted("Steam 本身不保存「每次玩了多久」的历史，只有一个累计总数。本应用在本机补出会话明细，再用 Steam Web API 的官方累计时长对账。"),
	)

	body := core.Scroll{
		Style: core.Style{FlexGrow: 1},
		Children: []core.Node{
			core.VStack(core.Style{Width: core.Pct(100), AlignItems: core.AlignCenter},
				core.VStack(core.Style{Width: core.Pct(100), MaxWidth: core.Pt(860), Padding: core.All(pagePad(cx)), Gap: sp4},
					steamCard, cloudCard, trackCard, pushCard, themeCard, aboutCard,
					core.Show{When: func() bool { return msg.Get() != "" }, Then: func(*core.Scope) core.Node {
						return core.Text{TestID: "settings-msg", ContentFunc: msg.Get, Style: core.Style{FontSize: fsSm, Color: colMuted}}
					}},
				)),
		},
	}
	return body
}

// pushSwitch 是一个带文字的开关行。
func pushSwitch(label, testID string, checked func() bool, onChange func(bool)) core.Node {
	return core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter},
		ui.Switch{Checked: checked, OnChange: onChange, Label: label, TestID: testID},
		txt(label, fsSm, core.FontWeightNormal, colMuted),
	)
}

// platformText 返回当前系统与形态。
func platformText() string {
	switch runtime.GOOS {
	case "windows":
		return "Windows"
	case "darwin":
		return "macOS"
	case "linux":
		return "Linux"
	default:
		return runtime.GOOS
	}
}

// filepathSeparator 返回当前系统的路径分隔符。
func filepathSeparator() string {
	if runtime.GOOS == "windows" {
		return `\`
	}
	return "/"
}
