# 远程应用，以及 Mac 当常开主节点

1. 值得学的是：电脑醒着干活，手机只发指令，连接从电脑往外拨，会话正文不给中继看。Happy 能自建中继且中继只见密文：<https://happy.engineering/docs/guides/self-hosting/>。Claude Code 连着时把会话记录存在 Anthropic：<https://code.claude.com/docs/en/remote-control>。
2. Clio 的远程通道继续用 [ADR-0006](../../adr/0006-embedded-tailscale-with-headscale.md) 的自建 Headscale，不接这些产品的中继。推送和正文分开：自建 ntfy 只发「有一件事」，打开 App 再经自己的网看审批。<https://github.com/binwiederhier/ntfy/blob/main/docs/config.md>
3. 三个 CLI 的笼子用 Lima（Apache-2.0，苹果虚拟化，独立内核，能在没人登录时开机拉起）：<https://lima-vm.io/docs/usage/autostart/>。OrbStack 自己写明共内核不是完整边界：<https://docs.orbstack.dev/machines/isolated>。
4. 16GB/256GB 上把 Lima 写成内存 2GiB、磁盘 16GiB。仓库默认是内存最多 4GiB、磁盘 100GiB：<https://github.com/lima-vm/lima/blob/master/templates/default.yaml>。
5. 不睡眠；断电后来电再开机。文件保险箱开着就不能自动登录。macOS 26 可以用 SSH 密码解开还锁着的数据盘，这时 Tailscale 还不在：<https://support.apple.com/en-us/125517>，<https://support.apple.com/en-us/102316>，<https://tailscale.com/docs/how-to/run-unattended>。
6. App Store 版和独立版 Tailscale 都要等用户登录：<https://tailscale.com/docs/how-to/run-unattended>。节点自己的网用 [ADR-0006](../../adr/0006-embedded-tailscale-with-headscale.md) 已定的内嵌 tsnet，放进系统级 launchd，数据盘解开后不必有人坐在桌面。
7. 自己的 App 要系统推送，得是付费 Apple Developer Program（99 美元一年）。能力表里 Push notifications 只在付费的两列打勾：<https://developer.apple.com/programs/enroll/>，<https://developer.apple.com/help/account/reference/supported-capabilities-ios/>。
8. 第一期仍按 [ADR-0005](../../adr/0005-approval-levels-in-specialty.md) 不做 App 内系统推送。会话仍归创建它的节点，不学搬到厂商云端接着跑（[ADR-0001](../../adr/0001-agent-runs-on-nodes-and-locally.md)）。云端会话只作对照：<https://code.claude.com/docs/en/mobile>。

调研日期：2026-12-13。只读公开文档和仓库，没有在任何机器上改配置。Paseo、Orca、Alma 另有人看，这篇不写。OpenClaw 不写。功耗、钥匙串、macOS 上 pf 盖不住系统 DNS，已经写在分支 `origin/docs/v2-base-research` 的 `docs/research/v2-base/mac-mini-hub.md`。这篇按刚定的结构写可照做的方案：Mac mini 是主节点，大脑在 Mac 上常驻，三个官方 CLI 关在 2～3GB 的 Linux 虚拟机里。那篇按「虚拟机要 8GB」写过「先别搬」；虚拟机缩小之后，16GB 才谈得上同时当开发机。出网仍是虚拟机里那套 nftables 加 Mihomo。这篇不重写分流，也不涉及伪装所在地。

和现有决定对不上、这篇又不改 ADR 的地方：

- [ADR-0002](../../adr/0002-first-phase-scope.md) 把 macOS 远端节点放在第二期。主人已经把主节点定在这台 Mac 上。
- ADR-0006 写香港 VPS 兼主节点。刚定的结构是 VPS 当 Headscale 门卫和备用节点，主节点在 Mac。组网方式不变：内嵌 tsnet，协调和中转在自己的 VPS。
- ADR-0004 的 Linux 节点把秘密放在权限 600 的 `.env`。Mac 上由开机守护进程拉起的大脑读不到登录钥匙串，秘密按同一条文件规矩放。

## 1. 在自家电脑跑、用手机遥控

共同的形状：agent 跑在你自己的电脑上，手机是窗口。电脑睡了，活就停。厂商云端电脑是另一条路，电脑可以睡，代码跑在别人的机器上。Clio 要的是前一种。

### Happy

链接：<https://github.com/slopus/happy>，网站 <https://happy.engineering/>。仓库 2026-12-13 仍在更新。许可证 MIT。GitHub 标的主语言是 Swift；同一仓库里有 iOS（Swift）、Android（Kotlin）、原来的命令行和中继服务。桌面端在另一个仓库 `slopus/happy-desktop`。

现在的用法是桌面端跑 Claude、Codex、Grok、Gemini 或任何走 Agent Client Protocol 的程序，手机扫一次二维码。原来的 `happy` 命令行还在，文档写明进入维护，新功能在桌面端。手机和网页不跑 agent。

远程：手机和电脑都向外连到中继，家里不用开端口。会话在设备上加密后再发出，中继只存密文。说明：<https://happy.engineering/docs/security/>。中继可以自己放：<https://happy.engineering/docs/guides/self-hosting/>，服务端是 TypeScript。自建之后，模型请求仍由电脑上的官方 CLI 直接打给各家，不经过这个中继。

推送和会话不是一条通道。自建文档写：推送仍经 Expo 交给苹果或谷歌，通知里有种类（例如「好了」）和会话标题，这两样是明文。仓库说明里还有一个 Cloudflare Worker（`happy-push-server`）改走 APNs/FCM，用来换掉 Expo。两条都说明同一件事：正文可以端到端，标题和「该看手机了」会落到推送服务上。

多机：一部手机可以同时看好几台电脑上的会话，FAQ 写了包括 Mac mini。桌面端把每台电脑做成一颗按钮。团队服务器还可以用他们叫 Tailcat 的直连；手机仍可走中继，文档也写了配对时可选直连。

最好的一点：MIT，中继能自己跑，而且写明中继读不了会话。最差的一点：默认推送把会话标题明文送出；语音是收费功能。产品分析会发到 PostHog，可以在设置里关掉（<https://happy.engineering/privacy/>，页面日期 2026-12-09）。

Clio：学「自建中继 + 正文加密 + 一台常开的 Mac」。不学他们的中继当 Clio 的通道，ADR-0006 已经有 Headscale。不学把会话标题放进推送。

### Omnara

链接：<https://github.com/omnara-ai/omnara>，文档 <https://docs.omnara.com/machines/overview>。许可证 Apache-2.0。主语言 Go。仓库 2026-12-13 仍在更新。

2026-02 的发布是网页和手机遥控本机上的 Claude Code、Codex：本机一个无界面守护进程只向外连，不开放端口。2026-10 作者改了产品：agent 的状态放在控制面（Postgres 里的事件），电脑只是它能调用的一台机器；笔记本合上之后，可以改到云沙箱里接着做。现在的安装说明是 `omnarad` 在 macOS 上注册成用户级 launchd，在 Linux 上注册成 systemd 用户服务，仍然只向外连（<https://docs.omnara.com/machines/connect>）。

手机 App 还在不在架上，官方现在的文档没有把它写成产品的一半。2026-11-23 一份对照页说美国区商店找不到原来的 App。不当成官方的下架声明。

推送：现在的文档强调 API、Slack、Discord、GitHub 和网页，没有把 iPhone 系统推送写成一条产品能力。

多机：一个 agent 可以同时挂好几台机器。机器掉线不会把 agent 删掉，这是他们想要的，也是 Clio 不该学的： [ADR-0001](../../adr/0001-agent-runs-on-nodes-and-locally.md) 里会话归创建它的节点，不自动迁走。

最好的一点：执行机只向外拨号，笔记本合上就换一台醒着的机器，这个教训正好对上「家里放一台常开的 Mac」。最差的一点：agent 住在控制面，不在你的电脑上；用他们的云，就把「接着跑」交给别人的沙箱。

Clio：学出站守护进程，和「必须有一台不睡的机器」。不学把会话搬进别人的控制面。

### Claude Code 官方

链接：<https://code.claude.com/docs/en/remote-control>，手机：<https://code.claude.com/docs/en/mobile>。程序本身不公开源码，订阅附带。

Remote Control：`claude remote-control` 或会话里的 `/remote-control`。电脑只向外发 HTTPS，不在家里开端口。手机用 Claude App，或浏览器打开 claude.ai/code。代码、文件、MCP 留在你的电脑上。电脑要开着，`claude` 进程要还在；睡了再醒来会自己重连，文档列了做不到的情况。

连上之后，你的话、Claude 的回复、工具记录都存在 Anthropic 的服务器上，用来多设备对齐和断线重连。走的是到 Anthropic API 的 TLS，文档没有写端到端加密。`ANTHROPIC_BASE_URL` 指向 `api.anthropic.com` 以外的主机时，这项直接不可用（包括网关和代理变量）。Bedrock、Google、微软的托管，以及 API 密钥登录，都不行。

推送：Claude App。长任务做完，或要你做决定时，可以推。`/config` 里两只开关：「它自己觉得该说」和「要你批的时候」。人正在这台电脑的终端里打字时，不推到手机。

另一条是云端会话：跑在 Anthropic 的机器上，笔记本可以合上。手机 App 的 Code 页两样都能进。

多机：交互式进程一次接一个远程会话；server 模式可以一个进程里多会话。文档没有把「一部手机同时管家里好几台自己的电脑」写成 Happy 那种清单。云端项目可以并行。

最好的一点：少装一个 App，官方客户端把「要你看」和「人就在电脑前」分开。最差的一点：连着的时候会话正文在 Anthropic；改了 API 主机地址就不能用。和 Clio 把 CLI 关进自己的代理笼子时，只要环境变量把 API 主机改掉，官方这条遥控就断。Clio 本来也不靠它当通道。

Clio：学「进程还在、电脑要醒、向外连、人在桌前就不吵手机」。不学把记录放在厂商服务器，不学云端虚拟机。

### Codex 的云端和遥控

链接：云端 <https://learn.chatgpt.com/docs/cloud>，手机 <https://learn.chatgpt.com/docs/mobile>，遥控自己的电脑 <https://learn.chatgpt.com/docs/remote-connections>。程序不公开源码，跟着 ChatGPT 订阅。帮助中心说明云端任务跑在 OpenAI 的电脑上，环境要先在桌面或网页上准备好：<https://help.openai.com/en/articles/20001545-using-codex-cloud>。

遥控自己的电脑：ChatGPT 桌面端（macOS 或 Windows）里打开「Control this Mac or PC」，手机扫二维码。不能从 Codex CLI 或编辑器插件里完成配对。桌面端要开着、登录着、机器醒着。文档写了一层安全中继，这样机器不必暴露在公网上。手机把提示、批准和后续消息发给 ChatGPT，文件和命令来自那台电脑。文档没有写端到端加密。插电且开着遥控时，可以让 Mac 不睡。

云端：每个任务一块隔离工作区，电脑可以睡。手机上选环境接着做。

多机：每部手机和每台电脑都要配一次。也可以从另一台装了桌面端的电脑去控主机。还能把桌面端指到一台 SSH 主机，再由手机控到那台主机上的项目。交接会把对话和 git 状态挪到另一台已连接的主机上的 worktree。文档写明不能交接进云端环境。SSH 那条要求用 VPN 或网格，不要把 app-server 直接暴露到公网。

推送：文档写完成或需要你时会通知，没有写证书和加密细节。

最好的一点：把「常开的一台」写成明确的主机类型，并且云端和自己的电脑分得清。最差的一点：遥控路径经过 ChatGPT，正文不在你手里；配对绑在他们的账号上。

Clio：学二维码配对、插电时防睡眠、常开机和笔记本分开。不学把提示送到 OpenAI 再绕回来，不学云端工作区。

### Conductor

链接：<https://www.conductor.build/docs/reference/remote-control>，条款 <https://www.conductor.build/terms>（最后修改 2026-11-03）。主程序不开源。条款把客户端和托管平台都算专有软件，禁止反编译。技术栈没有公开清单。公司是 Melty Labs。

2026-10-02 的 iOS 版先覆盖云端工作区。2026-10-23 的 0.92.0 加上遥控 Mac 上的本地工作区：浏览和新建、读对话、发消息、选模型、停止、归档。设置里标成实验功能。两台设备登录同一个 Conductor 账号，Mac 上 Conductor 要开着并且机器醒着、在线。流量端到端加密。配对码一次有效，10 分钟过期。可以撤销某台设备。企业数据隐私开着时，遥控关掉。

更新日志写：手机连着且 Mac 插着电时，Conductor 帮这台 Mac 保持不睡，可以关。文档没有单独写推送怎么发。

多机：遥控只对这台 Mac 的本地工作区。云端组织是另一套，iOS 上可以看云端。FAQ 写 agent 以你的用户权限直接跑，没有沙箱（<https://www.conductor.build/docs/faq>）。

最好的一点：本地工作区的遥控是端到端的，并且会在有人远程看着的时候阻止睡眠。最差的一点：闭源、要他们的账号、还标着实验；agent 和你的用户一样能碰整台 Mac。

Clio：学「有客户端连着就别睡」和「设备可以单独作废」。不学无沙箱，也不学他们的中继。Clio 的审批已经比这个严。

### Vibe Kanban

链接：<https://github.com/BloopAI/vibe-kanban>，远程 <https://vibekanban.com/docs/remote-access>，自建 <https://vibekanban.com/docs/self-hosting/overview>。许可证 Apache-2.0。主语言 Rust。仓库 2026-12-05 还有推送。README 写明产品在日落，厂商托管的看板和云正在关掉。

本地照样能跑工作区和编码 agent（Claude Code、Codex、Gemini CLI 等），不需要账号。从手机看家里的机器，要自己搭云服务器和中继。0.1.47 起，除了配对那几步，经中继的每个请求都要有已配对设备的签名。配对码在主机上生成，客户端登录同一套自建账号后输入。没有原生 iOS/Android 包，手机用浏览器。

文档写了签名，没有写会话正文端到端加密。中继是你的。推送：远程文档没写系统推送。

多机：每一台开发机自己跑一份，各自跟你的服务器配对。厂商以前的托管云从 0.1.47 起发布版不再去连。

最好的一点：中继请求要配对设备签名，而且用停服证明了「别把远程通道押在厂商托管上」。最差的一点：没有手机 App；要自己养服务器和带通配符证书的中继，远程才可用。macOS 上桌面版还吃不到外壳里的环境变量，自建要用浏览器模式启动。

Clio：学签名和「托管会停，通道要在自己手里」。不学再搭一套看板。Clio 已有自己的客户端，不必用浏览器当手机端。

### Crystal，以及接替它的 Nimbalyst

Crystal：<https://github.com/stravu/crystal>。MIT，TypeScript。README 写 2026 年 2 月弃用，由 Nimbalyst 接替。仓库最后推送停在 2026-02-26。它是桌面上并行开 Claude Code 和 Codex、每个会话一个 git worktree。没有手机遥控。

Nimbalyst：<https://github.com/Nimbalyst/nimbalyst>，手机说明 <https://nimbalyst.com/docs/mobile/mobile-app/>。MIT，TypeScript。仓库 2026-12-13 仍在更新。本地 App 是 MIT；协作同步的 Worker 在仓库外，客户端按他们的线路协议去连。

手机：文档的安装步骤是 iOS App Store，桌面端出示二维码。会话（全文、状态、草稿）会同步。代码文件不同步，留在桌面。Markdown 在 Alpha 通道、并且项目开了 Docs 时才同步。人离开桌面时推送：做完、出错、等批准。桌面端正在用时，手机不响。

加密：每条消息 AES-256-GCM，密钥从扫码时的种子用 PBKDF2 推出，文档写密钥不碰他们的服务器，同步服务器只转发密文。

多机：手机加一台桌面。仓库 issue #2132 写到 2026-12 仍是：headless 节点还没有一条受支持的路，能装到你自己的常开 Linux 或 Mac mini 上；现成的开通路径是装进 Cloudflare 沙箱。这是 issue 里的状态，不是产品承诺。沙箱说明写空闲五分钟会睡，里面的文件和进程不持久（<https://github.com/nimbalyst/nimbalyst/tree/main/packages/cloudflare-sandbox>）。

最好的一点：手机只拿会话和少量文档，不把整个仓库同步下去。最差的一点：Crystal 已停；Nimbalyst 的「电脑合上还接着跑」还指到别人的沙箱，不是你自己的常开机器。

Clio：学「手机默认不镜像代码」。不学 Crystal 这个停更的壳，也不学必须登录他们的同步账号。

### Bivy

链接：<https://github.com/bivysh/bivy>，安全模型 <https://github.com/bivysh/bivy/blob/main/docs/security-model.md>。MIT，TypeScript。仓库 2026-12-08 还有推送。网站自称整套都能自己跑：节点、网页、中继、控制面。

节点是你机器上的守护进程，拿着代码、凭据和 agent 进程。它向外拨中继，不开放入站端口。会话帧在节点和配过对的设备之间加密，中继只看路由用的那一层，拿不到房间密钥。控制面存账号、节点登记、路由；交互会话的提示、记录、diff、文件不进控制面。例外写得很窄：做完时的推送提示只带卡片编号，好让一点通知就能打开，不带图片。

手机是可安装的网页（PWA），没有单独的原生壳。托管版的限额和标价会变，以网站当时为准；自建不靠那个限额。

多机：每台机器跑一个节点。也可以用他们的云电脑，那是可选项。

最好的一点：秘密留在节点上，中继看见的是密文，推送只带编号。这和 Clio「节点干活、手机遥控、中转看不见正文」是同一类分法，而且整仓 MIT，读得到。最差的一点：手机是网页；默认叙述仍是他们的控制面和中继，要自己花功夫搬回家。

Clio：学这套分界（节点持有秘密，推送只有编号，中继不能伪造已经配过对的命令）。不把 Bivy 嵌进 Clio。通道仍用 Headscale，不必再引入他们的中继。

### Moshi

链接：<https://getmoshi.app/llms.txt>（页内写核对于 2026-12-04），桌面说明 <https://getmoshi.app/desktop>。不开源。桌面页写明 App 保持闭源；会话所在的 tmux、Herdr、OpenSSH、Mosh 是开源的。有 iOS、Android，以及 Mac、Windows、Linux 桌面。

终端数据走 SSH、Mosh 或 Eternal Terminal，直接到你的机器，没有会话中继。agent 继续在主机的 tmux、Herdr 或 Zellij 里。可选的 moshi-hook 加上对话视图、批准和推送。推送和批准事件会经过 Moshi 的服务器，可以加密。桌面页写：电话上的推送走 APNs，因为开发机自己发不了苹果推送。

多机：就是你能 SSH 上去的那些机器。免费档和 Pro 的差价以他们页面为准，llms.txt 写 Pro 为每月 14.99 美元、每年 89.99 美元，或一次 199 美元。

最好的一点：会话字节不经过别人的服务器。最差的一点：闭源，手机上仍是终端；推送这条例外还是要碰他们的服务器。和「界面好看顺滑」不贴。

Clio：学「数据走自己的网，推送是另一条很瘦的通道」。不学把 Clio 做成手机终端。

### 对比

| | 许可证 | 技术栈 | 远程 | 推送 | 多机 | 最好 | 最差 | Clio |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Happy | MIT | Swift / Kotlin / TypeScript | 中继，会话端到端；可自建 | Expo 或他们的 Worker；标题明文 | 一部手机多台电脑 | 中继能自己跑且读不了正文 | 推送标题是明文 | 学加密和自建，通道不用它 |
| Omnara | Apache-2.0 | Go | 守护进程向外拨 | 文档改讲 Slack / 网页 | agent 可挂多台机器 | 机器只出站 | 会话住在控制面，可转到云沙箱 | 学出站；不学搬走会话 |
| Claude Code | 专有 | 不公开 | 向外 HTTPS；记录在 Anthropic | 官方 App，人在桌前不推 | 本机会话；另有云端 | 官方把「该看手机」分开 | 连着时正文在厂商侧 | 学防打扰；不学存记录 |
| Codex | 专有 | 不公开 | 中继经过 ChatGPT；另有云端电脑 | 完成或要人时通知，细节未写 | 多主机、SSH 主机、交接 | 常开机和云端分得清 | 提示经过 OpenAI | 学配对和防睡眠 |
| Conductor | 专有 | 不公开 | 实验性端到端中继 | 文档未写；会帮 Mac 不睡 | 一台 Mac 的本地工作区 | 看着的时候不睡，设备可作废 | 闭源、无沙箱、实验 | 学不睡和作废设备 |
| Vibe Kanban | Apache-2.0 | Rust | 自建中继；请求要签名 | 没写系统推送；手机用浏览器 | 每台机器各自配对 | 签名；厂商云会停 | 要自己养中继，没有 App | 学签名和自建 |
| Crystal | MIT | TypeScript | 没有手机遥控 | 无 | 只是桌面并行 | worktree 并行 | 2026-02 起停更 | 不学 |
| Nimbalyst | MIT | TypeScript | 同步服务器只见密文 | 离开桌面才推 | 手机加一台桌面；常开机尚未做成支持路径 | 手机不拿整个仓库 | 合盖接着跑指到云沙箱 | 学不要同步代码 |
| Bivy | MIT | TypeScript | 出站中继，会话端到端；可整套自建 | 提示只带编号 | 每台一个节点 | 秘密在节点，中继看不见 | 手机是网页 | 学分界，不嵌产品 |
| Moshi | 专有，不开源 | 不公开 | SSH / Mosh 直连 | 批准事件可加密后走他们的服务器，再进 APNs | 你能 SSH 的机器 | 会话不经中继 | 闭源，手机是终端 | 学通道分开 |

## 2. Mac 当常开主节点

下面只是方案。没有在这台 Mac 上执行。芯片、内存、系统版本仍以机器跟前看到的为准；来电自启和 SSH 解开文件保险箱都要 macOS 26 这一代，来电菜单还要 26.5。

### 2.1 常开

先在机器跟前接上显示器做完设置，再拔掉当服务器。苹果的 Mac mini 服务器指南：<https://support.apple.com/guide/mac-mini/set-up-your-macmini-as-a-server-apd05a94454f/mac>。

**不睡。** 系统设置 → 节能：打开「当显示器关闭时防止自动进入睡眠」。显示器关掉没关系，系统睡眠会切断 SSH、大脑和虚拟机。「针对网络访问唤醒」只表示睡着时还能被叫醒去提供共享，不等于不睡。说明：<https://support.apple.com/guide/mac-help/change-energy-settings-mchlp1168/mac>，<https://support.apple.com/guide/mac-help/set-sleep-and-wake-settings-mchle41a6ccd/mac>。

命令行先跑 `pmset -g cap`，只改这台机器列出来的键。对应关系以节能页为准，没有在这台机器上对过：

- `sleep 0`：不按空闲时间睡。`displaysleep` 可以是十几分钟，让屏幕自己关。
- `disksleep 0`：磁盘不单独睡。
- `powernap 0`：关掉会在睡眠里自己醒一会儿的那档。低电量模式也不要开。上一篇写过有人测到打开之后满载功耗掉到处理器 7 瓦以下，编译会受影响。
- `womp 1`：网络唤醒留着。真的从不睡的话它用不上；哪天设置被改回会睡，以太网还有机会叫醒。它不是从公网发魔术包的方案，手机不靠这个找到 Mac。
- `caffeinate` 只包一次长编译。永久不睡用上面的设置。苹果的断言在过热时仍可能被忽略：<https://github.com/apple-oss-distributions/PowerManagement/blob/main/pmset/pmset.1>。

**断电来电。** 2024 及以后的 Mac mini、macOS 26.5 或更新：节能里「接通电源时启动」。选断电后那一档，不要选「总是」，除非就是要用排插当电源键。「总是」连故意关机后再通电也会起来。苹果写了：关机后电源线一直插着的，拔掉再插上之前等大约 30 秒。来源：<https://support.apple.com/en-us/125517>。更早的系统里这项可能叫「电源故障后自动启动」。命令行里的 `autorestart` 和这只菜单是不是同一个开关，没有在这台机器上核对。

通电只表示机器开始启动。文件保险箱若开着，会停在解锁，大脑和虚拟机都还没跑。

**文件保险箱和自动登录。** 两样不能一起开。自动登录在文件保险箱打开时会被关掉；也不要给管理员开自动登录。来源：<https://support.apple.com/en-us/102316>，用户与群组帮助 <https://support.apple.com/guide/mac-help/change-users-groups-settings-mtusr001/mac>。苹果芯片的数据盘本来就加密，文件保险箱是再要求有人输入密码才解开：<https://support.apple.com/guide/mac-help/protect-data-on-your-mac-with-filevault-mh11785/mac>。

这台 Mac mini 小，能被搬走，上面又有 CLI 的登录文件。方案是：**文件保险箱开着，自动登录关着。** 停电或系统更新重启之后，要有人解开一次。macOS 26 起，事先开了远程登录的话，可以用 SSH **密码**解开数据盘（钥匙还在锁着的盘上，预启动阶段用不上）。手册转载：<https://keith.github.io/xcode-man-pages/apple_ssh_and_filevault.7.html>。解开时人要在已经能到达这台 Mac 的网上。Tailscale 装在数据盘里，这一步还没起来，所以走家里的网，优先网线。上一篇记过：Wi-Fi 上的解开要到 macOS 26.5 之后才有人做成。解开之后 SSH 会断一下，系统继续启动。

若坚持来电后完全不用人：只能关掉文件保险箱，并自动登录一个**非管理员**。谁能按电源键，谁就进到那个桌面。不建议。Mac 等着解开的时候，NAS 仍是备用节点，家里不是只有这一台。

**系统更新。** 「安装 macOS 更新」打开后，安装过程可能重启，再撞上文件保险箱。后台安全响应、XProtect 这一类可以留着，它们本身不因此重启。来源：<https://support.apple.com/en-us/108382>，<https://support.apple.com/guide/mac-help/software-update-settings-on-mac-mchla7037245/mac>。常开的这台：不要自动安装 macOS 更新，等人在的时候自己装，装完按上一节解开。

**launchd。** 开机就要跑、不依赖某人图形登录的，放 `/Library/LaunchDaemons`，进 system 域。跟某个已登录用户走的，放 `~/Library/LaunchAgents`。图形界面里的程序要等这个用户登录。现行启用方式以这台 Mac 上的 `man launchctl` 为准；公开手册里现在的接口是 `bootstrap` / `bootout`。来源：<https://developer.apple.com/library/archive/documentation/MacOSX/Conceptual/BPSystemStartup/Chapters/CreatingLaunchdJobs.html>，<https://keith.github.io/xcode-man-pages/launchctl.1.html>。

一份服务至少要有 `Label` 和 `ProgramArguments`。常驻加上 `RunAtLoad` 和 `KeepAlive`。用专用普通用户跑，加上 `UserName`、工作目录和日志路径。不要用 root 跑大脑。`UserName` 不会变成一次图形登录，也不会解开登录钥匙串。钥匙串说明：数据保护钥匙串只在用户登录上下文里可用，守护进程在系统上下文，只能看到系统钥匙串。<https://developer.apple.com/documentation/technotes/tn3137-on-mac-keychains>

因此：

- 大脑：系统级守护进程。秘密放在该用户家目录里权限 600 的文件，和 ADR-0004 的 Linux 节点同一条规矩，不放登录钥匙串。数据盘解开后它就会起来，不必有人登录桌面。
- 虚拟机：用下一节 Lima 自己的开机注册，不要另写一份 plist 去包它。
- Mac 桌面端：要等有人登录。登录之后锁屏幕，不要注销。注销会停掉这个用户的登录项（官方 Tailscale App 也在其中）。大脑不靠这次登录。

文件保险箱还锁着时，数据盘上的守护进程都不会跑。预启动 SSH 只负责解开，不负责把大脑提前拉起来。

### 2.2 小 Linux 虚拟机

要的是：arm64、独立内核、里面能跑现有的 nftables 笼子、数据盘解开后不用人点就能起来、内存大约 2GB。不要用 QEMU 去模拟 x86。

| | Lima | Tart | UTM | OrbStack | 苹果 container |
| --- | --- | --- | --- | --- | --- |
| 许可证 | Apache-2.0。<https://github.com/lima-vm/lima> | 仓库许可证检测是 NOASSERTION。LICENSE 文件是 FSL-1.1-ALv2：内部使用可以，做成竞争产品不行；每个版本两年后改按 Apache-2.0。<https://github.com/cirruslabs/tart/blob/main/LICENSE> | 前端 Apache-2.0，另外链了 QEMU 等 GPL/LGPL。<https://github.com/utmapp/UTM> | 闭源。个人、非商用免费；拿它做事赚钱要买。<https://docs.orbstack.dev/faq> | Apache-2.0。<https://github.com/apple/container> |
| 内存 | 默认是 4GiB 和主机一半里较小的那个。16GB 上就是 4GiB，必须改成 2GiB。见默认模板 | 同样调用苹果虚拟化，内存是启动参数里的上限。没有官方的「比 Lima 更省」数字 | 内存按虚拟机设置。App 自己还占一份 | 共一个轻内核，官方强调省、能收回。这是它不适合当笼子的原因 | 普通容器是一台轻量虚拟机一个内核，内存按台算。`container machine` 是持久的一台 |
| 开机自启 | 2.2 及以后：`limactl autostart enable --condition=boot` 写成系统 LaunchDaemon，不必等登录。<https://lima-vm.io/docs/usage/autostart/> | 文档没有等价的开机守护。要自己用 launchd 包 `tart run` | `utmctl` 能启动虚拟机。社区做法是登录项。没人登录时不起来 | 图形 App，跟着用户登录。架构页没有写成系统守护进程 | 文档没有写成无人登录的开机服务 |
| 桥接 | 默认不是桥接。要让别的机器访问虚拟机 IP，才用 socket_vmnet，而且那个套接字只有 root 能改。模板说明在 `templates/default.yaml` | `--net-bridged=` 指定网卡。另有 Softnet，偏多虚拟机隔离，要提权 | Apple 虚拟化模式有 Bridged。<https://docs.getutm.app/settings-apple/devices/network/> | 自己的网络栈，NAT。机器之间通，不是把家用网卡做二层桥 | vmnet。`--internal` 仍能碰到主机网关，issue 还开着：<https://github.com/apple/container/issues/1320> |
| nftables | 能。客人是普通 Linux 内核，Debian 自带 | 能。同样是完整虚拟机 | 能。Apple 芯片上用苹果虚拟化跑 arm64 时是真内核 | 机器里可以装规则。官方写：共内核，隔离不是完整安全边界，真要防逃脱就用独立内核的虚拟机 | 客人防火墙挡得住听话的进程。`container machine` 里是免密 sudo，root 可以改规则。内核配置是否带 nftables，以当时的内核为准；上一篇写过早先的默认内核没有，后来才打开 |
| 维护 | 2026-12-13 还有推送 | 2026-12-10 还有推送。许可证页写 2026-06 起由 OpenAI 维护，条款改成现在的 FSL | 2026-11-18 还有推送 | 闭源，macOS 大版本靠厂商跟 | 2026-12-12 还有推送。要 Apple 芯片和较新的 macOS |

苹果的虚拟化框架里，划给客人的是一块主机先预订、客人用到才真正占掉的内存；不配气球设备的话，运行中不会改这个上限。<https://developer.apple.com/documentation/virtualization/vzvirtualmachineconfiguration/memorysize> 客人把 2GiB 用满之后，这一块要等虚拟机关掉才回到 Mac。空闲时实际占用小于上限。这次没有量过空闲占用。

**用 Lima。** 创建时就定死这些，plain 只能在创建时选，事后改不了（<https://lima-vm.io/docs/config/plain/>）：

- `vmType: vz`，架构跟 Mac 走，arm64。
- `memory: 2GiB`。三个 CLI 同时很忙再考虑 3GiB；16GB 上不要用默认的 4GiB。
- `disk: 16GiB`。默认 100GiB，256GB 的系统盘装不下这个默认值。确认镜像是稀疏的，创建之后看文件实际占用，而不是只看名义大小。
- 网络用 vzNAT，不要桥到家里的局域网。桥接会让虚拟机变成网上的另一台设备。大脑在 Mac 上，用本机 SSH 进虚拟机就够。
- 家目录不要挂进去。plain 模式会关掉目录挂载和动态端口转发，SSH 和 `limactl shell` 仍然能进；需要的静态转发写成 `static: true`，只绑 `127.0.0.1`。若 CLI 必须看见工作目录，只加那一个目录，不要加整个家目录，不要加大脑的 `.env`、SSH 私钥和钥匙串。
- 开机：`limactl autostart enable --condition=boot`，用户设成跑大脑的那个普通用户。装到的 Lima 若没有 `--condition=boot`，先升级到文档写的 2.2 或更新，不要自己另造一套 plist。
- 客人里继续用已经测过的 nftables：三个账号只留各自的本机代理口。免密 sudo 是上一篇记过的缺口，搬的时候不要留。

Tart 能跑同样的虚拟机，个人内部使用也在 FSL 允许的范围内。它没有现成的「没人登录就开机拉起」，许可证也不如 Apache-2.0 干净。不选。

UTM 的 Apple 虚拟化能跑 arm64 Linux，也能桥接。它是图形 App，自启靠登录项。文件保险箱解开后、还没有人登录时，它不起来。不选。

OrbStack 个人用可以免费，适合别的容器。官方写明所有机器共用一个内核，隔离机器也不是防逃脱的边界。不拿它当笼子。

苹果的 `container` 跑普通容器时是一台轻量虚拟机一个内核，但那不是把现有 Debian 笼子原样搬进去。`container machine` 的文档直接警告：更接近在 Mac 上直接跑程序，默认把家目录可写挂进去、转发 SSH 代理、免密 sudo。<https://github.com/apple/container/blob/main/docs/container-machine.md> 不选。

### 2.3 远程访问

Headscale 和中转在香港 VPS 上，不搬到这台 Mac。Mac 是 tailnet 里的一个节点。ADR-0006 的取舍不变：客户端内嵌 tsnet，避免在 iPhone 上和代理 App 抢系统 VPN。

Tailscale 在 macOS 上有三份，官方对照（页面写最后核对 2026-01-05）：<https://tailscale.com/docs/concepts/macos-variants>。

- 独立版（网站上下的 pkg，系统扩展）：官方推荐的日常安装。更新不进 App Store 审核。
- Mac App Store 版：沙盒里的网络扩展，以本机用户身份跑。和独立版不要装在同一台机器上。
- 开源 `tailscaled`：用内核的 `utun`，没有图形界面。官方写只建议有经验的人做无人值守。Wiki 写了 `install-system-daemon` 可以在登录前启动，同时写明测得少、MagicDNS 要自己设 DNS：<https://github.com/tailscale/tailscale/wiki/Tailscaled-on-macOS>。

「没人登录时还在不在」以更新的产品文档为准（页面写最后核对 2026-09-25）：macOS 上的客户端跑在用户登录会话里，**还不支持**当成系统守护进程。无人值守模式只有 Windows 有。<https://tailscale.com/docs/how-to/run-unattended> 跟踪的是他们的 issue #987。所以：App Store 版和独立版都不能在无人登录时维持这台 Mac 的 tailnet。开源守护进程是 wiki 里的做法，和这份产品文档互相打架；没有在这台机器上试过之前，不当成已经可用。

Clio 节点不靠菜单栏 App。大脑进程里按 ADR-0006 嵌 tsnet，由上一节的 LaunchDaemon 拉起。数据盘解开之后、图形登录之前，手机就能连到节点自己的端口。这和「整台 Mac 的 SSH、屏幕共享也在 tailnet 上」不是同一件事。

SSH 和屏幕共享：系统设置 → 通用 → 共享。远程登录只允许需要的用户。说明：<https://support.apple.com/guide/mac-help/allow-a-remote-computer-to-access-your-mac-mchlp1066/mac>。

- 数据盘还锁着：只有预启动的 SSH，密码，家里的网。用来解开，不是日常管理。
- 解开之后、还没登录：大脑和 Lima 应已起来。菜单栏 Tailscale 还没有。要从外面 SSH 进 Mac 本身，这一段只走家里的网，或者等有人登录后独立版 Tailscale 起来。不要为了这一段去关文件保险箱。
- 有人登录并锁着屏幕：独立版 Tailscale 在登录项里起来之后，SSH 和屏幕共享走 tailnet。屏幕共享看到的是已登录的桌面。不要注销。

路由器上不要把 22 或屏幕共享映射到公网。防火墙打开，只放行这两项入站。它不管程序往外连，笼子仍在虚拟机里。

节点密钥会过期。Tailscale 文档写默认约 180 天要重新登录；常开设备可以关掉过期，代价是一直有效直到人去作废。只对这台家里的机器这么做，并且作废的办法要留在 VPS 的 Headscale 上，不依赖这台 Mac 还开着。

两套 WireGuard（系统里一个 tailscaled，进程里一个 tsnet）会不会抢 DNS，没有试过。节点用 tsnet 即可。在菜单栏 App 还不能无人运行的情况下，不要再装一份开源 tailscaled 凑「登录前的 SSH」，除非以后产品文档改口并且在这台机器上试过。登录前的管理走家里的网。

### 2.4 手机推送

ADR-0005：第一期不做 iPhone 系统推送，因为要带推送权限的描述文件，还要一台推送服务器。用户打开 App 才看到待审批。主人已有一年期签名证书；描述文件里如果已经有推送权限，这一条再评估。

个人用、不上架，四条路：

| | 自己的 APNs | ntfy | Bark | Pushover |
| --- | --- | --- | --- | --- |
| 要不要开发者账号 | 要。Apple Developer Program 99 美元一年。<https://developer.apple.com/programs/enroll/> 能力表三列是付费的 ADP、企业的 ADEP、免费的 Apple Developer。Push notifications 只在前两列打勾，免费列是空的。<https://developer.apple.com/help/account/reference/supported-capabilities-ios/> | 用商店里的官方 App 就不要。自己重签名 iOS 客户端才要 | 不要。用商店里的 Bark。自建的 bark-server 带好了给这个 App 发推送的凭据 | 不要。用他们的 App |
| 许可证 | 苹果的计划，不是一份可改编的代码 | 服务器 Apache-2.0。<https://github.com/binwiederhier/ntfy> | App 和 bark-server 都是 MIT。<https://github.com/Finb/Bark>，<https://github.com/Finb/bark-server> | 专有，不能自己架服务器 |
| 谁看得见 | 你的服务器。横幅上的字还会进苹果的推送通道 | 正文留在你的服务器。要即时到达，服务器向 ntfy.sh 发一条 poll：话题是 URL 的 SHA-256，正文固定成 “New message”，不带你的内容。手机再回你的服务器来取。<https://github.com/binwiederhier/ntfy/blob/main/docs/config.md> | 自建时正文在你的机器上，再交给苹果。公共的 `api.day.app` 看得到标题和正文。站点写了可以自己保住隐私，加密参数以仓库说明为准：<https://bark.day.app/> | 他们的服务器先看到明文，再用每台设备的密钥加密后交给苹果。苹果看到的是密文。送达并确认后删除；没确认的最多 21 天。<https://pushover.net/privacy>，<https://blog.pushover.net/posts/2023/12/encryption> |
| 短处 | 证书、描述文件、设备登记都要自己管。不上架也要付费计划才能勾上推送 | ntfy.sh 停了，iPhone 就不即时，虽然你的服务器还在。不设 upstream 时，要等系统背景刷新，可能几十分钟 | 横幅上的字默认会进 APNs。公共服务器不适合审批 | 不自建。正文经过一家商业公司。一次买断，省事 |

方案：第一期不改 Clio 的签名。节点外自建 ntfy（放在已有的 VPS 或 NAS 上），`upstream-base-url` 指向 `https://ntfy.sh`。通知正文只用「有一件事要看」，不写助手说了什么、也不写路径。话题名字用长随机串，并加上访问令牌，不要用能猜到的公开话题。人点开之后，App 经 Headscale 向主节点取真正的审批卡。ntfy.sh 能看到的是「某个哈希在某个时刻响了」，看不到内容。

Bark 适合想要现成横幅、又不想付 99 美元的时候：自建 bark-server，不要用公共 API。它比 ntfy 更容易把正文送进苹果的横幅，所以正文同样只写「有一件事」。

Pushover 到达稳，紧急优先级会一直响到有人确认。审批不放在别人的服务器上，不用它当主路径。

一年期证书的描述文件里如果已经有推送权限，再按 ADR-0005 评估做进 App。那时候横幅仍然只写「有一件事」，正文只在 App 里经自己的网显示。免费 Apple 账号补不上这项能力。

### 2.5 安全

常开的暴露面是时间长，不是多开了哪个端口。收成这些：

- 路由器不做端口映射。公网上看不见 SSH、屏幕共享、大脑和虚拟机。
- 远程登录和屏幕共享只给需要的用户。预启动 SSH 只认密码，所以家里的局域网是能碰到这扇门的地方。Wi-Fi 用家里已有的那套访问控制，不要为了省事把 22 转到公网。
- macOS 防火墙开着，入站只留共享里那两项。它不代替虚拟机里的 nftables。
- 大脑听 tailnet 上自己的地址，或只听本机。虚拟机的端口转发只绑 `127.0.0.1`。
- 三个 CLI 的登录文件在虚拟磁盘里。整块磁盘的备份按秘密处理，不要再拷到一块不加密的外置盘上。文件保险箱保证的是关机、盘还锁着的时候；机器醒着时，已登录的人和管理员读得到。
- 虚拟机不要挂 Mac 的家目录。客人里不要留免密 sudo。
- 屏幕共享是整台已登录桌面的画面。用完锁屏幕。不要开「任何人都可以请求控制」。
- 关掉访客用户。自动登录保持关闭。
- 节点从尾网上摘掉的开关在 Headscale 上，不在这台 Mac 上。Mac 被搬走或失联时，先在 VPS 上作废它的节点身份。文件保险箱负责盘上的数据。

远程唤醒：日常不依赖它。机器按 2.1 节不睡，手机经 Headscale 连已经醒着的节点。`womp` 只是睡着之后、以太网上的共享还能把机器叫醒。魔术包过不了家里的 NAT，也不要在路由器上为它开洞。停电之后是「来电自启」，不是唤醒；文件保险箱会把流程停在解锁，这一步没有远程魔术包可以跳过。

### 2.6 16GB / 256GB 怎么分

下面是规划，不是这台机器上量出来的。苹果虚拟化不会在客人没用到时就把上限全部占死；客人用满之后，要等虚拟机关掉才还回来。

内存，统一内存 16GB：

| 留给 | 规划 |
| --- | --- |
| 系统和已登录桌面 | 按 4GB 留。以活动监视器为准 |
| 大脑（Node） | 常态 1GB，忙时可能到 2GB。没有量过 |
| Lima | 写成 2GiB。默认会要 4GiB |
| 剩下 | 大约 8GB 给 Xcode、模拟器和突发 |

三个 CLI 挤在这 2GiB 里。和 Xcode 编译、模拟器同时拉满时会紧。做法是虚拟机不加到 3GiB 以上，编译时接受变慢。不要开低电量模式。

磁盘，256GB：

| 留给 | 规划 |
| --- | --- |
| Lima 磁盘上限 | 16GiB，稀疏。不要用默认 100GiB |
| 系统和 Xcode、模拟器运行时 | 会占掉几十 GB 这一档。这次没有在这台机器上量具体数字 |
| 空闲 | 至少留 40GB，给系统更新和临时文件 |
| 会话和备份 | 正在用的库可以在 Mac 上。备份去 NAS。不要在这块盘上堆虚拟机快照 |

活数据的另一份在 NAS。这台 Mac 被搬走或盘满时，备用节点仍是 NAS，不是把 256GB 当唯一的一份。

## 还没在这台机器上核对的

- 芯片、内存是不是 16GB、系统是不是已经到 26.5。来电菜单和 Wi-Fi 上解开文件保险箱都看版本。
- `pmset` 的 `autorestart` 和节能菜单里「断电后 / 总是」是不是同一个开关。
- Lima 2.2 的 `--condition=boot` 在文件保险箱刚解开、还没有图形登录时，虚拟机是否真的起来。文档这么写，这台机器没跑过。
- 2GiB 里三个 CLI 加上 Mihomo 同时忙的时候，会不会被客人自己的内存杀手停掉。
- 16GiB 稀疏磁盘创建之后，APFS 上实际占用是不是远小于名义大小。
- 一年期签名证书的描述文件里有没有推送权限。没有的话，第一期继续用节点外的 ntfy，不改 App。
