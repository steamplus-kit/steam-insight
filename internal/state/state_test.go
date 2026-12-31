package state

import (
	"testing"
	"time"
)

func at(hour int) time.Time {
	return time.Date(2026, 12, 30, hour, 0, 0, 0, time.Local)
}

// 免打扰时段：起止相同 = 关闭。
func TestQuietHoursDisabled(t *testing.T) {
	if inQuietHours(0, 0, at(3)) {
		t.Fatal("起止相同应视为关闭")
	}
	if inQuietHours(-1, -1, at(3)) {
		t.Fatal("未设置应视为关闭")
	}
}

// 免打扰时段：普通区间。
func TestQuietHoursNormalRange(t *testing.T) {
	if !inQuietHours(1, 5, at(3)) {
		t.Fatal("03 点应在 1-5 点的免打扰里")
	}
	if inQuietHours(1, 5, at(6)) {
		t.Fatal("06 点不该在免打扰里")
	}
	if inQuietHours(1, 5, at(0)) {
		t.Fatal("00 点不该在免打扰里")
	}
}

// ★ 免打扰时段：跨零点（23 → 8）。
func TestQuietHoursAcrossMidnight(t *testing.T) {
	if !inQuietHours(23, 8, at(23)) {
		t.Fatal("23 点应在免打扰里")
	}
	if !inQuietHours(23, 8, at(2)) {
		t.Fatal("02 点应在免打扰里")
	}
	if !inQuietHours(23, 8, at(7)) {
		t.Fatal("07 点应在免打扰里")
	}
	if inQuietHours(23, 8, at(8)) {
		t.Fatal("08 点不该在免打扰里")
	}
	if inQuietHours(23, 8, at(12)) {
		t.Fatal("12 点不该在免打扰里")
	}
}

// 非法值按关闭处理。
func TestQuietHoursInvalidIsOff(t *testing.T) {
	if inQuietHours(24, 5, at(3)) {
		t.Fatal("非法起始小时应视为关闭")
	}
	if inQuietHours(1, 25, at(3)) {
		t.Fatal("非法结束小时应视为关闭")
	}
}

// 默认设置带好友监控与推送的默认值。
func TestDefaultSettings(t *testing.T) {
	d := DefaultSettings()
	if d.FriendPollSeconds != 60 {
		t.Fatalf("好友轮询间隔 = %d, want 60", d.FriendPollSeconds)
	}
	if !d.PushEnabled || !d.PushOnline || !d.PushOffline || !d.PushGame {
		t.Fatalf("推送默认应全开: %+v", d)
	}
	if d.FriendMonitor {
		t.Fatal("好友监控默认应关闭（要用户主动开）")
	}
}
