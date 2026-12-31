// Package analytics 把会话与云端时长算成可展示的统计口径。
//
// 这里全是纯函数：不读文件、不出网，输入给定就能算出结果（可离线跑测试）。
package analytics

import (
	"sort"
	"time"

	"github.com/steamplus-kit/steam-insight/internal/session"
)

// Daily 是一个自然日的时长汇总。
type Daily struct {
	// Date 是日期（YYYY-MM-DD，UTC）。
	Date string `json:"date"`
	// Minutes 是当天总时长（分钟）。
	Minutes int `json:"minutes"`
	// Sessions 是当天的会话数。
	Sessions int `json:"sessions"`
	// Games 是当天玩过的不同游戏数。
	Games int `json:"games"`
}

// Bucket 是一段时间区间的汇总。
type Bucket struct {
	// Label 是区间标签（如 "2026-12" 或 "第 50 周"）。
	Label string `json:"label"`
	// Start 是区间起点。
	Start time.Time `json:"start"`
	// Minutes 是区间总时长（分钟）。
	Minutes int `json:"minutes"`
	// Sessions 是区间的会话数。
	Sessions int `json:"sessions"`
}

// AppStat 是单个游戏的时长统计。
type AppStat struct {
	// AppID 是应用 ID。
	AppID uint32 `json:"appid"`
	// Minutes 是总时长（分钟）。
	Minutes int `json:"minutes"`
	// Sessions 是会话数。
	Sessions int `json:"sessions"`
	// LastPlayed 是最后游玩时间。nil = 未知。
	LastPlayed *time.Time `json:"lastPlayed,omitempty"`
}

// Aggregate 按自然日聚合会话（本地时区，返回按日期升序）。
func Aggregate(sessions []session.Session) []Daily {
	return AggregateIn(sessions, time.Local)
}

// AggregateIn 按指定时区把会话按自然日聚合（返回按日期升序）。
//
// 时区显式传入：日历按用户所在时区切分，测试也能定死。
func AggregateIn(sessions []session.Session, loc *time.Location) []Daily {
	buckets := map[string]*Daily{}
	games := map[string]map[uint32]bool{}
	for _, s := range sessions {
		date := s.Start.In(loc).Format("2006-01-02")
		d, ok := buckets[date]
		if !ok {
			d = &Daily{Date: date}
			buckets[date] = d
			games[date] = map[uint32]bool{}
		}
		d.Minutes += s.Minutes()
		d.Sessions++
		games[date][s.AppID] = true
	}
	out := make([]Daily, 0, len(buckets))
	for date, d := range buckets {
		d.Games = len(games[date])
		out = append(out, *d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	return out
}

// Heatmap 返回日期 → 分钟数（画全年热力图用）。
func Heatmap(sessions []session.Session) map[string]int {
	return HeatmapIn(sessions, time.Local)
}

// HeatmapIn 返回指定时区下的日期 → 分钟数。
func HeatmapIn(sessions []session.Session, loc *time.Location) map[string]int {
	out := map[string]int{}
	for _, d := range AggregateIn(sessions, loc) {
		out[d.Date] = d.Minutes
	}
	return out
}

// HourHistogram 返回 24 个时段（0..23 点）的时长分布（分钟）。
func HourHistogram(sessions []session.Session) [24]int {
	return HourHistogramIn(sessions, time.Local)
}

// HourHistogramIn 返回指定时区下 24 个时段的时长分布（分钟）。
func HourHistogramIn(sessions []session.Session, loc *time.Location) [24]int {
	var out [24]int
	for _, s := range sessions {
		h := s.Start.In(loc).Hour()
		out[h] += s.Minutes()
	}
	return out
}

// Rank 按总时长给游戏排序（长的在前）。
func Rank(sessions []session.Session) []AppStat {
	stats := map[uint32]*AppStat{}
	for _, s := range sessions {
		st, ok := stats[s.AppID]
		if !ok {
			st = &AppStat{AppID: s.AppID}
			stats[s.AppID] = st
		}
		st.Minutes += s.Minutes()
		st.Sessions++
		if st.LastPlayed == nil || s.End.After(*st.LastPlayed) {
			t := s.End.UTC()
			st.LastPlayed = &t
		}
	}
	out := make([]AppStat, 0, len(stats))
	for _, st := range stats {
		out = append(out, *st)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Minutes != out[j].Minutes {
			return out[i].Minutes > out[j].Minutes
		}
		return out[i].AppID < out[j].AppID
	})
	return out
}

// Monthly 按月汇总（返回按月份升序）。
func Monthly(sessions []session.Session) []Bucket {
	return MonthlyIn(sessions, time.Local)
}

// MonthlyIn 按指定时区汇总月份。
func MonthlyIn(sessions []session.Session, loc *time.Location) []Bucket {
	return bucketBy(sessions, loc, func(t time.Time) string {
		return t.Format("2006-01")
	}, func(t time.Time) time.Time {
		return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, loc)
	})
}

// Weekly 按自然周汇总（周一为一周之始）。
func Weekly(sessions []session.Session) []Bucket {
	return WeeklyIn(sessions, time.Local)
}

// WeeklyIn 按指定时区汇总自然周（周一为一周之始）。
func WeeklyIn(sessions []session.Session, loc *time.Location) []Bucket {
	return bucketBy(sessions, loc, func(t time.Time) string {
		y, w := t.ISOWeek()
		return isoWeekLabel(y, w)
	}, func(t time.Time) time.Time {
		wd := (int(t.Weekday()) + 6) % 7 // 周一 = 0
		d := t.AddDate(0, 0, -wd)
		return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, loc)
	})
}

func bucketBy(sessions []session.Session, loc *time.Location, label func(time.Time) string, start func(time.Time) time.Time) []Bucket {
	buckets := map[string]*Bucket{}
	for _, s := range sessions {
		t := s.Start.In(loc)
		key := label(t)
		b, ok := buckets[key]
		if !ok {
			b = &Bucket{Label: key, Start: start(t)}
			buckets[key] = b
		}
		b.Minutes += s.Minutes()
		b.Sessions++
	}
	out := make([]Bucket, 0, len(buckets))
	for _, b := range buckets {
		out = append(out, *b)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start.Before(out[j].Start) })
	return out
}

// isoWeekLabel 生成 "2026-W50" 这样的标签。
func isoWeekLabel(year, week int) string {
	return time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC).Format("2006") + "-W" + pad2(week)
}

func pad2(v int) string {
	if v < 10 {
		return "0" + itoa(v)
	}
	return itoa(v)
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
