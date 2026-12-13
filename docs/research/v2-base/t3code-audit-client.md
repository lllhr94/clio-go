# 结论

电脑端的界面就是网页端。Electron 44 加载 `apps/web`，所谓改皮就是改这一份。基准是 `pingdotgg/t3code` 的 main，提交 `29ef2e201d4da42abc28dc7bf72fedfe54cc343c`（2026-12-13，克隆在仓库外的 `%TEMP%\grok-src\t3code-client`）。许可证是 MIT（`LICENSE`，版权 T3 Tools Inc.）。名字、标志、图标不能带走（`TRADEMARK.md`）。

只换颜色和字体，几天就能做完。打开之后仍是编码工作台：空首页写着 “What should we work on?”（`apps/web/src/components/NoProjectsHero.tsx`），助手正文是通栏文档，读屏名字是 “T3 Code”，旁边挂着 diff、终端、浏览器预览和拉取请求。

要改成有人味，得动对话、侧栏和输入栏的结构。这几个核心文件非空行合计约一万四千行，还要跟着每个 T3 桌面版合并。工作量和以后自己写一个小电脑端一样，都是几个月。手机已经定了 UIKit（ADR-0015），用不上这套 React Native。

Clio 的电脑端按确认稿自己画那几页。T3 客户端当交互参考：出字分块、列表跟底、插话、审批卡、颜色角色。手机手感参数仍见 `docs/research/t3code-mobile.md`（`6b1005d8`）；本提交核对过目录还在，输入框变形仍是 220 毫秒，手机跟底阈值仍是 0。

---

## 1. 网页和桌面是什么做的

网页包是 `@t3tools/web` 0.1.16（`apps/web/package.json`）。

| 层 | 用什么 | 在哪 |
| --- | --- | --- |
| 界面 | React | `apps/web/package.json` |
| 路由 | TanStack Router，一个文件一条路由 | `apps/web/src/routes/` |
| 服务端状态 | Effect Atom（`@effect/atom-react`） | `apps/web/src/state/` |
| 本机界面状态 | Zustand | `rightPanelStore.ts`、`composerDraftStore.ts`、`uiStateStore.ts` |
| 样式 | Tailwind CSS v4，颜色收成 CSS 变量 | `apps/web/src/index.css` |
| 控件底子 | Base UI（`@base-ui/react`） | 同上 `package.json` |
| 长列表 | `@legendapp/list` | `MessagesTimeline.tsx` |
| 输入框 | TipTap | `package.json` 里的 `@tiptap/*` |
| 拖拽排序 | `@dnd-kit` | `Sidebar.tsx` |
| 差异 | `@pierre/diffs` | `apps/web/src/components/diffs/` |
| 终端 | Ghostty 编成 WebAssembly | `apps/web/src/terminal/ghostty/` |
| 公式 | KaTeX | `package.json` |
| 文案 | `gt-react`，句子散在各个组件里 | 全目录的 `gt` / `msg` |
| 图标 | `lucide-react` | 各组件 |
| 动效 | 自己的 CSS 关键帧，加上浏览器的视图过渡。依赖里没有 Framer Motion 这一类动画库 | `index.css` |

桌面包是 `@t3tools/desktop`，Electron `44.10.1`（`apps/desktop/package.json`）。窗口用 `loadURL` 打开网页（`apps/desktop/src/window/DesktopWindow.ts`）。聊天、设置、右侧面板都画在网页里。Electron 这边多出来的是窗口、更新、钥匙串、Tailscale、SSH、内置浏览器预览、屏幕快照，以及「换一套前端」（`apps/desktop/src/app/DesktopCustomFrontend.ts`）。

三端共用连接层 `@t3tools/client-runtime`：连上之后走 WebSocket，地址带一次性票据 `wsTicket`（`packages/client-runtime/src/connection/supervisor.ts`，票据参数见 `packages/shared/src/observability.ts`）。

`apps/web/src/components/` 按目录的体量（含测试）：对话 `chat` 414 个文件，设置 269，文件预览 `files` 148，拉取请求 125，通用控件 `ui` 62，浏览器预览 `preview` 49，设备 `device` 35，侧栏 `sidebar` 33，差异 `diffs` 23，用量 `usage` 20，工作流 `workflows` 20。对话这一个目录就比 Clio 第一期要画的全部页面都大。

## 2. 每个页面在做什么

路由都在 `apps/web/src/routes/`。登录没过会先去 `/pair`（`_chat.tsx`）。

主界面是三块：左边线程列表（`Sidebar.tsx`，非空行约 4100），中间对话（`ChatView.tsx`，非空行约 4800；时间线 `MessagesTimeline.tsx`，非空行约 2300），右边可开关的面板（`RightPanelTabs.tsx`，非空行约 2000）。正文栏最宽 `46rem`（`index.css` 的 `--chat-content-max-width`），栏宽和陶土接近，周围仍是工具条。

| 界面 | 做什么 | 代码 |
| --- | --- | --- |
| 空首页 | 没有项目时问 “What should we work on?”，让人加项目或开一个不挂项目的线程 | `NoProjectsHero.tsx`；有项目时首页会自动开最近项目的草稿（`routes/_chat.index.tsx`） |
| 新线程草稿 | 大标题加项目选择，输入框在中间 | `chat/DraftHeroHeadline.tsx`，路由 `/` 和草稿路由 `_chat.draft.$draftId.tsx` |
| 线程列表 | 默认一条列表：置顶、正在干活、稍后（Snoozed）、已结束（Settled）。Labs 里打开 “Boring sidebar” 才按项目文件夹分组 | `Sidebar.tsx` 把 `folderGroups` 设成 `null` 就是默认；开关在 `settings/LabsSettingsPanel.tsx`；默认关，见 `packages/contracts/src/settings.ts` 的 `boringSidebarEnabled` |
| 对话 | 用户的话是右对齐气泡，最宽 80%，圆角，底色 `--message`。助手的话铺满栏宽，没有气泡，读屏标题写死 “T3 Code”，眼睛看不见这行字 | 气泡：`chat/TimelineUserMessageRow.tsx`。助手行：`chat/TimelineAssistantRows.tsx`。标题组件：`chat/TimelineRowParts.tsx` 的 `MessageAuthorHeading`，类名是 `sr-only` |
| 输入栏 | 底下一排：模型、力度、权限模式、分支、工作区。干活时空着可以停，有字默认插话（steer），按住修饰键改成排队 | `chat/ComposerFooterControls.tsx`、`chat/ComposerPrimaryActions.tsx`（`followUpBehavior` 默认 `"steer"`） |
| 排队条 | 排队的话可以改、可以提前插进去 | `chat/QueuedRunsControl.tsx` |
| 审批卡 | 时间线里一张卡：命令、改文件、读文件、应用权限。主按钮是批准和拒绝，菜单里还有「这次会话一直允许」 | `chat/TimelinePendingApprovalRow.tsx`、`chat/ComposerPendingApprovalActions.tsx` |
| 计划卡 | 模型交出的计划，折叠预览，可以存成工作区里的 Markdown | `chat/ProposedPlanCard.tsx` |
| 右侧面板 | 种类写死：diff、文件、单个文件、浏览器预览、手机模拟器、终端、拉取请求、子代理、议题、旁边再开一个线程、工作流 | `rightPanelStore.ts` 的 `RIGHT_PANEL_KINDS` |
| 终端 | 也能从底部抽屉打开 | 快捷键 `mod+j`，`packages/shared/src/keybindings.ts` |
| 差异 | 一轮改动的 diff | 面板 kind `"diff"`，组件在 `components/diffs/` |
| 浏览器预览 | 看助手起的网页 | `components/preview/`，桌面端用 Playwright 驱动（`apps/desktop/src/preview/`） |
| 设备面板 | 看 iOS 模拟器或 Android 模拟器的画面，能点 | `components/device/DevicePanel.tsx`，目标平台写在 `rightPanelStore.ts` 的 `DeviceTabTarget` |
| 用量 | 按提供商看花费、token、额度窗口，能切 24 小时到 90 天 | `routes/_chat.usage.tsx` → `components/usage/UsagePage.tsx`（这个文件一千五百行以上） |
| 拉取请求 / 议题 / 工作流 | 三块独立的工作页，盖在对话上面 | `_chat.pull-requests.tsx`、`_chat.issues.tsx`、`_chat.workflows.tsx` |
| 设置 | 左边导航分成偏好、Agents、Code、连接、更多。里面有提供商、工具、线程、浏览器、设备、定时任务、源码托管、worktree、密钥、实验功能 | `settings/settingsSearch.ts` 的 `ALL_SETTINGS_NAV_GROUPS`，各页路由 `_chat.settings.*.tsx` |
| 外观 | 换主题、浅色深色跟随系统、公式、面板动画时长、自定义 CSS、导入 VS Code 主题 | `routes/_chat.settings.appearance.tsx`，说明在 `docs/user/appearance.md` |
| 模型选择 | 输入栏里的选择器，可以一次选多个模型一起发 | `ComposerFooterControls.tsx` 的 `ComposerModelPicker`；多模型发送在 `chat/useMultipleModelSend.ts` |
| 附件 | 图片、视频、文件卡片，贴在用户气泡上；超长粘贴可以变成附件 | `TimelineUserMessageRow.tsx`、`components/media/` |
| 命令面板 | `mod+k` 打开，找命令和开新线程 | `shortcuts/commandPaletteCommands.ts` |
| 配对 / 欢迎 | 第一次进来配对；访客有单独入口 | `routes/pair.tsx`、`welcome.tsx`、`guest.tsx`、`connect.tsx` |
| 换前端 | 桌面菜单里可以指向另一份网页构建，窗口重载，已连上的环境还在 | `docs/user/custom-frontends.md`、`DesktopCustomFrontend.ts` |

侧栏行本身在 `components/sidebar/SidebarThreadRow.tsx`：标题、干活计时、置顶。没有助手头像，也没有「今天 / 昨天」这种生活分组。

## 3. 手机和远程

正式手机端是上架用的 React Native 应用，目录 `apps/mobile`。功能目录仍是：线程、首页、设置、用量、差异、终端、文件、拉取请求、议题、工作流、设备、预览、语音、快捷键（`apps/mobile/src/features/`）。另有一套不走 React Native、直接用 UIKit 的试验移植 `apps/mobile-nitro`。Clio 的 iPhone 已经决定用自己的 UIKit（ADR-0015），这两套都不是现成外壳。

网页带了一份「加到主屏幕」清单：`apps/web/public/manifest.webmanifest` 写了 `display: standalone`。仓库里的网页端没有注册 Service Worker（在 `apps/web` 里搜 `serviceWorker` 没有调用）。加到主屏幕之后，打开的仍是同一套要联网的工作台，离线打不开，也没有另一套手机布局。

远程：手机、浏览器、另一台桌面都连家里那台开着的主机。路线有官方中继 T3 Connect、局域网配对、Tailscale（`docs/user/remote-access.md`）。连上之后三端共用 `client-runtime` 的 WebSocket。T3 Connect 要登录他们的账号，手机关着时的推送也走他们的云。Clio 自己的私人网络和扫码配对不走这条（已有调研 `F:/work/Antigravity/grok-context/t3code-survey.md` 第 2 节，本审计只核对文档和连接层还在）。

手机上的手感（键盘不跳、输入框防抖动、跟底、玻璃、震动）仍以 `docs/research/t3code-mobile.md` 为准。本提交上核对过两处没变：输入框变形 `COMPOSER_TRANSITION_DURATION_MS = 220`（`apps/mobile/src/components/ComposerSurface.tsx`），列表跟底阈值 `THREAD_FEED_MAINTAIN_SCROLL_AT_END_THRESHOLD = 0`（`apps/mobile/src/features/threads/threadFeedEndFollow.ts`）。网页端的跟底阈值是 `1`（`MessagesTimeline.tsx` 的 `maintainScrollAtEndThreshold`），和手机不是同一个数。

## 4. 主题能换到哪一步

能换的，是颜色、字体、代码高亮、一张背景图、一段自定义 CSS。逻辑不动。

颜色收成 62 个角色：画布、表面、正文、强调、用户气泡（`messageSurface`）、侧栏、终端、报错（`packages/shared/src/themePalettes.ts` 的 `THEME_COLOR_ROLES`）。内置五套：`t3-chat`、`grove`、`ocean`、`ember`、`iris`。可以导入 T3 自己的主题 JSON，也可以导入 VS Code / Open VSX 的主题，语法色一起进来（`apps/web/src/vscodeThemeImport.ts`、`openVsxThemes.ts`，说明在 `docs/user/appearance.md`）。

自定义 CSS 跟主题存在一起。它会先过一遍，把会向外发请求的 `url()`、`@import` 剥掉（`apps/web/src/themeCss.ts` 开头的注释，以及 `applyThemeCss`）。文档建议用 `data-slot`、`data-chat-header` 这种属性来选元素，因为类名会随版本变。跑在本机、权限开到最大的代理，还可以直接发布一套环境主题，连着的网页和桌面会切过去（`docs/user/appearance.md` 的 “Ask an agent”）。

换不了的，是结构：

- 助手没有头像，也没有人设。那一行 “T3 Code” 只给读屏软件（`TimelineAssistantRows.tsx`）。
- 助手的话不是气泡。用户的话已经是气泡，所以「两边都是气泡」至少要把助手行重排。
- 首页、侧栏分组、输入栏底下一排芯片、右侧整列面板，都不是颜色。自定义 CSS 可以藏掉一些条，文档自己也说类名会变，藏错了用快捷键 `mod+alt+a` 换回内置主题。藏掉之后，数据仍是项目、线程、权限模式、worktree。
- 文案散落在几百个 `msg(...)` 里，没有一份「界面措辞」表可以整张替换。要改口吻，得改这些组件。

所以「不改逻辑只换皮」成立的范围，是配色和字体。有人味要的头像、人设、情绪、亲切句子、气泡、不像上班的首页，都在逻辑外面的结构里，主题系统够不到。

若只想把陶土的暖象牙和衬线字套到这套工作台上，动的是主题 JSON，外加一段 CSS 改正文字体。文件数是个位数。若要把首页、对话、侧栏改成确认稿那样，要动的是 `ChatView.tsx`、`MessagesTimeline.tsx`、`ChatMarkdown.tsx`、`Sidebar.tsx`、整组 `components/chat/Composer*`，再加设置导航和右侧面板的入口。这是上百个文件，而且和编码数据缠在一起。

## 5. 值得学的交互

这些是做法，搬到 UIKit 或以后的电脑端时自己写，不把 React 文件搬过来。

**出字。** 回复按空行切成一块一块（`chat/markdownStreamBlocks.ts` 的 `splitMarkdownBlocks`）。流式时只重画最后一块，前面的块解析结果留下缓存（`ChatMarkdown.tsx`：`streamingBlocks`，`cache={!props.isStreaming || index < blocks.length - 1}`）。新出现的块用 CSS 淡入 600 毫秒，而且只在第一次插进页面时淡；虚拟列表把一行卸掉再装上，不会把已经看过的字再淡一遍（`index.css` 里 `.chat-markdown[data-streaming]` 和 `@starting-style`）。系统开了减弱动态效果就不淡。Clio 的墨迹渗出仍按 ADR-0010 用自己的出字，但「只动最后一块、旧块不重播动画」这条应该照做。

**长列表跟底。** 时间线是 LegendList：`estimatedItemSize={90}`，开着跟底，阈值 `1`，用户还在看历史时用 `maintainVisibleContentPosition` 钉住正在看的内容（`MessagesTimeline.tsx` 约 1853–1894 行）。「回到底部」按钮的出现被延后 150 毫秒，免得切线程时闪一下（`chat/useTimelineFollow.ts` 里 `Debouncer` 的 `wait: 150`）。手机端阈值是 0，意思是只有真的贴底才重新跟。Clio 用自己的列表时，采用「上翻就停跟，贴底再跟，切页时按钮别闪」。

**插话、排队、停止。** 干活时默认动作是插话。修饰键（Mac 用 Command，别处用 Ctrl）按住发送，就改成排队（`ComposerPrimaryActions.tsx` 的 `resolveComposerDispatchMode`）。快捷键：输入框空着时 Escape 停止（`keybindings.ts` 的 `thread.stop`）；`mod+enter` 在干活时走另一种发送（`composer.sendAlternate`）；`mod+shift+enter` 把排队的那条提前插话。排队条可以改字（`QueuedRunsControl.tsx`）。这和 ADR-0011 的「默认插话、长按改排队、空着点停止」是同一套。Clio 的按钮文案用自己的「插话 / 排队」，电脑上用右键或快捷键，别照搬 T3 的图标密度。

**审批。** 一张卡写清要做什么，再给批准和拒绝（`TimelinePendingApprovalRow.tsx`）。Clio 要的是大白话加「好 / 不用」（确认稿 3.4），并且重启后还在等（ADR-0021）。卡的形状可以学，按钮和「重启就取消」不要学。

**快捷键。** 全部带 `when` 条件，终端获得焦点时不抢走对话的键（`packages/shared/src/keybindings.ts` 的 `DEFAULT_KEYBINDINGS`）。设置里可以改（`/settings/keybindings`）。Clio 电脑端以后做快捷键时，学这种「看现在焦点在哪」的写法，键位按自己的页面定。默认表里大量是终端、预览、模型、拉取请求，那些不用。

**省渲染。** 出字只重画最后一块；状态灯的动画是长停顿加很少几步，避免每一帧都重画（`index.css` 注释：duty-cycled，`--animate-status-pulse`）；右侧面板、草稿存在 Zustand，服务端投影走 Atom，避免整页跟着一条流式事件重渲染。手机端还有 React Compiler 覆盖率测试（`apps/mobile/src/reactCompilerCoverage.test.ts`）。Clio 的 120Hz 目标用自己的绘制，原则相同：流式更新别带动整页。

**主题沙箱。** 用户或代理写的 CSS 不能向外拉资源（`themeCss.ts`）。Clio 的主题包如果允许自定义样式，同样要挡外链。

## 6. 对照：Clio 要不要、怎么处理

| 界面 | Clio 要不要 | 处理 | 理由 |
| --- | --- | --- | --- |
| 线程列表 | 要，按助手和时间，置顶「进行中」和闲聊 | 重写 | T3 按干活 / 稍后 / 已结束，或按项目。没有助手头像 |
| 空首页 | 要一句欢迎 | 重写 | 现文案是开工问句，不是一位助手在等你 |
| 闲聊气泡 | 要 | 重写 | 只有用户消息是气泡；助手是通栏文档 |
| 正事纸面 | 要 | 学「通栏正文」，排版重写 | 栏宽思路接近陶土，字体、头像行、落款都没有 |
| 输入框 | 要，玻璃胶囊 | 重写外观；插话逻辑可学 | 底栏是模型、权限、分支、工作区 |
| 停止 / 插话 / 排队 | 要（ADR-0011） | 学交互，接到自己的事件 | 默认插话已经对齐 |
| 审批卡 | 要，两个字的按钮 | 学「一张卡说清要做什么」 | 文案是命令和文件；还要改成重启后继续等 |
| 计划卡 | 正事里长按看过程即可 | 不要常驻 | 它是把计划存进代码仓库 |
| diff / 终端 / 文件树 | 第二期才碰文件和命令 | 不要 | 第一期界面里不出现 |
| 浏览器预览 | 第二期 | 不要 | 桌面端还绑着 Playwright |
| 模拟器设备面板 | 不要 | 不要 | 给开发机看模拟器，不是个人助手 |
| 拉取请求、议题、工作流 | 不要 | 不要 | 编码协作，确认稿没有 |
| 多模型一起发 | 不要 | 不要 | 一位助手一个模型（确认稿 4.1） |
| 用量页 | 要，更好看（确认稿 3.10） | 学「额度一条、花费可切换天数」，页面重写 | 现在是提供商仪表盘，一千五百行以上 |
| 设置 | 要，少而静 | 重写 | 导航按 Agents / Code 分组，条目是提供商和 worktree |
| 模型选择 | 要，放在助手卡里 | 重写 | 不要钉在每条输入框底下 |
| 附件 | 要照片和文档 | 学限额和「长文变附件」，界面重写 | 呈现是文件卡，不是生活里的图片消息 |
| 语音输入 | 第一期要 | 不要搬这套 | 手机用系统 SpeechAnalyzer（ADR-0015） |
| 主题换色 | 要陶土，可换 | 学「颜色角色 + 挡外链的自定义样式」 | 换色变不成有人味 |
| 快捷键 | 电脑端以后要 | 学 `when` 条件 | 默认键位是给终端和预览的 |
| 出字和虚拟列表 | 要 | 学分块和跟底，自己画 | 手机是 UIKit，不是 LegendList |
| 命令面板 | 电脑端可以有一个安静的 | 重写 | 现在塞满编码命令 |
| 配对 | 要自己的扫码 | 学「一次有效、设备可移除」 | 不用 T3 Connect 账号和他们的云 |
| 右侧面板这一整列 | 不要 | 不要 | Clio 宽屏是会话卡片（ADR-0012），不是 IDE 分栏 |
| 自定义前端 | 说明桌面可以整页替换 | 不要当成改皮的捷径 | 换上去的页面仍要会说 T3 的桌面桥和接口（`custom-frontends.md`） |
| 正文里的小应用 | 要（ADR-0018） | 学隔离和消息桥，Swift 重写 | 已有结论：JS 中继可改编，界面按陶土 |

「直接复用」一列是空的。网页端是 React，手机端是另一套 React Native，Clio 的 iPhone 是 UIKit。能直接改编的是几乎不带界面的桥（MCP 小应用的中继页，见 ADR-0018 和已有服务端调研），不在这次的客户端壳里。

## 7. 两种做法的工作量

**电脑端直接改 T3 客户端的皮。**

- 只换颜色、字体、背景：大约一个人几天。改主题 JSON 和一段 CSS（`docs/user/appearance.md`）。商标得换成自己的。做完仍是编码工作台。
- 用 CSS 把右侧面板和输入栏芯片藏起来：大约一两周能藏住一部分。点一下设置、命令面板、快捷键还会露出来。类名一升级就破。藏不住「线程属于项目」这套数据。
- 把对话、侧栏、首页改到确认稿那样，并藏住编码入口：核心四个文件非空行约 1.4 万（`ChatView.tsx`、`Sidebar.tsx`、`MessagesTimeline.tsx`、`ChatMarkdown.tsx`），周围还有输入栏、设置、右侧面板。按一个人算是几个月。桌面每更新一版还要按 `docs/user/custom-frontends.md` 把分叉 rebase 回对应标签，否则桌面桥对不上。连上的仍是 T3 的编排接口，对不上 Clio 自己的事件表（ADR-0021）。

**自己写电脑端。**

确认稿把 Windows 放在第二期，ADR-0015 也写了到时用同一组样例比技术，大脑和通信格式不用改。要画的是闲聊、正事、侧栏、设置、用量、审批、附件。比 T3 的 `components/` 少一个数量级。量级同样是几个月，但是做完就是 Clio 的页面，不用养一个编码 IDE，也不用跟 T3 的每周界面合并。

两边都不是「这个周末换个主题」。差别是：改皮的几个月花在删和藏，自己写的几个月花在确认稿已经定下来的那几页。手机端不参加这个选择，ADR-0015 已经否掉 React Native。

## 8. 工作属性重的地方，换成生活里的样子

这些是打开就能感到「在上班」的元素。Clio 第一期不显示它们。正事会话里如果以后要看过程，按确认稿 3.4 长按再展开，用大白话，不把原控件搬上来。

| 元素 | 在哪 | 生活化的版本 |
| --- | --- | --- |
| 空首页 “What should we work on?” | `NoProjectsHero.tsx` | 一位助手的头像和一句短问候，底下就是输入框 |
| 读屏名 “T3 Code” | `TimelineAssistantRows.tsx` | 该助手的名字。眼睛能看见的是头像加名字，闲聊挂在一组的第一条旁边 |
| 助手通栏、没有人设 | 同上 | 闲聊改成短气泡；正事仍铺在纸面上，但署名是这位助手 |
| 侧栏的干活 / 稍后 / 已结束，或按项目 | `Sidebar.tsx`、`LabsSettingsPanel.tsx` | 按 ADR-0010：闲聊一组，进行中置顶，其余今天、昨天、本周 |
| 输入栏的模型、力度、权限、分支、工作区 | `ComposerFooterControls.tsx` | 胶囊里只留加号和发送。模型在助手卡里选 |
| 权限模式、Full access | 设置和审批卡 | 不出现。要你点头的事用「好 / 不用」 |
| diff、终端、文件树 | `rightPanelStore.ts`、`components/diffs`、`terminal/ghostty` | 第一期没有。第二期的改动收成一行足迹，长按再看 |
| 浏览器预览、模拟器 | `components/preview`、`components/device` | 不放进个人助手 |
| 拉取请求、议题、工作流三页 | `routes/_chat.pull-requests.tsx` 等 | 没有这些入口 |
| 计划卡存进仓库 | `ProposedPlanCard.tsx` | 助手用平常的话说下一步。要看草稿再长按 |
| 审批卡上的 Command / File change | `TimelinePendingApprovalRow.tsx` | 「要删掉 build 文件夹」这种句子，两个按钮 |
| 用量仪表盘 | `UsagePage.tsx` | 设置里一句人话，每家额度一行细条（确认稿 3.10） |
| 设置分组 Agents、Code | `settingsSearch.ts` | 外观、助手、用量、设备。提供商和 worktree 不进第一期 |
| 命令面板里的终端、预览、模型跳转 | `keybindings.ts` | 电脑上以后可以留「新对话、搜索、设置」。其余不注册 |
| 多模型发送 | `useMultipleModelSend.ts` | 不出现 |
| 线程属于 Git 项目 | 首页和侧栏 | 会话属于一位助手。节点只在标题后加一枚小图标（ADR-0010） |

商标跟着一起换：界面文字、图标、关于页里的产品名都换成 Clio 自己的（`TRADEMARK.md`）。只写一句「界面参考了 T3 Code 的交互」可以，产品不能叫 T3。

## 9. 和已有决定怎么接

- 手机：继续 UIKit（ADR-0015）。T3 的 `apps/mobile` 只提供手感参数，参数表在 `docs/research/t3code-mobile.md`。
- 电脑：第二期再定技术（ADR-0015、确认稿 4.11）。本审计的结论是，到那时不要从「给 T3 网页端换皮」起步。
- 事件：大脑用自己的序号和回执（ADR-0021）。T3 客户端认的是它自己的 WebSocket 方法，不能原样接上 Clio 的大脑。
- 正文里的按钮和隔离小应用：学 T3 的宿主隔离，画在 Swift 里（ADR-0018）。那是桥，不是把这个客户端壳拿来用。
- 服务端能学的事件表、额度和红线，仍以 `F:/work/Antigravity/grok-context/t3code-survey.md` 为准。本文件只回答客户端能不能改成 Clio。
