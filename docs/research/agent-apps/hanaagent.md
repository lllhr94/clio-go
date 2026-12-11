# HanaAgent 调研（给 clio-go #22 / #23 / #26 / #27 / #46）

- 仓库：https://github.com/liliMozi/openhanako （项目已改名 HanaAgent，仓库名未改）
- 许可证：Apache-2.0（`LICENSE`）
- 技术栈：TypeScript；Electron + React 19 + Zustand；服务端 Hono（HTTP + WebSocket）独立 Node 进程；Agent 内核用 Pi SDK；better-sqlite3（`README.md`「技术栈」）
- 公开代码最近一次提交：2026-10-11，`9a6cabf`（`package.json` 版本 0.450.0）
- 活跃度：很高。约 6.9k star、587 fork；最新发布 v1.6.60-beta（2026-12-08），12 月上旬几乎每天发版
- **重要**：1.x 的源码没有公开。release 页写明 “Source code” 压缩包是历史代码快照，不是该版本源码（[v1.6.60-beta](https://github.com/liliMozi/openhanako/releases/tag/v1.6.60-beta)「下载说明」）

读法：下文路径都指 `9a6cabf`，链接格式 `https://github.com/liliMozi/openhanako/blob/9a6cabf/<路径>`。标 **[RN vX]** 的结论只来自该版本 release notes，**没有源码可核对**。

---

## 1. 审批与权限（#22）

### 它怎么做
- **四档权限，按会话设**：`auto`（默认）、`operate`（全放行）、`ask`（先问）、`read_only`（`core/session-permission-mode.ts`）。
- **什么要审批**：读类工具（read/grep/ls/web_search 等）直接放行；`ask` 档下有副作用的和不认识的工具都要问。工具可对单次调用声明 `kind: read / routine / review` + `capability` + `target`，由宿主校验格式（`lib/permission/tool-invocation-permission.ts`）。
- **auto 档不打扰人，交给模型审**：工作区内常规操作放行；越界的先给小模型审，非低风险再给大模型（`lib/approval-gateway.ts`）。0.450.0 里审核结果是「要问用户」时**直接不执行**，把错误返给模型（`resolveSessionApprovalPolicy` 返回 `deny_on_prompt`）。后来改成转给用户决定 [RN v1.5.48-beta]。
- **无人值守**（定时任务等）不等人审批（`deny_on_prompt`；[RN v1.0.16-beta]）。
- **怎么暂停**：工具的 `execute()` 里 await 一个 Promise，发事件让前端画审批卡，用户 `POST /api/confirm/:id` 后 resolve（`lib/confirm-store.ts`、`lib/tools/session-permission-wrapper.ts`、`server/routes/confirm.ts`）。回应接口会再做一次身份授权检查。
- **超时**：5 分钟，结果记为 `timeout`，与 `rejected`、`aborted` 分开（`lib/confirm-store.ts`；[RN v1.0.0-beta]「超时不等同于用户拒绝」）。
- **崩溃/重启恢复**：**没有**。待审批项只在内存 `Map` 里，进程一退就没了。后台任务表会落盘，重启后活动任务标成 `recovering`（`lib/task-registry.ts` `_loadPersisted`），插件任务要插件自己重新接手。1.x 对远端失联任务标「状态未知」[RN v1.1.111-beta]。1.x 是否持久化审批：没找到。
- **批准后复核**：等人期间如果会话绑定或调用目标变了，拒绝执行、要求重审（`executeWithInvocationRevalidation`）。参数在送审前做深拷贝快照。
- **粒度**：单次同意/拒绝；「本对话不再询问」（整个会话切到 `operate`，很宽）；MCP 工具另有「本会话此工具不再问」和「始终允许」，被标记为破坏性的工具不给「始终允许」（`desktop/src/react/components/input/SessionConfirmationPrompt.tsx`）。会话级授权键是精确的 capability 字符串，只存内存（`core/session-coordinator.ts` `getAllowedInvocationCapabilities`）。
- **子代理**：固定黑名单（不能再派子代理、写记忆、发消息、改设置），权限不超过父会话（`SUBAGENT_BLOCKED_TOOLS`）。子代理审批上浮到父会话、卡上写明是谁在请求；停子代理时一并作废它的审批 [RN v1.1.111-beta]。
- **另一道墙**：路径守卫 + 系统沙盒（Seatbelt / Bubblewrap / Windows restricted token）（`lib/sandbox/`）。

### 对 Clio 的启发
- 它缺的正是 #22 要做的：**审批请求应先落库再暂停**（任务状态 `waiting_approval`，存工具名、参数快照、请求者、节点、过期时间），重启后从库里重建审批卡。Go 里不要只挂一个 channel。
- 终态分四种：同意 / 拒绝 / 超时 / 作废（停止导致），各自给模型不同的回话。
- 批准后、执行前复核参数和目标节点；一个审批只能消费一次。
- 「记住这次选择」只做到「本会话 + 精确能力」，不做「本对话全放行」。破坏性操作永远单次。
- 手机审批场景下 5 分钟太短，超时应可配，且超时后任务应可重新发起审批。
- 「模型审模型」不要进 MVP。

## 2. 插话、排队、停止（#23）

### 它怎么做
- **发送键三态**：空闲=发送；忙且输入框有字=插话；忙且没字=停止（`desktop/src/react/components/input/SendButton.tsx`）。
- **插话**：WebSocket 发 `interject`，服务端调 Pi SDK 的 `session.steer()`，注入当前这一轮（`server/routes/chat.ts`、`core/desktop-session-submit.ts` `submitDesktopSessionInterjection`）。如果此刻已经停了，自动降级成普通新消息。具体注入时机在 Pi SDK 内部，未核实。
- **普通消息在忙时**：直接报「还在回复」（`chat.ts` 的 `!interject && isSessionStreaming` 分支）。后台结果走 `followUp`（等当前轮结束再处理，`core/session-coordinator.ts` `deliverCustomMessage`）。1.x 有明确的消息排队，中止会话时清掉队列 [RN v1.0.0-beta]；实现没找到。
- **插话不算授权**：追加说明不能替代本来要确认的操作 [RN v1.0.0-beta]。
- **停止**：请求带 `streamId`，和当前轮对不上就回 `abort_result: rejected / stale_stream`，防止迟到的停止杀掉下一轮；结果分 `accepted` / `already_stopped`（`server/routes/chat.ts`）。
- **停止要清理一串东西**：工具执行、后台任务、子代理、待投递结果、待审批、终端、浏览器，每项单独 try（`session-coordinator.ts` `_cleanupAbortedSessionSidecars`）。
- **停止后状态**：补发 `turn_end {aborted:true, reason}` 和 `session_status {isStreaming:false, aborted:true}`（`_forceReleaseStreamingSession`）。子代理记录状态为 `pending/resolved/failed/aborted`（`lib/subagent-run-store.ts`）。
- **自动停止**：20 分钟没有任何流事件判定卡死；所有客户端断开 5 分钟后中止全部会话（`chat.ts` `DEFAULT_TURN_STALL_ABORT_MS`、`DEFAULT_DISCONNECT_ABORT_GRACE_MS`）。
- **中止后历史会坏**：中止的轮次留下配不上对的 tool 结果，下次请求被模型接口 400。它写了两层修复（`core/session-health.ts` `repairOrphanToolResultEntries`、`core/provider-compat/tool-pairing.ts`）。
- 1.x：停止中不提前显示「已结束」，区分运行中/停止中/状态未知/等审批 [RN v1.1.111-beta]。

### 对 Clio 的启发
- 三态按钮直接抄思路。
- 每轮给一个 run ID，停止和插话都带上它。
- 状态机至少要有：运行中、等审批、停止中、已停止（带原因）、完成、失败、未知（节点失联）。
- 停止时**给每个没返回的工具调用补一条「已中止」结果**再落库，从源头保证历史合法。
- **不要照抄「客户端全断开就中止」**：Clio 的卖点是节点上干活、手机随时离线，任务应与连接无关。

## 3. 助手的定义（#27）

### 它怎么做
- **一个助手 = 一个文件夹**（`core/agent.ts` 构造函数、`core/agent-manager.ts` 创建流程）：
  - `config.yaml`：名字、基础性格模板 `yuan`、各角色模型、记忆参数、启用的 skills、书桌/巡检开关（样例 `lib/config.example.yaml`）
  - `identity.md`、`AGENTS.md`（人设）、`AGENTS.public.md`（对外版人设，给外部聊天平台用）
  - `memory/`：`facts.db`（SQLite）+ `memory.md` / `today.md` / `week.md` / `longterm.md` / `facts.md` / `summaries/`
  - `pinned.md`、`sessions/`（JSONL）、`desk/`（书桌：文件和便签）、`avatars/`
- **人设模板惰性落盘**：没改过就按语言读内置模板，用户编辑保存后才写文件；回落顺序全仓只有一份实现（`core/persona-source.ts`）。
- **用户名只存全局**，不抄进每个助手配置，避免改名后不一致。
- **专精**：靠人设文本 + 每助手启用的 skills/工具；独立的「专长」字段没找到。
- **记忆**：按重要度分数随时间高斯衰减，被提起会续命（`config.example.yaml` 注释）；子代理只读不写长期记忆。1.6.1 重做成分层记忆 [RN v1.6.1-beta]。
- **导出**：角色卡 zip，白名单带人设、头像、可选记忆和 skills（`lib/character-cards/service.ts`、README）。

### 对 Clio 的启发
- 目录结构清楚、好备份，适合 #27：`assistants/<id>/{assistant.yaml, persona.md, memory/, files/}`。会话和任务状态进 SQLite，人设和记忆用纯文本。
- 稳定 ID 与路径分开。它前期拿会话文件路径当身份，后来到处是 `sessionId` / `sessionPath` 兼容代码（`session-permission-wrapper.ts` `captureSessionBinding`）。
- 导出用白名单，默认不带记忆和密钥。
- 首版记忆只做「置顶 + 一个记忆文件」，衰减和编译后置。

## 4. 模型服务配置（#46）

### 它怎么做
- **内置约 40 个 provider**，每个一个小声明文件：id、显示名、认证方式、默认 base URL、协议类型（`lib/providers/*.ts`，例如 `ollama.ts` 只有 5 个字段）。含 OpenAI、Anthropic、Gemini、DeepSeek、通义、智谱、Kimi、火山、硅基流动、OpenRouter、Ollama 等。
- **能自填兼容地址**：引导页「自定义」填名字、URL，协议选 OpenAI Compatible 或 Anthropic Messages（`desktop/src/react/onboarding/steps/ProviderStep.tsx`），带连接测试。
- **认证**：API key、无认证（Ollama）、OAuth（OpenAI Codex、xAI）。README 说因封号风险不做 Anthropic OAuth。
- **密钥存哪**：`~/.hanako/` 下明文（`provider-catalog.json`，`core/provider-catalog.ts`；OAuth 在 `auth.json`）。文件仅属主可读写，启动时检查修复；**Windows 上完全不做权限处理**；官方明说没用系统钥匙串（`SECURITY.md`「Local credential storage」）。1.6.60 的说明提到钥匙串主密钥和密封凭据，说明后来加了加密 [RN v1.6.60-beta]。
- **默认哪家**：不预设（`config.example.yaml` 里 `provider: ""`），首启引导让用户选；新助手继承当前助手的对话模型。
- **模型分角色**：对话 / 小工具 / 大工具（记忆编译）/ 视觉（README「首次运行」、`core/execution-router.ts`）。
- **各家怪癖隔离**：`core/provider-compat/<家>.ts`，在发请求前改 payload。
- 1.x 默认模型可分对话、设备、工作室三层设置 [RN v1.6.8-beta]。

### 对 Clio 的启发
- provider 做成数据表（Go struct 或内嵌 JSON）：`id, name, auth, baseURL, protocol`，协议只实现 OpenAI 兼容和 Anthropic 两种。
- 配置页必须有「测试连接」；改了 base URL 要立即生效（它修过检测仍用旧地址的 bug [RN v1.1.111-beta]）。
- 密钥从第一天进钥匙串（Windows 凭据管理器 / macOS Keychain），配置文件只存引用。
- 兼容层按家分文件，别把 if 散在主流程。

## 5. 插件或扩展机制（#26）

### 它怎么做
- **约定目录**：插件是一个文件夹，`tools/`、`skills/`、`commands/`、`agents/`、`routes/`、`providers/`、`extensions/`、页面和组件；一个 `tools/hello.js` 就是最小插件（`PLUGINS.md`「快速开始」「目录结构」）。
- **两级信任**：`restricted`（默认：工具、技能、命令）和 `full-access`（路由、provider、生命周期、拦截事件；要用户开总开关）。**但文档明说 restricted 代码也在主进程跑、有完整 Node 权限，不是沙盒**（`PLUGINS.md`「权限模型」）。
- **能力声明**：敏感系统能力要 manifest 声明 + 用户授权，错误信息写明缺哪个（`PLUGINS.md`「Routes」）。
- **市场**：一个 GitHub 仓库里的 `marketplace.json`，下载 zip 校验 sha256，更新前备份、失败回滚，默认阻止降级（`PLUGINS.md`「官方插件市场」）。
- 单个插件或单个工具文件出错不拖垮别的（「错误隔离」）。
- 另外兼容通用 SKILLS（Markdown 知识包），支持 MCP（`core/mcp/`）。

### 对 Clio 的启发
- #26 首版只做 **SKILL.md + MCP**：MCP 天然是独立进程，不用自己发明插件 ABI，Go 也不适合动态加载代码。
- 插件工具默认走审批；插件自报的「只读」不能直接信。
- 别做「看起来分级、实际不隔离」的权限开关。

## 6. 多设备、远端执行、同步

### 它怎么做（公开代码 0.450.0）
- **server-first**：一个 Server 持有全部数据，桌面、手机 PWA、CLI、外部聊天（Telegram/飞书/QQ/微信）都是客户端（README）。不做数据同步。
- **设备配对**：配对会话 10 分钟有效，需在已登录端批准后签发设备凭据（`core/device-registry.ts`、`server/routes/devices.ts`），有审计日志。
- **远端写入租约**：非本机主人写文件时签发 5 分钟、一次性的 lease，写前快照（`core/execution-lease-service.ts`，用在 `server/routes/mobile-workbench.ts`）。
- **节点概念**只看到类型定义（角色 authority / execution_node 等，`core/remote-execution-boundary.ts`）。
- **断线续看**：每轮一个 `streamId`，事件带递增 `seq`，环形缓冲 5000 条 / 8 MB，重连带 `sinceSeq` 补发，超限返回 reset/truncated（`server/session-stream-store.ts`）。

### 1.x（只有 release notes）
- 删掉了手机 PWA 和网页登录，公开版不带手机客户端 [RN v1.6.1-beta]。
- 局域网配对：10 分钟配对码 + 加入密码 + 两端核对 6 位数字；支持同网发现和 Tailscale [RN v1.6.1-beta]；中继默认端到端加密 [RN v1.6.31]。
- 跨节点执行工具、跨节点开会话和叫停、断连错误写明是哪个节点 [RN v1.0.11-beta、v1.6.1-beta、v1.6.50-beta]。
- 一处确认或拒绝审批，其他打开的页面自动收起 [RN v1.6.1-beta]。

### 对 Clio 的启发
- `streamId + seq + sinceSeq` 续传很适合手机弱网，直接采用。
- 单一权威端 + 瘦客户端，先别做多主同步。
- 配对用「短时码 + 两端核对数字 + 可撤销设备列表」。
- 节点失联时任务标「未知」，不要猜成功或失败。

## 7. 界面细节

### 会话页与工作中状态
- 三态发送键（见第 2 节）。
- 连续 3 条以上思考/工具过程消息折叠成一块，带工具数、思考数、失败数（`desktop/src/react/components/chat/process-fold.ts`）。
- 会话列表直接显示待审批标记，macOS 程序坞角标计数；父会话汇总子任务状态 [RN v1.1.111-beta]。
- 自动重试时在输入框上方显示等待和已排队消息 [RN v1.6.7]；连按回车不重复发送（客户端带 `clientMessageId`）。

### 审批卡
- 放在**输入框位置**（`surface: "input"`），不会被对话滚走。
- 结构：一句标题 + 工具名和关键参数摘要（只取 command/path/url 等，截 160 字）+ 悬停看完整参数；拒绝按钮 + 「同意 ▾」分裂按钮，更宽的授权藏在下拉里；破坏性工具用危险样式（`SessionConfirmationPrompt.tsx`、`session-permission-wrapper.ts` `summarizeParams`）。
- 手机没有悬停，Clio 要改成点开展开全部参数，且长命令不能只给截断版就让人批。

### 卡片与画布
- 助手调 `show_card` 提交 HTML/SVG 片段，在 iframe 里渲染，注入当前主题 CSS 变量，高度自适应、上限 900px（`lib/tools/show-card-tool.ts`、`server/cards/card-document.ts`、`InteractiveCard.tsx`）。
- 先让助手调 `hana_card_guide` 读设计规范再画卡，风格才统一。
- **卡片画布**（拖拽排布、从聊天取卡到工作台、状态跨视图保留）：只见于 release notes [RN v1.0.0-beta、v1.6.13、v1.6.16-beta]，公开源码里没找到。性能上要限制活着的卡片数、闲置休眠、用截图占位 [RN v1.6.60-beta]。

---

## 值得改编的文件（Apache-2.0：保留版权和许可声明、标注改动、README 致谢）
| 文件 | 可改编什么 |
|---|---|
| `lib/confirm-store.ts` | 审批的创建/回应/超时/按会话作废接口（Go 版要加持久化） |
| `core/session-permission-mode.ts` | 权限档位与判定表；拒绝信息里写明哪层拦的、怎么解开 |
| `server/session-stream-store.ts` | 流事件序号与续传 |
| `core/session-health.ts`、`core/provider-compat/tool-pairing.ts` | 修复中止后不成对的工具调用历史 |
| `lib/providers/*.ts` | 各家默认地址和协议清单 |

GPL-3.0 项目可以纳入 Apache-2.0 代码。

## 最值得 Clio 学的 5 点
1. **审批四种终态分开**（同意/拒绝/超时/作废），批准后执行前再复核目标和参数。
2. **插话和停止都绑定当前轮 ID**，迟到的停止不会误杀下一轮；停止时把待审批、子任务、终端一并收掉。
3. **三态发送键 + 审批卡固定在输入框处 + 会话列表待审批角标**，手机上同样好用。
4. **`streamId + seq` 断线续传**，客户端随时掉线再接上。
5. **助手就是一个文件夹**，人设和记忆是纯文本，好备份、好导出（导出走白名单）。

## 要避开的坑
1. **审批只存内存**：重启即丢，5 分钟超时。#22 必须先落库。
2. **客户端全断开 5 分钟就中止任务**：和「节点上自己干活」相反。
3. **中止/出错后工具调用历史不成对**，下一轮被接口 400；写入时就要补齐。
4. **密钥明文落盘**，Windows 上连权限都不设。
5. **插件的 restricted 不是沙盒**，容易给用户假的安全感。
6. 「本对话不再询问」直接把会话放到全权限，一键放得太宽。
7. 审批卡处理完后，除「同意」外一律显示「已拒绝」，超时和作废看起来像用户拒绝（`SessionConfirmationPrompt.tsx` 末尾的状态分支）。
8. 默认 auto 档用模型代替人审批：多花钱、结果不确定；他们自己注释里提到审核模型误拒过。
9. 拿文件路径当会话身份，后期兼容代码很重。
10. 别把它当长期可跟踪的上游：1.x 源码未公开，手机端也从公开版移除了。
