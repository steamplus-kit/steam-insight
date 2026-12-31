# AGENTS.md — steam-insight

Steam 游戏数据分析与时长跟踪客户端（Go + NSGo，Windows / macOS / Linux）。
独立仓库，客户端开发都在此进行。

## 硬约束

1. **工具链**：Go 1.27.5+；`go tool nsgo`（模块内 pin nsgo v0.8.0）。
2. **数据口径**：拿不到 = `nil` → UI「未知」，绝不补 0 / 编造；没有数据报错，不返回 mock。
   ★ Steam 的 `Playtime` 字段缺失与 `Playtime "0"` 是**两回事**：前者未知，后者是已知的 0。
3. **三源分开**：云端累计（`playtime_forever`）、本机客户端累计（`localconfig.vdf`）、
   本应用会话明细是三个独立来源，**不能互相顶替**；合并在 `internal/analytics.Merge`。
4. **错误优先**：NSGo `Resource` 出错时 `Get()` 仍可能返回旧值 → UI 必须先判 `Err()` 再读 `Get()`。
5. **分页**：库与会话列表必须分页渲染（`libraryPageSize` / `sessionsPageSize`）。
6. **零 shell 调用**：不 spawn 进程、不执行 shell（进程枚举走系统 API）。
7. **纯 Go**：桌面与 Android arm64 默认 `CGO_ENABLED=0`；不要引入需要 cgo 的依赖。
   注册表用 `golang.org/x/sys/windows/registry` 读，不 spawn `reg.exe`。
8. **API Key 只存本机钥匙串**（`cx.Secrets()`），不入库、不上日志、不进 `cx.Storage()`。
9. **只读 Steam 数据**：只读客户端文件与 Web API；不改 Steam 数据、不写存档。
10. **出网仅 Steam**：只访问 `api.steampowered.com`；请求带超时。
11. **平台差异用 build tag 隔离**：`//go:build windows` / `darwin && !ios` / `linux && !android`。
    进程枚举三平台各一份实现，公共逻辑放 `scanner.go` 的纯函数里（可离线测）。
12. **禁止自己造图表组件**：NSGo 没有内置图表，用 `core.View` 手绘（见 `internal/view/charts.go`）。
13. **★ Steam 接口路径会变，老路径直接 404**（不是 400，也不是空响应）。
    现行路径写在 `internal/steamapi/client.go` 的路径常量里，
    ★ **`client_test.go` 必须把请求路径钉死** —— 假服务器对任何路径都回 200，
    路径写错只有真机才炸（2026-12-31 实测踩过：`GetOwnedGames` 与
    `GetPlayerSummaries` 都搬了命名空间）。
14. **★ `IPlayerService/GetOwnedGames` 忽略 `count` / `start`** —— 一次返回全部游戏。
    照老接口那样翻页会**无限翻页**。客户端按 `game_count` 收敛，并且必须带
    `include_appinfo=1`（不带它接口不给游戏名）。
15. **好友监控是一台状态机**（`internal/friends/tracker.go`）：
    一局游戏只有一个所有者（切走立即结算）；同一游戏 180 秒确认窗内的「假退出」
    不推结束事件；下线也要过确认窗；**第一次见到只建基线不发事件**
    （重启后不重复播报陈旧变化）。改这几条要同步改 `friends_test.go`。
16. **批量查询上限 100 个 SteamID**：一次请求查一批，别一个一个查（那是撞限流最快的方式）。
17. **轮询间隔自适应**：按每个账号的状态算间隔，**不是**所有人一起按固定间隔打接口。
18. **免打扰时段只跳过通知**，动态照常记录（不丢数据）；跨零点（如 23 → 8）要正确处理。
19. **通知用 NSGo 的 `cx.ShowNotification`**（原生通知），不要自己弹窗。
20. **★ 改平台专属文件后必须交叉编译**：`nsgo check` 只 vet 宿主机那个目标，
    build tag 里的编译错误要到出包时才发现（2026-12-31 实测：macOS 的进程扫描器
    用了 Go `syscall` 包里**并不存在**的 `KinfoProc` / `SysctlKinfoProc`，
    只在 macOS 出包时炸）。
    ```sh
    GOOS=darwin GOARCH=arm64 go build ./...
    GOOS=linux  GOARCH=arm64 go build ./...
    ```
    CI 里也有这一道（`cross-compile` job）。
21. **★ 平台专属的测试不能写死路径**：Windows 下路径匹配不区分大小写，Linux 区分 ——
    写死反斜杠的路径在 Linux 上永远不匹配（CI 踩过）。
    路径一律用 `filepath.Join` 拼。
22. **★ 后台 goroutine 不能读 Signal / Resource**：NSGo 的响应式图只属于引擎 goroutine，
    dev 与 test 构建读到会直接 panic。后台要用的东西（设置、API Key、账号、名单、游戏名）
    一律由引擎线程整理成**快照**（`state.friendConfig`）再交给后台；
    跨 goroutine 共享的状态一律用互斥量保护（`state.withTracker`）。
    资源取数跑在后台 goroutine 里，要写 Signal 必须走 `cx.Post`。
23. **★ Web 端（`web/`）与桌面端共用一份解析向量**：`contracts/steam-cases.json`
    是两侧的共同事实来源（Go 的 `internal/steam/contract_test.go` 与
    TS 的 `web/test/contract.test.ts` 都读它）。
    ★ **改了解析口径必须同时改两侧**，否则门禁立刻变红 —— 这就是两份实现防漂移的唯一手段。
24. **Web 端零运行时依赖**（前端与后端都不引第三方包）；TypeScript 由 Node 的类型擦除直接跑
    （无构建步骤），所以只能用「可擦除语法」（不能有 enum / 命名空间 / 参数属性）。
25. **Web 端默认只监听 127.0.0.1**；对外监听（`HOST=0.0.0.0`）时**令牌是强制的** ——
    没配就自动生成并打印，绝不裸奔。
26. **Web 端的 API Key 存本机数据目录**（权限 0600），不进仓库、不上日志；
    容器部署时用 `STEAM_API_KEY` 环境变量更省事。

## 验证

```sh
go tool nsgo check                                       # 静态检查
go tool nsgo test ./...                                  # 单元 + 界面测试
go run ./cmd/probe                                       # 本机真实数据探针
go tool nsgo build -target windows_x64,macos_arm64,macos_x64,linux_x64,linux_arm64
```

★ 改完解析口径必须跑 `cmd/probe` 对真机数据核一遍 —— 单元测试用的是构造数据，
真机的 VDF 里有 BOM、重复键、怪目录名。

★ 守卫改完做一次**变异验证**（故意注入一处违规，确认门禁变红），否则不许算「通过」。
★ 既有基线红不是回归：改动前后用 `git stash` 对比确认一致。
★ **跳过不是通过**：本机没有 Steam 时 `real_test.go` 显式 skip 并写明跳过了什么。

## 提交与推送

- 改完先跑上面的验证入口，绿了再提交。
- 用户说「提交 / 推送」= **提交 + 推送到远端**（同一动作，不用再问一次）。
- 推之前 `git status` 干净；远端有他人提交 → `git fetch` 看分叉，无文件交集就 rebase。
- **发布 / 部署**（构建发行包、传更新服务器）是独立动作，需单独确认。
