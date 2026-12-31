//go:build darwin && !ios

package steam

import "path/filepath"

// platformRoots 返回 macOS 上的 Steam 位置。
//
// macOS 没有注册表；Steam 装在用户目录里（少数人用 /Applications/Steam.app）。
func platformRoots() []string {
	return []string{
		"/Applications/Steam.app/Contents/MacOS",
		"/Applications/Steam.app",
	}
}

// platformSource 说明平台路径是默认安装位置。
func platformSource() string { return "platform" }

// steamUserdataDir 返回 macOS 上的 userdata 目录（用户目录在 ~/Library/Application Support/Steam）。
func steamUserdataDir(root string) string {
	return filepath.Join(root, "userdata")
}
