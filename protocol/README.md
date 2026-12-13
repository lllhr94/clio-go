# Clio WebSocket 协议 v0

所有 HTTP 请求体和 WebSocket 文本帧使用 UTF-8 JSON。Zod 定义位于 `src/index.ts`。在仓库根目录安装依赖后，用 `pnpm protocol:schema <输出目录>` 生成五份 Draft 2020-12 JSON Schema。WebSocket 客户端和节点分别使用 `client-message.json`、`server-message.json`。

## 配对与认证

向 `POST /pair` 发送 `{"code":"二维码中的配对码","deviceName":"我的手机"}`。成功返回 `deviceId`、`deviceToken`、`nodeId`、`epoch`。设备令牌是单个不透明字符串，请放进系统凭据存储。

HTTP 错误会带 `{"error":"…"}`。400/413 表示请求格式或大小有误，401 表示配对码不可用，409 表示节点是备用节点，429 表示尝试次数达到上限，503 表示节点暂时读写失败。每个来源最多累计 5 次失败，节点最多累计 50 次失败，均按 10 分钟滑动窗口计数。计数在重启时清空。

手机使用原生 WebSocket 客户端。升级路径为 `/ws`，带 `Authorization: Bearer <deviceToken>`。缺少令牌、令牌错误或已吊销时升级返回 401。请求应省略 `Origin`。如果设备被吊销，当前连接会断开。

## 连接与续传

1. 升级后先发送 `{"type":"hello","lastSeq":12}`。首次连接可以省略 `lastSeq`，节点从序号 0 后开始补发。
2. 节点返回 `welcome {nodeId, epoch, role, seq}`。其中 `seq` 是读到 hello 时的最新持久化序号。客户端按 `nodeId` 和 `epoch` 隔离缓存。看到新纪元或换节点时，用空缓存和省略 `lastSeq` 的 hello 重新连接。若客户端的游标超前，节点返回 `cursor_ahead` 并关闭连接。
3. 节点按 `seq` 升序补发所有严格大于 `lastSeq` 的 `event`。新提交的事件也可能进入这段补发。客户端每应用一条持久化事件后才推进游标。
4. 节点向每条仍在生成的消息发送一份 `snapshot {messageId, text}`。用快照的全文覆盖本地显示，包含空文本。随后收到 `ready {seq}`，补发完成，客户端可以发送命令。
5. 实时推送包含新的 `event` 和 `delta {messageId, offset, text}`。增量偏移量按 UTF-16 码元计算（Swift 可用 `text.utf16.count`）。完成、失败或停止事件带这次回复的终态全文，可覆盖增量内容。收到与本地长度不符的增量时，用最后应用的持久化序号重连取快照。

备用节点允许读取。客户端若已见过更大的纪元，应阻止向较旧节点写入。如果两个节点都报告自己是主节点，停下来等用户处理。连接收到 4001 表示本机纪元发生变化。

## 客户端命令

| `type` | 字段 | 返回 |
| --- | --- | --- |
| `send` | `id`、`text`、可选 `sessionId`、可选 `assistantId`、可选 `provider` | `receipt`。省略会话 ID 会创建会话。新会话省略助手 ID 时用 `default`。正在生成的会话返回 `session_busy`。 |
| `stop` | `id`、`sessionId` | `receipt`。停止命令抵达节点时该会话正在生成的回复。 |
| `sessions.list` | 无 | `sessions.list {sessions}`，按会话更新时间从新到旧。 |
| `messages.list` | `sessionId`、`limit`（1–100）、可选 `beforeSeq` | `messages.list {sessionId,messages,nextBeforeSeq?}`。每页按创建序号升序返回。用 `nextBeforeSeq` 请求更早的消息。 |
| `memory.list` | 无 | `memory.list {memories}`，每条带助手 ID、状态和来源消息 ID。 |
| `memory.confirm` | `id`、`memoryId` | `receipt`。把候选确认为记忆。 |
| `memory.update` | `id`、`memoryId`、`text` | `receipt`。修改原文并保留当前确认状态。 |
| `memory.delete` | `id`、`memoryId` | `receipt`。删除这条记忆。 |
| `models.list` | 无 | `models.list {providers,defaults}`。主节点和备用节点均可读取。 |
| `models.setKey` | `id`、`provider`、`apiKey` | `receipt`。验证成功后保存 DeepSeek 密钥。 |
| `models.removeKey` | `id`、`provider` | `receipt`。移除在 App 中填写的 DeepSeek 密钥。 |
| `models.setDefault` | `id`、可选 `assistantId`、`provider`、`model` | `receipt`。设置指定助手或全局的默认模型。 |
| `models.codex.login.start` | `id` | `receipt` 和 `models.codex.login`。启动 ChatGPT 设备码登录。 |
| `models.codex.login.cancel` | `id` | `receipt`。取消当前设备发起且尚未结束的登录。 |
| `models.codex.logout` | `id` | `receipt`。在当前主节点退出 Codex 账号。 |

写命令使用全局唯一的 `id`，例如 UUID。连续收到相同编号和相同内容时，节点只执行第一次。重复成功请求的回执状态是 `duplicate`，其余回执字段沿用第一次，原来被拒的请求仍返回原回执。编号被用于其他请求时返回 `id_conflict`。备用节点的新写命令返回 `not_primary`。跨纪元未收到回执的消息保留为「未送达」，交由用户决定。

`receipt {id,status,reason?,sessionId?,messageId?,seq?}` 中的 `seq` 指这条命令一起提交的最后一条事件。它不推进客户端的事件游标。回复生成结束或后台得到记忆候选时，会另有事件。

## 模型设置

`provider` 取 `deepseek` 或 `codex`。新会话优先使用 `send.provider`，省略时依次使用助手默认、全局默认。全局初始值是 DeepSeek 的 `deepseek-flash`。会话创建时记录提供方，之后以该记录为准。继续会话时传入另一提供方会返回 `provider_mismatch`。模型 ID 每次按当前同提供方的助手默认、全局默认和内置默认依次选择。读取升级前的 `session.created` 事件时，缺省的 `session.provider` 表示 `deepseek`。

`models.list` 的 `defaults` 含一项全局默认和各项已设置的助手默认，元素为 `{assistantId?,provider,model}`。选择模型时使用对应提供方项的 `models` 数组。模型不存在时返回 `model_not_found`。两项都返回 `chatAvailable: true`。Codex 项代表用 ChatGPT 账号登录的 GPT；未登录时发消息会得到 `message.failed`，原因提示去设置里登录。

DeepSeek 项的 `key` 为 `{isSet,last4,setAt,lastVerification}`。后三项在无值时为 `null`。成功验证的密钥显示 `lastVerification: "valid"`，`setAt` 为 Unix 毫秒。旧部署的环境变量作为后备，后备密钥的 `setAt` 和 `lastVerification` 均为 `null`。填写时请提交完整密钥，保存后清空输入框，单独显示末尾四位。

| 密钥回执 `reason` | 含义 |
| --- | --- |
| `invalid_api_key` | 需要完整的 DeepSeek 密钥，掩码和末尾四位均无法保存。 |
| `key_rejected` | DeepSeek 拒绝了密钥。 |
| `key_verification_rate_limited` | DeepSeek 限制了验证请求频率。 |
| `key_verification_unavailable` | 暂时无法连通或完成验证。 |
| `key_not_supported` | 该提供方使用账号登录。 |

密钥验证失败时保留原设置。密钥变更和默认模型变更使用带序号的事件，随后可重新读取列表。

### ChatGPT 登录与额度

`models.codex.login` 是推送给发起登录的已配对设备的即时消息。它的 `loginId` 等于登录开始命令的 `id`，可以早于回执到达。该消息没有 `seq`，客户端无需写入续传游标。

| `status` | 字段与行为 |
| --- | --- |
| `pending` | 展示 `verificationUrl` 与 `userCode`。用户打开页面并输入设备码，正在等待的同一设备重连时会再次收到挑战。 |
| `succeeded` | 登录成功，重新获取 `models.list`。 |
| `cancelled` | 清除设备码。 |
| `failed` | 清除设备码。根据 `reason`（`codex_login_failed` 或 `codex_unavailable`）显示错误。 |

同一主节点同时允许一个登录流程。已有流程时返回 `codex_login_in_progress`，当前设备没有可取消的流程时返回 `codex_login_not_found`。回到设置页、重连或退出登录后，用 `models.list` 确认账号状态。大脑重启后仍需登录时，用新的命令 ID 开始流程。

Codex 项的 `login` 为 `signed_in`、`signed_out` 或 `unavailable`。已登录且聊过至少一次后，`rateLimits` 中的 `fiveHour` 和 `weekly` 各含 `{usedPercent,resetsAt}`，取自最近一次 ChatGPT 回复的 `x-codex-*` 响应头。重置时间使用 Unix 毫秒，未给出时为 `null`，缺少窗口时省略该窗口。大脑重启后要再聊一次才有额度数据。

## 事件与列表

持久化事件的外层为 `{type:"event",seq,at,kind,…}`，时间使用 Unix 毫秒。节点在本版本保留全部事件。

| `kind` | 附带字段 |
| --- | --- |
| `session.created` | `session` |
| `message.created` | `message`。用户消息创建即完成，助手消息创建时为 `generating`。列表用这条创建事件的 `seq` 分页。 |
| `message.completed` | `sessionId`、`messageId`、`text` |
| `message.failed` | `sessionId`、`messageId`、`text`、`reason`。重启中断时为「重启中断」。 |
| `turn.stopped` | `sessionId`、`messageId`、`text` |
| `memory.proposed` | `assistantId`、`memoryId`、`status` |
| `memory.changed` | `assistantId`、`memoryId`、`status`、`action`（`created`、`confirmed`、`updated`、`deleted`） |
| `models.key.changed` | `provider`、`key`，格式与模型列表一致。 |
| `models.default.changed` | `selection {assistantId?,provider,model}`。 |

收到记忆事件后，用 `memory.list` 获取当前原文和状态。记忆事件只保留变更元数据。历史列表中的 `generating` 消息只含持久化内容，显示全文要用快照和增量。客户端消息格式失效时会收到 `error {code}`，查看 JSON Schema 可获得错误码全集。
