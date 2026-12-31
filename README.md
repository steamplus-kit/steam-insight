# steam-insight

**Steam 游戏数据分析与时长跟踪客户端** —— Go + [NSGo](https://github.com/nsgo-dev/nsgo)，一套代码构建 Windows / macOS / Linux。

> Steam 自己只保存一个累计时长总数。它**不保存**「每次玩了多久」「哪天玩的」「玩了几个小时」。
> 这个客户端在本机补出会话明细，再用 Steam Web API 的官方累计时长做锚点与对账。
> 数据只存本机，不登录、不上传。

---

## 为什么做这个

参考 [DYH1319/steam-stat](https://github.com/DYH1319/steam-stat)（.NET + Electron.NET + Vue3）的思路：
Steam 客户端丢弃了会话级历史，但那些数据本机还留着。这个项目用另一种技术栈做同一件事 ——
**NSGo 的原生 UI + 纯 Go 实现**，不嵌浏览器、不用 Electron。

判断一个功能该不该做，只看一条：**Steam 自己保存这份数据吗？**

- **Steam 不保存的** —— 会话级游玩历史、每日时长、时段分布 → 本项目的价值
- **Steam 已经展示的** —— 库浏览、好友列表、商店 → 不做

## 功能

- **会话追踪**：每隔几秒扫一次本机进程，命中 Steam 游戏安装目录即开始计时；游戏退出时结算成一次会话，写进本机 JSONL 日志
- **时长分析**：近 30 天每日柱状图、近 26 周日历热力图、24 小时时段分布、近 6 个月汇总、时长排行
- **三源聚合对账**：把「Steam 云端累计」「本机 Steam 客户端累计」「本应用会话明细」合成一张表，并标出**云端滞后**的游戏
- **游戏库**：按名字 / AppID 搜索，时长排序，每款游戏一页详情（三个来源的时长 + 分平台时长 + 会话明细）
- **会话记录**：逐条查看、删除、清空
- **设置**：Steam 根目录（自动探测或手填）、查询用账号、Steam Web API Key（存系统钥匙串）、检测间隔、最短会话时长、外观主题

## 数据来源与口径

| 来源 | 文件 / 接口 | 覆盖 | 三态 |
|---|---|---|---|
| 本机 Steam 客户端累计 | `userdata/<acct32>/config/localconfig.vdf` → `Software/Valve/Steam/apps/<appid>/{Playtime,LastPlayed}` | 本机、这台机器 | `Playtime` 缺失 = **未知**（不是 0） |
| 本机库与已安装 | `config/libraryfolders.vdf`、`config/loginusers.vdf`、`steamapps/appmanifest_<appid>.acf` | 本机 | — |
| Steam 云端累计 | `ISteamUserStats/GetOwnedGames` → `playtime_forever` + 分平台字段 | **跨设备跨平台**（云端同步的那一份） | 字段缺失 = **未知** |
| 本应用会话明细 | `sessions.jsonl`（本机） | 本应用在跑的时候 | — |

**判定顺序**：appid 直查 → 名字 → 未知。**拿不到就是未知，绝不补 0，绝不编造。**

**对账规则**：本机累计超过云端累计时，标记为「云端滞后」并给出差值 —— 这正是「历史云同步时长数据聚合」的落点：
云端只有一个总数，本机补出明细，两者对不上的地方就是同步滞后。

## 隐私

- 会话日志只写本机 `cx.DataDir()/sessions.jsonl`，不上传
- Steam Web API Key 存**系统钥匙串**（Windows DPAPI / macOS Keychain / Linux Secret Service），**不入库、不上日志**
- 只在用户主动填写 API Key 后才出网；只访问 `api.steampowered.com`
- 进程扫描只读本机进程表，不 spawn 进程、不执行 shell

## 架构

```
main.go                    应用入口（nsgo.Run + 主题 + 追踪循环）
nsgo.yaml                  构建清单（targets / icon / installers）
cmd/probe/                 本机真实数据探针（go run ./cmd/probe）
internal/
  steam/                   本机 Steam 文件解析
    vdf.go                 Valve KeyValue 文本解析
    root*.go               三平台 Steam 根探测（Windows 走注册表）
    library.go             libraryfolders / loginusers / localconfig / appmanifest
  steamapi/                Steam Web API 只读客户端（GetOwnedGames / GetPlayerSummaries）
  session/                 会话模型 + 进程扫描器 + JSONL 存储
    scanner_windows.go     Toolhelp32 + QueryFullProcessImageName
    scanner_linux.go       /proc/<pid>/exe
    scanner_darwin.go      sysctl(KERN_PROC_ALL) + KERN_PROCARGS2
  analytics/               纯分析函数（每日聚合 / 排行 / 三源对账）
  state/                   响应式状态与后台资源
  theme/                   主题调色板
  view/                    界面层（概览 / 分析 / 库 / 会话 / 设置 / 详情 / 图表）
```

**分层纪律**：

- 解析放纯函数层（`steam` / `analytics`），后端只搬字节 —— 解析口径能离线跑测试
- `core` 不依赖任何宿主框架；平台差异用 build tag 隔离在 `scanner_*.go` / `root_*.go`
- 界面只读 `state.State` 的资源，不直接碰文件

## 构建

```sh
# 需要 Go 1.27.5+（NSGo 的最低要求）
go tool nsgo build -target windows_x64,macos_arm64,macos_x64,linux_x64,linux_arm64
```

- **Windows** 可在本机出包
- **macOS** 需要 macOS + Xcode（出 `macos_arm64` / `macos_x64`）
- **Linux** 需要 Linux 构建机（出 `linux_x64` / `linux_arm64`）

产物在 `dist/`。

## 开发

```sh
go tool nsgo check          # 静态检查（vet + catalog）
go tool nsgo test ./...     # 无头测试（单元 + 界面）
go run ./cmd/probe          # 本机真实数据探针
```

测试覆盖：VDF 解析（含 BOM / 转义 / 重复键 / 括号不闭合）、库与时长解析、Steam API 客户端
（分页、状态码 → 错误码、非法 JSON）、会话状态机与 JSONL 存储、安装目录前缀匹配、
三源对账与每日聚合，以及 `nsgotest` 驱动的界面测试。

## 已知限制

- **会话追踪依赖游戏装在本机**：靠进程 exe 路径落在 `<库>/steamapps/common/<installdir>/` 下判定；
  从库外启动（某些启动器）或改名的可执行文件会漏记
- **macOS 的进程枚举**走 `sysctl`，路径解析有单元测试，但整套进程表读取**只在 macOS 上验证过**
- **Linux 的进程枚举**读 `/proc`，同理只在 Linux 上验证过
- **云端时长需要两件事**：Steam Web API Key + 该账号的游戏隐私设为「公开」；
  隐私非公开时接口会拒绝 —— 此时如实显示「读取失败」，不会退回到假数据
- Steam 官方累计与本机会话是**两个口径**（官方含本机之外的设备），不是同一个数的两种读法

## 许可

MIT —— 见 [LICENSE](LICENSE)。
