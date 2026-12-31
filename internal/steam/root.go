package steam

import (
	"os"
	"path/filepath"
	"strings"
)

// Root 描述 Steam 客户端的安装位置与它的来源。
type Root struct {
	// Path 是 Steam 根目录（含 steamapps / userdata 的那一层）。
	Path string
	// Source 说明这个路径是怎么找到的：env / registry / platform / default。
	Source string
	// Candidates 是探测到的全部候选路径（按可信度排序，第一个是 Path 的来源）。
	Candidates []string
}

// ErrRootNotFound 表示没有找到 Steam 根目录。
type ErrRootNotFound struct {
	// Checked 是已经试过的路径。
	Checked []string
}

func (e *ErrRootNotFound) Error() string {
	if len(e.Checked) == 0 {
		return "steam: 没有找到 Steam 根目录"
	}
	return "steam: 没有找到 Steam 根目录（试过 " + strings.Join(e.Checked, "、") + "）"
}

// DetectRoot 探测 Steam 根目录。
//
// 顺序：STEAM_ROOT 环境变量 → 平台注册表/默认路径 → 用户目录下的常见位置。
// 判据是「目录里同时有 steamapps 与 userdata」，只看目录存在不算数。
func DetectRoot() (Root, error) {
	var checked []string

	if env := strings.TrimSpace(os.Getenv("STEAM_ROOT")); env != "" {
		checked = append(checked, env)
		if ok, _ := looksLikeRoot(env); ok {
			return Root{Path: env, Source: "env", Candidates: []string{env}}, nil
		}
	}

	for _, p := range platformRoots() {
		checked = append(checked, p)
		if ok, _ := looksLikeRoot(p); ok {
			return Root{Path: p, Source: platformSource(), Candidates: append([]string{p}, checked...)}, nil
		}
	}

	for _, p := range userRoots() {
		checked = append(checked, p)
		if ok, _ := looksLikeRoot(p); ok {
			return Root{Path: p, Source: "user", Candidates: append([]string{p}, checked...)}, nil
		}
	}

	return Root{}, &ErrRootNotFound{Checked: checked}
}

// looksLikeRoot 判断一个目录是不是 Steam 根。
//
// 判据：steamapps 与 userdata 都在（只有 steamapps 的可能是空壳目录）。
func looksLikeRoot(path string) (bool, error) {
	if strings.TrimSpace(path) == "" {
		return false, nil
	}
	apps, err := os.Stat(filepath.Join(path, "steamapps"))
	if err != nil || !apps.IsDir() {
		return false, err
	}
	user, err := os.Stat(filepath.Join(path, "userdata"))
	if err != nil || !user.IsDir() {
		return false, err
	}
	return true, nil
}

// userRoots 返回用户目录下的常见 Steam 位置（按可信度排序）。
func userRoots() []string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil
	}
	return []string{
		filepath.Join(home, ".steam", "steam"),
		filepath.Join(home, ".local", "share", "Steam"),
		filepath.Join(home, ".var", "app", "com.valvesoftware.Steam", ".local", "share", "Steam"),
		filepath.Join(home, "Library", "Application Support", "Steam"),
	}
}
