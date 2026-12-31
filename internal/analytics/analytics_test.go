package analytics

import (
	"testing"
	"time"

	"github.com/steamplus-kit/steam-insight/internal/session"
	"github.com/steamplus-kit/steam-insight/internal/steam"
	"github.com/steamplus-kit/steam-insight/internal/steamapi"
)

func sess(appid uint32, y int, mo time.Month, d, h, min, dur int) session.Session {
	start := time.Date(y, mo, d, h, min, 0, 0, time.UTC)
	return session.Session{AppID: appid, Start: start, End: start.Add(time.Duration(dur) * time.Minute), Source: session.SourceProcess}
}

func TestAggregateInBucketsByDay(t *testing.T) {
	list := []session.Session{
		sess(730, 2026, 12, 30, 10, 0, 60),
		sess(730, 2026, 12, 30, 14, 0, 30),
		sess(440, 2026, 12, 31, 9, 0, 45),
	}
	daily := AggregateIn(list, time.UTC)
	if len(daily) != 2 {
		t.Fatalf("天数 = %d, want 2", len(daily))
	}
	if daily[0].Date != "2026-12-30" || daily[0].Minutes != 90 || daily[0].Sessions != 2 {
		t.Fatalf("第一天 = %+v", daily[0])
	}
	if daily[0].Games != 1 {
		t.Fatalf("第一天游戏数 = %d, want 1", daily[0].Games)
	}
	if daily[1].Date != "2026-12-31" || daily[1].Minutes != 45 {
		t.Fatalf("第二天 = %+v", daily[1])
	}
}

func TestAggregateInRespectsTimezone(t *testing.T) {
	// 23:30 UTC 在 UTC+8 是第二天。
	list := []session.Session{sess(730, 2026, 12, 30, 23, 30, 30)}
	loc := time.FixedZone("UTC+8", 8*3600)
	daily := AggregateIn(list, loc)
	if len(daily) != 1 {
		t.Fatalf("天数 = %d, want 1", len(daily))
	}
	if daily[0].Date != "2026-12-31" {
		t.Fatalf("日期 = %q, want 2026-12-31", daily[0].Date)
	}
}

func TestRankSortsByMinutes(t *testing.T) {
	list := []session.Session{
		sess(440, 2026, 12, 30, 10, 0, 30),
		sess(730, 2026, 12, 30, 10, 0, 90),
		sess(730, 2026, 12, 31, 10, 0, 30),
	}
	rank := Rank(list)
	if len(rank) != 2 {
		t.Fatalf("条目数 = %d, want 2", len(rank))
	}
	if rank[0].AppID != 730 || rank[0].Minutes != 120 || rank[0].Sessions != 2 {
		t.Fatalf("第一名 = %+v", rank[0])
	}
	if rank[1].AppID != 440 {
		t.Fatalf("第二名 = %+v", rank[1])
	}
}

func TestHourHistogram(t *testing.T) {
	list := []session.Session{
		sess(730, 2026, 12, 30, 9, 0, 60),
		sess(730, 2026, 12, 30, 9, 30, 30),
	}
	h := HourHistogramIn(list, time.UTC)
	if h[9] != 90 {
		t.Fatalf("9 点 = %d, want 90", h[9])
	}
	if h[10] != 0 {
		t.Fatalf("10 点 = %d, want 0", h[10])
	}
}

func TestMergeStatuses(t *testing.T) {
	cloud := []steamapi.OwnedGame{
		{AppID: 730, Name: "CS2", PlaytimeForever: ptrU(1000)},
		{AppID: 440, Name: "TF2", PlaytimeForever: ptrU(500)},
		{AppID: 999, Name: "OnlyCloud", PlaytimeForever: ptrU(10)},
	}
	local := []session.Session{
		sess(730, 2026, 12, 30, 10, 0, 600), // 600 分钟 ≤ 云端 1000
		sess(440, 2026, 12, 30, 10, 0, 900), // 900 > 云端 500 → 滞后
		sess(111, 2026, 12, 30, 10, 0, 60),  // 只有本机
	}

	merged := Merge(local, cloud, steam.Library{})
	byID := map[uint32]Merged{}
	for _, m := range merged {
		byID[m.AppID] = m
	}
	if len(merged) != 4 {
		t.Fatalf("合并条数 = %d, want 4", len(merged))
	}
	if byID[730].Status != MergeBoth {
		t.Fatalf("730 状态 = %q, want both", byID[730].Status)
	}
	if byID[730].Delta != -400 {
		t.Fatalf("730 差值 = %d, want -400", byID[730].Delta)
	}
	if byID[440].Status != MergeDiverged {
		t.Fatalf("440 状态 = %q, want diverged", byID[440].Status)
	}
	if byID[440].Delta != 400 {
		t.Fatalf("440 差值 = %d, want 400", byID[440].Delta)
	}
	if byID[999].Status != MergeCloudOnly {
		t.Fatalf("999 状态 = %q, want cloud_only", byID[999].Status)
	}
	if byID[111].Status != MergeLocalOnly {
		t.Fatalf("111 状态 = %q, want local_only", byID[111].Status)
	}
}

func TestMergeUnknownWhenNothingKnown(t *testing.T) {
	merged := Merge(nil, nil, steam.Library{})
	if len(merged) != 0 {
		t.Fatalf("空输入 = %d 条", len(merged))
	}
	// 云端给了但时长字段缺失 → 仍是「未知」，不能当成 0。
	merged = Merge(nil, []steamapi.OwnedGame{{AppID: 5, Name: "x"}}, steam.Library{})
	if len(merged) != 1 {
		t.Fatalf("条数 = %d, want 1", len(merged))
	}
	if merged[0].Status != MergeUnknown {
		t.Fatalf("状态 = %q, want unknown", merged[0].Status)
	}
	if merged[0].CloudMinutes != nil {
		t.Fatal("没时长就是 nil（未知 ≠ 0）")
	}
}

// 本机 Steam 客户端的累计时长（localconfig.vdf）是离线兜底：没配 API Key 时也该出现。
func TestMergeUsesLocalLibraryAsOfflineSource(t *testing.T) {
	lib := steam.Library{
		Owned: []uint32{730},
		Installed: map[uint32]steam.Manifest{
			730: {AppID: 730, Name: "Counter-Strike 2", InstallDir: "cs2"},
		},
		Playtime: map[uint32]steam.Playtime{
			730: {AppID: 730, Minutes: ptrU(1200)},
		},
	}
	merged := Merge(nil, nil, lib)
	if len(merged) != 1 {
		t.Fatalf("条数 = %d, want 1", len(merged))
	}
	m := merged[0]
	if m.Status != MergeLibraryOnly {
		t.Fatalf("状态 = %q, want library_only", m.Status)
	}
	if m.LibraryMinutes == nil || *m.LibraryMinutes != 1200 {
		t.Fatalf("本机累计 = %v, want 1200", m.LibraryMinutes)
	}
	if m.Name != "Counter-Strike 2" {
		t.Fatalf("名字 = %q", m.Name)
	}
	if m.TotalMinutes() != 1200 {
		t.Fatalf("总时长 = %d, want 1200", m.TotalMinutes())
	}
}

// 本机累计超过云端累计 → 云端滞后。
func TestMergeDetectsCloudLag(t *testing.T) {
	lib := steam.Library{
		Owned:    []uint32{730},
		Playtime: map[uint32]steam.Playtime{730: {AppID: 730, Minutes: ptrU(2000)}},
	}
	cloud := []steamapi.OwnedGame{{AppID: 730, Name: "CS2", PlaytimeForever: ptrU(1500)}}
	merged := Merge(nil, cloud, lib)
	if len(merged) != 1 {
		t.Fatalf("条数 = %d, want 1", len(merged))
	}
	if merged[0].Status != MergeDiverged {
		t.Fatalf("状态 = %q, want diverged", merged[0].Status)
	}
	if merged[0].Delta != 500 {
		t.Fatalf("差值 = %d, want 500", merged[0].Delta)
	}
}

func TestSummarize(t *testing.T) {
	cloud := []steamapi.OwnedGame{
		{AppID: 730, PlaytimeForever: ptrU(1000)},
		{AppID: 440, PlaytimeForever: ptrU(500)},
	}
	local := []session.Session{
		sess(730, 2026, 12, 30, 10, 0, 600),
		sess(440, 2026, 12, 30, 10, 0, 900),
	}
	s := Summarize(Merge(local, cloud, steam.Library{}))
	if s.CloudGames != 2 || s.CloudMinutes != 1500 {
		t.Fatalf("云端汇总 = %+v", s)
	}
	if s.LocalSessions != 2 || s.LocalMinutes != 1500 {
		t.Fatalf("本机汇总 = %+v", s)
	}
	if s.Diverged != 1 {
		t.Fatalf("滞后数 = %d, want 1", s.Diverged)
	}
}

func TestWeeklyAndMonthlyBuckets(t *testing.T) {
	list := []session.Session{
		sess(730, 2026, 12, 29, 10, 0, 60),
		sess(730, 2026, 12, 31, 10, 0, 60),
	}
	months := MonthlyIn(list, time.UTC)
	if len(months) != 1 || months[0].Label != "2026-12" || months[0].Minutes != 120 {
		t.Fatalf("月汇总 = %+v", months)
	}
	weeks := WeeklyIn(list, time.UTC)
	if len(weeks) != 1 {
		t.Fatalf("周数 = %d, want 1", len(weeks))
	}
	if weeks[0].Minutes != 120 {
		t.Fatalf("周汇总 = %+v", weeks[0])
	}
}

func ptrU(v uint64) *uint64 { return &v }
