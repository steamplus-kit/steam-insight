package session

import (
	"encoding/binary"
	"testing"
)

// KERN_PROCARGS2 的缓冲区解析（任何平台都能测）。

func TestParseProcArgs(t *testing.T) {
	// argc=2，argv = ["/Applications/Steam", "--silent"]，env 两项。
	buf := []byte{2, 0, 0, 0}
	buf = append(buf, "/Applications/Steam\x00"...)
	buf = append(buf, "--silent\x00"...)
	buf = append(buf, "SteamAppId=220\x00"...)
	buf = append(buf, "HOME=/Users/x\x00"...)
	buf = append(buf, 0)

	argv0, env, ok := parseProcArgs(buf)
	if !ok {
		t.Fatal("解析失败")
	}
	if argv0 != "/Applications/Steam" {
		t.Fatalf("argv0 = %q", argv0)
	}
	if env["SteamAppId"] != "220" {
		t.Fatalf("SteamAppId = %q, want 220", env["SteamAppId"])
	}
	if env["HOME"] != "/Users/x" {
		t.Fatalf("HOME = %q", env["HOME"])
	}
}

// 只有一个参数时，环境变量从 parts[argc] 开始。
func TestParseProcArgsEnvStartsRightAfterArgv(t *testing.T) {
	buf := []byte{1, 0, 0, 0}
	buf = append(buf, "/usr/bin/game\x00"...)
	buf = append(buf, "SteamAppId=730\x00"...)
	buf = append(buf, 0)

	argv0, env, ok := parseProcArgs(buf)
	if !ok {
		t.Fatal("解析失败")
	}
	if argv0 != "/usr/bin/game" {
		t.Fatalf("argv0 = %q", argv0)
	}
	if env["SteamAppId"] != "730" {
		t.Fatalf("SteamAppId = %q, want 730", env["SteamAppId"])
	}
}

// 坏数据不该 panic，只是不认。
func TestParseProcArgsRejectsGarbage(t *testing.T) {
	if _, _, ok := parseProcArgs(nil); ok {
		t.Fatal("空缓冲不该解析成功")
	}
	if _, _, ok := parseProcArgs([]byte{0, 0, 0, 0}); ok {
		t.Fatal("argc=0 不该解析成功")
	}
	// argc 超过实际串数 → 不认。
	buf := []byte{9, 0, 0, 0}
	buf = append(buf, "/a\x00"...)
	if _, _, ok := parseProcArgs(buf); ok {
		t.Fatal("argc 超出实际不该解析成功")
	}
}

// 小端 int32 是对的（别写错字节序）。
func TestParseProcArgsUsesLittleEndian(t *testing.T) {
	buf := make([]byte, 4)
	binary.LittleEndian.PutUint32(buf, 1)
	buf = append(buf, "/x\x00"...)
	argv0, _, ok := parseProcArgs(buf)
	if !ok || argv0 != "/x" {
		t.Fatalf("argv0 = %q ok = %v", argv0, ok)
	}
}
