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

## 两个客户端，同一套口径

| | Go 桌面端（仓库根） | Node Web 端（`web/`） |
|---|---|---|
| 界面 | NSGo 原生控件（Windows / macOS / Linux） | 浏览器：原生 ESM + 手绘 SVG 图表，SSE 实时流 |
| 跑法 | `nsgo build -target …` 出安装包 | `npm run dev` 起服务；或 Docker 镜像 |
| 数据 | 应用数据目录 | `data/`（JSONL + JSON） |
| 解析口径 | **同一份共享向量保证一致** | ← |
| API Key | 系统钥匙串 | 不下发到浏览器（界面只知道配没配） |

★ 两侧的解析实现是两份代码，但**共用一份测试向量**
（`contracts/steam-cases.json`）：改了 Go 那边忘了改这边，门禁立刻变红。

Web 端的用法、配置项、Docker 部署见 [`web/README.md`](web/README.md)。

## 功能

- **会话追踪**：每隔几秒扫一次本机进程，命中 Steam 游戏安装目录即开始计时；游戏退出时结算成一次会话，写进本机 JSONL 日志
- **时长分析**：近 30 天每日柱状图、近 26 周日历热力图、24 小时时段分布、近 6 个月汇总、时长排行
- **三源聚合对账**：把「Steam 云端累计」「本机 Steam 客户端累计」「本应用会话明细」合成一张表，并标出**云端滞后**的游戏
- **好友动态监控**：轮询 Steam Web API 的好友状态，推送上线 / 下线 / 开始游戏 / 结束游戏；支持备注名、逐个开关监控、免打扰时段
- **消息推送**：系统通知（NSGo `ShowNotification`）+ 应用内动态流水；上线 / 下线 / 游戏三类通知各自独立开关
- **游戏库**：按名字 / AppID 搜索，时长排序，每款游戏一页详情（三个来源的时长 + 分平台时长 + 会话明细）
- **会话记录**：逐条查看、删除、清空
- **设置**：Steam 根目录（自动探测或手填）、查询用账号、Steam Web API Key（存系统钥匙串）、检测间隔、最短会话时长、推送与免打扰、外观主题

## 好友动态监控

思路参考 [astrbot_plugin_steam_status_monitor](https://github.com/Maoer233/astrbot_plugin_steam_status_monitor)，
但换成桌面客户端形态（原生窗口 + 系统通知，不是聊天机器人）。

核心是一台**会话状态机**（`internal/friends/tracker.go`，纯函数层）：

- **一局游戏只有一个所有者** —— 切到另一款游戏立即结算上一局
- **假退出不重复推** —— 同一款游戏在 **180 秒确认窗**内又出现，视为没退出过，不推结束事件
- **下线也要过确认窗** —— 窗内重新上线不算下线
- **第一次见到只建基线** —— 应用重启后不会把停机期间的陈旧变化当成新动态推一遍

轮询按每个账号的状态**自适应间隔**（游戏中 1 分钟 → 12 分钟内 3 分钟 → 3 小时内 5 分钟 →
24 小时内 10 分钟 → 48 小时内 20 分钟 → 更久 30 分钟），且一次最多 100 个 SteamID 批量查 ——
这是既保时效又不撞限流的关键。

通知支持**免打扰时段**（如 23:00 → 08:00，跨零点）：只跳过通知，动态照常记录，不丢数据。

## 数据来源与口径

| 来源 | 文件 / 接口 | 覆盖 | 三态 |
|---|---|---|---|
| 本机 Steam 客户端累计 | `userdata/<acct32>/config/localconfig.vdf` → `Software/Valve/Steam/apps/<appid>/{Playtime,LastPlayed}` | 本机、这台机器 | `Playtime` 缺失 = **未知**（不是 0） |
| 本机库与已安装 | `config/libraryfolders.vdf`、`config/loginusers.vdf`、`steamapps/appmanifest_<appid>.acf` | 本机 | — |
| Steam 云端累计 | `IPlayerService/GetOwnedGames` → `playtime_forever` + 分平台字段 | **跨设备跨平台**（云端同步的那一份） | 字段缺失 = **未知** |
| 本应用会话明细 | `sessions.jsonl`（本机） | 本应用在跑的时候 | — |
| 好友列表与状态 | `ISteamUser/GetFriendList`、`ISteamUser/GetPlayerSummaries` | 被监控的账号 | — |

**判定顺序**：appid 直查 → 名字 → 未知。**拿不到就是未知，绝不补 0，绝不编造。**

**对账规则**：本机累计超过云端累计时，标记为「云端滞后」并给出差值 —— 这正是「历史云同步时长数据聚合」的落点：
云端只有一个总数，本机补出明细，两者对不上的地方就是同步滞后。

> 本机实测（2026-12-31）：云端 2706 款 / 257169 分钟，本机客户端 1330 款 / 279588 分钟；
> Top 游戏的两个口径逐分钟一致（CS2 14432 = 14432、Warframe 6885 = 6885），
> 且**没有一款**出现「本机超过云端」—— 说明两个来源是同一份数据的两种读法。

## 隐私

- 会话日志只写本机 `cx.DataDir()/sessions.jsonl`，不上传
- Steam Web API Key 存**系统钥匙串**（Windows DPAPI / macOS Keychain / Linux Secret Service），**不入库、不上日志**
- 只在用户主动填写 API Key 后才出网；只访问 `api.steampowered.com`
- 进程扫描只读本机进程表，不 spawn 进程、不执行 shell

## 架构

```
main.go                    应用入口（nsgo.Run + 主题 + 两个追踪循环）
nsgo.yaml                  构建清单（targets / icon / installers）
cmd/probe/                 本机真实数据探针（go run ./cmd/probe [-cloud] [-friends]）
internal/
  steam/                   本机 Steam 文件解析
    vdf.go                 Valve KeyValue 文本解析
    root*.go               三平台 Steam 根探测（Windows 走注册表）
    library.go             libraryfolders / loginusers / localconfig / appmanifest
  steamapi/                Steam Web API 只读客户端
    client.go              GetOwnedGames / GetPlayerSummaries / GetFriendList
  session/                 会话模型 + 进程扫描器 + JSONL 存储
    scanner_windows.go     Toolhelp32 + QueryFullProcessImageName
    scanner_linux.go       /proc/<pid>/exe
    scanner_darwin.go      sysctl(KERN_PROC_ALL) + KERN_PROCARGS2
  friends/                 好友监控
    tracker.go             会话状态机（纯函数层）
    poller.go              批量轮询 + 自适应间隔
    store.go               名单 / 状态 / 动态流水的本机存储
  analytics/               纯分析函数（每日聚合 / 排行 / 三源对账）
  state/                   响应式状态与后台资源
  theme/                   主题调色板
  view/                    界面层（概览 / 分析 / 库 / 会话 / 好友 / 设置 / 详情 / 图表）
```

**分层纪律**：

- 解析放纯函数层（`steam` / `analytics` / `friends`），后端只搬字节 —— 解析口径能离线跑测试
- `core` 不依赖任何宿主框架；平台差异用 build tag 隔离在 `scanner_*.go` / `root_*.go`
- 界面只读 `state.State` 的资源，不直接碰文件

## Steam Web API 的坑（实测）

接口路径会变，而且**老路径直接 404**（不是 400，也不是空响应）：

| 用途 | 现在能用 | 已失效 |
|---|---|---|
| 拥有游戏 + 时长 | `IPlayerService/GetOwnedGames/v0001/` | `ISteamUserStats/GetOwnedGames/v0001/` |
| 玩家状态批量 | `ISteamUser/GetPlayerSummaries/v0002/` | `ISteamUserStats/GetPlayerSummaries/v0002/` |
| 好友列表 | `ISteamUser/GetFriendList/v0001/` | — |

另外三个实测出来的行为：

- **`IPlayerService/GetOwnedGames` 忽略 `count` / `start`** —— 一次就返回全部游戏（本机 2677 款，842KB，单次 4~8 秒）。
  照老接口那样翻页会**无限翻页**（每页都是全部，永远达不到「少于 1000 就停」）。
  客户端按 `game_count` 收敛。
- **`include_appinfo=1` 是必须的** —— 不带它接口**不给游戏名**（只有 appid 与时长）。
- **`GetPlayerSummaries` 必须显式传 `steamids`** —— 不传会 400；一次最多 100 个。

> 这三条假服务器测不出来（它对任何路径、任何参数都回 200）。
> 所以 `internal/steamapi/client_test.go` 里把**请求路径直接钉死**，路径一改门禁就红。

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
go run ./cmd/probe -cloud   # 再拉一次云端时长并与本机对账
go run ./cmd/probe -friends # 再拉一次好友状态
```

★ 云端与好友查询要 Steam Web API Key：优先读环境变量 `GV_STEAM_API_KEY`，
再读 `.local/steam_api_key.txt`（该目录已 gitignore）。没有 Key 就跳过云端部分。

测试覆盖：VDF 解析（含 BOM / 转义 / 重复键 / 括号不闭合）、库与时长解析、Steam API 客户端
（路径钉死、分页收敛、100 个一批的批量切分、状态码 → 错误码、非法 JSON）、
会话状态机（开始 / 结束 / 假退出 / 切游戏 / 下线确认窗）、好友状态机
（基线不播报、假退出、切游戏立即结算、确认窗）、安装目录前缀匹配、
免打扰时段（含跨零点）、三源对账与每日聚合，以及 `nsgotest` 驱动的界面测试。

共 **69 项测试**（`nsgo test ./...`，0 失败 0 跳过）。

## 已知限制

- **会话追踪依赖游戏装在本机**：靠进程 exe 路径落在 `<库>/steamapps/common/<installdir>/` 下判定；
  从库外启动（某些启动器）或改名的可执行文件会漏记
- **macOS 的进程枚举**走 `sysctl`，路径解析有单元测试，但整套进程表读取**只在 macOS 上验证过**
- **Linux 的进程枚举**读 `/proc`，同理只在 Linux 上验证过
- **云端时长需要两件事**：Steam Web API Key + 该账号的游戏隐私设为「公开」；
  隐私非公开时接口会拒绝 —— 此时如实显示「读取失败」，不会退回到假数据
- Steam 官方累计与本机会话是**两个口径**（官方含本机之外的设备），不是同一个数的两种读法
- **好友成就变动未接入**：参考插件会推送成就解锁，本客户端只做在线 / 下线 / 游戏状态。
  成就要按游戏逐个查接口（成本高、限流紧），需要单独设计配额与黑名单，
  当前版本在界面上明确标为未接入，不显示假数据

## 许可

MIT —— 见 [LICENSE](LICENSE)。
