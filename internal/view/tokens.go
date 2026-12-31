// Package view 是客户端的界面层：同一套 Go/NSGo 组件同时用于 Windows、macOS 与 Linux。
//
// 口径：拿不到就是 nil（界面显示「未知」），绝不补 0、绝不编造；
// 没有数据就显示错误或空态，不返回 mock。
package view

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// 语义色（跟随主题调色板，切换皮肤时原地重绘，不重建页面）。
var (
	colBG      = core.ColorBackground
	colSurface = core.ColorSurface
	colBorder  = core.ColorBorder
	colText    = core.ColorText
	colMuted   = core.ColorTextMuted
	colAccent  = core.ColorAccent
	colOnAcc   = core.ColorAccentText
	colDanger  = core.ColorDanger
	colWarning = core.ColorWarning
	colSuccess = core.ColorSuccess
)

// 扩展 token（internal/theme 写入 Palette.Colors）。
func col(name string) core.Color { return core.ThemeColor(name) }

func colBG2() core.Color     { return col("bg2") }
func colPanel2() core.Color  { return col("panel2") }
func colLine() core.Color    { return col("line") }
func colInk() core.Color     { return col("ink") }
func colFaint() core.Color   { return col("inkFaint") }
func colGold() core.Color    { return col("gold") }
func colAmber() core.Color   { return col("amber") }
func colOK() core.Color      { return col("ok") }
func colWarn() core.Color    { return col("warn") }
func colErr() core.Color     { return col("err") }
func colAcc2() core.Color    { return col("acc2") }
func colAccSoft() core.Color { return col("accSoft") }
func colChart(i int) core.Color {
	names := []string{"chart1", "chart2", "chart3", "chart4", "chart5", "chart6"}
	if i < 0 {
		i = 0
	}
	return col(names[i%len(names)])
}

// 4px 基数间距。
const (
	sp1 core.Points = 4
	sp2 core.Points = 8
	sp3 core.Points = 12
	sp4 core.Points = 16
	sp5 core.Points = 20
	sp6 core.Points = 24
	sp8 core.Points = 32
)

// 字号。
const (
	fs2xs  core.Points = 11
	fsXs   core.Points = 12
	fsSm   core.Points = 13
	fsBase core.Points = 14
	fsLg   core.Points = 16
	fsXl   core.Points = 20
	fs2xl  core.Points = 24
	fs3xl  core.Points = 30
)

// 布局常量。
const (
	chartHeight core.Points = 120
	heatCell    core.Points = 10
	heatGap     core.Points = 3
)

func pagePad(cx *core.Scope) core.Points { return sp6 }

// cardStyle 是卡片的统一外观。
func cardStyle() core.Style {
	return core.Style{
		Background:   colSurface,
		BorderWidth:  1,
		BorderColor:  colBorder,
		CornerRadius: 12,
		Padding:      core.All(sp4),
		Gap:          sp3,
	}
}

func txt(s string, size core.Points, weight core.FontWeight, c core.Color) core.Text {
	return core.Text{Content: s, Style: core.Style{FontSize: size, FontWeight: weight, Color: c}}
}

func txtFunc(fn func() string, size core.Points, weight core.FontWeight, c core.Color) core.Text {
	return core.Text{ContentFunc: fn, Style: core.Style{FontSize: size, FontWeight: weight, Color: c}}
}

func muted(s string) core.Text { return txt(s, fsSm, core.FontWeightNormal, colMuted) }

// chip 是一个小胶囊标签（自绘，保证任何皮肤下对比度稳定）。
func chip(text string, fg, bg core.Color) core.Node {
	return core.View{
		Style: core.Style{
			Background:   bg,
			BorderWidth:  1,
			BorderColor:  fg.Faded(0.35),
			CornerRadius: 999,
			Padding:      core.Symmetric(2, 8),
		},
		Children: []core.Node{
			core.Text{Content: text, Style: core.Style{FontSize: fs2xs, FontWeight: core.FontWeightMedium, Color: fg}},
		},
	}
}

func icon(svg func() *core.SVG, size core.Points, c core.Color, label string) core.Node {
	return core.Icon{SVG: svg(), Style: core.Style{FontSize: size, Color: c}, Label: label}
}

func secondaryButton(text, testID string, onPress func()) core.Node {
	return ui.Button{Text: text, Variant: ui.ButtonSecondary, TestID: testID, OnPress: onPress}
}

// uiButton 是一个带前置图标的次按钮。
func uiButton(text string, ic func() *core.SVG, testID string, onPress func()) core.Node {
	return ui.Button{Text: text, Icon: ic, Variant: ui.ButtonSecondary, TestID: testID, OnPress: onPress}
}

func primaryButton(text, testID string, onPress func()) core.Node {
	return ui.Button{Text: text, TestID: testID, OnPress: onPress}
}

// pressableCard 把任意内容包成可点击卡片。
func pressableCard(testID, label string, onPress func(), style core.Style, children ...core.Node) core.Node {
	s := style
	s.Hover = &core.Style{BorderColor: colAccent.Faded(0.55)}
	return core.View{
		TestID: testID,
		Label:  label,
		OnPress: func(core.PressEvent) {
			if onPress != nil {
				onPress()
			}
		},
		Style:    s,
		Children: children,
	}
}
