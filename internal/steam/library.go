package steam

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// SteamID64Base 是 SteamID64 的基数：账号序号（account id）= SteamID64 - 该值。
const SteamID64Base uint64 = 76561197960265728

// LibraryFolder 是一个 Steam 库目录。
type LibraryFolder struct {
	// Path 是库目录（含 steamapps）。
	Path string
	// Apps 是这个库里登记的 appid。
	Apps []uint32
}

// Account 是本机登录过的 Steam 账号。
type Account struct {
	// SteamID64 是 64 位 Steam ID。
	SteamID64 string
	// AccountName 是登录名。
	AccountName string
	// PersonaName 是昵称。
	PersonaName string
	// MostRecent 表示这是最近使用的账号。
	MostRecent bool
	// AccountID32 是账号序号（userdata 目录名）。
	AccountID32 string
}

// AccountID returns the account's 32-bit id, the userdata directory name.
func (a Account) AccountID() string { return a.AccountID32 }

// Playtime 是单个 app 的本机游玩记录。
type Playtime struct {
	// AppID 是应用 ID。
	AppID uint32
	// Minutes 是累计时长（分钟）。nil = 本机没有这条记录（未知 ≠ 0）。
	Minutes *uint64
	// LastPlayed 是最后游玩时间。nil = 未知。
	LastPlayed *time.Time
}

// Manifest 是 steamapps/appmanifest_<appid>.acf 里的安装状态。
type Manifest struct {
	// AppID 是应用 ID。
	AppID uint32
	// Name 是本机记录的游戏名（英文名）。
	Name string
	// InstallDir 是 steamapps/common 下的安装目录名。
	InstallDir string
	// LastPlayed 是清单里的最后游玩时间。nil = 未知。
	LastPlayed *time.Time
	// SizeOnDisk 是磁盘占用（字节）。0 = 未知。
	SizeOnDisk uint64
	// StateFlags 是 Steam 的安装状态位。
	StateFlags uint64
}

// Library 是本机 Steam 的整体快照。
type Library struct {
	// Root 是 Steam 根目录。
	Root string
	// Folders 是所有库目录。
	Folders []LibraryFolder
	// Accounts 是本机登录过的账号。
	Accounts []Account
	// Active 是最近使用的账号（没有则为零值）。
	Active Account
	// Installed 是已安装游戏的清单（按 appid 索引）。
	Installed map[uint32]Manifest
	// Playtime 是当前账号的本机游玩记录（按 appid 索引）。
	//
	// 只包含 localconfig.vdf 里出现过的条目：没出现 = 未知，
	// 绝不补 0（AGENTS.md「拿不到就是 nil」）。
	Playtime map[uint32]Playtime
	// Owned 是所有库登记的 appid（含未安装的）。
	Owned []uint32
	// Notes 记录读取过程中的部分失败（某个文件读不到不等于整体失败）。
	Notes []string
}

// AppIDs 返回库里登记的所有 appid（升序）。
func (l *Library) AppIDs() []uint32 {
	out := append([]uint32(nil), l.Owned...)
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// ParseLibraryFolders 解析 config/libraryfolders.vdf。
func ParseLibraryFolders(data []byte) ([]LibraryFolder, error) {
	root, err := ParseVDF(data)
	if err != nil {
		return nil, err
	}
	node := root.Child("libraryfolders")
	if node == nil {
		return nil, fmt.Errorf("steam: libraryfolders.vdf 缺少 libraryfolders 节点")
	}
	var out []LibraryFolder
	for _, folder := range node.Children {
		path, ok := folder.Str("path")
		if !ok || strings.TrimSpace(path) == "" {
			continue
		}
		f := LibraryFolder{Path: strings.TrimSpace(path)}
		if apps := folder.Child("apps"); apps != nil {
			for _, app := range apps.Children {
				if id, err := strconv.ParseUint(app.Key, 10, 32); err == nil {
					f.Apps = append(f.Apps, uint32(id))
				}
			}
		}
		out = append(out, f)
	}
	return out, nil
}

// ParseLoginUsers 解析 config/loginusers.vdf。
func ParseLoginUsers(data []byte) ([]Account, error) {
	root, err := ParseVDF(data)
	if err != nil {
		return nil, err
	}
	users := root.Child("users")
	if users == nil {
		return nil, fmt.Errorf("steam: loginusers.vdf 缺少 users 节点")
	}
	var out []Account
	for _, u := range users.Children {
		id, err := strconv.ParseUint(u.Key, 10, 64)
		if err != nil {
			continue
		}
		acct := Account{SteamID64: u.Key}
		if v, ok := u.Str("AccountName"); ok {
			acct.AccountName = v
		}
		if v, ok := u.Str("PersonaName"); ok {
			acct.PersonaName = v
		}
		if v, ok := u.Uint("MostRecent"); ok {
			acct.MostRecent = v != 0
		}
		if id >= SteamID64Base {
			acct.AccountID32 = strconv.FormatUint(id-SteamID64Base, 10)
		}
		out = append(out, acct)
	}
	return out, nil
}

// ParseLocalConfig 解析 userdata/<acct32>/config/localconfig.vdf 里的游玩记录。
//
// 路径：UserLocalConfigStore → Software → Valve → Steam → apps → <appid> →
// {Playtime(分钟), LastPlayed(unix 秒)}。
func ParseLocalConfig(data []byte) (map[uint32]Playtime, error) {
	root, err := ParseVDF(data)
	if err != nil {
		return nil, err
	}
	apps := root.Path("UserLocalConfigStore", "Software", "Valve", "Steam", "apps")
	if apps == nil {
		return map[uint32]Playtime{}, nil // 没有这个节点 = 本机没有记录（不是错误）
	}
	out := map[uint32]Playtime{}
	for _, app := range apps.Children {
		id, err := strconv.ParseUint(app.Key, 10, 32)
		if err != nil {
			continue
		}
		entry := Playtime{AppID: uint32(id)}
		if v, ok := app.Uint("Playtime"); ok {
			m := v
			entry.Minutes = &m
		}
		if v, ok := app.Uint("LastPlayed"); ok && v > 0 {
			t := time.Unix(int64(v), 0).UTC()
			entry.LastPlayed = &t
		}
		out[uint32(id)] = entry
	}
	return out, nil
}

// ParseManifest 解析 steamapps/appmanifest_<appid>.acf。
func ParseManifest(data []byte) (Manifest, error) {
	root, err := ParseVDF(data)
	if err != nil {
		return Manifest{}, err
	}
	state := root.Child("AppState")
	if state == nil {
		return Manifest{}, fmt.Errorf("steam: appmanifest 缺少 AppState 节点")
	}
	m := Manifest{}
	if v, ok := state.Uint("appid"); ok {
		m.AppID = uint32(v)
	}
	if v, ok := state.Str("name"); ok {
		m.Name = v
	}
	if v, ok := state.Str("installdir"); ok {
		m.InstallDir = v
	}
	if v, ok := state.Uint("SizeOnDisk"); ok {
		m.SizeOnDisk = v
	}
	if v, ok := state.Uint("StateFlags"); ok {
		m.StateFlags = v
	}
	if v, ok := state.Uint("LastPlayed"); ok && v > 0 {
		t := time.Unix(int64(v), 0).UTC()
		m.LastPlayed = &t
	}
	return m, nil
}

// LoadLibrary 读取 Steam 根目录下的整体快照。
//
// 单个文件读不到只记进 Notes（部分数据仍然有用）；根目录本身不可用才报错。
func LoadLibrary(root string) (Library, error) {
	lib := Library{
		Root:      root,
		Installed: map[uint32]Manifest{},
		Playtime:  map[uint32]Playtime{},
	}

	if data, err := os.ReadFile(filepath.Join(root, "config", "libraryfolders.vdf")); err == nil {
		folders, err := ParseLibraryFolders(data)
		if err != nil {
			lib.Notes = append(lib.Notes, "libraryfolders.vdf: "+err.Error())
		} else {
			lib.Folders = folders
		}
	} else {
		lib.Notes = append(lib.Notes, "读不到 config/libraryfolders.vdf："+err.Error())
	}

	owned := map[uint32]bool{}
	for _, f := range lib.Folders {
		for _, id := range f.Apps {
			owned[id] = true
		}
	}
	for id := range owned {
		lib.Owned = append(lib.Owned, id)
	}
	sort.Slice(lib.Owned, func(i, j int) bool { return lib.Owned[i] < lib.Owned[j] })

	if data, err := os.ReadFile(filepath.Join(root, "config", "loginusers.vdf")); err == nil {
		accounts, err := ParseLoginUsers(data)
		if err != nil {
			lib.Notes = append(lib.Notes, "loginusers.vdf: "+err.Error())
		} else {
			lib.Accounts = accounts
			for _, a := range accounts {
				if a.MostRecent {
					lib.Active = a
				}
			}
			if lib.Active.AccountID32 == "" && len(accounts) > 0 {
				lib.Active = accounts[0]
			}
		}
	} else {
		lib.Notes = append(lib.Notes, "读不到 config/loginusers.vdf："+err.Error())
	}

	// 每个库目录下的 appmanifest_*.acf = 已安装的游戏。
	for _, folder := range lib.Folders {
		appsDir := filepath.Join(folder.Path, "steamapps")
		entries, err := os.ReadDir(appsDir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			name := e.Name()
			if !strings.HasPrefix(name, "appmanifest_") || !strings.HasSuffix(name, ".acf") {
				continue
			}
			idStr := strings.TrimSuffix(strings.TrimPrefix(name, "appmanifest_"), ".acf")
			id, err := strconv.ParseUint(idStr, 10, 32)
			if err != nil {
				continue
			}
			data, err := os.ReadFile(filepath.Join(appsDir, name))
			if err != nil {
				continue
			}
			m, err := ParseManifest(data)
			if err != nil {
				lib.Notes = append(lib.Notes, name+": "+err.Error())
				continue
			}
			if m.AppID == 0 {
				m.AppID = uint32(id)
			}
			lib.Installed[m.AppID] = m
		}
	}

	// 当前账号的 localconfig.vdf = 本机游玩记录。
	if lib.Active.AccountID32 != "" {
		lc := filepath.Join(root, "userdata", lib.Active.AccountID32, "config", "localconfig.vdf")
		if data, err := os.ReadFile(lc); err == nil {
			pt, err := ParseLocalConfig(data)
			if err != nil {
				lib.Notes = append(lib.Notes, "localconfig.vdf: "+err.Error())
			} else {
				lib.Playtime = pt
			}
		} else {
			lib.Notes = append(lib.Notes, "读不到 userdata 下的 localconfig.vdf："+err.Error())
		}
	}

	return lib, nil
}

// CommonDirs 返回每个库下 steamapps/common 的目录（安装目录的父目录）。
func (l *Library) CommonDirs() []string {
	out := make([]string, 0, len(l.Folders))
	for _, f := range l.Folders {
		out = append(out, filepath.Join(f.Path, "steamapps", "common"))
	}
	return out
}
