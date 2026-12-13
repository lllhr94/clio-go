# Clio iPhone 客户端

iPhone 端是个「瘦客户端」：通过内嵌的 Tailscale 连上主人自己的 Headscale 网络，再用 WebSocket 连接主节点上的大脑（`<brain>:7420`）。手机上只存一份随时可以丢掉的缓存，真正的数据都在大脑那边。

对应 ADR：0015（UIKit + SwiftUI、iOS 26、SwiftPM、内嵌 libtailscale、WSL 编译链）、0006（Headscale、关掉日志上传、节点不设为临时）、0021（带序号的事件和重放）、0022（主节点、epoch、未送达）。

## 目录

```
ios/
  project.yml                XcodeGen 工程描述（.xcodeproj 不进仓库，现生成）
  App/                       很薄的 App 外壳：只有 AppDelegate
  Packages/
    ClioCore/                只用 Foundation：协议编解码、seq/epoch 规则、发件箱、配对、缓存、BrainClient
    ClioKit/
      CTailscale/            tailscale.h；模拟器下是空实现
      TailscaleKit/          从 libtailscale 摘出来的 Swift 封装（BSD-3）
      ClioNet/               TailscaleLink、WebSocket 传输、ClioRuntime（配对和前后台）
      ClioUI/                界面：UIKit 聊天和侧边栏，SwiftUI 设置、记忆、配对
  scripts/
    clio-ios.ps1             Windows 上的一键入口
    local.example.ps1        本机配置样例（复制成 local.ps1，不进仓库）
    wsl/                     在 WSL 里跑的 bash 脚本
```

ClioCore 不依赖 UIKit，所以它的测试在 WSL 的 Linux Swift 上就能跑，不用 Mac。

## 编译、装机

前提：本机已经装好 `clio-ios-nvme` 这个 WSL 发行版（里面有 Swift、Go、xcodegen 和 Linux 版 xcodebuild），以及开发环境目录里的签名、装机工具。脚本只**调用**那些工具，不改它们，也不往那个目录里写源码。

```powershell
# 第一次用：按需复制本机配置
Copy-Item ios\scripts\local.example.ps1 ios\scripts\local.ps1

.\ios\scripts\clio-ios.ps1 test          # ClioCore 单元测试（Linux Swift）
.\ios\scripts\clio-ios.ps1 check         # 单元测试 + 生成工程
.\ios\scripts\clio-ios.ps1 libtailscale  # 只交叉编译 libtailscale（有缓存，已编过就跳过）
.\ios\scripts\clio-ios.ps1 build         # 真机 Debug 包，未签名 IPA
.\ios\scripts\clio-ios.ps1 test-build    # 模拟器 build-for-testing（App + ClioTests）
.\ios\scripts\clio-ios.ps1 sign          # 签名
.\ios\scripts\clio-ios.ps1 device        # 编译 → 签名 → 装到 USB 连着的 iPhone → 截图
.\ios\scripts\clio-ios.ps1 shot -Shots "chat,memory"   # 只截图
.\ios\scripts\clio-ios.ps1 screen        # 截当前屏幕
```

- **libtailscale**：`scripts/wsl/build-libtailscale.sh` 把固定提交的 libtailscale 交叉编译成 iOS arm64 的静态库（`-tags ios,ts_omit_logtail`），产物放在 WSL 的 `~/clio-v2/cache/`，编 App 时复制到 `ios/Vendor/`（已忽略，不进仓库）。
- **签名**：复用开发环境里现成的签名脚本，输出文件名带 `ClioV2Debug` 标签，不会覆盖旧 App 的 IPA。签名工具的输出会被过滤，证书信息不显示。
- **测试用 Bundle ID**：`project.yml` 里写的是占位 ID，签名时会改成描述文件里的那个 ID。现在的描述文件**不是通配的**，只认旧版 Clio 测试包用的那一个 ID，所以装上去会**替换旧 Clio 的测试包**，不会碰正式版 Clio。以后有了单独的描述文件，在 `local.ps1` 里改 `$BundleId` 就行。
- **截图**：默认存在 `%LOCALAPPDATA%\clio-v2\shots`。真机截图里有个人信息，只自己看，不要提交、不要贴进 PR。
- 手机锁屏或没连数据线时装机会失败，解锁、插好线再跑一次就行。

### 演示页面（截图用）

App 启动参数带 `-clioShot <页面>` 时，用内置的假大脑跑，不连网络：`chat`、`chat-stream`、`sidebar`、`undelivered`、`offline`、`readonly`、`memory`、`settings`、`pair`。`device`、`shot` 截图就是靠它。

## 配对

1. 在大脑那边生成配对二维码，内容是：
   ```json
   {"v":1,"controlURL":"https://<headscale>","authKey":"<预授权密钥>","brain":"<主机名>:7420","code":"<一次性配对码>"}
   ```
2. 打开 App，扫二维码（或点「粘贴配对码」把上面这段 JSON 贴进去）。
3. App 依次：清掉旧的 Tailscale 状态 → 用 authKey 加入 Headscale → `POST http://<brain>/pair {code, deviceName}` → 拿到 `{deviceId, deviceToken, nodeId, epoch}` → 连 `ws://<brain>/ws`。
4. 以后每次打开 App 自动连上；切到后台就断开 Tailscale。
5. 设置页里可以「重新配对」，也能看到连接状态、当前节点、角色和 epoch。

**注意：** 现在的 `SecureStore` 只有内存实现（钥匙串版由总指挥写，代码里标了 `TODO(security)`），所以**彻底退出 App 后要重新配对**。

## 关键设计

### Tailscale：用本机回环代理，不直接拨号

libtailscale 有两种用法：`tailscale_dial` 拿到一个连接的文件描述符，或者开一个本机回环的 SOCKS5 代理。选了代理：

- `URLSession` 原生支持 SOCKS5（`ProxyConfiguration`），HTTP 配对请求和 WebSocket 都能直接用系统实现，不用自己在文件描述符上写 HTTP 和 WebSocket 协议。
- 代理每次启动生成一个凭据，别的 App 和本机进程用不了。
- iOS 挂起 App 后回环监听会失效，所以切后台时关掉节点，回前台再重建。

日志上传在编译时就关掉了（`ts_omit_logtail`），代码里也不传日志回调；编译脚本会检查产物里有没有 `log.tailscale.com` 字样。

### 协议假设（v0）

正式协议以同事的 `protocol/README.md` 为准，它还没合进来，现在按任务说明写。下面这些是**我做的假设**，协议文件落地后要逐条核对：

- 查询类命令（`sessions.list`、`messages.list`、`memory.list`）的结果放在对应 `receipt` 的 `result` 字段里，分别叫 `sessions`、`messages`、`memories`。
- `event` 的字段是平铺的，和 `seq`、`kind` 并列，不嵌在 `data` 里。例如 `message.created` 带 `sessionId`、`messageId`、`role`、`text`、`clientId`（发送时的命令 id）；`memory.*` 带 `memory {…}`；`session.created` 带 `session {…}`。完整清单在 `ClioCore/Protocol.swift` 的 `EventKind` 注释里。
- `delta.offset` 按 UTF-16 计数（和 Swift `NSString`、JavaScript 一致）。
- `hello` 不带 `lastSeq` 表示「不要重放」，客户端接着用列表命令重新拉数据。
- 连接时用 `Authorization: Bearer <deviceToken>`；握手返回 401 或 403 就当作令牌失效，不再重试，提示重新配对。

### seq 和 epoch

- 记住见过的最大 seq 和最大 epoch。
- 重连时 epoch 一样：发 `hello {lastSeq}`，大脑补发错过的事件；seq 不大于 lastSeq 的事件直接跳过。
- 大脑的 epoch 更大（换了主节点）：丢掉缓存，重新拉列表。
- 大脑的 epoch 更小（旧主节点）：只读，不写，界面会说明。
- 角色不是 primary：只读，界面会说明。

### 未送达

- 发出去的消息在收到 `receipt` 之前显示「发送中」；15 秒没回执或者断线，变成「未送达」。
- **从不自动重发**；点一下才会用同一个 id 重发，大脑凭 id 去重。
- 没连上时不让发，文字留在输入框里。

## 测试

- `clio-ios.ps1 test`：ClioCore 的 35 个测试，在 Linux Swift 上跑。覆盖协议编解码、seq/epoch 规则、流式拼接、未送达、断线重连重放、令牌失效，用的是 `FakeBrain` 假服务器。
- `clio-ios.ps1 test-build`：模拟器 `build-for-testing`，把 App 和测试一起编一遍。Linux 上跑不了模拟器，所以只编不跑。

## 还没做

- 钥匙串版 `SecureStore`（总指挥写）。
- 用 GRDB 做缓存：现在是 JSON 文件，每个会话只留最近 200 条。
- 往上翻页（`messages.list` 的 `beforeSeq`）、选助手、CoreText 分块渲染长回复。
- 没和真实大脑连起来测过配对。

## 查过的现成方案

- **TailscaleKit**（libtailscale 自带的 Swift 封装，BSD-3）：直接用，摘了需要的几个文件，见 `Packages/ClioKit/Sources/TailscaleKit/UPSTREAM.md`。
- **流式文字和滚动手感**：沿用旧版 Swift Clio 里从 Telegram-iOS 改编的代码（GPL），见 `Packages/ClioKit/Sources/ClioUI/ThirdParty/UPSTREAM.md`。
- **WebSocket**：用系统的 `URLSessionWebSocketTask`。它能走 SOCKS5 代理，不用加 Starscream 这类依赖。
- **缓存**：GRDB 很合适，但第一版数据量小，先用 JSON 文件，省一个依赖。

## 致谢

- [libtailscale](https://github.com/tailscale/libtailscale)（BSD-3-Clause）：内嵌 Tailscale 的 C 库和 TailscaleKit 封装，保留了原版权声明。
- [Telegram-iOS](https://github.com/TelegramMessenger/Telegram-iOS)（GPL-2.0-or-later）：流式文字显示和滚动物理，经旧版 Swift Clio 带过来。
