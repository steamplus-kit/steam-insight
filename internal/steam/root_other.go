//go:build !windows && !darwin && !linux

package steam

// platformRoots 在其他平台上没有已知位置。
func platformRoots() []string { return nil }

// platformSource 说明平台路径的来源。
func platformSource() string { return "platform" }
