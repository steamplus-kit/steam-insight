package analytics

import (
	"sort"
	"time"

	"github.com/steamplus-kit/steam-insight/internal/session"
	"github.com/steamplus-kit/steam-insight/internal/steam"
	"github.com/steamplus-kit/steam-insight/internal/steamapi"
)

// MergeStatus 说明一个 app 的时长数据来自哪一侧。
type MergeStatus string

const (
	// MergeUnknown 没有任何时长数据（未知 ≠ 0）。
	MergeUnknown MergeStatus = "unknown"
	// MergeCloudOnly 只有 Steam Web API 的云端累计。
	MergeCloudOnly MergeStatus = "cloud_only"
	// MergeLibraryOnly 只有本机 Steam 客户端记的累计（localconfig.vdf）。
	MergeLibraryOnly MergeStatus = "library_only"
	// MergeLocalOnly 只有本应用记的会话明细。
	MergeLocalOnly MergeStatus = "local_only"
	// MergeBoth 两边都有，且本机没有超过云端累计（正常：本机是云端的一部分）。
	MergeBoth MergeStatus = "both"
	// MergeDiverged 本机已经超过云端累计 —— 云端数据滞后。
	MergeDiverged MergeStatus = "diverged"
)

// Merged 是单个 app 的时长聚合视图。
//
// 三个来源：
//   - CloudMinutes：Steam Web API 的官方累计（跨设备、跨平台，云端同步的那一份）。
//   - LibraryMinutes：本机 Steam 客户端记的累计（localconfig.vdf，离线兜底）。
//   - LocalMinutes：本应用记的会话明细（Steam 自己不保存的那一部分）。
type Merged struct {
	// AppID 是应用 ID。
	AppID uint32 `json:"appid"`
	// Name 是游戏名（云端给的；本机没有则为空）。
	Name string `json:"name"`
	// CloudMinutes 是 Steam 官方云端累计（分钟）。nil = 没拿到。
	CloudMinutes *uint64 `json:"cloudMinutes,omitempty"`
	// LibraryMinutes 是本机 Steam 客户端记的累计（分钟）。nil = 没拿到。
	LibraryMinutes *uint64 `json:"libraryMinutes,omitempty"`
	// LocalMinutes 是本应用记的会话合计（分钟）。
	LocalMinutes int `json:"localMinutes"`
	// LocalSessions 是本应用的会话数。
	LocalSessions int `json:"localSessions"`
	// ByPlatform 是云端的分平台时长（分钟）。
	ByPlatform map[string]uint64 `json:"byPlatform,omitempty"`
	// LastPlayed 是最后游玩时间。nil = 未知。
	LastPlayed *time.Time `json:"lastPlayed,omitempty"`
	// Status 说明数据来自哪一侧。
	Status MergeStatus `json:"status"`
	// Delta 是本机累计减去云端累计的差值（分钟）。只有两边都有时才有意义。
	Delta int64 `json:"delta"`
}

// PlatformMinutes 返回云端分平台时长里非零的部分。
func (m Merged) PlatformMinutes() []struct {
	Platform string
	Minutes  uint64
} {
	names := []string{"windows", "mac", "linux"}
	out := make([]struct {
		Platform string
		Minutes  uint64
	}, 0, len(names))
	for _, n := range names {
		if v, ok := m.ByPlatform[n]; ok && v > 0 {
			out = append(out, struct {
				Platform string
				Minutes  uint64
			}{n, v})
		}
	}
	return out
}

// Merge 把三个来源合成一张表。
//
// 规则（AGENTS.md「数据口径」）：
//   - 哪边都没有 → unknown（界面显示「未知」，不是 0）。
//   - 只有一边有 → 如实标出来源。
//   - 两边都有累计 → 本机不超过云端是正常（本机是云端的一部分）；
//     本机超过云端说明云端数据滞后，标 diverged 并给出差值。
func Merge(sessions []session.Session, cloud []steamapi.OwnedGame, lib steam.Library) []Merged {
	localStats := Rank(sessions)
	localByID := make(map[uint32]AppStat, len(localStats))
	for _, st := range localStats {
		localByID[st.AppID] = st
	}
	cloudByID := make(map[uint32]steamapi.OwnedGame, len(cloud))
	for _, g := range cloud {
		cloudByID[g.AppID] = g
	}

	ids := map[uint32]bool{}
	for id := range localByID {
		ids[id] = true
	}
	for id := range cloudByID {
		ids[id] = true
	}
	for _, appid := range lib.Owned {
		ids[appid] = true
	}
	for id := range lib.Installed {
		ids[id] = true
	}
	for id := range lib.Playtime {
		ids[id] = true
	}

	out := make([]Merged, 0, len(ids))
	for id := range ids {
		m := Merged{AppID: id}
		if st, ok := localByID[id]; ok {
			m.LocalMinutes = st.Minutes
			m.LocalSessions = st.Sessions
			m.LastPlayed = st.LastPlayed
		}
		if g, ok := cloudByID[id]; ok {
			m.Name = g.Name
			m.CloudMinutes = g.PlaytimeForever
			m.ByPlatform = map[string]uint64{}
			if g.PlaytimeWindows != nil {
				m.ByPlatform["windows"] = *g.PlaytimeWindows
			}
			if g.PlaytimeMac != nil {
				m.ByPlatform["mac"] = *g.PlaytimeMac
			}
			if g.PlaytimeLinux != nil {
				m.ByPlatform["linux"] = *g.PlaytimeLinux
			}
			if g.LastPlayed != nil && (m.LastPlayed == nil || g.LastPlayed.After(*m.LastPlayed)) {
				m.LastPlayed = g.LastPlayed
			}
		}
		if pt, ok := lib.Playtime[id]; ok {
			m.LibraryMinutes = pt.Minutes
			if pt.LastPlayed != nil && (m.LastPlayed == nil || pt.LastPlayed.After(*m.LastPlayed)) {
				m.LastPlayed = pt.LastPlayed
			}
		}
		if m.Name == "" {
			if man, ok := lib.Installed[id]; ok {
				m.Name = man.Name
			}
		}
		m.Status, m.Delta = mergeStatus(m)
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool {
		li, lj := out[i].TotalMinutes(), out[j].TotalMinutes()
		if li != lj {
			return li > lj
		}
		return out[i].AppID < out[j].AppID
	})
	return out
}

// mergeStatus 判定一个 app 的状态与差值。
func mergeStatus(m Merged) (MergeStatus, int64) {
	// 本机的累计：客户端记的与本应用记的会话取较大者（会话是客户端记录的子集）。
	local := uint64(m.LocalMinutes)
	if m.LibraryMinutes != nil && *m.LibraryMinutes > local {
		local = *m.LibraryMinutes
	}
	switch {
	case m.CloudMinutes != nil && local > 0:
		delta := int64(local) - int64(*m.CloudMinutes)
		if delta > 0 {
			return MergeDiverged, delta
		}
		return MergeBoth, delta
	case m.CloudMinutes != nil:
		return MergeCloudOnly, 0
	case m.LibraryMinutes != nil:
		return MergeLibraryOnly, 0
	case m.LocalSessions > 0:
		return MergeLocalOnly, 0
	default:
		return MergeUnknown, 0
	}
}

// TotalMinutes 返回可比较的总时长（云端优先，其次本机客户端，最后本应用会话）。
func (m Merged) TotalMinutes() int {
	if m.CloudMinutes != nil {
		return int(*m.CloudMinutes)
	}
	if m.LibraryMinutes != nil {
		return int(*m.LibraryMinutes)
	}
	return m.LocalMinutes
}

// Known 返回这个 app 是否有时长数据。
func (m Merged) Known() bool { return m.Status != MergeUnknown }

// Summary 是一组合并结果的汇总。
type Summary struct {
	// CloudMinutes 是云端累计时长合计（分钟）。
	CloudMinutes uint64
	// CloudGames 是云端返回的游戏数。
	CloudGames int
	// LibraryMinutes 是本机 Steam 客户端累计时长合计（分钟）。
	LibraryMinutes uint64
	// LibraryGames 是本机客户端有时长记录的游戏数。
	LibraryGames int
	// LocalMinutes 是本应用会话时长合计（分钟）。
	LocalMinutes int
	// LocalSessions 是本应用会话总数。
	LocalSessions int
	// Games 是合并后的游戏条目数。
	Games int
	// Diverged 是「本机超过云端」的游戏数（云端滞后）。
	Diverged int
	// Unknown 是没有任何时长数据的条目数。
	Unknown int
}

// Summarize 汇总合并结果。
func Summarize(merged []Merged) Summary {
	var s Summary
	for _, m := range merged {
		s.Games++
		s.LocalMinutes += m.LocalMinutes
		s.LocalSessions += m.LocalSessions
		if m.CloudMinutes != nil {
			s.CloudGames++
			s.CloudMinutes += *m.CloudMinutes
		}
		if m.LibraryMinutes != nil {
			s.LibraryGames++
			s.LibraryMinutes += *m.LibraryMinutes
		}
		switch m.Status {
		case MergeDiverged:
			s.Diverged++
		case MergeUnknown:
			s.Unknown++
		}
	}
	return s
}
