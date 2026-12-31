package view

import (
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// navPage 是每个页面的统一外壳：桌面端由 ui 画 header。
func navPage(cx *core.Scope, title, testID string, onBack func(), trailing []core.Node, body core.Node) base.NavPage {
	header := ui.NavHeader{
		Title:     title,
		OnBack:    onBack,
		BackLabel: "返回",
		Trailing:  trailing,
		TestID:    testID + "-header",
	}
	return ui.NavPage(cx, base.NavPage{
		Title:    title,
		TestID:   testID,
		Children: []core.Node{body},
	}, header)
}

// errorText 给出错误码 / 详情 / 可操作提示。
func errorText(err error) (code, detail, hint string) {
	if err == nil {
		return "", "", ""
	}
	switch {
	case strings.Contains(err.Error(), "steam_root_not_found"), strings.Contains(err.Error(), "没有找到 Steam 根目录"):
		return "steam_root_not_found", err.Error(),
			"没有找到 Steam 根目录：确认本机装了 Steam，或在设置里手动填写 Steam 根目录。"
	case strings.Contains(err.Error(), "unauthorized"):
		return "unauthorized", err.Error(),
			"Steam 拒绝了请求：确认 API Key 正确，且该账号的游戏隐私设置是「公开」。"
	case strings.Contains(err.Error(), "privacy"):
		return "privacy", err.Error(),
			"该账号的游戏隐私不是公开：Steam 不会返回时长数据。到 Steam 账号页把「游戏隐私」改成公开。"
	case strings.Contains(err.Error(), "invalid_response"):
		return "invalid_response", err.Error(), "响应不是合法 JSON：Steam 接口可能被限流，稍后重试。"
	case strings.Contains(err.Error(), "rate_limited"):
		return "rate_limited", err.Error(), "请求太频繁：稍后再试。"
	case strings.Contains(err.Error(), "timeout"):
		return "timeout", err.Error(), "请求超时：检查网络与代理设置。"
	case strings.Contains(err.Error(), "network_error"):
		return "network_error", err.Error(), "连不上 Steam：检查网络与代理设置。"
	case strings.Contains(err.Error(), "no_api_key"):
		return "no_api_key", err.Error(), "还没有配置 Steam Web API Key：到「设置」填入（只存本机钥匙串）。"
	default:
		return "error", err.Error(), "稍后重试，或到设置里重新探测 Steam 根目录。"
	}
}

// errorCard 在页面内展示错误（绝不画成 0 或假数据）。
func errorCard(err error, onRetry func()) core.Node {
	code, detail, hint := errorText(err)
	children := []core.Node{
		core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter, Wrap: core.Wrap},
			icon(lucide.CircleAlert, 16, colDanger, ""),
			txt("读取失败", fsLg, core.FontWeightSemibold, colDanger),
			chip(code, colDanger, colDanger.Faded(0.12)),
		),
		core.Text{Content: detail, Selectable: core.SelectableOn, Style: core.Style{FontSize: fsSm, Color: colText}},
	}
	if hint != "" {
		children = append(children, muted(hint))
	}
	if onRetry != nil {
		children = append(children, core.HStack(core.Style{Gap: sp2},
			secondaryButton("重试", "error-retry", onRetry),
		))
	}
	return core.View{
		TestID: "error-card",
		Style: core.Style{
			Background: colDanger.Faded(0.08), BorderWidth: 1, BorderColor: colDanger.Faded(0.45),
			CornerRadius: 12, Padding: core.All(sp4), Gap: sp2,
		},
		Children: children,
	}
}

func loadingCard(label string) core.Node {
	return core.View{
		TestID: "loading",
		Style:  core.Style{Direction: core.Row, Padding: core.All(sp6), Gap: sp3, AlignItems: core.AlignCenter},
		Children: []core.Node{
			ui.Spinner{Size: 20, Label: label},
			muted(label),
		},
	}
}

func emptyCard(ic func() *core.SVG, title, hint string) core.Node {
	return core.VStack(core.Style{
		Padding: core.All(sp6), Gap: sp2, AlignItems: core.AlignCenter,
		Background: colSurface, BorderWidth: 1, BorderColor: colBorder, CornerRadius: 12,
	},
		icon(ic, 32, colFaint(), ""),
		txt(title, fsLg, core.FontWeightSemibold, colInk()),
		muted(hint),
	)
}

// sectionCard 是一个带标题的区块。
func sectionCard(title string, trailing []core.Node, children ...core.Node) core.Node {
	head := []core.Node{txt(title, fsLg, core.FontWeightSemibold, colInk())}
	if len(trailing) > 0 {
		head = append(head, core.Spacer())
		head = append(head, trailing...)
	}
	all := append([]core.Node{core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter}, head...)}, children...)
	return core.VStack(cardStyle(), all...)
}

// kpiTile 是概览页的指标块。
func kpiTile(testID, label, value, sub string, ic func() *core.SVG, tone core.Color) core.Node {
	children := []core.Node{
		core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter},
			core.View{Style: core.Style{
				Width: core.Pt(28), Height: core.Pt(28), CornerRadius: 8, Background: tone.Faded(0.16),
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
			}, Children: []core.Node{icon(ic, 16, tone, "")}},
			txt(label, fsSm, core.FontWeightMedium, colMuted),
		),
		core.Text{TestID: testID, Content: value, Style: core.Style{FontSize: fs2xl, FontWeight: core.FontWeightBold, Color: colInk()}},
	}
	if sub != "" {
		children = append(children, txt(sub, fsXs, core.FontWeightNormal, colMuted))
	}
	return core.VStack(core.Style{
		Background: colSurface, BorderWidth: 1, BorderColor: colBorder, CornerRadius: 12,
		Padding: core.All(sp4), Gap: sp2, FlexGrow: 1, FlexBasis: core.Pt(150), MinWidth: core.Pt(140),
	}, children...)
}

// progressBar 画一条细进度条（ratio 0..1）。
func progressBar(ratio float32, tone core.Color) core.Node {
	if ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}
	return core.View{
		Style: core.Style{Height: core.Pt(6), Background: colLine().Faded(0.7), CornerRadius: 999, Overflow: core.Hidden},
		Children: []core.Node{
			core.View{Style: core.Style{Width: core.Pct(ratio * 100), Height: core.Pt(6), Background: tone, CornerRadius: 999}},
		},
	}
}

// kvRow 是一行「字段：值」。
func kvRow(label, value string, valueColor core.Color) core.Node {
	return core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignStart},
		core.Text{Content: label, Style: core.Style{FontSize: fsSm, Color: colMuted, Width: core.Pt(92)}},
		core.Text{Content: value, Style: core.Style{FontSize: fsSm, Color: valueColor, FlexGrow: 1, FlexShrink: core.Shrink(1)}},
	)
}
