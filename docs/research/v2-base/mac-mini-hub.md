# Mac mini 该不该当中枢

调研日期：2026-12-13。只读资料和公开文档，没有在任何机器上改配置，也没有重跑 NAS 上的测速。这台 Mac mini 的具体芯片、内存和 macOS 版本还不知道，下面凡是分成「基础款 / Pro」「16GB / 更大」的地方，都是在等这三项核对。

这里的「中枢」指常驻大脑、出网代理和三个官方 CLI 的那台机器。Mac mini 当 iPhone 开发机，ADR-0015 已经定了，这篇不推翻。

## 结论

1. 现在不把大脑搬上 Mac mini。用方案 A：大脑留在 NAS 的 Debian 虚拟机，Mac mini 只当常开的 iPhone 开发机。
2. 它能常开。苹果测的墙插功耗：M4（16GB / 256GB）空闲 4 瓦、满载 65 瓦；M4 Pro 高配（64GB / 8TB）空闲 5 瓦、满载 140 瓦。第三方空闲大约 2.6–6 瓦，插着万兆网卡大约再多 2 瓦。
3. 来电可以自己开机。文件保险箱和自动登录不能同时开。开着文件保险箱时，重启后要有人输密码，系统才继续起来；macOS 26 起可以经 SSH 输密码解开，不会自己完成。
4. 三个官方 CLI 在 macOS 上能装、能登录。Claude Code 默认把登录放进该用户的钥匙串；没人登录或只有 SSH 时，钥匙串是锁的，刷新登录不稳。
5. 现有笼子是 nftables 按账号拒绝出网，只留各自的本机代理口，并且已经在虚拟机里测过。macOS 的 pf 只能按用户拦 TCP/UDP，系统代查的 DNS 不在这个用户名下。
6. 本机 Mihomo、LuLu、已废弃的 `sandbox-exec` 都做不成这套笼子。要保住笼子，只能在 Mac 上再跑一台独立内核的 Linux 虚拟机（方案 C），安装包还得改成 arm64。
7. 基础款 M4 是 16GB 统一内存。再划 8GB 给虚拟机，会和 Xcode、模拟器抢内存。芯片和内存核对之前不要搬。
8. 功耗不是搬家的理由。开发机按现有决定本来就常开，NAS 还要存数据和备份。大脑多数时间在等模型，单核更快解决不了这个等待。
9. 出网只谈连通和防泄漏。不改时区、不改语言，不做任何伪装所在地的事。这和 ADR-0020 一致。

## 1. 常开一台 Mac mini

苹果的服务器指南写明：先接上显示器、键盘、鼠标，做完初次设置，之后才可以不接显示器当服务器。来源：<https://support.apple.com/guide/mac-mini/set-up-your-macmini-as-a-server-apd05a94454f/mac>。下面的开关都要在机器跟前先做一次。这次没有在这台 Mac 上点过，以它系统设置里看得到的那一项为准。

### 1.1 功耗：空闲和干活时各是多少

先分清两套数。苹果和评测测的是**墙上插座的整机功耗**，含电源损耗。Intel 给 N305 标的 15 瓦是处理器功耗，不是极空间整机，不能和下面的瓦数直接比。NAS 整机（硬盘、网卡、另外的虚拟机）这次没有同一把表的数字。

苹果自己的表，测的是「只开着访达、用默认节能设置」，满载是把处理器吃满的测试程序。发布日期 2026-09-21。来源：<https://support.apple.com/en-us/103253>。

| 机器 | 空闲 | 满载 | 谁测的、什么条件 |
| --- | --- | --- | --- |
| Mac mini（2024）M4，16GB，256GB | 4 瓦 | 65 瓦 | 苹果，墙插，只开访达 |
| Mac mini（2024）M4 Pro，64GB，8TB | 5 瓦 | 140 瓦 | 苹果，同上。这是表上那一档高配，不是每一档 Pro |
| M4，16GB，256GB | 2.6–2.7 瓦 | 平均 31.5 瓦，最高 62.5 瓦 | Notebookcheck，2024-11-16，表为 Metrahit Energy。多核测试时处理器大约到 21.5 瓦，并且能一直维持。外接显示器时空闲大约 2.8 瓦 |
| M4，32GB，1TB，带万兆网口 | 4.1 瓦（改走 Wi-Fi 之后）；插着万兆时大约 6 瓦 | `stress-ng` 31.2 瓦；Geekbench 多核 36 瓦；Cinebench 2024 大约 38–41 瓦 | Jeff Geerling，2024-11，墙插。他写万兆网卡大约多 2 瓦 |
| M4，另一台评测 | 3.5 瓦 | 最高 55 瓦 | Digitec，2024-11-22。风扇会转，芯片不降频 |
| M4 Pro 12 核，64GB，2TB | 2.54 / 2.59 / 2.79 瓦 | 平均 31.4 瓦，最高 70.1 瓦；Cinebench R23 多核平均大约 60 瓦 | Notebookcheck，2025-01-14 |
| M4 Pro（Tweakers 的样机） | 11.9 瓦 | Cinebench 2024 多核 79 瓦 | Tweakers，2024-11-07。空闲比上面高一截，条件（显示器、网卡）和别人不一样，不要取平均 |

「大脑在等模型、偶尔有一个 CLI 在忙、没有在编 Xcode」这种负载，没有人对着 Clio 测过。它落在空闲和满载之间，靠近空闲，不会靠近 65 瓦或 140 瓦那个满载。编 Xcode 才是会把整机拉到几十瓦的那种活。

低电量模式会把这个判断搅乱。苹果的节能设置写：低电量模式是给一直开着的电脑省电，并减小风扇声。来源：<https://support.apple.com/guide/mac-help/change-energy-settings-mchlp1168/mac>。有人在 M4（非 Pro）上测过，打开之后用 HandBrake 把 CPU 吃满，处理器不到 7 瓦。来源：<https://github.com/geerlingguy/sbc-reviews/issues/57>。这台机器要编译，这个开关不要开。

关机和睡眠也很低。Notebookcheck 的 M4：关机 0.12 瓦，睡眠 0.27 瓦。M4 Pro 样机：关机 0.1 瓦，睡眠 0.58 瓦。睡眠省电，但会弄断正在跑的编译和大脑，不能拿来当「常开」。

### 1.2 别让它自己睡

台式机：系统设置 → 节能。

- 打开「当显示器关闭时防止自动进入睡眠」。显示器关掉没关系，系统睡眠才会弄断 SSH 和编译。
- 「针对网络访问唤醒」只是睡眠时还能被叫醒去提供共享，不等于不睡。

来源：<https://support.apple.com/guide/mac-help/set-sleep-and-wake-settings-mchle41a6ccd/mac>、<https://support.apple.com/guide/mac-help/change-energy-settings-mchlp1168/mac>。

命令行对应 `pmset`（苹果开源树里的手册）：`sleep 0` 是不按空闲时间睡，`displaysleep 0` 是不关显示器。改设置要 root。`ttyskeepawake` 只在远程登录终端还活跃时挡住睡眠。`caffeinate -i` 适合包住一次长编译，不适合当成永久开关。断言只是建议，过热时系统仍可能睡。来源：<https://github.com/apple-oss-distributions/PowerManagement/blob/main/pmset/pmset.1>，<https://developer.apple.com/documentation/iokit/kiopmassertiontypepreventsystemsleep>。

### 1.3 断电之后能不能自己回来

2024 年及以后的 Mac mini，系统是 macOS 26.5 或更新时：系统设置 → 节能 →「接通电源时启动」选「总是」。插电、外接开关恢复、停电恢复，都会自动开机。关机后电源线一直插着的，拔掉再插上之前最好等大约 30 秒。来源：<https://support.apple.com/en-us/125517>。

更早的系统里，这项可能叫「电源故障后自动启动」，或者要用 `systemsetup -setwaitforstartupafterpowerfailure`。两套文案现在的帮助里都还在。`pmset` 里的 `autorestart` 和这份新菜单是不是一一对应，没有在这台机器上核对。来源同上一份 iPhone 开发机调研里引用的节能帮助：<https://support.apple.com/guide/mac-help/change-energy-settings-mchlp1168/mac>。

自己开机只表示机器通电了。文件保险箱若开着，通电之后会停在解锁，大脑和 SSH 都还没开始。见下一节。

### 1.4 自动登录、文件保险箱、没人坐在前面

自动登录：系统设置 → 用户与群组 →「自动登录为」。下次重启后生效。来源：<https://support.apple.com/en-us/102316>。

三条限制，同一页和用户与群组帮助都写了：

- 文件保险箱开着时，自动登录会被关掉。
- 用 Apple 账户密码登录的账号，也可能点不了。
- 不要给管理员开自动登录。别人只要重启这台 Mac，就拿到管理员权限。来源：<https://support.apple.com/guide/mac-help/change-users-groups-settings-mtusr001/mac>。

苹果芯片的数据盘本来就是加密的。打开文件保险箱，是再要求必须有人输入登录密码才能解开。来源：<https://support.apple.com/guide/mac-help/protect-data-on-your-mac-with-filevault-mh11785/mac>。所以「关掉文件保险箱」不是把磁盘变成明文，而是允许机器自己把系统启动完。代价是：开了自动登录之后，谁能按电源键重启，谁就进到那个自动登录的账号里。

没开文件保险箱、又开了自动登录：停电来电后，标准用户可以自己进桌面，登录钥匙串会解开，图形程序（模拟器、要弹窗的签名）才有会话。这是开发机无人值守想要的状态。

开了文件保险箱：自动登录不可用。macOS 26（Tahoe）起，事先开了远程登录的话，可以用 SSH **密码**把数据盘解开，然后 SSH 会断开一下，等系统继续启动。手册写的是密码，不是钥匙。和「SSH 只认钥匙」叠在一起还能不能解开，手册没写，标未核实。解开之后屏幕共享才可用。来源：公开转载的 `apple_ssh_and_filevault(7)`，<https://keith.github.io/xcode-man-pages/apple_ssh_and_filevault.7.html>。有人记录过：早期只在有线网卡上成功，macOS 26.5 之后 Wi-Fi 也可以。家里这台若要靠这个解开，优先插网线。来源：<https://www.jeffgeerling.com/blog/2025/you-can-finally-manage-macs-filevault-remotely-tahoe/>。这仍要人在线输一次密码，不是 NAS 虚拟机那种来电自己起来。

没人登录时：系统级的 launchd 服务可以跑（磁盘已经解开的前提下）。该用户的登录钥匙串不会解开。见第 2 节。

### 1.5 自动更新会重启

系统设置 → 通用 → 软件更新 → 自动更新里，「安装 macOS 更新」打开之后，系统会自己装更新。安装过程中 Mac 可能重启，中间是进度条或黑屏。来源：<https://support.apple.com/en-us/108382>，<https://support.apple.com/guide/mac-help/software-update-settings-on-mac-mchla7037245/mac>。

另一类后台更新（安全响应、XProtect 这类）默认会装，**不会**因此重启；有的要等下次重启才生效。来源：<https://support.apple.com/en-us/101591>。

常开机器：后台安全更新可以留着。不要打开「安装 macOS 更新」，改成有人在的时候自己装。否则夜里重启，加上文件保险箱，早上大脑是停住的，不是自己恢复的。服务器指南把自动更新标成可选，和这个判断一致。

苹果芯片做系统更新的人必须是宗卷所有者。这点和开发机调研相同，来源：<https://support.apple.com/guide/deployment/software-update-process-dep02c211f3e/web>。

### 1.6 用 launchd 跑后台服务

开机就要跑、不依赖某人登录的，放 `/Library/LaunchDaemons`，由系统的 launchd 拉起。跟某个用户走的，放那个用户的 `~/Library/LaunchAgents`。图形界面（Aqua）里的代理要等这个用户登录桌面才加载；手册另写了一种 Background 会话，可以不进图形界面就加载。两种都不是「这个用户已经图形登录」，登录钥匙串都不会因此解开。守护进程在系统上下文里，不知道谁登录了，也不能弹窗。苹果的旧文档把「用户代理只在该用户登录期间运行」写成总规则，现行 `launchctl` 手册把 Background 和 Aqua 分开了。来源除了下面两篇旧文档，还有 `launchctl(1)` 里对 session type 的说明。来源：<https://developer.apple.com/library/archive/documentation/MacOSX/Conceptual/BPSystemStartup/Chapters/CreatingLaunchdJobs.html>，<https://developer.apple.com/library/archive/documentation/MacOSX/Conceptual/BPSystemStartup/Chapters/DesigningDaemons.html>。

一份服务文件至少要有 `Label` 和 `ProgramArguments`。常驻再加 `RunAtLoad` 和 `KeepAlive`。要用别的账号跑，加 `UserName`（以及家目录、`WorkingDirectory`、环境变量、日志路径）。现行的启用方式以这台 Mac 上的 `man launchctl` 为准；公开转载的手册里，现在的接口是 `launchctl bootstrap` / `bootout`，`load` / `unload` 是旧接口。来源：<https://keith.github.io/xcode-man-pages/launchctl.1.html>。

`UserName` 只改进程的 unix 用户。它不会变成一次图形登录，也不会解开那个用户的登录钥匙串。钥匙串技术说明写明：数据保护钥匙串只在用户登录上下文里可用；launchd 守护进程处在系统上下文，只能看到系统钥匙串。来源：<https://developer.apple.com/documentation/technotes/tn3137-on-mac-keychains>。

所以 launchd 适合跑「不读登录钥匙串」的程序：本机 Mihomo、一个 Linux 虚拟机的宿主进程。不适合指望它替 Claude Code 解开钥匙串。

### 1.7 不接显示器：SSH 和屏幕共享

远程登录（SSH）：系统设置 → 通用 → 共享 → 远程登录。只允许需要的用户。只编译自己家目录时，可以先不开「允许远程用户全磁盘访问」。来源：<https://support.apple.com/guide/mac-help/allow-a-remote-computer-to-access-your-mac-mchlp1066/mac>。钥匙登录、关掉密码登录的做法，开发机调研第 1.5 节已经写过，这里不重复。和文件保险箱冲突的那一点见 1.4：预启动阶段的解开用的是密码。

屏幕共享和远程登录在同一组「共享」设置里。它要等系统真正起来之后才有画面。文件保险箱还锁着时，连不上屏幕共享，只能先按 1.4 用 SSH 解开。没有显示器时分辨率可能别扭，苹果的服务器指南要求的是「先接显示器设好再拔」，没有要求必须买一个假显示器。假显示器是社区做法，不算苹果的步骤。

从 Windows 来，地址走这台 Mac 在自建 Headscale 里的地址，不要走家里路由器的局域网地址。Tailscale 在 macOS 上的装法和「图形版依赖已登录用户、开源 tailscaled 才适合无人值守」已经写在开发机调研第 1.6 节，来源仍是 <https://tailscale.com/docs/install/mac> 和 <https://tailscale.com/docs/concepts/macos-variants>。

防火墙：服务器指南建议打开系统防火墙。那是**进来的连接**防火墙。打开之后如果 SSH 连不上，要在里面允许远程登录。它不管程序往外连。见第 3 节。

## 2. 大脑和三个官方 CLI 在 macOS 上

大脑是 Node.js 26 上的 TypeScript，存储用 Node 自带的 `node:sqlite`（ADR-0013）。Node 官方有 Apple 芯片的 macOS 安装包，这个模块在二进制里面，不用单独编译。和 Linux 的差别不在这里。这次没有在 Mac 上跑过 `node`。

三个 CLI 的官方安装，macOS 和 Linux 是同一类命令：

| 程序 | 官方安装 | 登录 |
| --- | --- | --- |
| Claude Code | 原生安装脚本，也可用 Homebrew。装完会在后台自己更新 | 第一次 `claude` 走浏览器。订阅、控制台或云厂商账号 |
| Codex CLI | 官方安装脚本 | 第一次 `codex` 选「用 ChatGPT 登录」或其他官方方式 |
| Gemini CLI | npm 全局安装，或 Homebrew。文档要求 macOS 15 或更新、Node 20 或更新 | 个人账号走浏览器「用 Google 登录」。文档把无界面用法指到 API 密钥或 Vertex，不是无人值守的浏览器登录 |

来源：

- <https://code.claude.com/docs/en/quickstart>
- <https://learn.chatgpt.com/docs/codex/cli.md>
- <https://github.com/google-gemini/gemini-cli/blob/main/docs/get-started/installation.mdx>
- <https://github.com/google-gemini/gemini-cli/blob/main/docs/get-started/authentication.mdx>

登录态存在哪，三家不一样。这是 macOS 比 Debian 虚拟机多出来的麻烦。

**Claude Code。** 官方认证文档：在 macOS 上，凭证放在加密的登录钥匙串里。钥匙串拒绝写入时（文档举例就是 SSH 会话里钥匙串锁着），改存 `~/.claude/.credentials.json`，权限 `0600`，和 Linux 同一条退路。有一种控制台登录要创建 API 密钥，钥匙串不可写时会直接失败，没有这条退路。设了 `CLAUDE_CONFIG_DIR` 时，文件和钥匙串条目都跟着那个目录走，不同目录不是同一次登录。来源：<https://code.claude.com/docs/en/authentication>。

**Codex。** 仓库里的登录存储定义了 `~/.codex/auth.json` 这种文件（或 `CODEX_HOME`）。配置项 `cli_auth_credentials_store` 可以改成钥匙串；不改时，仓库 issue 里对配置说明的摘录仍是「默认文件」。改成钥匙串不会自动把旧文件搬过去，要重新登录。来源：<https://github.com/openai/codex/blob/main/codex-rs/login/src/auth/storage.rs>，<https://github.com/openai/codex/issues/61313>。文件模式和现在虚拟机里「登录态是家目录里的文件」最接近。钥匙串模式会重新碰上「没人登录就读不出」。

**Gemini CLI。** 源码把 Google 登录交给系统钥匙串，服务名是 `gemini-cli-oauth`。钥匙串不可用时有文件退路；不同版本退路文件名不一样，以当时源码为准。来源：<https://github.com/google-gemini/gemini-cli/blob/main/packages/core/src/code_assist/oauth-credential-storage.ts>。官方认证页写的是：本机登录要有一台能和这个终端配合的浏览器；无界面时用 API 密钥或 Vertex。这和「订阅登录、令牌只交给官方程序」（ADR-0016）不是同一条路。无界面刷新 OAuth，官方没有按常驻服务来保证。

钥匙串按 macOS 用户分开。每个用户有自己的 `~/Library/Keychains/login.keychain-db`。图形登录会解开「登录」钥匙串。SSH 不会。launchd 守护进程更不会（第 1.6 节）。自动登录只能有一个用户，而且不能是管理员、不能开着文件保险箱。

因此在 macOS 上若硬要把 CLI 放进单独账号：

- 开发、模拟器要一个已登录的标准用户（开发机调研第 2.3 节：没人登录时模拟器不可靠）。
- 三个 CLI 账号不会是那个自动登录的用户，它们的钥匙串保持锁着。
- Claude Code 有机会退回文件；这次退回算不算「以后每次刷新都成功」，官方只写了拒绝写入时的退路，没写成无人值守承诺。
- Codex 可以明确用文件。Gemini 的官方无界面路径是 API 密钥，和订阅登录不是一回事。

虚拟机里的做法是：登录在有浏览器的电脑上完成，配置目录加密放好，启动时交给官方程序（ADR-0016）。那套不依赖 macOS 钥匙串。搬到 macOS 上会多一把「钥匙串锁」，不是少一把。

## 3. 笼子在 macOS 上能到哪一步

先对准现在真正落地的笼子，避免拿 ADR 的原文去比。

ADR-0020 写了「每个账号放进自己的网络命名空间」。`origin/feat/vm-deploy-cage` 的 `deploy/vm` **没有**网络命名空间。它做的是这些事，并且 README 写了 2026-12-13 在虚拟机里测过：

- 三个系统账号：`clio-claude`、`clio-codex`、`clio-gemini`。家目录 `700`。程序目录归 root，CLI 自己改不了、也升不了级。
- 只能经 `clio-cli` 启动：清掉环境变量和多余的文件描述符，丢掉全部特权，降到对应账号。只给它自己的代理入口。时区固定 `Asia/Shanghai`。
- nftables 表 `inet clio`：该账号只能连 `127.0.0.1` 上自己的端口（7891 / 7892 / 7893）。本机其他端口、局域网、外网、DNS、IPv6 都拒绝。
- Mihomo 每个入口一份域名规则，最后一条是拒绝。代理账号自己也只能连钉死的地址和系统 DNS，选不到节点时不能直连。
- 已知缺口：管理员有免密 sudo；三个 CLI 共用 `/tmp`。

下面每一项都按「能不能顶上这套已经测过的拒绝」来说。

### 3.1 分开的 macOS 用户

做得到。可以建标准用户，家目录按 unix 权限收成只有本人能读写。这能挡住「另一个普通用户直接读登录文件」。

防不住：

- 管理员仍能读这些家目录。开发机上的人通常就是管理员，和虚拟机里「管理员只在 SSH 时出现」不一样，日常编译、浏览器、npm 都在这台机器上。
- 没有网络命名空间，也没有每人一块独立的 `/tmp`。虚拟机脚本自己也还没把 `/tmp` 分开，这一点两边一样。
- 文件权限不管出网。账号分开只是笼子的一半。

### 3.2 pf 按用户拦出网

macOS 自带 pf。公开转载的 `pf.conf(5)` 有 `user` / `group`：规则看的是套接字属于哪个用户。出去的连接算打开它的那个用户。只对 TCP 和 UDP 有效，别的协议会忽略这项。用户 ID 在套接字创建时记下；先用 root 建套接字再降权，记下来的仍是 root。来源：<https://keith.github.io/xcode-man-pages/pf.conf.5.html>。

所以「这个 unix 用户只能访问 127.0.0.1 的某个端口」在 TCP/UDP 上写得出来，和 nftables 的 `meta skuid` 是同一类想法。有人在生产里用过「按用户把流量拐走」。这次没有在 Mac 上加载过规则，不能把「手册有这个关键字」写成「已经和虚拟机那次测试同等可靠」。

防不住，或和现成笼子不对等的地方：

- 系统 DNS。macOS 上普通程序解析域名，多半是把查询交给 `mDNSResponder`，那个进程不是 CLI 的用户。pf 的 `user` 规则匹配不到这次查询。虚拟机里是 CLI 账号自己连 DNS 也会被拒绝，解析只能发生在代理里。这一点是手册限制加上系统解析器的分工，没有在这台机器上抓过包。
- 非 TCP/UDP。手册写明用户匹配会忽略。无特权进程通常开不了原始套接字，所以这不是 CLI 随便就能用的旁路，但规则语义和 nftables「这个 uid 的一切都拒绝」不是同一句。
- 本机横向访问要另写规则。不写的话，CLI 用户仍可连大脑端口、别的本机服务。虚拟机的最后一条是对这三个 uid 全部拒绝。
- pf 是整机一张表。写错会伤到 Xcode、Tailscale 或系统更新。苹果自己的规则放在 anchor 里，系统更新可能动 `/etc/pf.conf`。要维持它，得有人看着，不像虚拟机里那张表只服务这一件事。
- root 可以卸掉 pf。管理员免密 sudo 在虚拟机里也是已知缺口，这一点两边一样。

### 3.3 系统自带的应用防火墙

系统设置里的防火墙管的是**别人连进来**。可以按 App 允许或拒绝传入，也可以不回应探测。来源：<https://support.apple.com/guide/mac-help/block-connections-to-your-mac-with-a-firewall-mh34041/mac>，<https://support.apple.com/guide/security/firewall-security-in-macos-seca0e83763f/web>。

它防不住 CLI 自己往外连。不能当笼子。

### 3.4 网络扩展内容过滤，以及 LuLu

苹果的 Network Extension 可以做内容过滤：按一次次网络流看是哪个程序发起的，然后允许或拒绝。自己写一个，要系统扩展、用户在系统设置里点允许，还要带 Network Extension 权利的签名。权利说明：<https://developer.apple.com/documentation/bundleresources/entitlements/com.apple.developer.networking.networkextension>。个人项目为了三个 CLI 去维护一个系统扩展，系统大版本更新时容易失效。不值得。

LuLu（Objective-See）是现成的、用这类扩展做的出站防火墙，许可证 GPL-3.0。可以装来用，不要把它的代码抄进 Clio。来源：<https://github.com/objective-see/LuLu>，<https://objective-see.org/products/lulu.html>。

它能做的：新程序第一次往外连时弹窗，按程序允许或拒绝。默认还可以放行苹果签名的程序和安装前就已经在的程序。

它防不住现在的笼子要的事：

- 规则是「这个程序能不能上网」，不是「这个账号只能访问这几个域名」。允许 Claude Code 之后，它去哪由它自己决定。
- 要人点允许。没人登录、弹窗没人接的时候，它不是虚拟机那种「默认拒绝」。
- 官方说明的安装路径就是系统扩展批准。扩展没批准、或更新之后掉了，过滤就不在。
- 不经过这个扩展的流量，它看不见。这是这类过滤的边界，不是 LuLu 独有。

GPL 程序只运行、不改它的源码放进仓库，和「不把 GPL 代码编进 Clio」不冲突。它仍然不是笼子。

### 3.5 sandbox-exec

命令本身会打印：`sandbox-exec` 已废弃，请改用 App Sandbox。这句话被引用在苹果自己的 containerization 仓库的 issue 里。来源：<https://github.com/apple/containerization/issues/737>。废弃多年，到 macOS 26 仍能跑，但没有一份「以后继续可用」的承诺。

App Sandbox 要在签名时带权利，是给 Mac App 用的，套不到「root 把官方 CLI 降权拉起来」这种启动方式。

Seatbelt 配置理论上能限制文件和网络。它不是支持的接口，也没有虚拟机里那种按域名的代理入口和「先查出口再启动」。不拿它当笼子。

### 3.6 在 Mac 上跑 Linux 虚拟机，把 deploy/vm 搬过去

这是唯一能把现有笼子原样留住的办法。客人系统必须是 **arm64**。用 QEMU 去模拟现在的 x86_64 Debian，会比 N305 还慢，不要这么做。脚本本身（bash、nftables、systemd）不挑 CPU；ADR-0014 的大脑安装包是 linux x64，因为 NAS 是 x86。搬过去要另出 linux arm64 的 Node、Mihomo、三个 CLI 和大脑。Mihomo 和 Node 都有 arm64 官方包。这不是把 NAS 上的虚拟磁盘文件拷过来就能开机。

| 办法 | 许可证 | 能不能跑现在这套脚本 | 隔离 |
| --- | --- | --- | --- |
| Lima | Apache-2.0 | 能。macOS 上默认用苹果的 Virtualization 框架开一台真正的 Linux 虚拟机，里面是自己的内核，systemd 和 nftables 都在。`plain` 模式可以关掉它替你挂的目录和端口转发 | 客人内核和 Mac 分开。这是方案 C 里最贴现有脚本的一种 |
| UTM | 前端 Apache-2.0；底下用了 QEMU 等 GPL/LGPL 组件 | 能。Apple 芯片上用苹果虚拟化跑 arm64，接近本机速度 | 同样是独立内核。图形程序为主，随开机拉起要以它自己的命令行为准，这次没试 |
| OrbStack | 闭源。个人、非商用可以免费；拿它做事赚钱要买许可证 | 能跑 systemd，看起来像一台 Linux 机器 | 官方写明：所有机器共用一个 Linux 内核，隔离机器也不是完整的安全边界。官方建议真正要防逃脱时用独立内核的虚拟机。不拿它当笼子 |
| 苹果的 `container` | Apache-2.0。要 Apple 芯片和 macOS 26 或更新 | 普通容器是「一个容器一台轻量虚拟机」，不是一台 Debian 上把 `deploy/vm` 铺开。`container machine` 能跑 systemd，但官方警告：它把 Mac 的家目录挂进去，用户名和权限跟 Mac 对齐，隔离比普通容器弱。早先的默认内核不带 nftables，0.9.0 的内核配置里才打开 | 不适合把现有笼子原样搬进去 |

来源：

- <https://github.com/lima-vm/lima>（Apache-2.0），<https://lima-vm.io/docs/faq/>
- <https://github.com/utmapp/UTM>，<https://getutm.app/licenses/>
- <https://docs.orbstack.dev/architecture>，<https://docs.orbstack.dev/machines/isolated>，<https://docs.orbstack.dev/faq>
- <https://github.com/apple/container>（Apache-2.0），<https://github.com/apple/container/blob/main/docs/container-machine.md>，<https://github.com/apple/container/issues/1002>

虚拟机里的笼子能防住的，和现在 NAS 上一样：CLI 账号除了自己的代理口之外连不出去，IPv6 和乱连 DNS 也会被拒绝，代理选不到节点就不能直连。

仍防不住的，也和现在一样：管理员在虚拟机里有 sudo；三个 CLI 若仍共用 `/tmp`，那是脚本自己写明的缺口。另外多出来的是：Mac 更新重启时，这台虚拟机一起停；内存和 Xcode 算在同一块统一内存里。

### 3.7 Mihomo 只在 macOS 上当本机代理

Mihomo 有 darwin arm64 的发布包，许可证仍是 GPL-3.0，和现在一样单独跑、不编进 Clio。来源：<https://github.com/MetaCubeX/mihomo>。

只听 `127.0.0.1`、不开 TUN、沿用现在的三个入口和域名规则：这和虚拟机里的代理配置是同一份思路，launchd 可以把它拉起来。它能防住的，只是**愿意走这个代理**的程序。虚拟机里 CLI 不走代理也出不去，是 nftables 的功劳，不是 Mihomo 的功劳。

在 Mac 上若只设 `HTTP_PROXY` / `HTTPS_PROXY`：

- 防得住：尊重这个环境变量、并且不自己另开连接的那些请求。
- 防不住：不看代理变量的连接、IPv6 直连、系统代查的 DNS、程序自己去连一个 IP。ADR-0013 已经写了：Node 自带的 fetch 默认不认 `HTTPS_PROXY`，要另开 `NODE_USE_ENV_PROXY`。官方 CLI 会不会每次都尊重代理，不能靠环境变量保证。

TUN 模式会建 `utun`，`auto-route` 把整机流量卷进去。文档写明 macOS 的设备名只能以 `utun` 开头。来源：<https://github.com/MetaCubeX/Meta-Docs/blob/main/docs/config/inbound/tun.md>。这样 Xcode、系统更新、Tailscale 和 CLI 走同一条隧道，写错规则就是全机断网，或者 CLI 跟别人一样直连。和「只有三个账号走代理」是相反的做法。

按进程名分流（`PROCESS-NAME`）看起来能补「谁走代理」。macOS 27 上有一个仍开着的 Mihomo issue：非苹果签名的程序匹配不到进程，规则不生效。根因评论到 2026-12 还在更新。来源：<https://github.com/MetaCubeX/mihomo/issues/3355>。不管根因最后怎么写，都不能把「按进程名」当成已经测过的笼子。

Tailscale 在 macOS 上若用菜单栏 App，也占一条虚拟网卡。和 Mihomo 的 TUN 谁先拿到流量，没有在这台机器上试过。虚拟机里的做法是 CLI 根本碰不到 `tailscaled` 的套接字，不依赖这条顺序。

## 4. 和 NAS 虚拟机放在一张表里

NAS 这一列的测速是任务里给出的 2026-12-13 实测（sysbench、fio），本报告没有重跑。跑分用的是公开的 Geekbench 6，**和 sysbench 不是同一个测试**，只能看量级。N305 的 Geekbench 来自笔记本样本，不是这台极空间，更不是只分到 4 个核的虚拟机。

| | NAS 上的 Debian 虚拟机（N305，分了 4 核、8GB） | Mac mini 上直接跑 macOS | Mac mini 上的 Linux 虚拟机 |
| --- | --- | --- | --- |
| 性能 | 任务实测：sysbench 1 线程 3546 events/s，4 线程 12768；fio 顺序写 1.6GB/s。公开 Geekbench 6：N305 单核平均约 1274、多核约 4681（Notebookcheck，多台机器，不是这台 NAS） | Geekbench 6：M4 单核 3838、多核 15072；M4 Pro 12 核单核 3928、多核 20617（Notebookcheck）。单核大约是那些 N305 样本的三倍。大脑多数时间在等模型，这三倍换不来体感 | arm64 虚拟化接近本机，仍比 N305 宽裕。模拟 x86 则不要。磁盘没有和 1.6GB/s 那次 fio 对过的数字 |
| 功耗 | 处理器标称 15 瓦，整机墙插这次没测。NAS 为了数据和知识库本来就要开着 | 空闲大约 4 瓦（苹果）到 6 瓦（插着万兆）。编译可以到几十瓦。开发机按 ADR-0015 本来就要常开，这几瓦不是新增加的一台机器 | 虚拟机自己再吃一点，整机仍是上面那个 Mac。低电量模式不要开 |
| 断电恢复 | 虚拟机设成随 NAS 开机。`deploy/vm` 记录了虚拟机重启后防火墙先于代理起来。整台极空间断电再来电有没有测过，这份 README 没写 | 2024 款 + macOS 26.5 可以来电自启。文件保险箱开着就要人输密码。自动登录只能在关掉文件保险箱、且不是管理员时用 | 跟 Mac 一起停、一起起来。Mac 卡在文件保险箱时，虚拟机也起不来 |
| 更新重启 | Debian 开了自动安全更新。内核更新仍可能要重启虚拟机，起来之后笼子还在。系统大升级前可以用 NAS 的虚拟机快照（ADR-0014） | 「安装 macOS 更新」会自己重启，可能再撞上文件保险箱。后台安全更新本身不重启 | Mac 一重启，虚拟机停。客人系统里还可以继续用现在的自动安全更新 |
| 隔离 | 已测：按 uid 拒绝，只留三个本机代理口；IPv6、DNS、局域网、别家入口都不通。缺口是管理员 sudo 和共用 `/tmp`。ADR 写的网络命名空间还没落地 | 账号和家目录权限做得到。出网没有同等测试。pf 的用户规则盖不住系统 DNS。钥匙串多一把锁 | 把已测的那套放进独立内核，隔离和 NAS 上同一档。OrbStack 那种共内核不算 |
| 维护 | 脚本和测试已经在这个分支上。大脑安装包是 linux x64 | 要新写 launchd、pf、钥匙串策略，并且和 Xcode、Tailscale、系统防火墙抢同一台机器。系统大版本会动 pf 和扩展 | 多维护一个虚拟机软件。安装包改 arm64。脚本可以少改 |
| 和 Xcode | 不在同一台机器上，编译再吵也不占大脑的 8GB | 统一内存。基础款 16GB 里 Xcode 加模拟器再加三个常驻 CLI，会挤在一起。编译时几十瓦、风扇转，大脑跟着变慢 | 虚拟机若仍要 8GB，16GB 的机器上剩下的不够 Xcode 舒服地用。24GB 及以上才值得再谈 |
| 数据在哪 | 活数据在 NAS 的固态上。虚拟机快照、Litestream 到异地、每天整包，都写在 ADR-0014 里 | 活数据改到 Mac 的单块固态上。FileVault 和自动登录二选一。机器比 NAS 好搬走 | 活数据在虚拟磁盘里，仍在这块固态上。备份仍应落到 NAS 和异地，不能只留在 Mac 里 |

N305 的 Geekbench 出处：<https://www.notebookcheck.com/Intel-Core-i3-N305-Prozessor-Benchmarks-und-Specs.678896.0.html>。M4 / M4 Pro 的 Geekbench 出处是前面第 1 节的两篇 Notebookcheck 评测。

## 5. 三种分工

### 方案 A：大脑留在 NAS，Mac mini 只当开发机

就是现在的 ADR-0014 加 ADR-0015。手机仍经私人网络连 NAS。Mac 负责 Xcode、签名、模拟器和 libtailscale 的 iOS 构建。出网笼子留在已经测过的虚拟机里。

理由：笼子不用重做；编译和大脑不抢内存；断电后虚拟机按 NAS 的开机策略起来，不卡在文件保险箱；活数据留在为磁盘准备的那台机器上。M4 更快，但大脑在等网络，不是在等 CPU。

反方：两台机器都常开，多一个 Tailscale 节点和一套更新。极空间的虚拟机若哪天不起，Mac 空着也帮不上。8GB 要养大脑、知识库和三个 CLI，ADR-0014 自己写了靠限内存兜住，可能仍紧。Mac 一天里大部分时间只是在等编译，没有发挥「中枢」这个说法。

### 方案 B：大脑搬上 macOS，NAS 只存数据和备份

一个系统，官方 CLI 的文档就是按 Mac 写的，第一次登录可以用屏幕共享，少一层虚拟机。

反方，也是这份报告不选它的原因：出网退回到「请程序自己走代理」，第 3 节写了这防不住直连和系统 DNS。钥匙串在无人登录时是锁的，和「常开、重启自己回来」撞车。文件保险箱和自动登录只能留一个。Xcode 和大脑挤在同一块内存里。活数据离开 NAS 的快照。NAS 若仍存备份和知识库，它也关不掉，并没有少一台机器。

### 方案 C：Mac mini 上跑 Linux 虚拟机当大脑

用 Lima 或 UTM（苹果虚拟化、arm64 Debian），把 `deploy/vm` 放进去。笼子保持已测的那一档。NAS 改成备份和大数据盘。

理由：这是「以后能搬到 Mac mini」里唯一还守得住 ADR-0020 的走法。单核和内存带宽都比 N305 宽裕。

反方：基础款 16GB 不够同时放 8GB 虚拟机和 Xcode。要新的 arm64 安装包，不是把现有 x64 包拷过去。多一个虚拟机软件要跟着 macOS 升级。Mac 自己重启或卡在文件保险箱时，大脑一起停。OrbStack 和苹果的 `container machine` 看起来省事，隔离不够，不能拿来顶替。

### 建议

现在用 **方案 A**。ADR-0014 写的「以后能整体搬到 Mac mini」先理解成方案 C，不要理解成方案 B。等下面两件至少有一件成立，再开方案 C，而不是现在就搬：

- 这台 Mac 的内存在 24GB 及以上，并且接受编译时和虚拟机抢 CPU；
- NAS 上的虚拟机真的养不起大脑加三个 CLI，或者极空间重启后虚拟机起不来（这是技术方案里的第 0 步，还没在这份调研里被替代）。

用不用 T3 Code 当基座，不改变这个选择。它是 MIT 的 TypeScript，Node 26 在 Linux 和 macOS 上都能跑。差的是笼子和开机恢复，不是语言。

## 6. 连通和防泄漏

项目决定已经写在 ADR-0020：地区政策按人实际所在的地方算；不改时区，不改语言去迎合出口；代理只解决连得上和不漏。本报告不研究、也不建议任何让服务把地点认错的做法，包括改时区、改语言、改地区。

连通：DeepSeek、硅基流动、异地备份、联网搜索直连；OpenAI、Anthropic、Google、Telegram 默认走 Mihomo。这套分流放在哪台机器上都能配。Mac 上若只把 Mihomo 当成系统代理或 TUN，会把不该走代理的 Xcode 和苹果更新卷进去。三个 CLI 仍应各有一个只放行自家域名的入口，和 `deploy/vm/egress/listeners.yaml` 一样，最后一条是拒绝。

防泄漏要比的是「CLI 不听话时会不会直连出去」：

- 虚拟机里会。nftables 按账号拒绝，2026-12-13 测过直连、IPv6、DNS、局域网和别家入口。
- macOS 上只设代理变量，不会。程序可以不走代理。
- macOS 上加 pf 的用户规则，TCP/UDP 直连有机会被拦住，系统 DNS 仍不在这个账号下。没有抓包之前，不能把它写成已经防住。
- Mac 上的 Linux 虚拟机，和 NAS 上同一套规则，泄漏面才回到已经测过的那一档。

苹果自己的系统更新、iCloud、Xcode 下载走 Mac 的正常网络。它们不是 CLI，不必关进笼子。笼子要保证的是三个 CLI 用不上这条正常网络。

## 还没在这台机器上核对的

- 芯片是 M4 还是 M4 Pro，内存是 16GB 还是更大，macOS 版本是否已经到 26.5（来电自启和 SSH 解开文件保险箱都看版本）。
- 极空间整机的墙插功耗，以及整台 NAS 断电再来电后虚拟机是否自己起来。手头只有虚拟机重启的记录。
- 在 Mac 上加载 pf `user` 规则之后，CLI 的 DNS 和 IPv6 实际走哪。
- Claude Code 在「该用户从未图形登录」时，刷新登录是稳定写进文件，还是中途又去要钥匙串。
- M4 上没有和 NAS 那次 sysbench、fio 同一套命令的数字。不要把 Geekbench 的倍数当成搬家收益。
