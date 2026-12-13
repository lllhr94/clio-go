日期：2026-12-13。来源：Claude 调研子代理。状态：已采纳。

# Mac mini 无界面开发 iPhone App：开箱到第一周

调研日期：2026-12-13。只读官方文档和上游仓库，没有改本仓库。

读法：每条操作后面的链接是依据。写着「未核实」的句子不要当成已经在你这台机器上试过。版本号会变，**以你 Mac 上命令打出来的帮助为准**，尤其是 `xcodebuild -help`、`xcrun simctl help`、`xcrun devicectl help`、`man security`。

这台机器的用法：人坐在 Windows 前，Mac mini（Apple 芯片）放在家里一直开着。App 是 UIKit + SwiftUI，最低 iOS 26，业务代码放在 Swift Package 里，外面套一个很薄的 Xcode App 工程。编译、测试、装到手机都走 SSH。签名用已有的 P12 和描述文件，不上架。另外要把官方 `libtailscale` 编成 iOS 静态库链进 App，协调服务器是自建 Headscale，不是 Tailscale 公司的控制面。

---

## 0. 先看清你手里的系统版本

不要凭「2026 年末」猜版本号。插上显示器，打开苹果菜单 → 关于本机，记下 macOS 版本。

文档站上目前能打开这些发布说明：

- macOS 27 的名字是 Golden Gate，SDK 随 Xcode 27 一起提供：<https://developer.apple.com/documentation/macos-release-notes/macos-27-release-notes>
- Xcode 27 带 Swift 6.4，以及 iOS 27、iPadOS 27、macOS 27 等 SDK。它要求 Mac 至少是 **macOS Tahoe 26.6**。真机调试支持 **iOS 17 及以后**：<https://developer.apple.com/documentation/xcode-release-notes/xcode-27-release-notes>
- 发布说明目录里还有 Xcode 27.1、27.2，以及 Xcode 27.3 RC：<https://developer.apple.com/documentation/xcode-release-notes>
- 若只要能编 iOS 26，Xcode 26 就带 iOS 26 SDK，它要求 macOS Sequoia 15.6 或更新：<https://developer.apple.com/documentation/xcode-release-notes/xcode-26-release-notes>

2026 年 9 月的「用终端下载 macOS」帮助里，举例版本仍是 `26.6.2`：<https://support.apple.com/en-us/102662>。所以「最新」以软件更新窗口为准，不要假设一定是 27。

最低部署目标设成 iOS 26、用更新的 SDK 编译，是正常做法：Xcode 27 的真机调试范围包含 iOS 17 及以后。工程里的设置叫 Minimum Deployments，命令行里对应的构建设置是 `IPHONEOS_DEPLOYMENT_TARGET`（用 `xcodebuild -showBuildSettings` 能看到当前值）。

---

## 1. 开箱设置清单

Apple 写明：先接上显示器、键盘、鼠标，做完初次设置，之后才可以不接显示器当服务器用。

来源：<https://support.apple.com/guide/mac-mini/set-up-your-macmini-as-a-server-apd05a94454f/mac>

下面按这个顺序做。前半段必须在 Mac 跟前做，SSH 是后半段才有的。

### 1.1 系统更新

1. 苹果菜单 → 系统设置 → 通用 → 软件更新。只显示这台 Mac 能装的版本。
2. 同一页可以打开自动更新。Apple 的服务器指南把这一项标成可选：安全更新可以自动装，也可以改成你自己决定何时装。自动更新会重启，重启时空着跑的编译会断。家里这台建议先手动更新到你要的版本，再决定要不要开自动。

来源：

- <https://support.apple.com/en-us/102662>
- <https://support.apple.com/guide/mac-mini/set-up-your-macmini-as-a-server-apd05a94454f/mac>

终端下载完整安装包（不是日常小更新）的官方例子：

```bash
softwareupdate --list-full-installers
softwareupdate --fetch-full-installer --full-installer-version 26.6.2
```

把版本号换成 `--list-full-installers` 里列出的、你这台机器能用的号。装完安装包会出现在「应用程序」里。

Apple 芯片的 Mac 做系统更新时，执行的人必须是**宗卷所有者**（volume owner）。macOS 12.3 及以后，增量更新可以由本地用户授权；完整安装包（UMA）仍要本地管理员。

来源：<https://support.apple.com/guide/deployment/software-update-process-dep02c211f3e/web>

### 1.2 断电后自动开机

系统设置 → 节能 → 「接通电源时启动」弹出菜单。

菜单含义（节能设置帮助）：

| 选项 | 行为 |
| --- | --- |
| 永不 | 要按电源键才开机 |
| 电源故障后 | 停电前是开着的，来电后再开机 |
| 总是 | 只要重新接上电源就开机 |

来源：<https://support.apple.com/guide/mac-help/change-energy-settings-mchlp1168/mac>

另有一篇更窄的说明：macOS 26.5 或更新，且 Mac mini 是 2024 年或更新的机型时，把「接通电源时启动」设为「总是」后，插电、外接开关恢复供电、停电恢复，都会自动开机。关机后如果电源线一直插着，拔掉再插上之前最好等大约 30 秒，让电源放电。

来源：<https://support.apple.com/en-us/125517>

Mac mini 服务器指南把这一项写成必做：系统设置 → 节能 → 「接通电源时启动」。

来源：<https://support.apple.com/guide/mac-mini/set-up-your-macmini-as-a-server-apd05a94454f/mac>

终端里还有一条旧接口（Apple 终端帮助）：

```bash
sudo systemsetup -setwaitforstartupafterpowerfailure 0
```

秒数必须是 0，或 30 的倍数。同一页写明也可以用节能设置来做这件事。

来源：<https://support.apple.com/guide/terminal/apd7d247a89-3560-4c3b-a471-3e66ff607040/mac>

你的机型如果菜单里只有「电源故障后自动启动」、没有「接通电源时启动」，用看得到的那一项。两套文案同时存在于现行帮助里，以你这台的系统设置为准。

### 1.3 自动登录

系统设置 → 用户与群组 → 「自动登录为」→ 选账户 → 输入密码。下次重启后生效。

来源：<https://support.apple.com/en-us/102316>

必须先看的限制：

- **文件保险箱（FileVault）开着时，自动登录会被关掉。** 同一篇支持文档写明了。
- 账户若用 Apple 账户密码登录，也可能点不了，提示「加密个人文件夹的用户无法自动登录」。
- Apple 明确写：**不要给管理员账户开自动登录。** 别人只要重启这台 Mac，就拿到管理员权限。

来源：

- <https://support.apple.com/en-us/102316>
- <https://support.apple.com/guide/mac-help/change-users-groups-settings-mtusr001/mac>

和无界面编译的关系：模拟器、钥匙串都依赖「有一个用户已经登录」。自动登录就是为了停电或系统更新重启之后，不必跑去按键盘。折中做法符合 Apple 的警告：另建一个**标准用户**（不是管理员）给自动登录和日常 SSH 编译用；管理员留给系统更新。标准用户也能装 Xcode、跑 `xcodebuild`，只要工程目录在他的家目录里。

锁屏密码：系统设置 → 锁定屏幕 → 「在屏幕保护程序开始或显示器关闭后要求密码」。无显示器时这一项不挡 SSH，但会挡「需要图形会话才能点允许」的签名弹窗。见第 2.5 节。

来源：<https://support.apple.com/en-us/102316>

### 1.4 防休眠

台式机：系统设置 → 节能。

1. 打开「当显示器关闭时防止自动进入睡眠」。
2. 「针对网络访问唤醒」可以开。它的作用是睡眠时仍能被叫醒去提供共享；**它不等于不睡眠**。要一直醒着，靠上面那条「防止自动睡眠」。

来源：

- <https://support.apple.com/guide/mac-help/set-sleep-and-wake-settings-mchle41a6ccd/mac>
- <https://support.apple.com/guide/mac-help/change-energy-settings-mchlp1168/mac>

显示器自己关掉没关系（省电，也没有显示器）。锁定屏幕里把「接通电源适配器且不活跃时关闭显示器」设成一个较短时间即可。系统睡眠才是会弄断 SSH 和编译的那个。

来源：<https://support.apple.com/guide/mac-help/set-sleep-and-wake-settings-mchle41a6ccd/mac>

命令行（Apple 随系统发布的 `pmset` 手册，开源树）：

- `sleep 0` 表示从不按空闲时间睡眠。`displaysleep`、`disksleep` 同样，`0` 表示关闭该计时器。
- 改设置必须 root。
- `ttyskeepawake`：有活跃的远程登录终端时，阻止空闲睡眠。终端要「不活跃」超过系统睡眠计时器，才算不活跃。
- `caffeinate -i`：这条命令活着的时候，阻止空闲睡眠。适合包住一次很长的编译，而不是当成永久开关。

```bash
sudo pmset -a sleep 0 displaysleep 10
sudo pmset -a ttyskeepawake 1
pmset -g
pmset -g assertions
```

来源：

- <https://github.com/apple-oss-distributions/PowerManagement/blob/main/pmset/pmset.1>
- <https://github.com/apple-oss-distributions/PowerManagement/blob/main/caffeinate/caffeinate.8>
- 断言只是建议，低电量或过热时系统仍可能睡：<https://developer.apple.com/documentation/iokit/kiopmassertiontypepreventsystemsleep>

`pmset -g custom` 里若还能看到 `autorestart`，那是「停电后重启」的命令行对应项。手册提了这个设置名。你的系统若已改用「接通电源时启动」菜单，以菜单为准。**`autorestart` 和那份新菜单是否一一对应：未核实。**

防火墙：服务器指南建议打开。系统设置 → 网络 → 防火墙。打开之后如果 SSH 连不上，回到防火墙里确认「远程登录」被允许传入。

来源：<https://support.apple.com/guide/mac-mini/set-up-your-macmini-as-a-server-apd05a94454f/mac>

### 1.5 远程登录（SSH），只用钥匙

图形界面：

1. 系统设置 → 通用 → 共享 → 远程登录 → 打开。
2. 「允许访问」选「仅这些用户」，只放那个开发账户。
3. 若远程命令要读受保护的目录（例如别的用户的资料、部分 `~/Library`），打开「允许远程用户全磁盘访问」。只编译自己家目录里的工程，可以先不开。
4. 同一页会写出一条 `ssh 用户名@地址`，那是给局域网用的。你从 Windows 走 Tailscale 时，地址换成这台 Mac 的 Tailscale IP。

来源：<https://support.apple.com/guide/mac-help/allow-a-remote-computer-to-access-your-mac-mchlp1066/mac>

Windows 上生成钥匙（系统自带 OpenSSH 客户端）：

```powershell
ssh-keygen -t ed25519 -f $env:USERPROFILE\.ssh\id_ed25519_macmini
```

把 `.pub` 那一行放到 Mac 上这个账户的 `~/.ssh/authorized_keys`。macOS 自带的 `sshd` 接受 `ssh-ed25519`。目录和文件权限必须是：家目录不要让别人可写，`~/.ssh` 为 `700`，`authorized_keys` 为 `600`。否则 `sshd` 在 StrictModes 下会拒绝这把钥匙。

来源：手册页 `sshd(8)` 的 AUTHORIZED_KEYS 一节（Xcode/macOS 自带手册的公开转载）：<https://keith.github.io/xcode-man-pages/sshd.8.html>

关掉密码登录：Apple 的图形界面帮助只讲了「输入密码」，没有提供「只允许钥匙」的开关。这一步改的是 OpenSSH 的 `sshd_config`。先看 `/etc/ssh/sshd_config` 开头有没有 `Include /etc/ssh/sshd_config.d/*.conf`。有的话新建一个片段文件，不要改主文件（系统更新可能换掉主文件。**「macOS 27 的软件更新会不会覆盖 `/etc/ssh/sshd_config`」：未核实**，所以优先用 Include 片段）。

```bash
# 文件名自定，例如 /etc/ssh/sshd_config.d/10-key-only.conf
PasswordAuthentication no
KbdInteractiveAuthentication no
```

然后**另开一个已经用钥匙登进去的窗口**，再测新连接。确认钥匙能进之后，才关掉原来的窗口。测的时候看生效值，不要只看文件：

```bash
sudo sshd -T | grep -E 'passwordauthentication|kbdinteractiveauthentication'
```

两行都应是 `no`。旧文稿里的 `ChallengeResponseAuthentication` 是旧名字，现行 OpenSSH 用 `KbdInteractiveAuthentication`。只关 `PasswordAuthentication`、不关键盘交互时，密码提示可能还在。这是 OpenSSH 的行为，不是 Apple 帮助页上的原句。

来源：<https://keith.github.io/xcode-man-pages/sshd_config.5.html>（`PasswordAuthentication`、`KbdInteractiveAuthentication`、`AuthenticationMethods`）

改完不必为了「重启 sshd」去杀现有连接。macOS 的远程登录是按连接启动的；新连接会读新配置。**这一点在旧的社区讨论里常见，不是 Apple 帮助页的原句，标未核实。** 稳妥做法：改完用新窗口试钥匙登录，成功后再关密码。

### 1.6 在 Mac 上装 Tailscale，接到自建 Headscale

官方客户端要求 macOS Ventura 13 或更新。三种装法里，Tailscale 建议优先用他们软件包服务器上的**独立版**（不经过 Mac App Store，不强制 Apple 账户）。Mac App Store 版跑在沙盒里，限制更多。开源的 `tailscale` + `tailscaled` 没有图形界面，走内核 `utun`，Tailscale 写明：**只建议有经验的 macOS 管理员做无人值守安装时用。**

来源：

- <https://tailscale.com/docs/install/mac>
- <https://tailscale.com/docs/concepts/macos-variants>

家里这台一直开着、人主要从 SSH 进来：独立版菜单栏应用需要用户已登录（你已经开了自动登录，这一点对得上）。若你希望 VPN 不依赖图形会话，用他们文档里的开源 `tailscaled`。**独立版在自动登录完成之前会不会自己连上：未核实。**

接到 Headscale，不要先用普通账号登录 Tailscale 公司。Headscale 的 Apple 文档写了两条：

命令行（把地址换成你的 Headscale，必须是它对外的 `https://` 根地址）：

```bash
tailscale login --login-server https://headscale.example.com
```

图形界面：按住 Option 点菜单栏 Tailscale 图标 → Debug → Custom Login Server → Add Account → 填同一个 URL。

来源：<https://github.com/juanfont/headscale/blob/main/docs/usage/connect/apple.md>

Tailscale 自己的文档是同一条命令，并且写明：自定义协调服务器的默认对比对象是 `https://controlplane.tailscale.com`。他们还写：菜单栏「账户」里添加自定义服务器的点法，**只有这台客户端里已经登录过至少一个 tailnet 时才可用**；一台都没有时，用上面的 CLI。

来源：<https://tailscale.com/docs/how-to/set-up-custom-coordination-server>

无界面、不想开浏览器时，用 Headscale 的预授权钥匙。在 **Headscale 服务器**上（不是在 Mac 上）：

```bash
headscale auth keys create <用户名>
```

默认 1 小时、只能用一次。然后在客户端：

```bash
tailscale up --login-server https://headscale.example.com --auth-key <钥匙>
```

这条 `tailscale up --auth-key` 写在 Headscale 的「Linux/BSD 客户端」入门里。Apple 那一页写的是 `tailscale login --login-server`，**没有**把 `--auth-key` 写进去。所以「在 macOS 独立版上执行 `tailscale login --login-server … --auth-key …`」是把两页拼起来的推断，**未核实**。第一次请接上显示器，用 Apple 那一页的图形界面或 `tailscale login` 走完浏览器登记，确认 `tailscale status` 能看到这台 Mac。以后重启要不要重新 login，以 `tailscale status` 为准。

来源：<https://github.com/juanfont/headscale/blob/main/docs/usage/getting-started.md>

浏览器那一步在 Headscale 上收尾。入门文档写的登记命令是：

```bash
headscale auth register <AUTH_ID> <用户名>
```

容器部署则是 `docker exec -it headscale headscale auth register …`。

独立版如果终端里没有 `tailscale` 这个命令，去「应用程序」里看 Tailscale.app。**可执行文件是否正好在 `/Applications/Tailscale.app/Contents/MacOS/Tailscale`：未核实到逐字文档**，以访达「显示包内容」看到的为准。开源变体则会把 `tailscale` / `tailscaled` 装成普通命令。

Windows 也要装 Tailscale 并登录**同一个** Headscale，之后 SSH 用 Mac 的 Tailscale 地址（`100.` 开头的那一个），不要用家里路由器的局域网地址，否则你不在家就连不上。Windows 客户端的自定义服务器入口：<https://tailscale.com/docs/how-to/set-up-custom-coordination-server>（该页同时覆盖各平台 CLI）。

### 1.7 安装 Xcode 和命令行工具

编 iOS App、跑 `xcodebuild` / `xctrace` / 模拟器，要装**完整 Xcode**。单独的 Command Line Tools 包里没有 `xcodebuild` 和 `xctrace`。

来源：<https://developer.apple.com/documentation/xcode/installing-the-command-line-tools>

装法（在 Mac 跟前做，下载很大）：

1. 用一个 Apple 账户登录 Mac App Store，搜索 Xcode 并安装。稳定版走 App Store。中国区入口写明：从 Mac App Store 下载 Xcode；命令行工具、旧版和测试版在开发者下载页，登录 Apple 账户即可，**不需要**付费的开发者计划会员。
   - 中文资源页：<https://developer.apple.com/cn/xcode/resources/>
   - 英文资源页同样指向 App Store 与 More Downloads：<https://developer.apple.com/xcode/resources/>（若打不开，用上面的 `/cn/` 页）
2. 装完后在终端指定它为当前开发者目录，并做第一次启动安装（装 `simctl` 等系统组件）：

```bash
sudo xcode-select -s /Applications/Xcode.app
sudo xcodebuild -runFirstLaunch
xcodebuild -version
xcode-select -p
```

`xcode-select -p` 应打印 `/Applications/Xcode.app/Contents/Developer`。若打印 `/Library/Developer/CommandLineTools`，说明当前指到了那套不含 `xcodebuild` 的工具，用上面的 `-s` 改回来。

来源：<https://developer.apple.com/documentation/xcode/downloading-and-installing-additional-xcode-components>

3. 接受许可。安装文档写的是图形对话框里点同意。命令行对应的是 `xcodebuild -license`。很多版本还接受 `sudo xcodebuild -license accept`。**`accept` 是否出现在你这版的 `xcodebuild -help` 里：未核实**，以帮助文本为准。不接受许可，第一次 `xcodebuild` 会停住等你同意。

4. 不要依赖 `xcode-select --install` 来获得 `xcodebuild`。那条命令装的是 Command Line Tools，而且会弹出**系统对话框**要点「安装」。SSH 会话里没有人点那个框。

来源：<https://developer.apple.com/documentation/xcode/installing-the-command-line-tools>

模拟器运行时是另外下载的，见第 5 节。Metal 工具链若编译报缺它：

```bash
xcodebuild -downloadComponent metalToolchain
```

来源：同上，Downloading and installing additional Xcode components。

#### 在中国大陆网络下

Apple 没有一篇「大陆下载慢」的故障说明。能引用的官方事实是这些主机必须通，而且不能被 HTTPS 拦截：

| 主机 | 用途 |
| --- | --- |
| `download.developer.apple.com` | Xcode 可下载组件 |
| `devimages-cdn.apple.com` | Xcode 可下载组件（含模拟器一类） |
| `account.apple.com`、`idmsa.apple.com`、`gsa.apple.com`、`appleid.cdn-apple.com` | Apple 账户登录。Xcode、App 安装都要它 |
| `*.apps.apple.com`、`*.mzstatic.com`、`*.itunes.apple.com` | App Store 内容，Mac App Store 装 Xcode 走这里 |

端口是 443（部分还有 80），协议 TCP。Apple 写明：Apple 服务会中断被 HTTPS 拦截（SSL 检查）的连接。

来源：<https://support.apple.com/zh-cn/101555>（2026-07-31）

实务顺序：

1. 稳定版 Xcode 用 Mac App Store，这是开发者站点写的推荐入口。
2. 模拟器和额外组件用 `xcodebuild -downloadPlatform`（第 5 节），失败就重试。中断后续传是否可靠：**未核实**。
3. 不要用来路不明的「Xcode 网盘」。签名和模拟器运行时都必须来自 Apple，否则后面的 `xcodebuild` 不可信。
4. 开发者支持（中国大陆，普通话和英语，工作日 09:00–17:00 中国时间）只覆盖会员资格、账户、App 管理，不是下载加速：<https://developer.apple.com/support/worldwide-telephone-hours/>

Go 模块（后面编 libtailscale 要用）的官方代理是 `proxy.golang.org`：<https://go.dev/ref/mod#module-proxy>。大陆访问慢是常见现象，**Go 官方文档没有指定中国镜像**。要用第三方代理属于你自己的网络选择，不写进这条官方步骤。

---

## 2. 只有 SSH 时怎么编译、测试、截图、量卡顿

先从 Windows 登进去：

```powershell
ssh -i $env:USERPROFILE\.ssh\id_ed25519_macmini 开发用户名@<Mac 的 Tailscale IP>
```

登录后确认工具链：

```bash
xcodebuild -version
xcode-select -p
```

### 2.1 工程长什么样

业务代码放本地 Swift Package，App 工程只留一个很薄的 target：这个 target 的 Bundle ID 必须和描述文件里的 App ID 一致。签名签的是 App，不是包本身。

本地包的官方说明：<https://developer.apple.com/documentation/xcode/organizing-your-code-with-local-packages>

两套测试不要混：

- 在包目录里执行 `swift test`，跑的是 **Mac 本机**，不会启动 iOS 模拟器。
- 要在模拟器里跑单元测试或 UI 测试，在 Xcode 工程里加测试 target（或让 scheme 包含它们），再用 `xcodebuild test`。

### 2.2 编译

先看这个 scheme 能去哪些目的地，不要猜模拟器名字。Xcode 27 时代的模拟器名字和 Xcode 16 不一样。

```bash
xcodebuild -project App/App.xcodeproj -scheme App -showdestinations
```

只编给模拟器（这一步通常还不用 P12）：

```bash
xcodebuild build \
  -project App/App.xcodeproj \
  -scheme App \
  -destination 'platform=iOS Simulator,name=<showdestinations 里的名字>,OS=latest' \
  -derivedDataPath build/DerivedData
```

`OS=latest` 表示这版 Xcode 支持的最新 iOS 模拟器。要卡在 iOS 26，把 `latest` 换成 `26.0` 这类已经下载的运行时版本。目的地键 `platform`、`name`、`id`、`OS` 的定义见 `xcodebuild(1)`。`name` 和 `id` 只能写一个。

来源：<https://keith.github.io/xcode-man-pages/xcodebuild.1.html>（Xcode 自带手册的公开转载）

编给真机、先不导出 IPA：

```bash
xcodebuild build \
  -project App/App.xcodeproj \
  -scheme App \
  -destination 'generic/platform=iOS' \
  -derivedDataPath build/DerivedData \
  CODE_SIGN_STYLE=Manual \
  DEVELOPMENT_TEAM=<10 位 Team ID> \
  CODE_SIGN_IDENTITY='<security find-identity 打出的整行名字>' \
  PROVISIONING_PROFILE_SPECIFIER='<描述文件名或 UUID>'
```

`generic/platform=iOS` 表示「任一 iOS 设备」，不要求手机此刻在线。产品一般在 `build/DerivedData/Build/Products/Debug-iphoneos/某某.app`。签名各键的含义见第 3 节。

### 2.3 单元测试和 UI 测试（模拟器）

`test` 动作必须有 scheme 和 destination。scheme 里勾了哪些测试，就会跑哪些。单元测试和 UI 测试都是测试包，用 `-only-testing` 分开。标识格式是 `测试包名[/类名[/方法名]]`。

来源：

- <https://keith.github.io/xcode-man-pages/xcodebuild.1.html>
- <https://developer.apple.com/library/archive/technotes/tn2339/_index.html>（TN2339，部分例子偏旧，标识格式仍是它写的那样）
- <https://developer.apple.com/documentation/xcode/running-tests-and-interpreting-results>

```bash
xcodebuild test \
  -project App/App.xcodeproj \
  -scheme App \
  -destination 'platform=iOS Simulator,name=<名字>,OS=latest' \
  -only-testing:AppTests \
  -resultBundlePath build/unit.xcresult

xcodebuild test \
  -project App/App.xcodeproj \
  -scheme App \
  -destination 'platform=iOS Simulator,name=<名字>,OS=latest' \
  -only-testing:AppUITests \
  -resultBundlePath build/ui.xcresult
```

把 `AppTests`、`AppUITests` 换成 Xcode 测试导航器里的测试包名。`xcodebuild` 会自己启动模拟器。结果包用 Xcode 打开，或在 Mac 上用 `xcrun xcresulttool` 看摘要（帮助：`xcrun xcresulttool help`）。

目的地找不到时先拉长等待：`-destination-timeout 120`。默认 30 秒。

无图形界面时模拟器能否启动：只要那个用户已经登录（自动登录完成），`xcodebuild test` 会拉起模拟器服务。**「完全没有任何用户会话时 CoreSimulator 一定失败」：未核实到一条现行 Apple 帮助页**，所以第 1.3 节的自动登录不要省。

### 2.4 模拟器截图和录屏

Apple 的模拟器文档（原页写明 Xcode 9 之后以「模拟器帮助」为准，但命令行这一节仍然是 Apple 写的）：

```bash
xcrun simctl io booted screenshot ~/shot.png
xcrun simctl io booted recordVideo ~/demo.mov
```

录屏必须给文件名。停止是在那个终端按 Control-C。当前目录就是默认输出位置。更细的旗标以你机器上的帮助为准：

```bash
xcrun simctl help
xcrun simctl io help
```

来源：<https://developer.apple.com/library/archive/documentation/IDEs/Conceptual/iOS_Simulator_Guide/InteractingwiththeiOSSimulator/InteractingwiththeiOSSimulator.html>

`booted` 表示「一台已启动的模拟器」。多台同时开着时它会随便挑一台。脚本里改用 `xcrun simctl list devices booted` 打出的 UDID。

可选旗标（codec、mask 等）随 Xcode 版本变，**不要抄博客**。以 `xcrun simctl io help` 为准。社区在 Xcode 26/27 上记录的 `--codec=h264`、`--mask=black` 若出现在你的 help 里再用。

真机截图不是 `simctl` 的事。本文不写没有在 Apple 文档里对上的真机截图命令。

### 2.5 用 Instruments 命令行量卡顿（hitch）

先分清 Apple 的定义：hitch 是滚动、拖动、动画过程中画面晚到了。它不是「主线程卡了 100 毫秒以上」那种 hang，几毫秒的晚到就看得见。60 Hz 时一帧预算约 16.7 ms，120 Hz 约 8.3 ms。提交阶段晚了叫 commit hitch，渲染服务器晚了叫 render hitch。

组织器里的 Hitches 指标单位是「每秒停顿的毫秒数」（ms/s）：不超过 10 算好，不超过 25 是警告，不超过 50 是严重，超过 50 要马上看。这个数来自真实用户的动画，不是模拟器分数。

来源：<https://developer.apple.com/documentation/xcode/understanding-hitches-in-your-app>

命令行工具是 `xctrace`（必须随完整 Xcode 安装，不在 Command Line Tools 里）。

```bash
xcrun xctrace list templates
xcrun xctrace list devices
```

模板名字以列表为准。公开的模板列表里，对应项叫 **Animation Hitches**。若你的列表里措辞不同，用带 Hitch 的那一条，不要死记。

录 20 秒（把设备和包名换成 `list devices` / 工程里的值）：

```bash
xcrun xctrace record \
  --template 'Animation Hitches' \
  --device '<设备名或 UDID>' \
  --time-limit 20s \
  --output "$HOME/hitches.trace" \
  --launch -- <App 的 bundle id>
```

`--launch --` 必须放在整条命令的最后。已经在跑的进程改用 `--attach <pid 或进程名>`。不写 `--device` 时记的是本机。设备名里带 `simulator` 时会优先选模拟器。

来源：`xctrace(1)`，<https://keith.github.io/xcode-man-pages/xctrace.1.html>

看结果：把 `hitches.trace` 拷回有图形界面的机器，用 Instruments 打开。命令行导出表格：

```bash
xcrun xctrace export --input "$HOME/hitches.trace" --help
```

xpath / 输出格式以这份 help 为准，不要抄旧博客里的 xpath。

建议：卡顿以真机为准。模拟器没有那块屏幕的 vsync。文档讲的是设备上的渲染循环。**「模拟器上的 Animation Hitches 没有参考价值」这句话本身：未核实**，只是测量对象和文档对不上。

录制时手机不要锁上，并且插着电。低电量模式会改 CPU/GPU 行为，比出来的数不能当日常帧率。这一句是测量常识，**Apple 的 hitch 文没有写成「必须充电」**。

### 2.6 SSH 里钥匙串是锁着的

图形登录会自动解开「登录」钥匙串。SSH 不会。`codesign` 因此拿不到私钥，典型报错是 `errSecInternalComponent`。Apple 开发者技术支持在论坛帖 *Resolving errSecInternalComponent errors during code signing* 里把这件事写成两条：钥匙串锁着，或者私钥的访问控制不允许非交互使用。帖子在「Code Signing」标签页能读到：<https://developer.apple.com/forums/tags/code-signing?page=4>

做法：不要把 P12 丢进登录钥匙串。单独做一个只给签名用的钥匙串，每次 SSH 编译前解开它，并事先允许 `codesign` 使用那把私钥。

下面的子命令都在 Apple 的 `security(1)` 里。手册原文写明：**`-p` 把密码放在命令行上是不安全的**（会出现在进程列表和 shell 历史里）。家里单用户可以接受这个风险；密码文件权限设成 `600`，并且不要把密码写进仓库。

来源：<https://github.com/apple-oss-distributions/Security/blob/main/SecurityTool/macOS/security.1>（`create-keychain`、`unlock-keychain`、`set-keychain-settings`、`import`、`set-key-partition-list`、`list-keychains`、`default-keychain`）

对应实现里的旗标说明（同一棵开源树）：<https://github.com/apple-oss-distributions/Security/blob/main/SecurityTool/macOS/security.c>

一次性准备（在 Mac 上，SSH 里即可）：

```bash
KEYCHAIN="$HOME/Library/Keychains/build.keychain-db"
security create-keychain -p '一把长密码' "$KEYCHAIN"

# 不传 -lut 时，手册写明：省略 -t 表示不按超时锁定。
# -l 才会在睡眠时锁定。签名专用串不要加 -l、-u。
security set-keychain-settings "$KEYCHAIN"

security unlock-keychain -p '一把长密码' "$KEYCHAIN"

security import /path/to/cert.p12 \
  -k "$KEYCHAIN" \
  -P 'p12 自己的密码' \
  -f pkcs12 \
  -T /usr/bin/codesign \
  -T /usr/bin/security

# 手册原文：要用 /usr/bin/codesign，分区列表里必须有 apple:
security set-key-partition-list \
  -S apple: \
  -s \
  -k '一把长密码' \
  "$KEYCHAIN"

# 搜索列表必须包含它，否则 xcodebuild 说找不到证书。
# 把原来的登录钥匙串留在列表里，避免弄坏其他东西。
security list-keychains -d user -s "$KEYCHAIN" "$HOME/Library/Keychains/login.keychain-db"
```

每次新的 SSH 会话、开始签名之前再执行一次：

```bash
security unlock-keychain -p '一把长密码' "$HOME/Library/Keychains/build.keychain-db"
security find-identity -v -p codesigning
```

`find-identity` 要在 “Valid identities only” 下面看到这张证书。只出现在 “Matching identities”、不出现在 Valid，多半是缺中间证书，钥匙串里的证书不受信任。Apple 的中间证书在：<https://www.apple.com/certificateauthority/>

论坛帖要求的自检（先在图形终端里做一次，再在 SSH 里做一次）：

```bash
cp /usr/bin/true "$HOME/MyTrue"
codesign -s '<find-identity 里的名字>' -f "$HOME/MyTrue"
codesign -dv "$HOME/MyTrue"
```

SSH 里这条如果成功，再跑 `xcodebuild`。如果仍是 `errSecInternalComponent`，分区列表再加社区里常见的 `apple-tool:` 和 `codesign:`（手册点名的只有 `apple:`，多出来的两段**不是手册原文**）：

```bash
security set-key-partition-list \
  -S apple-tool:,apple:,codesign: \
  -s \
  -k '一把长密码' \
  "$HOME/Library/Keychains/build.keychain-db"
```

仍失败时，Apple DTS 的下一档是「当前执行上下文根本不是那个已登录用户的图形会话」。自动登录就是为了让这个会话存在。**用 `launchctl asuser` 把编译塞进图形会话能修好哪些失败：未在本次打开的 Apple 页面里逐条核对**，论坛帖后半部分有 “Working without the GUI”。先把上面的专用钥匙串跑通，不要一上来改会话。

描述文件不是钥匙串物品。放到：

```text
~/Library/MobileDevice/Provisioning Profiles/<UUID>.mobileprovision
```

这个目录是 Apple 帮助写的 Xcode 缓存描述文件的位置：<https://developer.apple.com/help/account/provisioning-profiles/edit-download-or-delete-profiles/>

UUID 不要自己编。解码描述文件（TN3125 用的就是 `security cms -D`）：

```bash
security cms -D -i 你的.mobileprovision > /tmp/profile.plist
plutil -extract UUID raw /tmp/profile.plist
plutil -extract Name raw /tmp/profile.plist
plutil -extract TeamIdentifier xml1 -o - /tmp/profile.plist
plutil -extract Entitlements.application-identifier raw /tmp/profile.plist
plutil -extract ProvisionedDevices xml1 -o - /tmp/profile.plist
```

来源：<https://developer.apple.com/documentation/technotes/tn3125-inside-code-signing-provisioning-profiles>

`ProvisionedDevices` 里必须有你手机的 UDID。没有的话，后面怎么签都装不上，只能让发证的那一方把这台手机加进描述文件后重新给你一份。

---

## 3. 用 P12 和描述文件手动签名、导出、装到手机

### 3.1 先认清证书种类，再选导出方法

Apple 的证书是账户资产。帮助中心写明：

- 开发证书属于个人。
- 分发证书属于团队。
- **不要把 Apple 证书分享到你的组织之外。**
- Apple 可以自行决定随时吊销证书。细节在开发者计划许可协议里。

来源：<https://developer.apple.com/help/account/certificates/certificates-overview/>

你用的是别人账户上导出的 P12。技术上可以签；账户持有人或 Apple 吊销它时，含有它的描述文件会失效，你没有那个账户就无法自己续。见第 5 节。

在 Mac 上看这张证书到底是哪一种（名字里带类型、团队名和 Team ID）：

```bash
security find-identity -v -p codesigning
```

常见对应（证书概述页的「用途」列）：

| 钥匙串里的名字大致是 | 描述文件应是 | 导出 method（见下） |
| --- | --- | --- |
| Apple Development，或旧的 iOS Development | iOS App Development | `debugging`（旧名 `development`） |
| Apple Distribution，或旧的 iOS Distribution，且描述文件是 Ad Hoc | Ad Hoc | `release-testing`（旧名 `ad-hoc`） |
| 企业内部分发（In-House） | In-House / Enterprise | `enterprise` |

证书类型表：<https://developer.apple.com/help/account/certificates/certificates-overview/>

描述文件怎么来的（你已经有文件，这里用来核对种类，不是叫你再去开账户）：

- 开发描述文件：<https://developer.apple.com/help/account/provisioning-profiles/create-a-development-provisioning-profile/>
- Ad Hoc：<https://developer.apple.com/help/account/provisioning-profiles/create-an-ad-hoc-provisioning-profile/>

Xcode 帮助里的分发方式用的是人话，不是 plist 字符串：

| 界面上的名字 | 含义 |
| --- | --- |
| Development | 开发描述文件，设备必须已注册。调试器可用 |
| Ad Hoc | Ad Hoc 描述文件，设备必须已注册，占团队每年的设备名额 |
| Enterprise | 仅 Apple Developer Enterprise Program，不逐台注册设备 |
| App Store Connect | TestFlight / App Store。这种 IPA **不能**当成本地安装包 |

来源：

- <https://help.apple.com/xcode/mac/current/en.lproj/dev31de635e5.html>
- 注册设备后导出 Development 或 Ad Hoc：<https://help.apple.com/xcode/mac/current/en.lproj/dev7ccaf4d3c.html>

给自己一台手机、证书是开发证书：用 Development / `debugging`。证书是分发证书且描述文件里列了设备：用 Ad Hoc / `release-testing`。不要用 App Store 那一种，本地装不上（TN3125：App Store 分发描述文件没有 `ProvisionedDevices`，因为这种签名本来就不能在本机跑）。

### 3.2 Xcode 工程里怎么配

在能看见图的时候配一次（屏幕共享或暂时接显示器），以后命令行重复同一组构建设置。

1. 选中 App target → Signing & Capabilities。
2. 关掉 “Automatically manage signing”。你没有这个 Team 的 Apple 账户，自动签名会去网站改描述文件，必然失败。
3. Team 填描述文件里的 Team ID（上一节 `TeamIdentifier`）。
4. Provisioning Profile 选你拷进 `~/Library/MobileDevice/Provisioning Profiles/` 的那一份。Signing Certificate 选 `find-identity` 里那张。
5. Bundle Identifier 必须等于描述文件里 `application-identifier` 去掉 Team 前缀之后的那段。

导出时若档案本身已是手动签名，Xcode 不再提供「自动管理分发签名」。手动路径是：选 “Manually manage signing” → 选分发证书 → 每个 target 选描述文件。磁盘上已有的文件用 Import Profile。

来源：

- <https://help.apple.com/xcode/mac/current/en.lproj/devff5ececf8.html>
- <https://help.apple.com/xcode/mac/current/en.lproj/devcac6ab5b3.html>

命令行与之对应的构建设置就是 2.2 节的 `CODE_SIGN_STYLE=Manual`、`DEVELOPMENT_TEAM`、`CODE_SIGN_IDENTITY`、`PROVISIONING_PROFILE_SPECIFIER`。签名专用钥匙串要已在搜索列表里并已解锁。

不要加 `-allowProvisioningUpdates`。那是叫 Xcode 用已登录的 Apple 账户去网站新建或修改描述文件。你没有这个账户的登录。

来源：`xcodebuild(1)` 的 `-allowProvisioningUpdates`：<https://keith.github.io/xcode-man-pages/xcodebuild.1.html>

### 3.3 导出 IPA

`xcodebuild -help` 会打印 `-exportOptionsPlist` 的全部键。手册写明完整列表以这条帮助为准，不在网页上逐条冻结。

来源：<https://keith.github.io/xcode-man-pages/xcodebuild.1.html>（`-exportArchive` 一节）

先在你的 Mac 上核对 method 字符串：

```bash
xcodebuild -help | sed -n '/method : String/,+8p'
```

Xcode 15.3 起，帮助文本把三个旧名字标成过时，并改用新名字。fastlane 对 Xcode 16 到 27.2 的记录是：旧名字仍被接受。**这不是 Apple 的网页，是工具作者对照 `xcodebuild -help` 的记录**，所以以你机器打出来的列表为准：<https://github.com/fastlane/fastlane/pull/22163>

| 你的目的 | 现在的 method | 旧名（帮助里若标了 deprecated） |
| --- | --- | --- |
| 开发证书，装到自己手机并调试 | `debugging` | `development` |
| Ad Hoc，装到描述文件里的设备 | `release-testing` | `ad-hoc` |
| 企业内部分发 | `enterprise` | `enterprise` |
| 上传 App Store Connect | `app-store-connect` | `app-store` |

不上架就不要用最后一行。

`ExportOptions.plist` 示例（Ad Hoc、手动签名）。开发证书把 method 改成 `debugging`，`signingCertificate` 改成钥匙串里的开发证书名字或它的 SHA-1：

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>method</key>
  <string>release-testing</string>
  <key>signingStyle</key>
  <string>manual</string>
  <key>teamID</key>
  <string>TEAMID10位</string>
  <key>signingCertificate</key>
  <string>Apple Distribution</string>
  <key>provisioningProfiles</key>
  <dict>
    <key>你的.Bundle.ID</key>
    <string>描述文件的名字或 UUID</string>
  </dict>
  <key>destination</key>
  <string>export</string>
</dict>
</plist>
```

`provisioningProfiles` 的键是每个可执行文件的 bundle id，值是描述文件名或 UUID。有扩展就每个扩展一行。这些键的含义长期出现在 `xcodebuild -help` 里；**上面这份 XML 的键名若和你的 `xcodebuild -help` 不一致，以帮助文本为准。**

打包：

```bash
security unlock-keychain -p '一把长密码' "$HOME/Library/Keychains/build.keychain-db"

xcodebuild archive \
  -project App/App.xcodeproj \
  -scheme App \
  -configuration Release \
  -destination 'generic/platform=iOS' \
  -archivePath "$HOME/build/App.xcarchive" \
  -derivedDataPath "$HOME/build/DerivedData" \
  CODE_SIGN_STYLE=Manual \
  DEVELOPMENT_TEAM=TEAMID10位 \
  CODE_SIGN_IDENTITY='Apple Distribution: 名字 (TEAMID)' \
  PROVISIONING_PROFILE_SPECIFIER='描述文件名'

xcodebuild -exportArchive \
  -archivePath "$HOME/build/App.xcarchive" \
  -exportPath "$HOME/build/ipa" \
  -exportOptionsPlist "$HOME/build/ExportOptions.plist"
```

成功时 `$HOME/build/ipa/` 里有 `.ipa`，以及一份 `ExportOptions.plist` 和 `DistributionSummary.plist`，用来回头核对实际用了哪张证书。

来源：<https://help.apple.com/xcode/mac/current/en.lproj/deva1f2ab5a2.html>

档案里如果没有 App，method 的合法值会变成空集，导出直接失败。App target 的 Skip Install 在 Release 下必须是 NO（嵌入的框架才是 YES）。用 `xcodebuild -showBuildSettings -scheme App | grep SKIP_INSTALL` 看。这一条是导出失败时的常见原因，**「空的 expected one of {}」这句报错原文：未核实到 Apple 帮助页**，以你终端里的原文为准。

### 3.4 装到连在 Mac 上的 iPhone

Apple 的命令行设备工具是 `devicectl`。装的是 **`.app` 包**，文档写的参数是路径，不是 IPA。

来源：<https://developer.apple.com/documentation/xcode/interacting-with-devices-using-the-command-line>

1. 用数据线把 iPhone 接到 Mac。手机解锁。
2. 手机上若弹出「要信任此电脑吗」，点信任。
3. 配对并查看：

```bash
xcrun devicectl manage pair
xcrun devicectl list devices
```

`manage pair` 配对的是**用线连上的**设备，也会无线配对 Apple TV 和 Apple Vision Pro。文档写明：用 `devicectl` 之前，模拟器要先启动，真机要先配对；下命令时设备要解锁。

状态里应能看到这台手机。标识可以用 UUID、ECID、UDID 或名字，后面 `--device` 都认。

```bash
xcrun devicectl device install app \
  --device '<名字或 UDID>' \
  "$HOME/build/DerivedData/Build/Products/Debug-iphoneos/App.app"

xcrun devicectl device process launch \
  --device '<名字或 UDID>' \
  '你的.Bundle.ID'
```

日常给自己装，用 `build` 得到的 `.app` 即可，不必先导出 IPA。IPA 是 zip。**`devicectl device install app` 是否直接接受 `.ipa`：未核实**，文档示例是 App 路径。以 `xcrun devicectl device install app --help` 为准。

第一次在这台手机上跑开发签名的 App 之前，要打开开发者模式，否则安装或启动会被拒。见第 5 节。

### 3.5 无线调试：先用线，再拔线

现行文档把两件事分开了：

- **不插线就完成第一次配对**：iPhone 或 iPad 要 **iOS / iPadOS 27 或更新**。Mac 和手机在同一 Wi-Fi。Xcode 的 Device Hub 里点添加设备 → Pair Nearby Device。手机上会出 PIN，Mac 上输入。然后在手机上点信任。系统升级之后要重新配对。
- **iOS 26 及更早**：文档写明否则请用线。线配好之后，可以拔线，用同一网络上已启用 IPv6 的 Wi-Fi 继续跑。Device Hub 里用线配完，侧边栏会出现这台设备，画布上有 View Screen。

来源：<https://developer.apple.com/documentation/xcode/managing-your-simulated-and-physical-devices-in-device-hub>

你的最低系统是 iOS 26。手机若还在 iOS 26，第一次必须用线。升到 iOS 27 后，按文档要重新配对，那时才可以完全不靠线做「附近设备」配对。

同一网络但 Device Hub 里看不到时，旧的 Xcode 帮助允许用 IP 连接：设备窗口里对该设备选 Connect via IP Address。那一页写的是「配对之后」才能无线跑，不是用来代替第一次配对。

来源：<https://help.apple.com/xcode/mac/current/en.lproj/dev3e2f4ee6d.html>

无线调试时手机容易自动锁屏，安装会失败。那一页的建议：设置 → 显示与亮度 → 自动锁定 → 永不。测完改回去。

`devicectl list devices` 能看到 `available (paired)` 才算命令行也能用。传输是线还是局域网，用：

```bash
xcrun devicectl device info details --device '<名字或 UDID>'
```

文档保证这条命令会给出硬件和元数据。**输出里的 `transportType` 字段名：未核实到帮助页逐字引用**，以你这次打印的 JSON 为准。Apple 建议脚本加机器可读输出，不要去解析给人看的表格。具体旗标见 `xcrun devicectl help`。

来源：<https://developer.apple.com/documentation/xcode/interacting-with-devices-using-the-command-line>

手机和 Mac mini 要在同一个局域网（Wi-Fi），这和 Tailscale 是两条网。Tailscale 解决的是 Windows ↔ Mac。手机调试走的是 Mac 和 iPhone 之间的本地网络，不经过 Headscale。

---

## 4. 把 libtailscale 编成 iOS 静态库并在 Swift 里用

仓库：<https://github.com/tailscale/libtailscale>

许可证：**BSD 3-Clause**。版权行是 `Copyright (c) 2023 Tailscale & AUTHORS.` 再分发要保留版权声明和许可全文，不能用 Tailscale 的名字为你的产品背书。

来源：<https://github.com/tailscale/libtailscale/blob/main/LICENSE>

它是嵌进进程的 C 库，在用户空间拿到 tailnet 地址，不是给整台手机开一个系统 VPN。

来源：<https://github.com/tailscale/libtailscale/blob/main/README.md>

这意味着：App 自己拨号、听端口、经它的 SOCKS 代理发 HTTP，不需要 Network Extension 资格。若你后来想让**整个 iPhone 的流量**都进 tailnet，那是另一条路（Packet Tunnel / Network Extension），要单独的 entitlement，第三方描述文件通常没有。那条路不在本文范围内。Network Extension 的框架说明：<https://developer.apple.com/documentation/networkextension>

### 4.1 依赖和版本

2026-12-13 读取的 `go.mod`：

- `go 1.27.4`（这是语言版本下限，安装的 Go 不能比它旧）
- `tailscale.com v1.106.3`
- 以及间接依赖，其中有 `github.com/tailscale/wireguard-go` 和 `gvisor.dev/gvisor`（用户空间网络栈）

来源：<https://github.com/tailscale/libtailscale/blob/main/go.mod>

同一仓库的 GitHub Actions 仍写着 `go-version: "1.24"`：<https://github.com/tailscale/libtailscale/blob/main/.github/workflows/swift.yml>。这和 `go.mod` 冲突。**以 `go.mod` 为准。** CI 文件像是没跟上。

Go 安装（官方）：<https://go.dev/doc/install>

装完：

```bash
go version
```

应不低于 1.27.4。

Swift 侧 README 写的构建要求是 **Xcode 16.1 或更新**。那是库自己的下限。你的 App 最低 iOS 26，Mac 上应使用带 iOS 26 SDK 的 Xcode 26，或当前的 Xcode 27。用 Xcode 16 编不出「部署目标 iOS 26、SDK 为 iOS 26/27」的 App。

来源：<https://github.com/tailscale/libtailscale/blob/main/swift/README.md>

编 iOS 静态库要 CGO，并且要 iPhoneOS SDK。根 Makefile 把 `CGO_ENABLED=1`，iOS 设备架构是 `arm64`，交叉编译器是仓库里的 `swift/script/clangwrap-ios.sh`。模拟器还有 arm64 和 amd64 两份，再 `lipo` 到一起。这些脚本依赖 Xcode 里的 `xcrun`。

来源：<https://github.com/tailscale/libtailscale/blob/main/Makefile>

### 4.2 构建步骤

在 Mac 上，仓库根目录先能访问 Go 模块代理（见 1.7）。然后按 Swift README，在 `swift/` 目录：

```bash
cd swift
make ios
make ios-sim
make ios-fat
```

`make ios` 是不含模拟器切片的设备框架，README 写明适合提交 App Store。`make ios-sim` 只给模拟器。`make ios-fat` 打出同时含设备和模拟器的 xcframework，给开发用。产品在 `swift/build/Build/Products`。框架**没有签名**，嵌进 App 时由你的 App 签名流程一起签。

只编 C 静态库、自己写桥接时，在仓库根目录：

```bash
make c-archive-ios
make c-archive-ios-sim
```

得到 `libtailscale_ios.a` 和头文件 `tailscale.h`。纯 Swift 不要走这条，用下面的 TailscaleKit。

来源：

- <https://github.com/tailscale/libtailscale/blob/main/swift/README.md>
- <https://github.com/tailscale/libtailscale/blob/main/Makefile>
- 根 README 的 `go build -buildmode=c-archive` 只适合当前平台（在 Mac 上会得到 macOS 库，不是 iOS 库）：<https://github.com/tailscale/libtailscale/blob/main/README.md>

把 `TailscaleKit.xcframework` 拖进那个薄 App 工程，嵌进 App target（Embed & Sign）。Bundle ID、最低系统版本仍由 App target 决定。

已知限制：截至 2026-12-13，有一个未合并的说明指出 `make ios-fat` 的产物缺少 `PrivacyInfo.xcprivacy`，上传 App Store 会碰到 ITMS-91053。你不上架，本地安装不受这条影响。若以后要上传，先看这个 PR 是否已合并：<https://github.com/tailscale/libtailscale/pull/57>

### 4.3 关掉向 Tailscale 公司上传日志

三层，不要混：

1. **构建标签 `ts_omit_logtail`。** Tailscale 的功能表把 `logtail` 定义成「把日志上传到 log.tailscale.com（调试日志；若打开了网络流日志，也会走这里）」。省略标签的拼法是 `ts_omit_` 加功能名。`netlog`（网络流日志）依赖 `logtail`，去掉 logtail 时流日志也没有了。

   来源：<https://github.com/tailscale/tailscale/blob/main/feature/featuretags/featuretags.go>

   根 Makefile 里三处 iOS 规则现在写的是 `-tags ios`。改成：

   ```text
   -tags ios,ts_omit_logtail
   ```

   `swift/Makefile` 若自己又写了一遍 `tags ios`，两处一起改。改完重新 `make ios-fat`。Go 的 `-tags` 是逗号分隔：<https://pkg.go.dev/cmd/go>

2. **环境变量 `TS_NO_LOGS_NO_SUPPORT=1`。** 官方 issue 里说：可以设这个环境变量，或用构建标签 `ts_omit_logtail` 编译 `tailscaled`。那句话的对象是 **tailscaled**。libtailscale 的 C / Swift API 会不会读这个变量，仓库 README 和 `TailscaleNode.swift` 里没有写。**对 libtailscale：未核实。** 静态库请用第 1 条。

   来源：<https://github.com/tailscale/tailscale/issues/19000>

3. **Headscale 本身。** 同一条回复写明：从 2022 年 4 月的提交 `9f1dd716e838a394c7f6616614411a2b82002a56` 起，Headscale 会让客户端不要把日志上传到 Tailscale 运营的日志端点。你的协调服务器是 Headscale 时，这一层已经关掉。构建标签是再加一道，避免库仍带着上传代码。

Swift 侧把控制面指到 Headscale（不要用默认的 `https://controlplane.tailscale.com`）：

```swift
let config = Configuration(
    hostName: "[已打码]",
    path: dataDir,
    authKey: authKey, // Headscale 的预授权钥匙；nil 则走浏览器登录
    controlURL: "https://headscale.example.com",
    ephemeral: false
)
let node = try TailscaleNode(config: config, logger: nil)
try await node.up()
```

`controlURL` 会传到 `tailscale_set_control_url`。默认常量 `kDefaultControlURL` 是 Tailscale 公司的地址，自建时不要用它。

来源：<https://github.com/tailscale/libtailscale/blob/main/swift/TailscaleKit/TailscaleNode.swift>

预授权钥匙在 Headscale 上创建，见 1.6 节。节点起来之后，应出现在你的 Headscale 里，而不是 Tailscale 管理后台。查看命令以你安装的 Headscale 版本的 `--help` 为准（入门文档演示的是 `headscale auth register`，节点列表子命令各版本用词可能不同）。

### 4.4 在 Swift 里怎么调用

官方包装就在同一仓库，名字是 **TailscaleKit**，许可证与仓库相同（BSD 3-Clause，文件头也写了 `SPDX-License-Identifier: BSD-3-Clause`）。没有第二份需要单独遵守的 TailscaleKit 许可证。

它提供的是类似 `NWConnection` 的 async API：`TailscaleNode`、`Listener`、`OutgoingConnection`、`IncomingConnection`，外加让 `URLSession` 走用户空间 SOCKS 代理。

来源：<https://github.com/tailscale/libtailscale/blob/main/swift/README.md>

URL 请求（访问 tailnet 上另一台机器，不是访问公网）：

```swift
let (sessionConfig, _) = try await URLSessionConfiguration.tailscaleSession(node)
let session = URLSession(configuration: sessionConfig)
let (data, _) = try await session.data(for: URLRequest(url: url))
```

`tailscaleSession` 实际做的是：向节点要 loopback 代理地址，再设一个带口令的 SOCKS5 `ProxyConfiguration`。

来源：<https://github.com/tailscale/libtailscale/blob/main/swift/TailscaleKit/URLSession%2BTailscale.swift>

完整示例工程：`swift/Examples/TailscaleKitHello`。README 点名用 `HelloModel` 看 LocalAPI 的 IPN bus。

本次检索没有找到另一份仍在维护、许可证单独写清、用来代替 TailscaleKit 的 Swift 包装。依赖模块（`tailscale.com`、wireguard 分支、gVisor）各自有 LICENSE。**不能因为 libtailscale 是 BSD-3-Clause，就认为静态库里的全部代码都是 BSD。** 发布二进制时把这些 LICENSE 留在 App 的致谢里。`tailscale.com` 主仓库的许可证页：<https://github.com/tailscale/tailscale/blob/main/LICENSE>（同为 BSD-3-Clause；间接依赖以你 `go.sum` 拉到的版本为准）。

---

## 5. 常见坑

### 5.1 Xcode 版本和 iOS 26 SDK

- 能编「iOS 26 SDK」的下限是 Xcode 26。它带 iOS 26 SDK，真机调试从 iOS 15 起。要求 macOS Sequoia 15.6 或更新。
- 2026 年末文档站上的当前主线是 Xcode 27：SDK 是 iOS 27，真机调试从 iOS 17 起，要求 macOS Tahoe 26.6 或更新。用它编「最低 iOS 26」没问题，部署目标填 26.0，SDK 用自带的 27。
- 模拟器运行时和 SDK 不是同一个包。只装了 Xcode 27、没下载 iOS 26 模拟器时，目的地 `OS=26.0` 不存在。要测「在 iOS 26 上是否还能跑」，得另下 iOS 26 运行时。日常开发可以先用 Xcode 自带的最新模拟器（iOS 27），真机若是 iOS 26 再补运行时。

来源：

- <https://developer.apple.com/documentation/xcode-release-notes/xcode-26-release-notes>
- <https://developer.apple.com/documentation/xcode-release-notes/xcode-27-release-notes>

`xcodebuild -showsdks` 看已安装的 SDK。`xcodebuild -showdestinations` 看模拟器运行时在不在。

### 5.2 模拟器运行时很大

Apple 不在文档里写死「多少 GB」。组件设置里会显示占多少空间、删掉能收回多少。Apple 芯片默认下的是 arm64 变体，比 universal 小；只有 Intel 或开了 Rosetta 目的地才下 universal。

图形界面：Xcode → Settings → Components。已装平台在 “Other Installed Platforms”。要旧版运行时：Add Platforms → 选 iOS → 选 26.x → Download & Install。

命令行（可在 SSH 里跑，但流量走 Mac 的网络）：

```bash
xcodebuild -downloadPlatform iOS
xcodebuild -downloadPlatform iOS -buildVersion 26.0 -exportPath "$HOME/Downloads"
xcodebuild -importPlatform "$HOME/Downloads/<下载到的 dmg 文件名>"
```

`-buildVersion` 的例子在文档里是 `18.0`，把版本换成你要的 iOS 26 构建号。先 `-downloadPlatform` 不带 export，让它直接装，少一次搬文件。文档还要求在导入前对选中的 Xcode 执行过 `xcodebuild -runFirstLaunch`。

来源：<https://developer.apple.com/documentation/xcode/downloading-and-installing-additional-xcode-components>

这些文件来自 `devimages-cdn.apple.com` 和 `download.developer.apple.com`。大陆网络下中断很常见，见 1.7。**具体体积未核实**，以下载开始时 Xcode 或 `xcodebuild` 打印的大小为准。家用 Mac mini 请事先留出几十 GB 空闲，宁多勿少；这是经验值，不是 Apple 的数字。

### 5.3 开发者模式

从 iOS 16 起，用 Xcode 跑 App、或用 Apple Configurator 装开发签名的包，要用户明确打开开发者模式。TestFlight、企业内部分发、App Store 不走这条。开发者模式默认关着，**设置里要在你开始配对之后才出现**。

打开步骤（iOS）：

1. 用线或 Device Hub 开始配对（见 3.4、3.5）。
2. 设置 → 隐私与安全性 → 安全性 → 开发者模式 → 打开。
3. 警报里点重新启动。
4. 重启后再出现确认。iOS 上滑，点 Enable，输入密码。

关掉也要重启。关掉之后，不能再从 Xcode 往这台设备上跑 App。

来源：<https://developer.apple.com/documentation/xcode/enabling-developer-mode-on-a-device>

WWDC22 讲过：自动化打开开发者模式只能用于**没有密码**的设备，因为重启后必须解锁才能继续。你的手机有密码，就手动点。工具名是 macOS 自带的 `devmodectl`。

来源：<https://developer.apple.com/videos/play/wwdc2022/110344/>

Ad Hoc（分发签名）算不算「必须开开发者模式」，现行「启用开发者模式」页把「用 Xcode 跑」和「用 Configurator 装 ipa」都算进会征求同意的场景，但没有逐字写「Ad Hoc 免」。**Ad Hoc 是否一定要开发者模式：未核实。** 开发证书这条是确定要开的。

### 5.4 证书被吊销时你看到什么

现行帮助：

- 含有被吊销证书的描述文件变为无效。要换证书后编辑描述文件才能恢复。你没有那个开发者账户的话，这一步你做不了。
  <https://developer.apple.com/help/account/certificates/revoke-a-certificate/>
- 描述文件无效，也可以是因为吊销了证书、停用了设备，或改了 App ID 上的服务。
  <https://developer.apple.com/help/account/provisioning-profiles/edit-download-or-delete-profiles/>
- **企业（in-house）分发证书**过期或被吊销：用户不能再运行用这张证书签过的 App，必须换证书重签再发一次。
  <https://developer.apple.com/help/account/certificates/certificates-overview/>
- App Store 用的 iOS 分发证书被吊销：已经在 App Store 上的 App 不受影响（会员资格仍有效的前提下），但不能再上传用它签的新包。你不上架，这条只作对照。
- Apple 可以自行决定随时吊销。分享证书到组织以外是帮助页明确禁止的。买来的一年期 P12 属于这种分享。卖家账户被封、证书被轮换、或 Apple 判定泄露，都会让你突然不能装、不能开。

2014 年的 QA1878（已归档）写过：对普通（App Store）团队，证书过期或吊销**不影响已经装上的**开发版、测试版和商店版，只是不能再用那份描述文件签名。这篇和上面「企业证书吊销后立刻不能运行」不是同一种证书。**开发证书 / Ad Hoc 在 2026 年的系统上，已安装的 App 会不会在下次启动时被关掉：未核实**（QA1878 已归档，不能当成 iOS 26 的承诺）。

来源：<https://developer.apple.com/library/archive/qa/qa1878/_index.html>

安装失败时，开发者论坛里反复出现的原文是：

> The certificate used to sign "…" has either expired or has been revoked. An updated certificate is required to sign and install the application.

这是用户贴出来的 `com.apple.dt.MobileDeviceErrorDomain` 错误，不是帮助页上的保证。看到它，先查证书日期和吊销，而不是去重装 Xcode。

自查：

```bash
security find-identity -v -p codesigning
security cms -D -i 你的.mobileprovision > /tmp/profile.plist
plutil -extract ExpirationDate raw /tmp/profile.plist
```

描述文件本身也有过期日（分发描述文件的旧文档写的是一年。**你这份文件的有效期以 ExpirationDate 为准**）。证书日期可以用钥匙串访问（Spotlight 搜 Keychain Access；macOS 15 起它不在「实用工具」文件夹里，这是 DTS 帖里的话）看那张证书的绿色勾或红色叉。

中间证书过期是另一件事。Developer ID 的旧中间 CA 在 **2027-02-01** 到期，那是 Mac 的 Developer ID，不是 iPhone 的 Apple Development / Apple Distribution。不要把它和 iOS 签名证书混为一谈。

来源：<https://developer.apple.com/help/account/certificates/replace-developer-id-certificates>

和吊销无关、但同样装不上的情况：手机 UDID 不在 `ProvisionedDevices` 里；Bundle ID 不一致；描述文件是 App Store 类型（没有设备列表）。先做第 2.6 节的 `plutil -extract`，再怀疑吊销。

---

## 6. 建议的第一周顺序

目标：周末时，Windows 上一条 SSH 能在 Mac 上编过模拟器测试，手机上能装上你签的包，Headscale 里能看到手机这个节点。不要第一天就同时啃签名、无线调试和 libtailscale。

**第 0 天（人在 Mac 旁边，大约半天）**

1. 接上显示器，做完设置助理，打开软件更新，升到这台机器提供的最新系统。
2. 记下 macOS 版本号。对照第 0 节，决定装 Xcode 27 还是先确认系统已经 ≥ Tahoe 26.6。
3. 建一个标准用户供以后自动登录和 SSH。管理员留给你自己。
4. 节能：防止显示器关闭后自动睡眠；接通电源时启动选「电源故障后」或「总是」。
5. 若开着文件保险箱，先接受「不能自动登录」。要自动登录就必须关文件保险箱，Apple 写的是二者互斥。家里无人值守更在意「停电自己回来」的话，关掉文件保险箱是你的取舍，不是默认建议。
6. 打开远程登录，只允许那个标准用户。Windows 生成 ed25519 钥匙，放进 `authorized_keys`，权限 700/600。另开窗口确认钥匙能登入之后，再关密码和键盘交互。
7. 装 Tailscale 独立版，按 Headscale 的 Apple 文档加上 `--login-server`，在浏览器里登记这台 Mac。从 Windows 用 Tailscale 地址 SSH 一次。

**第 1 天（仍建议人在旁边，下载很久）**

1. Mac App Store 安装 Xcode。大陆网络不稳就让它下完，不要并行做别的大下载。
2. `sudo xcode-select -s /Applications/Xcode.app`，`sudo xcodebuild -runFirstLaunch`，接受许可。
3. `xcodebuild -downloadPlatform iOS`，先拿到这版 Xcode 默认的最新模拟器。iOS 26 运行时可以第 3 天再下。
4. 拔掉显示器之前：用那个标准用户登录一次，打开自动登录（文件保险箱允许的前提下），重启，确认不按键盘也能进桌面，并且 Tailscale 仍在线、SSH 仍能进。

**第 2 天（改回坐在 Windows 前）**

1. SSH 进去，`xcodebuild -version`。
2. 建薄 App 工程加本地 Swift Package。先做一个标签写着 “hello” 的 SwiftUI 界面。
3. `xcodebuild -showdestinations`，然后 `xcodebuild test` 跑一个空的单元测试。
4. `xcrun simctl io booted screenshot`，把 png 拷回 Windows 看一眼。

这一天不要碰 P12。模拟器签名用的是 “Sign to Run Locally”，用来证明工具链是通的。

**第 3 天（签名）**

1. 建 `build.keychain-db`，导入 P12，`set-key-partition-list`，放上描述文件。
2. `security find-identity -p codesigning` 必须出现在 Valid 里。没有就先装 Apple 中间证书，不要继续 archive。
3. 解码描述文件，核对 Team ID、Bundle ID、过期日、UDID。UDID 不在列表里就停，去找发证方重出描述文件。手机 UDID：插上之后在访达侧边栏点这台 iPhone，点设备名下面的那行字直到变成 UDID；或配对后看 `xcrun devicectl device info details`。
4. 用线配对，打开开发者模式（要重启手机，人得拿着手机）。
5. `xcodebuild build` 出 `.app`，`devicectl device install app` 装上。能在手机上点开，签名这一关才算过。
6. 再做 `-exportArchive`。method 用第 3.3 节的表，先跑 `xcodebuild -help` 核对字符串。

**第 4 天（无线和测试）**

1. 线先留着，确认 `devicectl list devices` 为已配对。再拔线，手机和 Mac mini 连同一个 Wi-Fi。iOS 26 不要指望「附近设备」那种不插线的首次配对。
2. 把 UI 测试跑在模拟器上（不占签名）。
3. 真机上录一条 Animation Hitches。先 `xcrun xctrace list templates`。trace 文件拷回来用 Instruments 打开。这一天不追求分数，只确认命令能跑完。

**第 5–6 天（libtailscale）**

1. 安装 Go ≥ 1.27.4。
2. 克隆 `https://github.com/tailscale/libtailscale`，把 iOS 的 `-tags ios` 改成 `-tags ios,ts_omit_logtail`，在 `swift/` 里 `make ios-fat`。
3. 把 xcframework 嵌进 App，`controlURL` 指到 Headscale，`authKey` 用预授权钥匙。
4. 装到手机，在 Headscale 上看到这个节点。用 `URLSessionConfiguration.tailscaleSession` 访问 tailnet 里另一台已经在线的机器（例如 Mac mini 上一个只听 tailnet 的测试端口）。先不要做系统级 VPN。

**第 7 天（收成一条你以后会重复的命令）**

把下面几步写成一个脚本，放在 Mac 上，不放进会公开的仓库（里面不要有钥匙串密码；密码用 SSH 进来之后你手动 `unlock-keychain`，或从权限 `600` 的文件读）：

1. `security unlock-keychain`（专用串）
2. `xcodebuild test`（模拟器，单元测试）
3. `xcodebuild build`（真机，Manual）
4. `xcrun devicectl device install app` 和 `process launch`

脚本能从 Windows 的一次 SSH 里跑完，这一周就结束。IPA 导出留着当备份，不必放进每天的路径。

重启之后若 SSH 不通：先看 Tailscale 是否在自动登录之后连上（第 1 天的重启试验就是为了提前发现这件事），再看 Mac 是否真的起来了（节能菜单），最后才怀疑钥匙。系统更新会重启；Apple 的服务器指南写明，重启后没有设成登录时启动的服务要自己拉起来。
