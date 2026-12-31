package session

import (
	"path/filepath"
	"runtime"
	"strings"

	"github.com/steamplus-kit/steam-insight/internal/steam"
)

// processInfo 是一个运行中进程的信息。
type processInfo struct {
	// Path 是可执行文件路径。
	Path string
	// Env 是进程环境变量（平台不支持时为 nil）。
	Env map[string]string
}

// InstallIndex 把「游戏可执行文件路径」映射回 appid。
//
// 做法：Steam 每个已安装游戏在 <库>/steamapps/common/<installdir>/ 下，
// 把这些目录做成前缀索引，再拿运行中进程的 exe 路径去前缀匹配。
// 只用本机文件，不 spawn 进程、不执行 shell。
type InstallIndex struct {
	entries []installEntry
}

type installEntry struct {
	// prefix 是归一化后的安装目录（末尾带分隔符）。
	prefix string
	// appid 是应用 ID。
	appid uint32
}

// BuildIndex 用本机库快照建索引。
func BuildIndex(lib *steam.Library) *InstallIndex {
	ix := &InstallIndex{}
	if lib == nil {
		return ix
	}
	for _, folder := range lib.Folders {
		common := filepath.Join(folder.Path, "steamapps", "common")
		for appid, m := range lib.Installed {
			if m.InstallDir == "" {
				continue
			}
			ix.entries = append(ix.entries, installEntry{
				prefix: normalizePath(filepath.Join(common, m.InstallDir)),
				appid:  appid,
			})
		}
	}
	return ix
}

// Match 用进程 exe 路径反查 appid。
//
// 前缀匹配要求路径落在安装目录**之内**（前缀后必须跟分隔符），
// 避免 "…/common/cs2old" 命中 "…/common/cs2"。
func (ix *InstallIndex) Match(exePath string) (uint32, bool) {
	if exePath == "" {
		return 0, false
	}
	norm := normalizePath(exePath)
	for _, e := range ix.entries {
		if strings.HasPrefix(norm, e.prefix+"/") {
			return e.appid, true
		}
	}
	return 0, false
}

// normalizePath 归一化路径以便跨平台比较：分隔符统一成 /，Windows 下大小写不敏感。
func normalizePath(p string) string {
	p = filepath.ToSlash(p)
	if runtime.GOOS == "windows" {
		p = strings.ToLower(p)
	}
	return p
}

// Detect 返回当前正在运行的游戏（appid → exe 路径）。
//
// 两个信号：
//  1. 进程 exe 路径落在某个已安装游戏的目录里（主信号，三平台一致）；
//  2. 进程环境里的 SteamAppId（Steam 启动游戏时注入，Linux/macOS 可读）。
//
// 扫不到的平台（如沙箱）返回空集合而不是错误 ——「未接入」与「读取失败」要分开。
func Detect(ix *InstallIndex) (map[uint32]string, error) {
	out := map[uint32]string{}
	procs, err := runningProcesses()
	if err != nil {
		return out, err
	}
	for _, p := range procs {
		if id, ok := ix.Match(p.Path); ok {
			if _, exists := out[id]; !exists {
				out[id] = p.Path
			}
			continue
		}
		// 路径对不上时退到环境变量（游戏从库外启动的情况）。
		if raw, ok := p.Env["SteamAppId"]; ok {
			if id, ok := parseAppID(raw); ok {
				if _, exists := out[id]; !exists {
					out[id] = p.Path
				}
			}
		}
	}
	return out, nil
}

// parseAppID 解析 SteamAppId 环境变量的值。
func parseAppID(raw string) (uint32, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false
	}
	var n uint64
	for _, c := range raw {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + uint64(c-'0')
		if n > 0xFFFFFFFF {
			return 0, false
		}
	}
	if n == 0 {
		return 0, false
	}
	return uint32(n), true
}
