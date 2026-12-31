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
