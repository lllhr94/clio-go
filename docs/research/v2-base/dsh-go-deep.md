# DSH Go 深挖（2026-12-13）

结论（dsh-Go `84ac21f47a06ea79368c583aecb315070b73175a`，引擎 `bb6cdc38265d7e445b9ae6e18ff025cc918a9b87`，JopenChen `c1023d186802c2fc0df87eb57c1ff98bde238728`；旧快照 `5095d76` 见 [dsh-go.md](../agent-apps/dsh-go.md)，这里不重复）：

1. 它能到约 5 万 star，是因为把一个约 29 万 star 的编程引擎装进手机，再罩上一层不花钱也会动、会等你、离开也不罚你的角色。顺滑写在动效和文案规范里。吉祥物、名称、文案、素材都不能搬（`ASSETS.md`，`84ac21f`）。
2. 12-11 之后 main 已把引擎钉到 `0.3.0-rc.1`，多了时间线、能操作的回复卡片、按住说话和来过的日子。GitHub 正式版仍是 v1.8.2（2026-12-10）；界面版本号还写着 `1.8.2+1`。
3. 旧报告里的安全短板都还在：等审批只活在进程内存里；新的「重启后续跑」是另开一轮，不把批准卡找回来。模型密钥仍是明文文件。
4. 能改编进 TypeScript 大脑的，是引擎里几块小的 MIT 包（回合收尾、一次性审批、人设前后缀、技能目录）。不要把整仓或那 154 个补丁当依赖。
5. `JopenChen/dsh-go` 的许可证文件确实是 MIT，但是 2026-08-28 的引擎快照，9 月 11 日后再没动，不能当 Clio 的脑子。
6. 若底座是 T3 Code，人味层优先这几件：本地在场感、可改可忘且不等于授权的记忆、有含义的触感、过程折成一行加权限胶囊、动效能关。酒馆、串门、鲸屿、论坛不要。

读法：App 路径属于 dsh-Go（AGPL-3.0，只学思路，下文不贴它的代码和界面原文）。引擎路径属于 deepseek-harness（MIT，可以改编，必须带上原文版权声明）。没有装机运行，也没有跑 JopenChen 的测试。

| 仓库 | 提交 | 时间 | 许可证 | 当时的 star |
|---|---|---|---|---|
| https://github.com/ccch1mneyyy/dsh-Go `main` | `84ac21f47a06ea79368c583aecb315070b73175a` | 2026-12-13 17:56 +0800 | AGPL-3.0；`sdk/plugin-kit` 与 `examples/plugins/*` 另有 MIT；品牌和吉祥物不在 AGPL 里（`ASSETS.md`） | 50476，fork 2128 |
| https://github.com/deepseek-ai/deepseek-harness `master` | `bb6cdc38265d7e445b9ae6e18ff025cc918a9b87`（标签 `dsh-v0.3.0-rc.1`，2026-12-12） | 2026-12-12 18:18 +0800 | MIT，`Copyright (c) 2026 DeepSeek` | 294237 |
| https://github.com/JopenChen/dsh-go `master` | `c1023d186802c2fc0df87eb57c1ff98bde238728` | 2026-09-11 23:56 +0800 | 仓库根 `LICENSE` 是 MIT，`Copyright (c) 2026 JopenChen` | 30，fork 4 |

dsh-Go 仍不是 Go 项目：Flutter 界面，Android（Kotlin）、iOS（Swift）、鸿蒙（ArkTS）三套宿主。电脑端没有独立客户端，电脑是被遥控的引擎主机，App 里可以嵌网页。Android 是已发布的安装包；README 写明 iOS 要在 Mac 上自己签名编译，鸿蒙还在做（`README.md`，`84ac21f`）。

---

## 1. 12-11 以后的变化

`5095d76..84ac21f` 共 44 个提交。正式版标签停在 **v1.8.2**（2026-12-10）。预发布 **v1.9.0-run.1** 在 2026-12-12。main 比这个预发布还新。`app/pubspec.yaml` 的 `version` 仍是 `1.8.2+1`，但 `runtime/build-runtime.sh` 默认已经是 `DSH_VERSION=0.3.0-rc.1`、Node `24.22.3`（约第 44–45 行，`84ac21f`）。

这几天实际加进 App 的，按提交主题归成这些：

- **引擎换代。** `3972a387`、`a74f9c2b` 把运行时升到 DSH `0.3.0-rc.1`。使用说明同步了 0.3 的能力（`7d5a2252`）。引擎自己的发布说明（`dsh-v0.3.0-rc.1`，`bb6cdc38`）里，和「人味」有关的是：实验性时间线插件、实验性会话续跑、侧栏里再开一段对话、语音输入和实验性朗读、官方 MCP/连接器。编程向的（代码审阅、工作树、Office、Computer Use）是 T3 那一层的事，不是人味层。
- **时间线。** 多步任务时，输入框上方有进度，点开能看任务树和报告，并能暂停、恢复、改优先级、给任务留言（`docs/guide/zh/01-chat.md`「时间线」；界面在 `app/lib/ui/chat/dock/timeline_sheet.dart`、`timeline_chronicle_view.dart`，状态在 `app/lib/state/timeline_state.dart`，提交 `ca0dcedf`）。引擎实现是实验包 `@deepseek-ai/dsh-timeline`，约 1.1 万行（`packages/experimental/timeline`，`bb6cdc38`）。
- **回复里能操作的卡片。** 图表种类变多，卡片边生成边出现，能全屏，长按可以存图分享；还有当场重算的计算器、函数图、小测验、表单、计时器和清单，计时器在后台也会响（`app/lib/ui/chat/dsh_ui/`，`0bdadaab`、`339ee2fe`、`efaf4175`；说明在 `docs/guide/zh/10-settings.md` 的个性化一节）。默认开着，改完要重启本机引擎。
- **按住说话和全屏写字。** 输入框空着时长按开始说，松手停止，识别结果填进输入框，不自动发送；有草稿时麦克风在发送键旁边，结果插在光标处，取消会把原稿放回来（`docs/guide/zh/01-chat.md`；`app/lib/ui/chat/voice/voice_controller.dart`、`voice_widgets.dart`，`c38c48e1`）。长按加号、等它变成向上的箭头再松手，是另一套手势，进全屏编辑；滑开手指取消（同文件的全屏草稿 `app/lib/ui/chat/fullscreen_draft.dart`）。对话正文字号可以单独设，顶栏和输入框不跟着变（`docs/guide/zh/09-appearance.md`）。
- **伙伴和「来过的日子」。** 伙伴的长期记忆往前走时，完整模式仍留着她那一段主机会话（`4be13d9d`，`app/lib/companion/companion_state.dart`）。对话列表顶部可以打开月历，加上过去一年的热力图（`41e13719`，`app/lib/ui/shell/visit_calendar.dart`、`talk_heatmap.dart`）。门廊信件、悬浮像素宠物、看屏和串门的边角也在这 44 个提交里修过。这些是陪伴层，不是引擎。
- **远程对齐和折叠胶囊的硬边。** `84ac21f` 这一支在改网关、会话控制和媒体传输。聊天里右侧按钮和折叠胶囊的阴影硬边、Android 上的灰块，有单独的修复（`d9c969d1`、`33f1bc78`）。说明他们在意「看起来不毛」。

补丁链还在：`runtime/patches/series` 仍是 154 段（`84ac21f`）。换到 0.3 并没有改掉「靠补丁改上游」这件事。

---

## 2. 功能全清单

「好不好」只评这件事本身做得不到不到位，以及 Clio 现在该不该学。底座已经会的（线程、键盘、跟底）标成「交给 T3」。旧报告写过的审批、插话、密钥、插件协议，这里只留一行，细节仍以 [dsh-go.md](../agent-apps/dsh-go.md) 为准。

### 对话

| 功能 | 做什么 | 在哪（`84ac21f`，除非另标） | 好不好 | Clio |
|---|---|---|---|---|
| 对话主屏 | 流式回复、工具过程、审批卡和提问卡挂在同一次调用上 | `app/lib/ui/chat/chat_screen.dart` | 信息密度高，但折叠以后仍然看得清 | 学「过程折成一行」 |
| 三种发送 | 生成中直接发是插话；长按发送键还能中断并发送，或排到本轮结束。底部能改、能撤回。空输入时发送键变成停止，停完自动跑排队的 | `docs/guide/zh/01-chat.md`；引擎双队列在 `packages/core/agent/src/runtime-types.ts` 的 `nextStep` / `nextTurn`（`bb6cdc38`） | 模型清楚，停止后自动跑下一条容易让人以为没停住 | 学三条队列语义；停止后要不要自动跑，问主人 |
| 全屏草稿 | 长按加号进全屏，滑开取消；完成时草稿、引用、附件都留着 | `app/lib/ui/chat/fullscreen_draft.dart` | 写长话不跟键盘抢 | 学 |
| 按住说话 | 空输入框长按录音，松手停，结果进草稿不自动发；取消恢复原稿 | `app/lib/ui/chat/voice/voice_controller.dart` | 手势和「有字时仍是选字」分开了，不容易误触 | 学手势；识别用谁自己定 |
| 语音通话 | 说完停一下就发出去，回答边写边读；你开口可以打断；确认卡会出现在通话页上 | `app/lib/ui/speech/voice_call_page.dart`，契约 `docs/design/voice-speech.md` | 完整，但是一条产品线 | 人味层后做 |
| 朗读 | 同一时间只读一条；代码、表格、图片和链接先拿掉再送去合成 | `app/lib/speech/read_aloud.dart` | 「什么不念」定得好 | 学这条过滤 |
| 时间线 | 任务名和完成度；任务树状态；暂停、恢复、改优先级、留言 | `app/lib/ui/chat/dock/timeline_sheet.dart`；引擎 `packages/experimental/timeline`（`bb6cdc38`，约 10849 行） | 让人插得进计划，不只是干等 | 学「能插手」；不搬那个实验包 |
| 可视化卡片 | 多种图表、计算器、测验、计时器、清单、聊天里的小网页；边写边出，可全屏 | `app/lib/ui/chat/dsh_ui/` | 让回复像物件，不只是字 | 学「一张能操作的卡」，种类以后再加 |
| 回合收起 | 答完后思考和工具收成一行，点开再看；思考时窗口只留最近几行 | `docs/guide/zh/09-appearance.md` | 长任务不把屏幕淹掉 | 学 |
| 引用、分叉、重答、改了再发 | 最后一条可以重答；改自己的消息会留版本，在同一条对话里切换；分叉是新开一条 | `docs/guide/zh/01-chat.md` | 版本切换清楚；版本索引只在本机 | 分叉值得学 |
| 对话列表 | 按运行中、待确认、未读筛；文件夹；置顶；归档几秒内可撤销；删不了会说明，不会悄悄改成归档 | `docs/guide/zh/01-chat.md` | 待确认筛和「失败要说出来」都对 | 学这两点 |
| 来过的日子 | 月历，加上过去一年每天有没有说话的热力图 | `app/lib/ui/shell/visit_calendar.dart`、`talk_heatmap.dart` | 轻，不消耗模型 | 可以做成更轻的「这些天在」 |
| 右侧信息 | 用时、步数、上下文占用、当场改权限和模型；GitHub PR 和 CI | `docs/guide/zh/01-chat.md`「左滑快捷入口」 | 编程向，做得全 | 交给 T3 |
| 外接键盘 | 默认 Enter 换行，可改成 Enter 发送 | 同上 | 小，但是对 | 学 |
| 全部功能 | 对话列表底部一个圆键，把网页版能力收成六组 | `app/lib/ui/features/feature_catalog.dart`，`docs/guide/zh/14-all-features.md` | 找得到，也说明功能已经铺太开 | 不要照着铺入口 |
| 对话详情 | 一页看轨迹、改动、文件、进度、上下文、子代理、后台任务 | `app/lib/ui/session/session_detail_page.dart` | 收得住 | 学「一页看完这一轮」 |
| 第一条才建会话、草稿按会话留着 | 没有空对话；没发出去的字重启还在 | 旧报告已写；草稿测试在 `app/test/chat/draft_store_test.dart` | 对 | 学 |

### 自动化、技能、插件

| 功能 | 做什么 | 在哪 | 好不好 | Clio |
|---|---|---|---|---|
| 定时任务 | 助手要建或改，必须单独确认；人在界面上自己建，不弹。完全权限也跳不过助手那条 | `docs/guide/zh/18-schedules.md`；`docs/maintenance/runtime-invariants.md` §2 | 「单独授权」对；同一段也承认本机进程能自己把确认点掉 | 学单独授权；应答必须和工具进程隔开 |
| 技能 | 元信息常驻，正文用到再加载；0.3 还有按需安装 | `app/assets/skills/`；引擎 `packages/skill/skill`（`bb6cdc38`，约 838 行） | 不把整本技能塞进每一轮 | 学这个加载方式 |
| 子代理 | 单独上下文干活，做完把结果交回来，父子可以切换着看 | `docs/guide/zh/15-agents.md` | 引擎能力，界面也跟上了 | 交给底座，人味层不优先 |
| 智能体团队 | 0.3 起可以按这一段对话开关；关掉后队友和任务板还留着 | `app/lib/ui/agents/team_page.dart` | 完整，但是重 | 先不做 |
| 后台任务与终端 | 看后台命令输出并能停；工作区终端有页签 | `app/lib/ui/terminal/terminal_screen.dart` | 编程向 | 交给 T3 |
| 工作区文件 | 浏览、搜索、预览；还能把执行目录切到另一台已配的 SSH 主机 | `docs/guide/zh/17-workspaces.md` | 清楚 | 交给节点层 |
| 插件 | 声明往固定位置放什么，点按只能返回白名单效果；连续两次启动失败会不加载插件再开 | `docs/guide/zh/08-plugins.md`，`docs/design/native-plugins-protocol.md` | 协议想得细 | 学「声明加逃生口」；不要进程内任意代码 |
| 插件市场 | 固定版本、校验摘要、风险标记 | `docs/guide/zh/08-plugins.md`，`market/` | 对市场有用 | 很晚再说 |
| MCP 与连接器 | 0.3 能安装 MCP，也带了一批官方连接器，并能从别的编程工具导入 | 引擎发布说明 `dsh-v0.3.0-rc.1`；App 插件页 | 方向对 | 用公开的 MCP 协议，不改编他们的客户端 |
| 思考过程翻译 | 全部功能里的一项插件 | `feature_catalog.dart` 的对应项 | 可有可无 | 先不做 |
| 安全模式 | 插件把启动搞崩两次，下次不加载它们 | `docs/guide/zh/03-engine-hosts.md` | 有逃生口 | 学 |

### 人设、记忆、模型

| 功能 | 做什么 | 在哪 | 好不好 | Clio |
|---|---|---|---|---|
| 个人偏好 | 一段希望以后都遵守的话，只影响新对话，清空即删 | `docs/guide/zh/10-settings.md` | 简单 | 学，用纯文本 |
| Agent 预设 | 一份预设等于要挂上的一串插件；改预设不影响已经在跑的 | 引擎 `packages/preset/agent-preset`（约 26 行包装）；说明仍见旧报告 | 预设不是沙箱，他们自己写了 | 学这句话 |
| 人设前后缀 | 系统提示前缀、后缀，或只用前缀当整段系统提示 | 引擎 `packages/preset/persona/src/index.ts`（约 60 行，`bb6cdc38`） | 小，边界清楚 | 可以改编这三件事 |
| 伙伴人设 | 名字、称呼、整段人设、关系、她多主动；都能改，也能恢复 | `docs/guide/zh/19-companion.md`，`app/lib/companion/` | 主动有档位，默认不高 | 学档位；人设自己写 |
| 伙伴记忆 | 手机本地一条条短句，可改可忘；换主机还能看；记住偏好不等于允许动手 | `docs/design/companion.md` §3，`packages/dsh_client/lib/src/companion_memory_store.dart` | 这是整份产品里最该学的数据模型 | 学 |
| 模型渠道 | 官方、订阅登录、自定义（三种常见协议）；测试连接只拉模型列表 | `docs/guide/zh/02-models.md` | 旧结论仍成立 | 底座要，人味层不重复做 |
| DS Bot | 另一个「一个机器人一份职责、模型和记忆」的产品 | `docs/guide/zh/12-bots.md` | 和伙伴、预设叠在一起 | 不学 |
| 酒馆 | 导入角色卡、分支、群聊、舞台、自己的排版 | `docs/guide/zh/13-tavern.md`，`app/lib/ui/tavern/` | 做得很全，是另一款产品 | 不学 |

### 声音、通知、触感、外观

| 功能 | 做什么 | 在哪 | 好不好 | Clio |
|---|---|---|---|---|
| 通知 | 一轮完成、出错或被停下、等你确认、向你提问，可以分开开；还能在状态栏显示进行中的任务 | `docs/guide/zh/10-settings.md` | 四种含义分开，不响成一种 | 学 |
| 触感语法 | 强度表示有多要紧，锐度表示像机器还是像活的，节奏表示发生了什么。流式出字默认会轻震 | `app/lib/feel/feel.dart`、`feel_patterns.dart` | 含义设计得好；出字默认开、间隔只有 90 毫秒，容易吵 | 学含义；默认关掉，间隔放宽（见第 6 节） |
| 界面音 | 发送、完成、等待确认、提问、出错、开麦、切换模式，各有一声，和触感同一套拍子 | `app/lib/feel/feel.dart` 的声音枚举；音效由他们的脚本生成 | 听和摸对齐 | 学对齐，自己做声音 |
| 配色 | 六套预设加自定义、Android 跟随壁纸；在感知均匀的颜色空间里推导，再做对比度守卫 | `docs/design/polish-guide.md` §1.1，`app/lib/ui/theme/accent.dart` | 换色不把文字对比度换坏 | 学方法，不学那六套的品牌色 |
| 动效分档 | 90 到 480 毫秒几档；系统要求减少动画时时长变 0；另一档才允许一点回弹，而且透明度不超过 1 | `app/lib/ui/theme/motion.dart` | 这是「顺滑」的正文 | 学 |
| 对话字号 | 正文约 8 到 32，预览后再保存，控件不跟着放大 | `docs/guide/zh/09-appearance.md` | 阅读和控件分开 | 学 |
| 壁纸、启动动画、主题包 | 自定义壁纸甚至视频；启动约 4 秒可点跳过，减少动画时只留静图；主题可以打包、预览、还原 | `docs/guide/zh/09-appearance.md`，`docs/design/theme-packs.md` | 好看，也容易做过头 | 启动可跳过值得学；主题社区先不做 |
| 精简模式 | 第一次选好本机或远程后，问要不要收起伙伴、酒馆、桌宠、鲸屿卡片和社区；数据还在 | `docs/guide/zh/10-settings.md` | 承认自己功能太多，并给一条退路 | 学「第一次就问要不要安静」 |
| 启动进哪 | 可以一打开就是工作、伙伴或酒馆 | 同上，界面设置 | 让「人」可以是首页 | 可以提供，默认仍进做事的那一页 |

### 伙伴、宠物、社交

| 功能 | 做什么 | 在哪 | 好不好 | Clio |
|---|---|---|---|---|
| 舞台 | 眨眼、呼吸、视线、闲置、摸头、连戳、摇晃，由本地规则逐帧驱动，不调用模型 | `docs/design/companion.md` §1，`app/assets/companion/stage.js` | 在场感不按 token 计费 | 最该学的做法 |
| 两种对话 | 轻量：手机拿密钥直连模型，不启引擎。完整：走主机会话，工具仍要审批 | `docs/guide/zh/19-companion.md` | 没连上电脑也能说一句 | 学「离线也能陪一句」 |
| 主动 | 频率分档，有夜间安静；离开几天不会被惩罚，回来才用离线时长编一段生活 | `docs/design/companion.md` §1 | 陪伴不变成催债 | 学 |
| 看屏幕、读通知 | Android 上可选；通知原文不落盘，默认关；代回必须先给人看草稿再确认 | 同上 §4，`docs/guide/zh/19-companion.md` | 边界写清楚了 | 边界可留，功能第一版不做 |
| 悬浮宠物 | 把工作、等待、出错、睡觉映射成不同动作，可以画在别的 App 上面 | `docs/guide/zh/06-pets.md`，`docs/design/pets.md`；映射表在 `docs/design/companion.md` §5 | 状态看得见 | 学映射；形象自己做，且先做 App 内 |
| 门廊串门 | 名片、结契、跨设备信件、明信片；文本会遮掉电话、邮箱和路径 | `docs/guide/zh/19-companion.md`，`docs/design/companion-social.md` | 社交产品，隐私和额度都重 | 不学 |
| 鲸屿 | 离线 3D 小场景，用公开星标换一个编号和卡片 | `docs/design/whale-island.md`，`docs/guide/zh/19-companion.md` | 拉星的玩法，品牌也不能用 | 不学 |
| 创意工坊 | 宠物和主题包的社区 | `docs/guide/zh/06-pets.md`，`app/lib/ui/workshop/workshop_screen.dart` | 增长用 | 不学 |
| 论坛和社区 | 站外交流入口 | `docs/guide/zh/14-all-features.md` | 和 App 无关 | 不学 |

### 主机、手机、同步

| 功能 | 做什么 | 在哪 | 好不好 | Clio |
|---|---|---|---|---|
| 手机里的 Linux | Android 上免 root 跑引擎；iOS 有另一套 Linux/Python 说明 | `docs/guide/zh/03-engine-hosts.md` | 对「引擎在手机上」有用 | Clio 是节点干活，不把 Linux 塞进手机 |
| 远程 | 本机回环、SSH、加密中继，上层看成同一种连接；没有多主同步 | `docs/architecture.md`，`docs/guide/zh/03-engine-hosts.md` | 模型简单 | 节点层可学「主机拥有数据」；人味层不要再做一套同步 |
| 备份 | 手动拷到手机再恢复到另一台；每次是新快照，不合并；结果不明就留待核对 | `docs/guide/zh/03-engine-hosts.md` | 不假装能合并 | 学「不明就不重做」 |
| 网页模式 | App 里打开引擎的网页版 | `docs/guide/zh/05-web.md` | 补界面缺口 | 不学 |
| 手机操控 | Android 无障碍去操作别的 App；支付类默认不碰；密码和验证码是硬规则；iOS 能力更窄 | `docs/guide/zh/04-phone-control.md` | 硬规则对，功能很重 | 第一版人味层不做 |
| 更新和诊断 | Android 可应用内更新；iOS 没有。诊断可以导出，或交给当前助手看。匿名统计默认开 | `docs/guide/zh/10-settings.md`，`app/lib/usage/usage_stats.dart` | 诊断有用；统计默认开不适合个人软件 | 诊断可学；统计默认关 |
| 分享回放 | 把一段对话做成链接，别人可以看，也可以接着聊 | `docs/guide/zh/07-sharing.md` | 完整 | 个人软件很晚再说 |

桌面：没有 macOS / Windows / Linux 的 Flutter 工程（`app/` 下只有 `android`、`ios`、`ohos`）。「桌面」在这里是远程主机上的引擎，加上 App 里的网页。原生能力因此是手机的：Android 有悬浮窗、通知监听、本机 Linux、应用内更新；iOS 有自签、宠物画中画、语音走系统；鸿蒙有自己的设置页，并且不能在手机里装卸第三方插件包（`docs/plugins/from-zero.md`，`84ac21f`）。

---

## 3. 人味和顺滑为什么站得住

star 数不能单独解释。引擎仓库本身就有约 29 万 star，这款 App 是把它放进口袋、并且用中文把角色做在最前面（`README.md` 的产品说明，`84ac21f`；star 数来自当天的 GitHub API）。真正和普通编程客户端拉开的，是下面几件，都有文件，都不靠吉祥物图。

**角色大部分时间不是模型。** 舞台上的眨眼、呼吸、视线和触摸是本地规则，逐帧算，不发请求（`docs/design/companion.md` §1，`app/assets/companion/stage.js`）。模型只在她开口、起草、看屏判定时用。桌宠把「在干活、在等你、出错了、睡着了」映射成不同动作（同文件 §5）。人感觉到的是一个在场的对象，账单却不按在场计。

**主动是有配额的，缺席不惩罚。** 主动频率有档，夜间安静。离开之后按离开了多久准备一段回来再讲的生活，而不是追着问你去哪了（`docs/design/companion.md` §1）。潮水一样来的小物件放久了会收进收藏，不会堆满。这和「越久不用越催你」相反。

**记忆是给人看的短句。** 存在手机本地数据库，一条一条，可以改、可以忘掉。文档写明：记住偏好或地址，绝不能变成工具自动放行（同文件 §3）。换一台主机，这本记忆还在，因为它不属于主机。

**文案像产品，不像日志。** 打磨规范要求短、确定；设置项的副标题只说这是什么；报错说发生了什么、接下来怎么办；内部实现词不进界面（`docs/design/polish-guide.md` §3，`84ac21f`）。规范自己举了改写前后的例子，那些句子是他们的文案，不能搬。能搬的是这条尺子。

**动效有尺子，而且让得开。** `app/lib/ui/theme/motion.dart`：按压 90 毫秒、小块 240、折叠 280、强调 340、弹层进 380 出 260、页面 480。按下缩到 0.97。曲线是快出慢停，退场是慢起快走。系统关掉动画时，`reduced` 为真，灵动档和扫光一起关掉。灵动档只给位移、缩放和按压光晕加一点回弹，透明度不过 1，聊天列表不用回弹，免得把滚动通知弄丢（同文件约 170–196 行；规矩的散文在 `docs/design/polish-guide.md` §2）。流式正文是匀速淡入，没有光标；人上翻或按住，列表立刻把滚动交还。几何要求用测试量，不靠眼看（规范点名 `app/test/chat/composer_geometry_test.dart`）。

**触感有语法，不只是震一下。** `app/lib/feel/feel_patterns.dart` 把每一次震动写成几拍：完成是先弱后强，等你确认是两下一样的，提问是第二下抬起来，失败是三下往下落。锐度上，代码和工具偏脆，说话和伙伴偏圆。声音用同一套拍子（`feel.dart` 文件头）。出字的轻震默认开着，字与字至少隔 90 毫秒，段落可以更密（`feel.dart` 的 `streamGap` / `breakGap`）。后台不震。这套含义值得学，90 毫秒的默认密度不值得照搬。

**放宽权限时，人始终看得到。** 自动放行、完全权限，在输入框上方留一颗胶囊，点一下就关（`app/lib/ui/chat/widgets/auto_approve_pill.dart`，`permission_pill.dart`）。待确认可以筛出来。这是「自己掌控」长在界面上，不是藏在设置里。

**第一次就允许把热闹收起来。** 精简模式问一次，收起伙伴、酒馆、桌宠和社区，数据留着（`docs/guide/zh/10-settings.md`）。说明作者知道人味和安静会打架，并给了开关。

吉祥物（像素鲸、半身鱼、表情包、品牌图形）写在 `ASSETS.md`：可以随仓库看，不能用在自己发布的产品上。Live2D 运行库和角色模型甚至不在仓库里。Clio 若要一个角色，只能自己做形象，学的是「状态如何变成动作」和「动作默认不调用模型」。

---

## 4. 引擎里哪些能改编进 TypeScript 大脑

引擎是 MIT。改编任何一段，都要在文件里保留下面这份声明的全文（`LICENSE`，`bb6cdc38`），并在 Clio 的 README 致谢：

```text
MIT License

Copyright (c) 2026 DeepSeek

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.
```

后面的免责段落也在同一份 `LICENSE` 里，一并保留。不要把 `@deepseek-ai/dsh` 整包装进 Clio：`packages/` 下有四百多个包，宿主是他们的插件运行时，Node 要求 `^24.22.3 || >=26.13.1`（`docs/plugins/versions.md` 在 App 仓 `84ac21f` 里转述了这条）。T3 已经有会话和回合。这里只摘小块，改成普通函数，拿掉插件运行时的注入。

行数是 `src` 里非测试的 TypeScript 行，依赖按各包 `package.json`（`bb6cdc38`）。

| 包 | 路径 | 约行数 | 直接依赖 | 怎么改编 |
|---|---|---|---|---|
| 会话类型和崩溃收尾 | `packages/core/session` | 2222（11 个文件） | 他们的品牌包和值工具，没有第三方 | 优先改编 `src/repair.ts`。它把没收尾的回合补记成中断，并分两种工具调用。已开始但没有结果的，告诉模型：结果未知，只有只读或可重复的才重试，有副作用的先核对或问人。还没开始的，需要的话可以重试。这两句在 `repair.ts` 约 33–35 行，是要保留的行为，不只是文案。整包的事件类型不必原样搬，映射到 Clio 自己的日志即可 |
| 一次性审批 | `packages/interaction/user-approval` | 394（2 个文件） | 品牌包、他们的 schema 库、zod | 行为值得照着做：只有明确允许才放行；没人答、答错、不认识的值都当拒绝；审计事件不进模型上下文；请求不复制一份工具参数。包自己写明待审批只在进程内，重启不恢复（README 的 Known Limitations）。Clio 要在这之上加落盘，不能把这个限制一起搬过来 |
| 提问 | `packages/interaction/user-questions` | 920（4 个文件） | 同上 | 限时提问超时后任务可以继续，晚到的回答另开一轮。和审批分开。值得改编状态机，schema 层用 Clio 自己的 |
| 权限档位 | `packages/interaction/permission-presets` | 610（3 个文件） | 同上 | 「沙箱管影响范围，审批管问不问，界面合成一档」这个拆法值得留。代码和 schema 库绑在一起，按规格重写更干净 |
| 人设 | `packages/preset/persona` | 60（1 个文件） | 他们的 schema 库，并假定系统提示服务存在 | 最小的一块。留下三个字段：前缀、可选后缀、是否只用前缀当整段系统提示。插件包装丢掉 |
| 技能目录 | `packages/skill/skill` | 838（2 个文件） | 值工具和 schema 库 | 学「上下文里只放元信息」。若 Clio 已决定用公开的 `SKILL.md` 习惯，就按那个做，这个包只作行为参考 |
| 压缩 | `packages/compaction/compaction` 加 `compaction-basic` | 468 + 1670 | 基础包几乎无依赖；具体策略依赖品牌包、值工具、schema 库、zod | 学「摘要接在旧前缀后面，好让缓存还在」，不要把他们的提示词原文拿来用 |
| 时间 | `packages/context/time-context` | 336 | 值工具、schema 库、zod | 若每轮都改系统提示会打掉缓存。要做的话，把会变的时间放在单独、短的一段 |

不要改编进大脑的：

- `packages/session/session-persistence-jsonl`（约 4920 行）和 sqlite 后端（约 3580 行）。它们依赖格式迁移链和原生 FFI。想法是「只追加、截掉写坏的尾巴」，实现自己写。
- `packages/credentials/credentials-local`（约 875 行）。明文 YAML，Windows 上不检查权限，并且写明同用户的工具进程读得到（该包 README「Who can read the file」，`bb6cdc38`）。和 Clio 已有的钥匙串方向相反。
- `packages/mcp/mcp-client`（约 3390 行）。用公开的 MCP 客户端库。
- `packages/experimental/timeline`（约 10849 行）和 `session-auto-resume`（约 1468 行）。实验包，绑着他们的界面和存储。续跑的产品规则可以学（见第 7 节），代码不要搬。
- `packages/experimental/auto-review`（约 805 行）。README 写明它实验性，可能放过危险操作，也可能误伤有用的操作，并且多花 token。默认关。不要装进个人助手。
- `packages/core/agent-loop`（约 1778 行）和 `packages/core/agent`（约 1768 行）。这是第二套回合循环。T3 已有自己的。只借用双队列的名字：下一步一条、下一回合一条（`runtime-types.ts` 的 `nextStep` 和 `nextTurn`）。
- `packages/schedule/schedule`（约 3531 行，依赖时区 polyfill）。「助手建任务必须另一次确认」用自己的审批做。

`sdk/plugin-kit/LICENSE` 和 `examples/plugins/*/LICENSE` 也是 MIT，版权写的是这款 App 的署名，不是 DeepSeek。那是给他们的插件协议用的示例，不是大脑。不建议改编。

---

## 5. JopenChen/dsh-go

许可证文件是真的 MIT。仓库根 `LICENSE` 全文是标准 MIT，版权人写的是 JopenChen，2026。GitHub 上也标成 MIT。包列表里没有伙伴、酒馆、论坛这些 AGPL 客户端功能，它自称对译的是引擎，不是 dsh-Go 这个 App。

不能拿来当 Clio 的实现，原因是质量和时效，不只是许可证名字：

- **停在很早的引擎上。** 他们的 `docs/TASKS.md` 把上游锚点写成 `cd5ef8148158c3a752a658978873241fdf8e2bbc`，标题是引擎的 `dsh-0.1.2-alpha.1`，并写明该锚点日期是 2026-08-28，之后的上游变更「统一从此开始回填」，回填表是空的。最后一次提交就是 `c1023d18`（2026-09-11）。当前引擎是 `0.3.0-rc.1`（`bb6cdc38`）。中间隔了会话拆包、时间线、续跑、工具注册方式这些破坏性改动。
- **「逐词对译」和代码对不上。** README 这么自称。`pkg/agent/agent.go` 的文件头写的是对齐 `packages/core/agent` 加 `agent-loop`，而那两个上游包合计约 3500 行，这个 Go 文件大约 500 行。这是按接缝缩写的参考实现，不是逐行移植，也不是 0.3。
- **规模像样，但是学习用。** 不含文档站，约 283 个 Go 文件、136 个测试文件，生产代码约 2.4 万行，测试约 1.5 万行。`go.mod` 直接依赖只有纯 Go 的 SQLite。模型提供方只有 DeepSeek（`pkg/llm/provider_deepseek/deepseek.go`）。源码里没有搜到 TODO 或 unimplemented。README 自己把定位写成读懂内核，不是生产框架。本次没有执行 `go test`。
- **版权头是空的。** 抽查范围内，Go 文件里没有 `Copyright` 行。若其中有从 MIT 引擎译过来的表述，上游那份 `Copyright (c) 2026 DeepSeek` 并没有附在文件上。以后如果从这里抄函数，要同时带上 JopenChen 的 MIT 声明和 DeepSeek 的 MIT 声明。更干净的做法是直接读当前引擎的小包，不要经过这份过期复刻。

Clio 的大脑是 TypeScript。这份 Go 库即使质量够，也嵌不进去。它适合对照「事件日志、折叠投影、回合和步」这些词，不适合当依赖。

---

## 6. 放在 T3 Code 上面的人味层

T3 Code 的手机交互已有单独调研（[t3code-mobile.md](../t3code-mobile.md)，基准 `6b1005d8`，MIT，品牌和外观另有商标限制）。它已经把键盘不跳、输入框变形、流式跟底、阅读位置、玻璃和克制的震动做完了。那些不要用 dsh-Go 再做一遍。dsh-Go 也没有桌面客户端可抄。

人味层是 T3 上面薄的一层，只加 T3 没有的「有人在」：

1. **在场感用本地规则，不开模型。** 把回合状态映射成动作：闲着、想、在用工具、等你、出错、睡了。映射表的想法在 `docs/design/companion.md` §5（`84ac21f`）。形象、舞台脚本、音效全部自己做。
2. **记忆是可改可忘的短句，并且永远不是授权。** 存在这台设备上，不跟某台主机的会话绑死。规矩在同文件 §3。
3. **主动要有档位、夜间安静、离开不惩罚。** 默认安静。同文件 §1。
4. **触感按含义，不按「又震了一下」。** 完成、等待、提问、失败用不同节奏；机器的事偏脆，说话偏圆（`app/lib/feel/feel_patterns.dart`）。密度跟 T3 已有的做法：默认关，只有当前这一页在前台才震，同一条回复不要密到 90 毫秒一下。dsh-Go 的 `streamGap` 是 90 毫秒且默认开（`feel.dart`），这一点不要学。
5. **过程折成一行；权限放宽时，输入框上始终有一颗点一下就关的胶囊。** `docs/guide/zh/09-appearance.md`，`app/lib/ui/chat/widgets/permission_pill.dart`。
6. **动效用分档时长，系统要求减少动画时全部归零。** 数字在 `app/lib/ui/theme/motion.dart`。文案尺子在 `docs/design/polish-guide.md` §3：短、确定、报错带下一步、不说内部词。句子自己写。
7. **时间线上能暂停和留言，而不只是停掉整段会话。** 这是唯一值得在 T3 的线程上加一层薄界面的引擎想法（`docs/guide/zh/01-chat.md`，`timeline_sheet.dart`）。不要引入那 1.1 万行实验包。
8. **第一次打开问要不要把热闹收起来；首页可以是人，默认仍是要做的事。** `docs/guide/zh/10-settings.md`。

不要搬到 T3 上的：酒馆、门廊串门、鲸屿和星标编号、论坛、创意工坊、操控手机上别的 App、把 Linux 塞进手机、默认上传使用统计、本对话一律允许。

---

## 7. 安全短板复核

对照 [dsh-go.md](../agent-apps/dsh-go.md) 第「要避开的坑」。结论：没有一条在 `84ac21f` / `bb6cdc38` 上被修掉。有一条新产品行为，不要误当成批准卡会恢复。

| 旧问题 | 现在 | 依据 |
|---|---|---|
| 等审批只在内存里，重启变成中断 | 仍是这样。包的限制写明：检查点恢复策略和回合，不恢复待应答的承诺，也不会重问或重做 | 引擎 `packages/interaction/user-approval/README.md` Known Limitations，`bb6cdc38` |
| （新）可选的重启续跑 | 没有把批准卡找回来。它把被中断的回合收尾，给没做完的工具调用补上错误结果，再发一条用户消息让模型接着干。崩溃前最后一瞬间可能还没写下标记，那种回合不会续。子代理不续。默认不装，装上之后「停掉进程」也不等于结束工作 | 引擎 `packages/experimental/session-auto-resume/README.md`，`bb6cdc38` |
| 崩溃要区分「没开始」和「结果未知」 | 仍在，而且写进了给模型的两句说明 | 引擎 `packages/core/session/src/repair.ts` 约 33–35 行，`bb6cdc38` |
| 密钥明文文件，助手和人是同一个系统用户 | 仍是这样。POSIX 上权限过宽会拒绝加载，Windows 不检查。文档写明文件权限挡不住同用户的工具进程 | 引擎 `packages/credentials/credentials-local/README.md`；App 仍在 `docs/maintenance/runtime-invariants.md` §2 用这件事解释为什么界面路径不加确认，`84ac21f` |
| 能调本地接口的进程可以替用户点确认 | 仍被写成设计：给「没有 actor」的界面保存再加确认，挡不住持有凭据的本机进程 | 同上 §2 |
| 「本对话都允许」太宽，重启才失效 | 界面还在：一颗胶囊，点一下关，重启恢复询问。没有按工具或目标收窄 | `docs/guide/zh/01-chat.md`，`app/lib/ui/chat/widgets/auto_approve_pill.dart` |
| 自动审查可能放过危险操作 | 仍是实验，安装默认关。README 写明可能允许不安全的动作 | 引擎 `packages/experimental/auto-review/README.md` 开头，`bb6cdc38` |
| 匿名统计默认开 | 仍默认开。另外：Android 上即使关掉开关，每日前台活动仍会计数 | `app/lib/usage/usage_stats.dart` 文件头和状态默认值，`84ac21f` |
| 154 段上游补丁 | 还在，而且已经打在 `0.3.0-rc.1` 上 | `runtime/patches/series`，`runtime/build-runtime.sh`，`84ac21f` |

0.3 修过的是旁边的问题，不是上面这些：步骤开始前的异常不再弄丢待处理消息；提问卡提前关掉时，已经填的答案改存进草稿（引擎发布说明 `dsh-v0.3.0-rc.1`）。队列比 12 月初牢一点。批准卡的生命周期没有变成持久的。

Clio 仍应按旧报告做：待审批先落盘再等；工具先记下「开始」再执行；有副作用且结果未知的绝不自动重试；应答接口和工具进程分开认证；统计默认关。
