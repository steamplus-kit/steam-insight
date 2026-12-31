//go:build linux && !android

package steam

import (
	"os"
	"path/filepath"
)

// platformRoots 返回 Linux 上的 Steam 位置。
//
// 原生、Flatpak（~/.var/app/com.valvesoftware.Steam）与 Snap 三种布局都覆盖。
func platformRoots() []string {
	var out []string
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		out = append(out,
			filepath.Join(home, ".local", "share", "Steam"),
			filepath.Join(home, ".var", "app", "com.valvesoftware.Steam", ".local", "share", "Steam"),
			filepath.Join(home, ".steam", "steam"),
			filepath.Join(home, "snap", "steam", "common", ".local", "share", "Steam"),
		)
	}
	out = append(out,
		"/usr/local/share/Steam",
		"/usr/share/Steam",
	)
	return out
}

// platformSource 说明平台路径是默认安装位置。
func platformSource() string { return "platform" }
