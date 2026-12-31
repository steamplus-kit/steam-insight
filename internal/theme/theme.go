// Package theme 把设计 token 映射成 NSGo 的主题调色板：
// Windows / macOS / Linux 共用同一套视觉语言，切换皮肤时语义色原地重绘。
package theme

import (
	"github.com/nsgo-dev/nsgo/core"
)

// Skin 是一套皮肤的全部颜色 token。
type Skin struct {
	ID     string
	Label  string
	Hint   string
	IsDark bool

	BG, BG2                                        string // 页面 / 次级底面
	Panel, Panel2                                  string // 卡片 / 卡片上的浮层
	Line                                           string
	Ink, InkDim, InkFaint                          string
	Acc, OnAcc, Acc2                               string
	Gold, Amber                                    string
	Ok, Warn, Err                                  string
	Chart1, Chart2, Chart3, Chart4, Chart5, Chart6 string
}

// Skins 是可选皮肤（顺序即设置页展示顺序）。
var Skins = []Skin{
	{
		ID: "dark", Label: "深色", Hint: "经典 Steam 深色", IsDark: true,
		BG: "#1b1e23", BG2: "#171a1f", Panel: "#22262c", Panel2: "#2b3038", Line: "#353b44",
		Ink: "#e6e9ee", InkDim: "#a7b0bd", InkFaint: "#6f7883",
		Acc: "#66c0f4", OnAcc: "#0e1621", Acc2: "#8f7bff",
		Gold: "#ffd45e", Amber: "#ff9a4a", Ok: "#6fcf7f", Warn: "#f2c94c", Err: "#eb5757",
		Chart1: "#66c0f4", Chart2: "#8f7bff", Chart3: "#6fcf7f", Chart4: "#ffd45e", Chart5: "#ff9a4a", Chart6: "#f472b6",
	},
	{
		ID: "light", Label: "浅色", Hint: "明亮界面", IsDark: false,
		BG: "#f4f6f9", BG2: "#eceff4", Panel: "#ffffff", Panel2: "#f7f9fc", Line: "#dde3ec",
		Ink: "#1b1e23", InkDim: "#4e5663", InkFaint: "#7d8794",
		Acc: "#1a6fb5", OnAcc: "#ffffff", Acc2: "#7c5cbf",
		Gold: "#b8860b", Amber: "#c2620a", Ok: "#2f9e6b", Warn: "#b8860b", Err: "#c0392b",
		Chart1: "#1a6fb5", Chart2: "#7c5cbf", Chart3: "#2f9e6b", Chart4: "#b8860b", Chart5: "#c2620a", Chart6: "#c2418f",
	},
	{
		ID: "blue", Label: "典雅蓝", Hint: "深海蓝 + 香槟金", IsDark: true,
		BG: "#0e1621", BG2: "#0a1019", Panel: "#16222f", Panel2: "#1d2c3b", Line: "#2a3d50",
		Ink: "#eaf1f9", InkDim: "#a5b8cc", InkFaint: "#6b8098",
		Acc: "#4ea8f5", OnAcc: "#08121c", Acc2: "#38c6d9",
		Gold: "#e6c877", Amber: "#f0a462", Ok: "#63cf9a", Warn: "#f2c94c", Err: "#eb5757",
		Chart1: "#4ea8f5", Chart2: "#38c6d9", Chart3: "#63cf9a", Chart4: "#e6c877", Chart5: "#f0a462", Chart6: "#7c9cf5",
	},
}

// Mode 是用户可选项（含 system）。
type Mode struct {
	ID    string
	Label string
	Hint  string
}

// Modes 是设置页展示顺序。
var Modes = []Mode{
	{ID: "dark", Label: "深色", Hint: "经典 Steam 深色"},
	{ID: "light", Label: "浅色", Hint: "明亮界面"},
	{ID: "blue", Label: "典雅蓝", Hint: "深海蓝 + 香槟金"},
	{ID: "system", Label: "跟随系统", Hint: "随系统深浅色切换"},
}

// SkinByID 返回皮肤（未知值一律回落 dark —— 不猜）。
func SkinByID(id string) Skin {
	for _, s := range Skins {
		if s.ID == id {
			return s
		}
	}
	return Skins[0]
}

// ValidMode 判断主题模式是否合法；非法值按 dark 处理。
func ValidMode(mode string) string {
	for _, m := range Modes {
		if m.ID == mode {
			return mode
		}
	}
	return "dark"
}

func color(hex string) core.Color {
	c, err := core.ParseColor(hex)
	if err != nil {
		return core.RGB(0x888888)
	}
	return c
}

func applyPalette(p *core.Palette, s Skin) {
	bg, bg2 := color(s.BG), color(s.BG2)
	panel, panel2 := color(s.Panel), color(s.Panel2)
	line := color(s.Line)
	ink, inkDim, inkFaint := color(s.Ink), color(s.InkDim), color(s.InkFaint)
	acc, onAcc, acc2 := color(s.Acc), color(s.OnAcc), color(s.Acc2)
	gold, amber := color(s.Gold), color(s.Amber)
	ok, warn, e := color(s.Ok), color(s.Warn), color(s.Err)

	p.Background, p.Surface, p.SurfaceHover, p.SurfacePressed = bg, panel, panel2, panel2
	p.Border = line
	p.Text, p.TextMuted = ink, inkDim
	p.Accent, p.AccentHover, p.AccentPressed, p.AccentText = acc, acc, acc, onAcc
	p.Danger, p.Warning, p.Success = e, warn, ok
	p.Selection = acc.Faded(0.25)
	p.Focus = acc.Faded(0.55)
	p.Scrollbar = ink.Faded(0.30)

	// 扩展 token（core.ThemeColor("gold") 等可读）。
	for name, c := range map[string]core.Color{
		"bg2": bg2, "panel": panel, "panel2": panel2, "line": line,
		"ink": ink, "inkDim": inkDim, "inkFaint": inkFaint,
		"acc": acc, "acc2": acc2, "onAcc": onAcc,
		"accSoft": acc.Faded(0.16), "accLine": acc.Faded(0.38),
		"gold": gold, "goldSoft": gold.Faded(0.16), "amber": amber,
		"ok": ok, "warn": warn, "err": e,
		"chart1": color(s.Chart1), "chart2": color(s.Chart2), "chart3": color(s.Chart3),
		"chart4": color(s.Chart4), "chart5": color(s.Chart5), "chart6": color(s.Chart6),
		"inset": bg2, "raised": panel2, "field": panel, "fieldBorder": line,
		"faint": inkFaint, "accentFill": acc, "track": ink.Faded(0.22), "knob": ink,
	} {
		p.SetColor(name, c)
	}
}

// Resolve 返回给定模式对应的主题与外观设置。
//
// 「跟随系统」用浅色/深色两套皮肤交给系统切换；
// 显式皮肤则强制外观。
func Resolve(mode string) (*core.Theme, core.Appearance) {
	mode = ValidMode(mode)
	t := core.DefaultTheme()
	t.Radius = 10
	if mode == "system" {
		applyPalette(&t.Light, SkinByID("light"))
		applyPalette(&t.Dark, SkinByID("dark"))
		return t, core.AppearanceSystem
	}
	s := SkinByID(mode)
	applyPalette(&t.Light, s)
	applyPalette(&t.Dark, s)
	if s.IsDark {
		return t, core.AppearanceDark
	}
	return t, core.AppearanceLight
}

// Swatch 返回皮肤的两色预览（设置页色块用）。
func Swatch(id string) (core.Color, core.Color) {
	s := SkinByID(id)
	if id == "system" {
		return color(SkinByID("dark").Panel), color(SkinByID("light").Panel2)
	}
	return color(s.Panel), color(s.Acc)
}
