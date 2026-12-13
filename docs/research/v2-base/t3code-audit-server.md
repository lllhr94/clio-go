# T3 Code 服务端与底层审计

审计对象：`pingdotgg/t3code` 的 `main`，提交 `60ba45b13e33338e7032cd2a2ba48d5cda523328`（2026-12-13T01:56:58-08:00，说明是 `fix(web): right-to-left EPUB chapter titles...`）。下文路径都相对这个提交的仓库根。行数用换行计，含测试，不含 `.repos`、`node_modules`、`dist`。手机界面的交互参数已在 `docs/research/t3code-mobile.md`，这里不重复。

## 结论

不要把 T3 Code 整仓当成 Clio 的基座来改。它是一台编程工作台的服务器：工作区源码约 260 万行（2,601,506 行、9,066 个代码文件，含测试），服务端 `apps/server` 就有 78.8 万行，骨架是 Effect 4.2.0。三个月大约 1.5 万次提交，跟版跟不起。

Mac mini 可以无界面当常开主机：`t3 serve`，再用 `t3 service install` 交给登录后的 launchd。Electron 桌面壳不用开。源码里没有空闲内存的实测数字。没人登录、或系统空闲睡眠时，它不会自己醒着。

值得搬进 Clio 的是设计，不是文件：事件和回执同一事务、官方额度通道、附件限额、MCP 小应用的转发、配对后按序号补事件。重启时取消还在等的审批，Clio 不学。

六条红线在这个提交里都还在，见第 6 节。那些功能标「Clio 不学」。

许可证是 MIT（`LICENSE`，Copyright (c) 2026 T3 Tools Inc.）。名字、图标、`T3 Code` 这几个字受 `TRADEMARK.md` 约束，改编代码要留版权声明，不能用它的牌子。

## 1. 仓库结构

pnpm 工作区（`pnpm-workspace.yaml`）：`apps/*`、`apps/mobile-nitro/Modules/*`、`packages/*`、`infra/*`、`evals`、`scripts`、`oxlint-plugin-t3code`。根 `package.json` 把 Node 钉在 `26.14.0`，包管理器 `pnpm@12.26.0`。构建和任务走 `vite-plus`（命令里写成 `vp`）。服务端检查用 `@effect/tsgo`。根脚本 `build` 会构建 `apps/*`；桌面安装包有 macOS dmg（arm64 / x64）、Linux AppImage、Windows nsis（`package.json` 的 `dist:desktop:*`）。

发布出去的命令是 npm 包 `t3`，版本 `0.1.16`，入口 `apps/server` 的 `dist/bin.mjs`（`apps/server/package.json`）。桌面应用 `@t3tools/desktop` 同版本，Electron `44.10.1`，主进程 `dist-electron/boot.cjs`。服务端自己的 `engines` 写的是 `^22.16 || ^23.11 || >=24.10`，比仓库根的 Node 26 宽。

`.repos/` 里是对照用的 effect、alchemy 检出，由 `sync:repos` 拉取，不是产品代码，行数没算进去。

谁依赖谁，按 `docs/internals/01_architecture.md` 和各 `package.json`：

- `packages/contracts` 是线上协议（Effect Schema）。客户端和服务端都读它。
- `packages/client-runtime` 管三端的连接、重连、多环境。网页、桌面、手机都靠它。
- `packages/provider-core` 是适配器接口。各 `packages/provider-*` 放某一家的协议。`apps/server` 再把它们接进编排。
- `packages/effect-codex-app-server`、`packages/effect-acp` 是两套协议的 Effect 客户端。前者大量是生成代码。
- `apps/server` 直接依赖 `@anthropic-ai/claude-agent-sdk` `^0.3.321`、`@cursor/sdk` `1.5.5`、`@muse-code/sdk` `1.4.6`，以及上面的 provider 包。
- `infra/relay` 是他们云上的中继（T3 Connect），不是家里这台机器上的进程。
- `packages/ssh`、`packages/tailscale` 给桌面和远程路由用。`packages/secret-provider-*` 接外部密钥后端（看到的实现是 1Password）。`packages/source-control-*`、`packages/issue-tracker-*` 接 GitHub、GitLab 等和 Linear、Jira。

| 包 | 行数 | 它是什么 | 对 Clio |
| --- | ---: | --- | --- |
| `apps/server` | 787,743（测试 360,656） | 持有代理进程、终端、Git、库 | 要改：学设计，不整包搬 |
| `apps/web` | 540,594 | React 网页客户端 | 不要 |
| `apps/mobile` | 271,183 | 正式手机端（React Native / Expo） | 不要整包；交互另文 |
| `packages/client-runtime` | 173,956 | 三端共用的连接和状态 | 要改：重连形状可参考 |
| `apps/mobile-nitro` | 159,849 | 不用 RN 的试验移植 | 不要整包 |
| `apps/desktop` | 85,846 | Electron 壳，内嵌服务 | 不要拿它当常开进程 |
| `scripts` | 75,548 | 开发、打包、场景测试 | 不要 |
| `packages/shared` | 65,340 | 含 `node:sqlite` 客户端 | 要改：库驱动的思路 |
| `packages/effect-codex-app-server` | 62,499 | Codex app-server 的 Effect 绑定，多半生成 | 不要抄生成物 |
| `packages/contracts` | 40,579 | 协议和 Schema | 要改：Clio 用 Zod |
| `infra/relay` | 32,016 | T3 Connect 云中继 | 不要 |
| `packages/source-control-github` | 31,529 | GitHub | 不要 |
| `packages/provider-opencode` | 28,949 | OpenCode | 不要 |
| `packages/effect-acp` | 28,621 | ACP 的 Effect 客户端 | 要改：Clio 用官方 ACP SDK |
| `packages/provider-acp` | 24,398 | 通用 ACP 适配 | 要改 |
| `packages/provider-cursor` | 18,960 | Cursor SDK；界面上叫 Grok Build | 不要 |
| `packages/provider-pi` | 18,306 | 驱动 Pi 这个 CLI | 不要；和 Clio 进程内的 pi-ai 不是一回事 |
| `packages/provider-core` | 15,939 | 适配器接口、用量解析、环境变量合并 | 要改 |
| `packages/source-control-gitlab` | 15,144 | GitLab | 不要 |
| `evals` | 13,318 | 评测 | 不要 |
| `packages/provider-acp-registry` | 11,424 | 从目录安装 ACP 代理，含 Gemini CLI | 要改 |
| `packages/source-control-azure-devops` | 9,376 | Azure DevOps | 不要 |
| `packages/issue-tracker-linear` | 7,918 | Linear | 不要 |
| `oxlint-plugin-t3code` | 7,646 | 自家 lint 规则 | 不要 |
| `packages/provider-muse` | 7,645 | Muse Code | 不要 |
| `packages/source-control-forgejo` | 7,283 | Forgejo | 不要 |
| `packages/ssh` | 6,247 | SSH 隧道 | 不要 |
| `packages/source-control-bitbucket` | 5,753 | Bitbucket | 不要 |
| `packages/source-control-gitcafe` | 5,640 | Gitcafe | 不要 |
| `native` | 5,365 | Rust 资源监视进程 | 有用：空闲时少采样 |
| `packages/source-control-tanstack-source` | 5,178 | TanStack 源码托管 | 不要 |
| `infra/task-cache` | 5,056 | 构建缓存 | 不要 |
| `packages/source-control-core` | 4,538 | 源码托管公共层 | 不要 |
| `.github` | 4,468 | CI | 不要 |
| `apps/marketing` | 3,156 | 营销站 | 不要 |
| `packages/provider-fx` | 2,901 | fx | 不要 |
| `packages/source-control-cursor-origin` | 2,605 | Cursor 的代码托管 | 不要 |
| `packages/issue-tracker-jira` | 2,169 | Jira | 不要 |
| `packages/provider-kiro` | 1,815 | Kiro | 不要 |
| `packages/tailscale` | 1,418 | Tailscale 端点 | 有用的是「有这条路由」；Clio 已定自己的 Headscale，不搬这个包 |
| `packages/provider-testing` | 611 | 驱动测试辅助 | 有用：录制回放的测法 |
| `packages/audio-cpp` | 533 | 本地语音原生层 | 不要；Clio 语音在手机上 |
| `packages/secret-provider-core` | 433 | 外部密钥后端接口 | 要改 |
| `packages/secret-provider-onepassword` | 354 | 1Password | 不要，除非以后自己要接 |
| `packages/source-control-testing` | 343 | 测试辅助 | 不要 |
| `apps/docs` | 308 | 文档站 | 不要 |
| `packages/source-control-definitions` | 50 | 类型 | 不要 |
| `packages/secret-provider-definitions` | 7 | 类型 | 不要 |

工作区里还有根上的 `vite.config.ts`（949 行），算进了上面的合计，不单列成包。

## 2. 服务端

`docs/internals/01_architecture.md` 把边界写死了：执行留在拥有工作区的那台机器上。网页、桌面、手机只通过已鉴权的 RPC 遥控。远程客户端不能拿自己的磁盘或密钥冒充那台机器。

服务端源码目录（只列文件夹，行数含其中测试）：

| 目录 | 行数 | 做什么 | 对 Clio |
| --- | ---: | --- | --- |
| `orchestration-v2` | 283,670 | 会话编排、事件、回合、恢复 | 要改 |
| `provider` | 71,276 | 各家 CLI/SDK 的进程和登录 | 要改；红线文件不学 |
| `mcp` | 45,505 | 自己当 MCP 服务，给代理工具 | 要改 |
| `vcs` | 34,337 | Git 工作树、检出 | 不要 |
| `cloud` | 19,577 | T3 Connect、Clerk、开机服务清单 | 开机服务有用，云不要 |
| `cli` | 18,929 | `t3` 命令 | 有用：看到无界面怎么跑 |
| `peer` | 18,872 | 两台环境互相当 MCP 客户端 | 要改：Clio 只有一个大脑，多机链接先不做 |
| `preview` | 18,234 | 内置浏览器、无头 Chromium | 不要 |
| `project` | 16,298 | 编程项目 | 不要 |
| `device` | 15,909 | iOS 模拟器、安卓模拟器 | 不要 |
| `workflows` | 15,658 | 用脚本把代理和审批串起来 | 不要 |
| `speech` | 15,542 | 本机语音转写（onnxruntime） | 不要 |
| `persistence` | 14,397 | SQLite；迁移目录一共 164 个 `.ts` | 要改 |
| `pullRequest` | 12,950 | PR | 不要 |
| `git` | 12,868 | Git | 不要 |
| `workspace` | 12,670 | 工作区和任务目录 | 不要 |
| `auth` | 11,829 | 配对、会话、DPoP | 要改 |
| `usage` | 11,639 | 用量、价格、额度源 | 要改；红线文件不学 |
| `terminal` | 10,306 | 终端（node-pty） | 不要 |
| `scheduledTasks` | 7,535 | 定时任务和 webhook | 要改 |
| `resourceTelemetry` | 7,461 | 内存和 CPU 采样 | 有用 |
| `integration` | 6,385 | 集成测试 | 有用：测法 |
| `process` | 5,871 | 子进程 | 有用 |
| `textGeneration` | 5,048 | 标题、提交说明这类小文本 | 要改 |
| `assets` | 4,731 | 上传和访问票据 | 要改 |
| `sourceControl` | 3,562 | 把各家托管接到服务里 | 不要 |
| `guest` | 3,009 | 访客分享 | 不要 |
| `policy` | 2,981 | 企业托管策略 | 不要 |
| `issue` | 2,685 | Issue | 不要 |
| `environment` | 2,452 | 这台机器的环境身份 | 有用 |
| `mcpApps` | 2,345 | MCP 小应用的服务端快照 | 要改 |
| `telemetry` | 2,333 | 产品分析上报 | 不要 |
| `htmlRender` | 2,314 | 把 HTML 交给客户端画 | 有用 |
| `feedback` | 2,224 | 反馈 | 不要 |
| `relay` | 2,128 | 连他们的云中继 | 不要 |
| `checkpointing` | 2,014 | 隐藏 Git ref 做快照 | 第二期再看，第一期不要 |
| `observability` | 1,791 | 追踪 | 有用 |
| `secrets` | 1,394 | 向用户要密钥、只存引用 | 要改 |
| `diagnostics` | 1,143 | `doctor` | 有用 |
| `milestones` | 1,619 | 产品里程碑 | 不要 |
| `background` | 1,064 | 有活时阻止睡眠 | 有用 |
| `desktopUpdate` | 567 | 桌面自更新 | 不要 |
| `review` | 446 | 审查辅助 | 不要 |
| `triage` | 781 | 用代理看自己的故障 | 不要 |
| `scheduling` | 174 | 空闲时少查库的到期提示 | 可直接复用 |

根上还有 `server.ts`（1,467 行，把 Layer 拼起来）、`ws.ts`（4,952 行，WebSocket RPC）、`http.ts`（1,070 行）。传输层按 `docs/internals/02_effect-services.md` 只做三件事：解码、调一个服务方法、把错误映射出去。

### Effect 4 怎么分层

目录钉的是 `effect` 和 `@effect/platform-node` `4.2.0`（`pnpm-workspace.yaml` 的 catalog）。写法是 Effect 4：`Context.Service`、`Schema.TaggedError`、`Effect.fn` 打点（`docs/internals/02_effect-services.md`）。一个功能一个服务模块，顺序是错误、服务标签、`make`、`layer`。依赖从环境里 `yield*` 出来，不在构造函数参数里传来传去。`ManagedRuntime` 只允许出现在进程边界（HTTP、CLI、React），不许出现在领域服务里。

这意味着几乎每个文件都返回 `Effect`。搬进 Clio 的 Hono 大脑，要么把 Effect 整套带上，要么按设计重写。ADR-0013 已经定了不改用 Effect。这次看到的规模支持那个决定：只编排目录就有 28 万行。

### Provider 怎么接

编排只看能力，不看厂商名字（`docs/internals/03_providers.md`）。一家没有的能力就关掉，让编排自己降级。没有的权限模式不许用「自动替用户点同意」假装有。默认开着的实例是 `codex` 和 `claudeAgent`；`cursor`、`fx`、`kiro`、`muse`、`pi`、`opencode`、`antigravity` 默认关着（`packages/contracts/src/settings.ts` 约 1998–2006 行）。

| 驱动 | 怎么接 | 对 Clio |
| --- | --- | --- |
| Claude | `@anthropic-ai/claude-agent-sdk` 的 `query()`。适配器 `orchestration-v2/Adapters/ClaudeAdapterV2.ts`，约 1.8 万行。登录走官方 `claude auth login`，只把一次性码写进 stdin（`provider/ClaudeAuth.ts` 第 24–27 行写明不读、不存、不发送凭据） | 要改。Clio 第一期用它当管道，并读 `get_usage` |
| Codex | 子进程 `codex app-server`（`provider/CodexProvider.ts` 第 671 行 `command: ${binaryPath} app-server`）。协议包是生成的 | 要改。Clio 走官方 app-server，不抄 Effect 生成物 |
| Grok Build | 文档写通过捆绑的 Cursor SDK，驱动 id 仍是 `cursor`（`docs/user/providers-grok.md`）。包是 `@cursor/sdk` | 不要。这是编程代理，不是 Clio 的国产模型接口 |
| Antigravity | 独立驱动和登录（`provider/AntigravityAuth.ts`） | 不要。它是 Google 的编程代理 |
| Gemini CLI | 没有 `provider-gemini` 包。ACP 目录的测试夹具把它写成一个可安装代理：`agentId: "gemini"`，包名 `@google/gemini-cli`（`packages/provider-acp-registry/src/server/AcpRegistrySupport.test.ts`） | 要改。Clio 用 `gemini --acp`，学「严格按 ACP、不按厂商开小灶」 |
| OpenCode、Kiro、Muse、fx、Pi CLI | 各自一个 `packages/provider-*` | 不要。Pi 那个包是去跑 Pi CLI，Clio 的引擎是进程里的 `pi-ai` / `pi-agent-core` |
| 通用 ACP | `packages/provider-acp`。文档要求非官方代理严格按规范，缺能力就降级（`docs/internals/03_providers.md`） | 要改 |

流式：适配器把厂商事件收进来，写成回合里的条目（`orchestration-v2/ProviderEventIngestor.ts`），再由事件库提交之后才通知订阅者。客户端看到的是已经落库的事件，不是进程里的一块临时缓冲。

中断和插话绑在具体的 `providerTurnId` 上（`orchestration-v2/ProviderTurnControlService.ts` 的 `interrupt` 和 `steer`）。确认中断的超时是 2 秒，超时后错误里带 `unresponsive`，出路是强制停止。Claude 有一条写在适配器上的坑：必须迭代 Query 对象本身；对底层生成器调用 `return()` 会排在尚未完成的 CLI 读后面，中断会死锁（`ClaudeAdapterV2.ts` 第 1384–1386 行）。SDK 的 `query()` 启动本身没有上限，T3 加了 5 分钟的启动超时和 90 秒的 MCP 注册超时（同文件第 420–421 行、第 2138–2146 行）。`resume`、`resumeSessionAt`、`forkSession` 都在这个适配器里。

文档把几条跨厂商的坑写在 `docs/internals/03_providers.md`：提供方往往要等会话打开才报出配置；在它登记这条提示之前取消，可能被忽略或把会话挂死；每条结束路径都要收尾还开着的工具、子代理和请求；配额错误要标成 `usage_limit` 并带上重置时间。这些 Clio 用得上。

`apps/server/src` 里没有 `setuid`、`setgid`、`runuser`。官方 CLI 和大脑跑在同一个系统用户下，靠实例自己的环境变量（例如各自的配置目录、`HTTPS_PROXY`）分开。Clio 的「单独系统账号 + 网络笼子」源码里没有现成实现，要自己做。这里不涉及伪装所在地：T3 只是把实例配置的代理变量传给子进程。

另外有一套 Codex 的自建 OAuth：发现 `https://auth.openai.com/.well-known/openid-configuration`，客户端 id 要匹配 `oaiapp_`，范围含 `chatgpt.tokens.use.direct`（`provider/CodexChatGptAuth.ts` 第 39–40、78、641 行）。这是让 T3 自己去注册并拿令牌。Clio 的计划是让官方 app-server 自己登录。这套不学。

### 子代理和编排

代理通过 T3 自己的 MCP 工具派活。`delegate_task` 在 `mcp/toolkits/orchestrator/tools.ts` 第 94–96 行：只给子任务正文，不带父会话历史；要单独检出就用 `isolation: 'worktree'`。旁边有 `task_status`、`task_cancel`。这个工具对外部 MCP 客户端隐藏（`hiddenFromOutsideClients`）。

子代理的更新按子代理路由，不按当前这一回合（`docs/internals/03_providers.md`）。恢复时，委托出去的子任务行先留着，等子任务自己收尾（`ProviderRuntimeRecoveryService.ts` 第 322–323 行注释）。Clio 的「闲聊里派后台帮手」可以学这个路由，工作树检出是编程场景，第一期不要。

### 审批和权限

四种模式：Supervised、Auto-accept edits、Auto、Full access（`docs/user/permission-modes.md`）。新线程默认是 Full access。原则是只暴露提供方自己能执行的模式。

用户回应之前，调度会先把「已解决」落库；还停在 pending 的请求不能执行（`orchestration-v2/RuntimeRequestService.ts` 第 89–90 行）。这和 Clio「先落库再暂停」同向。

重启或关机时，活着的提供方回调没了。提问可以改成一条还能回答的消息；其余 pending 请求被取消，文案是 `Cancelled because the server restarted/shut down before the provider work completed.`（`ProviderRuntimeRecoveryService.ts` 第 297–329 行）。Clio 要审批一直等、不因重启取消，这一条不学。没跑完的工具，T3 也是取消并记一笔，不是按 Clio 的「补一条中断结果再继续」来做。

### 事件、库、断线

库是 Node 自带的 `node:sqlite`（`packages/shared/src/nodeSqliteClient.ts`）。文件是 `<数据目录>/userdata/statev2.sqlite`（`config.ts` 第 157 行）。`PRAGMA journal_mode = WAL`，`synchronous = NORMAL`，WAL 上限 128 MiB（`persistence/Sqlite.ts` 第 23、85–95 行）。`persistence/Migrations/` 顶层 153 个迁移文件，子目录里还有 11 个被它们引用的片段，一共 164 个 `.ts`。

事件表 `orchestration_v2_events`：自增 `sequence`、唯一 `event_id`、`command_id`、`thread_id`、`payload_json`（`persistence/Migrations/055_OrchestrationV2.ts` 第 19–32 行）。回执表 `orchestration_v2_command_receipts` 用 `command_id` 当主键（同文件第 41–51 行）。投影才是读模型。`EventSink.ts` 在同一个 `sql.withTransaction` 里写事件、投影、回执和 outbox，提交之后才通知订阅者（约第 1000–1028 行）。外部动作由 effect worker 事后做，再以命令灌回来。跟丢了提供方进程的 outbox 效果作废，不重放（`01_architecture.md`）。

事件日志不是永久全量。`ProjectionMaintenance.ts` 把保留窗口定成 1 天（`RETAINED_EVENT_HISTORY`，第 55 行）：上一轮留下的水位线过了一天才删到那里，所以至少留着一天（第 545–546 行）。回执为了幂等继续留着。实时补事件最多 128 条或 1 MiB（`orchestration-v2/ThreadStream.ts` 第 31–33 行）；超过就让客户端拿快照，避免半截重放（`ProjectionMaintenance.ts` 第 578 行注释）。Clio 要事件按序号一直能补，保留多久得自己定，不能照搬「只留一天」。

### 用量

合规的两条：

- Claude：Agent SDK 的 `get_usage`。`provider/claudeUsageLimits.ts` 第 32 行注明 SDK 还没给花费预算的类型，百分比已经是 0–100。`ClaudeProvider.ts` 第 323 行：调用失败和「没有订阅窗口」要分开。
- Codex：app-server 的 `account/rateLimits/read`（`CodexProvider.ts` 第 715 行）。

本地账本扫官方 CLI 自己的 jsonl。Claude 的去重在 `provider/Drivers/claudeUsage.ts` 第 18–22 行：同一个 `dedupeKey` 只计一次，每个通道取最大值。价格来自 LiteLLM 的 `model_prices_and_context_window.json`（`usage/UsageService.ts` 第 86–88 行）。仓库里搜不到 `models.dev`。默认把扫到的历史留 92 天，因为 Claude 自己大约 30 天会清（`docs/user/usage.md`）。小任务（标题、提交说明）排除在统计外。

Clio 价格表用 models.dev，分档算法可以参考 LiteLLM 那段，数据源换掉。扫 jsonl 只抄次数和 token，这个字段映射能改编。红线那几条见第 6 节，不在这里学。

### MCP 宿主和 MCP 小应用

设置里的 MCP 服务器会注入提供方会话。T3 自己也暴露 MCP，让代理操作线程、项目、编排（`mcp/`）。Clio 第一期的 MCP 是去连考证知识库，方向相反：Clio 当客户端。当服务端给「后台帮手」用，可以以后再学 `delegate_task` 的形状。

MCP 小应用：服务端 `mcpApps/` 做快照和模型上下文；契约在 `packages/contracts` 的 mcpApps；桥在 `packages/client-runtime` 的 mcpApps。网页用沙箱 iframe，手机用中继页。计划里已经决定手机侧改成 Swift，服务端用普通 TypeScript 把资源转过去。这里的判断是要改：限额、显示模式、快照可以改编，Effect 服务层重写。

### 定时任务、附件、设备

定时任务在 `scheduledTasks/`，配合 `scheduling/DueHint.ts`。`DueHint` 只有约 30 行：记得下次什么时候有活，空闲的调度周期就跳过 SQL；写路径要 `invalidate`；超过 10 分钟仍会再查一次，防止漏掉失效。这段逻辑短，剥掉 `Effect.sync` 就能用。定时把模型叫起来说一句话，和 Clio「先由程序判断该不该开口」不是同一条，那部分不要照搬。

附件限额在 `packages/contracts/src/chatAttachment.ts`：单图 10 MB，单文件 50 MB，直连最大 2 GB，多图合计 80 MB。未完成的 `.part` 超过 1 小时删掉，挂在 pending 线程段上的文件超过 24 小时删掉（`attachmentStore.ts` 第 33–34、277–315 行）。上传地址本身 10 分钟过期（`packages/contracts/src/assets.ts` 的 `ATTACHMENT_UPLOAD_URL_TTL_MS`）。路径要经过规范化，防止跑出附件目录。这些数字和检查可以改编。

设备（`device/`，`docs/user/devices.md`）是在线程旁边看 iOS 模拟器、安卓模拟器，并用 `agent-device` 去点。视频从环境服务器转出去。这是编程工作台的功能。Clio 第一期不要。

### 远程、多机、鉴权

每条连接都是一个客户端对上一个环境，走 HTTP 和 WebSocket。局域网、Tailscale、SSH、T3 Connect 只改变怎么到达，不改变谁在执行（`docs/internals/05_remote.md`）。路由不能被信任：打不通时不能改连客户端自己的本机。

配对：`t3 pair` 出一次性配对材料，文档写明配对码不进日志（`docs/user/background-service.md`）。设备会话默认 30 天（`auth/SessionStore.ts` 第 492 行 `DEFAULT_SESSION_TTL`）。令牌用 DPoP 绑请求（`auth/dpop.ts`，`auth/http.ts` 会检查 `DPoP` 证明）。新设备可以要求已有设备批准（`t3 auth` 的 connect-device）。

多机：一台环境可以用 OAuth 客户端 `t3code-peer-link` 登录另一台的 `/mcp`（`05_remote.md`）。权限只能往下收紧。Clio 第一期只有一个大脑，这套先不要。T3 Connect 和 Clerk 是他们的云，Clio 不用。

### 配置和密钥放哪

默认家目录是 `~/.t3`。数据在 `userdata/`：`statev2.sqlite`、`settings.json`、`attachments/`、`logs/`。后台服务的环境变量在 `~/.t3/service.env`，原文写入，不经过 shell 展开（`docs/user/background-service.md`）。`PATH`、`T3CODE_HOME` 不能在这个文件里覆盖。

服务端密钥是 `userdata/secrets/<名字>.bin`。目录 `0700`，文件 `0600`，先写临时文件再改名（`auth/ServerSecretStore.ts` 第 174–189、220–235 行）。这段代码把字节原样写入，没有再加密。桌面包了 `@napi-rs/keyring`（`apps/desktop/package.json`），那是桌面进程的钥匙串；无界面的 `t3 serve` 不走它。Clio 要求数据文件夹里的密钥加密存放，不能照这个明文文件来。

设置里的 MCP 密钥走引用，解析后才交给进程（`secrets/SecretRequests.ts` 第 1 行：答案留在密钥库，编排只记请求状态）。「设置里写引用、值在别处」这层可以学；存放方式要改成加密。

## 3. 桌面壳，以及 Mac mini 能不能当常开服务器

能。常开用的是命令行服务，不是 Electron。

- `t3 serve` 不开浏览器（`docs/user/cli.md`）。可加 `--lan`、`--host`、`--port`、`--base-dir`。
- `t3 service install` 把它装成后台服务。macOS 写成用户 LaunchAgent：`RunAtLoad`、`KeepAlive`、`ProcessType` = `Interactive`（`cloud/bootService.ts` 的 `renderBootServicePlist`，约第 154–207 行）。标签路径在 `~/Library/LaunchAgents/`（`serviceLauncher.ts` 第 213–216 行）。安装出来的程序参数是 `serve`（`serviceLauncher.ts` 第 88–90 行）。
- 文档写明：macOS 在登录时启动，注销就停；要无人值守就保持登录并且不要睡（`docs/user/background-service.md`）。`ProcessType` 设成 Interactive，是为了避开后台节流（plist 注释，第 160–161 行）。
- 有代理在跑，或有还在等检查的 PR 时，才用 `caffeinate -i -w <服务器pid>` 挡住空闲睡眠，活干完再留 60 秒（`background/KeepAwake.ts` 第 23–24、74–78、158–169 行）。等着人审批的请求不挡睡眠。空闲的 Mac mini 仍会按系统设置去睡。
- 资源监视是随服务拉起的 Rust 子进程。没有客户端在看时，采样间隔写成 0，注释说边车把 0 当成「只在被点名时采样」；有人看时 1 秒一次，电池 5 秒，锁定、低电量或过热 15 秒（`resourceTelemetry/NativeTelemetryClient.ts` 第 42–46、271–286 行）。
- 预览用的无头 Chromium（依赖 `playwright-core`）、语音用的 onnxruntime、终端用的 node-pty，都是用到才起。`server.ts` 里没有启动 `app-server` 或 Claude 的入口。健康检查被要求保持被动，不许为了探活去打开会话（`docs/internals/03_providers.md`）。各家 CLI 随会话起来，这次没有看到开机就拉起全部 CLI 的代码。
- Apple 芯片有现成的 `t3` 二进制。Intel Mac 没有独立二进制，文档让人用桌面版或自己编译（`docs/user/install.md` 的 Intel Macs 一节）。
- 代理要读「桌面 / 文稿 / 下载」时，要给这个 launchd 程序完全磁盘访问权限（`docs/user/background-service.md`）。

源码和用户文档里都没有空闲内存、空闲功耗的实测数字。能确定的只有：常驻的是 Node 服务进程，外加一个空闲时不按秒采样的资源边车；Electron、浏览器、语音模型和官方 CLI 不是空闲常驻。真要数字，得在那台 Mac mini 上对 `t3 serve` 量一次，这次审计没有跑进程。

桌面壳会自己拉起服务（测试里看到启动 `bin.mjs`，`apps/desktop/src/backend/DesktopBackendManager.test.ts`）。拿 Mac mini 当中枢时不要开这层：多一个 Electron，还有截图、辅助功能、Passkey 这些 Clio 用不上的原生模块。那些模块要求放在子进程里，避免拖垮主进程（`01_architecture.md` 的 Desktop process isolation）。

和 Clio 的差别：T3 的常开单位是「一个已登录的 macOS 用户」。注销、没人登录、系统睡眠，服务都不在。Clio 若把大脑放在 Mac mini 上，要用开机自启并且自己决定睡不睡，不能假设 `t3 service install` 已经等于「插电就永远在」。

## 4. 每一项功能的判断

判断用四个词：有用（值得知道，先不搬代码）、可直接复用（逻辑短，改几行就能进普通 TypeScript）、要改（学设计，用 Clio 自己的栈重写或只改编其中纯函数）、不要（第一期不该进 Clio）。踩红线的另标「Clio 不学」。

| 功能 | 判断 | 理由 |
| --- | --- | --- |
| 整仓当基座改成有人味的 App | 不要 | 260 万行的编程工作台，Effect 4，三个月 1.5 万次提交 |
| 无界面服务常开在 Mac mini | 有用 | `t3 serve` + launchd 已经能这样做；睡眠和登录限制要自己补 |
| Electron 桌面壳 | 不要 | 常开不需要它 |
| Effect 服务分层 | 不要 | ADR-0013 已定 Hono。这里只当写法参考 |
| 事件表 + 回执 + 同一事务 | 要改 | `055_OrchestrationV2.ts`、`EventSink.ts`。Clio 用普通 TypeScript 和 `node:sqlite` 重写 |
| 事件只留约一天 | 不要 | Clio 要按序号补历史，保留期自己定 |
| 断线按序号补，超窗改拿快照 | 要改 | `ThreadStream.ts` 的 128 条 / 1 MiB。补事件的形状有用，窗口按 Clio 的库来 |
| 重启取消审批 | 不要 | `ProviderRuntimeRecoveryService.ts` 第 329 行。Clio 要一直等 |
| 崩溃后把没做完的工具收成取消 | 要改 | 收尾这件要做；Clio 补的是「已中断」结果，不重跑 |
| 中断绑 `providerTurnId`，Claude 要迭代 Query | 要改 | `ProviderTurnControlService.ts`、`ClaudeAdapterV2.ts` 第 1384 行 |
| 插话等当前工具结束再并进同一回合 | 要改 | `steer`。和 ADR-0011 同向 |
| 启动超时（Claude 5 分钟） | 有用 | SDK 的 `query()` 启动没有上限，第 2138 行 |
| 只声明提供方真有的能力和权限 | 要改 | `03_providers.md`。Clio 接多家时用得上 |
| Claude Agent SDK 驱动 | 要改 | 官方 SDK 可以当依赖；1.8 万行适配器不要整段搬 |
| `claude auth login` 不读凭据 | 要改 | `ClaudeAuth.ts` 这条原则照做。同仓库的重置券代码违反它，见第 6 节 |
| Codex app-server | 要改 | 官方进程和 `account/rateLimits/read`。Effect 生成包不抄 |
| Codex 自建 OAuth / 令牌经纪 | 不要 | `CodexChatGptAuth.ts`。让官方程序自己登录 |
| Cursor SDK / Grok Build | 不要 | 编程代理，驱动 id 是 `cursor` |
| Antigravity、OpenCode、Kiro、Muse、fx | 不要 | 编程代理 |
| Pi CLI 驱动 | 不要 | Clio 用的是进程内的两个 Pi 包 |
| 通用 ACP，含目录里的 Gemini CLI | 要改 | 严格按规范。Clio 用官方 ACP SDK 自己写客户端 |
| 按实例分开配置目录和环境变量 | 要改 | 两个账号不共用一份可变状态。没有独立系统用户 |
| `delegate_task` 和 worktree | 要改 / 不要 | 派后台帮手的路由可学；单独检出是编程场景，第一期不要 |
| 四种权限模式 | 有用 | 「不假装没有的模式」这条照做。默认 Full access 不适合 Clio |
| 审批先落库再执行 | 要改 | `RuntimeRequestService.ts` 第 89 行 |
| `get_usage` 和 Codex `rateLimits/read` | 可直接复用 | 官方通道。TypeScript 纯转换可改编，保留版权声明 |
| 扫 jsonl 统计 token | 要改 | `claudeUsage.ts` 的去重可改编。只抄数字，不存原文 |
| LiteLLM 价格表 | 有用 | 分档算法可参考。Clio 用 models.dev，仓库里没有 models.dev |
| 用量留 92 天 | 要改 | 和 Clio「自己存 92 天」一致。不要依赖 CLI 目录只留 30 天 |
| 直调 oauth usage、读令牌、兑换重置券、冒充 UA、wham、CLIProxy | Clio 不学 | 第 6 节 |
| 空闲压缩 | 要改 | 只压 Clio 自己的记录，不调 CLI 的压缩。ADR-0021 已收紧 |
| 额度恢复后自动继续 | 不要默认开 | T3 有这套。Clio 默认关，只有用户明确说过才继续一次 |
| 排队消息 | 要改 | 回合进行中再发的话可以排队。上限 Clio 自己定 |
| 小任务用便宜模型，不起一整段会话 | 要改 | `textGeneration/`。统计里排除它们 |
| MCP 客户端接入外部服务器 | 要改 | Clio 连知识库。上游目的地限制可以参考，这次没逐行拆 |
| T3 当 MCP 服务（线程、PR、预览） | 不要 | 工作台工具。以后的后台帮手只学 `delegate_task` 的形状 |
| MCP 小应用快照和桥 | 要改 | `mcpApps/`、client-runtime 的 host。手机侧改 Swift |
| 附件限额和过期 | 可直接复用 | 10 MB / 50 MB / 直连 2 GB，pending 24 小时，分片 1 小时 |
| 定时任务 / cron | 有用 | 到期缓存 `DueHint.ts` 可直接复用。不要用 cron 叫醒模型打招呼 |
| Webhook 触发 | 不要 | 个人助手第一期用不上 |
| 设备模拟器 | 不要 | `device/` |
| 内置浏览器和 Passkey | 不要 | `preview/`、桌面 webauthn |
| 终端 | 不要 | 第二期才谈跑命令 |
| 检查点 / 隐藏 Git ref | 不要 | 第一期不写文件 |
| PR、Issue、各家代码托管 | 不要 | `source-control-*`、`issue-tracker-*`、`vcs/` |
| 语音转写 | 不要 | Clio 用手机上的识别 |
| 访客链接 | 不要 | 只有主人一个人用 |
| 工作流脚本 | 不要 | `workflows/`，太重 |
| 企业托管策略 | 不要 | `policy/` |
| 配对码、30 天会话、DPoP | 要改 | 形状有用。Clio 的入网是 Headscale 预授权钥匙加配对，按 ADR-0016，不设 6 位码 |
| T3 Connect、Clerk、推送中继 | 不要 | `infra/relay`、`cloud/` |
| 多环境对等链接 | 不要 | 第一期一个大脑 |
| 密钥引用和外部保险库 | 要改 | 引用这层可学。服务端 `.bin` 明文落盘不能学，Clio 要加密 |
| `t3 doctor`、磁盘回收 | 有用 | 无人值守的自检。Clio 的体检清单是自己的 |
| 有活才 `caffeinate` | 有用 | 空闲仍会睡。Mac mini 要不要常亮，在系统设置里定 |
| 资源边车空闲不采样 | 有用 | 省一点醒着的开销。没有给出内存数字 |
| 录制真实传输再回放 | 有用 | `apps/server/package.json` 的 `record:*-replay`。夹具要先脱敏 |
| 产品分析遥测 | 不要 | `telemetry/` |
| 营销站和文档站 | 不要 | `apps/marketing`、`apps/docs` |

## 5. 风险

### 上游有多勤、改动有多伤

从 2026-09-13 到这个提交，`git rev-list --count` 是 15,042。按周粗看，9 月下旬每周两三百，10 月中升到每周一千上下，11 月中到 12 月中多数星期在 1,800 到 2,100。没有单独的破坏性变更清单。库表迁移目录一共 164 个 `.ts`（顶层 153 个），事件日志还会按天删。拿它当基座，等于每个星期都在追一套会改表的服务器。

提交很集中，少数作者占了大部分。这里不列名字。

### Effect 4 的学习和维护

服务端每个功能都是 Effect 服务，约定写在 `docs/internals/02_effect-services.md`，并且有审查清单对着查。新人要先会 Effect 4 的 Layer、Schema 错误和带名字的 span，才能改一个 RPC。Clio 的大脑若带上这套，后面每次跟上游都是 Effect 对 Effect。ADR-0013 用普通 TypeScript，维护面停在自己写的那一层。

### 测试

这次没有跑覆盖率。服务端 787,743 行里测试占 360,656 行，大约 46%，这是行数占比，不是覆盖率。工作区测试合计 756,627 行。值得学的是测法：用真的 Codex、Claude、Cursor、Pi 等录下传输，再放进编排和适配器（`apps/server/package.json` 的 `record:*` 脚本）。`docs/internals/03_providers.md` 写明不要手写协议帧去猜线上行为。

### 许可证

仓库根 `LICENSE` 是 MIT，版权 T3 Tools Inc.。多数包的 `package.json` 没写 `license` 字段；发布的 `t3` 包写了 MIT。`TRADEMARK.md` 写明 MIT 只覆盖源码，不含 T3 Code、T3 Connect、T3 Tools 这些名字、词标、图标和域名。改编进 Clio 时保留版权声明，README 致谢，不用它的名字和标识。

`third-party-licenses.config.json` 里登记的标识有 MIT、Apache-2.0、BSD-2-Clause、BSD-3-Clause、ISC、CC0-1.0、Unlicense，以及字体的 OFL-1.1。OFL 不是 MIT/Apache，字体可以随软件分发，但有自己的条件。Clio 只改编逻辑、不带走字体，就碰不到。

在 `json` / `md` / `toml` / `txt` 里检索 `GPL-2`、`GPL-3`、`LGPL`、`AGPL`、`SSPL`，没有命中。`third-party-licenses/onnxruntime-node-1.31.1.txt` 里有 Autoconf 的 GPL 例外说明，那是构建工具的样板文字，不是把 GPL 程序链进服务。

这次没有 `pnpm install`，也没有跑 license-checker，所以传递依赖的许可证没有全量扫过。上面是仓库自己提交的声明和文本检索。若以后真把某一段源码改编进 Clio，再对那段的直接依赖核一次。

## 6. 红线核对

下面六条照需求原文列出。这个提交里六条都有对应代码。标了「Clio 不学」的，不要改编、不要「只在 Mac 上启用」、不要包一层换个说法。

| 红线 | 这个提交里有没有 | 位置 | 判断 |
| --- | --- | --- | --- |
| 直调 `/api/oauth/usage` | 有 | `provider/claudeResetCredits.ts` 第 216–218 行：`GET https://api.anthropic.com/api/oauth/usage`，查询参数 `cedar_ember=1`、`skip_spend=1`。`usage/cliproxyApi.ts` 第 380 行再调同一个 URL | Clio 不学 |
| 读取 Claude 令牌 | 有 | `claudeResetCredits.ts` 第 194–200 行读 `<配置目录>/.credentials.json` 的 `claudeAiOauth.accessToken`。darwin 上这个函数直接返回空，不读文件（第 197 行），因为 macOS 上令牌在钥匙串里。非 macOS 会读。CLIProxy 那条路使用中心里的令牌，不看操作系统。`ClaudeAuth.ts` 第 26 行仍写「从不读取凭据」，和重置券这条路径矛盾 | Clio 不学 |
| 兑换重置券 | 有 | `consumeClaudeResetCredit` 向 `/api/organizations/{org}/reset_rate_limits` 发 POST，正文含 `program: "cedar_ember"`、`grant_id`、`request_id`（第 283–293 行）。`cliproxyApi.ts` 第 236–237 行还有 `https://chatgpt.com/backend-api/wham/rate-limit-reset-credits`，并用兑换结果码 `reset` / `nothing_to_reset` / `no_credit` / `already_redeemed` | Clio 不学 |
| 冒充官方客户端的 User-Agent | 有 | `withClaudeHeaders` 使用 `claude-cli/${version} (external, cli)`，并带 `anthropic-beta: oauth-2025-04-20`（第 203–208 行）。CLIProxy 的 Claude 请求把 UA 写成 `claude-code/2.1.273`，注释写没有这个 UA 时 OAuth usage 可能 429（`cliproxyApi.ts` 第 372–376 行）。Grok 使用 `grok-cli/1.0.77` 和 `x-xai-token-auth: xai-grok-cli`（第 363、415–419 行）。Codex 中心请求带 `Originator: Codex Desktop`（第 303 行） | Clio 不学 |
| 调用 `chatgpt.com/backend-api` | 有 | `cliproxyApi.ts` 第 236 行 `CODEX_BASE = "https://chatgpt.com/backend-api/wham"`，并请求其下的 `usage` 和重置券地址 | Clio 不学 |
| 多账号中转 | 有 | `usage/cliproxyApi.ts` 的 `makeCliproxyApi` 对用户配置的 CLIProxyAPI 中心发管理请求，按中心里的认证文件代发 Codex、Claude、xAI。`docs/user/faq.md` 写他们故意不做自动切换账号，以免触及服务条款；同时允许把外部中心的汇总额度显示出来（Usage 里的 Connect a hub）。显示和代发都在这套代码里 | Clio 不学 |

每个提供方实例各用一个配置目录，是本机隔离，不是上面说的中转。那一条留在第 4 节，判断是要改。

官方通道仍然在，Clio 走那边：Claude 的 `get_usage`（`provider/claudeUsageLimits.ts`），Codex 的 `account/rateLimits/read`（`provider/CodexProvider.ts` 第 715 行）。拿不到就显示不可用，不去补这些内部接口。

## 和已有结论的差异

先前的调研和这次对得上的部分没有改口：Effect 是骨架、事件和回执同一事务、重启会取消审批、红线在 `claudeResetCredits.ts` 和 `cliproxyApi.ts`。这次核对后需要改口的只有事实：

- 迁移目录一共 164 个 `.ts`（顶层 153 个）。当前库文件名是 `userdata/statev2.sqlite`。旧的 `state.sqlite` 只在回滚说明里出现（`persistence/Migrations/063_DropUnusedV1Projections.ts`）。
- 本机读 Claude 令牌的函数在 darwin 上直接放弃。红线代码还在，CLIProxy 在所有系统上都会用中心里的令牌。
- Claude 的 `query()` 启动超时现在写死为 5 分钟，旁边有注释说明 SDK 本身没有上限。
- 界面上的 Grok Build 走 Cursor SDK，驱动 id 是 `cursor`。
- macOS 后台服务是登录后的 LaunchAgent，空闲睡眠只在有代理工作时才挡。

未在这次打开每一行的部分：`McpGateway` 的上游地址限制、价格分档函数的全部分支、Antigravity 协议的每一条消息。上面表格里把它们标成「要改」或「不要」时，依据是目录职责和已经读到的入口，不是逐行证明里面没有第二处红线。红线检索覆盖了 `api/oauth/usage`、`reset_rate_limits`、`backend-api/wham`、`claudeAiOauth`、`cliproxy`、`cedar_ember`、`grok-cli/`、`x-xai-token-auth`，命中都在第 6 节那些文件里。
