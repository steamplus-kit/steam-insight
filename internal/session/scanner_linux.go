//go:build linux && !android

package session

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// runningProcesses 返回当前运行中进程的可执行文件路径与环境变量。
//
// Linux 下 /proc/<pid>/exe 是指向可执行文件的符号链接，
// /proc/<pid>/environ 是进程的环境（Steam 启动游戏时会注入 SteamAppId）。
func runningProcesses() ([]processInfo, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	var out []processInfo
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid <= 0 {
			continue
		}
		dir := filepath.Join("/proc", e.Name())
		target, err := os.Readlink(filepath.Join(dir, "exe"))
		if err != nil {
			continue // 权限不足或进程已退出
		}
		out = append(out, processInfo{Path: target, Env: readProcEnv(filepath.Join(dir, "environ"))})
	}
	return out, nil
}

// readProcEnv 读 /proc/<pid>/environ（KEY=VALUE 以 NUL 分隔）。
func readProcEnv(path string) map[string]string {
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return nil
	}
	out := map[string]string{}
	for _, kv := range strings.Split(string(data), "\x00") {
		if kv == "" {
			continue
		}
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		out[k] = v
	}
	return out
}
