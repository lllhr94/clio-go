# 以 T3 Code 为基座，适不适合做 Clio

核对的源码是 [pingdotgg/t3code](https://github.com/pingdotgg/t3code) 的 main，提交 `60ba45b13e33338e7032cd2a2ba48d5cda523328`（2026-12-13 01:56 -0800）。ADR 是分支 `t3/clio-v2-architecture-adrs` 的 `6439e140`。

**推荐路线 e：不把 T3 当基座。** 大脑和手机仍按 ADR-0013 到 ADR-0021 自己写。T3 只学设计。编程若要现成遥控，装原版、不改它，放在旁边当干活引擎；人格、记忆、生活首页留在 Clio。

1. 它自称编码代理的控制面，一条线程对应机器上的一个文件夹（`docs/user/README.md`，该提交）。生活聊天套不进这个模型。
2. 近 30 天主分支 7975 次提交；稳定版 `v0.1.15`（2026-12-07）到 `v0.1.16`（2026-12-12）之间 1360 次提交。契约包 `packages/contracts` 这 30 天被 428 次提交碰到。界面跟上游走，维护盖过复用。
3. 人味要的记忆和「重启后审批还在」是 ADR-0017、ADR-0021。T3 重启会把没答完的审批标成过期（`apps/server/src/orchestration-v2/ProviderRuntimeRecoveryService.ts` 约 676–691 行，该提交）。
4. 好看靠 ADR-0015 的 UIKit。它的正式手机端是 React Native；没有一份给别人的 UIKit 客户端用的稳定协议说明。
5. 红线代码还在仓库里。不分叉就删不掉，只能不去点。Mac mini 适合编译，也适合装原版试用一周；Clio 的数据仍是 ADR-0014 那个文件夹，不是 `~/.t3`。

分数 5 分最高，表示这一条目标被照顾得好。工作量按一个人估算。

## 这次怎么核对

仓库克隆在本机临时目录，不在 Clio 仓库里。读的是这份检出的文件，不是早先调研的转述。早先一份笔记钉的是同一天更早的 `8bf2df56`；本报告以 `60ba45b1` 为准。

仓库自己的第一笔提交是 2026-02-07，到这次检出一共 18956 笔。被 Git 跟踪的文件 35241 个，其中 24502 个在 `.repos/`（放进来的参考仓库）。下面说的「产品」都不算 `.repos/`。服务端 `apps/server/src` 里有 1705 个 TypeScript 文件。排除 `.repos/` 后，仍有 3829 个 `.ts` / `.tsx` 文件从 `effect` 导入。

根 `package.json` 把 Node 钉死成 `26.14.0`，包管理器是 `pnpm@12.26.0`。`pnpm-workspace.yaml` 里 `effect` 是 `4.2.0`。静态检查走 `effect-tsgo`（根 `package.json` 的 `check` 脚本）。这不是「用了一点 Effect」，而是整座服务端的写法。ADR-0013 写明大脑用普通 TypeScript，不改用 Effect。

许可证是 MIT，版权 T3 Tools Inc.（`LICENSE`）。`TRADEMARK.md` 写明 MIT 只覆盖源码，不含 T3 Code / T3 Connect 的名字、标志和图标。自己装官方原版来用，用它的名字没有问题。一旦改完再装到自己的手机上，就要换成自己的名字和图标，并写明不是官方版本。

手机端中文文案是有的（`apps/mobile/src/i18n/translations/zh.json`，网页和桌面也有）。翻的是检出、子模块、差异、工作树这类词，不是朋友之间的闲聊界面。

本次没有把服务跑起来，也没有在 Mac mini 或 NAS 上装它。功耗、真机手感、Headscale 能不能配上它文档里的 Tailscale HTTPS，都标在后面。

## 1. 五条路线

| 路线 | 工作量 | 以后的维护 | 好看顺滑 | 人味 | 自己掌控 |
| --- | --- | --- | --- | --- | --- |
| a. 硬分叉，不再跟上游 | 月到年 | 高：安全修复和适配器都要自己接着做 | 2 | 2 | 2 |
| b. 小补丁，跟着上游 rebase | 补丁几天；每次发版重新合 | 很高 | 2 | 1 | 2 |
| c. 原版不改，Clio 在旁边 | 窄用法一两周；做成它的完整客户端则是月 | 窄用法低 | 5（用自己的界面） | 4 | 3 |
| d. 只抽它的包当依赖 | 接近分叉 | 高 | 1 | 1 | 2 |
| e. 只学设计，自己写（现方案） | 按现有施工顺序，底座按周 | 低 | 5 | 5 | 5 |

提交频率（都在 `60ba45b1` 上用 `git rev-list` 数的）：

| 窗口 | 主分支提交 |
| --- | --- |
| 2026-12-06 起约 7 天 | 2014 |
| 2026-11-13 起约 30 天 | 7975 |
| 2026-09-14 起约 90 天 | 14998 |

按周（ISO 周，提交日期）：W43 到 W50 分别是 1309、1245、769、2135、1219、1970、1999、1844。W50 收到检出那天为止。

稳定版不是天天一个，但最近很密：`v0.1.11` 11 月 19 日、`v0.1.12` 11 月 24 日、`v0.1.13` 11 月 26 日、`v0.1.14` 12 月 5 日、`v0.1.15` 12 月 7 日、`v0.1.16` 12 月 12 日。nightly 标签一天经常有好几份（检出当天已有 `v0.1.17-nightly.20261213.6145`）。

Effect 4 的成本不在「多学一个库」，而在每个功能都是 Effect 服务，线上协议就是 `effect/Schema`（`docs/internals/01_architecture.md`、`packages/contracts/package.json` 依赖 `effect`）。`@t3tools/contracts` 和 `@t3tools/client-runtime` 都是 `"private": true`，不能当普通 npm 依赖装。对外发布的是命令行包 `t3`（`apps/server/package.json` 的 `bin`），那是整台服务端，不是可拆的库。

### a. 硬分叉

工作量是接手这个产品，再把它改成另一个产品。服务端、网页、Electron 桌面、正式手机端（Expo / React Native）、试验中的 Nitro 手机端都在。数据库迁移编到 136（`apps/server/src/persistence/Migrations/`，文件名最大号 136）。要得到陶土、闲聊气泡、四层记忆，等于把三端界面和数据模型重写一遍，分叉省下的是编码代理的驱动，不是 Clio 的本体。

维护：上游不再进来。提供者协议（Claude、Codex、Pi）它天天在改，分叉会按周过时。安全修复也要自己盯。MIT 允许分叉；商标不允许继续叫 T3。

能留下的现成能力：各家 CLI 的驱动、事件和命令回执进同一个事务（`EventSink.ts` 约 110 行「one transaction」）、配对和按范围授权、MCP、网页小应用的宿主、用量页的官方额度路径、定时任务。这些正是 ADR-0013、ADR-0016、ADR-0021 说「学设计、自己写」的那一批。

和 ADR 的冲突：

- ADR-0013：大脑应是普通 TypeScript，Pi 只用 `pi-ai` 和 `pi-agent-core`。T3 的 Pi 是本机的 `pi-coding-agent`（`docs/user/providers-pi.md`：安装 `@earendil-works/pi-coding-agent`）。整座服务端是 Effect。这条要推翻。
- ADR-0014：一个数据文件夹就是家。T3 的家是它自己的目录（文档里的 `~/.t3`，代码里无项目线程的文件夹在数据目录下的 `scratch/`，`ManagedProjectFolders.ts` 的 `scratchFolderRoot`）。这条要改成两套家，或把 Clio 的数据并进 T3。
- ADR-0015：手机用 UIKit，在 Mac mini 上用 Xcode 编。正式手机端是 React Native。试验端口 `apps/mobile-nitro` 用 UIKit 宿主，但仍调用 `@t3tools/client-runtime`，界面跟着编码 App 走（该目录 `README.md` 写明 trial）。这条要推翻。
- ADR-0016：三种接法，额度只走官方通道，列出的内部接口不做。分叉之后必须先删第 4 节的红线，否则这条被仓库里的代码推翻。
- ADR-0017：没有四层记忆，也没有「猜到的先问再存」。要新写，等于没复用到人味。
- ADR-0018：按钮和常见图表要用原生控件。T3 的小应用是网页视图，可参考，替代不了 Swift Charts 和 A2UI。
- ADR-0020：没有按系统账号和网络命名空间关 CLI 的笼子。搜索产品代码，没有这套隔离。
- ADR-0021：重启取消未完成的运行，并把非提问的待处理请求标成过期或取消。和「审批一直等」相反。事件日志只留有界重放窗口，投影才是真相（`docs/internals/01_architecture.md`「Durable intent」）。Clio 要的是自己的事件表能按序号补齐。

ADR-0019 的只读知识库可以当成一个 MCP 接进去，但「标出处、没有就直说」仍要写在调用说明里，知识库代码依然不能改。

### b. 跟上游的分叉

补丁若只做两件事（删红线、把默认权限从完全访问改成先问），第一版也许几天。之后每个稳定版都要 rebase。`v0.1.15..v0.1.16` 就有 1360 次提交。自定义前端的文档要求分叉对准已安装版本的标签再 rebase（`docs/user/custom-frontends.md`「Keep your fork up to date」）。契约一个月被改 428 次，补丁碰到恢复逻辑或用量时会反复冲突。

这条路线到不了人味。最小补丁加不出角色卡、四层记忆和生活首页。一加上，补丁就不再小，路线 b 变成路线 a，只是还背着上游的速度。

好看同样到不了。官方允许换桌面里的网页前端（同一篇 custom-frontends），换的是 React 页面，而且必须和当前服务端对得上。这不是 UIKit，也不是陶土。手机端不在这个「换前端」里。

能复用的和冲突的 ADR，与路线 a 相同。差别只在红线和默认权限能不能每版都重新删掉。删得掉的那几天，ADR-0016 暂时满足；下一版又要再删。ADR-0013、0015、0017、0020、0021 即使用最小补丁也满足不了，因为满足它们就要改数据模型和手机端，那就不是最小补丁了。

### c. 原版不改，Clio 在旁边

这是「以它为基座」里唯一不必推翻 ADR-0013 到 ADR-0021 的走法，前提是 T3 不是大脑。

窄用法：Clio 的闲聊、记忆、首页、审批仍在自己的库里。只有「去改某个仓库」这种正事，才叫本机的 `t3 thread`（`docs/user/outside-agents.md` 后半）或它的 MCP。宽用法：手机直接说它的线上协议，把 T3 的线程画成 Clio 的界面。宽用法等于重写一个客户端，工作量回到月，而且协议不稳，见第 3 节。

维护：窄用法是跟着官方稳定版升级（`t3 update`），自己不改源码。MCP 和命令行仍可能变，但不用 rebase Effect。宽用法要钉死某一版服务端，否则手机对不上。

好看：窄用法得 5 分，因为屏幕上仍是 ADR-0015 的 UIKit。若生活场景打开它自己的手机 App，好看分数换成它的编码界面，大约 2 分：做工细，但不是陶土，也不是闲聊气泡。

人味：记忆和人设留在 Clio 才能到 4 分。放进它的线程就掉到 1 分，原因见第 2 节。

自己掌控：Clio 的库仍在自己手里，所以不是 1 分。红线代码删不掉，进程能读服务器用户能读的任何文件（`docs/internals/04_environment-auth.md`「The environment is the filesystem boundary」），所以不是 5 分。

能复用的：编码任务的工作目录隔离、检查点、各家 CLI 驱动、配对、官方手机 App 当编程遥控器。不能复用的：闲聊、四层记忆、陶土、笼子、重启后审批还在。

ADR：0013、0015、0017、0018、0021 保持，因为那些仍由 Clio 实现。0014 要多承认一个 `~/.t3`，Clio 的文件夹仍是唯一的家，T3 的目录只放编程线程。0016 在「Clio 自己不调用那些接口」上成立，在「这台机器上的程序不包含那些接口」上不成立。0020 有缺口：T3 拉起的 CLI 不在 Debian 笼子里，除非整台 T3 和 CLI 都跑在已经套好笼子的环境里，而它自己没有按账号分网络的能力。0019 仍由 Clio 当 MCP 客户端，不必交给 T3。

### d. 只抽包当依赖

`@t3tools/contracts`、`@t3tools/client-runtime` 都是私有包，依赖 Effect 4。没有一个「会话内核」包可以单独 `pnpm add`。把源码拷进 Clio，大脑就变成 Effect 项目，ADR-0013 被推翻。

真正几乎不依赖 Effect、值得改编的只有个别文件（手机端网页小应用的中继页，ADR-0018 已经点名）。那是路线 e 里的「改编一小段、保留版权声明」，不是把包当基座。

抽包得不到界面，好看和人味都是 1 分。掌控变差：存储、协议、错误类型都绑在 Effect 4.2 上，升级 Effect 是上游的节奏。

### e. 只学设计，自己写

这就是 ADR-0013 到 ADR-0021 已经选定的路。工作量是现有施工顺序，不是接手 1705 个服务端文件。维护的是自己的表和自己的手机端。

好看、人味、掌控都按那些 ADR 设计，所以这三项都是 5 分。5 分不是「已经做完」，是「这条路线对准这三项，另外四条会对偏」。

值得学、不整段搬的，ADR-0021 已经列了：事件、回执、同一事务；停止和插话的坑；用量的官方通道；网页小应用的中继页。本报告再补一条边界：学 `ProviderRuntimeRecoveryService.ts` 里「没跑完的运行要收尾」，不学它把审批标成过期。

和 0013–0021 不冲突。不需要推翻任何一条。

## 2. 人性化包装落在 T3 上面，会碰到什么

T3 的说明书开篇写：它是编码代理的控制面，手机和网页是遥控器，真正跑代理的是那台开着的主机（`docs/user/README.md`）。包装改变的是遥控器的皮，改不了「一条线程是一项编码任务」。

### 人设

没有角色卡、立绘、说话风格预览。能写进会话的是项目里的说明、Claude 的技能、Pi 的扩展（`docs/user/providers-claude.md`、`providers-pi.md`）。那些是给写代码的人设。闲聊要的性格、相处偏好、共用的「我的资料」（ADR-0017 的提示词分层）没有对应的层。硬写进某条线程的系统说明，下一轮仍带着那家 CLI 自己的工具和编码习惯。

### 长期记忆

没有置顶、摘要、待确认、原文四层，也没有「猜到的必须点头才进提示词」。线程历史就是记忆。它会压缩、归档、结算。空闲压缩是为了编码会话的缓存，不是 ADR-0017 那种「只压分界线以下、缓存前缀不动」。待确认这一层不存在，整理程序可以把猜到的话直接留在上下文里。

### 主动关心

有定时任务和工作流（`docs/user/workflows.md` 在用户文档索引里）。那是到点向一条编码线程送一段提示。不是 ADR 里那套：先由程序看忙不忙、一天最多一两次、夜里不打扰，过了这几关才用这位助手自己的模型想一句话。用工作流去模仿，模型和时机都不在 Clio 的规矩里，也容易变成「定时把模型叫醒」，确认稿明确不做。

### 生活化首页和非编码场景

欢迎页是在接编码代理、挑选最近的 Git 仓库（`docs/user/welcome-page.md`）。侧边栏是进行中、置顶、已结算，外加项目和 PR。中文翻译盖的是这套词。

无项目线程是有的。文档写：选 No project，文件夹在 `~/.t3/scratch/<日期>-<短名>-<id>`；删了线程，文件夹还在；数据目录本身若在 Git 仓库里，无项目线程不可用（`docs/user/thread-sidebar.md`「Start without a project」）。代码里这个根目录是数据目录下的 `scratch`（`ManagedProjectFolders.ts` 的 `scratchFolderRoot`）。Git 按钮会藏起来。底层仍是一条有工作目录的线程，模型仍是 Claude Code、Codex、Pi 这类编码代理，权限管的是它们的工具，不是一层生活沙箱（`providers-pi.md` 写明权限不管操作系统沙箱）。

聊天、日程、知识库、生活琐事若都开成这种线程：

- 聊天会变成「在一个文件夹里的编码代理」。它能读这个系统用户能读的文件。
- 日程会变成定时任务去跑代理，而不是手机本地通知。
- 知识库可以接成 MCP。编码代理有改文件的工具，只读要靠提示词和权限模式扛着，ADR-0019 要的是大脑当客户端、知识库只听本机、代码一行不改。
- 生活琐事（记一句偏好、问今天星期几）会落在工作目录和提供者会话文件里，不在四层记忆里。

### 线程模型是助力还是阻碍

写代码是助力。每项任务一个线程，需要隔离时单独开一个 Git 工作目录，检查点用隐藏的 Git 引用，不往用户分支上堆提交（`docs/internals/01_architecture.md`「Turn completion and checkpoints」）。这正是编程代理该有的形状。

过日子是阻碍。生活会话没有仓库，却仍要一个文件夹。对外的事件流也不够画闲聊：MCP 的里程碑只有回合结束、等人回答、访客、PR、工作流这几类，注释写明是粗粒度状态，完整内容要另去读存储（`packages/contracts/src/milestones.ts` 文件头和 `MilestoneEvent`）。没有逐字流出。`t3 thread send --wait` 是等整段回完再打印（`docs/user/outside-agents.md`）。顺滑的出字只能走它自己的 WebSocket RPC，而那份契约是私有的、天天在变。

所以包装要这样切，才不跟数据模型打架：

- 闲聊、人设、四层记忆、生活首页、提醒：只进 Clio 的库和 UIKit。不在 T3 里开线程。
- 要改代码的正事：Clio 用本机命令或 MCP 开一条 T3 线程，等回合结束，再用自己的话把结果说回来。不把 T3 的出字当成气泡。
- 考证知识库：仍由 Clio 当 MCP 客户端（ADR-0019）。
- 审批：生活侧用 Clio 的库，重启继续等（ADR-0021）。编程侧若用 T3，要接受它重启会把未完成的请求标成过期。

## 3. 放在 Mac mini 上，还是放在 NAS 虚拟机上

两边都能装官方命令行。安装文档写 macOS / Linux 用安装脚本；Intel Mac 没有独立的 `t3` 二进制（`docs/user/install.md`）。Apple 芯片的 Mac mini 在支持范围内。桌面版也可以 `brew install --cask t3-code`。

无人值守时两边不一样（`docs/user/background-service.md`）：

- Linux：要 systemd 用户服务，并打开 lingering，开机、登出之后还能在。
- macOS：登录时启动，登出就停。文档要求保持登录并且醒着。有活时服务端还会跑 `caffeinate -i`，让机器别因空闲睡下去（`apps/server/src/background/KeepAwake.ts`，darwin 分支）。活干完有大约 60 秒的宽限（同文件 `RELEASE_GRACE`）。没活时不再 caffeinate，但「登出就停、要一直醒着才能远程用」仍在。

主机必须醒着，这是产品说明，不是推断（`docs/user/README.md`「Your host must stay awake」）。

功耗只引用苹果公开数字，本次没有在主人的机器上量。主人买的是哪一款芯片，这份报告不知道，按下表对号，不要混用：

| 机型（苹果支持文档） | 空闲 | 最大 |
| --- | --- | --- |
| Mac mini（2024，M4，16GB / 256GB） | 4 W | 65 W |
| Mac mini（M4 Pro，高配） | 5 W | 140 W |
| Mac mini（M6，16GB / 256GB） | 4 W | 70 W |
| Mac mini（M5 Pro，高配） | 6 W | 145 W |

来源：[Apple 支持 HT103253](https://support.apple.com/en-us/103253)（页面标注 2026-09-21）。2026 年 8 月的产品环境报告对当时的 Mac mini 另给出「显示器开着、接上网线」空闲 3.0 W、睡眠 0.7 W（[Mac mini PER，2026-08](https://www.apple.com/environment/pdf/products/desktops/Mac_mini_PER_Aug2026.pdf)）。睡眠那一档和「当中枢必须醒着」对不上。空闲瓦数只说明没在跑代理；跑 Claude 或 Codex 时会上去，上限看上表的最大一列，实际值没量。

NAS 上的 Debian 虚拟机已经是 ADR-0014 里常开的那台。N305 的具体瓦数本次没查厂商页，不写数字。把大脑留在 NAS、再让 Mac mini 为了 T3 保持登录且醒着，家里就是两台醒着的机器。只把 T3 放在 NAS 上，就还是原来那一台，但虚拟机内存 ADR-0014 按 8GB 来分，T3 再加浏览器组件（远程浏览器首次要下大约 120MB 的 Chromium，`docs/user/remote-access.md`）和多个 CLI，会和大脑、知识库抢这 8GB。Linux 上有 `t3 service protect` 用来降低被 OOM 杀掉的机会，那是补救，不是内存变多。

笼子也拆开了。ADR-0020 的网络命名空间是 Debian 上的做法。macOS 没有这套。T3 自己也不按 CLI 分账号、分网。官方 CLI 若跑在 Mac mini 上，就不在 NAS 的笼子里。若 T3 跑在 NAS 里，CLI 和大脑在同一台虚拟机，仍然不是 ADR-0020 写的「每个 CLI 一个账号、一个命名空间」：T3 以一个系统用户拉起这些子进程。

和编译的关系：ADR-0015 已经让 Mac mini 常开，用来编 iPhone。在它上面多装一个原版 T3 来试用，不增加第三台机器。长期把 Clio 大脑搬上去，是 ADR-0014 说的「以后能整文件夹搬走」，搬的是 Clio 的文件夹，不是改用 `~/.t3`。

### iPhone 怎么连

官方手机 App 在 App Store，连的是另一台机器上的服务端（`docs/user/install.md`「Mobile app」）。连接方式在用户文档里写了，没有单独的「第三方 UIKit 协议」说明书：

- 局域网或私网：`t3 up --lan` 或 `t3 serve --lan`，再 `t3 pair`。配对过的设备，30 天没用要重新配对（`docs/user/remote-access.md`）。
- Tailscale HTTPS：文档要求 MagicDNS 和 HTTPS 证书（同一篇）。那是 Tailscale 公司的证书能力。Clio 用的是自建 Headscale（ADR-0006）。Headscale 上这套 HTTPS 能不能配上，本次没装、没试，不能当成能用。
- 他们的云：T3 Connect。免费账号最多 3 台主机（`docs/user/remote-access.md`）。这和「VPS 只当门卫、不把大门交给别人」不是一条路。Clio 的手机不应靠它。
- 线上格式：`packages/contracts` 是网页、桌面、手机三端和服务器之间的线。注释里到处是「旧服务器没有这个字段」。这是他们自己的客户端在兼容旧服务器，不是承诺给外人的稳定 API。30 天 428 次提交碰到这个包；两个稳定版之间 1360 次提交。自定义前端文档要求前端和已安装的服务端对得上。

`packages/client-runtime` 是三端共用的连接层，文档写明由 React 界面来用（`docs/internals/09_connection-runtime.md`）。Nitro 试验也是复用这个包，不是甩开它用 Swift 直接说话。Clio 若用 UIKit 去实现这套 Effect Schema 的 WebSocket，就是在跟踪一份私有协议。ADR-0015 的做法是自己的 Zod 生成 Swift 类型，两边才锁得住。

因此：官方 App 可以连官方服务端，协议由他们一起发版。Clio 的 UIKit 不应直接连这套 RPC。窄用法里，手机只连 Clio 大脑；大脑在局域网里叫本机的 `t3` 命令。

## 4. 安全和边界

### 现有机制够不够 Clio 的四条

审批落库：回应之前，决议要先写成已解决，待处理的请求不能执行（`RuntimeRequestService.ts` 约 89 行的注释）。这一点和「先落库再动」同方向。重启时，提问可以改成以后用消息再答；其余待处理请求在启动时标成 `expired`，关机时标成 `cancelled`（`ProviderRuntimeRecoveryService.ts` 约 666–691 行）。ADR-0021 要求重启后审批继续等。这里不够。

另外，新线程的默认权限是完全访问（`docs/user/permission-modes.md` 开头）。完全访问下命令和改文件不再询问。Clio 要的是先问、不超时、点头后再核对一遍（ADR-0005、ADR-0021）。即使用原版，编程线程也要把默认改成 Supervised，不能沿用它的默认。

执行处拦截：它的原则是不假装提供者没有的权限模式（`docs/internals/03_providers.md`「Honest capabilities」）。真正挡工具的是 Claude Code、Codex、Pi 自己。T3 不是在自己的进程里包一层「只有批准过的操作能跑」。读文件的范围是服务器系统用户能读的任何路径，写文件限制在工作区里（`04_environment-auth.md` 文件系统那一节）。这不是 ADR-0020 的笼子。Pi 的说明也写了：权限管的是 Pi 的工具调用，不是操作系统沙箱。

应答接口单独认证：外面的 MCP 客户端是另一类身份，除了少数只读和配对路由，普通 HTTP 和 WebSocket 不接受这类会话（`04_environment-auth.md`「MCP clients are a separate audience」）。这是对外的隔离。对内不够：文档写明，拿着 `terminal:operate` 或 `orchestration:operate` 就已经能在机器上执行命令，包括再去跑 `t3 auth session issue`，所以不把管理权限放进默认授权也挡不住（同一篇「Why the default grant includes management scopes」）。能跑命令的代理和能点批准的人，在操作系统上是同一个用户。Clio 要求节点上的工具进程拿不到应答接口，这里不满足。

远程配对：一次性配对、范围可缩小、DPoP 把令牌绑到这台设备、30 天不用要重新配对。这些想法好，也有用户文档。它不是 ADR-0014 / ADR-0006 的 Headscale 预授权钥匙，也不是「手机里内置私人网络、只在 App 打开时连着」。官方手机 App 走的是他们的连接层。Clio 的扫码入网仍要自己做。

出网笼子：没有。按实例传环境变量、可以带代理变量，这在早先调研里就有，这次架构文档仍把执行留在拥有工作区的那台机器上，没有命名空间。ADR-0020 继续由 Clio 在 Debian 里做，不要指望 T3 附带。

### 必须剔除的红线

这些在 `60ba45b1` 里仍在。ADR-0016 已经禁止。分叉的话要删掉调用和设置入口，不能只加注释。

| 做法 | 位置（该提交） |
| --- | --- |
| 读 Claude 配置目录里的 `.credentials.json`，取出 `claudeAiOauth.accessToken`。macOS 上这段直接返回空，因为登录在钥匙串里 | `apps/server/src/provider/claudeResetCredits.ts` 的 `readAccessToken`，约 194–200 行 |
| `GET https://api.anthropic.com/api/oauth/usage`，查询参数带内部标记；请求头用 `anthropic-beta: oauth-2025-04-20`，User-Agent 写成 `claude-cli/... (external, cli)` | 同文件 `readClaudeResetCredits`、`withClaudeHeaders`，约 203–218 行 |
| `POST /api/organizations/.../reset_rate_limits`，会去兑换重置 | 同文件后半的兑换函数；用户文档「Use reset」（`docs/user/usage.md`） |
| User-Agent 写成 `claude-code/2.1.273`，再请求同一个 oauth usage 地址 | `apps/server/src/usage/cliproxyApi.ts` 约 376–380 行 |
| `https://chatgpt.com/backend-api/wham` | 同文件约 236 行 |
| User-Agent 写成 `grok-cli/...` | 同文件约 419 行 |
| 把多个账号汇进一个 CLIProxyAPI 中心，再代查额度、代兑换 | `docs/user/usage.md`「Connect a CLIProxyAPI hub」，以及 `cliproxyApi.ts` |

用量文档写明：重置券和部分额度要先得到「Usage access」，因为要读代理的登录（`docs/user/usage.md` 开头）。Claude 的重置在 macOS 钥匙串登录上不可用（同一篇「Reset credits」）。所以在 Mac mini 上，读 Claude 令牌文件那一条跑不起来。Codex 的 wham 路径和中转中心不靠这一条跳过。Linux NAS 上，读 `.credentials.json` 的代码会执行。

不分叉就删不掉这些文件。能做的只有：不打开 Usage access 里的重置、不添加 CLIProxy 中心、不点 Use reset。这是克制，不是剔除。ADR-0016 的「这些不做」在自己的大脑里才成立。

合规、可以学的额度路径不变：Claude 用官方 SDK 报上来的额度，Codex 用 app-server 的 `account/rateLimits/read`。拿不到就显示没有。不读令牌，不伪造 User-Agent。

Clio 不做任何伪装所在地的功能。本报告也不建议给 T3 加时区、语言或出口身份去配合代理。ADR-0020 保持：代理只为连得上和不漏。

## 5. 推荐、第一步、反方

### 推荐

走路线 e。T3 是一个好用的编码遥控，速度也说明它不适合当个人助手的上游。三条目标里，好看要自己的 UIKit，人味要自己的记忆表，掌控要自己看得完的代码和自己的笼子。分叉三条都丢；跟着重写更丢；抽包把 Effect 带进大脑，违反 ADR-0013；旁边加一层只有在「T3 不是大脑」时才成立。

若试用之后，编程遥控确实天天用，就保留原版 T3，当 Clio 旁边的干活引擎（路线 c 的窄用法）。人格包装做在 Clio 上，不做到 T3 的线程里。

### 采纳之后，ADR 怎么办

采纳这个推荐：ADR-0013 到 ADR-0021 保持原文，不改写成「基座是 T3」。

试用一周、确定要留着原版当干活引擎之后，再新写一条，例如「编程任务可以交给本机的原版 T3，Clio 不把它当大脑」。那一条要写清：不改 T3 的源码；不启用第 4 节的重置和中转；Clio 的数据文件夹仍是唯一的家；手机只连 Clio；T3 若装在 Mac mini，它拉起的 CLI 不在 NAS 的笼子里，这是相对 ADR-0020 的已知缺口，不把笼子的要求悄悄降掉。

若改走分叉（路线 a 或 b），下面这些要整份重写，不能在原文上打补丁：ADR-0013（Effect、以及 Pi 变成 coding-agent）、ADR-0015（手机不再是自己的 UIKit）、ADR-0016（先删红线，默认权限也不能是完全访问）、ADR-0017（记忆要另做）、ADR-0020（没有笼子）、ADR-0021（重启取消审批、事件日志有界）。ADR-0014 的「一个文件夹」也不再为真。ADR-0018 里原生图表和 A2UI 的前提一起没了。

### 第一步

不要在 Clio 仓库里克隆或分叉 T3。在 Mac mini 上装官方稳定版（不要装 nightly），按下面的清单一周。这一周不改 ADR，不写接入代码。

一周清单：

1. 装稳定版命令行，记下版本号（写出时最新稳定标签是 `v0.1.16`）。用 `t3 serve` 或 `t3 service install`。保持登录。看空闲时会不会睡、登出会不会停。
2. 不打开 T3 Connect。用局域网配对官方手机 App，确认编程遥控用不用得上。Headscale 那条本次没验证，这一周若要试，失败就记下来，改用局域网，不要为了它去改网络方案。
3. 开一条无项目线程，用中文闲聊十几句：记一句偏好、问今天星期几、隔几小时再开。看它像不像朋友，还是像在一个临时文件夹里的编程代理。
4. 再开一条真正仓库里的线程，权限用 Supervised，不要用默认的完全访问。让它改一个无伤大雅的文件，看询问长什么样。
5. 有一条审批还没点的时候，重启服务。看这条审批还在不在。按源码，它会变成过期。若实际不是这样，回来改本报告。
6. 不点 Use reset，不添加 CLIProxy 中心，不把 Usage access 开到要读登录令牌的那一档。
7. 从另一个终端跑一次 `t3 thread send --wait`，当作以后 Clio 会用的窄接口。看回复是整段回来，还是能逐字转给自己的界面。
8. 同时开着 Claude 和 Codex 时看内存。Mac mini 的内存和 NAS 虚拟机的 8GB 不是一回事，数字分开记。
9. 周末只回答一个问题：这一周想打开的是它，还是一个有性格的闲聊。想打开它，说明编程遥控有用，按窄用法留着原版。想要的是性格和记忆，就按 ADR-0013 开工，不要分叉。

### 这个推荐最可能错在哪

最可能错在把确认稿和 ADR 里的顺序，当成了用过 T3 之后仍会保持的顺序。好看顺滑排第一、人味第二，是写下来的。官方手机端本身做得很完整，真用一周，可能会觉得编程遥控已经够顺，闲聊和记忆可以以后再说。那样就不该做 Clio 的大脑，直接用原版 T3。一周清单的第 9 条就是用来抓住这个可能。若那一周几乎不闲聊、只在改代码，本报告的推荐就偏了。

第二处可能错在维护成本。提交次数说明上游非常快，不能说明每一个小补丁都会 rebase 失败。只删两个红线文件，也许能跨过 1360 次提交。即便如此，小补丁仍然变不出四层记忆和 UIKit。路线 b 到不了目标，这一点不依赖「每次都会冲突」。

第三处是押上游以后会给外部程序一条稳定的逐字流出。今天的 MCP 里程碑没有这层（`milestones.ts`）。若将来有了，而且真的稳定，旁边加一层皮肤会比现在划算。那是他们的路线图，Clio 掌握不了。在它出现并稳住之前，不把手机端押上去。
