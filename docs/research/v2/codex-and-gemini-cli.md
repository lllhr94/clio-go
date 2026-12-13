日期：2026-12-13。来源：Claude 调研子代理。状态：已采纳。

# Codex app-server 与 Gemini CLI ACP 调研

只读。仓库未改。日期：2026-12-13。

版本锚点：

- `@openai/codex` 的 0.177 线最新 npm 包是 **0.177.4**（2026-12-12）。协议细节尽量对到 tag `rust-v0.177.0`（2026-12-11）。[npm](https://www.npmjs.com/package/@openai/codex)、[release 0.177.0](https://github.com/openai/codex/releases/tag/rust-v0.177.0)、[release 0.177.4](https://github.com/openai/codex/releases/tag/rust-v0.177.4)
- `@google/gemini-cli` 的 npm `latest` 是 **0.73.0**（2026-12-08）。ACP 与策略对到 tag `v0.73.0`。[release v0.73.0](https://github.com/google-gemini/gemini-cli/releases/tag/v0.73.0)、[npm latest dist-tag](https://registry.npmjs.org/@google/gemini-cli)
- [learn.chatgpt.com 的 app-server 文档](https://learn.chatgpt.com/docs/app-server) 和两边 `main` 都可能比这两个 tag 新。下面标了「文档页 / main」的，不能当成 0.177.0 / 0.73.0 已逐字节核对。

假设：代理按域名后缀放行（`chatgpt.com` 盖住 `ab.chatgpt.com`）。若只放行不带前缀的那一个主机，下面「已覆盖」要改成「未覆盖」。

---

## t3code 怎么驱动

MIT。Codex 是专用驱动；Gemini 没有专用驱动，走通用 ACP。

### Codex

历史实现（`main` 上同路径这次返回 404，文件可能已搬家，行为以这些提交为准）：

- 每个实例一个子进程：`codex app-server`，再接调用方额外参数。默认还会加 `-c thread_unload_delay_secs=0`。[CodexSessionRuntime.ts @ 78f462c4](https://github.com/pingdotgg/t3code/blob/78f462c4/apps/server/src/provider/Layers/CodexSessionRuntime.ts)、[codexLaunchArgs.ts @ 56f41466](https://github.com/pingdotgg/t3code/blob/56f41466/apps/server/src/provider/codexLaunchArgs.ts)
- `CODEX_HOME` 按实例设置，`~` 要自己展开（`spawn` 不展开）。同上 CodexSessionRuntime。
- JSON-RPC 客户端在包 `effect-codex-app-server`：stdio JSONL，先 `initialize`（他们打开 `experimentalApi`），再通知 `initialized`。[PR #1942](https://github.com/pingdotgg/t3code/pull/1942)
- 必须读掉 stderr，否则 CLI 诊断把管道写满，`model/list` 会卡住。[PR #3036](https://github.com/pingdotgg/t3code/pull/3036)
- 类型由本机 `codex app-server` 生成的 JSON Schema 再生成，不手写。[PR #3036](https://github.com/pingdotgg/t3code/pull/3036)、[官方生成命令](https://learn.chatgpt.com/docs/app-server)

### Gemini

维护者说明：编排器 V2 起，Gemini CLI 从 ACP Registry 加，不写单独驱动。Settings → Providers → Add provider → 搜 Gemini CLI → 按 agent 自己的登录走。[Discussion #6687](https://github.com/pingdotgg/t3code/discussions/6687)

当前文档：

- 内置一等驱动是 Codex、Claude、Grok、OpenCode、Pi、Antigravity。Gemini CLI 属于 Registry / 本地 ACP 命令，参数一行一个，不经 shell。[providers-acp.md](https://github.com/pingdotgg/t3code/blob/main/docs/user/providers-acp.md)
- 非一等 ACP agent 必须按 ACP 规范走，共享适配器里不读对方的凭据文件、不加厂商 RPC。[03_providers.md](https://github.com/pingdotgg/t3code/blob/main/docs/internals/03_providers.md)
- 能谈成 ACP v2 preview 就用，否则退回 v1。同上 providers-acp.md。

Antigravity（`agy acp`）是另一条产品线，不要当成 Gemini CLI。它用 `GEMINI_HOME`、`AGY_CLI_DISABLE_AUTO_UPDATE=true`、文件凭据。[antigravityAuthSupport.ts](https://github.com/pingdotgg/t3code/blob/main/apps/server/src/provider/antigravityAuthSupport.ts)

---

## 1. Codex app-server

### 启动

```text
codex app-server
```

默认 `--listen stdio://`，一行一个 JSON。没有 `"jsonrpc":"2.0"` 字段。也可以 `ws://`、`unix://`，文档写明 WebSocket 实验且未支持。[协议](https://learn.chatgpt.com/docs/app-server)

握手：连上后只能先发 `initialize`，收到响应后再发通知 `initialized`。之前的请求报 `Not initialized`，同一连接再 `initialize` 报 `Already initialized`。同上。

```json
{"method":"initialize","id":0,"params":{"clientInfo":{"name":"clio","title":"Clio","version":"0.1.0"}}}
{"method":"initialized"}
```

`capabilities.experimentalApi: true` 才开放实验方法和字段。`optOutNotificationMethods` 按完整方法名关掉通知。同上。

类型：对**装上的那一个**二进制跑，不要用 GitHub `main` 里提交的 schema。

```text
codex app-server generate-ts --out ./schemas
codex app-server generate-json-schema --out ./schemas
```

源码侧类型在 `codex-rs/app-server-protocol`（Rust + `ts-rs` 导出）。[文档](https://learn.chatgpt.com/docs/app-server)、[account.rs 导出目录 `v2/`](https://github.com/openai/codex/blob/main/codex-rs/app-server-protocol/src/protocol/v2/account.rs)

### 会话、消息、流、审批、中断

三个对象：thread、turn、item。[生命周期](https://learn.chatgpt.com/docs/app-server)

| 动作 | 方法 | 要点 |
|---|---|---|
| 开会话 | `thread/start` | 返回 thread；另有通知 `thread/started` |
| 续会话 | `thread/resume` | 用已有 id |
| 发消息 | `turn/start` | `threadId` + `input: [{type:"text",text:"..."}]`；可带 `model`、`cwd`、`approvalPolicy`、`sandboxPolicy` |
| 流 | 通知，无 `id` | `turn/started`、`item/started`、`item/agentMessage/delta`、`item/completed`、`turn/completed` |
| 打断 | `turn/interrupt` | 参数 `threadId`、`turnId`；成功 `{}`；结束状态 `interrupted` |

`turn/start` 示例里的沙箱：`sandboxPolicy.type` 为 `readOnly` 或 `workspaceWrite`（后者有 `writableRoots`、`networkAccess`）。还有 `externalSandbox`（`networkAccess` 为 `restricted` 或 `enabled`）。同上，Turns 一节。

`turn/completed` 的 `status`：`completed`、`interrupted`、`failed`。失败里常见 `codexErrorInfo`：`usageLimitExceeded`、`unauthorized`、`contextWindowExceeded` 等。同上，Errors。

审批是**服务器发给客户端的请求**（带 `id`），客户端用对应 `id` 回结果：

- 命令：`item/commandExecution/requestApproval`。决定：`accept`、`acceptForSession`、`decline`、`cancel`，或带 execpolicy 修正的对象。
- 改文件：`item/fileChange/requestApproval`。决定：`accept`、`acceptForSession`、`decline`、`cancel`。
- 之后有通知 `serverRequest/resolved`，item 以 `completed` / `failed` / `declined` 结束。

同上，Approvals。

只当聊天用时，后端不要调用这些「客户端主动执行」的方法：`thread/shellCommand`（文档写明在沙箱外、完整权限）、`fs/writeFile` 等文件系统 RPC、`command/exec`。同上，API overview。

### `account/rateLimits/read`

文档示例不带参数。当前 main 的参数（**未核实**是否已进 0.177）：可选 `threadId`、`supportsLunaReserve`、`excludeResetCreditDetails`。[文档第 6 节](https://learn.chatgpt.com/docs/app-server)、[account.rs](https://github.com/openai/codex/blob/main/codex-rs/app-server-protocol/src/protocol/v2/account.rs)

返回（文档示例 + 源码字段）：

- `rateLimits`：单桶，兼容旧客户端。
- `rateLimitsByLimitId`：按 `limitId` 分桶，例如 `codex`。
- `ordinaryUsageAllowed`：`boolean | null`。`null` 表示未知；**不能**用百分比或重置时间推断已经恢复。源码注释，同上 account.rs。
- `rateLimitResetCredits`：`availableCount` 加可选明细。`credits: null` 表示只知道数量；空数组表示查过但没有。
- `accountId`、`rateLimitUpsell`：可选。

窗口 `RateLimitWindow`（[account.rs](https://github.com/openai/codex/blob/main/codex-rs/app-server-protocol/src/protocol/v2/account.rs)）：

| 字段 | 单位 |
|---|---|
| `usedPercent` | 该窗口已用百分比，整数（源码把浮点 round 成 i32） |
| `windowDurationMins` | 窗口长度，**分钟**，可为 null |
| `resetsAt` | 下次重置，**Unix 秒**，可为 null |

`primary` / `secondary` 只是两个窗口槽。协议**没有**写死「5 小时 / 每周」。文档示例是 15 分钟和 60 分钟。不要在 UI 里写死窗口名称。

同一文档还有 `account/usage/read`：终身 token、按日 token 等，和限额窗口不是一回事。API key 和 Bedrock **不能**调这个方法。ChatGPT 登录可以。

限额变化另有通知 `account/rateLimits/updated`，字段可能不完整，应再读一次 `account/rateLimits/read`。源码注释，同上。

### 无图形界面登录

两条都是设备码，不是在服务器上弹浏览器：

1. CLI：`codex login --device-auth`。源码提示无图形界面用这个，不要用本地回调端口。[login.rs（main）](https://github.com/openai/codex/blob/main/codex-rs/cli/src/login.rs)
2. app-server：`account/login/start`，`type: "chatgptDeviceCode"`。响应有 `loginId`、`verificationUrl`（文档示例 `https://auth.openai.com/codex/device`）、`userCode`。等通知 `account/login/completed`。[文档 3b](https://learn.chatgpt.com/docs/app-server)

凭据：

- 默认文件 `$CODEX_HOME/auth.json`，未设置时是 `~/.codex/auth.json`。[storage.rs](https://github.com/openai/codex/blob/main/codex-rs/login/src/auth/storage.rs)
- `cli_auth_credentials_store`：`file`（该枚举的默认）、`keyring`、`auto`、`ephemeral`。无图形 Linux 用 `file`。[types.rs @ c0cc9fc8](https://github.com/openai/codex/blob/c0cc9fc8/codex-rs/config/src/types.rs)（**未核实**该提交是否就是 0.177.0）
- `CODEX_HOME` 各自独立，含 auth。刷新令牌是一次性的，复制 `auth.json` 到另一份 home，一边刷新另一边就 401。官方回复说这是设计。[issue #15410](https://github.com/openai/codex/issues/15410)
- `codex login` 在成功前会清掉现有登录。失败可能把原来的登录弄没。不要在已经可用的 home 上重跑登录。[issue #46430](https://github.com/openai/codex/issues/46430)、[login.rs](https://github.com/openai/codex/blob/main/codex-rs/cli/src/login.rs)

令牌刷新 / 吊销：`https://auth.openai.com/oauth/token`、`https://auth.openai.com/oauth/revoke`。[manager.rs](https://github.com/openai/codex/blob/35aaa5d9/codex-rs/login/src/auth/manager.rs)

### 关掉命令执行和改文件

没有一个开关能证明「模型看得见的工具列表为空」。0.154 上官方回复过：关掉 `shell_tool` 之后，模型目录仍可能带上 `apply_patch`。[issue #58662](https://github.com/openai/codex/issues/58662) **未核实** 0.177 是否还这样。

0.177.0 里能关的稳定开关（`[features]`，默认值来自该 tag）：

| 键 | 0.177.0 默认 | 聊天用途 |
|---|---|---|
| `shell_tool` | true | 设 false |
| `unified_exec` | true | 设 false。它和 shell 是另一套执行工具 |
| `view_image` | true | 纯文本可 false |
| `web_search_request` | false，且 stage 已是 Deprecated | 保持 false |
| `apply_patch_freeform` | false，stage 为 Removed | 再写 false 也多半无效 |

[features/src/lib.rs @ rust-v0.177.0](https://github.com/openai/codex/blob/rust-v0.177.0/codex-rs/features/src/lib.rs)

执行层再加一层，模型仍可能发起调用，但跑不起来、也不能升级权限：

```toml
approval_policy = "never"
sandbox_mode = "read-only"
```

或每次 `turn/start` 带 `approvalPolicy: "never"`、`sandboxPolicy: { "type": "readOnly" }`。`read-only` 的旧文档含义：能读盘，写文件和出网会被沙箱挡住。[sandbox.md](https://github.com/openai/codex/blob/13c42a077c88a0d04ae7680a9891d2daf4558577/docs/sandbox.md)、[app-server Turns](https://learn.chatgpt.com/docs/app-server)

沙箱档：`read-only`、`workspace-write`（默认可写 cwd、`/tmp`，网络默认关）、`danger-full-access`（不沙箱）。同上 sandbox.md。0.177 里 `use_linux_sandbox_bwrap` 已是 Removed。Linux 上实际用 landlock 还是别的，**未核实**。

若审批请求仍然到来，回 `decline`。不要回 `accept`。

`hooks` 在 0.177 默认开启。工作目录里的 `hooks.json` 可能在回合外跑命令。聊天实例不要加载用户仓库，或显式 `[features] hooks = false`。同上 features/src/lib.rs。

---

## 2. Gemini CLI ACP

### 启动

v0.73.0 的文档命令是：

```text
gemini --acp
```

`--experimental-acp` 在 [PR #21171](https://github.com/google-gemini/gemini-cli/pull/21171)（2026-03 合并）里改名为 `--acp`，旧名标成 deprecated。v0.73 文档只写 `--acp`。[acp-mode.md @ v0.73.0](https://github.com/google-gemini/gemini-cli/blob/v0.73.0/docs/cli/acp-mode.md)

stdio 上是标准 JSON-RPC 2.0（Gemini 文档写了 2.0；Codex 则省略版本字段）。Gemini 是 agent（服务器），我们的后端是 client。

v0.73 文档列出的方法：

- `initialize`、`authenticate`、`newSession`、`loadSession`、`prompt`、`cancel`
- `setSessionMode`（审批档，例如自动批准）
- `unstable_setSessionModel`
- v0.73.0 发布说明另加了 `session/close`。[release](https://github.com/google-gemini/gemini-cli/releases/tag/v0.73.0)

文档用的是简称。线上 SDK 的方法名是 `session/new`、`session/prompt`、`session/cancel`、`session/request_permission`、通知 `session/update`。[SDK 示例](https://github.com/agentclientprotocol/typescript-sdk/blob/main/src/examples/http-client.ts)

工具调用：agent 用 `session/update`（`sessionUpdate: "tool_call"` / `"tool_call_update"`）报进度；要权限时发**请求** `session/request_permission`。客户端回 `outcome: "selected"` 加 `optionId`，或 `outcome: "cancelled"`。拒绝或取消后，示例里工具以 `failed` 结束。同上 SDK 示例。

取消：`session/cancel`。示例里进行中的 prompt 以 `stopReason: "cancelled"` 结束。

文件：文档说 ACP 有文件系统代理，读写经过 client。同时 v0.73 自己的策略文件仍有本地工具 `write_file`、`replace`、`run_shell_command`。两条路都在。client 不实现 fs 写入，**不能**当成本地写文件已被关掉。[acp-mode.md](https://github.com/google-gemini/gemini-cli/blob/v0.73.0/docs/cli/acp-mode.md)、[plan.toml](https://github.com/google-gemini/gemini-cli/blob/v0.73.0/packages/core/src/policy/policies/plan.toml)

### TypeScript SDK

包名 `@agentclientprotocol/sdk`。[npm](https://www.npmjs.com/package/@agentclientprotocol/sdk)

| 入口 | 内容 |
|---|---|
| `@agentclientprotocol/sdk` | 稳定 ACP v1 |
| `@agentclientprotocol/sdk/unstable` | v1 + 不稳定 |
| `@agentclientprotocol/sdk/experimental/v2` | ACP v2 preview 的稳定部分 |

用法：`acp.client({ name })`，`onRequest(session/request_permission)`，`onNotification(session/update)`，`connect` 之后 `initialize` → `session/new`（要绝对路径 `cwd`，`mcpServers` 可空数组）→ `session/prompt`（content block）。[SDK 说明](https://www.npmjs.com/package/@agentclientprotocol/sdk)、[http-client.ts](https://github.com/agentclientprotocol/typescript-sdk/blob/main/src/examples/http-client.ts)

聊天场景：`mcpServers: []`，权限请求一律选拒绝项或 `cancelled`。

### 额度

ACP 方法列表里**没有**额度方法。[acp-mode.md](https://github.com/google-gemini/gemini-cli/blob/v0.73.0/docs/cli/acp-mode.md)

CLI 内部、Google 登录走 Code Assist 时会自己调：

- `POST https://cloudcode-pa.googleapis.com/v1internal:retrieveUserQuota`
- 请求体 `{ project, userAgent? }`
- 桶字段：`remainingAmount`、`remainingFraction`、`resetTime`、`tokenType`、`modelId`

[server.ts @ v0.73.0](https://github.com/google-gemini/gemini-cli/blob/v0.73.0/packages/core/src/code_assist/server.ts)、[types.ts @ v0.73.0](https://github.com/google-gemini/gemini-cli/blob/v0.73.0/packages/core/src/code_assist/types.ts)

> 注：已被 ADR-0016 取代

这是 CLI 内部状态，不是 ACP 响应。后端若要显示额度，得另读 CLI 状态或自己调这个 RPC（要 OAuth access token 和 project id）。**未核实** `session/update` 里会不会顺便带额度。

`remainingFraction` 是剩余比例，不是「已用百分比」。和 Codex 的 `usedPercent` 方向相反。

### 无图形界面登录

官方认证文：无头模式若本地还没有凭据，应使用 API key 或 Vertex，而不是现场走浏览器。[authentication.mdx](https://github.com/google-gemini/gemini-cli/blob/main/docs/get-started/authentication.mdx)

v0.73 在 Linux 上若没有 `DISPLAY`、`WAYLAND_DISPLAY`、`MIR_SOCKET`，`shouldAttemptBrowserLaunch()` 返回 false，不会去 `open` 浏览器。[browser.ts @ v0.73.0](https://github.com/google-gemini/gemini-cli/blob/v0.73.0/packages/core/src/utils/browser.ts)

`NO_BROWSER` 会走「打印 URL、终端里贴授权码」。这是 2025-07 的 [PR #3713](https://github.com/google-gemini/gemini-cli/pull/3713)。一份非 tag 的 `config.ts` 里有 `noBrowser: !!process.env['NO_BROWSER']`。**未核实** v0.73.0 是否仍读这个变量（v0.73 的 `gemini.tsx` 只看到 `isBrowserLaunchSuppressed()`，没有在本次打开的片段里出现变量名）。

ACP 里也可以 `authenticate`。一份非 tag 的实现提供 `LOGIN_WITH_GOOGLE`、`USE_GEMINI`（API key，放在请求 `_meta["api-key"]`）、`USE_VERTEX_AI`、`GATEWAY`。**未核实**与 v0.73.0 字节一致。[acpClient.ts @ 07ab16db](https://github.com/google-gemini/gemini-cli/blob/07ab16db/packages/cli/src/acp/acpClient.ts)

凭据（v0.73.0）：

- 家目录：`GEMINI_CLI_HOME`，否则 `os.homedir()`。配置在 `$家目录/.gemini/`。[paths.ts](https://github.com/google-gemini/gemini-cli/blob/v0.73.0/packages/core/src/utils/paths.ts)
- 先试系统钥匙串，服务名 `gemini-cli-oauth`，账号 `main-account`。无头 Linux 上 keytar 探测最多等 2 秒，失败就改文件。WSL 直接跳过钥匙串。[keychainService.ts](https://github.com/google-gemini/gemini-cli/blob/v0.73.0/packages/core/src/services/keychainService.ts)、[oauth-credential-storage.ts](https://github.com/google-gemini/gemini-cli/blob/v0.73.0/packages/core/src/code_assist/oauth-credential-storage.ts)
- 文件回退：`$家目录/.gemini/gemini-credentials.json`，模式 `0600`。密钥由主机名和用户名派生，换机器或换用户名就解不开，文件本身不能当备份拷走。[fileKeychain.ts](https://github.com/google-gemini/gemini-cli/blob/v0.73.0/packages/core/src/services/fileKeychain.ts)
- `GEMINI_FORCE_FILE_STORAGE=true` 跳过钥匙串。[keychainService.ts](https://github.com/google-gemini/gemini-cli/blob/v0.73.0/packages/core/src/services/keychainService.ts)
- 旧文件 `oauth_creds.json` 只用于迁移，迁完会删。[oauth-credential-storage.ts](https://github.com/google-gemini/gemini-cli/blob/v0.73.0/packages/core/src/code_assist/oauth-credential-storage.ts)

> 注：已被 ADR-0016 取代

单独 Linux 账号：给该账号设 `GEMINI_CLI_HOME`（或就用它的 `$HOME`），并设 `GEMINI_FORCE_FILE_STORAGE=true`。登录在这个账号里做一次，不要把文件拷到别的用户。

### 关掉命令和改文件

Plan 模式**不是**纯聊天。v0.73 的 `plan.toml`：

- `toolName = "*"`、`modes = ["plan"]`、`decision = "deny"`、priority 40
- 但 priority 50 仍会问询只读 MCP、`web_fetch`、`activate_skill`
- priority 70 **允许**把 `.md` 写到 plans 目录（`write_file` / `replace`）

[plan.toml @ v0.73.0](https://github.com/google-gemini/gemini-cli/blob/v0.73.0/packages/core/src/policy/policies/plan.toml)

用户策略层级高于内置策略（注释：User tier 4.x > Default tier 1.x）。要真正关掉执行，在该用户的策略里对 `run_shell_command`、`write_file`、`replace` 写 `deny`，priority 用高的。规则写法见[政策引擎文档](https://github.com/google-gemini/gemini-cli/blob/main/docs/reference/policy-engine.md)。

v0.73 的 `gemini.tsx` 仍接受 `--allowed-tools` 和 `tools.exclude`，但会警告它们将在 1.0 去掉，要迁到政策引擎。[gemini.tsx @ v0.73.0](https://github.com/google-gemini/gemini-cli/blob/v0.73.0/packages/cli/src/gemini.tsx)

ACP 侧：`session/request_permission` 一律拒绝；不要向 `initialize` 登记会写文件的 MCP。

**未核实**：政策拒绝之后，这些工具是否仍出现在发给模型的工具列表里。拒绝的是执行，不一定是广告。

---

## 3. 默认会连的域名

下面「聊天必连」按 ChatGPT 订阅 / Google 账号登录。API key 模式主机不同。

### Codex

| 用途 | 主机 | 我们的放行 |
|---|---|---|
| 订阅推理 | `https://chatgpt.com/backend-api/codex` | `chatgpt.com` 已盖住 |
| API key 推理 | `https://api.openai.com/v1` | `openai.com` 已盖住。订阅登录不走这里 |
| 设备码、刷新、吊销 | `auth.openai.com` | `openai.com` 已盖住 |
| 限额等（2026-02 员工回复） | `chat.openai.com` | 已盖住。**未核实** 0.177 是否仍用，而不是只走 `chatgpt.com` |
| 功能开关 / Statsig | `ab.chatgpt.com`。关掉 analytics 后员工说不再往这里送指标，但功能门仍会连 | 已盖住。[issue #12188](https://github.com/openai/codex/issues/12188) |
| 账号后端 | `https://chatgpt.com/backend-api` | 已盖住。[chatgpt_base_url.rs](https://github.com/openai/codex/blob/main/codex-rs/model-provider/src/chatgpt_base_url.rs) |
| TUI 更新（npm 安装） | `api.github.com`，以及 `https://registry.npmjs.org/@openai%2fcodex` | **没有**。见第 4 节：这段代码在 TUI crate |
| Homebrew 更新 | `formulae.brew.sh` | 我们用 npm，可忽略 |
| 桌面版更新 | `updates.oaistatic.com`、`persistent.oaistatic.com` | 已在放行里，但是桌面 Sparkle，不是这次的 CLI。[issue #58551](https://github.com/openai/codex/issues/58551) |

推理与登录的常量：[model-provider-info](https://github.com/openai/codex/blob/main/codex-rs/model-provider-info/src/lib.rs)、[manager.rs](https://github.com/openai/codex/blob/35aaa5d9/codex-rs/login/src/auth/manager.rs)。`main` 可能比 0.177 多模式，主机名这几条在 0.177 的更新代码里能对上的只有 GitHub / npm / Homebrew。

缺的：`github.com`（`api.github.com`）、`registry.npmjs.org`。只在更新检查发生时才需要。

可以收紧：

- `oaistatic.com`：本次没看到 `codex app-server` 必连。纯 CLI 可先拿掉，用流量确认。
- `oaiusercontent.com`：本次没在 0.177 源码里定位到常量。一般是 ChatGPT 图片/文件。纯文本可先不放。**未核实**。
- `openai.com` 很宽。订阅聊天实际要的是 `auth.openai.com`，外加可能的 `api.openai.com`（若有人改成 API key）。推理在 `chatgpt.com`。

### Gemini

| 用途 | 主机 | 我们的放行 |
|---|---|---|
| Google 登录后的生成、额度、实验、指标 | `cloudcode-pa.googleapis.com`（可用 `CODE_ASSIST_ENDPOINT` 改） | `googleapis.com` 已盖住。[server.ts](https://github.com/google-gemini/gemini-cli/blob/v0.73.0/packages/core/src/code_assist/server.ts) |
| OAuth 令牌 | `oauth2.googleapis.com` | 已盖住。刷新 URL 在第三方说明里写的是 `https://oauth2.googleapis.com/token`；**未核实** v0.73 源码那一行 |
| 浏览器登录页 | `accounts.google.com` | `google.com` 已盖住 |
| API key 模式 | 通常 `generativelanguage.googleapis.com` | 后缀已盖住。**未核实** v0.73 里的常量行 |
| 自动更新 | 预期是 `registry.npmjs.org` | **没有**。精确 URL **未核实** |

`recordCodeAssistMetrics` 打在同一个 `cloudcode-pa.googleapis.com` 上，和推理一个主机，代理拆不开。同上 server.ts。

可以收紧：

- `gstatic.com`、`googleusercontent.com`：本次 v0.73 的推理/登录路径里没看到。纯 API 可先不放。
- `google.com` 可收到 `accounts.google.com`。其余 `google.com` 子域这次没看到必连。

缺的：`registry.npmjs.org`。扩展若从 GitHub 拉，还会要 `github.com`，**未核实** v0.73 默认会不会在启动时访问。

---

## 4. 关掉自动更新

### Codex

```toml
check_for_update_on_startup = false
```

默认 true。官方在 [issue #3855](https://github.com/openai/codex/issues/3855) 确认用这个键。示例配置同一键。[config-sample](https://learn.chatgpt.com/docs/config-file/config-sample.md)

实现在 `codex-rs/tui`，且 `#![cfg(not(debug_assertions))]`。为真时，最多每 20 小时请求一次：

- 一律先看 `https://api.github.com/repos/openai/codex/releases/latest`
- 若判定为 npm / bun / pnpm / vite 全局安装，再请求 `https://registry.npmjs.org/@openai%2fcodex`
- Homebrew 才请求 `https://formulae.brew.sh/api/cask/codex.json`

[updates.rs @ rust-v0.177.0](https://github.com/openai/codex/blob/rust-v0.177.0/codex-rs/tui/src/updates.rs)、[npm_registry.rs @ rust-v0.177.0](https://github.com/openai/codex/blob/rust-v0.177.0/codex-rs/tui/src/npm_registry.rs)

**未核实** `codex app-server` 会不会调用这段 TUI 代码。只跑 app-server 时，这次没有调用点。配置仍应写上，避免以后用 TUI 做登录时去打 GitHub。

分析（和更新不是一回事）：

```toml
[analytics]
enabled = false
```

员工说这停的是 Statsig 指标，不停 `ab.chatgpt.com` 上的功能门。[issue #12188](https://github.com/openai/codex/issues/12188)。OTEL 默认不导出。[旧 config.md 的 otel 节](https://github.com/openai/codex/blob/88abbf58cec9843a7cebe250d71146314ebbcf1a/docs/config.md)

没找到关闭更新的环境变量。用 `config.toml`。

### Gemini

两套名字：

- 配置站仍写 `general.disableAutoUpdate`、`general.disableUpdateNag`，默认 false（即会更新、会提醒）。[配置文档](https://google-gemini.github.io/gemini-cli/docs/get-started/configuration.html)
- [PR #14142](https://github.com/google-gemini/gemini-cli/pull/14142)（2026-01-16 合并，早于 v0.73）改成 `general.enableAutoUpdate`（默认 **true**）、`general.enableAutoUpdateNotification`（默认 **true**）。旧键若为 true，会迁成新键 false。

**未核实** v0.73.0 的 `settingsSchema.ts` 最终键名。稳妥写法是新键显式关掉，并留旧键：

```json
{
  "general": {
    "enableAutoUpdate": false,
    "enableAutoUpdateNotification": false,
    "disableAutoUpdate": true,
    "disableUpdateNag": true
  }
}
```

放在该账号的 `~/.gemini/settings.json`（或 `GEMINI_CLI_HOME/.gemini/settings.json`）。

遥测另算，默认关。环境变量 `GEMINI_TELEMETRY_ENABLED=true` 才会打开。不要设它。[配置文档 telemetry 节](https://google-gemini.github.io/gemini-cli/docs/get-started/configuration.html)、[acp-mode.md 的调试遥测](https://github.com/google-gemini/gemini-cli/blob/v0.73.0/docs/cli/acp-mode.md)

没找到 `GEMINI_CLI_NO_UPDATE` 这类变量。Antigravity 的 `AGY_CLI_DISABLE_AUTO_UPDATE` 不要套到 Gemini CLI 上。

---

## 对我们方案的建议

1. **协议按装上的二进制生成，不要抄 main。** Codex 用 `codex app-server generate-ts`。Gemini 用 `@agentclientprotocol/sdk` 的 v1 入口；v0.73 的 `session/close` 若 v1 类型里没有，就当可选通知/请求，失败忽略。t3code 会谈 v2 再退 v1，我们固定 v1 更简单，除非 0.73 的 `--acp` 拒绝 v1。这一点 **未核实**。

2. **两个进程都用 stdio，后端当客户端。** Codex：`initialize` → `initialized` → `account/read` → `thread/start` → `turn/start`，只把 `item/agentMessage/delta` 和 `turn/completed` 转给用户。Gemini：`initialize` →（需要时）`authenticate` → `session/new` → `session/prompt`，只把 `session/update` 里的文本块转给用户。两边都要读 stderr，否则管道写满会假死。

3. **包装脚本清环境之后，必须把代理和家目录塞回去。** 至少 `HTTP_PROXY`、`HTTPS_PROXY`、`NO_PROXY`、`SSL_CERT_FILE`（若代理是 TLS 拦截）。Codex 再加 `CODEX_HOME`。Gemini 再加 `GEMINI_CLI_HOME`、`GEMINI_FORCE_FILE_STORAGE=true`。**未核实** 0.177 的 HTTP 客户端是否认 `HTTPS_PROXY`；若不认，订阅登录和推理都会失败，这要在真机上抓一次连接确认。

> 注：已被 ADR-0016 取代

4. **登录不要放进每次请求。** 用该 Linux 用户各做一次：`codex login --device-auth`，以及 Gemini 的 `NO_BROWSER` 或先在有浏览器的机器完成、确认凭据落在该用户的 home（不要跨用户拷 `auth.json` / `gemini-credentials.json`）。Codex 用 `cli_auth_credentials_store = "file"`。登录失败不要重试到把现有 `auth.json` 清掉。

5. **聊天档用执行拒绝，不要只靠提示词。** Codex：`shell_tool=false`、`unified_exec=false`、`hooks=false`、`sandbox_mode=read-only`、`approval_policy=never`，审批请求回 `decline`，并且不要调用 `thread/shellCommand` 和 `fs/write*`。Gemini：用户政策 deny 写文件和 shell；ACP 权限一律拒绝；`mcpServers` 空。Plan 模式不够。0.177 仍可能向模型广告 `apply_patch`，这一点沿用 #58662 的结论，需要用 0.177.x 抓一条请求确认。

6. **额度只读 Codex 的 `account/rateLimits/read`。** 显示 `usedPercent`、`windowDurationMins`、`resetsAt`，不要标成「5 小时 / 每周」，除非响应里的分钟数自己对得上。`ordinaryUsageAllowed == null` 时不要显示「已恢复」。

> 注：已被 ADR-0016 取代

Gemini 的 ACP 拿不到额度；要做就得另调 `retrieveUserQuota`，第一版可以不做。

7. **更新检查关掉，代理就不必为 GitHub 和 npm 开口。** Codex 写 `check_for_update_on_startup = false`。Gemini 按上一节把 enable/disable 两套都写上。`oaistatic.com`、`gstatic.com`、`googleusercontent.com` 先不放，用该账号跑一轮登录加一轮纯文本，看拒绝日志再加。必留的是 `chatgpt.com`、`auth.openai.com`，以及 Gemini 的 `cloudcode-pa.googleapis.com`、`oauth2.googleapis.com`、`accounts.google.com`。

8. **不要照搬 t3code 的完整 agent。** 他们要工作区、MCP、审批、多实例 continuation。我们只要订阅聊天。专用的薄客户端比接他们的 `effect-codex-app-server` 加整套 Provider 更贴这个边界；若用他们的包，也要锁到和 `@openai/codex@0.177.x` 同一份 schema，并关掉他们默认打开的 `experimentalApi`，除非某个需要的字段被标成实验。
