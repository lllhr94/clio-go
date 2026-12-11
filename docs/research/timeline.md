# 个人 AI 客户端的时间线与时间感知调研

> 一句话结论：主流做法是**系统提示保持静态（不放精确到分秒的时钟）以保住 Prompt Cache，给每条用户消息加固定不变的绝对时间前缀（最新一条的时间即「现在」），长间隔在前缀里顺带说明，底层统一存 UTC 毫秒，界面用约 50 行纯 Go 日历分档函数**。

---

## 1. 主流项目如何让模型知道「现在」

| 项目 | 放置位置 | 包含字段（时区 / 星期） | 更新策略 | 出处 |
|---|---|---|---|---|
| **Open WebUI** | 提示模板变量（用户可放在系统或用户提示） | 可选日期、时间（含秒）、星期、时区 | 每轮按浏览器（或服务本地）时钟替换 | [`src/lib/utils/index.ts#L1289-L1301`](https://github.com/open-webui/open-webui/blob/main/src/lib/utils/index.ts#L1289-L1301)、[`task.py#L94-L105`](https://github.com/open-webui/open-webui/blob/main/backend/open_webui/utils/task.py#L94-L105) |
| **LibreChat** | 开启 `stableContext` 时系统提示锚定会话创建日；跨天附在用户消息头 | 日期、星期、时区偏移（可选整条时间戳） | 首轮固定，跨天时在新用户消息前插变更通知 | [`promptCache.ts#L11-L27`](https://github.com/danny-avila/LibreChat/blob/main/packages/api/src/agents/promptCache.ts#L11-L27)、[`contextUpdates.ts#L266-L340`](https://github.com/danny-avila/LibreChat/blob/main/packages/api/src/agents/contextUpdates.ts#L266-L340) |
| **LobeChat** | 常规 `SystemDateProvider` 放系统提示（仅日期）；动态时间规则要求放最后一条 user 尾 | 仅 `YYYY-MM-DD` + IANA 时区；尾注用 ISO 时间 | 日期按天；尾注 `<current_time>` 每轮在末尾刷新 | [`SystemDateProvider.ts#L21-L47`](https://github.com/lobehub/lobe-chat/blob/main/packages/context-engine/src/providers/SystemDateProvider.ts#L21-L47)、[`good-tail-injection.ts#L5-L20`](https://github.com/lobehub/lobe-chat/blob/main/packages/alint/fixtures/no-volatile-prompt-prefix/good-tail-injection.ts#L5-L20) |
| **Cline / Roo Code** | Cline SDK 系统提示用 `{{CURRENT_DATE}}`；Roo Code 将 `<environment_details>` 附在最后一条 user 消息 | Roo Code 含 ISO UTC + IANA 时区 + UTC 偏移，无星期 | Roo Code 每轮移除旧 `<environment_details>` 并在末尾重写 | [`cline.ts#L203`](https://github.com/cline/cline/blob/main/sdk/packages/shared/src/prompt/cline.ts#L203)；[`getEnvironmentDetails.ts#L179-L188`](https://github.com/RooCodeInc/Roo-Code/blob/main/src/core/environment/getEnvironmentDetails.ts#L179-L188)、[`Task.ts#L2387-L2408`](https://github.com/RooCodeInc/Roo-Code/blob/main/src/core/task/Task.ts#L2387-L2408) |
| **Continue** | 没找到内建当前日期/时间注入 | — | 默认系统提示与内置 Provider 均未包含时间 | [`defaultSystemMessages.ts`](https://github.com/continuedev/continue/blob/main/core/llm/defaultSystemMessages.ts)、[`OSContextProvider.ts`](https://github.com/continuedev/continue/blob/main/core/context/providers/OSContextProvider.ts) |
| **OpenAI Codex CLI** | ① `environment_context` diff 消息放日期；② `current_time_reminder` + `clock.curr_time` 工具 | ① 日期 + 时区；② UTC 到秒，无星期 | ① 仅变化时发射；② 按间隔触发或调工具查 | [`environment.rs#L353-L386`](https://github.com/openai/codex/blob/main/codex-rs/core/src/context/world_state/environment.rs#L353-L386)、[`current_time_reminder.rs#L11-L51`](https://github.com/openai/codex/blob/main/codex-rs/core/src/context/current_time_reminder.rs#L11-L51) |
| **Aider** | 系统提示平台信息段 | 仅本地日期 `YYYY-MM-DD`，无时分秒、星期与时区名 | 每次构建系统提示时读取本地日期 | [`base_coder.py#L1143-L1144`](https://github.com/Aider-AI/aider/blob/main/aider/coders/base_coder.py#L1143-L1144) |
| **Goose** | 系统提示上下文 `current_date_time` | UTC 到整点 + 偏移（`%Y-%m-%d %H:00 %:z`），无星期 | `PromptManager` 初始化时截断到**整点**以保缓存 | [`prompt_manager.rs#L194-L196`](https://github.com/aaif-goose/goose/blob/main/crates/goose/src/agents/prompt_manager.rs#L194-L196) |
| **Letta (MemGPT)** | 打包每条 user / tool 消息时在 JSON 中写 `"time"`；快速系统模式仅放日期 | 含本地时分秒、时区缩写及偏移（`%Z%z`） | 用户/工具消息产生时固定写入，不改旧消息 | [`system.py#L126-L168`](https://github.com/letta-ai/letta/blob/archive/letta/system.py#L126-L168)、[`datetime_helpers.py#L21-L43`](https://github.com/letta-ai/letta/blob/archive/letta/helpers/datetime_helpers.py#L21-L43) |
| **earendil-works/pi & sky-valley/pi** | 系统提示**不注入时间**；消息结构带 `Timestamp` 字段但发往模型 API 时不传 | — | 依靠完全静态的前缀与工具按需查询 | [`system-prompt.ts#L169-L213`](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/src/core/system-prompt.ts#L169-L213)；`sky-valley/pi` `ai/providers/*.go` |
| **HanaAgent** | 系统 `<environment_context>` 与 reminder 均不带时间，提供 `current_status(time)` 工具 | 工具返回 ISO、IANA 时区、本地时间、UTC 偏移 | 仅模型主动调用工具时查询（源码截至 `9a6cabf`） | [`session-reminders.ts#L390`](https://github.com/liliMozi/openhanako/blob/9a6cabf/core/session-reminders.ts#L390)、[`current-status-tool.ts#L312-L342`](https://github.com/liliMozi/openhanako/blob/9a6cabf/lib/tools/current-status-tool.ts#L312-L342) |
| **OpenClaw**（Pi 生态参考） | 系统上下文仅日期+时区，精确时间引导调 `session_status`；消息信封附时间与间隔 | IANA 时区 + 日期；信封带 `YYYY-MM-DD HH:mm` | 固定在每条入站消息到达时生成 | [`date-time.ts#L80-L97`](https://github.com/openclaw/openclaw/blob/main/src/agents/date-time.ts#L80-L97)、[`envelope.ts#L113-L149`](https://github.com/openclaw/openclaw/blob/main/src/auto-reply/envelope.ts#L113-L149) |

---

## 2. 历史消息时间戳与 Prompt Cache 影响

- **核心矛盾**：Anthropic、OpenAI 与 Gemini 均做**前缀缓存**。`clio-go` 依赖的 `sky-valley/pi` 会在 Anthropic 请求的 `system` 块与最后一条 `user` 块自动加 `cache_control: ephemeral`（`ai/providers/anthropic.go#L1756-L1770, L2195-L2214`）。只要 `system` 文本每分钟变化（如放 `18:52`），**整个系统提示 + 工具定义 + 全部历史对话每分钟都会缓存失效**。Goose（按小时截断）、LibreChat（`stableContext`）、Letta（`get_local_time_fast`）、LobeChat（`no-volatile-prompt-prefix` lint 规则）都在显式规避这个问题。
- **历史消息标时间与长间隔提示的做法**：
  - **Letta**：每条用户消息和工具结果序列化时带固化时间戳。
  - **OpenClaw**：每条入站消息带 `[channel +elapsed YYYY-MM-DD HH:mm]` 头部，直接给出与上一条的间隔（`envelope.ts#L117-L147`）。
  - **LibreChat**：平时不重复标，仅在**日期跨天**时于该条用户消息前插入 `<context_update>Current date changed to: ...</context_update>`；若开启 `promptMessageTimestamps` 则每条用户消息前加固定格式的 `Message sent: ...`（`contextUpdates.ts#L300-L340`）。
- **Token 与缓存代价**：
  - **绝对时间前缀**（如 `[2026-12-08 周二 14:20]`）：仅 ~8–12 tokens/条；因为由已落盘时间戳确定性渲染，历史消息字节在后续轮次中**完全不变**，**零缓存破坏**（仅当用户切换时区重渲染时失效一次）。
  - **绝对禁止在历史里写动态相对时间**（如「3 天前」）：每轮重算会让前缀不断变动，彻底打穿历史缓存。

---

## 3. 消息时间戳存储方式

- **本地 SQLite / 文件**：主流选 **UTC Unix 毫秒整型（`INTEGER`）** 或 **UTC ISO-8601 字符串**，**不在库里存本地时间**，由展示/提示层按请求带的 IANA 时区（如 `Asia/Shanghai`）转换。
  - **Open WebUI**（`chat_messages.py#L41-L50, L204`）与 **Goose**（`session_manager.rs#L41, L864-L876`）存整型 epoch；两者都因为历史原因在查询时被迫写了 `> 10_000_000_000` 的秒/毫秒兼容判断。**从第一天就统一用 UTC 毫秒并命名明确（如 `started_at_ms`、`created_at_ms`）可避免此坑。**
  - **earendil-works/pi** JSONL 落盘 ISO-8601 UTC 字符串（`session-manager.ts#L1082`），运行时 `AgentMessage.Timestamp` 为 Unix 毫秒；**LobeChat** PostgreSQL 用 `timestamptz`（`_helpers.ts#L3-L12`）。

---

## 4. Go 界面相对时间库评估

| 候选 | 许可证 | 中文支持 | 维护 / 依赖 | 能否满足 #61 与 PR #55 口径 |
|---|---|---|---|---|
| `dustin/go-humanize` | MIT | 仅内置英文（`times.go#L48-L66`）；`CustomRelTime` 可传中文模板 | 4.9k star，2026-12 仍更新；已存在于 `go.mod` 间接依赖，无 CGO | **不能**。只支持 `Duration` 差值，做不出「今天 09:18 / 昨天 / 本周周四 / 上周 / 上个月 / 2025年3月」日历分档 |
| `simonhege/timeago`（`xeonx/timeago`） | MIT | 内置 `Chinese`（`timeago.go#L112-L131`，`%d 分钟前` 等，超 73h 用日期） | 76 star，2023-05 后停更 | **不能**。同样只按 `Duration` 切分，无法表达自然日/自然周/自然月边界 |
| `dromara/carbon/v2` | MIT | `lang/zh-CN.json` 支持中文 `DiffForHumans` | 5.2k star，活跃；引入整套大库及测试依赖 | **不能**。`DiffForHumans` 仍是 `1 天前 / 1 周前` 差值模式，且引入过多冗余代码 |
| **自写纯 Go 函数** | — | 完全贴合 Clio 中文口径 | 零新增依赖、~50 行纯标准库 `time`（可编入 iOS） | **完全匹配**，且客户端显示与侧边栏分组可共用同一套日历边界逻辑 |

> 注：Windows、精简 Linux 容器或 iOS 环境下 `time.LoadLocation("Asia/Shanghai")` 可能因缺少系统 tzinfo 失败，建议在相关包中空白导入标准库 `import _ "time/tzdata"` 兜底（纯 Go 内嵌，无 CGO）。

---

## 5. 推荐给 Clio 的最简方案（对比 Issue #61）

Issue #61 的目标完全正确，但「把分钟级当前时间放进系统提示」和「每轮补多类文本+跨端时钟检测」偏重且会误伤缓存。对比调整如下：

### 现在做（第 1 步 MVP，最小改动、零缓存破坏）
1. **落盘只记 UTC 毫秒（保留 #61 第 1 项）**：
   - 在 SQLite 迁移 v4 为 `turns` 补 `started_at_ms INTEGER`、为 `events` 补 `created_at_ms INTEGER`（不填默认 0 的假时间，旧库迁移为 `NULL`）。
   - `internal/agent/pi/loop.go` 等适配层若向底层填 `Timestamp`，统一传记录里的毫秒数；旧数据 `NULL` 在拼历史时标为 `[时间未知]`，绝不编造。
2. **「现在几点」= 最新一条用户消息的时间前缀，不进系统提示的时钟（修正 #61 第 2 项）**：
   - **系统提示保持静态**：只放一句固定规则加用户时区（例如「每条用户消息前标注了发送时的本地时间，最新一条的时间就是现在；用户时区 Asia/Shanghai。回答涉及时间或『多久前』时必须据此计算，不知道就说不知道，不准猜测。」）。时区只在用户换时区时变，不带具体时钟，**保住 `system` + `tools` 的 Prompt Cache**。时区由请求带上 IANA 名，无效时退回节点本地时区或 UTC。
   - **不另加 `<now>` 尾注**（总指挥审查时改）：`sky-valley/pi` 把缓存断点打在**最后一条 user 消息**上（`anthropic.go` 约 L2194-L2214）。若尾注不落盘，下一轮这条消息变成历史、尾注消失，字节变了，上一轮在这里写下的历史缓存就整段作废，等于每轮都重算全部历史。最新一条用户消息自带的 `[2026-12-11 周五 18:52] ` 前缀本来就是「现在」，且以后不再变化，既够用又不破坏缓存。
   - 代价：同一回合里工具连跑很久时，模型看到的仍是回合开始的时间。第一步接受这个误差。

3. **历史用户消息前加不可变绝对时间（精简 #61 第 3 项）**：
   - 在每条**用户消息**（含最新一条）正文前拼 `[2026-12-08 周二 14:20] `（约 10 tokens/条；assistant 回复和工具调用**不加**，省 token 且已足够定位上下文时间）。
   - 若相邻两条用户消息间隔超过 1 小时，可在后者前缀顺手带上简短间隔，如 `[2026-12-11 周五 18:50 · 距上条已过 3 天] `。因为由落盘的 `started_at_ms` 决定，历史消息前缀在后续轮次中**字节级不变**。
4. **自写 Go 日历相对时间与分组函数（保留 #61 第 4 项）**：
   - 不引 `xeonx/timeago` 或 `carbon`，直接用标准库 `time` + `_ "time/tzdata"` 实现共用函数（覆盖：`刚刚 / N 分钟前 / HH:mm / 昨天 / 周X / 上周 / 上个月 / YYYY年M月`），同时输出侧边栏分组键（`today / yesterday / week / last-week / last-month / earlier`）以匹配 `sidebar.html`，并配表格测试（含跨年、跨时区、`NULL` 兜底、假时钟测试）。

### 以后做（从 #61 砍掉或延后）
- **砍掉「独立查时间工具」**：最新一条用户消息的时间前缀已给出精确到分钟的本地时间，无需让模型再多跑一次 tool call。
- **延后「节点与设备时钟差 > 2 分钟警告」（#61 第 5 项）**：协议与客户端上报先不加时钟漂移检测，等远端节点同步链路（#24/#25）成型后再按需补充。
- **延后「长间隔独立插一条系统提示」**：在用户消息前缀里合并 `· 距上条已过 X` 即可，不必额外插假消息破坏轮次结构（也不必给每条 assistant 消息贴时间）。
