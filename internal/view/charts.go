package view

import (
	"fmt"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"github.com/steamplus-kit/steam-insight/internal/analytics"
)

// barChart 画一组竖直柱子（每日时长 / 时段分布）。
//
// values 为空时不画任何东西（不是画空图）。
func barChart(values []int, height core.Points, tone func(int) core.Color) core.Node {
	if len(values) == 0 {
		return core.View{}
	}
	max := 0
	for _, v := range values {
		if v > max {
			max = v
		}
	}
	width := float32(100.0 / float64(len(values)))
	children := make([]core.Node, 0, len(values))
	for i, v := range values {
		h := core.Pt(1)
		if max > 0 && v > 0 {
			h = core.Pct(float32(v) / float32(max) * 100)
		}
		children = append(children, core.View{
			Style: core.Style{
				Width:        core.Pct(width),
				Height:       h,
				Background:   tone(i),
				CornerRadius: 2,
			},
		})
	}
	return core.View{
		Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignEnd, Gap: 2,
			Height: core.Pt(height), Width: core.Pct(100),
			Background: colLine().Faded(0.5), CornerRadius: 6,
			Padding: core.Symmetric(2, 4),
		},
		Children: children,
	}
}

// heatColor 按强度给热力图上色。
func heatColor(v, max int) core.Color {
	if v <= 0 {
		return colLine().Faded(0.6)
	}
	if max <= 0 {
		return colAccSoft()
	}
	ratio := float32(v) / float32(max)
	switch {
	case ratio >= 0.75:
		return colAccent
	case ratio >= 0.5:
		return colAccent.Faded(0.35)
	case ratio >= 0.25:
		return colAccent.Faded(0.6)
	default:
		return colAccent.Faded(0.8)
	}
}

// heatmap 画日历热力图（最近 weeks 周，周一在最上）。
func heatmap(heat map[string]int, end time.Time, weeks int) core.Node {
	if weeks <= 0 {
		weeks = 26
	}
	end = end.UTC()
	// 本周一。
	wd := (int(end.Weekday()) + 6) % 7
	thisMonday := end.AddDate(0, 0, -wd)

	max := 0
	for _, v := range heat {
		if v > max {
			max = v
		}
	}

	columns := make([][]core.Node, 0, weeks)
	for w := weeks - 1; w >= 0; w-- {
		col := make([]core.Node, 0, 7)
		for d := 0; d < 7; d++ {
			day := thisMonday.AddDate(0, 0, -7*w+d)
			key := day.Format("2006-01-02")
			v := heat[key]
			col = append(col, core.View{
				Style: core.Style{Width: core.Pt(heatCell), Height: core.Pt(heatCell), CornerRadius: 2, Background: heatColor(v, max)},
				Label: fmt.Sprintf("%s %s", key, MinutesInt(v)),
			})
		}
		columns = append(columns, col)
	}

	rows := make([]core.Node, 0, 7)
	for d := 0; d < 7; d++ {
		row := make([]core.Node, 0, weeks)
		for w := 0; w < weeks; w++ {
			row = append(row, columns[w][d])
		}
		rows = append(rows, core.View{Style: core.Style{Direction: core.Row, Gap: heatGap}, Children: row})
	}
	return core.View{
		Style:    core.Style{Gap: heatGap, AlignItems: core.AlignStart},
		Children: rows,
	}
}

// heatLegend 是热力图的「少 → 多」图例。
func heatLegend(max int) core.Node {
	swatches := []core.Node{}
	for _, r := range []float32{0, 0.2, 0.45, 0.7, 1} {
		swatches = append(swatches, core.View{
			Style: core.Style{Width: core.Pt(heatCell), Height: core.Pt(heatCell), CornerRadius: 2, Background: heatColor(int(float32(max)*r), max)},
		})
	}
	return core.HStack(core.Style{Gap: sp1, AlignItems: core.AlignCenter},
		txt("少", fs2xs, core.FontWeightNormal, colFaint()),
		core.HStack(core.Style{Gap: 2}, swatches...),
		txt("多", fs2xs, core.FontWeightNormal, colFaint()),
	)
}

// rankRow 是排行条的一行。
type rankRow struct {
	// Label 是名字。
	Label string
	// Value 是分钟数。
	Value int
	// Sub 是右侧补充说明。
	Sub string
}

// rankBars 画横向排行条（最长的按比例画满）。
func rankBars(rows []rankRow, tone func(int) core.Color) core.Node {
	if len(rows) == 0 {
		return core.View{}
	}
	max := 0
	for _, r := range rows {
		if r.Value > max {
			max = r.Value
		}
	}
	out := make([]core.Node, 0, len(rows))
	for i, r := range rows {
		out = append(out, core.VStack(core.Style{Gap: 2},
			core.HStack(core.Style{Gap: sp2, AlignItems: core.AlignCenter},
				core.Text{Content: r.Label, MaxLines: 1, Style: core.Style{
					FontSize: fsBase, Color: colInk(), FlexGrow: 1, FlexShrink: core.Shrink(1),
				}},
				txt(MinutesInt(r.Value), fsSm, core.FontWeightMedium, colMuted),
			),
			progressBar(Percent(uint64(r.Value), uint64(max)), tone(i)),
			core.Text{Content: r.Sub, Style: core.Style{FontSize: fs2xs, Color: colFaint()}},
		))
	}
	return core.VStack(core.Style{Gap: sp3}, out...)
}

// appRankRows 把排行统计转成可画的行。
func appRankRows(stats []analytics.AppStat, nameOf func(uint32) string) []rankRow {
	out := make([]rankRow, 0, len(stats))
	for _, st := range stats {
		out = append(out, rankRow{
			Label: nameOf(st.AppID),
			Value: st.Minutes,
			Sub:   fmt.Sprintf("%d 次会话 · 最后 %s", st.Sessions, Date(st.LastPlayed)),
		})
	}
	return out
}
