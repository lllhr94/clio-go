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
| `send` | `id`、`text`、可选 `sessionId`、可选 `assistantId` | `receipt`。省略会话 ID 会创建会话。新会话省略助手 ID 时用 `default`。正在生成的会话返回 `session_busy`。 |
| `stop` | `id`、`sessionId` | `receipt`。停止命令抵达节点时该会话正在生成的回复。 |
| `sessions.list` | 无 | `sessions.list {sessions}`，按会话更新时间从新到旧。 |
| `messages.list` | `sessionId`、`limit`（1–100）、可选 `beforeSeq` | `messages.list {sessionId,messages,nextBeforeSeq?}`。每页按创建序号升序返回。用 `nextBeforeSeq` 请求更早的消息。 |
| `memory.list` | 无 | `memory.list {memories}`，每条带助手 ID、状态和来源消息 ID。 |
| `memory.confirm` | `id`、`memoryId` | `receipt`。把候选确认为记忆。 |
| `memory.update` | `id`、`memoryId`、`text` | `receipt`。修改原文并保留当前确认状态。 |
| `memory.delete` | `id`、`memoryId` | `receipt`。删除这条记忆。 |

写命令使用全局唯一的 `id`，例如 UUID。连续收到相同编号和相同内容时，节点只执行第一次。重复成功请求的回执状态是 `duplicate`，其余回执字段沿用第一次，原来被拒的请求仍返回原回执。编号被用于其他请求时返回 `id_conflict`。备用节点的新写命令返回 `not_primary`。跨纪元未收到回执的消息保留为「未送达」，交由用户决定。

`receipt {id,status,reason?,sessionId?,messageId?,seq?}` 中的 `seq` 指这条命令一起提交的最后一条事件。它不推进客户端的事件游标。回复生成结束或后台得到记忆候选时，会另有事件。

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

收到记忆事件后，用 `memory.list` 获取当前原文和状态。记忆事件只保留变更元数据。历史列表中的 `generating` 消息只含持久化内容，显示全文要用快照和增量。客户端消息格式失效时会收到 `error {code}`，查看 JSON Schema 可获得错误码全集。
