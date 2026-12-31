package view

import (
	"context"
	"fmt"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/steamplus-kit/steam-insight/internal/friends"
	"github.com/steamplus-kit/steam-insight/internal/state"
)

// friendsPageSize 是每页渲染的好友数。
const friendsPageSize = 60

// eventsPageSize 是每页渲染的动态数。
const eventsPageSize = 50

func friendsPage(cx *core.Scope, st *state.State) base.NavPage {
	limit := core.NewSignal(cx, friendsPageSize)
	eventsLimit := core.NewSignal(cx, eventsPageSize)

	body := core.Scroll{
		Style: core.Style{FlexGrow: 1},
		Children: []core.Node{
			core.VStack(core.Style{Width: core.Pct(100), MaxWidth: core.Pt(1180), Padding: core.All(pagePad(cx)), Gap: sp4},
				core.Dynamic(func(cx *core.Scope) core.Node { return friendsBody(cx, st, limit, eventsLimit) }),
			),
		},
	}
	return navPage(cx, "好友动态", "page-friends", nil, nil, body)
}

func friendsBody(cx *core.Scope, st *state.State, limit, eventsLimit *core.Signal[int]) core.Node {
	cfg := st.Settings.Get()

	// ── 操作区 ──
	newID := core.NewSignal(cx, "")
	noteInput := core.NewSignal(cx, "")
	msg := core.NewSignal(cx, "")

	addInput := core.View{Style: core.Style{Gap: sp2}, Children: []core.Node{
		core.Text{Content: "添加好友（SteamID64）", Style: core.Style{FontSize: fsSm, FontWeight: core.FontWeightMedium, Color: colMuted}},
		ui.Input{
			Value: newID.Get, OnChange: newID.Set,
			TestID: "friend-add-id", Label: "好友 SteamID64",
			Placeholder: "76561197960296929", NoAutoCorrect: true,
			Style: core.Style{Width: core.Pct(100)},
		},
		core.Text{Content: "备注名（可选）", Style: core.Style{FontSize: fsSm, FontWeight: core.FontWeightMedium, Color: colMuted}},
		ui.Input{
			Value: noteInput.Get, OnChange: noteInput.Set,
			TestID: "friend-add-note", Label: "好友备注",
			Placeholder: "留空则用 Steam 昵称", NoAutoCorrect: true,
			Style: core.Style{Width: core.Pct(100)},
		},
		core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: sp2, AlignItems: core.AlignCenter}, Children: []core.Node{
			secondaryButton("加入监控", "friend-add-submit", func() {
				if err := st.AddFriend(newID.Get(), noteInput.Get()); err != nil {
					msg.Set("添加失败：" + err.Error())
					return
				}
				newID.Set("")
				noteInput.Set("")
				msg.Set("已加入监控名单")
			}),
			secondaryButton("导入 Steam 好友列表", "friend-import", func() {
				// ★ 别在界面线程等网络：后台取，结果 cx.Post 回引擎线程。
				go func() {
					n, err := st.ImportSteamFriends(context.Background())
					cx.Post(func() {
						if cx.Disposed() {
							return
						}
						if err != nil {
							msg.Set("导入失败：" + err.Error())
							return
						}
						msg.Set(fmt.Sprintf("导入完成：新增 %d 个账号（默认不监控，逐个打开）", n))
					})
				}()
			}),
		}},
		core.Show{When: func() bool { return msg.Get() != "" }, Then: func(*core.Scope) core.Node {
			return core.Text{TestID: "friends-msg", ContentFunc: msg.Get, Style: core.Style{FontSize: fsSm, Color: colMuted}}
		}},
	}}

	controlCard := core.VStack(cardStyle(),
		core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter},
			icon(lucide.Users, 18, colAccent, ""),
			txt("好友监控", fsLg, core.FontWeightSemibold, colInk()),
		),
		muted("定时轮询 Steam Web API 的好友状态：上线、下线、开始/结束游戏。轮询按每个账号的状态自适应间隔（游戏中 1 分钟，离线最久 30 分钟），一次最多 100 个账号批量查。"),
		core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: sp2, AlignItems: core.AlignCenter}, Children: []core.Node{
			ui.Switch{
				Checked: func() bool { return cfg.FriendMonitor },
				OnChange: func(v bool) {
					next := st.Settings.Get()
					next.FriendMonitor = v
					_ = st.SaveSettings(next)
				},
				Label:  "启用好友监控",
				TestID: "friends-monitor-switch",
			},
			txt("启用好友监控", fsSm, core.FontWeightNormal, colMuted),
			chip(fmt.Sprintf("基础间隔 %d 秒", cfg.FriendPollSeconds), colGold(), colGold().Faded(0.14)),
			chip(fmt.Sprintf("通知 %s", pushStateLabel(cfg)), colAcc2(), colAcc2().Faded(0.14)),
		}},
	)

	children := []core.Node{controlCard, addInput}

	// ── 好友列表 ──
	list, listOK := st.FriendList.Get()
	listErr := st.FriendList.Err()
	if listErr != nil {
		children = append(children, errorCard(listErr, func() { st.FriendList.Refetch() }))
	} else if listOK && len(list) > 0 {
		snaps := map[string]friends.Snapshot{}
		if ss, ok := st.FriendState.Get(); ok {
			for _, s := range ss {
				snaps[s.SteamID64] = s
			}
		}
		shown := limit.Get()
		if shown > len(list) {
			shown = len(list)
		}
		rows := make([]core.Node, 0, shown)
		for _, f := range list[:shown] {
			rows = append(rows, friendRow(f, snaps[f.SteamID64], st))
		}
		children = append(children, sectionCard(
			fmt.Sprintf("监控名单（%d 个账号 · %d 个在监控）", len(list), trackedCount(list)),
			nil,
			core.VStack(core.Style{Gap: sp2}, rows...),
		))
		if shown < len(list) {
			children = append(children, core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter},
				secondaryButton(fmt.Sprintf("加载更多（还有 %d 个）", len(list)-shown), "friends-more", func() {
					limit.Set(shown + friendsPageSize)
				}),
			))
		}
	} else {
		children = append(children, sectionCard("还没有监控的好友", nil,
			muted("可以手动填 SteamID64，也可以用「导入 Steam 好友列表」把本账号的好友拉进来（导入后默认不监控，逐个打开）。"),
		))
	}

	// ── 动态流水 ──
	events, evOK := st.FriendEvents.Get()
	if evOK && len(events) > 0 {
		shown := eventsLimit.Get()
		if shown > len(events) {
			shown = len(events)
		}
		rows := make([]core.Node, 0, shown)
		for _, e := range events[:shown] {
			rows = append(rows, core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter},
				core.View{Style: core.Style{
					Width: core.Pt(8), Height: core.Pt(8), CornerRadius: 999, Background: eventTone(e.Kind),
				}},
				core.Text{Content: e.Label(), Style: core.Style{FontSize: fsBase, Color: colInk(), FlexGrow: 1, FlexShrink: core.Shrink(1)}},
				txt(e.At.Local().Format("01-02 15:04"), fsXs, core.FontWeightNormal, colFaint()),
			))
		}
		children = append(children, sectionCard(fmt.Sprintf("动态（最近 %d 条）", len(events)), nil,
			core.VStack(core.Style{Gap: sp2}, rows...),
		))
		if shown < len(events) {
			children = append(children, core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter},
				secondaryButton(fmt.Sprintf("加载更多（还有 %d 条）", len(events)-shown), "friends-events-more", func() {
					eventsLimit.Set(shown + eventsPageSize)
				}),
			))
		}
	}

	return core.VStack(core.Style{Gap: sp4}, children...)
}

// friendRow 是好友列表里的一行。
func friendRow(f friends.Friend, snap friends.Snapshot, st *state.State) core.Node {
	name := f.DisplayName(snap.PersonaName)
	stateText := "未知"
	tone := colFaint()
	if snap.SteamID64 != "" {
		switch {
		case snap.GameID > 0:
			stateText = "游戏中：" + GameName(snap.GameID, snap.GameName)
			tone = colOK()
		case snap.Online:
			stateText = "在线"
			tone = colAccent
		default:
			stateText = "离线"
			tone = colMuted
		}
	}

	var avatar core.Node = core.View{Style: core.Style{
		Width: core.Pt(34), Height: core.Pt(34), CornerRadius: 999,
		Background: colPanel2(), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
	}, Children: []core.Node{icon(lucide.User, 18, colFaint(), "")}}
	if snap.AvatarURL != "" {
		avatar = core.Image{Source: core.Src(snap.AvatarURL), ResizeMode: core.Cover,
			Style: core.Style{Width: core.Pt(34), Height: core.Pt(34), CornerRadius: 999},
			Label: name + " 的头像"}
	}

	return core.View{
		Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter, Gap: sp3,
			Padding: core.All(sp3), CornerRadius: 10,
			Background: colBG2(), BorderWidth: 1, BorderColor: colBorder.Faded(0.6),
		},
		Children: []core.Node{
			avatar,
			core.VStack(core.Style{Gap: 2, FlexGrow: 1, FlexShrink: core.Shrink(1)},
				core.Text{Content: name, MaxLines: 1, Style: core.Style{
					FontSize: fsBase, FontWeight: core.FontWeightMedium, Color: colInk(),
				}},
				core.Text{Content: stateText, MaxLines: 1, Style: core.Style{FontSize: fsXs, Color: tone}},
				core.Text{Content: "SteamID " + f.SteamID64, Style: core.Style{FontSize: fs2xs, Color: colFaint()}},
			),
			ui.Switch{
				Checked:  func() bool { return f.Tracked },
				OnChange: func(v bool) { _ = st.SetFriendTracked(f.SteamID64, v) },
				Label:    "监控 " + name,
				TestID:   "friend-track-" + f.SteamID64,
			},
			secondaryButton("移除", "friend-remove-"+f.SteamID64, func() {
				_ = st.RemoveFriend(f.SteamID64)
			}),
		},
	}
}

// trackedCount 数一数有几个账号在监控。
func trackedCount(list []friends.Friend) int {
	n := 0
	for _, f := range list {
		if f.Tracked {
			n++
		}
	}
	return n
}

// pushStateLabel 概括通知开关状态。
func pushStateLabel(cfg state.Settings) string {
	if !cfg.PushEnabled {
		return "已关闭"
	}
	parts := []string{}
	if cfg.PushOnline {
		parts = append(parts, "上线")
	}
	if cfg.PushOffline {
		parts = append(parts, "下线")
	}
	if cfg.PushGame {
		parts = append(parts, "游戏")
	}
	if len(parts) == 0 {
		return "全关"
	}
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += "/"
		}
		out += p
	}
	return out
}

// eventTone 给动态类型上色。
func eventTone(kind friends.EventKind) core.Color {
	switch kind {
	case friends.EventOnline:
		return colOK()
	case friends.EventOffline:
		return colMuted
	case friends.EventGameStart:
		return colAccent
	case friends.EventGameStop:
		return colAcc2()
	default:
		return colFaint()
	}
}

// friendEventTime 是动态的展示时间（给测试与快照用）。
func friendEventTime(e friends.Event) time.Time { return e.At }
