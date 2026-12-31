package friends

import (
	"context"
	"strings"
	"time"

	"github.com/steamplus-kit/steam-insight/internal/steamapi"
)

// Poller 轮询被监控的好友，产出动态。
//
// ★ 批量查询：Steam 的 GetPlayerSummaries 一次最多 100 个 SteamID，
//
//	所以一轮只发 ceil(n/100) 个请求 —— 这也是不撞限流的关键。
type Poller struct {
	// client 是 Steam Web API 客户端。
	client *steamapi.Client
	// tracker 是会话状态机。
	tracker *Tracker
	// names 是 appid → 游戏名（从云端时长表带来的）。
	names map[uint32]string
}

// NewPoller 构造轮询器。
func NewPoller(client *steamapi.Client, tracker *Tracker, names map[uint32]string) *Poller {
	return &Poller{client: client, tracker: tracker, names: names}
}

// Query 批量查好友状态（**只发网络请求**，不碰状态机）。
//
// ★ 拆成两步是为了让调用方能在「不持锁」的情况下发网络请求，
//
//	只在推演状态机时持锁（状态机同时被轮询 goroutine 与资源 goroutine 碰到）。
func (p *Poller) Query(ctx context.Context, list []Friend) ([]Snapshot, error) {
	ids := make([]string, 0, len(list))
	for _, f := range list {
		if f.Tracked && strings.TrimSpace(f.SteamID64) != "" {
			ids = append(ids, f.SteamID64)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	players, err := p.client.PlayerSummaries(ctx, ids)
	if err != nil {
		return nil, err
	}
	snapshots := make([]Snapshot, 0, len(players))
	for _, pl := range players {
		snap := Snapshot{
			SteamID64:   pl.SteamID64,
			PersonaName: pl.PersonaName,
			AvatarURL:   pl.AvatarFullURL,
			Online:      pl.Online(),
			GameID:      pl.CurrentGame(),
			LastLogoff:  pl.LastLogoff,
		}
		if snap.GameID != 0 {
			snap.GameName = p.names[snap.GameID]
		}
		snapshots = append(snapshots, snap)
	}
	return snapshots, nil
}

// Observe 把观测喂进状态机（**只碰状态机**，不发网络请求）。
func (p *Poller) Observe(now time.Time, snapshots []Snapshot) []Event {
	return p.tracker.Observe(now, snapshots)
}

// Poll 轮询一轮，返回这一轮产生的动态（网络 + 状态机一步到位）。
//
// 只查被监控的账号；没监控的账号一次请求都不发。
func (p *Poller) Poll(ctx context.Context, now time.Time, list []Friend) ([]Event, error) {
	snapshots, err := p.Query(ctx, list)
	if err != nil {
		return nil, err
	}
	return p.Observe(now, snapshots), nil
}

// SetName 记住一个游戏名。
func (p *Poller) SetName(appid uint32, name string) {
	if p.names == nil {
		p.names = map[uint32]string{}
	}
	p.names[appid] = name
}

// PollInterval 返回建议的下次轮询间隔（智能轮询）。
//
// 参考 astrbot_plugin_steam_status_monitor 的间隔表：
// 在游戏里 1 分钟；12 分钟内 3 分钟；3 小时内 5 分钟；
// 24 小时内 10 分钟；48 小时内 20 分钟；更久 30 分钟。
//
// ★ 间隔越短越及时，但请求越多 —— 这是限流与时效的取舍。
func PollInterval(snap Snapshot, now time.Time) time.Duration {
	switch {
	case snap.GameID > 0:
		return time.Minute
	case !snap.Online:
		// 离线：按最后下线时间决定。
		if snap.LastLogoff <= 0 {
			return 30 * time.Minute
		}
		since := time.Unix(snap.LastLogoff, 0)
		switch age := now.Sub(since); {
		case age < 12*time.Minute:
			return 3 * time.Minute
		case age < 3*time.Hour:
			return 5 * time.Minute
		case age < 24*time.Hour:
			return 10 * time.Minute
		case age < 48*time.Hour:
			return 20 * time.Minute
		default:
			return 30 * time.Minute
		}
	default:
		return 3 * time.Minute
	}
}

// MinPollInterval 是轮询间隔的下限（防止把接口打爆）。
const MinPollInterval = 30 * time.Second

// MaxPollInterval 是轮询间隔的上限。
const MaxPollInterval = 30 * time.Minute

// ClampInterval 把间隔夹到 [MinPollInterval, MaxPollInterval]。
func ClampInterval(d time.Duration) time.Duration {
	if d < MinPollInterval {
		return MinPollInterval
	}
	if d > MaxPollInterval {
		return MaxPollInterval
	}
	return d
}
