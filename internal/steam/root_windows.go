//go:build windows

package steam

import (
	"golang.org/x/sys/windows/registry"
)

// platformRoots 返回 Windows 上的 Steam 位置。
//
// 注册表优先（Steam 装在非默认盘时只有注册表知道），再退回默认安装路径。
func platformRoots() []string {
	var out []string
	for _, k := range []struct {
		hive registry.Key
		path string
		name string
	}{
		{registry.CURRENT_USER, `Software\Valve\Steam`, "SteamPath"},
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Valve\Steam`, "InstallPath"},
		{registry.LOCAL_MACHINE, `SOFTWARE\Valve\Steam`, "InstallPath"},
	} {
		if p := readRegistryString(k.hive, k.path, k.name); p != "" {
			out = append(out, p)
		}
	}
	out = append(out,
		`C:\Program Files (x86)\Steam`,
		`C:\Program Files\Steam`,
	)
	return out
}

// platformSource 说明平台路径来自注册表。
func platformSource() string { return "registry" }

// readRegistryString 读注册表里的字符串值；读不到返回空串。
//
// 只读不写：注册表是本机状态，本应用不改它。
func readRegistryString(hive registry.Key, keyPath, valueName string) string {
	k, err := registry.OpenKey(hive, keyPath, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, err := k.GetStringValue(valueName)
	if err != nil {
		return ""
	}
	return v
}
