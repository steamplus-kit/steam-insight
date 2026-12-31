package steam

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// 跨语言共享的解析向量：Go 与 TypeScript（web/）两侧读**同一份**文件。
//
// ★ 口径改了一边没改另一边 → 门禁立刻变红。
//
//	文件在仓库根的 contracts/steam-cases.json。
type contractCases struct {
	VdfParse []struct {
		Name   string `json:"name"`
		Input  string `json:"input"`
		Expect struct {
			TopLevelKeys []string          `json:"topLevelKeys"`
			Path         string            `json:"path"`
			Value        string            `json:"value"`
			ChildCount   map[string]int    `json:"childCount"`
			LeafValue    map[string]string `json:"leafValue"`
		} `json:"expect"`
	} `json:"vdfParse"`

	LibraryFolders []struct {
		Name   string `json:"name"`
		Input  string `json:"input"`
		Expect struct {
			Folders []struct {
				Path string   `json:"path"`
				Apps []uint32 `json:"apps"`
			} `json:"folders"`
		} `json:"expect"`
	} `json:"libraryFolders"`

	LoginUsers []struct {
		Name   string `json:"name"`
		Input  string `json:"input"`
		Expect struct {
			Users []struct {
				SteamID64   string `json:"steamId64"`
				AccountName string `json:"accountName"`
				PersonaName string `json:"personaName"`
				MostRecent  bool   `json:"mostRecent"`
				AccountID32 string `json:"accountId32"`
			} `json:"users"`
		} `json:"expect"`
	} `json:"loginUsers"`

	LocalConfig []struct {
		Name   string `json:"name"`
		Input  string `json:"input"`
		Expect struct {
			Apps map[string]struct {
				PlaytimeMinutes *uint64 `json:"playtimeMinutes"`
				LastPlayedUnix  *int64  `json:"lastPlayedUnix"`
			} `json:"apps"`
		} `json:"expect"`
	} `json:"localConfig"`

	AppManifest []struct {
		Name   string `json:"name"`
		Input  string `json:"input"`
		Expect struct {
			AppID          uint32 `json:"appId"`
			Name           string `json:"name"`
			InstallDir     string `json:"installDir"`
			SizeOnDisk     uint64 `json:"sizeOnDisk"`
			LastPlayedUnix *int64 `json:"lastPlayedUnix"`
		} `json:"expect"`
	} `json:"appManifest"`
}

// loadContract 读共享向量。
func loadContract(t *testing.T) contractCases {
	t.Helper()
	path := filepath.Join("..", "..", "contracts", "steam-cases.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读不到共享向量 %s：%v", path, err)
	}
	var c contractCases
	if err := json.Unmarshal(data, &c); err != nil {
		t.Fatalf("解析共享向量：%v", err)
	}
	return c
}

// vdfPath 按点号路径取值（"libraryfolders/0/path"）。
//
// 段尾可带 [n]（1 基）表示同名键的第 n 个 —— VDF 允许重复键，
// 不带下标只能拿到第一个。
func vdfPath(root *VNode, path string) *VNode {
	cur := root
	for _, seg := range strings.Split(path, "/") {
		if cur == nil {
			return nil
		}
		key, occ := seg, 1
		if i := strings.Index(seg, "["); i >= 0 {
			key = seg[:i]
			n, err := strconv.Atoi(strings.TrimSuffix(seg[i+1:], "]"))
			if err != nil {
				return nil
			}
			occ = n
		}
		matches := cur.ChildAll(key)
		if occ < 1 || occ > len(matches) {
			return nil
		}
		cur = matches[occ-1]
	}
	return cur
}

func TestContractVDFParse(t *testing.T) {
	c := loadContract(t)
	if len(c.VdfParse) == 0 {
		t.Fatal("共享向量里没有 vdfParse 用例")
	}
	for _, tc := range c.VdfParse {
		t.Run(tc.Name, func(t *testing.T) {
			root, err := ParseVDF([]byte(tc.Input))
			if err != nil {
				t.Fatalf("ParseVDF: %v", err)
			}
			if len(root.Children) != len(tc.Expect.TopLevelKeys) {
				t.Fatalf("顶层键数 = %d, want %d", len(root.Children), len(tc.Expect.TopLevelKeys))
			}
			for i, k := range tc.Expect.TopLevelKeys {
				if root.Children[i].Key != k {
					t.Fatalf("顶层键[%d] = %q, want %q", i, root.Children[i].Key, k)
				}
			}
			if tc.Expect.Path != "" {
				node := vdfPath(root, tc.Expect.Path)
				if node == nil {
					t.Fatalf("路径 %s 不存在", tc.Expect.Path)
				}
				if node.Value != tc.Expect.Value {
					t.Fatalf("%s = %q, want %q", tc.Expect.Path, node.Value, tc.Expect.Value)
				}
			}
			for path, want := range tc.Expect.ChildCount {
				node := vdfPath(root, path)
				if node == nil {
					t.Fatalf("路径 %s 不存在", path)
				}
				if len(node.Children) != want {
					t.Fatalf("%s 的子节点数 = %d, want %d", path, len(node.Children), want)
				}
			}
			for path, want := range tc.Expect.LeafValue {
				node := vdfPath(root, path)
				if node == nil {
					t.Fatalf("路径 %s 不存在", path)
				}
				if node.Value != want {
					t.Fatalf("%s = %q, want %q", path, node.Value, want)
				}
			}
		})
	}
}

func TestContractLibraryFolders(t *testing.T) {
	c := loadContract(t)
	for _, tc := range c.LibraryFolders {
		t.Run(tc.Name, func(t *testing.T) {
			got, err := ParseLibraryFolders([]byte(tc.Input))
			if err != nil {
				t.Fatalf("ParseLibraryFolders: %v", err)
			}
			if len(got) != len(tc.Expect.Folders) {
				t.Fatalf("库数 = %d, want %d", len(got), len(tc.Expect.Folders))
			}
			for i, want := range tc.Expect.Folders {
				if got[i].Path != want.Path {
					t.Fatalf("库[%d] 路径 = %q, want %q", i, got[i].Path, want.Path)
				}
				if len(got[i].Apps) != len(want.Apps) {
					t.Fatalf("库[%d] app 数 = %d, want %d", i, len(got[i].Apps), len(want.Apps))
				}
				for j, appid := range want.Apps {
					if got[i].Apps[j] != appid {
						t.Fatalf("库[%d] app[%d] = %d, want %d", i, j, got[i].Apps[j], appid)
					}
				}
			}
		})
	}
}

func TestContractLoginUsers(t *testing.T) {
	c := loadContract(t)
	for _, tc := range c.LoginUsers {
		t.Run(tc.Name, func(t *testing.T) {
			got, err := ParseLoginUsers([]byte(tc.Input))
			if err != nil {
				t.Fatalf("ParseLoginUsers: %v", err)
			}
			if len(got) != len(tc.Expect.Users) {
				t.Fatalf("账号数 = %d, want %d", len(got), len(tc.Expect.Users))
			}
			for i, want := range tc.Expect.Users {
				g := got[i]
				if g.SteamID64 != want.SteamID64 || g.AccountName != want.AccountName ||
					g.PersonaName != want.PersonaName || g.MostRecent != want.MostRecent ||
					g.AccountID32 != want.AccountID32 {
					t.Fatalf("账号[%d] = %+v, want %+v", i, g, want)
				}
			}
		})
	}
}

func TestContractLocalConfig(t *testing.T) {
	c := loadContract(t)
	for _, tc := range c.LocalConfig {
		t.Run(tc.Name, func(t *testing.T) {
			got, err := ParseLocalConfig([]byte(tc.Input))
			if err != nil {
				t.Fatalf("ParseLocalConfig: %v", err)
			}
			if len(got) != len(tc.Expect.Apps) {
				t.Fatalf("条目数 = %d, want %d", len(got), len(tc.Expect.Apps))
			}
			for appid, want := range tc.Expect.Apps {
				entry, ok := got[uint32(mustAtoi(t, appid))]
				if !ok {
					t.Fatalf("缺 appid %s", appid)
				}
				// ★ 未知时长必须是 nil（未知 ≠ 0）—— 两侧口径一致的关键。
				if (entry.Minutes == nil) != (want.PlaytimeMinutes == nil) {
					t.Fatalf("appid %s 的时长 nil 性 = %v, want %v", appid, entry.Minutes == nil, want.PlaytimeMinutes == nil)
				}
				if entry.Minutes != nil && *entry.Minutes != *want.PlaytimeMinutes {
					t.Fatalf("appid %s 的时长 = %d, want %d", appid, *entry.Minutes, *want.PlaytimeMinutes)
				}
				if (entry.LastPlayed == nil) != (want.LastPlayedUnix == nil) {
					t.Fatalf("appid %s 的最后游玩 nil 性 = %v, want %v", appid, entry.LastPlayed == nil, want.LastPlayedUnix == nil)
				}
				if entry.LastPlayed != nil {
					got := entry.LastPlayed.Unix()
					if got != *want.LastPlayedUnix {
						t.Fatalf("appid %s 的最后游玩 = %d, want %d", appid, got, *want.LastPlayedUnix)
					}
				}
			}
		})
	}
}

func TestContractAppManifest(t *testing.T) {
	c := loadContract(t)
	for _, tc := range c.AppManifest {
		t.Run(tc.Name, func(t *testing.T) {
			got, err := ParseManifest([]byte(tc.Input))
			if err != nil {
				t.Fatalf("ParseManifest: %v", err)
			}
			w := tc.Expect
			if got.AppID != w.AppID || got.Name != w.Name || got.InstallDir != w.InstallDir || got.SizeOnDisk != w.SizeOnDisk {
				t.Fatalf("清单 = %+v, want %+v", got, w)
			}
			if (got.LastPlayed == nil) != (w.LastPlayedUnix == nil) {
				t.Fatalf("最后游玩 nil 性 = %v, want %v", got.LastPlayed == nil, w.LastPlayedUnix == nil)
			}
			if got.LastPlayed != nil && got.LastPlayed.Unix() != *w.LastPlayedUnix {
				t.Fatalf("最后游玩 = %d, want %d", got.LastPlayed.Unix(), *w.LastPlayedUnix)
			}
		})
	}
}

// mustAtoi 把字符串转成整数（测试用）。
func mustAtoi(t *testing.T, s string) int {
	t.Helper()
	n, err := strconv.Atoi(s)
	if err != nil {
		t.Fatalf("atoi(%q): %v", s, err)
	}
	return n
}
