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

App 启动参数带 `-clioShot <页面>` 时，用内置的假大脑跑，不连网络：`chat`、`chat-stream`、`sidebar`、`undelivered`、`offline`、`readonly`、`memory`、`settings`、`models`（已登录 ChatGPT、看得到额度）、`models-login`（正在等输入验证码）、`new-chat`（新对话和选模型的小按钮）、`pair`。`device`、`shot` 截图就是靠它。

假大脑也接模型设置的命令：密钥只看格式（`sk-` 开头、至少 20 位）就算验证通过，只留末尾四位，不存、不打印；`models` 页点登录后 8 秒假装网页上确认成功。

## 配对

1. 在大脑那边生成配对二维码，内容是：
   ```json
   {"v":1,"controlURL":"https://<headscale>","authKey":"<预授权密钥>","brain":"<主机名>:7420","code":"<一次性配对码>"}
   ```
   在 Windows 上跑 `ios\scripts\pair-qr.ps1` 就能生成：它在 Headscale 上建一把只能用一次、1 小时过期、带 `tag:phone` 的入网钥匙，在主节点上要一个配对码，拼好后在屏幕上打开二维码图片，10 分钟后自动删掉。钥匙和配对码不打印、不出现在命令行里。服务器地址和 SSH 钥匙路径作为参数传入，不写进仓库。
2. 打开 App，扫二维码（或点「粘贴配对码」把上面这段 JSON 贴进去）。
3. App 依次：清掉旧的 Tailscale 状态 → 用 authKey 加入 Headscale → `POST http://<brain>/pair {code, deviceName}` → 拿到 `{deviceId, deviceToken, nodeId, epoch}` → 连 `ws://<brain>/ws`。
4. 以后每次打开 App 自动连上；切到后台就断开 Tailscale。
5. 设置页里可以「重新配对」，也能看到连接状态、当前节点、角色和 epoch。

设备令牌和 Tailscale 状态钥匙存在 iOS 钥匙串里（`KeychainSecureStore`）：开机后解锁过一次就能读，不同步到 iCloud，也不会从备份恢复到别的手机。换新手机或从备份恢复后要重新扫码。删掉 App 再装回来，旧令牌会在第一次启动时清掉。

## 关键设计

### Tailscale：用本机回环代理，不直接拨号

libtailscale 有两种用法：`tailscale_dial` 拿到一个连接的文件描述符，或者开一个本机回环的 SOCKS5 代理。选了代理：

- `URLSession` 原生支持 SOCKS5（`ProxyConfiguration`），HTTP 配对请求和 WebSocket 都能直接用系统实现，不用自己在文件描述符上写 HTTP 和 WebSocket 协议。
- 代理每次启动生成一个凭据，别的 App 和本机进程用不了。
- iOS 挂起 App 后回环监听会失效，所以切后台时关掉节点，回前台再重建。

日志上传在编译时就关掉了（`ts_omit_logtail`），代码里也不传日志回调；编译脚本会检查产物里有没有 `log.tailscale.com` 字样。

### 协议（v0）

以大脑那边的 `protocol/README.md` 和 `protocol/src/index.ts`（Zod 定义）为准。写这版时它还在同事的 `t3/typescript-brain-foundation` 分支上，没合进 main；字段都按那份 Zod 定义对过。代码集中在 `ClioCore/Protocol.swift`，以后协议改了只动这一处。

- **握手**：连上 `/ws`（带 `Authorization: Bearer <deviceToken>`）后先发 `hello {lastSeq?}`，收到 `welcome {nodeId, epoch, role, seq}`，接着是补发的事件、还在生成的回复的 `snapshot`，最后是 `ready`。`ready` 之前不发任何命令。
- **`hello` 不带 `lastSeq`** 表示从头补发全部事件（配对后第一次、换了节点或纪元时都这样）。
- **列表**：`sessions.list`、`messages.list`、`memory.list` 没有 `id`，大脑用同名的消息类型回答，不走 `receipt`。
- **会话**只有 `id`、`assistantId`、`createdAt`、`updatedAt`。标题是手机自己从第一条用户消息截出来的；「进行中」看有没有正在生成的回复；排序时间跟着事件的 `at` 往前推。
- **记忆事件**只带 `memoryId`、状态和动作，收到后重新 `memory.list` 拿原文。
- **增量**：`delta.offset` 按 UTF-16 计数，必须正好等于手机上的长度；对不上就用最后应用的 seq 重连，拿 `snapshot` 补全。`message.completed / failed`、`turn.stopped` 带终态全文，直接覆盖。
- **错误**：握手 401 当作令牌失效，不再重试，提示重新配对；连接被 4001 关闭表示纪元变了，马上重连；`error {code: cursor_ahead}` 表示手机的进度比大脑新，清掉缓存从头同步。配对接口的错误码（`invalid_code`、`not_primary`、`rate_limited`、`temporary_failure`）都翻成了大白话。

### 模型设置

设置 › 模型，分 DeepSeek、ChatGPT 和默认模型三块。命令和回执以 `protocol/README.md` 的「模型设置」一节为准（写这版时在 `t3/model-settings` 分支上）。

- 进页面、重连、收到 `models.key.changed` / `models.default.changed` 事件、登录成功或命令回执成功后，都重新要一次 `models.list`。列表不进缓存。
- **DeepSeek 密钥**：安全输入框，可以用系统的「粘贴」按钮（不弹粘贴授权）。点「验证并保存」后密钥立刻从输入框清掉，只装进 `models.setKey` 这一帧发出去；离开页面或 App 切到后台也会清空。协议层用 `SecretText` 包着，打印、`dump` 都只显示 `<secret>`。不写日志、缓存、UserDefaults。
- 回执的失败原因（`invalid_api_key`、`key_rejected`、`key_verification_rate_limited`、`key_verification_unavailable` 等）都翻成了大白话。模型设置命令 45 秒没回执算「不知道成没成」，断线时也一样，**不自动重发**。
- **ChatGPT 登录**：发 `models.codex.login.start`，收到 `pending` 推送后显示大号验证码（点按复制，10 分钟后从剪贴板过期、不走通用剪贴板）和「打开登录页」。登录页在 App 里用 `SFSafariViewController` 打开（只开 `https://auth.openai.com`），这样 App 不进后台、连接不断，成功推送能直接收到；打开时顺手复制验证码。
- 等待中断线也不清验证码：大脑重连后会再发一遍 `pending`；如果登录在手机不在时完成了，`models.list` 显示 `signed_in` 时就当作成功。
- 已登录时显示 5 小时额度和每周额度（进度条 + 重置时间）；大脑要聊过一次才有，没有时写「聊一次后显示额度」。
- **新对话选模型**：新对话时输入框上方有个小按钮，菜单里选 DeepSeek 或 ChatGPT，默认跟随默认设置，选回默认就恢复「跟随」。只在新对话里随 `send` 带 `provider`，已有会话不显示、也不带；重发未送达的消息时带同一个 `provider`，大脑才能按编号去重。

### seq 和 epoch

- 记住最后应用的 seq、它属于哪个节点和纪元，以及见过的最大纪元。
- 同一节点、同一纪元：`hello {lastSeq}`，大脑补发错过的事件；seq 不大于 lastSeq 的事件直接跳过。
- 纪元更大或换了节点：丢掉缓存，不带 `lastSeq` 重连，从头补发。
- 大脑的 seq 比手机记的还小（恢复了备份）：同上，从头来。
- 纪元更小（旧主节点）：只读，不应用它的任何数据，界面会说明。
- 角色不是 primary：只读，界面会说明。

### 未送达

- 发出去的消息在收到 `receipt` 之前显示「发送中」；15 秒没回执或者断线，变成「未送达」。
- 回执里有 `sessionId`、`messageId` 和这次提交的最后一个 `seq`；手机把事件应用到这个 seq 之后，这条才从发件箱里拿掉（用户消息这时已经在对话里了）。新对话也是靠回执里的 `sessionId` 切过去的。
- **从不自动重发**。没收到回执的消息，就算重连后补发的事件里看到了同样的内容，手机也认不出是不是自己发的，所以一直留着「未送达」，等用户点。点一下用同一个 id 重发，大脑凭 id 去重，回 `duplicate` 和第一次的回执内容。
- 没连上或还在同步时不让发，文字留在输入框里。

## 测试

- `clio-ios.ps1 test`：ClioCore 的 61 个测试，在 Linux Swift 上跑。用的是 `FakeBrain` 假服务器，按协议文件实现了握手、补发、快照、回执去重和列表。覆盖这些情况：
  - 协议编解码；
  - seq/epoch 规则；
  - 增量对不上时重连取快照；
  - 未送达和点按重发；
  - 断线重连补发；
  - 换纪元（包括 4001）；
  - 游标超前；
  - 令牌失效；
  - 模型设置：`models.list` 解析、各命令编码、密钥不外泄、各回执原因的大白话、ChatGPT 登录的等待 / 成功 / 失败 / 取消 / 重连后续上、新对话带 `provider`。
- `clio-ios.ps1 test-build`：模拟器 `build-for-testing`，把 App 和测试一起编一遍。Linux 上跑不了模拟器，所以只编不跑。

## 还没做

- 用 GRDB 做缓存：现在是 JSON 文件，每个会话只留最近 200 条。
- 往上翻页：客户端已经有 `loadOlderMessages`，界面还没接。
- 选助手。
- CoreText 分块渲染长回复。
- 没和真实大脑连起来测过配对。

## 查过的现成方案

- **TailscaleKit**（libtailscale 自带的 Swift 封装，BSD-3）：直接用，摘了需要的几个文件，见 `Packages/ClioKit/Sources/TailscaleKit/UPSTREAM.md`。
- **流式文字和滚动手感**：沿用旧版 Swift Clio 里从 Telegram-iOS 改编的代码（GPL），见 `Packages/ClioKit/Sources/ClioUI/ThirdParty/UPSTREAM.md`。
- **WebSocket**：用系统的 `URLSessionWebSocketTask`。它能走 SOCKS5 代理，不用加 Starscream 这类依赖。
- **缓存**：GRDB 很合适，但第一版数据量小，先用 JSON 文件，省一个依赖。

## 致谢

- [libtailscale](https://github.com/tailscale/libtailscale)（BSD-3-Clause）：内嵌 Tailscale 的 C 库和 TailscaleKit 封装，保留了原版权声明。
- [Telegram-iOS](https://github.com/TelegramMessenger/Telegram-iOS)（GPL-2.0-or-later）：流式文字显示和滚动物理，经旧版 Swift Clio 带过来。
