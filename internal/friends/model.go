// Package friends 监控 Steam 好友的在线与游玩动态。
//
// 思路参考 astrbot_plugin_steam_status_monitor：定时轮询 Steam Web API，
// 检测状态变化并推送通知。核心是一台**会话状态机**：
//
//   - 一局游戏只有一个所有者；切到另一款游戏立即结算上一局；
//   - 同一游戏在确认窗内「假退出」不重复推结束事件；
//   - 下线也要过确认窗才算数，窗内重新上线不算下线。
//
// 数据只存本机，不登录、不上传。
package friends

import (
	"sort"
	"time"
)

// EventKind 是一条动态的类型。
type EventKind string

const (
	// EventOnline 是「上线」。
	EventOnline EventKind = "online"
	// EventOffline 是「下线」。
	EventOffline EventKind = "offline"
	// EventGameStart 是「开始玩某款游戏」。
	EventGameStart EventKind = "game_start"
	// EventGameStop 是「结束某款游戏」（切游戏也会结算上一局）。
	EventGameStop EventKind = "game_stop"
)

// Event 是一条好友动态。
type Event struct {
	// Kind 是动态类型。
	Kind EventKind `json:"kind"`
	// SteamID64 是发生动态的账号。
	SteamID64 string `json:"steamId"`
	// PersonaName 是当时的昵称。
	PersonaName string `json:"personaName,omitempty"`
	// AppID 是相关游戏的 appid（上下线时为 0）。
	AppID uint32 `json:"appid,omitempty"`
	// GameName 是游戏名（已知时）。
	GameName string `json:"gameName,omitempty"`
	// At 是发生时刻。
	At time.Time `json:"at"`
	// Duration 是这一局的时长（结束时才有）。
	Duration time.Duration `json:"duration,omitempty"`
	// Minutes 是这一局的时长（分钟，结束时才有）。
	Minutes int `json:"minutes,omitempty"`
}

// Label 返回动态的人话标题。
func (e Event) Label() string {
	name := e.PersonaName
	if name == "" {
		name = "好友"
	}
	switch e.Kind {
	case EventOnline:
		return name + " 上线了"
	case EventOffline:
		return name + " 下线了"
	case EventGameStart:
		return name + " 开始玩 " + gameLabel(e.GameName, e.AppID)
	case EventGameStop:
		if e.Minutes > 0 {
			return name + " 结束 " + gameLabel(e.GameName, e.AppID) + "（" + minutesText(e.Minutes) + "）"
		}
		return name + " 结束 " + gameLabel(e.GameName, e.AppID)
	default:
		return name + " 有动态"
	}
}

// gameLabel 返回游戏名；没有名字时退回 AppID（绝不编造名字）。
func gameLabel(name string, appid uint32) string {
	if name != "" {
		return name
	}
	return "AppID " + itoa(int(appid))
}

func minutesText(m int) string {
	if m < 60 {
		return itoa(m) + " 分钟"
	}
	h := m / 60
	rest := m % 60
	if rest == 0 {
		return itoa(h) + " 小时"
	}
	return itoa(h) + " 小时 " + itoa(rest) + " 分"
}

// Snapshot 是一个账号在某一刻的观测结果。
type Snapshot struct {
	// SteamID64 是 64 位 Steam ID。
	SteamID64 string
	// PersonaName 是昵称。
	PersonaName string
	// AvatarURL 是头像地址。
	AvatarURL string
	// Online 是是否在线。
	Online bool
	// GameID 是正在玩的 appid（0 = 没在玩）。
	GameID uint32
	// GameName 是正在玩的游戏名（已知时）。
	GameName string
	// LastLogoff 是最后下线时间。0 = 未知。
	LastLogoff int64
}

// Friend 是一个被监控的账号。
type Friend struct {
	// SteamID64 是 64 位 Steam ID。
	SteamID64 string `json:"steamId"`
	// Note 是用户给的备注名（空 = 用 Steam 昵称）。
	Note string `json:"note,omitempty"`
	// Tracked 是是否监控这个账号。
	Tracked bool `json:"tracked"`
	// AddedAt 是加入监控的时刻。
	AddedAt time.Time `json:"addedAt,omitempty"`
}

// DisplayName 返回展示名：备注优先，其次 Steam 昵称。
func (f Friend) DisplayName(fallback string) string {
	if f.Note != "" {
		return f.Note
	}
	if fallback != "" {
		return fallback
	}
	return f.SteamID64
}

// SortFriends 按 SteamID 排序（稳定的展示顺序）。
func SortFriends(list []Friend) {
	sort.SliceStable(list, func(i, j int) bool { return list[i].SteamID64 < list[j].SteamID64 })
}

// itoa 把 int 转成十进制字符串。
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
