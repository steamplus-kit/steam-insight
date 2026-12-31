// Package session 记录「每次玩了多久」——Steam 客户端自己不保存的会话历史。
//
// 数据只存本机（JSONL 文件），不上传、不登录。
package session

import (
	"sort"
	"time"
)

// Source 说明一个会话的来源。
type Source string

const (
	// SourceProcess 是本机进程扫描发现的会话。
	SourceProcess Source = "process"
	// SourceAPI 是 Steam Web API 报告的「正在玩」推断出的会话。
	SourceAPI Source = "api"
	// SourceManual 是用户手动补录的会话。
	SourceManual Source = "manual"
)

// Session 是一次游玩会话。
type Session struct {
	// AppID 是游戏的应用 ID。
	AppID uint32 `json:"appid"`
	// Start 是开始时间（UTC）。
	Start time.Time `json:"start"`
	// End 是结束时间（UTC）。
	End time.Time `json:"end"`
	// Source 说明这个会话怎么来的。
	Source Source `json:"source"`
	// Note 是用户备注（可空）。
	Note string `json:"note,omitempty"`
}

// Minutes 返回会话时长（分钟，向下取整；不足 1 分钟记 0）。
func (s Session) Minutes() int {
	d := s.End.Sub(s.Start)
	if d < 0 {
		return 0
	}
	return int(d.Minutes())
}

// Duration 返回会话时长。
func (s Session) Duration() time.Duration { return s.End.Sub(s.Start) }

// Date 返回会话所在自然日（UTC）。
func (s Session) Date() string { return s.Start.UTC().Format("2006-01-02") }

// SortByStart 按开始时间排序（新的在前）。
func SortByStart(list []Session) {
	sort.SliceStable(list, func(i, j int) bool { return list[i].Start.After(list[j].Start) })
}

// Tracker 把「现在在跑什么」变成会话记录。
//
// 状态机：新 appid 出现 → 开一个会话；appid 消失 → 结束会话并产出记录；
// 短于 MinMinutes 的会话丢弃（默认 1 分钟，避免误触产生的噪声）。
type Tracker struct {
	// open 是进行中的会话（appid → 开始时间）。
	open map[uint32]time.Time
	// MinMinutes 是要记录的最短会话时长（分钟）。0 时按 1 分钟算。
	MinMinutes int
	// Source 是新会话的来源标记。
	Source Source
}

// NewTracker 构造追踪器（open 可以是上一轮留下的未结束会话）。
func NewTracker(open map[uint32]time.Time, source Source) *Tracker {
	if open == nil {
		open = map[uint32]time.Time{}
	}
	return &Tracker{open: open, Source: source}
}

func (t *Tracker) minMinutes() int {
	if t.MinMinutes <= 0 {
		return 1
	}
	return t.MinMinutes
}

// Open 返回进行中的会话（副本）。
func (t *Tracker) Open() map[uint32]time.Time {
	out := make(map[uint32]time.Time, len(t.open))
	for k, v := range t.open {
		out[k] = v
	}
	return out
}

// Observe 比对当前在跑的游戏，返回本次结束的会话。
//
// running 是 appid → 可执行文件路径（路径只用于展示，不入日志）。
func (t *Tracker) Observe(now time.Time, running map[uint32]string) []Session {
	if t.open == nil {
		t.open = map[uint32]time.Time{}
	}
	var closed []Session
	for id, start := range t.open {
		if _, still := running[id]; still {
			continue
		}
		delete(t.open, id)
		if int(now.Sub(start).Minutes()) < t.minMinutes() {
			continue // 太短，丢弃
		}
		closed = append(closed, Session{
			AppID:  id,
			Start:  start.UTC(),
			End:    now.UTC(),
			Source: t.Source,
		})
	}
	for id := range running {
		if _, ok := t.open[id]; !ok {
			t.open[id] = now.UTC()
		}
	}
	sort.SliceStable(closed, func(i, j int) bool { return closed[i].Start.After(closed[j].Start) })
	return closed
}
