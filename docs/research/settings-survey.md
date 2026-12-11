# 主流 AI 客户端与 Agent 应用设置页调研报告

> 调研范围：Claude（桌面版与移动 App）、ChatGPT（桌面版与移动 App）、Cherry Studio、LobeChat（LobeHub）、Open WebUI、HanaAgent（`liliMozi/openhanako`）、Alma（`alma.now`）、Goose（`block/goose`，二选一中选定）。
> 信息来源限定：官方文档、帮助中心或开源仓库中定义设置的文件；**未在公开一手资料中查证到的项统一标为「没查到」**，不做猜测。

---

## 1. 一句话结论

Clio 的草稿清单在**跨端节点、权限上限、单助手隔离与阅读排版**上比绝大多数竞品想得更深，但**漏掉了 Agent 跑起来后保命和日常顺手必需的几项基础控制**（界面语言、全局行为偏好/指令、最大步数与命令超时上限、工具输出压缩、桌面端托盘/自启/防休眠、自动更新、主节点同步指定）；同时，**记忆锁、纯黑开关、动效包**等 Clio 独有项建议按第一期「少而精」主线做减法或延后。

> **总指挥审查注（2026-12-11）**：纯黑开关、动效选择、「打开 App 时去哪」三项是主人已定的设计（ADR-0002、ADR-0010），保留，不按本报告第 4 节删减。Clio 默认主题是「陶土」，纸墨只是候选主题。Clio 只给主人自用，「界面语言」和「自动更新」两项的建议见各条下的审查注。

---

## 2. 总表：8 款应用的设置项对照

说明：
- `✓` = 一手文档或源码明确确认有该项；`系统级` = 依赖操作系统自带能力（如 iOS 18 面容锁）；`部分/后台` = 仅在管理员后台、配置文件或环境变量中存在；`没查到` = 一手文档/源码中未查到明确设置项。
- 列表中先列 **Clio 现有草稿清单项**，再列 **各应用有但 Clio 漏掉的项**。

### 2.1 一手来源总索引（各应用文档与源码入口）

| 应用 | 官方文档 / 帮助中心 | 源码仓库与核心设置定义路径 |
|---|---|---|
| **Claude** | [Appearance](https://support.claude.com/en/articles/9618197-customizing-your-appearance-settings)、[Capabilities](https://support.claude.com/en/collections/1037803-capabilities)、[Connectors](https://support.claude.com/en/articles/10188981-use-connectors-to-extend-claude-s-capabilities)、[Skills](https://support.claude.com/en/articles/11267499-what-are-skills)、[Memory](https://support.claude.com/en/articles/9375171-use-claude-s-chat-search-and-memory-to-build-on-previous-context)、[Privacy](https://support.claude.com/en/collections/365313-privacy-and-legal)、[Desktop](https://support.claude.com/en/articles/9487961-install-claude-desktop)、[Quick Entry](https://support.claude.com/en/articles/11417865-use-quick-entry-with-claude-desktop-on-mac)、[Local MCP](https://support.claude.com/en/articles/10839848-getting-started-with-local-mcp-servers-on-claude-desktop)、[Desktop Extensions](https://support.claude.com/en/articles/10986751-desktop-extensions) | 闭源（本地配置：`claude_desktop_config.json`） |
| **ChatGPT** | [macOS App](https://help.openai.com/en/articles/9327663-downloading-the-chatgpt-macos-app)、[Windows App](https://help.openai.com/en/articles/9474771-using-the-chatgpt-windows-app)、[iOS App](https://help.openai.com/en/collections/4554378-chatgpt#ios-app)、[Custom Instructions](https://help.openai.com/en/articles/8096356-chatgpt-custom-instructions)、[Memory](https://help.openai.com/en/articles/9036975-memory-in-chatgpt)、[Data Controls](https://help.openai.com/en/articles/7730893-data-controls-in-chatgpt)、[MFA](https://help.openai.com/en/articles/9050961-managing-multi-factor-authentication-mfa) | 闭源 |
| **Cherry Studio** | [官方文档](https://cherryai.com/docs)、[模型服务](https://cherryai.com/docs/guide/model-services)、[Agent](https://cherryai.com/docs/guide/agent)、[MCP](https://cherryai.com/docs/guide/mcp) | [settings 目录](https://github.com/CherryHQ/cherry-studio/blob/main/src/renderer/src/pages/settings)：`GeneralSettings/GeneralSettings.tsx`、`AppearanceSettings/AppearanceSettings.tsx`、`DefaultModelSettings/DefaultModelSettings.tsx`、`ProviderSettings/`、`McpSettings/McpServersList.tsx`、`WebSearchSettings/`、`DataSettings/`、`ShortcutSettings.tsx`、`ComputerUseSettings.tsx`、`DeviceConnectionsSettings/`、`SubscriptionSettings.tsx`、`src/main/services/ProxyService.ts`、`AppUpdaterService.ts`、`AutoBackupService.ts`、`AnalyticsService.ts` |
| **LobeChat (LobeHub)** | [LobeHub Docs](https://lobehub.com/docs) | [仓库](https://github.com/lobehub/lobe-chat)：`src/store/global/initialState.ts`（`SettingsTabs`）、`src/app/settings/`（`common`、`agent`、`provider`、`tts`、`sync`、`storage`、`memory`、`hotkey`、`about`）、`packages/types/src/agent/systemAgent.ts`、`packages/types/src/agent/tts.ts`、`src/features/AgentSetting/`、`src/store/user/slices/sync/`、`src/hooks/useHotkeys.ts` |
| **Open WebUI** | `docs.openwebui.com`（应用内设置路由 `/?settings=true`、`/?settings=admin:*`） | [仓库](https://github.com/open-webui/open-webui)：`SettingsModal.svelte`、`src/lib/components/chat/Settings/`（`General.svelte`、`Interface.svelte`、`Audio.svelte`、`Personalization.svelte`、`Account.svelte`、`Appearance.svelte`、`Models.svelte`、`ArchivedChats.svelte`、`About.svelte`、`Advanced/AdvancedParams.svelte`）、`src/lib/components/admin/Settings/`（`Connections.svelte`、`Models.svelte`、`WebSearch.svelte`、`Database.svelte`） |
| **HanaAgent (`openhanako`)** | 仓库文档（`README.md`、`PLUGINS.md`） | [仓库](https://github.com/liliMozi/openhanako)：`core/preferences-manager.js`、各 Agent 目录 `config.yaml`、`desktop/src/react/settings/tabs/`（`SecurityTab.tsx`、`InterfaceTab.tsx`、`MediaTab.tsx`、`ProvidersTab.tsx`、`SkillsTab.tsx`、`BridgeTab.tsx`、`GeneralTab`、`MemoryTab`、`PluginsTab`、`AgentTab`、`AboutTab`）、`packages/plugin-*`、`lib/bridge/` |
| **Alma** | [Alma Settings 参考](https://alma.now/docs/reference/settings) | 闭源 |
| **Goose** | [Goose Docs](https://block.github.io/goose/docs/)、[Providers](https://block.github.io/goose/docs/getting-started/providers)、[Env Vars](https://block.github.io/goose/docs/guides/environment-variables) | [仓库](https://github.com/block/goose)：`ui/desktop/src/components/SettingsView.tsx`、`ui/desktop/src/components/settings/`（`chat/ChatSettingsSection.tsx`、`providers/ProviderGrid.tsx`、`models/subcomponents/SwitchModelModal.tsx`、`extensions/agent-api.ts`、`extensions/bundled-extensions.json`、`mode/ModeSelectionItem.tsx`、`tool_selection_strategy/ToolSelectionStrategySection.tsx`、`PromptsSettingsSection.tsx`）；配置文件 `config.yaml`、`secrets.yaml`、`permission.yaml` |

---

### 2.2 逐项对照总表

#### A. 对比 Clio 现有草稿清单

| 分组 | 设置项 | Claude | ChatGPT | Cherry Studio | LobeChat | Open WebUI | HanaAgent | Alma | Goose | 一手来源 / 路径摘要 |
|---|---|:-:|:-:|:-:|:-:|:-:|:-:|:-:|:-:|---|
| 我的资料 | 称呼 / 昵称 | ✓ | ✓ | 没查到 | 没查到 | ✓ | ✓ | 没查到 | 没查到 | Claude `What should Claude call you`；ChatGPT `Personalization > About you > Nickname`；Open WebUI `Account.svelte`；HanaAgent 引导向导用户名 |
| 我的资料 | 头像 | 没查到 | 没查到 | 没查到 | ✓ | ✓ | 没查到 | 没查到 | 没查到 | LobeChat Profile/Agent 头像；Open WebUI `Account.svelte`（注：Claude/ChatGPT 账号级头象多随登录账号，未见单独设置项） |
| 我的资料 | 关于我 / 背景介绍 | ✓ | ✓ | 没查到 | 没查到 | ✓ | 没查到 | 没查到 | 没查到 | Claude `Personal preferences`；ChatGPT `Personalization > About you`；Open WebUI `Personalization.svelte` |
| 助手能力库 | 技能（SKILL.md / 扩展能力包） | ✓ | 没查到 | 没查到 | 没查到 | 没查到 | ✓ | ✓ | 没查到 | Claude [What are skills?](https://support.claude.com/en/articles/11267499-what-are-skills)；HanaAgent `SkillsTab.tsx` & `skills/`；Alma [Settings/Skills](https://alma.now/docs/reference/settings) |
| 助手能力库 | 连接器（MCP） | ✓ | ✓ | ✓ | ✓ | ✓ | 没查到 | ✓ | ✓ | Claude [Local MCP](https://support.claude.com/en/articles/10839848-getting-started-with-local-mcp-servers-on-claude-desktop) & [Connectors](https://support.claude.com/en/articles/10188981-use-connectors-to-extend-claude-s-capabilities)；ChatGPT `Connected Apps`；Cherry `McpSettings/McpServersList.tsx`；LobeChat MCP 支持；Open WebUI Tools/MCP；Alma `MCP Servers`；Goose `extensions/` |
| 助手能力库 | 内置工具开关 | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | Claude `Capabilities`；ChatGPT 工具/功能开关；Cherry 助手工具；LobeChat 插件/内置工具；Open WebUI Tools；HanaAgent `SkillsTab.tsx`；Alma `Chat`；Goose `bundled-extensions.json` |
| 助手能力库 | 联网搜索服务 | ✓ | ✓ | ✓ | ✓ | ✓ | 没查到 | ✓ | ✓ | Claude `Capabilities`；ChatGPT 内置；Cherry `WebSearchSettings/`；LobeChat 联网设置；Open WebUI `admin/Settings/WebSearch.svelte`；Alma `Speech & Web Search`；Goose 扩展 |
| 模型 | 模型服务（地址和密钥） | — | — | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | Claude/ChatGPT 为官方托管账号无第三方密钥；其余 6 家均有（Cherry `ProviderSettings/`、LobeChat `settings/provider`、Open WebUI `admin/Settings/Connections.svelte`、HanaAgent `ProvidersTab.tsx`、Alma `Providers`、Goose `ProviderGrid.tsx` + `secrets.yaml`） |
| 模型 | 默认模型 | — | — | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | Cherry `DefaultModelSettings.tsx`；LobeChat `settings/agent`；Open WebUI `Models.svelte`；HanaAgent `ProvidersTab.tsx`；Alma `Providers`；Goose `SwitchModelModal.tsx` & `config.yaml` |
| 模型 | 杂活模型（起标题、压缩等） | — | — | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | Cherry `DefaultModelSettings.tsx`（话题命名/翻译/快捷助手模型）；LobeChat `SystemAgent`（`topic`/`historyCompress`/`translation` 等，见 `packages/types/src/agent/systemAgent.ts`）；Open WebUI 后台 `System Model`；HanaAgent `Utility Model`；Alma `General > Tool Model`；Goose `GOOSE_LEAD_MODEL` / `GOOSE_WORKER_MODEL` |
| 模型 | 上下文压缩阈值 | 没查到 | 没查到 | 没查到 | ✓ | 部分/后台 | ✓ | 没查到 | ✓ | LobeChat `historyCompress`；Open WebUI `ENABLE_CONTEXT_COMPACTION`；HanaAgent `Infinite Context`；Goose `GOOSE_AUTO_COMPACT_THRESHOLD`（默认 0.8，见 `environment-variables.md`） |
| 安全与审批 | 审批记录 | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | 8 家均未见单独的全局「历史审批记录」设置页（多在会话消息流内展示） |
| 安全与审批 | 节点上限（每节点每工具最松档位） | — | — | — | — | — | — | — | — | 8 家均无 Clio 式「多节点+每节点工具上限」模型 |
| 安全与审批 | 「始终允许」清单（细粒度工具权限） | ✓ | 没查到 | 没查到 | 没查到 | 没查到 | ✓ | 没查到 | ✓ | Claude Cowork 权限规则（`.claude/settings.json`）；HanaAgent `SecurityTab.tsx`；Goose `permission.yaml`（Always Allow / Ask Before / Never Allow） |
| 安全与审批 | App 锁 | 系统级 | 系统级+单聊锁 | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | Claude/ChatGPT iOS 依赖 iOS 18 系统面容锁；ChatGPT 另有单会话锁定 `Locked Chats`；Cherry Studio 仅有社区需求讨论（未查到内置开关）；Open WebUI 靠账号密码/SSO 登录 |
| 文件与工作区 | 主文件夹 / 授权文件夹 / 工作区 | ✓ | 没查到 | 没查到 | 没查到 | 没查到 | ✓ | ✓ | ✓ | Claude Cowork 选定工作文件夹；HanaAgent `SecurityTab.tsx` 沙箱白名单路径 + 工作区；Alma [Settings/Workspace](https://alma.now/docs/reference/settings)；Goose 会话工作目录 |
| 记忆 | 记忆查看和删除 | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | Claude `Memory`；ChatGPT `Personalization > Memory`；Cherry `MemorySettings`；LobeChat `settings/memory`；Open WebUI `Personalization.svelte`；HanaAgent `MemoryTab` & `MEMORY.md`；Alma `Memory`；Goose `memory` 内置扩展 |
| 记忆 | 记忆锁 | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | 8 家均未查到「记忆锁」概念（多为开启/关闭记忆或关闭引用） |
| 外观与阅读 | 主题 | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | Claude `Appearance`；ChatGPT `General`（含强调色）；Cherry `AppearanceSettings.tsx`；LobeChat `settings/common`；Open WebUI `Interface.svelte` / `Appearance.svelte`；HanaAgent `InterfaceTab.tsx`；Alma `Color Scheme`；Goose `GOOSE_CLI_THEME` / 桌面外观 |
| 外观与阅读 | 颜色模式（浅/深/跟随系统） | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | 8 家均支持 Light / Dark / System |
| 外观与阅读 | 纯黑（OLED Pitch Black） | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | 8 家均以常规深色模式为主，未查到独立的「纯黑 #000000」切换开关 |
| 外观与阅读 | 字体 | ✓ | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | Claude [Appearance](https://support.claude.com/en/articles/9618197-customizing-your-appearance-settings) 提供 Default / Anthropic Sans / Serif / System / OpenDyslexic / Atkinson Hyperlegible |
| 外观与阅读 | 字号 / 界面缩放 | 没查到 | 没查到 | ✓ | ✓ | ✓ | ✓ | 没查到 | 没查到 | Cherry `AppearanceSettings`；LobeChat `settings/common`；Open WebUI `Interface.svelte` UI scale；HanaAgent `InterfaceTab.tsx` 字体缩放 |
| 外观与阅读 | 动效 | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | 8 家均未见独立「动效风格/动效包」设置（仅靠系统减弱动态效果） |
| 常规 | 打开 App 时去哪 | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | 8 家均未见此项（多默认打开新对话或恢复上次状态） |
| 常规 | 通知 | ✓ | ✓ | 没查到 | 没查到 | ✓ | ✓ | 没查到 | ✓ | Claude 桌面通知；ChatGPT `Notifications`（Responses/Tasks/Recommendations）；Open WebUI `Interface.svelte` 提示音与弹窗通知；HanaAgent `BridgeTab` 通知同步；Goose 任务完成/待确认通知 |
| 常规 | 快捷键 | ✓ | ✓ | ✓ | ✓ | 没查到 | 没查到 | ✓ | ✓ | Claude `Quick Entry`；ChatGPT `General`；Cherry `ShortcutSettings.tsx`；LobeChat `useHotkeys.ts`；Alma `Keybindings`；Goose 桌面快捷键 |
| 常规 | 发送方式（Enter / Ctrl+Enter） | 没查到 | ✓ | ✓ | ✓ | 没查到 | 没查到 | ✓ | 没查到 | ChatGPT Desktop `General`；Cherry `GeneralSettings`；LobeChat `Hotkey`；Alma `Keybindings > Send Message` |
| 节点与设备 | 节点列表和配对 | — | — | ✓(设备连接) | — | — | — | — | — | Cherry Studio 存在 `DeviceConnectionsSettings/DeviceConnectionsSettings.tsx`，其余 7 家均无独立节点配对 |
| 节点与设备 | 网络代理 | 没查到 | 没查到 | ✓ | ✓ | ✓(后台) | ✓ | ✓ | 没查到 | Cherry `src/main/services/ProxyService.ts`；LobeChat 代理设置；Open WebUI 后台连接代理；HanaAgent `GeneralTab`；Alma `Network`（HTTP/HTTPS/SOCKS5 + 测试代理） |
| 数据 | 用量统计 | ✓ | 没查到 | ✓ | 没查到 | 没查到 | 没查到 | 没查到 | ✓ | Claude `Billing` 用量限额；Cherry `AnalyticsService.ts` / Token 统计；Goose Cost / Token 统计 |
| 数据 | 存储清理 | 没查到 | ✓ | ✓ | ✓ | ✓ | 没查到 | 没查到 | 没查到 | ChatGPT 归档/删全部对话；Cherry `DataSettings` 清缓存；LobeChat `settings/storage`；Open WebUI 清本地缓存 |
| 数据 | 备份恢复 | ✓(导出) | ✓(导出) | ✓ | ✓(同步/导入导出) | ✓(Database) | ✓(检查点) | 没查到 | 没查到 | Claude/ChatGPT 数据导出；Cherry `LocalBackupSettings.tsx`、`WebDavSettings.tsx`、`S3Settings.tsx`；LobeChat `storage`；Open WebUI `admin/Settings/Database.svelte` |
| 数据 | 诊断日志 | 没查到 | 没查到 | ✓(MCP日志) | 没查到 | 没查到 | ✓(插件日志) | 没查到 | ✓(Telemetry) | Cherry MCP 日志；HanaAgent 插件运行日志；Goose `Settings > App > Privacy` 诊断遥测 |
| 第二期 | 定时任务 | 没查到 | ✓ | 没查到 | 没查到 | 没查到 | 没查到 | ✓ | 没查到 | ChatGPT `Schedules`；Alma Docs 提及 `Scheduled Tasks` |
| 第二期 | 主动问候 | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | 8 家均未见设置项 |
| 第二期 | 语音（TTS / STT） | ✓(听写) | ✓ | 没查到 | ✓ | ✓ | ✓(STT) | ✓(Whisper) | ✓(听写) | Claude Desktop 听写；ChatGPT `Speech/Voice`（含后台语音对话）；LobeChat `settings/tts`；Open WebUI `Audio.svelte`；HanaAgent `MediaTab.tsx`；Alma `Speech`（Whisper）；Goose 桌面 Dictation |
| 第二期 | 群聊 | 没查到 | ✓(共享/协作) | 没查到 | 没查到 | 没查到 | ✓ | 没查到 | 没查到 | HanaAgent 多 Agent 频道群聊（`channels/ch_xxxx.md`） |
| 第二期 | 插件市场 | ✓ | ✓ | ✓(MCP市场) | ✓ | ✓ | ✓ | ✓ | ✓ | Claude Connectors/Plugins；ChatGPT Apps/GPTs；Cherry MCP；LobeChat 插件市场；Open WebUI Community Tools；HanaAgent `PluginsTab`；Alma `MCP Marketplace`；Goose 扩展目录 |
| 关于 | 版本与致谢 / 更新 | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | 几乎全部桌面/自托管客户端均有 `About` 页（含版本与开源许可/链接） |

---

#### B. 别家有但 Clio 现有清单漏掉的项

| 漏掉的设置项 | Claude | ChatGPT | Cherry Studio | LobeChat | Open WebUI | HanaAgent | Alma | Goose | 一手来源 / 路径摘要 |
|---|---|---|---|:-:|:-:|:-:|:-:|:-:|:-:|
| **界面语言（Language / Locale）** | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | 没查到 | 没查到 | Claude `General`；ChatGPT `General`；Cherry `GeneralSettings.tsx`（`app.language`）；LobeChat `settings/common`；Open WebUI `General.svelte`；HanaAgent `InterfaceTab.tsx`（中/英/日/韩/繁中） |
| **全局指令 / 行为偏好（Custom Instructions）** | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | Claude `Personal preferences`；ChatGPT `Custom instructions` + `Personality`；Cherry `PromptSettings.tsx`；LobeChat `DEFAULT_AGENT_CONFIG`；Open WebUI `General.svelte` 全局系统提示；Alma `Prompts`；Goose `PromptsSettingsSection.tsx` |
| **最大步数限制（Max Turns）** | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | ✓(loop上限) | ✓(turn上限) | ✓ | Goose `GOOSE_MAX_TURNS`（默认 1000，见 `environment-variables.md`）；Agent 框架循环步数限制 |
| **执行总模式切换（手动确认 / 智能放行 / 全自动 / 只聊）** | ✓ | 没查到 | 没查到 | 没查到 | 没查到 | ✓(沙箱模式) | 没查到 | ✓ | Claude Cowork（Manually/Auto/Skip）；HanaAgent `SecurityTab.tsx`（受限/完全访问）；Goose `ModeSelectionItem.tsx`（`auto`/`smart_approve`/`approve`/`chat_only`） |
| **工具输出压缩 / 截断策略** | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | ✓ | 没查到 | Alma [Settings/MCP Servers](https://alma.now/docs/reference/settings) 提供 `exact` vs `compact` 输出压缩以省 token |
| **工作前检查点 / 自动快照回滚（Checkpoint）** | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | ✓ | 没查到 | 没查到 | HanaAgent `SecurityTab.tsx`（Checkpoint & Recovery） |
| **沙箱与代码执行开关 / 沙箱网络控制** | ✓ | 没查到 | ✓ | 没查到 | ✓ | ✓ | 没查到 | 没查到 | Claude `Capabilities > Code execution` & Cowork 网络出口；Cherry `ComputerUseSettings.tsx`；Open WebUI `Code Execution` / `Open Terminal`；HanaAgent `SecurityTab.tsx` |
| **模型默认生成参数（Temperature / Max Tokens / 思考强度）** | ✓(扩展思考) | 没查到 | ✓ | ✓ | ✓ | 没查到 | ✓ | ✓ | Cherry `ModelSettings`；LobeChat `AgentSetting`；Open WebUI `AdvancedParams.svelte`；Alma `Chat`；Goose `GOOSE_TEMPERATURE` & `GOOSE_MAX_TOKENS` |
| **全局快问 / 划词助手（Quick Entry / 划词）** | ✓ | ✓ | ✓ | 没查到 | 没查到 | 没查到 | ✓ | ✓ | Claude `Quick Entry`；ChatGPT `Companion window`；Cherry `QuickAssistant` & `SelectionAssistant`；Alma `Quick Chat`（`Cmd+Shift+Space`）；Goose `Cmd+Opt+Shift+G` |
| **桌面端自启 / 托盘驻留 / 干活防休眠** | ✓ | ✓ | ✓ | — | — | ✓(硬件加速) | 没查到 | 没查到 | ChatGPT `Open at login`、`Launch in menu bar`、`Prevent sleep while running`；Cherry `app.launch_on_boot`、托盘；HanaAgent `hardware_acceleration` |
| **自动更新检查与更新通道** | ✓ | ✓ | ✓ | ✓ | ✓ | 没查到 | ✓ | ✓ | ChatGPT；Cherry `AppUpdaterService.ts`；Goose `Settings > App > Updates`（检查并 `Install & Restart`）；Alma `About` |
| **数据导出与归档会话管理** | ✓ | ✓ | ✓ | ✓ | ✓ | 没查到 | 没查到 | 没查到 | Claude `Privacy` 导出与共享链接；ChatGPT `Data Controls` + `Archived chats`；Cherry `DataSettings` 导出 Markdown/Obsidian/Notion；Open WebUI `ArchivedChats.svelte` |
| **多端数据同步（WebDAV / S3 / 加密密钥 / 主节点）** | ✓(云同步) | ✓(云同步) | ✓ | ✓ | — | 没查到 | 没查到 | — | Cherry `WebDavSettings.tsx`、`S3Settings.tsx`；LobeChat `sync`（`KEY_VAULTS_SECRET`） |
| **提示词模板库（Prompts / Recipes）** | 没查到 | 没查到 | ✓ | 没查到 | ✓ | 没查到 | ✓ | ✓ | Cherry `PromptSettings.tsx`；Open WebUI Workspace Prompts；Alma `Prompts`（`/prompts:name`）；Goose Recipes |
| **网络超时与重试参数** | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | ✓ | 没查到 | Alma [Settings/Network](https://alma.now/docs/reference/settings)（Request Timeout 5–120s、Retry Attempts 0–10、自定义 User-Agent） |
| **无障碍与阅读微调（触感反馈 / 代码换行 / 数学公式渲染）** | ✓(防读写障碍字体) | ✓(Haptics) | ✓(公式/代码样式) | 没查到 | ✓(公式/代码换行) | 没查到 | 没查到 | 没查到 | Claude 字体；ChatGPT iOS 触感反馈；Cherry `DisplaySettings`；Open WebUI `Interface.svelte` |
| **开发者直编与系统依赖（MCP JSON / uv / bun / 模型训练开关 / 遥测开关）** | ✓ | ✓ | ✓ | 没查到 | ✓ | 没查到 | 没查到 | ✓ | Claude `Developer > claude_desktop_config.json` & `Privacy` 模型训练开关；ChatGPT `Data Controls` 模型训练开关；Cherry `DependenciesSettings/`；Goose `Settings > App > Privacy` 遥测开关 |
| **外部 IM 桥接（微信/QQ/飞书/TG）** | 没查到 | 没查到 | 没查到 | 没查到 | 没查到 | ✓ | 没查到 | 没查到 | HanaAgent `BridgeTab.tsx` & `lib/bridge/` |

---

## 3. 「Clio 漏掉的」：逐项评估与排期建议

Clio 第一期原则：**「少而精」，只服务一条主线——交代助手做事 → 它在节点上干活 → 敏感操作要审批 → 交回好读的结果**。据此逐项建议如下：

### 建议「第一期做」（直接保主线安全或基础可用）

1. **界面语言（Language）**
   - 是什么：切换界面语言（如跟随系统 / 简体中文 / English）。
   - 哪几家有：Claude、ChatGPT、Cherry Studio（`GeneralSettings.tsx`）、LobeChat（`settings/common`）、Open WebUI（`General.svelte`）、HanaAgent（`InterfaceTab.tsx`）。
   - 建议：**第一期做**。放在「常规」里，哪怕初期只带简中和英文，iPhone/Windows 跨区用户也绕不开。
   - 总指挥审查注：Clio 只给主人自用，界面只做中文，此项建议**不做**。
2. **全局行为偏好（并入「我的资料」的「关于我」旁）**
   - 是什么：除了「我是谁」，再加一小段「我希望助手怎么做事/回话」（如先给结论、别改无关代码）。
   - 哪几家有：Claude（`Personal preferences`）、ChatGPT（`Custom instructions`）、Open WebUI（`General.svelte` 全局系统提示）。
   - 建议：**第一期做**。直接决定助手「交回好读的结果」合不合口味，和「关于我」放在一起不增加菜单层级。
3. **单轮最大步数上限（Max Turns）与命令超时**
   - 是什么：限制助手连续调工具的最大步数，以及单条终端命令卡住多久自动中止。
   - 哪几家有：Goose（`GOOSE_MAX_TURNS`）、Alma/HanaAgent（Agent loop 上限）、Alma（网络超时）。
   - 建议：**第一期做**。助手在节点上自己干活，没有步数上限和命令超时，一旦死循环就会在后台一直烧 API 额度或卡死节点。
4. **工具输出截断/压缩策略**
   - 是什么：命令或 MCP 返回几万行日志时，自动截断或摘要，不原样塞爆上下文。
   - 哪几家有：Alma（MCP `exact` vs `compact`）。
   - 建议：**第一期做**（可以做成简单开关或默认开+折叠查看原输出）。直接保护上下文省钱，也防止长日志把手机端页面卡死。
5. **指定「主节点」与同步状态（补进「节点与设备」）**
   - 是什么：Clio `GLOSSARY.md` 里定义了「主节点」作为助手同步基准，但草稿设置清单只写了节点列表和配对，漏了主节点指定与同步状态。
   - 哪几家有：同类多端同步见于 Cherry Studio（`WebDavSettings.tsx`/`S3Settings.tsx`）、LobeChat（`settings/sync`）。
   - 建议：**第一期做**（若第一期即支持手机+电脑双端协同）；否则放第二期。
6. **Windows 桌面端保活与托盘（关闭到托盘 / 干活时防休眠 / 开机自启）**
   - 是什么：关窗口时退到系统托盘继续让本机节点干活；节点执行长任务时阻止电脑自动休眠。
   - 哪几家有：ChatGPT Desktop（`Open at login`、`Prevent sleep while running`）、Cherry Studio（`app.launch_on_boot`、托盘）、Claude Desktop（开机自启/菜单栏）。
   - 建议：**第一期做（仅 Windows 桌面端）**。Clio 强调本机/远端节点跑任务，如果用户随手点 X 关窗或电脑休眠把正在审批的任务掐断，主线体验会崩。
7. **自动检查更新（放进「关于」）**
   - 是什么：显示当前版本外，增加「检查更新 / 自动下载更新」。
   - 哪几家有：ChatGPT、Claude Desktop、Cherry Studio（`AppUpdaterService.ts`）、Goose（`Settings > App > Updates`）、Alma（`About`）。
   - 建议：**第一期做**。Windows 桌面客户端与远端节点程序需要顺畅升级，只写版本号不够。
   - 总指挥审查注：iPhone 是自签名装机，App 不能自己更新。Windows 和节点可以对照 GitHub Release 提示「有新版本」，是否第一期做待主人定。
8. **单会话/结果导出（如导出为 Markdown）**
   - 是什么：把助手交付的好读结果或整段会话导出成 Markdown 文件。
   - 哪几家有：Cherry Studio（`DataSettings` 导出 Markdown/Obsidian 等）、Claude/ChatGPT（数据导出）。
   - 建议：**第一期做（放到会话菜单，或数据页全量备份里）**。高度契合「交回好读的结果」，实现成本很低。

### 建议「第二期做」（有用但非第一期闭环必需）

9. **工作前文件快照 / 检查点回滚（Checkpoint）**
   - 是什么：助手改文件前自动留一份快照，改坏了一键回滚。
   - 哪几家有：HanaAgent（`SecurityTab.tsx`）。
   - 建议：**第二期做**。对安全感极大加分，但涉及目录快照与存储管理，第一期靠「授权文件夹 + 审批」先挡住。
10. **全局快捷唤起 / 悬浮快问（Quick Entry / 划词助手）**
    - 是什么：按全局快捷键在任意软件上方弹出小输入框交代任务。
    - 哪几家有：Claude（`Quick Entry`）、ChatGPT（`Companion window`）、Cherry Studio（`QuickAssistant`/`SelectionAssistant`）、Alma（`Quick Chat`）、Goose（Quick Launcher）。
    - 建议：**第二期做**。纯桌面效率锦上添花，不影响第一期主线。
11. **提示词模板库（Prompts / Recipes）**
    - 是什么：把常用任务写成 `/指令` 或可复用的表单模板。
    - 哪几家有：Alma（`Prompts`）、Cherry Studio（`PromptSettings.tsx`）、Open WebUI、Goose（Recipes）。
    - 建议：**第二期做**。第一期已有 `SKILL.md` 和「助手卡」，再加一套 Prompt 模板会概念重复。
12. **已归档会话管理 & 清空缓存**
    - 是什么：在设置的数据页里集中查看/恢复归档对话，或一键清理临时预览缓存。
    - 哪几家有：ChatGPT（`Archived chats`）、Open WebUI（`ArchivedChats.svelte`）、Cherry Studio（`DataSettings`）。
    - 建议：**第二期做**（清缓存可先并入 Clio 草稿里已有的「存储清理」）。
13. **网络超时与重试策略**
    - 是什么：在代理旁边允许调模型请求超时秒数和自动重试次数。
    - 哪几家有：Alma（`Settings > Network`）。
    - 建议：**第二期做**。第一期用合理默认值即可。
14. **iOS 触感反馈（Haptics）与代码/公式渲染微调**
    - 是什么：手机端气泡/审批确认震动开关、代码块自动换行开关等。
    - 哪几家有：ChatGPT iOS（Haptics）、Open WebUI（`Interface.svelte`）、Cherry Studio（`DisplaySettings`）。
    - 建议：**第二期做**（触感默认跟系统，代码换行默认做好即可，不必第一期在设置页堆开关）。

### 建议「不做」（不符合 Clio 定位或增加复杂度）

15. **模型采样参数大全（Temperature / Top-P / Top-K）放在全局设置**
    - 哪几家有：Cherry Studio、LobeChat、Open WebUI、Goose。
    - 建议：**不做进全局设置**（若未来需要，最多放进单助手高级折叠项）。绝大多数个人用户不会调 `top_p`，在设置页放一堆参数违背「少而精」。
16. **模型训练隐私开关 / 遥测开关**
    - 哪几家有：Claude（`Privacy`）、ChatGPT（`Data Controls`）、Goose（`Telemetry`）。
    - 建议：**不做**。Clio 是自备密钥、数据存在自己节点上的软件，只要**压根不做云端数据收集和遥测**，就不需要放开关（如果有匿名崩溃上报才需在「数据」加开关）。
17. **文档解析 / OCR / 本地向量库 Embedding 模型设置**
    - 哪几家有：Cherry Studio（`DocProcess`、`MemorySettings`）、Open WebUI（RAG/Documents）、Alma（Memory Embedding）。
    - 建议：**不做**。Clio 助手直接在节点上读文件、跑命令，不走重型前端向量库路线。
18. **外部 IM 桥接（微信/QQ/飞书/Telegram）**
    - 哪几家有：HanaAgent（`BridgeTab.tsx`）。
    - 建议：**不做**。Clio 本身有原生 iPhone + Windows 客户端，没必要再接一层第三方聊天软件套娃。
19. **独立「开发者」设置页（直改 JSON / 依赖环境下载器）**
    - 哪几家有：Claude Desktop（`Developer > claude_desktop_config.json`）、Cherry Studio（`DependenciesSettings`）。
    - 建议：**不做独立分组**。MCP 配置直接在「连接器（MCP）」里支持粘贴/导入 JSON 就够了。

---

## 4. 「Clio 有但别家少见的」：保留价值判断

| Clio 草稿中的独特项 | 别家情况 | 判断与建议 |
|---|---|---|
| **1. 节点列表配对 + 节点上限（每节点每工具最松档位）** | 8 家均无（Cherry Studio 仅有设备连接；其余要么纯单机、要么单服务器）。 | **必须保留**。这是 Clio「手机远程指挥家里的电脑/服务器干活，且不放心手机和生产机用同一套松权限」的核心机制，不可删。 |
| **2. 主文件夹 + 按会话授权文件夹（只读/读写）** | 仅 Claude Cowork、HanaAgent（`SecurityTab` 白名单）、Alma/Goose（单工作区）有部分相似，但拆得不如 Clio 清晰。 | **必须保留**。它是「在节点上安全干活」的底线护栏；建议把设置里的「文件与工作区」进一步明确为「默认主文件夹位置 + 默认授权规则」，具体按会话授权留在会话页。 |
| **3. 每位助手独立记忆查看和删除** | 7 家都是账号级全局一条记忆；仅 HanaAgent 按 Agent 文件夹隔离记忆。 | **必须保留**。既然 Clio 定位「多位各有专精的助手」，记忆不串门才合理。 |
| **4. 记忆锁** | **8 家均无**。 | **谨慎评估，建议合并或简化**。如果「记忆锁」指「看/删记忆前要验证人脸/密码」，它和 `App 锁` 高度重叠；如果指「锁定记忆不准助手自动增删改」，直接叫「只读记忆 / 暂停自动记录记忆」更符合直觉（像 ChatGPT 的关闭保存记忆开关）。 |
| **5. App 锁** | 8 家均未内置全局软件锁（Claude/ChatGPT iOS 靠系统面容锁，ChatGPT 另有单聊锁；Open WebUI 靠登录认证）。 | **建议按端区分**。Clio 里存着远端节点控制权和审批权限，**Windows 端若和别人共用电脑可保留 PIN/Windows Hello 锁；iPhone 端第一期可直接用 iOS 系统自带面容锁，省去自建密码找回麻烦**。 |
| **6. 审批记录（独立入口）** | 8 家均无全局「审批记录」页（都散落在聊天记录里）。 | **值得保留，但可先放「安全与审批」或直接作为一个列表页**。因为 Clio 强调「敏感操作要审批」，事后回查「某节点上到底放行过哪些命令」比翻聊天记录实用得多。 |
| **7. 纯黑（OLED）开关** | 8 家均只有「浅色 / 深色 / 跟随系统」。 | **第一期建议去掉或合并**。（总指挥注：主人已定保留，见 ADR-0010 与 DESIGN 纯黑对比度表；默认主题是陶土，不是纸墨。） |
| **8. 动效选择（如安静/灵动动效包）** | 8 家均无。 | **第一期可极简保留**。保留「跟随系统减弱动效」即可；若第一期自带「安静 / 灵动」两档，放一个二选一足够，不必做复杂动效设置。（总指挥注：主人已定保留，见 ADR-0010 / ADR-0002。） |
| **9. 打开 App 时去哪** | 8 家均无（默认进新会话或恢复上次）。 | **可留可减，第一期建议默认「恢复上次页面」**。只有当用户经常一打开 App 就想直奔「待审批列表」或「某位常用助手的闲聊」时才值得单设。（总指挥注：主人已定保留，见 ADR-0010 / ADR-0002。） |

---

## 5. 设置页的组织方式：各家怎么分层

调研下来，主流 AI 应用把配置拆成 **3 层**，各自边界很清楚：

1. **全局设置（App Settings，齿轮图标进）**：放「换了助手/换了对话依然不变」的东西
   - **Claude / ChatGPT**：按「账号通用（General）→ 个人偏好与记忆（Personalization/Your Claude）→ 功能与连接器（Capabilities/Connectors/Apps）→ 隐私数据（Privacy/Data Controls）→ 外观与语音（Appearance/Speech）→ 桌面端专属（Quick Entry / Developer）」分组。
   - **Cherry Studio / LobeChat / Alma / HanaAgent**：几乎都把**模型服务商与密钥、杂活/系统默认模型、MCP/全局插件、快捷键、网络代理、存储备份、外观语言、关于**放进全局设置。
   - **Open WebUI**：特殊在它拆了「个人设置（`SettingsModal`：主题、语音、个人记忆、账号密码）」和「管理员后台（`Admin Panel`：API 地址密钥、任务模型、搜索后端、代码沙箱、数据库）」。Clio 是个人自用，不需要分管理员，但需要分**「跟账号/客户端走」和「跟当前节点走」**。
   - **Goose**：极度精简，桌面上主要就几块：`Models`（模型与密钥）、`Chat`（默认权限模式与提示词）、`Extensions`（MCP 扩展）、`Session/App`（热键、听写、遥测、更新）。

2. **助手/Agent 专属页（Assistant / Agent / Workspace Model）**：放「这位助手是谁、能干嘛」
   - **Cherry Studio**（`AssistantSettings/`）：每助手独立的系统提示词、默认模型、参数。
   - **LobeChat**（`src/features/AgentSetting/`）：每助手独立的角色设定、模型、参数、关联插件与知识库。
   - **HanaAgent**：每个 Agent 一个独立文件夹，内部 `config.yaml` 管性格/模型，`MEMORY.md` 管记忆，设置页里的 `SkillsTab` 甚至支持按 `AgentSelect` 单独勾选技能。
   - **Open WebUI**（`Workspace > Models`）/ **ChatGPT**（Custom GPTs）：把特定提示词、工具和知识库打包成一个可复用角色。
   - **对照 Clio**：Clio 的 **「助手卡」** 正好承担这一层——名字头像、性格说话方式、专精（选哪些技能/工具、每工具档位、默认用哪个模型服务）、主文件夹位置，**全部放进助手卡，不要塞进全局设置**。

3. **会话页就地控制（Chat Controls / 工具栏）**：放「只管眼下这一次干活」的临时开关
   - **Open WebUI**（`Chat Controls` 侧栏）：明确优先级最高——单会话改的系统提示、模型、工具开关、参数只覆盖当前对话，不污染全局。
   - **Goose / Claude Cowork / Alma**：在输入框或会话底部栏直接切换「当前工作目录（Workspace）」、「当前模型/思考开关」、「当前执行模式（Auto / Approve / 只聊）」。
   - **对照 Clio**：**临时选哪个节点干活、给这次会话额外授哪个「授权文件夹」（只读/读写）、本次对话临时切模型/开关联网、插话或排队**，都应留在**会话页顶部或输入框旁**，而不是跑到设置里去配。

### 给 Clio 设置页分层的落地建议

把现有草稿里**混在一起的层级理顺**：
- **留在全局设置**：我的资料（称呼、头像、关于我与全局偏好）、助手能力库（全局安装技能/MCP/联网搜索源，供助手卡勾选）、模型（模型服务密钥按当前节点存、全局默认与杂活模型、压缩阈值与最大步数）、安全与审批（审批记录、当前节点的「节点上限」、「始终允许」清单、App 锁）、外观与阅读、常规（语言、通知、快捷键、发送方式、桌面托盘与防休眠）、节点与设备（节点列表与配对、指定主节点、网络代理）、数据（用量、清理、导出与备份、诊断日志）、关于（版本、检查更新、致谢）。
- **明确放到「助手卡」**：每位助手的性格、选用的技能与工具档位、默认模型、主文件夹名、该助手的记忆查看与删除。
- **明确放到「会话页」**：选定执行节点、临时授权文件夹（只读/读写）、临时工具开关或暂停动手。
