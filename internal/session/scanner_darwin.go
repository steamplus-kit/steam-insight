//go:build darwin && !ios

package session

import (
	"encoding/binary"
	"strconv"
	"strings"
	"syscall"
)

// runningProcesses 返回当前运行中进程的可执行文件路径与环境变量。
//
// macOS 没有 /proc：进程表走 sysctl(KERN_PROC_ALL)，
// 进程参数走 sysctl(KERN_PROCARGS2)。
func runningProcesses() ([]processInfo, error) {
	procs := make([]syscall.KinfoProc, 4096)
	n, err := syscall.SysctlKinfoProc("kern.proc.all", procs)
	if err != nil {
		return nil, err
	}
	procs = procs[:n]

	var out []processInfo
	for i := range procs {
		pid := procs[i].Proc.P_pid
		if pid <= 0 {
			continue
		}
		buf, err := syscall.Sysctl("kern.procargs2." + strconv.Itoa(int(pid)))
		if err != nil {
			continue
		}
		argv0, env, ok := parseProcArgs([]byte(buf))
		if !ok || argv0 == "" {
			continue
		}
		out = append(out, processInfo{Path: argv0, Env: env})
	}
	return out, nil
}

// parseProcArgs 解析 KERN_PROCARGS2 的缓冲区。
//
// 布局：4 字节 int32 argc；随后是 argc 个以 NUL 结尾的参数串；
// 再一个空串结束参数区；之后是环境变量（KEY=VALUE\0）。
func parseProcArgs(buf []byte) (argv0 string, env map[string]string, ok bool) {
	if len(buf) < 4 {
		return "", nil, false
	}
	argc := int(int32(binary.LittleEndian.Uint32(buf[:4])))
	if argc <= 0 {
		return "", nil, false
	}
	parts := splitNUL(buf[4:])
	if argc > len(parts) {
		return "", nil, false
	}
	env = map[string]string{}
	for _, kv := range parts[argc+1:] {
		if kv == "" {
			continue
		}
		k, v, found := strings.Cut(kv, "=")
		if !found {
			continue
		}
		env[k] = v
	}
	return parts[0], env, true
}

// splitNUL 按 NUL 切分并丢掉空段（末尾的空段是 argv 的结束标记）。
func splitNUL(b []byte) []string {
	var out []string
	start := 0
	for i := 0; i < len(b); i++ {
		if b[i] != 0 {
			continue
		}
		if i > start {
			out = append(out, string(b[start:i]))
		}
		start = i + 1
	}
	return out
}
