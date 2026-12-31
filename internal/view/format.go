package view

import (
	"fmt"
	"math"
	"time"

	"github.com/steamplus-kit/steam-insight/internal/analytics"
)

const unknownText = "未知"

// Playtime 把分钟数的三态渲染成人话：nil = 未知（不是 0）。
func Playtime(min *uint64) string {
	if min == nil {
		return unknownText
	}
	return Minutes(*min)
}

// Minutes 把分钟数渲染成人话。
func Minutes(m uint64) string {
	if m < 60 {
		return fmt.Sprintf("%d 分钟", m)
	}
	h := float64(m) / 60
	if h >= 100 {
		return fmt.Sprintf("%.0f 小时", h)
	}
	return fmt.Sprintf("%.1f 小时", h)
}

// MinutesInt 把分钟数（int）渲染成人话。
func MinutesInt(m int) string {
	if m < 0 {
		return unknownText
	}
	return Minutes(uint64(m))
}

// Date 把时间渲染成日期；零值 = 未知。
func Date(t *time.Time) string {
	if t == nil || t.IsZero() {
		return unknownText
	}
	return t.Local().Format("2006-01-02")
}

// DateTime 把时间渲染成日期与时刻；零值 = 未知。
func DateTime(t *time.Time) string {
	if t == nil || t.IsZero() {
		return unknownText
	}
	return t.Local().Format("2006-01-02 15:04")
}

// DurationText 把时长渲染成人话（不足 1 分钟显示秒）。
func DurationText(d time.Duration) string {
	if d < 0 {
		return unknownText
	}
	if d < time.Minute {
		return fmt.Sprintf("%d 秒", int(d.Seconds()))
	}
	return MinutesInt(int(d.Minutes()))
}

// Percent 返回 0..1 的比例（total 为 0 时返回 0）。
func Percent(done, total uint64) float32 {
	if total == 0 {
		return 0
	}
	p := float64(done) / float64(total)
	if math.IsNaN(p) || math.IsInf(p, 0) {
		return 0
	}
	if p < 0 {
		return 0
	}
	if p > 1 {
		return 1
	}
	return float32(p)
}

// GameName 显示游戏名；没有名字时退回 AppID（绝不编造名字）。
func GameName(appid uint32, name string) string {
	if name != "" {
		return name
	}
	return fmt.Sprintf("AppID %d", appid)
}

// PlatformLabel 把云端的平台键转成展示名。
func PlatformLabel(key string) string {
	switch key {
	case "windows":
		return "Windows"
	case "mac":
		return "macOS"
	case "linux":
		return "Linux"
	case "":
		return unknownText
	default:
		return key
	}
}

// MainPlaytime 返回一个 app 的主时长：云端优先，其次本机客户端累计，最后本应用会话。
func MainPlaytime(m analytics.Merged) string {
	if m.CloudMinutes != nil {
		return Playtime(m.CloudMinutes)
	}
	if m.LibraryMinutes != nil {
		return Playtime(m.LibraryMinutes)
	}
	if m.LocalSessions > 0 {
		return MinutesInt(m.LocalMinutes)
	}
	return unknownText
}

// SubPlaytime 返回主时长的来源说明。
func SubPlaytime(m analytics.Merged) string {
	switch m.Status {
	case analytics.MergeBoth:
		return fmt.Sprintf("本机 %s · 会话 %d 次", Playtime(m.LibraryMinutes), m.LocalSessions)
	case analytics.MergeDiverged:
		return fmt.Sprintf("本机比云端多 %d 分钟", m.Delta)
	case analytics.MergeCloudOnly:
		return "只有云端累计"
	case analytics.MergeLibraryOnly:
		return "只有本机客户端累计"
	case analytics.MergeLocalOnly:
		return fmt.Sprintf("本机会话 %d 次", m.LocalSessions)
	default:
		return "没有时长数据"
	}
}
