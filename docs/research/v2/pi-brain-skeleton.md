日期：2026-12-13。来源：Claude 调研子代理。状态：已采纳。

# Pi 大脑骨架调研

只读。核对时间 2026-12-13。Pi 钉在 tag `v1.10.0`（`23b38e60d3506a7fefc2b31db65e680f4d7a8350`）。T3 Code 钉在 main `8bf2df568edf64067d96ecfcfae7f7deedf0a88e`（2026-12-13T09:23:00Z）。本机 Node 是 v26.13.1。

ADR 来自 [PR #78](https://github.com/lllhr94/clio-go/pull/78)：`docs/adr/0013-typescript-brain-with-thin-pi-layer.md`、`docs/adr/0021-sequenced-events-and-restart-recovery.md`。0013 已定 Node 26、pnpm、Hono、better-sqlite3、Zod、Vitest，Pi 只留 `pi-ai` 和 `pi-agent-core`。0021 要自增序号、命令回执幂等、同一事务，重启后审批继续等、没跑完的工具标中断且不重跑；T3 重启时取消审批这一条不学。

下面和 0013 不一致的只有存储：建议第 1a 步用 `node:sqlite`，并改 ADR。其余跟着 0013。

## 1. `pi-ai` 和 `pi-agent-core`

用新作用域，旧包已弃用。

| | 包名 | 版本 | 许可证 | Node | 本包解压体积 |
|---|---|---|---|---|---|
| 模型 | [`@earendil-works/pi-ai`](https://www.npmjs.com/package/@earendil-works/pi-ai/v/1.10.0) | 1.10.0（2026-12-11） | MIT | `>=22.19.0` | 4,902,295 字节，955 个文件 |
| 工具循环 | [`@earendil-works/pi-agent-core`](https://www.npmjs.com/package/@earendil-works/pi-agent-core/v/1.10.0) | 1.10.0 | MIT | `>=22.19.0` | 274,345 字节，26 个文件 |

来源：[npm registry](https://registry.npmjs.org/@earendil-works/pi-ai/1.10.0) 的 `engines`、`license`、`dist.unpackedSize`；仓库 [earendil-works/pi](https://github.com/earendil-works/pi/tree/v1.10.0/packages/ai)，`package.json` 的 `engines` 在 [packages/ai/package.json:111](https://github.com/earendil-works/pi/blob/v1.10.0/packages/ai/package.json#L111)。`pi-agent-core` 只依赖同版本的 `pi-ai` 和 `pi-schema`（[npm 页](https://www.npmjs.com/package/@earendil-works/pi-agent-core/v/1.10.0)）。

`@mariozechner/pi-ai` 和 `@mariozechner/pi-agent-core` 停在 0.73.1，npm 写明 `please use @earendil-works/pi-ai instead going forward`（2026-05-07）。

`pi-ai` 的直接依赖解压体积（不含它们再拉的包）：

| 包 | 字节 |
|---|---|
| `openai@7.59.0` | 24,112,289 |
| `@google/genai@3.6.1` | 13,504,306 |
| `@anthropic-ai/sdk@0.129.0` | 9,503,985 |
| `@earendil-works/pi-ai` 自身 | 4,902,295 |
| `@aws-sdk/client-bedrock-runtime@3.1127.0` | 860,206 |
| `@earendil-works/pi-schema@1.10.0` | 660,120 |
| `@earendil-works/pi-telemetry@1.10.0` | 226,324 |

以上是 `npm view <pkg> dist.unpackedSize`。只算直接依赖、且没算 `@smithy/node-http-handler`、`http-proxy-agent`、`https-proxy-agent`、`partial-json`、`@aws-sdk/credential-provider-node` 时，已经大约 54 MB。AWS 客户端本体很小，传递的 `@aws-sdk` / `@smithy` 整棵树没有安装实测。README 说按提供方子路径引入可以让打包器拆包（[README:258](https://github.com/earendil-works/pi/blob/v1.10.0/packages/ai/README.md#L258)），但 `npm install` 仍会装上 `package.json` 里的全部 `dependencies`（[package.json:81](https://github.com/earendil-works/pi/blob/v1.10.0/packages/ai/package.json#L81)）。

### 提供方

README 列表（[README:64-98](https://github.com/earendil-works/pi/blob/v1.10.0/packages/ai/README.md#L64)）：OpenAI、Ant Ling、Azure OpenAI (Responses)、OpenAI Codex、Radius、TypeSafe、DeepSeek、NVIDIA NIM、Anthropic、Google、Vertex AI、Mistral、Groq、Cerebras、Cloudflare AI Gateway、Cloudflare Workers AI、xAI、OpenRouter、Vercel AI Gateway、ZAI（另有中国区）、MiniMax（另有中国区）、Together、Baseten、Hugging Face、Moonshot（另有中国区）、GitHub Copilot、Amazon Bedrock、OpenCode Zen、OpenCode Go、Fireworks、Kimi For Coding、Meta、Qwen Token Plan（团队/个人，各有中国区）、Xiaomi MiMo（另有 cn/ams/sgp）、以及任意 OpenAI 兼容接口（Ollama、vLLM、LM Studio）。

对应工厂在 `packages/ai/src/providers/*.ts`（tag `v1.10.0` 的目录列表）。DeepSeek 只有 `deepseek.ts`，没有单独的中国区文件。入口把 base URL 写成 `https://api.deepseek.com`，密钥环境变量 `DEEPSEEK_API_KEY`（[deepseek.ts:6-14](https://github.com/earendil-works/pi/blob/v1.10.0/packages/ai/src/providers/deepseek.ts#L6)，[README:500](https://github.com/earendil-works/pi/blob/v1.10.0/packages/ai/README.md#L500)）。模型目录 JSON 在 tag 里的 `packages/ai/src/providers/data/deepseek.json` 返回 404，是生成物，未看到每个模型是否再覆盖 `baseUrl`。

### base URL 和 HTTP 代理

OpenAI 兼容接口：自己 `createProvider`，模型带 `baseUrl`，API 用 `openAICompletionsApi()`。Ollama 例子是 `http://localhost:11434/v1`（[README:1348-1384](https://github.com/earendil-works/pi/blob/v1.10.0/packages/ai/README.md#L1348)）。`openai-completions` 把这个字段传给 SDK 的 `baseURL`（[openai-completions.ts:710-712](https://github.com/earendil-works/pi/blob/v1.10.0/packages/ai/src/api/openai-completions.ts#L710)）。未知端点用模型上的 `compat` 关掉 `developer` 角色和 `reasoning_effort`（[README:1521](https://github.com/earendil-works/pi/blob/v1.10.0/packages/ai/README.md#L1521)）。

HTTP 代理是另一件事。解析器读 `HTTP_PROXY`、`HTTPS_PROXY`、`ALL_PROXY`、`NO_PROXY` 以及小写和 `npm_config_*`，请求的 `options.env` 优先于进程环境（[node-http-proxy.ts:13-23](https://github.com/earendil-works/pi/blob/v1.10.0/packages/ai/src/utils/node-http-proxy.ts#L13)、[README:1861-1863](https://github.com/earendil-works/pi/blob/v1.10.0/packages/ai/README.md#L1861)）。只接受 `http:` 和 `https:`，SOCKS 和 PAC 直接抛错（[node-http-proxy.ts:138-160](https://github.com/earendil-works/pi/blob/v1.10.0/packages/ai/src/utils/node-http-proxy.ts#L138)）。

已打开源码确认装上代理 agent 的只有 Bedrock：`resolveHttpProxyUrlForTarget` 之后用 `http-proxy-agent` / `https-proxy-agent`（[bedrock-converse-stream.ts:237-246](https://github.com/earendil-works/pi/blob/v1.10.0/packages/ai/src/api/bedrock-converse-stream.ts#L237)）。`openai-completions` 只把调用方传入的 `options.fetch` 交给 SDK，自己不装代理（[openai-completions.ts:269-276](https://github.com/earendil-works/pi/blob/v1.10.0/packages/ai/src/api/openai-completions.ts#L269)）。Anthropic、Google 是否同样只靠调用方的 `fetch`，本次没逐个打开，标未核实。

`pi-agent-core` 的 `proxy.ts` 是「请求打到我们自己的服务器，由服务器再去调模型」，不是系统 HTTP 代理（[proxy.ts:1-3](https://github.com/earendil-works/pi/blob/v1.10.0/packages/agent/src/proxy.ts#L1)、[proxy.ts:72-88](https://github.com/earendil-works/pi/blob/v1.10.0/packages/agent/src/proxy.ts#L72)）。大脑在 NAS 上直接调模型时用不上。

### 流式事件、用量、中断

`AssistantMessageEvent`（[types.ts:860-876](https://github.com/earendil-works/pi/blob/v1.10.0/packages/ai/src/types.ts#L860)）：`start`、`text_start` / `text_delta` / `text_end`、`thinking_start` / `thinking_delta` / `thinking_end`、`toolcall_start` / `toolcall_delta` / `toolcall_end`、`done`、`error`。`partial` 是同一条正在长的消息，不是事件当时的快照。

`StopReason`（[types.ts:521](https://github.com/earendil-works/pi/blob/v1.10.0/packages/ai/src/types.ts#L521)）：`pending`、`stop`、`length`、`toolUse`、`error`、`aborted`、`deferred`。

`Usage`（[types.ts:485-518](https://github.com/earendil-works/pi/blob/v1.10.0/packages/ai/src/types.ts#L485)）：`input`、`output`、`cacheRead`、`cacheWrite`、可选 `cacheWrite1h`（注释写只有 Anthropic 会拆 1 小时缓存）、可选 `reasoning`、可选 `imageOutput`、`totalTokens`，以及 `cost.input/output/cacheRead/cacheWrite/total`。`cost.totalFromProvider === true` 表示总价是提供方账单，否则是目录估价。

DeepSeek 走 `openai-completions`。缓存命中读 `prompt_tokens_details.cached_tokens`，没有就读 DeepSeek 的 `prompt_cache_hit_tokens`，再没有就读顶层 `cached_tokens`，写入 `usage.cacheRead`（[openai-completions.ts:1472-1493](https://github.com/earendil-works/pi/blob/v1.10.0/packages/ai/src/api/openai-completions.ts#L1472)）。

中断：请求选项有 `signal?: AbortSignal`（[types.ts:168](https://github.com/earendil-works/pi/blob/v1.10.0/packages/ai/src/types.ts#L168)）。取消后 `stopReason` 为 `aborted`，事件是 `{ type: "error", reason: "aborted", error }`（[types.ts:876](https://github.com/earendil-works/pi/blob/v1.10.0/packages/ai/src/types.ts#L876)）。Agent 上是 `abort()`，打当前这一轮的 `AbortController`（[agent.ts:349-351](https://github.com/earendil-works/pi/blob/v1.10.0/packages/agent/src/agent.ts#L349)）。

## 2. 工具循环、审批、恢复

工具是 `AgentTool`（[types.ts:478-511](https://github.com/earendil-works/pi/blob/v1.10.0/packages/agent/src/types.ts#L478)）：`label`、JSON Schema 的 `parameters`、`execute(toolCallId, params, signal?, onUpdate?)`、可选 `prepareArguments`、`outputSchema`、`executionMode`（`sequential` 或 `parallel`，默认平行，[types.ts:315-324](https://github.com/earendil-works/pi/blob/v1.10.0/packages/agent/src/types.ts#L315)）。还有 `replay?: "never" | "safe"`，注释是「持久意图在、结果未知时怎么恢复」（[types.ts:501-502](https://github.com/earendil-works/pi/blob/v1.10.0/packages/agent/src/types.ts#L501)）。`agent.ts` 和 `agent-loop.ts` 都不读这个字段。coding-agent 读不读，未核实。不能把它当成现成的重启恢复。

审批插在 `beforeToolCall`。参数校验之后、`execute` 之前 `await` 这个函数（[agent-loop.ts:737-764](https://github.com/earendil-works/pi/blob/v1.10.0/packages/agent/src/agent-loop.ts#L737)）。返回 `{ block: true, reason? }` 就不执行，改成一条错误工具结果。这里没有超时。要「停住等用户」就把 Promise 挂住，批准时 resolve 成 `undefined` 或 `{}`。钩子自己负责听 `signal`（[types.ts:326-333](https://github.com/earendil-works/pi/blob/v1.10.0/packages/agent/src/types.ts#L326)）。若批准等待不听 signal，`abort()` 也解不开这一钩。进程一退出，这个 Promise 就没了，Pi 不会把它写进磁盘。

从中途再走：`new Agent({ initialState: { messages, model, tools, ... } })`（[agent.ts:78-81](https://github.com/earendil-works/pi/blob/v1.10.0/packages/agent/src/agent.ts#L78)、[agent.ts:238-240](https://github.com/earendil-works/pi/blob/v1.10.0/packages/agent/src/agent.ts#L238)），然后 `continue()`。最后一条必须是 user 或 toolResult；停在 assistant 会抛 `Cannot continue from message role: assistant`，除非队列里还有 steering / follow-up（[agent.ts:392-419](https://github.com/earendil-works/pi/blob/v1.10.0/packages/agent/src/agent.ts#L392)）。所以重启后要先自己把没跑完的工具补成一对结果，再 `continue()`。这和 0021「补一条中断结果、不重跑」对得上，补结果是我们的存储做的，不是 Pi 做的。

事件：`subscribe(listener)`（[agent.ts:275-278](https://github.com/earendil-works/pi/blob/v1.10.0/packages/agent/src/agent.ts#L275)）。`AgentEvent`（[types.ts:528-551](https://github.com/earendil-works/pi/blob/v1.10.0/packages/agent/src/types.ts#L528)）：`agent_start`、`agent_end`、`turn_start`、`turn_end`、`message_start`、`message_update`（带上面的 `AssistantMessageEvent`）、`message_end`、`tool_execution_start`、`tool_execution_update`、`tool_execution_end`。另有 `afterToolCall`、`finishTurn`、`prepareRequest`、`prepareNextTurn`。插话用 `steer()`（这一轮工具跑完再注入），跟完用 `followUp()`（否则要停才注入）（[agent.ts:307-315](https://github.com/earendil-works/pi/blob/v1.10.0/packages/agent/src/agent.ts#L307)）。

## 3. SQLite

### `node:sqlite` 在已发布的 Node 26 上

[Node.js v26.15.0 文档](https://nodejs.org/api/sqlite.html) 写 Stability **1.2 Release candidate**。v22.13.0 / v23.4.0 起不再挡在 `--experimental-sqlite` 后面，但文档仍标 experimental。主分支文档已改成 Stability 2（[nodejs/node#67654](https://github.com/nodejs/node/pull/67654)，2026-11-22 合并）。v26.15.0 的文档页还没有这句话。下一个 26 补丁会不会带上，未核实。

本机 v26.13.1：`import { DatabaseSync } from "node:sqlite"` 不用任何标志就能打开。`--experimental-sqlite` 仍然能传、不报错。`DatabaseSync` 在 v26.15 文档里是 `Database` 的弃用别名。

内置 SQLite **3.54.1**。`sqlite_compileoption_used('ENABLE_FTS5')` 为 1。`CREATE VIRTUAL TABLE ... USING fts5(body, tokenize = 'trigram')` 成功。`你好世界测试` 上，`MATCH '世界'`（2 字）0 行，`MATCH '好世界'`（3 字）命中；`HelloWorld` 上 `Hel` 和 `Hello` 都命中。事务用 SQL `BEGIN` / `ROLLBACK` / `COMMIT`，`database.isTransaction` 在回滚后为 false。文档没有 better-sqlite3 那种 `db.transaction(fn)` 助手。

WAL：v26.15.0 文档的构造参数里没有 `wal`。主分支有 `wal: true`，打开时执行 `PRAGMA journal_mode = WAL`（[nodejs/node#68097](https://github.com/nodejs/node/pull/68097)，2026-12-10 合并）。本机 `{ wal: true }` 不抛错，但 `journal_mode` 仍是 `delete`（未知选项被忽略）。`PRAGMA journal_mode = WAL` 会变成 `wal`。第 1a 步用 PRAGMA，不要用构造参数。

### 和 `better-sqlite3` 比

[`better-sqlite3@13.2.0`](https://www.npmjs.com/package/better-sqlite3/v/13.2.0)：MIT，`node >= 22`，解压 27,782,215 字节。`package.json` 的 `files` 含 `prebuilds/**`，`exports` 按平台拆开（`win32-x64`、`darwin-arm64` 等），`gypfile` 为 false，依赖 `node-addon-api`（[unpkg 上的 package.json](https://unpkg.com/better-sqlite3@13.2.0/package.json)）。也就是包里带各平台预编译二进制和一份自己的 SQLite，正常安装不用现场编译。它自带的 SQLite 版本号，未核实。有没有在 Node 26 上加载成功，本次没安装，未核实。

自述是 “The fastest and simplest library for SQLite in Node.js.” 没有找到和 Node 26 `node:sqlite` 的同机公开数字，这里不写倍数。两边都是同步 API。`node:sqlite` 零依赖、SQLite 跟着 Node 走；`better-sqlite3` 多 20MB 级原生包，换 Node 大版本时要看预编译是否还在。

ADR-0013 写的是 better-sqlite3。T3 用的是 `node:sqlite`，见下一节。FTS5 trigram 在本机 `node:sqlite` 上可用，这是记忆搜索要用的。第 1a 步建议 `node:sqlite`，并把 0013 那一句改掉。若不能接受 Release candidate，就维持 better-sqlite3，trigram 仍用 SQL，不依赖 Node 把模块标成 Stable。

### T3 怎么打开库

[`packages/shared/src/nodeSqliteClient.ts`](https://github.com/pingdotgg/t3code/blob/8bf2df568edf64067d96ecfcfae7f7deedf0a88e/packages/shared/src/nodeSqliteClient.ts) 是 Effect 的 SQL 客户端，底层 `new DatabaseSync(filename, { readOnly, allowExtension: false })`（约第 821 行）。写连接的事务是 `BEGIN IMMEDIATE`（约第 1156 行）。[`apps/server/src/persistence/Sqlite.ts`](https://github.com/pingdotgg/t3code/blob/8bf2df568edf64067d96ecfcfae7f7deedf0a88e/apps/server/src/persistence/Sqlite.ts) 打开后执行 `PRAGMA busy_timeout = 5000`、`foreign_keys = ON`、`journal_mode = WAL`、`synchronous = NORMAL`、`journal_size_limit` 128MB（第 76-95 行）。要求 Node `>=22.16`、`>=23.11` 或 `>=24`（文件头注释，因为用了 `StatementSync.columns()`）。

## 4. T3 的事件表、回执、重启、录制回放

学设计，不搬 Effect。当前写路径在 orchestration v2，表仍是 v1 那两张，后来加过列。

### `orchestration_events`

建表：[001_OrchestrationEvents.ts:8-22](https://github.com/pingdotgg/t3code/blob/8bf2df568edf64067d96ecfcfae7f7deedf0a88e/apps/server/src/persistence/Migrations/001_OrchestrationEvents.ts#L8)

| 列 | 约束 |
|---|---|
| `sequence` | `INTEGER PRIMARY KEY AUTOINCREMENT` |
| `event_id` | `TEXT NOT NULL UNIQUE` |
| `aggregate_kind` | `TEXT NOT NULL` |
| `stream_id` | `TEXT NOT NULL` |
| `stream_version` | `INTEGER NOT NULL` |
| `event_type` | `TEXT NOT NULL` |
| `occurred_at` | `TEXT NOT NULL` |
| `command_id` | `TEXT`，可空 |
| `causation_event_id` | `TEXT`，可空 |
| `correlation_id` | `TEXT`，可空 |
| `actor_kind` | `TEXT NOT NULL` |
| `payload_json` | `TEXT NOT NULL` |
| `metadata_json` | `TEXT NOT NULL` |

唯一索引 `(aggregate_kind, stream_id, stream_version)`。后来 [ApplicationEventSource.ts:36-38](https://github.com/pingdotgg/t3code/blob/8bf2df568edf64067d96ecfcfae7f7deedf0a88e/apps/server/src/persistence/Migrations/OrchestrationV2/ApplicationEventSource.ts#L36) 加上 `application_event_version INTEGER NOT NULL DEFAULT 1`。仓库里还有 `078_DropOrchestrationEventCorrelationIndex.ts`，本次没打开，不假定 `correlation_id` 索引还在。

### `orchestration_command_receipts`

建表：[002_OrchestrationCommandReceipts.ts:8-16](https://github.com/pingdotgg/t3code/blob/8bf2df568edf64067d96ecfcfae7f7deedf0a88e/apps/server/src/persistence/Migrations/002_OrchestrationCommandReceipts.ts#L8)

| 列 | 约束 |
|---|---|
| `command_id` | `TEXT PRIMARY KEY` |
| `aggregate_kind` | `TEXT NOT NULL` |
| `aggregate_id` | `TEXT NOT NULL` |
| `accepted_at` | `TEXT NOT NULL` |
| `result_sequence` | `INTEGER NOT NULL` |
| `status` | `TEXT NOT NULL`（代码里是 `accepted` 或 `rejected`） |
| `error` | `TEXT`，可空 |

[ApplicationEventSource.ts:44-46](https://github.com/pingdotgg/t3code/blob/8bf2df568edf64067d96ecfcfae7f7deedf0a88e/apps/server/src/persistence/Migrations/OrchestrationV2/ApplicationEventSource.ts#L44) 加上 `command_type TEXT NOT NULL DEFAULT 'legacy'`。当前读写列就是这 8 个（[OrchestrationCommandReceipts.ts:60-78](https://github.com/pingdotgg/t3code/blob/8bf2df568edf64067d96ecfcfae7f7deedf0a88e/apps/server/src/persistence/OrchestrationCommandReceipts.ts#L60)）。幂等是 `INSERT ... ON CONFLICT(command_id) DO NOTHING RETURNING command_id`，插入到行才算这次占住了键（同文件第 119-142 行）。`132_DropCommandReceiptSequenceIndex.ts` 没打开，不假定 `result_sequence` 索引还在。

### 同一事务

[`EventSink.ts`](https://github.com/pingdotgg/t3code/blob/8bf2df568edf64067d96ecfcfae7f7deedf0a88e/apps/server/src/orchestration-v2/EventSink.ts) 的 `commitThenPublishNow` 用 `sql.withTransaction` 包住写入，提交成功才发布（第 355-379 行）。`commitCommand` 在这个事务里：先 `insertIfAbsent` 占住 `command_id`（占不到就读出旧回执，`committed: false`），再 `eventStore.append`，最后 `upsert` 回执并把 `resultSequence` 写成事件序号（第 928-1019 行）。拒绝的命令也在 `sql.withTransaction` 里写回执（第 1042 行附近）。

### 重启

[`ProviderRuntimeRecoveryService.ts`](https://github.com/pingdotgg/t3code/blob/8bf2df568edf64067d96ecfcfae7f7deedf0a88e/apps/server/src/orchestration-v2/ProviderRuntimeRecoveryService.ts)。启动或关闭时，没结束的 run 标 `cancelled`（第 694-708 行）。待处理的 runtime request：能改成「以后用消息回答」的提问留着，但能力改成 `message`（第 297-309、666-674 行）；其余在启动时标 `expired`，关闭时标 `cancelled`，原因是重启或关闭时提供方回调回不来了（第 676-691 行）。没结束的 turn item（含 `dynamic_tool`）标 `cancelled`（第 103-104、162-174 行）。

这就是 0021 说的「T3 重启时取消还在等的审批」。它比一句「全部取消」细：一部分提问改成消息，其余请求过期。没有在读过的段落里看到「给工具调用补一条中断结果再让模型继续」。Clio 不学取消审批，工具中断结果要自己补。

同目录还有 [`RestartContinuation.ts`](https://github.com/pingdotgg/t3code/blob/8bf2df568edf64067d96ecfcfae7f7deedf0a88e/apps/server/src/orchestration-v2/RestartContinuation.ts)，管额度恢复后要不要把没跑完的 run 再送一次。0021 里「额度恢复后继续」默认关，和这里不是同一条。

### 测试怎么录、怎么放

这是提供方进程的通信回放，不是事件表回放。

录制脚本（main 上能搜到的）：

- `apps/server/scripts/record-pi-rpc-replay-fixture.ts`
- `record-claude-agent-sdk-replay-fixture.ts`
- `record-codex-app-server-replay-fixture.ts`
- `record-cursor-agent-sdk-replay-fixture.ts`
- `record-fx-acp-replay-fixture.ts`
- `record-kiro-acp-replay-fixture.ts`
- `record-muse-msp-replay-fixture.ts`

Pi 这一份（[record-pi-rpc-replay-fixture.ts](https://github.com/pingdotgg/t3code/blob/8bf2df568edf64067d96ecfcfae7f7deedf0a88e/apps/server/scripts/record-pi-rpc-replay-fixture.ts)）：`--scenario` 选夹具，真的拉起 `pi`，用 `makePiRecordingSpawner` 把进程帧记下来（第 220-233 行）。写盘前把工作区路径、会话路径、家目录、UUID、ISO 时间、thinking/text 签名归一（第 76-171 行）。输出是 NDJSON：第一行 `transcript_start`，后面每行一条 entry（第 176-182、308-310 行）。写盘前先用归一化后的记录再跑一遍，断言通过才落盘（第 289-306 行）。

回放：[ProviderReplayFixtures.ts](https://github.com/pingdotgg/t3code/blob/8bf2df568edf64067d96ecfcfae7f7deedf0a88e/apps/server/src/orchestration-v2/testkit/ProviderReplayFixtures.ts) 读录好的 transcript，再交给 `runOrchestratorV2ProviderReplayScenario`（第 51-54、115 行起）。夹具名单在 `testkit/fixtures/index.ts`。0021 说录官方 CLI 要先脱敏再进仓库，和这里的路径 / UUID / 时间归一是同一类事。

事件表自己的「append 再按 sequence 读回」在 `apps/server/src/persistence/` 的 EventStore 测试里。本次没有对着 `8bf2df56` 重读那个测试文件。

## 5. 最小骨架怎么选

| 选择 | 理由 |
|---|---|
| pnpm 工作区，先只有 `protocol` 和 `brain` 两个包 | 0013 已定 pnpm。通信格式要单独生成 JSON Schema，不能和大脑实现打在一个包里。`ios/`、`design/`、`deploy/` 第 1a 步不建。 |
| TypeScript `strict`，`"type": "module"`，`module` / `moduleResolution` 用 `NodeNext` | 两个 Pi 包都是 ESM，导出在 `exports` 里（[package.json:12-31](https://github.com/earendil-works/pi/blob/v1.10.0/packages/ai/package.json#L12)）。NodeNext 才能按它们的条件导出解析。 |
| Vitest | 0013 已写 Vitest。`pi-agent-core` 1.10.0 的 devDependency 是 Vitest 4.1.12；npm 上当前最新是 5.1.2。用当前 Vitest 即可，契约测试不依赖它的内部。`node:test` 零依赖，但要改 ADR，第 1a 步不改这一条。 |
| Biome（当前 2.6.11，MIT OR Apache-2.0） | 一个包同时格式化和 lint，不用再装 ESLint 和 typescript-eslint。`pnpm lint` 调它就行。 |
| Zod 4.6.7 的 `z.toJSONSchema()`，不另加 `zod-to-json-schema` | [Zod JSON Schema 文档](https://zod.dev/json-schema)：4.0 起自带，默认 Draft 2020-12，可指定 `draft-07`。Swift 类型生成不放进第 1a 步。 |
| `node:sqlite`，WAL 用 PRAGMA | 零依赖；本机已验证事务、WAL、FTS5 trigram。T3 也是这条路。和 0013 的 better-sqlite3 冲突，第 1a 步的 ADR 改动里改掉这一句。不能接受 Release candidate 就留 better-sqlite3。 |

Hono 和 ws 留到有 HTTP 命令接口时再加。0013 把它写成基础件，第 1a 步只是先不做服务器。

## 建议的第 1a 步骨架

```
package.json                 私有根，只放工作区脚本：typecheck、lint、test
pnpm-workspace.yaml          packages: protocol, brain
tsconfig.base.json           strict、NodeNext、ESM
biome.json
protocol/
  src/commands.ts            客户端命令的 Zod（含请求号）
  src/events.ts              下行事件的 Zod（含序号）
  src/emit-schema.ts         z.toJSONSchema，写出 schema 文件供以后生成 Swift
brain/
  src/engine/pi.ts           全仓库唯一允许 import Pi 的文件：建模型、流式、Agent、abort
  src/engine/tools.ts        AgentTool 定义；beforeToolCall 里等审批，不设超时
  src/store/db.ts            node:sqlite 打开、PRAGMA WAL、迁移
  src/store/events.ts        自增序号事件表，按序号读
  src/store/receipts.ts      请求号回执；和事件同一事务
  src/session/recovery.ts    启动时：待审批保持等待；没跑完的工具补中断结果，不重跑
  src/session/run.ts         把存储里的消息装进 Agent，批准后 continue()
```

第 1a 步的测试只覆盖三件事：序号不漏、同一请求号第二次不再执行、重启后审批还在且未完成工具变成一条中断结果。Pi 的流式、DeepSeek 缓存命中、图片、停止放到 0013 说的契约测试，不放进这一步。
