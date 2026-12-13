日期：2026-12-13。来源：Claude 调研子代理。状态：已采纳。

# T3 Code 调研（给 Clio 参考）

调研对象：`pingdotgg/t3code`，MIT，版权 T3 Tools Inc.（`LICENSE`）。读的是 main 分支，忽略 `.repos/`。
所有路径都相对仓库根。写「未核实」的地方是我没从源码里确认的。

## 1. 架构概览

**形态**：Monorepo（pnpm 工作区，`pnpm-workspace.yaml`），根目录钉了 Node 26、`pnpm@12`（`package.json`）。

| 部分 | 路径 | 作用 |
|---|---|---|
| 服务端 | `apps/server` | 持有 provider 进程、终端、Git、检查点、持久状态。`docs/internals/01_architecture.md` 写明「执行留在拥有工作区的环境」 |
| 网页端 | `apps/web` | React 客户端 |
| 桌面端 | `apps/desktop` | Electron，内嵌服务端 |
| 手机端 | `apps/mobile`（Expo/RN）、`apps/mobile-nitro` | 有 Live Activity、小组件、MCP App WebView |
| 契约包 | `packages/contracts` | 线上协议和 Schema（`orchestrationV2.ts`、`rpc.ts`、`providerUsageLimits.ts`、`mcpApps.ts`、`chatAttachment.ts` 等） |
| 客户端运行时 | `packages/client-runtime` | 三端共用的连接管理、重连、多环境（`connection/`、`rpc/`、`mcpApps/host.ts`） |
| Provider 核心 | `packages/provider-core` | 适配器接口 `server/ProviderAdapter.ts`、用量解析 `server/usage.ts`、环境变量合并 `server/instanceEnvironment.ts` |
| 各家驱动 | `packages/provider-{acp,acp-registry,cursor,fx,kiro,muse,opencode,pi}`、`packages/effect-acp`、`packages/effect-codex-app-server` | 协议适配 |
| 其他 | `packages/ssh`、`packages/tailscale`、`packages/secret-provider-*`、`packages/source-control-*` | SSH、Tailscale、密钥、Git 平台 |

**怎么连各家模型（都是「驱动 CLI/SDK」，不是自己调模型 API）**

- **Codex**：起 `codex app-server` 子进程，走 stdio JSON-RPC（`apps/server/src/provider/CodexProvider.ts` 约 671 行 `command: ${binaryPath} app-server`）。协议类型是从 Codex 官方 schema 生成的（`packages/effect-codex-app-server/scripts/generate.ts`、`src/_generated/*`）。适配器在 `apps/server/src/orchestration-v2/Adapters/CodexAdapterV2.ts`。
- **Claude**：用 `@anthropic-ai/claude-agent-sdk`（`apps/server/package.json`，^0.3.321），`query()` 起 Claude Code CLI。适配器 `.../Adapters/ClaudeAdapterV2.ts`（约 1.8 万行）。用 `canUseTool` 接审批，`interrupt()`、`setPermissionMode()`、`forkSession`、`resume` 都用了。
- **其他**：Cursor、Pi（RPC）、OpenCode、Kiro、fx、Muse、Antigravity，以及通用 ACP 与 ACP Registry（`docs/internals/03_providers.md`）。ACP 一律严格按规范，不做按厂商的特判。
- **文本小任务**（标题、提交信息）：`apps/server/src/textGeneration/*`，可走 Codex/Claude 会话，或直接用 OpenAI/Anthropic/OpenRouter/兼容 API 的「text generator」（`docs/user/text-generation.md`）。

**Effect 用得有多深：是整个骨架，不是点缀。**

- 版本 `effect: 4.2.0`、`@effect/platform-node: 4.2.0`（`pnpm-workspace.yaml`），即 Effect v4 新写法（`Context.Service`、`Schema.TaggedError`、`Schema.Literals`）。
- 服务端每个功能都是 Effect Service，用 Layer 组装；传输层（WS RPC、HTTP、MCP、定时任务、CLI）只做「解码 → 调一个服务方法 → 映射错误」（`docs/internals/02_effect-services.md`）。
- Schema 就是协议：`packages/contracts` 全是 `effect/Schema`，客户端也用。
- 构建链用了 `@effect/tsgo`、`vite-plus`、自家 oxlint 插件（`oxlint-plugin-t3code`），规则还限制了 `node:` 内建模块的直接导入。
- 数据库是 `effect/sql` + 自写 `NodeSqliteClient`（`packages/shared/nodeSqliteClient`），用 Node 内建 SQLite，不是 better-sqlite3。迁移文件 166 个（`apps/server/src/persistence/Migrations/`）。

**对「抄进 Hono + 纯 TS」的意义**

1. 几乎不能整文件复制：每个文件都 import `effect/*`，返回 `Effect.Effect<A,E,R>`，并发靠 Fiber/Scope/Queue/Deferred。搬过来要么把 Effect 整套带上，要么改写成 async/await。
2. 能搬的是**设计和数据形状**：事件表结构、状态机、错误分类、测试思路。纯函数（如 `claudeUsage.ts` 里 `parseClaudeRecord`、`usagePricing.ts` 的算价）去掉 Schema 包装后改动很小。
3. 协议包 `effect-codex-app-server` 的 `_generated/` 是从 Codex 官方 schema 生成的。Clio 可以直接用 `codex app-server generate-ts` / `generate-json-schema`（官方命令，未核实 T3 具体怎么调用）自己生成 Zod/类型，不用抄 T3。
> 注：已被 ADR-0013 取代

4. Clio 的栈（Hono+ws+better-sqlite3+Zod）更轻。T3 的 Effect 方案换不来 Clio 要的东西，只会增加心智负担。结论：**学思路，重写**。

## 2. 功能映射表

图例：A=可直接改用（改动很小）；R=用纯 TS 重写；L=只学思路。

| 功能 | T3 路径 | 做什么 | 处理 | 备注 |
|---|---|---|---|---|
| Codex 驱动 | `apps/server/src/provider/CodexProvider.ts`、`.../Adapters/CodexAdapterV2.ts`、`packages/effect-codex-app-server/src/client.ts` | 起 `app-server`，请求/通知/服务端请求（审批）三类消息，握手探测 | R | 学：握手后再读配置、探测超时（`T3CODE_CODEX_PROBE_TIMEOUT_MS`）、`handleServerRequest` 回答审批。有 `testkit/fixtures/*/codex_transcript.ndjson` 录制回放，值得抄这个测试法 |
| Claude Agent SDK 驱动 | `.../Adapters/ClaudeAdapterV2.ts`、`apps/server/src/provider/ClaudeProvider.ts`、`provider/Drivers/ClaudeDriver.ts` | 包 `query()`、`canUseTool`、中断、fork、resume、子代理、后台任务 | R / L | 注意注释：SDK 的 `interrupt` 要迭代 Query 本身，否则会死锁（约 1384 行）；`query()` 启动无上限，T3 自己加了超时（约 2138 行）。这些坑值得记下 |
| 认证（Claude） | `apps/server/src/provider/ClaudeAuth.ts` | 起官方 `claude auth login`，把浏览器给的码写进 stdin | L | 文件注释写「T3 Code 从不读取、存储或发送 Claude 的凭据」。这个原则 Clio 应照做（但见第 4 节的例外） |
| 认证（Codex） | `provider/CodexChatGptAuth.ts`、`CodexManagedTokenBroker.ts`、`CodexManagedRuntime.ts` | 自己做 OAuth（发现 `auth.openai.com`、动态注册 `oaiapp_` 客户端、scope `chatgpt.tokens.use.direct`），再通过本地 socket 给 Codex 供令牌 | L | 走的是 OpenAI 的「令牌共享」机制，看起来是官方通道，但我没核实 OpenAI 是否对第三方开放（未核实）。Clio 的计划是用官方 app-server 自己的登录，更安全，不必学这套 |
| 用量：本地账本扫描 | `apps/server/src/usage/usageTranscriptReader.ts`、`usageScanCache.ts`、`UsageService.ts`、`provider/Drivers/claudeUsage.ts`、`codexUsage.ts` | 读 `~/.claude/projects/**.jsonl`、Codex 会话 jsonl，去重（message id+request id，同 key 取各通道最大值），并计入顾问模型、1 小时缓存写入 | R | `claudeUsage.ts` 里的字段映射和去重规则可直接参考。Clio 用自己的 SQLite 事件账本更干净，不必扫文件；但 CLI（Claude/Codex）跑在别的 Linux 用户下时，仍要读它们的 jsonl，这套逻辑有用 |
| 用量：价格 | `apps/server/src/usage/usagePricing.ts`、`UsageService.ts` 约 85 行 | 价格来自 **LiteLLM** 的 `model_prices_and_context_window.json`（raw.githubusercontent.com，失败时走 GitHub API），支持快速档、长上下文分档、用户自定义价、模型别名映射 | R | **没有用 models.dev**。我也在仓库里搜了 `models.dev`，没有结果。Clio 用 models.dev 要自己写；LiteLLM 的分档（`readContextTiers`）和快速档倍率逻辑值得参考 |
> 注：已被 ADR-0016 取代

| 用量：保留期 | `docs/user/usage.md` | 默认保留 92 天（因 Claude 自己 30 天清理），可配 | L | Clio 要 30 天历史，同样要自己存，别依赖 CLI 目录 |
| 额度窗口：Claude | `apps/server/src/provider/claudeUsageLimits.ts`、`ClaudeProvider.ts` | 用 SDK 官方的 `get_usage` 控制请求（类型 `SDKControlGetUsageResponse`、`SDKRateLimitInfo`），转成 5 小时/每周/按模型的窗口 | R | **这是合规的路线**，Clio 应走这条。见第 4 节 |
| 额度窗口：Codex | `provider/CodexProvider.ts` 约 715 行、`provider/codexUsageLimits.ts` | 调官方 app-server 的 `account/rateLimits/read`，并监听 `account/rateLimits/updated` 通知；返回里带 `primary`/`secondary`（`usedPercent`、`windowDurationMins`、`resetsAt`）和 `rateLimitResetCredits` | R | 官方协议内，安全。样例见 `testkit/fixtures/thread_fork_native_prior_turn/codex_transcript.ndjson` |
| 额度：重置券 | `provider/claudeResetCredits.ts` | 直接调 `api.anthropic.com/api/oauth/usage?cedar_ember=1` 与 `POST /api/organizations/{org}/reset_rate_limits` | **不要抄** | 未公开端点 + 读 OAuth 令牌，见第 4 节 |
| 额度：外部中心 | `usage/cliproxyApi.ts` | 对用户自己的 CLIProxyAPI 中心发管理请求，再由中心转发到 `api.anthropic.com/api/oauth/usage`、`chatgpt.com/backend-api/wham`、`cli-chat-proxy.grok.com` | **不要抄** | 带伪造 UA（`claude-code/2.1.273`、`grok-cli/…`）。见第 4 节 |
| 通用 HTTP 额度源 | `docs/user/usage.md`「Connect an HTTP quota source」、`usage/UsageLimitSources.ts` | 用户自托管 GET 接口返回统一 JSON | L | 这是个干净的扩展点，Clio 想接别的额度源时可借这个形状 |
| 审批 / 权限请求 | `orchestration-v2/RuntimeRequestService.ts`、`persistence/Migrations/055_OrchestrationV2.ts`（表 `orchestration_v2_projection_runtime_requests`）、`docs/user/permission-modes.md` | 请求先落库（status/payload_json），用户回应时先持久化「resolved」，再由 `RuntimeRequestService.respond` 转交给 provider 会话 | R | 思路与 Clio 的「先落库再暂停」一致：`respond` 里明确写了「Dispatch 在此之前已持久化 resolution，pending 的请求不可执行」。**差异**：T3 重启后把 live 回调的审批取消（`ProviderRuntimeRecoveryService.ts` 约 329 行 `Cancelled because the server restarted…`），只有「提问」可转成消息让用户重答。Clio 要「无超时、批准后复核」，得自己加 |
| 权限模式 | `docs/user/permission-modes.md`、`docs/internals/03_providers.md` | Supervised / Auto-accept edits / Auto / Full access；原则「不模拟 provider 没有的模式，不用自动回答审批来假装」 | L | 这条原则很好，Clio 应采用 |
| 会话与持久化 | `orchestration-v2/EventSink.ts`、`EventStore.ts`、`CommandReceiptStore.ts`、`EffectOutbox.ts`、迁移 055 | 事件表 `orchestration_v2_events(sequence AUTOINCREMENT, event_id UNIQUE, command_id, thread_id, …, payload_json)`；命令回执表 `orchestration_v2_command_receipts(command_id PK, result_sequence, status)`；事件+投影+回执+outbox 在**同一个数据库事务**提交，之后才通知订阅者，外部副作用由 EffectWorker 事后执行并以命令回灌 | R（最该学） | 与 Clio 的「追加式事件+序号续传+幂等请求 ID」几乎同构。`docs/internals/01_architecture.md`「Durable intent and side effects」是最短的说明。注意：事件日志只留**有界重放窗口**，投影才是真相（和 Clio「事件追加不删」不同，Clio 要自己定保留策略） |
| 断点续传 / 订阅 | `orchestration-v2/ThreadStream.ts`、`EventStore.read({afterSequence})`、`ShellStream.ts`、`packages/client-runtime/src/rpc/*`、`connection/supervisor.ts` | 按序号读事件、客户端重连监督 | R | `afterSequence` 读法可照搬；重连/多路由逻辑在 client-runtime，Swift 端要自己写 |
| 崩溃恢复 | `orchestration-v2/ProviderRuntimeRecoveryService.ts`（`recover`、`prepareForShutdown`、`reconcileProjection`）、`RestartContinuation.ts`、`RestartBackgroundNote.ts` | 启动时扫描未结束的 run/节点/请求，写「被重启取消」事件；关机时也先收尾；失去 provider 进程的 outbox 效果直接作废不重放 | R（最该学） | 对应 Clio「崩溃后把未完成工具标 interrupted」。T3 还会把中断说明注入下一轮提示让模型知道（`restartSteerPrompt.ts`，具体内容未核实） |
| 中断 / 插话 | `orchestration-v2/ProviderTurnControlService.ts`、`runInterruptResult.ts`、`CodexSteerReceipts.ts`、`docs/internals/03_providers.md`「Cross-provider traps」 | interrupt 绑定到具体 `providerTurnId`；steer（插话）等当前工具调用结束后并入同一回合，否则排到下一回合 | R | 「Early Stop」坑：在 provider 登记 prompt 前取消会被忽略或卡死，要等「turn started」信号再取消。「Terminal settlement」：每条终止路径都要收尾打开的工具/子代理/请求。这两条直接可用 |
| 工具调用先落库 | `ProviderEventIngestor.ts`、`TurnItemPositionStore.ts`、投影表 `…_projection_turn_items` | provider 事件摄入后以 turn item 形式落库（含状态） | L | 注意：T3 的工具由 Claude/Codex CLI 自己执行，T3 只观察并记录。Clio 里 pi-agent-core 薄层是自己执行工具，所以「先落库再执行」要自己做 |
| MCP 客户端 / 网关 | `apps/server/src/mcp/*`（`McpGateway.ts`、`McpClientOAuth.ts`、`McpToolAccess.ts`、`mcpUpstreamDestination.ts`）、`docs/user/tools.md` | 设置里的 `mcpServers` 注入各 provider 会话；MCP OAuth 登录；对上游目的地做限制 | R / L | 密钥原则：设置文件里只写 `${ENV}` 引用，值进密钥库（`docs/user/tools.md`）。上游目的地限制（SSRF 防护）可参考 `mcpUpstreamDestination.ts`（内容未细读） |
| T3 自己当 MCP 服务端 | `apps/server/src/mcp/McpHttpServer.ts`、`mcp/toolkits/*` | 把线程、项目、PR、预览等做成 MCP 工具给 agent 用 | L | 「agent 通过 MCP 控制应用本身」的模式；Clio 有「后台子会话」可参考 `OrchestratorMcpService.ts` 和 `delegatedTaskModes.ts` |
| MCP Apps 宿主 | 手机：`apps/mobile/src/features/threads/McpAppWebView.tsx`、`mcpAppRelayDocument.ts`；网页：`apps/web/src/components/chat/McpAppFrame.tsx`；桥：`packages/client-runtime/src/mcpApps/host.ts`；服务端：`apps/server/src/mcpApps/*`；契约：`packages/contracts/src/mcpApps.ts` | 沙箱 iframe + MessagePort 桥。网页版 `sandbox="allow-scripts allow-forms"`（不带 `allow-same-origin`，约 552 行）。手机用「中继文档」：外层 WebView 嵌 iframe，用一次性 secret 和 proof 校验激活、消息 256KB 上限、待处理 16 条上限、有存活探测 | A / R | **最值得直接借的部分之一**：`mcpAppRelayDocument.ts`（纯字符串模板，几乎无 Effect 依赖）和 `host.ts` 里的限额与显示模式（inline/fullscreen/pip）、`McpAppHostContext` 的字段。iOS 用 WKWebView 要改写 Swift 侧；JS 中继文档可原样用 |
| 附件 | `apps/server/src/attachmentStore.ts`、`attachmentPaths.ts`、`assets/AttachmentUpload.ts`、`PendingUploadOwners.ts`、`orchestration-v2/AttachmentClaims.ts`、`packages/contracts/src/chatAttachment.ts`、`packages/provider-core/src/server/attachmentPrompt.ts` | 上传先进 `pending`，24 小时过期、未完成分片 1 小时过期；ID 形如 `<thread段>-<uuid>-<ext>`；限额：图 10MB、文件 50MB、直连（本机或 Tailscale）最大 2GB、最多 100 个；规则「附件放在工作区之外，绝不为绕过沙箱而拷进项目」 | R | 限额与过期策略可直接参考；路径规范化（`normalizeAttachmentRelativePath`）防穿越值得抄 |
| 文本生成辅助 | `apps/server/src/textGeneration/TextGeneration.ts`、`TextGenerators.ts`、`textGeneratorDrivers.ts`、`ThreadTitleLinks.ts`、`orchestration-v2/ThreadTitleRegenerationService.ts` | 标题、提交信息、PR 文案、语音转写清理；可配专用 API 生成器（OpenAI/Anthropic/OpenRouter/OpenAI 兼容），否则每次起一个 agent 会话（慢且贵） | R | 结论直接可用：小任务别起会话，用 pi-ai 直连便宜模型。另：用量统计要把这类请求排除（`usage.md`「Exclusions」） |
| 代理 / 网络 | `packages/provider-core/src/server/instanceEnvironment.ts`、`provider/ProviderCredentialStore.ts`、`docs/internals/03_providers.md`「Route by provider instance」、`apps/server/src/policy/*` | 每个 provider「实例」有自己的环境变量（可配 `HTTPS_PROXY`、`OPENAI_BASE_URL`、`CLAUDE_CONFIG_DIR`、`CODEX_HOME`）；「剥掉实例没配置的环境凭据」；`ManagedPolicy` 可锁定这些变量 | L | **T3 没有跑成独立 Linux 用户 + 本地 Mihomo 的方案**，它只是给子进程传环境变量。Clio 的「CLI 作为独立用户只能连本地代理」要自己做（未核实 T3 有无 sudo/runAs 之类，搜过 proxy 与 HTTPS_PROXY，只命中上述文件）。可学的是：按实例隔离配置目录、不继承环境凭据 |
| 多账号隔离 | `docs/user/providers-claude.md`、`providers-codex.md` | 每个实例一个 `CLAUDE_CONFIG_DIR`/`CODEX_HOME`；「影子目录」让两个 Codex 账号续同一个会话 | L | 对应 Clio 的多助手/多账号；注意不要用 `HOME` 代替配置目录（钥匙串路径会坏） |
| 远程 / 手机访问 | `docs/user/remote-access.md`、`docs/internals/05_remote.md`、`04_environment-auth.md`、`apps/server/src/auth/*`、`packages/tailscale`、`apps/desktop/src/backend/tailscaleEndpointProvider.ts`、`packages/client-runtime/src/connection/*` | 多路由（局域网、Tailscale、VPN、公网、SSH、T3 Connect 中继）自动择优；一次性配对码；设备 session 30 天不用则重新配对；`DPoP`（`auth/dpop.ts`）绑定令牌；可要求新设备批准 | L / R | 配对码 + 设备撤销 + 令牌绑定设备（DPoP）适合 Clio 的私有网络。`T3 Connect`（官方中继）和推送通知依赖他们的云，Clio 不能用（`docs/user/mobile-notifications.md` 说直连/Tailscale 收不到后台推送） |
| 定时 / 主动消息 | `apps/server/src/scheduledTasks/*`、`scheduling/Scheduler.ts`、`DueHint.ts`、`docs/user/workflows.md` | cron/webhook 触发提示词；Webhook 有签名校验、去重（`webhookDedupe.ts`、`webhookVerification.ts`）；工作流可在重启后续跑，每步有检查点 | R | `DueHint`（事件使「到期」缓存失效，空闲时不轮询）的小设计可学。对应 Clio「主动消息」 |
| 全局搜索 | `orchestration-v2/ThreadSearch.ts`、`messageSearchIndex.ts` | 用 SQLite FTS5 trigram 索引消息，去掉 Markdown 再入索引；已归档/删除的线程不进索引；候选数有上限 | R | 若 Clio 用 better-sqlite3，FTS5 trigram 对中文也有效。注意「SQLite 不支持 FTS5 trigram 时回退扫描」的做法（约 404 行） |
| 密钥 | `apps/server/src/secrets/*`、`auth/ServerSecretStore.ts`、`packages/secret-provider-*`、`docs/user/secrets.md` | 设置里只存引用；1Password 等外部后端 | L | Clio 已有「钥匙串」设想，可学「引用 + 解析」分层 |
| 后台子会话 | `orchestration-v2/NativeChildWorkQuery.ts`、`DelegatedTaskQuestionReactor.ts`、`mcp/delegatedTaskModes.ts`、`packages/provider-core/src/server/subagentProjection.ts`、`docs/user/subagents.md` | 子代理更新按子代理路由而不是按当前 run；子代理的审批在父会话中显示子代理名字 | L | 「后台工作可能在回合结束后才汇报」的坑见 `03_providers.md` |
| 测试方法 | `orchestration-v2/story/*`、`testkit/*`、`apps/server/scripts/record-*-replay-fixture.ts` | 用真实 provider 录下 NDJSON 传输记录，回放进真实的编排器 + 适配器 + 投影；手写协议帧被明确否定 | L | 非常值得学：Clio 的 Codex/Claude/ACP 适配也该录制回放 |

## 3. Clio 需求清单里没提、但个人助手会受益的功能（按有用程度排序）

1. **按实例隔离的 provider 配置 + 能力声明**（`docs/internals/03_providers.md`）：编排只读「能力」，不看 provider 名字；不支持的能力关掉让它自动降级。对 Clio 接 5 种后端时很有用。
> 注：已被 ADR-0021 取代

2. **空闲压缩**（`orchestration-v2/IdleCompaction.ts`、`IdleCompactionService.ts`、`BackgroundCompaction.ts`、`docs/user/providers-claude.md`）：缓存快过期时提醒或自动 `/compact`，省钱。个人长对话很吃这个。
> 注：已被 ADR-0021 取代

3. **用量触顶自动恢复**（`UsageLimitRecoveryWorker.ts`、`usageLimitRecovery.ts`）：把配额错误归类为 `usage_limit`（带重置时间），到点自动继续。适合夜间主动任务。
4. **队列消息 / 排队回合**（`QueuedRunOrder.ts`、`queue-and-holds.story.ts`）：回合进行中再发的消息排队，可编辑。
5. **线程分叉 / 合并回 / 换模型继续**（`ThreadForkService.ts`、`ProviderSwitchService.ts`、`ContextHandoffService.ts`、`docs/user/portable-handoffs.md`）：跨 provider 带上下文交接。
6. **检查点与回滚**（`checkpointing/*`、`CheckpointRollbackService.ts`）：用隐藏 Git ref 做快照；原则「provider 回滚不了对话就先拒绝，不碰文件」。对写文件的助手有用。
7. **线程状态：置顶、稍后提醒（snooze）、归档、标签、自动整理**（迁移 033/034/036、`threadTags.ts`、`ThreadManagementService.ts`）。
8. **语音输入与朗读**（`apps/server/src/speech/*`、`packages/audio-cpp`、`docs/user/voice-input.md`、`readAloud.ts`）：本地语音转写（onnxruntime）。
9. **手机推送、Live Activity、小组件**（`docs/user/mobile-notifications.md`、`apps/mobile-nitro/Modules/T3Platform/*`）：只学展示形态；推送通道依赖 T3 云，Clio 要自己接 APNs 或用别的办法。
10. **提示词链接 / 技能**（`docs/user/prompt-links.md`、`provider/Drivers/ClaudeSkills.ts`、`skillFrontmatter.ts`）：把技能目录合并进会话、`disable-model-invocation` 的技能一条消息只发一个。
11. **访客分享链接**（`guest-links.md`、`GuestShareDecider.ts`）：访客发的消息要主人批准才执行。个人使用价值低。
12. **工作流（Labs）**（`apps/server/src/workflows/*`）：用 TS 脚本串联 agent 和审批，步骤有检查点。有意思但较重，先别做。
13. **诊断与自助排错**（`apps/server/src/diagnostics/*`、`docs/user/triage.md`、`cli/doctor.ts`）：`doctor` 命令式自检，对 NAS 上的无人值守服务有用。
14. **主机电源/保活**（`apps/server/src/background/KeepAwake.ts`、`HostPowerMonitor.ts`）：Clio 在 Debian VM 里意义不大。

不建议碰：桌面端的截图/辅助功能（`apps/desktop/src/snapShot/*`）、内置浏览器与 Passkey（`apps/desktop/src/preview/*`）、PR/Issue/源码托管集成（`packages/source-control-*`、`issue-tracker-*`）、ManagedPolicy（企业管控）。

## 4. 条款风险（重点）

下面是我从源码里看到的做法。**我没有读 Anthropic/OpenAI 的条款原文**，所以判断只是提示，不是法律意见，Clio 要依据官方当前条款再确认。

### 4.1 明确的红线（不要抄）

| 做法 | 位置 | 为什么有风险 |
|---|---|---|
| 直接调 `https://api.anthropic.com/api/oauth/usage`（带 `cedar_ember=1&skip_spend=1`） | `apps/server/src/provider/claudeResetCredits.ts`（约 `readClaudeResetCredits`）、`usage/cliproxyApi.ts` 约 380 行 | 这是 Claude Code 内部用的**未公开端点**，没有公开文档。请求头用了 `anthropic-beta: oauth-2025-04-20`，属于 OAuth 令牌专用的内部 beta |
| 读 `~/.claude/.credentials.json` 里 `claudeAiOauth.accessToken`，拿去直接请求 | `claudeResetCredits.ts`（`readAccessToken`，macOS 因钥匙串直接跳过） | 把订阅登录的令牌取出来在 Claude Code 之外使用。这与 `ClaudeAuth.ts` 自己写的「从不读取凭据」原则也矛盾（T3 文档说这些只在用户授权「用量访问」后才读，见 `docs/user/usage.md`） |
| `POST /api/organizations/{org}/reset_rate_limits`，body `{program:"cedar_ember", grant_id, request_id}` | `claudeResetCredits.ts` `consumeClaudeResetCredit` | **会改变账号状态**（消耗「重置额度」）的未公开写接口。出错就是真实损失，并且是未公开接口 |
| 伪造 User-Agent：`claude-cli/${version} (external, cli)`、`claude-code/2.1.273`；代码注释甚至写「没有 Claude Code 的 UA，OAuth usage 端点会返回 429」 | `claudeResetCredits.ts` `withClaudeHeaders`、`cliproxyApi.ts` 约 376 行 | 冒充官方客户端。Grok 也一样：`grok-cli/…`、`x-xai-token-auth: xai-grok-cli` |
| 调用 `https://chatgpt.com/backend-api/wham/rate-limit-reset-credits` | `usage/cliproxyApi.ts` 约 236 行（`CODEX_BASE`、`CREDIT_URL`） | ChatGPT 网页后端的未公开接口 |
| 经「CLIProxyAPI 中心」汇集多账号（Codex/Claude/Grok 认证文件）并代发请求 | `usage/cliproxyApi.ts` | 代理/共享订阅账号令牌的模式，通常是订阅条款不允许的用法；至少多账号汇集会放大风险（未核实具体条款） |

### 4.2 灰色地带

- **Claude Code 订阅登录被第三方 UI 驱动**：T3 整体上是「第三方应用调用用户本机的 Claude Code」。T3 用的是官方 SDK 起官方 CLI 二进制，没有自己拿令牌调 `/v1/messages`（见 `ClaudeAdapterV2.ts`、`docs/user/providers-claude.md` 的「T3 Code drives your Claude Code installation」）。这比直接用订阅令牌调 API 安全，但**Anthropic 对 Agent SDK 是否允许用订阅登录给第三方应用做界面，条款有明确限制**，我没读到最新原文（未核实）。Clio 的计划（Claude Agent SDK + 官方 Claude Code）与此同类，要自己先确认并且只自用，别分发。
- **Codex ChatGPT 账号令牌共享**：`CodexChatGptAuth.ts` 用 `chatgpt.tokens.use.direct` scope 和 `oaiapp_` 注册客户端，用本地 socket 把令牌供给 Codex（`CodexManagedTokenBroker.ts`），并给 Codex 配了 `model_provider="openai_token_sharing"`（`CodexManagedRuntime.ts` 约 18 行）。看起来是 OpenAI 提供的接口，但「第三方应用能否注册」我没核实（未核实）。T3 自己也说此模式下看不到额度（`docs/user/providers-codex.md`）。
- **用 CLI 自己的 jsonl 做用量**：读本机 `~/.claude/projects`、Codex 会话文件（`claudeUsage.ts`）。这是读自己机器上的文件，不涉及联网，风险低；但文件格式是内部的，随版本会变。
- **录制回放的夹具**：`testkit/fixtures/**` 里是真实 transcript，Clio 如果也录，要先脱敏。

### 4.3 Clio 可以安全走的路线（来自源码里的合规做法）

1. Claude 额度：**只用 Agent SDK 的 `get_usage` 控制请求和 `rate_limit_event` 消息**（`claudeUsageLimits.ts`、`ClaudeProvider.ts`、`ClaudeAdapterV2.testkit.ts`）。T3 自己的主路径就是这个。
2. Codex 额度：**只用官方 app-server 的 `account/rateLimits/read` 与 `account/rateLimits/updated`**（`CodexProvider.ts` 约 715 行）。返回里的 `rateLimitResetCredits` 字段可以展示。「兑换」重置券是否也有官方 app-server 方法，我没确认（未核实），没确认前就只展示不兑换。
3. 价格：LiteLLM 或 models.dev 的公开 JSON，这些是公开数据源，没问题。
4. 不读、不转存任何 OAuth 令牌；不伪造 User-Agent；不碰未文档化的 `/api/oauth/*`、`/backend-api/wham/*`。
5. 官方协议里没有的数据，宁可显示「不可用」，T3 自己也这样处理（`makeUnavailableUsageLimits`，`packages/provider-core/src/server/usageLimits.ts`）。

## 5. 给 Clio 的建议（落地顺序）

1. 先读：`docs/internals/01_architecture.md`、`03_providers.md`（短，信息密度高）。
2. 事件库设计对照：`persistence/Migrations/055_OrchestrationV2.ts`（表结构）+ `orchestration-v2/EventSink.ts`（同一事务提交的写法）+ `ProviderRuntimeRecoveryService.ts`（恢复）。
3. MCP Apps 的手机 WebView：优先参考 `apps/mobile/src/features/threads/mcpAppRelayDocument.ts` 和 `packages/client-runtime/src/mcpApps/host.ts`。
4. 测试：学「录制真实 provider 传输 → 回放」的做法（`record-*-replay-fixture.ts`）。
5. 别学：重置券、CLIProxyAPI 中心、读 OAuth 令牌。
6. 致谢：若 Clio 实际改编了 T3 的代码（MIT），按仓库约定要在 README 致谢并保留原版权声明（`LICENSE`：Copyright (c) 2026 T3 Tools Inc.）。只学思路则不用。

## 6. 本次没核实的点

- Anthropic、OpenAI 各条款原文（只看了源码，没读条款）。
- Codex 重置券的兑换走的是 app-server 方法还是 `wham` 端点（`usage/cliproxyApi.ts` 里是 wham，主路径未追到）。
- `restartSteerPrompt.ts`、`mcpUpstreamDestination.ts`、`McpGateway.ts` 的细节（只看了文件名）。
- T3 有没有「CLI 以独立系统用户运行」的支持（搜索无结果）。
- `ClaudeAdapterV2.ts` 里审批具体如何经 `canUseTool` 落库（只确认了 `canUseTool` 被安装、`RuntimeRequestService` 先持久化再回应，没逐行追）。
