//go:build windows

package session

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// runningProcesses 返回当前运行中进程的可执行文件路径。
//
// 用 Toolhelp32 快照 + QueryFullProcessImageName：
// 纯 Go 调系统 API，不 spawn 进程、不执行 shell。
func runningProcesses() ([]processInfo, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snap)

	var out []processInfo
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := windows.Process32First(snap, &entry); err != nil {
		return nil, err
	}
	for {
		if p, ok := processImagePath(entry.ProcessID); ok {
			out = append(out, processInfo{Path: p})
		}
		entry.Size = uint32(unsafe.Sizeof(entry))
		if err := windows.Process32Next(snap, &entry); err != nil {
			break
		}
	}
	return out, nil
}

// processImagePath 返回进程的可执行文件路径；读不到（权限不足 / 已退出）返回 false。
func processImagePath(pid uint32) (string, bool) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "", false
	}
	defer windows.CloseHandle(h)

	buf := make([]uint16, 512)
	for attempt := 0; attempt < 3; attempt++ {
		size := uint32(len(buf))
		err := windows.QueryFullProcessImageName(h, 0, &buf[0], &size)
		if err == nil {
			return windows.UTF16ToString(buf[:size]), true
		}
		// 缓冲区不够：接口会写回需要的字符数。
		if size <= uint32(len(buf)) {
			return "", false
		}
		buf = make([]uint16, size+1)
	}
	return "", false
}
