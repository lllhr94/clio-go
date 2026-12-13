# 大脑用 TypeScript 重写，Pi 只用两个基础包

> 状态：TypeScript、Pi 薄层和 `node:sqlite` 仍然有效。大脑放在家里的 Mac mini 上（ADR-0023），不再只放在 NAS。文中「放在家里 NAS 上」「大脑只在 NAS 上跑」改由 ADR-0023 决定。

当初选 Go 有两个理由：MyGo 一套代码覆盖手机和电脑，大脑能编进手机跑本机节点。第二版这两条都没了：手机改用原生 Swift（ADR-0015），大脑只有一个，放在家里 NAS 上（ADR-0014）。而我们要复用的东西几乎都是 TypeScript 写的（Pi 原版、HanaAgent、T3 Code、MCP 和 ACP 的官方 SDK），Claude Agent SDK 也没有 Go 版。所以大脑从头用 TypeScript（Node.js 26 LTS）重写，不在 Go 版上修补。

Grok 调研过：同一个模型换引擎，跑分差别在误差内。引擎不是差异所在，人味记忆和审批落库才是，而这两样没有哪家现成做好，必须握在自己手里。

## 引擎薄层

- 只引入 Pi 的两个包：`@earendil-works/pi-ai`（接模型、流式、图片）和 `@earendil-works/pi-agent-core`（工具循环、并行工具），MIT。旧的 `@mariozechner/*` 包名已弃用。审批在 `beforeToolCall` 里挂住等待，进程重启后由我们自己把消息装回去再继续。
- 所有对 Pi 的调用都经过 `brain/` 里 `engine/` 的一个入口，别处不许直接引 Pi。做法学 HanaAgent 的 `lib/pi-sdk` 转接层，我们只包这两层。
- Pi 锁定版本。升级前先跑一组契约测试：流式、工具、图片、停止、DeepSeek 缓存命中。
- Pi 的 `pi-coding-agent` 会话文件、试验中的 `pi-durable`、Pi 自带的压缩都不用。Pi 的压缩会把整段历史改写掉，缓存就全废了（压缩的做法见 ADR-0017）。
- 以后要换成 Vercel AI SDK 或自己写的循环，只改这一层。

## 自己写的部分

会话、审批、记忆、压缩、存储都自己写，存在自己的 SQLite 里。Go 版底座的规矩照搬，代码重写（见 ADR-0021）。基础件：

- Node.js 26 LTS（2026 年 10 月起是当前 LTS，维护到 2029 年 4 月；Pi 要求 22.19 以上）、TypeScript、pnpm。按版本放进单独的文件夹，换版本就是切链接。
- Hono 加 ws：HTTP 和 WebSocket。
- Node 自带的 `node:sqlite`：不用编译原生模块，WAL、事务、FTS5（含 trigram）都可用，T3 Code 也用它。Node 26 里它还标着 Release candidate，接口万一变动，只影响存储这一层。
- 出网：Node 自带的 fetch 默认不认 `HTTPS_PROXY`，大脑用 `NODE_USE_ENV_PROXY=1` 让它走 egress，国内的服务列进 `NO_PROXY`。
- Zod：定义通信格式、校验数据。通信格式只在大脑这边写一次，生成 JSON Schema，再生成 Swift 类型（见 ADR-0015）。
- Vitest：写测试。

新的仓库结构：`brain/`（大脑）、`ios/`（Swift）、`protocol/`（通信格式）、`design/`（设计参数）、`deploy/`（虚拟机初始化脚本、systemd 服务、部署命令），`probes/` 保留。

## Go 版怎么退役

- Go 代码（`internal/`、`cmd/`、`localnode`）不再继续开发，只当重写的说明书和测试来源。
- Go 版现有的测试逐条翻成 TypeScript 测试，当作验收标准，并列一张 Go 测试和 TypeScript 测试的对照表。
- 对照表审完之后，再单独开一个 PR，把 Go 的 `internal/` 等代码移出主线；`probes/` 留下，git 历史里都留着。在此之前不搬。
- 检查命令从三项 Go 检查换成 `pnpm typecheck`、`pnpm lint`、`pnpm test`，iPhone 端另跑 Swift 检查（主人 2026-12-13 同意）。在引入 TypeScript 大脑的同一个 PR 里改 AGENTS.md；Go 代码还在主线上时两套一起跑，Go 移出后只留新的。

## Considered Options

- **继续用 Go，依赖 sky-valley/pi（ADR-0008）**：现有代码和测试都能接着用。但选 Go 的两个理由已经不在，要复用的 TypeScript 代码只能照着翻译，Claude Agent SDK 也接不了。
- **整套用 Pi 的会话和持久化（`pi-coding-agent`、`pi-durable`）**：现成的多，但会话格式、审批落库和记忆都按它的方式走，压缩还会废掉缓存，人味和数据就不在自己手里了。
- **Vercel AI SDK 或自己写循环**：同样可行，Pi 和 HanaAgent 同源、HanaAgent 的转接层可以直接学，所以先用 Pi。这两条留作换引擎时的退路。

## Consequences

- 要复用的 TypeScript 代码（HanaAgent、T3 Code）从「照着翻译」变成「直接改编」，改编时保留原版权声明并在 README 致谢。
- Pi 的破坏性升级只影响 `engine/` 这一层，靠锁版本和契约测试兜住。
- 大脑只在 NAS 上跑，不再受「能编进手机」的限制，可以用独立进程、系统服务和官方 CLI。

## 来源

- [earendil-works/pi](https://github.com/earendil-works/pi)（MIT）：`pi-ai`、`pi-agent-core`
- [liliMozi/openhanako](https://github.com/liliMozi/openhanako)（HanaAgent，公开版 Apache-2.0）：`lib/pi-sdk` 转接层的写法
