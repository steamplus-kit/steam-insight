//go:build darwin && !ios

package session

import (
	"encoding/binary"
	"strconv"
	"syscall"
)

// runningProcesses 返回当前运行中进程的可执行文件路径与环境变量。
//
// macOS 没有 /proc：进程表走 sysctl(kern.proc.pids)，
// 进程参数走 sysctl(kern.procargs2.<pid>)。
//
// ★ Go 的 syscall 包**没有**导出 KinfoProc / SysctlKinfoProc，
//
//	所以这里走公开的 syscall.Sysctl —— 它用 CTL_SYSCTL 魔法 sysctl
//	让内核自己解析点号名字，kernels 侧认 "kern.proc.pids" 与
//	"kern.procargs2.<pid>"。
func runningProcesses() ([]processInfo, error) {
	raw, err := syscall.Sysctl("kern.proc.pids")
	if err != nil {
		return nil, err
	}
	// kern.proc.pids 是一串 int32（小端）。
	if len(raw) < 4 {
		return nil, nil
	}
	count := len(raw) / 4
	out := make([]processInfo, 0, count)
	for i := 0; i < count; i++ {
		pid := int32(binary.LittleEndian.Uint32([]byte(raw[i*4 : i*4+4])))
		if pid <= 0 {
			continue
		}
		buf, err := syscall.Sysctl("kern.procargs2." + strconv.Itoa(int(pid)))
		if err != nil {
			continue // 进程可能刚退出
		}
		argv0, env, ok := parseProcArgs([]byte(buf))
		if !ok || argv0 == "" {
			continue
		}
		out = append(out, processInfo{Path: argv0, Env: env})
	}
	return out, nil
}
