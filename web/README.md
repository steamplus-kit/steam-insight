# steam-insight · Web 端

**Steam 游戏数据分析与时长跟踪的浏览器版本** —— 一个 Node 服务，浏览器直连；
也可以打成 Docker 镜像远程访问。

跟仓里的 Go 桌面客户端（`../`）是**同一个产品的两个前端**：
读同一套本机 Steam 数据、用同一套分析口径、同一套好友状态机。
两边解析口径的一致性由**跨语言共享向量**保证（`../contracts/steam-cases.json`）——
改了 Go 那边忘了改这边，门禁立刻变红。

---

## 跑起来

```sh
npm install
npm run dev          # http://127.0.0.1:8788
```

没有构建步骤：TypeScript 由 Node 的类型擦除直接运行（Node ≥ 22.18）。
要出包再编译：

```sh
npm run build        # → dist/
npm run serve
```

## 五个页面

| 页面 | 内容 |
|---|---|
| **概览** | 云端 / 本机客户端 / 本机会话三个口径的 KPI、近 30 天每日时长、正在玩的游戏、会话时长 Top、好友动态摘要 |
| **时长分析** | 近 26 周日历热力图、24 小时时段分布、近 6 个月 / 近 8 周、云端 ↔ 本机对账 |
| **游戏库** | 按名字或 AppID 搜索，每款游戏标出三个来源的时长与状态 |
| **会话记录** | 逐条查看、删除、清空 |
| **好友动态** | 监控名单、备注名、逐个开关监控、导入 Steam 好友列表、动态流水 |
| **设置** | Steam 根目录、查询用账号、API Key、检测间隔、推送开关、时区 |

界面是原生 ESM + 手绘 SVG 图表（零前端依赖）：玻璃拟态卡片、流动极光背景、
平滑面积图、日历热力图、极坐标时段分布。数据通过 **SSE**（`/api/stream`）实时推，
不用轮询。

## 配置

| 环境变量 | 默认 | 说明 |
|---|---|---|
| `HOST` | `127.0.0.1` | 监听地址。**改成 `0.0.0.0` 就必须配 `TOKEN`** |
| `PORT` | `8788` | 监听端口 |
| `TOKEN` | 自动生成 | 访问令牌；非本机监听时**没配就自动生成并打印** |
| `STEAM_INSIGHT_DATA` | `./data` | 数据目录（会话日志、好友名单、设置） |
| `STEAM_ROOT` | 自动探测 | Steam 根目录 |
| `STEAM_API_KEY` | — | Steam Web API Key（也可以在设置页填） |
| `POLL_SECONDS` | `10` | 会话检测间隔（秒） |
| `FRIEND_POLL_SECONDS` | `60` | 好友轮询间隔（秒） |
| `FRIEND_MONITOR` | `false` | 是否监控好友动态 |
| `TIME_ZONE` | 跟随系统 | 强制时区（如 `Asia/Shanghai`） |

★ **默认只监听 127.0.0.1**。要远程访问（Docker 映射端口）就设 `HOST=0.0.0.0`，
此时令牌是强制的 —— 没配 `TOKEN` 就自动生成一个并打印在启动日志里。

### API Key 的三层来源

| 层 | 位置 | 优先级 |
|---|---|---|
| 设置里填的 | `data/settings.json`（权限 0600） | 最高 |
| 环境变量 | `STEAM_API_KEY` | 次之 |
| 明确清除 | 设置页的「清除」按钮 | 最高（两个都不用） |

★ **Key 从不下发到浏览器**：界面只拿到 `apiKeySet`（配没配），
`/api/state` 里也没有 Key —— 就算有人打开网页也拿不到。

## Docker

```sh
docker build -t steam-insight-web .
docker run -d --name steam-insight \
  -p 8788:8788 \
  -e HOST=0.0.0.0 \
  -e TOKEN=换成你自己的长随机串 \
  -e STEAM_API_KEY=你的key \
  -v steam-insight-data:/data \
  steam-insight-web
```

打开 `http://<服务器IP>:8788/?token=换成你自己的长随机串`。
令牌会以 cookie 形式存下，之后的静态资源不用再带 query。

- 镜像基于 `node:24-alpine`，**零运行时依赖**（只有 Node + 源码）
- `VOLUME /data` 存会话日志与好友名单；换机器时把它挂出来即可
- 内置 `HEALTHCHECK`（打 `/api/health`）

⚠ **Docker 里的 Steam 数据是容器的数据**：容器里没有 Steam 客户端，
读不到你本机的 Steam 文件。要让它看真数据，要么把宿主的 Steam 目录挂进去
（`-v /d/program/steam:/steam:ro` 并设 `STEAM_ROOT=/steam`），
要么本机跑 Node 服务、浏览器访问 `127.0.0.1:8788`。

## 测试

```sh
npm test           # node:test，22 项
npm run typecheck  # tsc --noEmit
```

测试覆盖：跨语言共享向量（与 Go 侧同一份文件）、VDF 边界情况、
好友状态机（基线不播报 / 假退出 / 切游戏立即结算 / 确认窗）、分析口径、
三源对账（含「未知 ≠ 0」）。

## 与 Go 桌面端的差异

| | Go 桌面端 | Node Web 端 |
|---|---|---|
| 界面 | NSGo 原生控件 | 浏览器（原生 ESM + SVG） |
| 进程枚举 | Toolhelp32 / `/proc` / `sysctl` | `tasklist` / `/proc` / `ps` |
| Windows 注册表 | `golang.org/x/sys/windows/registry`（不 spawn） | `reg.exe query`（`windowsHide`，不闪黑框） |
| 实时推送 | NSGo 系统通知 | SSE + 浏览器通知 |
| 数据位置 | 应用数据目录 | `data/`（JSONL + JSON） |
| 解析口径 | **同一份共享向量保证一致** | ← |

★ 两边的「本机客户端累计」「云端累计」「会话明细」是**三个独立来源**，
   合并口径在 `src/analytics/index.ts`（对应 Go 的 `internal/analytics/merge.go`）。
