# Open Minis 调研（给 clio-go 参考）

- **仓库**：https://github.com/OpenMinis/OpenMinis （官网 https://openminis.app）
- **选它的理由**：GitHub 上同名项目里只有它是个人 AI agent（约 6600 star、900 fork），其余是硬件、课程或它的衍生小仓库。
- **许可证**：GPL-3.0（`LICENSE`、`README.md`）。**只学思路，不抄代码和素材。** 本文全是转述。
- **技术栈**：iOS 用 Swift/SwiftUI（`src/ios/`），Android 用 Kotlin/Compose（`src/android/`）；手机内跑 Alpine Linux 沙盒（iOS 用 iSH，Android 用 PRoot）；少量 Go（rclone、Tailscale、网络路由，`deps/rclone-mobile/`）。
- **最近提交**：main 分支 2026-10-26。最近发布：2026-12-03 的 Android 1.16-beta.10；稳定版 1.15（2026-10-25）。
- **活跃度**：很高，11 月到 12 月初几天一个 beta。但公开仓库是私有开发树的镜像，不收 PR（`CONTRIBUTING.md`）。1.16 beta 的新功能**源码不在 main 上**，下文引到它们时只能依据 release notes。

代码路径默认相对 `src/ios/`。读的是 iOS 实现为主，Android 只抽查。

---

## 1. 审批与权限（#22）

### 它怎么做
有**三套互相独立**的机制，没有统一的审批层：

1. **系统能力权限**（健康、日历、提醒、照片、定位、HomeKit、剪贴板）：三档——直接放行 / 每会话问一次 / 禁止。**默认是直接放行**。弹窗 30 秒没回应算拒绝；同意后本会话同一命令不再问，授权只在内存里。出处：`Agent/Offload/OffloadPermissionManager.swift`；Android `offload/OffloadPermissionManager.kt` 同样默认放行。
2. **改配置要确认**（助手用内置命令改 app 设置时）：所有写入进一个全局队列，一次只弹一个；一批改动显示成多行「旧值 → 新值」，可逐行拒绝；120 秒超时自动拒绝（原来 30 秒，用户在后台根本来不及看，才放宽并加了通知）。总开关本身不允许助手改。出处：`Shared/Config/Confirm/ConfigConfirmationGate.swift`、`PendingConfigChange.swift`、`Shared/Config/MinisConfigPermissionStore.swift`。
3. **提问卡**（`user_ask` 工具）：分「选择题」和「确认」两类。**要不要确认由模型自己决定**——工具说明要求它在不可逆、破坏性、影响他人、花钱、超出请求范围时先问。它是对话功能，不是强制门。出处：`Agent/Chat/UserAskCore.swift`、`AIChatViewModel+UserAsk.swift`。

另外 1.16-beta.9 加了「受保护文件夹里删除/覆盖文件前询问」和回收站（release `0-beta-build47`，源码未公开）。

### 暂停与恢复（只有提问卡做了持久化，这部分最值得看）
- 暂停方式：工具执行挂起等结果，整个 agent 循环停在这一步。
- **先落盘，再显示卡片/发通知**。记录里包含：问题、超时设置、发起调用的那条助手消息快照、同一批里其他工具调用的 id、用户填到一半的草稿。
- 重启后扫描记录，分几种情况：结果已写进对话 → 清掉；已回答但没交给模型 → 补写并续跑；过了墙钟截止时间 → 按超时处理；还没过期 → 重新显示卡片继续等。
- 同批里其他没跑完的工具，补一条「app 关闭了，没有执行，需要的话重跑」，保证对话历史里调用和结果成对。**不会自动重放**。
- 用户按了停止或用新消息顶掉的问题，只补结果、不续跑。
- 快照读不出来时退化成把答案当普通用户消息发给模型。记录 7 天后清除。
- 出处：`Agent/Chat/UserAskCenter.swift`（恢复流程）、Android `agent/userask/UserAskRecovery.kt`。

### 超时与粒度
- 提问卡超时默认 5 分钟，可选 1/2/5/10/30/60 分钟或无限（`UserAskSettings.swift`）。用户一点卡片或打字就重新计时。
- 超时**什么都不执行**；模型给的默认选项只作为「未经确认的建议」返回；确认类连默认值都没有。早期的「超时自动应用默认值」和「总是允许」都被删掉了（`UserAskCore.swift` 注释）。
- 卡片、通知按钮、超时三方竞争时，先到者生效。
- 没人在场的运行（定时任务、后台启动）：卡片挂着、工具立即返回「已延后」，任务继续；之后用户的回答作为下一条消息送回。子代理没有提问工具。
- 通知上点「允许」要求先解锁手机。

### 对 Clio 的启发
- 审批请求应是**持久化的一等记录**（先写库再通知），状态机只接受第一个终态，「结果已交付」单独记一个标志做到只交付一次。
- 超时 = 不执行；不要提供模型可影响的默认动作。
- 审批要在**执行点强制**，不能靠模型自觉提问，也不能靠解析命令字符串（见「坑」）。
- 「没人在场」要单独设计：Clio 对敏感操作应挂起该任务，而不是像它那样让任务继续。

## 2. 插话、排队、停止（#23）

### 它怎么做
- **干活时发消息 = 排队**。发送按钮照常可用，消息立刻出现在对话里，带虚线框和撤回按钮（`AIChatViewModel+Misc.swift`、`Views/Chat/AIChatView/Composer/ChatSendButton.swift`）。
- **插入时机**：当前这一个工具调用结束、结果落盘后，就打断剩余计划，把排队消息作为**独立的一轮**开始。不把它拼在工具结果后面——他们试过，同角色消息被合并，模型不会单独回应（`AIChatViewModel+AgentLoop.swift` 工具间隙处的注释）。
- 只有真人消息能打断；后台任务结果要等这一轮自然结束才投递；定时任务有单独规则。
- 有待答提问时用户发新消息 → 该问题记为「被忽略（被新消息取代）」。
- **停止**：停当前回复、子代理（静默取消，否则父代理会重新派发）、本会话建的定时任务；有定时任务时弹更强的确认。1.15 起可选「只停当前工具 / 全部停止」（release 1.15 notes）。默认有「确认停止」，且确认框打开期间任务自然结束了，点确认不会误停下一轮（`ChatSendButton.swift`）。
- 停止时如果队列非空，会接着处理排队消息（`AIChatViewModel+PromptQueue.swift`）。
- 换模型不等于停止：只取消正在重试旧模型的部分，新模型从下一次请求生效（`AIChatViewModel+Cancel.swift`）。
- **停止后怎么记**：已生成的内容保留并写入历史，附一条给模型看的系统提示「用户中止了，内容可能不完整」；未执行/被中断的工具补一个「已取消」结果；界面显示「已中断」横幅和继续按钮；继续时再注入「接着上次做」（`AIChatViewModel+TurnCompletion.swift`、`+ConcurrentTools.swift`、`+Send.swift`）。
- 崩溃后识别「被中断」靠看历史末尾的形状：末尾是工具结果、末尾是带工具调用的助手消息、或用户消息后没有任何回复（`AIChatViewModel+Persistence.swift`）。

### 对 Clio 的启发
- 默认语义「当前工具跑完就插进来」很合用。
- 停止必须保证每个工具调用都有配对结果，否则下次请求直接报错。
- 他们的状态靠内存标志加事后从历史推断，注释里记录了大量竞态（双击停止、重复请求、排队消息卡住）。Clio 应把**运行状态显式存库**（运行中/等审批/已停止/被中断），队列也持久化，并让单个执行者消费。他们的队列看起来只在内存里（没找到持久化代码）。

## 3. 助手的定义（#27）

### 它怎么做
- **只有一个主助手**。人设是一个 `SOUL.md`：头部字段存名字、图标、回复风格、语言，正文是性格描述；有长度上限；经 iCloud 同步，后写覆盖。固定的身份和安全说明在代码里，用户内容只是追加，并声明与用户最新消息冲突时以后者为准（`Agent/Session/SoulStore.swift`）。图标图片单独存旁边的文件。
- **专精 = 子代理**：名字、描述（主模型靠它决定派给谁）、指令、模型组、思考强度。最多 10 个，描述限 200 字、指令限 4000 字——因为名单每轮都进系统提示，用上限控制固定开销。单独存一个 JSON 文件；以前塞在模型服务配置里，两份镜像不一致导致用户数据丢失（`Providers/SubAgentDefinition.swift`、`SubAgentStore.swift`）。
- 子代理**没有各自的记忆或文件夹**（没找到）。
- **记忆是纯 Markdown 文件**：一个全局记忆（只在用户明说时写）+ 按日期的日志（助手主动写），提供写入和关键词查找两个工具；可按会话关闭；提示里要求不记密钥（`AIChatViewModel+SystemPrompt.swift`、`+MemoryTools.swift`）。
- **文件夹按用途分**：附件、工作区、大输出转存、跨会话共享、记忆、技能、用户挂载的外部目录。工作区等是每会话一份（`AIChatViewModel+Misc.swift`、系统提示）。
- 会话和消息在 SQLite（`Agent/Chat/ChatStore+Schema.swift`）。

### 对 Clio 的启发
- 人设/记忆用人能直接打开编辑的 Markdown 文件，聊天记录用 SQLite，这个划分好。
- 全局记忆与日志分开、写入门槛不同。
- 进提示词的每个字段设硬上限。
- Clio 若做多个助手各带记忆和文件夹，这里没有现成参照，要自己设计；记忆锁要在文件工具层面强制（issue #640）。

## 4. 模型服务配置（#46）

### 它怎么做
- 支持类型：OpenAI、OpenAI Responses、Anthropic、Gemini、OpenRouter、xAI、Kimi Code、GitHub Copilot、Antigravity；认证分 API key 和账号登录（OAuth）两种（`Providers/ProviderTypes.swift`、`Providers/*/OAuth/`）。
- 同一类型可建多个实例；**可自填 Base URL**，另有「是否自动补 /v1」开关（`Providers/ProviderInstance.swift`）。换 key 或地址下一轮即生效（release 1.15）。
- **密钥**：iOS 存钥匙串，且标记为可经 iCloud 钥匙串同步（`Providers/ProviderConfigStore.swift`）；Android 存加密的 SharedPreferences（`data/repository/ProviderRepository.kt`、`util/EncryptedPrefsFactory.kt`）。其余配置在数据库，不含凭据。
- **默认用哪家：没有默认服务**，自带密钥。引导流程里先同意数据外发说明，再选模型组成「默认模型组」（`Views/Providers/AddProviderView.swift`、`OnboardingModelSelectionView.swift`）。
- **模型组**：多个模型编成组，会话绑定组或单个模型；组内某个返回空回复会换下一个；429 按服务器要求等待（`Providers/ModelGroup*.swift`、release notes）。
- 余额/订阅用量显示、按服务商单独设网络路由。
- 密钥类环境变量：工具输出里出现原值会打码后才给模型（`Shared/EnvVarRedactor.swift`）。

### 对 Clio 的启发
- 「类型 + 实例 + 自填地址」三层足够；兼容地址的坑很多（上下文窗口大小、空 content、工具调用不闭合），要留适配余地（release 1.15、beta.1）。
- 工具输出进模型前做密钥打码，成本低收益大。
- 编辑配置时，回显的打码值不能当真值存回去（他们踩过，release `0-beta-build48`）。

## 5. 插件与扩展机制（#26）

### 它怎么做
没有传统「插件」，是几样东西组合：
- **技能**：一个带 `SKILL.md` 的文件夹（可含脚本和资料）。只有元信息常驻上下文，正文按需读。沿用 Anthropic 格式，别家的技能基本能直接用。元数据另存 SQLite，不改原文件；支持按网址/文件导入、助手自建、按会话开关（`README.md`、`Agent/Session/SkillStore.swift`）。描述超长会被截断，用户有抱怨（issue #606）。
- **MCP**：HTTP 和 stdio 两种，配置文件与 Claude Desktop 格式兼容，沙盒里的命令行和 app 读写同一个文件；支持 OAuth；按会话开关；进系统提示的数量限前 20（`Agent/Session/MCPStore.swift`）。OAuth 密钥进钥匙串，但自填的请求头和环境变量就存在这个配置文件里。
- **系统能力做成沙盒里的命令**（日历、健康、通知等），模型通过唯一的 shell 工具调用，工具列表很短（shell、读写改文件、浏览器、记忆、读图、子代理、提问）（`NativeOffloads/`、`AIChatViewModel+ToolDefinitions.swift`）。

### 对 Clio 的启发
- 直接兼容 SKILL.md 和 MCP，不要自造格式。
- 「能力做成命令行」省工具定义，但**权限必须在被调用的那一侧检查**。
- 按能力细分授权（每个 MCP 服务器）用户在要（issue #273）。

## 6. 多设备、远端执行、同步

### 它怎么做
- **agent 完全跑在手机上**：iOS 上用用户态模拟的 Linux，Android 上用 PRoot。官方说明不运营服务器（`README.md`、`AddProviderView.swift` 的说明页）。
- **后台存活是大难题**：iOS 默认只有约 30 秒后台时间，靠可选的保活手段和实时活动延长（`Agent/Background/`）；Android 用前台服务（`service/AgentForegroundService.kt`），出过耗电和崩溃问题（release beta.10、issue #575）。定时任务在 iOS 上只能尽力而为，要保证触发得靠系统「快捷指令」（系统提示原意）。
- **远端执行节点：没找到。** 可以通过 shell + Tailscale/代理连别的机器（release 1.15、`src/shared/network/README.md`），局域网发现有一个 Bonjour 命令（`src/shared/cli/bonjour.md`），但都不是「配对节点」模型。
- **同步**：iCloud（CloudKit），按记录同步，有脏队列、删除墓碑、按类别开关；其他设备的会话存在单独的 remote_* 表里（`Agent/Sync/V2/`、`ChatStore+Schema.swift`）。局域网传输只有空壳（`LANTransport.swift`）。网络设置明确**每台设备独立、不同步**。Android 与 iOS 之间靠备份包迁移。
- 一对话最多 3 个子代理、最多 6 个对话并行（release 1.15）。

### 对 Clio 的启发
- Clio「节点干活、手机遥控」正好避开手机后台限制，是优势，不必学它在手机上跑沙盒。
- 手机端需要的是可靠推送 + 通知上直接审批 + 重连后拉状态。
- 同步要区分「该同步的」和「设备本地的」（网络、授权）。授权记录不应跨设备自动生效。

## 7. 界面细节

### 会话页与工作中状态
- 每个工具调用带一个模型写的 5–10 字短标题显示给用户（shell 工具的必填参数，`AIChatViewModel+ToolDefinitions.swift`）。
- 连续的已完成工具折叠成「运行了 N 个工具」；正在跑的、等确认的保持展开（`Agent/MessageList/ToolFoldPlanner.swift`）。
- 发送键按状态变形：发送 / 排队 / 停止 / 转写中，长按出更多选项（`ChatSendButton.swift`）。
- 首页：组内有会话在跑时头像边缘有动画，未读红点；子代理有卡片可「引导」或「停止」（release 1.15）。
- 向上翻看时，回复继续增长也不抢走阅读位置（release 1.15 fixes）。
- 系统层面有灵动岛/实时活动、通知、桌面小组件。

### 审批卡（`Views/Chat/UserAskCardView.swift`、`OffloadPermissionDialog.swift`）
- 卡片内嵌在对话流里；颜色表达风险（蓝=提问，橙/红=确认），风险等级**只改颜色、不改按钮和行为**。
- 待处理时：类型、进度（多题向导，可后退）、倒计时、可滚动正文（约半屏）、固定在底部的按钮。处理完收成一行摘要，可展开。
- 确认类要写明「具体动作」和「会丢什么、能否撤销」。
- 选项题总带「其他」「备注」「你决定」。自由输入弹单独面板，草稿持久化。
- 别的会话有待答问题时：顶部横幅（点开、长按直接答、滑走）、会话列表标记、跳转按钮（release beta.1）。后台时发通知，单选和确认可在通知上直接答。
- 权限弹窗把命令参数拆成键值行；长参数曾把按钮挤出屏幕，所以按钮固定、内容滚动。

### 对 Clio 的启发
照这个结构做审批卡：动作原文 + 影响 + 固定按钮 + 处理后折叠留痕；全局有「待审批 N」入口。

---

## 最值得 Clio 学的 5 点
1. **等审批的任务可跨重启恢复**：先落盘再展示；存发起消息快照和同批工具 id；未执行的补「未执行」结果；只交付一次。（`UserAskCenter.swift`、`UserAskRecovery.kt`）
2. **超时什么都不做，app 从不替用户决定**；按墙钟算截止时间，进程休眠后醒来立即结算。（`UserAskCore.swift`）
3. **排队消息在当前工具结束处插入，作为独立一轮**，界面上可见、可撤回。（`AIChatViewModel+AgentLoop.swift`）
4. **停止后历史保持完整**：保留部分输出、给模型留中止说明、工具调用全部配对、提供「继续」。（`+TurnCompletion.swift`）
5. **兼容现成生态**：SKILL.md 按需加载 + MCP 通用配置格式；人设和记忆是可直接编辑的 Markdown。（`SkillStore.swift`、`MCPStore.swift`、`SoulStore.swift`）

## 要避开的坑
1. **靠解析命令字符串做权限检查**：用绝对路径调用就绕过了全部权限（issue #242）；修复后注释承认 `sh -c`、脚本间接调用仍可能绕过。→ 在实际执行能力的地方检查。
2. **默认放行**：隐私能力默认不问；Android 上显示的权限档位低于实际权力（Shizuku/root），用户要求加审批门（issue #389）。→ 敏感操作默认要审批。
3. **锁只锁了一条路**：设置里锁了记忆、关了改配置工具，助手用普通文件写入照样能改（issue #640，未关闭）。
4. **多套审批机制各自为政**：超时分别是 30 秒、120 秒、5 分钟；只有一套能跨重启，权限弹窗和配置确认只在内存。→ Clio 做一个统一审批表。
5. **授权状态难懂且卡死**：一次拒绝在该会话永久压过授权，界面看不出来（issue #540）。→ 授权/拒绝记录要可查看、可撤销。
6. **短超时 + 后台**：30 秒超时导致用户还没看到就被拒。
7. **状态靠内存标志拼凑**：停止/排队/重试竞态很多，崩溃状态要从历史反推。
8. **系统提示每轮变化**（时间、记忆日志）破坏提示缓存，成本差很多（issue #357）。
9. **同一份数据两处镜像且字段不全**会静默丢数据（子代理名单事故）。

## 没找到 / 未核实
- 远端节点配对与授权机制：没找到。
- 子代理独立记忆/文件夹：没找到。
- 排队消息、系统能力授权的持久化：没找到。
- 1.16 beta 的删除确认与回收站实现：源码未公开。
- 以上均为静态阅读，没有编译运行。
