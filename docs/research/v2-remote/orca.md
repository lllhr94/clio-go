# Orca 调研

> 源码：浅克隆到 `%TEMP%\grok-src\orca`（本机 `C:\Users\39396\AppData\Local\Temp\grok-src\orca`），main `e149385955e91d90c03c6621968f66bbffe2a8db`（2026-12-13）。同日桌面发布标签是 `v1.4.309`；这份源码的 `package.json` 仍写 `1.4.214`，下面以这次提交为准。
> 官网 [orca.dev](https://orca.dev/docs)，仓库 [stablyai/orca](https://github.com/stablyai/orca/tree/e149385955e91d90c03c6621968f66bbffe2a8db)。

**结论：**

1. Orca（[stablyai/orca](https://github.com/stablyai/orca/tree/e149385955e91d90c03c6621968f66bbffe2a8db) `e149385`，MIT）是给会写代码的人用的桌面 IDE：每个任务一个 git worktree、一个 agent 终端、一个浏览器，订阅自己带。
2. 和 Clio 重合的是常开机器拥有会话，手机只是界面。默认 WebSocket 端口 6768，可走 Tailscale 或局域网，也可走官方 Relay。
3. 手机可以同时挂多台主机。它没有「同一时刻只有一个主节点、旧主自动让位」。
4. 编排学思路：Run 只是邮箱，Task 依赖齐了才 ready，Dispatch 才是一次尝试，完成必须带 task id 和 dispatch id（[`orchestration-records.ts`](https://github.com/stablyai/orca/blob/e149385955e91d90c03c6621968f66bbffe2a8db/src/main/runtime/orchestration/db/orchestration-records.ts)、[`task-store.ts`](https://github.com/stablyai/orca/blob/e149385955e91d90c03c6621968f66bbffe2a8db/src/main/runtime/orchestration/db/tasks/task-store.ts)）。
5. 计算机操作读辅助功能树；macOS 可以不抢窗口、不挪真鼠标（[`BackgroundInputTransport.swift`](https://github.com/stablyai/orca/blob/e149385955e91d90c03c6621968f66bbffe2a8db/native/computer-use-macos/Sources/OrcaComputerUseMacOSCore/BackgroundInputTransport.swift)）。Clio 第一期不做。
6. 壳是 Electron 45，终端在单独守护进程里。有人报光应用大约 1 GB。16 GB 的 Mac mini 不要学这层壳。
7. MIT 可以改编并致谢，但没有一块能单独摘下来当库用。

同名要躲开的：Linux 上的 GNOME Orca 屏幕阅读器（他们自己的 CLI 说明写了，裸命令 `orca` 在 Linux 会开到读屏）；Homebrew 里 Plotly 的 `orca` cask（他们 README 要求用全名 `stablyai/orca/orca`）。本报告只看 stablyai 这家。

---

## 1. 理念和定位

官网写得很直：[What is Orca?](https://orca.dev/docs)。它要解决的是「好几个编码 agent 并排干活」：不用在同一个检出上 stash、来回换分支。每个任务自带 worktree、终端和浏览器标签。人还是要看 diff、在意提交。它明确说自己不是模型、不是 git 的替代品、也不卖托管 VPS。远程算力用你自己的机器或云账号。

和另外三家比，差在「谁是产品中心」：

| | 产品中心 | 任务怎么隔开 | 手机是什么 |
| --- | --- | --- | --- |
| **Orca** | 桌面 IDE。worktree 是默认，不是可选项 | 每个任务一个 `git worktree`，[文档](https://orca.dev/docs/model/worktrees) | 伴侣。会话在桌面或 Remote Orca Server 上，[手机文档](https://orca.dev/docs/mobile) |
| **T3 Code** | 编码 agent 的控制面：线程、审批、提交 | worktree 按线程可选，不是每条任务强制一份检出 | 正式客户端，和桌面同一套产品（见本仓库 `docs/research/t3code-mobile.md`） |
| **Paseo** | 一台自管的 daemon。桌面、网页、手机、CLI 都是它的客户端（[Workspaces](https://paseo.sh/docs/workspaces)） | worktree 是隔离方式之一，也可以直接用项目目录（[Git worktrees](https://paseo.sh/docs/worktrees)） | 连到 daemon 的客户端 |
| **Alma** | 个人助手。电脑上的 Alma 才是助手本体 | 工作区用来分组项目，不是「一个编码任务一份检出」 | 电脑的遥控器，离了电脑就不能当助手用（见本仓库 `docs/research/alma.md`） |

Orca 和 Clio 不是同一类产品。Clio 要的是家里那台 Mac mini 上的个人助手，好看、有人味、自己掌控。Orca 要的是程序员把已经买的 Claude Code / Codex 铺开。能借鉴的是「会话归哪台机器、手机怎么连、多个 agent 怎么互不踩脚」，不是它的 IDE 外观。

---

## 2. 架构

### 桌面端技术栈

Electron `45.6.1`，electron-vite，React 19，Zustand，Tailwind 4，Radix，Monaco，xterm 6（带 WebGL）。Node 24，pnpm。依赖里直接挂了 `@anthropic-ai/claude-agent-sdk` `0.3.330`、`node-pty`、`ssh2`、`ws`、`tweetnacl`（[`package.json`](https://github.com/stablyai/orca/blob/e149385955e91d90c03c6621968f66bbffe2a8db/package.json)）。进程还是 Electron 那三块：主进程、preload、渲染进程。渲染进程走桥，不拿 Node。

手机在同一仓库的 `mobile/`：Expo `~58`、React Native `0.88.1`。终端画在 WebView 里的 xterm，不是再写一套原生终端。

### 多个 agent 怎么起、怎么管

两条路，起不了结构化会话就退回终端。未知的主机能力也退回终端（[`agent-launch-support-place.ts`](https://github.com/stablyai/orca/blob/e149385955e91d90c03c6621968f66bbffe2a8db/src/main/agent-launch/agent-launch-support-place.ts) 第 21 行注释）。

- **终端路：** 任意能在终端里跑的 CLI。伪终端不放在窗口进程里，而在单独的终端守护进程（orcad）里，用 `node-pty`。`orca serve --supervise` 明文写了：没有这个守护进程就不启动，因为进程外的终端挺不过一次重启（[`serve.ts`](https://github.com/stablyai/orca/blob/e149385955e91d90c03c6621968f66bbffe2a8db/src/cli/specs/serve.ts)）。守护进程用 Unix socket 加令牌文件跟主进程说话（[`daemon-launched-child-spawn.ts`](https://github.com/stablyai/orca/blob/e149385955e91d90c03c6621968f66bbffe2a8db/src/main/daemon/launch/daemon-launched-child-spawn.ts)）。
- **结构化聊天路：** Claude 走官方 Agent SDK；Codex 有自己的 structured session（连它的 app-server）；Pi 走 RPC；Grok、OpenCode、Gemini、Cursor、Copilot、Antigravity 等走 ACP（[`acp-launch-registry.ts`](https://github.com/stablyai/orca/blob/e149385955e91d90c03c6621968f66bbffe2a8db/src/main/acp/launch/acp-launch-registry.ts)、[`structured-agent-runtime-metadata.ts`](https://github.com/stablyai/orca/blob/e149385955e91d90c03c6621968f66bbffe2a8db/src/main/runtime/agent-session/installation/structured-agent-runtime-metadata.ts)）。聊天是同一条会话的另一种看法，不是再偷偷起一个 agent。

**Worktree：** 真 `git worktree`。每个仓库有一个 base ref（通常 `origin/main`），每个任务有自己的起点、分支和磁盘目录。创建对话框马上关上，`git fetch` 和 `git worktree add` 在后台跑，不把你从当前任务拽走。删掉时目录和分支一起删，删不干净就留在列表里让你重试（[Worktrees](https://orca.dev/docs/model/worktrees)）。

仓库大约 4.6 万个文件。这是一个天天往上堆功能的单体，不是一组可替换的库。

### 编排模型

文档标成实验功能，还写了：设置里的编排面板和开关暂时打不开，CLI 仍连着正在跑的运行时（[Orchestration](https://orca.dev/docs/cli/orchestration)）。源码里的模型比面板完整。

状态和邮件类型在 [`orchestration-records.ts`](https://github.com/stablyai/orca/blob/e149385955e91d90c03c6621968f66bbffe2a8db/src/main/runtime/orchestration/db/orchestration-records.ts)：

- **Run：** 一块耐久的命名空间加收件箱。它不排班、不给人找机器。
- **Task：** `pending` → 依赖齐了变 `ready` → 有人领了变 `dispatched` → `completed` / `failed` / `blocked`。
- **Dispatch：** 这个 Task 在某一块终端上的一次尝试。`worker_done` 以这次 Dispatch 为准。状态还有 `circuit_broken`。
- **信：** `status`、`dispatch`、`worker_done`、`escalation`、`question`、`decision_gate`、`heartbeat` 等。协调者被信叫醒，不要往别人的终端里打字。给 shell 用的是另一条命令。
- **决策闸门：** 协调者挂在 Task 上的一道题。先写下的答案算数；再写同一个答案当作没发生；写不一样的答案报 `answer_conflict`（[`decision-gate-store.ts`](https://github.com/stablyai/orca/blob/e149385955e91d90c03c6621968f66bbffe2a8db/src/main/runtime/orchestration/db/decision-gates/decision-gate-store.ts) 第 126–149 行）。闸门解开后，要是 Task 还堵在 `blocked` 且没有别的闸门，依赖没齐就退回 `pending`，齐了就变 `ready`。
- **依赖：** Task 完成时，在同一笔事务里把「只等它」的下游从 `pending` 推到 `ready`（[`task-store.ts`](https://github.com/stablyai/orca/blob/e149385955e91d90c03c6621968f66bbffe2a8db/src/main/runtime/orchestration/db/tasks/task-store.ts) 的 `promoteReadyTasks`）。
- **工人还活着就不许改状态。** 有监督中的 Dispatch 时，Task 不能被重开或硬改（[`task-status-transition.ts`](https://github.com/stablyai/orca/blob/e149385955e91d90c03c6621968f66bbffe2a8db/src/main/runtime/orchestration/db/tasks/task-status-transition.ts)）。工人回报必须带 task id 和 dispatch id，免得旧的重试把另一次尝试结掉。
- **提问和闸门是两回事。** 工人问协调者用 `ask`，问完就结束这一轮，答案以信的形式回来。闸门是协调者事先埋在任务图上的阻塞点。
- **权限：** 工人停在批准框上时，默认只有人能批。设置打开之后，协调者也可以批，人和协调者谁先答谁算。干活的那台机器用它自己的设置。
- **收尾分三档。** Settled 是这次尝试有了结果。Ended 是会话睡着了，记录还在，有条件还能接着说。Destroyed 要有进程已经没了的证据。超时和沉默不算退出。`worker-abandon` 只是把这次委派圈起来，不杀进程。

嵌套工人默认深度 4。可以派到另一台已配对的机器上，之后用 Dispatch id 找人，不用每次重报机器名。

这套状态机写得很小心，产品表面还不稳定。Clio 要学的是这几条规矩，不是去调用他们的 CLI。

### 计算机操作

`orca computer` 让 agent 看本机别的桌面程序：列出应用、读辅助功能树、点击、输入、滚动、截图。Node 侧边进程收方法名，再交给当前平台的实现（[`computer-sidecar.ts`](https://github.com/stablyai/orca/blob/e149385955e91d90c03c6621968f66bbffe2a8db/src/main/computer/computer-sidecar.ts)）。动作之后默认只回树上变了的行。

三套原生桥，协议一样，实现各写各的：

- **macOS：** Swift。辅助功能（AX）认控件。后台输入专门保证：打到某一个窗口上，不激活那个应用、不把它抬到前面、不改用户当前的按键窗口、不挪真鼠标（[`BackgroundInputTransport.swift`](https://github.com/stablyai/orca/blob/e149385955e91d90c03c6621968f66bbffe2a8db/native/computer-use-macos/Sources/OrcaComputerUseMacOSCore/BackgroundInputTransport.swift) 开头）。WebKit 内容对「窗口不是按键窗口」的第一下点击会丢掉，所以这种点击会短暂把该窗口当成按键窗口。用到了私有符号，缺符号就报不可用。
- **Linux：** 一个小 Python 进程，走 AT-SPI，读一份 JSON 操作、打一份 JSON 回去（[`runtime.py`](https://github.com/stablyai/orca/blob/e149385955e91d90c03c6621968f66bbffe2a8db/native/computer-use-linux/runtime.py)）。
- **Windows：** PowerShell 加 UI Automation（[`runtime.ps1`](https://github.com/stablyai/orca/blob/e149385955e91d90c03c6621968f66bbffe2a8db/native/computer-use-windows/runtime.ps1)）。

文档标成 Beta，要辅助功能权限；macOS 还要屏幕录制。配对过来的客户端默认不能开「操控这台电脑的桌面」，除非 `orca serve --grant-desktop-control`。但文档同时写了：这台机器上任何一个有终端的人都能做，而配对的客户端可以开终端（[`serve.ts`](https://github.com/stablyai/orca/blob/e149385955e91d90c03c6621968f66bbffe2a8db/src/cli/specs/serve.ts)）。所以那个开关挡的是「直接调 computer 命令」，挡不住「先开一个终端再自己动手」。

---

## 3. 远程

四种跑法，写在 [Ways to run Orca](https://orca.dev/docs/ways-to-run)。可以混在同一次安装里。

| 跑法 | 文件和 agent 在哪 | 界面在哪 | 断线之后 |
| --- | --- | --- | --- |
| 本机 | 这台桌面 | 同一台 | 窗口和算力在一起 |
| SSH | 你 SSH 过去的那台。第一次连上时，Orca 用你的 SSH 在对面装一个它自己的托管服务 | 留在笔记本电脑上。编辑器、diff、浏览器还是本地的感觉 | agent 留在对面接着跑，笔记本再连上 |
| Remote Orca Server | 对面那台正在跑 Orca 桌面或 `orca serve` 的机器。它拥有项目、worktree、终端、账号和会话 | 笔记本、浏览器、手机都是客户端 | 会话状态整份在服务器上 |
| Cloud VM | 每个 worktree 按仓库里的 `orca.yaml` 现开一台沙箱（你自己的 Vercel / Fly / Modal / Docker / SSH） | 连回去的方式是配对 URL 或 SSH | 实验功能。挂起时先把打开的面板睡掉 |

SSH 和「整台运行时」不要当成一种东西。SSH 是笔记本上的 Orca 去远处干活，一台笔记本开很多盒子。Remote Server 是远处那台机器才是主人，很多客户端来看同一份会话。Clio 说的「Mac mini 是主节点，Windows 和手机是客户端」接近第二种。NAS 若只是「某个仓库在那边编译」，更接近 SSH，不是第二个大脑。

**怎么连。** 运行时开 WebSocket。默认端口 `6768`（[`runtime-rpc-pairing-types.ts`](https://github.com/stablyai/orca/blob/e149385955e91d90c03c6621968f66bbffe2a8db/src/main/runtime/rpc/server/runtime-rpc-pairing-types.ts) 第 23–26 行）。没配对的桌面只听回环地址；`orca serve` 才按你给的地址暴露出去。它接受本机、局域网和 Tailscale；公网要显式允许，也可以一律拒绝。应用层在普通 WebSocket 上用 tweetnacl 的 box 做 ECDH，公钥放进配对二维码（[`e2ee-keypair.ts`](https://github.com/stablyai/orca/blob/e149385955e91d90c03c6621968f66bbffe2a8db/src/main/runtime/rpc/server/pairing/e2ee-keypair.ts)）。同一份用户数据上已经有一个 Orca 在服务时，第二个 `serve` 直接退出，不启动。

**官方 Relay** 是他们的登录服务，要登录 Orca 账号，走他们的域名（文档里写了 `login.onorca.dev`、`relay.onorca.dev`）。只有出站 443，不用在路由器上开端口。局域网或 Tailscale 可以不登录、不走 Relay。手机关桌面应用，直连会断，直到你再打开；Relay 跟着桌面那条 Relay 连接走。

**手机。** iOS App Store 和 Google Play 都有，文档标 Beta；安卓还有仓库里的 APK。配对码当秘密。现在的桌面界面：给手机的码大约 10 分钟，给运行时客户端的大约 1 小时。码过期不影响已经配上的设备，设备令牌一直有效，直到你在主机上删掉那一台。吊销要在主机上做，只在手机里删掉主机不算。丢手机时，Orca 的吊销不会远程清掉手机上已经存下的文件和剪贴板。桌面打不开时，聊天发送会在手机上排队，连上再按顺序发出。手机把所有已连接的桌面和远程服务器列在一起，新建工作区时若有多台，先问你建在哪一台。这是「多台同时在线」，不是 Clio 要的「点一下切换，旧主让位」。

**无头。** macOS 上普通的 `orca serve` 仍是 Electron，需要有人登录的图形会话。SSH 进去、面前没有登录会话时，要设 `ORCA_SERVE_RUNTIME=orcad` 改跑 Node 服务器，那样没有应用内更新。Linux 上可以用 systemd 监管；监管模式下终端必须在守护进程里。Linux 还能给每个终端加进程数和内存上限（systemd 用户 scope）；macOS 和 Windows 没有这道上限（[`serve.ts`](https://github.com/stablyai/orca/blob/e149385955e91d90c03c6621968f66bbffe2a8db/src/cli/specs/serve.ts)）。终端宿主意外停掉之后，恢复出来的会话先睡着，等你打开再醒，避免一口气全拉起来。

Cloud VM 在设置里叫实验功能。Orca 不卖机器，它只跑你写的创建、挂起、恢复、销毁脚本。

---

## 4. 功能一行表

| 功能 | 做什么 | 做得好不好 | Clio 要不要学 |
| --- | --- | --- | --- |
| 并行 worktree | 每个任务一份真实检出和分支 | 隔离这件事做得清楚，后台创建也不抢当前画面 | 要学。编码任务默认隔开 |
| 任意 CLI agent | 终端里能跑的 agent 就能挂上 | 覆盖面大，质量取决于那家 CLI | 学「退回终端」这条后路，不必做成长长的适配清单 |
| 结构化聊天 | Claude SDK、Codex、Pi、ACP 把同一条会话画成对话 | 和终端是一种会话的两种看法，这点对 | 要学这个关系。SDK 用官方的，不搬他们的包装 |
| 聊天 / 终端切换 | 一条会话在两种界面间换，不另起一个 agent | 文档和启动代码都按「不行就退回终端」写 | 要学 |
| 编排 | Run、Task、Dispatch、信、工人回报 | 状态机严，面板却暂时没了，还标着实验 | 学规矩，不把他们的 CLI 当依赖 |
| 提问和决策闸门 | 工人提问走信；闸门先答的算数 | 两件事分开，避免和终端里的提问打架 | 要学 |
| 计算机操作 | 读辅助功能树去点别的程序，尽量不抢焦点 | macOS 实现认真，但是私有 API，而且「能开终端就能绕过开关」 | 第一期不学。以后只学「别抢用户的鼠标」这个原则 |
| 内置浏览器 | 每个 worktree 自己的浏览器标签 | 和任务绑在一起，比另开 Chrome 好找 | 有预览需求再考虑，不要先做设计模式 |
| Design Mode | 点页面元素，把 HTML、样式、选择器交给 agent | 对改界面的人有用 | 不学。Clio 不是 IDE |
| Remote Orca Server | 一台常开的 Orca 拥有会话，别的设备来看 | 和「主节点 + 客户端」最像 | 要学角色划分，不学 Electron 服务器 |
| SSH worktree | 笔记本当界面，远处跑 git 和 agent | 和「整台运行时」分得干净 | 要学这道分界。NAS 若只是编译机，用这种，不要当成第二个大脑 |
| Cloud VM | 每个任务按配方开一台用完即抛的沙箱 | 实验功能，账单在你自己的云上 | 不学。家里已经有常开的 mini |
| 手机伴侣 | 看状态、回一句、看 diff、暂存和提交 | Beta。主机仍是真相 | 学「手机是遥控器、断线排队、单台吊销」 |
| 官方 Relay | 没有公网地址时，经他们的登录服务把手机和桌面接上 | 省掉端口转发，但账号和域名是他们的 | 不学。Clio 已定 Headscale，不要再加一家云中继 |
| Bots | Slack、Linear、GitHub 上 @ 一个机器人，回来是一个 PR；灵魂和记忆是 Markdown | 产品完整，也把范围拉得很大 | 不学。个人助手不需要一套对外机器人 |
| 审 diff | 对着起点看 diff，在改过的行上写批注，再送回 agent | 和「人还要看 diff」的定位一致 | 编码结果要给人看时再学「批注落在行上」 |
| Git 托管 | PR、检查、Issue、GitHub Projects 看板拖卡片写回状态 | 深，也重 | 不学进第一期 |
| CLI | agent 用 `orca` 建 worktree、读终端、开浏览器、排自动化 | 和界面同一套运行时，这点好 | 学「agent 调用的就是你自己用的那套」，命令面不要照抄 |
| 插件 | 主题、语言、面板，点一下安装 | 又一块生态 | 不学。Clio 第一期主题是数据，不是插件市场 |
| 分屏 | agent、终端、浏览器、diff 拼在一个任务里 | 适合写代码时并排看 | 界面可以留「并排」，不要做成 IDE 布局 |
| 听写 | 快捷键说话，打进提示或终端 | 手机上 iOS 26 可以本机识别，否则回到电脑 | 以后做语音再看，现在不学 |
| 用量和多账号 | 看额度、重置时间，切换账号不用登出 | 对「订阅是自己的」有用 | 可学「把真实账号和剩余额度写出来」 |
| 定时自动化 | 夜里跑一遍、PR 打开时跑一遍 | 和 Bots 绑在一起 | 有日程再学「失败了要来找人」，不学整套触发器 |
| 模拟器 | 旁边开 iOS / 安卓模拟器，让 agent 自己点 | 对做 App 的人有用 | 不学 |
| 终端守护进程 | 终端进程和窗口分开，界面重启终端还在 | 方向对。macOS 没有按终端封内存 | 要学「大脑进程和界面进程分开」。内存上限得自己做 |

---

## 5. 界面和体验

桌面是左侧一列 worktree，右边把终端、diff、浏览器拆成格子。官方图说的就是这个（[What is Orca?](https://orca.dev/docs)）。卡片可以在「少信息」和「盯着 PR」两种之间换。创建进行中，侧栏是一行进度，你可以换到别的任务，创建完也不会把你拽回去。失败就停在那一块上，带重试。

终端是 xterm，主题可以从 Ghostty 或 Kitty 的配置导进来，不是把 Ghostty 嵌进来当终端引擎（`src/shared/terminal-themes/`）。编辑器是 Monaco。跳转用一个快捷键跨仓库、跨主机找工作区和标签。终端里印出来的 `task_...` 可以点，点了去问运行时这条任务现在的 Dispatch，并把那块终端拉到前面，任务在远处或 SSH 上也一样。

手机（[Mobile companion](https://orca.dev/docs/mobile)）：

- 工作区一行一个状态：在干、干完了、等你输入。标签侧栏再分成要你处理、正在干、闲着。
- SSH 上的工作区用和桌面同一套说法显示那台机器还在不在。
- 聊天里可以 @ 文件、用各家自己的斜杠命令、贴照片、按住说话。模型是一颗胶囊，点开就换，不用掉进原始终端。
- 终端底下有一排手机键盘不好按的键：Tab、Shift+Tab，以及 Shift / Ctrl / Alt 锁。可以「智能条」发 agent 动作，或「实时」一个字一个字送进终端。
- 字号 50%–200%，捏合缩放会吸到同一组档位，只影响这台手机。预测回显可关、自动或常开，专门对付延迟高的连接。自动纠正默认关掉，免得系统改写命令。
- iPad 上主机列表留在侧栏，草稿在列表和会话之间还在。
- 桌面被手机开着浏览器时，桌面有一条「全部拿回来」。

这些细节里，Clio 用得上的是分组（要你处理的放前面）、断线不丢正在打的字、以及「状态用词桌面和手机同一套」。用不上的是终端快捷键条、PR 面板和模拟器。

---

## 6. 许可证、活跃度、社区

**许可证。** [LICENSE](https://github.com/stablyai/orca/blob/e149385955e91d90c03c6621968f66bbffe2a8db/LICENSE) 是 MIT，版权 2026 Lovecast Inc.（文档页脚写 Lovecast Inc. d/b/a Stably AI）。不是 GPL / AGPL。改编要留版权声明，并在 README 致谢。没有看到单独的商标文件；名字、图标仍然是他们的，不要拿去当 Clio 的牌子。

**活跃度。** 仓库 2026-03-17 建的。GitHub API 在 2026-12-13 读到大约 17.9 万 star、1.15 万 fork、1.26 万条未关 issue。主题里有 `yc-backed`。发布很密：12 月 11 日到 13 日就有 `v1.4.305` 到 `v1.4.309`。README 自己说功能列表永远落后于更新日志。这种速度的好处是远程和手机在往前长，坏处是实验开关会消失、文档和 `package.json` 版本会对不齐。

**社区里能当证据的评价。** [issue #42961](https://github.com/stablyai/orca/issues/42961)（2026-11）有人每天用它当 Claude Code 和 Codex 的枢纽，试过 Herdr、Paseo 和 T3 Code 之后还留着，理由是项目分开和远程运行时。同一个人写：Mac 上光 Orca 大约 1.0 GB、13 个进程，agent 还没算进去。维护者回复不会整份改写成 Rust。编排文档自己承认面板暂时不可用。远程服务器和手机都标着 Beta。所以口碑是「并排干活和远程留得住人」，不是「轻、稳、收得住」。

---

## 7. 对 Clio 的启发

Clio 已定：Mac mini（16 GB）是唯一主节点，人点了才切换，旧主让位；NAS 存数据和备份，兼备用节点；香港 VPS 跑 Headscale，兼备用节点；Windows、iPhone、以后的安卓是客户端。大脑是 TypeScript，去驱动官方 CLI。Orca 对得上的是「主节点拥有会话」这一段，对不上的是 IDE、多主同时在线、以及 Electron。

**值得学**

1. **会话归机器，界面归客户端。** Mac mini 上的大脑进程要能在没有窗口时活着（他们的 orcad / `orca serve`）。Windows 和手机只连过来看和答。关窗口不应该把正在跑的 agent 一起杀掉。
2. **两种远程不要并成一种「节点」。** 整台运行时（主节点）和「SSH 到一台机器上干一件事」是两套所有权。NAS 当备用主节点时，要整份接过会话；NAS 若只是某次编译的地方，就不要让它变成第二个大脑。
3. **配对：码短命，令牌长命，能单台吊销。** 没配对之前只听本机。丢了的那台在主机上删，不要只在手机里忘掉。断线时把还没发出去的回复排好队。状态用词各端一致，等你处理的放最前。
4. **编码任务默认一个 worktree。** 创建放后台，不要把人从正在看的那条对话拽走。多个官方 CLI 并排时，靠这个不互相踩文件。
5. **编排的几条硬规矩。** 收件箱不负责排班。任务有依赖，依赖齐了才可领。一次尝试有自己的 id，做完两个 id 都要带上。提问走信，不要往另一个 agent 的终端里打字。闸门先答的算数。没有进程已退出的证据，就不要把它记成死了。
6. **聊天是视图，终端是退路。** 结构化会话起不来，就退回那家自己的 CLI，而不是假装还有一个隐藏的大脑。
7. **大脑进程和界面进程分开，并且自己封内存。** 他们只在 Linux 上做了每个终端的内存上限，macOS 没有。16 GB 的 mini 上，Clio 必须自己限制同时跑几个 CLI，不能指望壳很轻。

**不要学**

- Electron 这层壳，以及「一天一个版本、四万多个文件」的单体。issue 里 1 GB 是在 agent 起来之前。
- 多台主机同时都算「正在用的大脑」。那和「只有一个主节点、旧主让位」相反。
- 他们的官方 Relay 和登录域名。Headscale 已经是私人网络，不要再加一家云中继。
- 计算机操作的实现，尤其是 macOS 私有符号。原则「别抢用户的鼠标和窗口」可以留着，第一期不做。
- Bots、插件市场、GitHub 看板、Design Mode、模拟器、听写。这些让它像一个什么都有的 IDE，不像一个家里的助手。
- 把实验中的编排 CLI 当成稳定接口。面板他们自己都暂时拿掉了。

**能不能直接拿一块来用**

不能整块搬进 Clio。MIT 允许摘一小段算法，条件是留下版权声明并在 README 致谢。实际边界是：

- 编排、终端守护进程、配对都焊在 Electron / orcad 运行时上，没有独立库。
- 计算机操作的三份原生程序边界最清楚，也最不该拿：macOS 用私有 API，而且 sidecar 协议是他们自己的。
- 手机是 Expo。Clio 的客户端路线不是这条。
- Claude Agent SDK、ACP 是他们引用的协议和官方包。Clio 要驱动官方 CLI 时，直接用官方的，不必经过 Orca 的包装。

所以：把上面七条当成设计约束写进自己的节点和编排，源码留在克隆目录里当对照，不进 Clio 的依赖。
