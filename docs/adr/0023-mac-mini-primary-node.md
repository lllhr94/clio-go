# Mac mini 当主节点，NAS 改存数据和备份

> 本篇取代 ADR-0014 里「大脑放在 NAS 虚拟机上、平时就在那里写」的部分。NAS 改为存数据和备份，并当第一备用节点（ADR-0022）。虚拟机的装法、systemd 和回滚仍见 ADR-0014，那是备用节点接管时用的。TypeScript 大脑本身仍见 ADR-0013。

主人的 Mac mini 放在家里，常开。按最低配 16GB 内存、256GB 硬盘来安排。它是主节点：大脑由 launchd 常驻，和 Mac 桌面端分成两个进程，关掉窗口大脑不停。同一台机器仍给 iPhone 编译、签名、装机（ADR-0015）。官方 CLI 直接装在这台 Mac 上。

## 出网，不做笼子

网络用 FlClash 这一类代理的 TUN 模式接管整机，和主人的 Windows 现在一样。Mac 上不做 CLI 笼子。

主人定这条，三条理由：个人自己用；和现在 Windows 上的用法一致；16GB 内存紧，再开一间笼子或一台 Linux 虚拟机会和 Xcode、模拟器抢内存。

代价写明：

- 官方 CLI 和人同一个账号，能读到这个账号下的文件。
- 要紧的操作仍要主人批准（ADR-0005）。笼子不在，挡不住 CLI 自己去读文件，靠批准和档位。
- TUN 接管的是整机。规则写错，编译、系统更新和私人网络会一起受影响。代理断了就是断网，不偷偷改成直连（ADR-0020）。

NAS 上的笼子留下，只在 NAS 接管、当上主节点之后用（ADR-0020）。

## 磁盘和来电

- 文件保险箱（FileVault）开着。
- 不自动登录。文件保险箱开着时，系统本来也不允许自动登录。
- 不自动安装 macOS 更新。夜里自己重启，会再卡在文件保险箱上。
- 停电来电后，经 NAS 跳板，在家里的网上用 SSH 解开一次。这是 macOS 26 的功能，做成手机上点一下。

解开之前，大脑和私人网络都还没起来。这一步不走 Headscale。解开用的是登录密码。密码放在手机的哪一处，这篇不写，也不进仓库。

## 私人网络

这台 Mac 用自己的 Tailscale 身份，节点钥匙不进备份（ADR-0022）。身份跟着 launchd 里的大脑走，用 ADR-0006 已经定的内嵌方式，不等有人登录桌面。菜单栏里的 Tailscale 要等用户登录，不拿它当这台主节点的连接。

数据盘还锁着的时候，内嵌的这段也还没起来。解开文件保险箱走家里的网，经 NAS 跳进去。

## 和 NAS、编译的关系

活数据的库在 Mac 上，由 Litestream 抄到 NAS（ADR-0022）。256GB 的系统盘不留唯一的一份。NAS 平时不打开那份库。它接管之后才打开，并启用笼子。

iPhone 平时在 Windows 的 WSL 链路里编（ADR-0015）。这台 Mac 上的 Xcode 只在要用模拟器、量帧时才开；开的时候会挤，也不把大脑搬回 NAS 来躲开它。

## 待定

- 停电后经 NAS 跳板远程解开磁盘，要用 Mac 的登录密码。这一步怎么做成手机上点一下、密码放在哪，还没定；密码不进仓库，也不明文放在 NAS 上。
- 解开磁盘之后如果没有人登录图形界面，钥匙串是锁的（见下）。三家官方 CLI 在这种状态下能不能用，Mac 到货后先实测，再定要不要改用各家官方给无界面机器的登录方式。

考证知识库仍按 ADR-0019 放在 NAS 虚拟机里，只听虚拟机本机，外面连不到。大脑改到 Mac 之后，不再和它在同一台机器上。Mac 上的大脑怎么访问它，还没定。不在这篇里把知识库暴露到私人网络上。

## Considered Options

- **大脑留在 NAS，Mac mini 只当编译机**（ADR-0014，调研里的方案 A）：笼子已经在虚拟机里测过，编译和大脑不抢一块内存。主人改成大脑放在 Mac 上。NAS 改成存储和第一备用。
- **在 Mac 上再跑一台小 Linux 虚拟机，把现有笼子搬进去**（Lima，Apache-2.0；调研里的方案 C）：客人是独立内核，nftables 能原样留下。16GB 上要再划内存给虚拟机，和 Xcode 挤在一起。主人不定这条。
- **用 macOS 的 pf 或 LuLu 做一间轻笼子**：pf 按用户拦 TCP/UDP，盖不住系统代查的 DNS。LuLu 管的是「这个程序能不能上网」，不是「这个账号只能访问这几个域名」。做不成和 NAS 上同等的笼子。主人的决定是 Mac 上不做，不拿它们冒充。
- **关掉文件保险箱，来电后自动登录**：谁能按电源键，谁就进到那个账号。不选。等人经家里的网解开一次。

## Consequences

- Mac 卡在文件保险箱里时，主节点是停的。不会自动切到 NAS（ADR-0022）。手机上点一下解开；点不了，由主人决定要不要硬切。
- 没人登录图形界面时，登录钥匙串是锁的。官方 CLI 若把登录放进钥匙串，launchd 拉起的进程可能读不到。登录放在文件里的那一家不受这一条影响。哪一家在这台机器上读不读得到，还没在机器上核对。
- CLI 能读到同一账号的文件。批准仍要过（ADR-0005）。这比 NAS 上的笼子松。
- 整机 TUN 和 Tailscale 谁先拿到流量，还没在这台机器上试过。冲突时要人看出来，不靠程序偷偷改道（ADR-0022）。
- `agy` 有没有 Linux 版还待核对（ADR-0016）。核对之前，不能假设 NAS 接管后 Gemini 这一路和 Mac 上是同一个命令。
- 16GB 里同时有系统、大脑、三个官方 CLI、TUN 代理，以及 Xcode 和模拟器。编译的时候会挤。这是不做笼子换来的，不另开一台虚拟机去躲。

## 来源

- 调研（不在本分支）：`origin/docs/v2-base-research` 的 `docs/research/v2-base/mac-mini-hub.md` 建议大脑先留在 NAS，并写了文件保险箱、钥匙串和 macOS 上做不成同等笼子。`origin/docs/v2-remote-research` 的 `docs/research/v2-remote/remote-apps-and-mac-node.md` 建议用 Lima 把笼子缩小后搬上 Mac。主人改成直接装在 Mac 上、不做笼子。文件保险箱用 SSH 解开、不自动登录、不自动安装 macOS 更新，仍按这两篇里核对过的系统行为
- <https://support.apple.com/guide/mac-help/protect-data-on-your-mac-with-filevault-mh11785/mac>：打开文件保险箱之后，要有人解开数据盘
- <https://keith.github.io/xcode-man-pages/apple_ssh_and_filevault.7.html>：macOS 26 起可以用 SSH 解开还锁着的数据盘
- [lima-vm/lima](https://github.com/lima-vm/lima)（Apache-2.0）：考虑过，不采用
- [objective-see/LuLu](https://github.com/objective-see/LuLu)（GPL-3.0）：只运行也不当笼子，源码不编进 Clio
