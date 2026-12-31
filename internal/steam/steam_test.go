package steam

import (
	"testing"
)

func TestParseVDFNestedAndEscapes(t *testing.T) {
	data := []byte(`// 注释行
"libraryfolders"
{
	"0"
	{
		"path"		"D:\\Program\\steam"
		"apps"
		{
			"730"		"58369791393"
			"220"		"134"
		}
	}
}
`)
	root, err := ParseVDF(data)
	if err != nil {
		t.Fatalf("ParseVDF: %v", err)
	}
	path, ok := root.Path("libraryfolders", "0").Str("path")
	if !ok {
		t.Fatal("libraryfolders/0/path 不存在")
	}
	if path != `D:\Program\steam` {
		t.Fatalf("path = %q, want %q", path, `D:\Program\steam`)
	}
	apps := root.Path("libraryfolders", "0", "apps")
	if apps == nil {
		t.Fatal("apps 节点不存在")
	}
	if len(apps.Children) != 2 {
		t.Fatalf("apps 子节点 = %d, want 2", len(apps.Children))
	}
	if v := apps.Child("730").Value; v != "58369791393" {
		t.Fatalf("apps/730 = %q, want 58369791393", v)
	}
}

func TestParseVFDEscapesAndBOM(t *testing.T) {
	data := []byte("\xEF\xBB\xBF\"k\"\n{\n\t\"note\" \"a\\nb\\t\\\"c\\\"\"\n}\n")
	root, err := ParseVDF(data)
	if err != nil {
		t.Fatalf("ParseVDF: %v", err)
	}
	v, ok := root.Child("k").Str("note")
	if !ok {
		t.Fatal("note 不存在")
	}
	want := "a\nb\t\"c\""
	if v != want {
		t.Fatalf("note = %q, want %q", v, want)
	}
}

func TestParseVDFRejectsUnbalanced(t *testing.T) {
	if _, err := ParseVDF([]byte(`"k" { "a" "b"`)); err == nil {
		t.Fatal("括号未闭合时必须报错")
	}
}

func TestParseLibraryFolders(t *testing.T) {
	data := []byte(`"libraryfolders"
{
	"0"
	{
		"path"		"D:\\Program\\steam"
		"apps"
		{
			"730"		"1"
			"228980"		"2"
		}
	}
	"1"
	{
		"path"		"E:\\SteamLibrary"
		"apps" { }
	}
}
`)
	folders, err := ParseLibraryFolders(data)
	if err != nil {
		t.Fatalf("ParseLibraryFolders: %v", err)
	}
	if len(folders) != 2 {
		t.Fatalf("库数量 = %d, want 2", len(folders))
	}
	if folders[0].Path != `D:\Program\steam` {
		t.Fatalf("path = %q", folders[0].Path)
	}
	if len(folders[0].Apps) != 2 {
		t.Fatalf("apps = %d, want 2", len(folders[0].Apps))
	}
}

func TestParseLoginUsers(t *testing.T) {
	data := []byte(`"users"
{
	"76561198142011559"
	{
		"AccountName"		"hshowq"
		"PersonaName"		"雅俊柒汐"
		"MostRecent"		"1"
	}
}
`)
	accounts, err := ParseLoginUsers(data)
	if err != nil {
		t.Fatalf("ParseLoginUsers: %v", err)
	}
	if len(accounts) != 1 {
		t.Fatalf("账号数 = %d, want 1", len(accounts))
	}
	a := accounts[0]
	if a.SteamID64 != "76561198142011559" {
		t.Fatalf("SteamID64 = %q", a.SteamID64)
	}
	if a.AccountID32 != "181745831" {
		t.Fatalf("AccountID32 = %q, want 181745831", a.AccountID32)
	}
	if !a.MostRecent {
		t.Fatal("MostRecent 应该是 true")
	}
}

func TestParseLocalConfigKeepsUnknownDistinct(t *testing.T) {
	data := []byte(`"UserLocalConfigStore"
{
	"Software"
	{
		"Valve"
		{
			"Steam"
			{
				"apps"
				{
					"220"
					{
						"LastPlayed"		"1498446936"
						"Playtime"		"134"
					}
					"300"
					{
						"LastPlayed"		"1498446899"
					}
					"7"
					{
						"cloud"
						{
							"last_sync_state"		"synchronized"
						}
					}
				}
			}
		}
	}
}
`)
	pt, err := ParseLocalConfig(data)
	if err != nil {
		t.Fatalf("ParseLocalConfig: %v", err)
	}
	// 有 Playtime 的是已知值（哪怕是 0）。
	if p, ok := pt[220]; !ok || p.Minutes == nil || *p.Minutes != 134 {
		t.Fatalf("220 的时长 = %v, want 134", p.Minutes)
	}
	// 没有 Playtime 的是未知（nil），不是 0。
	if p, ok := pt[300]; !ok || p.Minutes != nil {
		t.Fatalf("300 的时长 = %v, want nil（未知 ≠ 0）", p.Minutes)
	}
	if p := pt[220]; p.LastPlayed == nil {
		t.Fatal("220 的 LastPlayed 应该是已知值")
	}
}

func TestParseManifest(t *testing.T) {
	data := []byte(`"AppState"
{
	"appid"		"730"
	"name"		"Counter-Strike 2"
	"installdir"		"Counter-Strike Global Offensive"
	"StateFlags"		"1542"
	"SizeOnDisk"		"58369791393"
	"LastPlayed"		"1759397618"
}
`)
	m, err := ParseManifest(data)
	if err != nil {
		t.Fatalf("ParseManifest: %v", err)
	}
	if m.AppID != 730 || m.Name != "Counter-Strike 2" || m.InstallDir != "Counter-Strike Global Offensive" {
		t.Fatalf("清单解析错误: %+v", m)
	}
	if m.SizeOnDisk != 58369791393 {
		t.Fatalf("SizeOnDisk = %d", m.SizeOnDisk)
	}
	if m.LastPlayed == nil {
		t.Fatal("LastPlayed 应该有值")
	}
}

func TestParseLocalConfigMissingNodeIsEmptyNotError(t *testing.T) {
	pt, err := ParseLocalConfig([]byte(`"UserLocalConfigStore" { }`))
	if err != nil {
		t.Fatalf("缺节点不应报错: %v", err)
	}
	if len(pt) != 0 {
		t.Fatalf("空记录 = %d, want 0", len(pt))
	}
}
