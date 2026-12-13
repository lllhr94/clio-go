# Paseo 遥控调研

## 结论

核对 [getpaseo/paseo](https://github.com/getpaseo/paseo) 的 main，提交 `e6687f8ecd8e7fd6b3d012a493119f3b85c41d22`（2026-12-13 10:42 UTC）。官网 [paseo.sh](https://paseo.sh)。同名的 Polkadot 测试网和旅游讲解 App 对不上「自己电脑上跑编码代理、用手机遥控」，下面只谈这一份。

**学它的遥控办法，不把程序拿进 Clio。** 它是自托管的编程工作台：家里的 Node 守护进程拉起 Claude Code、Codex 等，桌面、手机、网页、命令行看的是同一份。Clio 要的是有人味的个人助手。根目录 `LICENSE` 写明主体是 Apache-2.0，可以改编，但近 30 天主分支 1126 次提交，抽一块进来养不起。编程遥控若要现成的，旁边装官方原版，用无界面守护进程即可。

1. 守护进程主动连中继，手机不用开端口；Noise NK 端到端加密（`docs/relay-endpoint-security.md`，该提交）。
2. 断线后按时间线序号补缺口，直播流只负责马上能看（`docs/timeline-sync.md`）。
3. 同一台机器上中继和 Tailscale 谁快用谁（`packages/app/src/runtime/host-runtime.ts`）。多台电脑各是一份守护进程，没有旧主让位。
4. 推送交给 Expo 的 `exp.host`，自己不签 APNs（`packages/server/src/server/push/push-service.ts`）。有客户端近 3 分钟还在用，手机收不到推送。
5. 配对链接等于整机钥匙。没另设密码时，连上的人权限和主人一样。按手机单独吊销，这次没找到。

## 这次怎么核对

仓库浅克隆在本机临时目录 `%TEMP%\grok-src\paseo`，不在 Clio 仓库里。下文路径都属于这次检出，除非另标链接。当天的发布标签 `v0.21.2` 指在更早的 `9cba276aeb07d8cdaa7e397fe7887554b641ed69`；检出比标签晚，`package.json` 的 version 字段仍是 `0.21.2`。

这次没有把守护进程、桌面或手机跑起来，也没有在 16GB Mac mini 上量内存。功耗、真机手感和 Headscale 实连都没测。

## 1. 理念和定位

作者把产品写成一份给编码代理用的完整工作环境：开一个项目，让代理干活，看它在做什么，中途改口，再看差异和结果。文件、终端、差异、浏览器都是为这条主线服务的（`docs/product.md`，`public-docs/why.md`）。

主打四件事：

- 代理跑在你自己的机器上，用你已经登录好的 Claude、Codex 等，Paseo 不替你管这些账号（`public-docs/security.md`「Agent authentication」）。
- 桌面、手机、网页、命令行连同一个守护进程，关了某个屏幕，活还在那台机器上。
- 默认不统计、不强制注册 Paseo 账号。远程访问是可选的加密中继（`docs/product.md`）。
- 起步要轻：装好一个代理 CLI，打开桌面应用，守护进程自己起来；连手机就开中继、扫二维码，不必先懂 VPN（`docs/product.md`「Easy to start」）。

和 Clio 已经看过的几样东西对照：

| | 它把自己放在哪 | 手机是什么 | 多台电脑 |
| --- | --- | --- | --- |
| Paseo | 编程工作台，要替换写代码时的 IDE | 和桌面同一套 Expo 界面，能看对话、文件、差异、终端 | 每台机器一份守护进程，手机里存一个主机列表，点哪台看哪台 |
| T3 Code | 编码代理的控制面，一条线程对应一个文件夹 | React Native 客户端 | 客户端选主机，工作留在那台机器 |
| Alma | 个人助手，电脑是大脑 | 原生遥控器，离了电脑自己当不了助手 | 已配对的电脑可以列在一起，并能按手机吊销 |
| Orca | 坐在这台电脑上编排工作树、终端和代理交接 | 这次没看到「出门用手机遥控家里代理」这条产品线 | 本机编排；要换机器是另一套交接，不是手机列表里的第二台主机 |

Paseo 把「好看、自己掌控」做在编程场景上。人味（记得你、像朋友说话、生活首页）不在它的产品定义里。`docs/product.md` 写明产品和设计的决定权在维护者手里，目标是一个能独立长出来的插件生态，而不是把每个人的生活助手做进核心。

## 2. 架构

一块 Node 守护进程加上好几个连它的客户端。客户端和守护进程之间是一条 WebSocket，文字是 JSON，终端和传文件走二进制帧（`docs/architecture.md`）。

| 部分 | 技术 | 做什么 |
| --- | --- | --- |
| 守护进程 `packages/server` | Node.js，要求 `>=22.16.0`（根 `package.json` 的 `engines`） | 拉起代理、存时间线、接客户端、可选向外连中继 |
| 协议 `packages/protocol` | 守护进程和客户端共用的报文 | 只描述线上格式，不依赖守护进程实现 |
| 客户端库 `packages/client` | 同一套 WebSocket 驱动 | 应用和命令行都用它 |
| 界面 `packages/app` | Expo 57、React Native 0.86、React 19.2 | iOS、Android、网页，以及桌面里嵌的那套界面 |
| 桌面 `packages/desktop` | Electron 44 | 包住上面的界面，并替你把本机守护进程拉起来 |
| 命令行 `packages/cli` | 和界面同一套协议 | `paseo run`、`paseo daemon pair` 这类 |
| 加密通道 `packages/relay` | 在本仓库里 | 客户端和守护进程怎么握手、怎么加密。真正部署的中继服务器是另一仓库 |
| 中继服务器 [getpaseo/paseo-relay](https://github.com/getpaseo/paseo-relay) | Elixir，Apache-2.0 | 只转发密文。本仓库里旧的 Cloudflare 中继实现留着，文档写明没有部署（`docs/architecture.md`） |
| 时间线 | SQLite，`$PASEO_HOME/paseo.db` | 对话以守护进程记下的为准 |
| 终端 | 独立的终端工人进程 | 伪终端不跟守护进程同生共死，守护进程重启、崩溃、升级时终端还在（`docs/terminal-worker.md`） |

默认只听本机 `127.0.0.1:6767`（`public-docs/security.md`）。家目录默认 `~/.paseo`。代理记录是 JSON 文件，对话在数据库里（`docs/architecture.md`「Storage」）。

### 怎么驱动代理

Paseo 不自己当模型。它在你的机器上启动你已经装好的 CLI，密钥留在那些 CLI 自己的目录里。

| 代理 | 怎么接 | 出处 |
| --- | --- | --- |
| Claude Code | 官方 Agent SDK `@anthropic-ai/claude-agent-sdk` `0.3.326`，由 `query()` 拉起本机 `claude` | `packages/server/package.json`，`packages/server/src/server/agent/providers/claude/query.ts` |
| Codex | 本机 `codex app-server`，标准输入输出上的 JSON-RPC | `packages/server/src/server/agent/providers/codex/app-server-transport.ts` |
| Copilot、Cursor、Gemini CLI、Qwen、Kimi、GLM、MiniMax、TRAE 等 | 通用 ACP（Agent Client Protocol）适配器，目录里点名的有几十个 | `public-docs/supported-providers/index.md`，`packages/server/src/server/agent/providers/generic-acp-agent.ts` |
| OpenCode、Pi、Antigravity、Muse 等 | 各自的原生适配器，OpenCode 会拉起它自己的服务 | `public-docs/supported-providers/index.md`，`docs/architecture.md`「Agent providers」 |

国产模型没有单独的「Paseo 模型网关」。要跑 Kimi、Qwen、GLM，就在那台机器上装它们的 CLI，再从目录里加。Claude 的档位是：只计划、每次问、自动接受文件修改、用分类器自动审、以及跳过提问（`packages/server/src/server/agent/providers/claude/agent.ts` 里的 `DEFAULT_MODES`）。跳过提问时，用户自己设的询问规则和「问你一道题」仍然会交到人手里（`packages/server/src/server/agent/providers/claude/bypass-approval.ts`）。

官方 Claude / Codex 的「手机遥控」和 Paseo 这条线是两回事。Paseo 用无头 SDK 拉起的 Claude，官方 `claude.ai/code` 和 Claude 手机上看不见。有人在 2026-12-12 提了这件事，到这次检出仍开着（[getpaseo/paseo#13095](https://github.com/getpaseo/paseo/issues/13095)）。旁边若再跑一个插件去开官方遥控，会和 Paseo 抢同一个运行时。Clio 和 Paseo 不要同时去拉同一份 `~/.claude` 或 `~/.codex`。

## 3. 远程控制

### 手机怎么连回家

三条路，文档把中继放在手机的默认建议上（`public-docs/connectivity.md`，`public-docs/security.md`）。

1. **官方中继。** 新安装默认关闭。配对时才问你要不要开。守护进程从内网主动连到 `relay.paseo.sh:443`（地址写在 `packages/server/src/server/pairing-offer.ts`），手机也连过去。家里不用开端口、不用公网 IP。
2. **直连。** 把守护进程绑到 Tailscale 地址，或你自己填 IP 和端口。文档里的 Tailscale 步骤是：两边装官方客户端、进同一个 tailnet，手机用「直接连接」填那个地址，SSL 关掉（`public-docs/connectivity.md`）。代码认 Tailscale 网卡名、它的 IPv6 前缀，以及 `100.64.0.0/10` 这段地址（`packages/server/src/server/listeners.ts` 的 `isTailnetIPv4`）。Headscale 用的是同一套 Tailscale 客户端和同一段地址，按这个认法，尾网 IP 应当能被当成直连。文档没写 Headscale，这次也没实测。
3. **SSH。** 桌面和命令行可以用本机 OpenSSH 转到远端已经在跑的守护进程，不负责在远端安装或启动 Paseo。SSH 登录只走密钥，不弹 SSH 密码。手机文档的连接方式是中继和 Tailscale，没有把 SSH 写成手机路径。

中继被设计成不可信。两边用守护进程的长期 Curve25519 公钥做 Noise `NK`（X25519、ChaCha20-Poly1305、SHA-256），每条消息带递增计数器。默认拒绝旧的 NaCl `box`，因为那种旧握手没有重放保护（`docs/relay-endpoint-security.md`）。配对链接形如 `https://app.paseo.sh/#offer=...`，公钥放在 `#` 后面，浏览器不会把这段发给网站（`public-docs/security.md`）。中继能看到的是 IP、时间、消息大小、会话号和握手的公开部分。隐私页写明不存消息正文，运维日志和汇总指标可能会留（`packages/website/legal/privacy.md`）。

自己架中继可以改端点，并单独打开 TLS（`docs/architecture.md` 里 `daemon.relay.useTls`）。那仍然是他们这套协议，不是 Headscale。

### 配对和鉴权

信任锚是二维码或配对链接，里面有这台守护进程的公钥。链接要当密码看待（`public-docs/security.md`）。

连上之后，准入只有三种结果（`packages/server/src/server/session-admission-auth.ts`）：

- 同一台机器上的桌面或命令行，用本机文件里的 32 字节本地凭据，权限是主人。
- 没设密码：任何能把 WebSocket 握上来的客户端都是主人，方式记成 `unprotected`。中继上就是「谁有配对链接，谁就是主人」。
- 设了密码：密码以 bcrypt 存在 `config.json`，中继客户端在加密通道里送密码，中继看不到。错太多次会暂时拒绝。

`docs/permissions.md` 写了「一个主体、多台设备、邀请一次作废、可以单独收回」的模型。手机配对这条实际准入没有走到按设备发凭证。收回某一台手机，这次在源码和公开文档里没找到对应操作。想让旧链接失效，公开文档给的办法是设上或换掉守护进程密码。密钥文件坏了会重新生成（`packages/server/src/server/daemon-keypair.ts`），那也会让旧链接对不上，但这不是一个「登出这台手机」按钮。

### 断线、重连、补消息

客户端大约每 10 秒做一次应用层 ping。一个窗口里没有任何入站帧算一次失手，连续两次就拆掉这条套接字。App 回到前台时，用两个 5 秒窗口马上复查，因为系统挂起 JS 之后套接字看起来还开着，只有收到帧才能证明它活着（`docs/architecture.md`「WebSocket protocol」）。重连等待从 1.5 秒起、每次翻倍，上限 30 秒（`packages/client/src/daemon-client-core.ts` 的 `DEFAULT_RECONNECT_BASE_DELAY_MS`）。

同一台主机可以存好几条连接（中继、直连、SSH）。当前这条断了，就换探测结果里最好的一条。当前这条还活着时，另一条要连续 3 次都快出一截（至少 40 毫秒，并且至少快 35%）才切换；新的接上之前旧的先留着（`packages/app/src/runtime/host-runtime.ts`，`ADAPTIVE_SWITCH_THRESHOLD_MS`）。这是同一台机器换路，不是两台电脑抢主节点。

对话有两条运送：直播 `agent_stream` 求快，`fetch_agent_timeline_request` 求对。发现序号有洞，就按页向后要，直到服务器说没有更新的了。空着的对话如果突然收到后面的序号，会把那条丢掉，从 0 重新补，避免屏幕上只剩回复的尾巴（`docs/timeline-sync.md`）。已经交给守护进程的创建，重连会接上同一次操作，而不是再创建一份（`docs/architecture.md`「Creation ownership」）。

补的是守护进程已经收下的历史。手机在完全断线时写下一句、守护进程根本没收到的那句，这次没找到会落盘、等网络回来再发的发件箱。

待审批挂在还活着的代理会话内存里，再从供应商会话的 `getPendingPermissions()` 抄回来，不写进代理 JSON（`packages/server/src/server/agent/agent-manager.ts` 的 `refreshSessionState`；`agent-storage.ts` 里没有这个字段）。守护进程还在，重连后的目录快照能再带上这些请求。守护进程重启之后，要靠那个 CLI 会话自己还记着这道题。

### 推送

守护进程把通知 POST 到 `https://exp.host/--/api/v2/push/send`。iOS 由 Expo 转 APNs，Android 由 Expo 转 FCM。守护进程里没有自己的 APNs 证书。Android 优先级被写成 `high`，避免doze 时被拖很久（`packages/server/src/server/push/push-service.ts`）。手机用 EAS 的 `projectId` 向 Expo 要 token，再 `register_push_token` 交给守护进程（`packages/app/src/push-notifications/internal/expo-token.ts`）。token 租约 48 小时，过期不再发，要等 App 再连上续租（`packages/server/src/server/push/index.ts` 的 `PUSH_TOKEN_LEASE_MS`）。

什么时候响：

- 种类包括代理做完、代理要人、代理出错、终端做完、终端要输入。每台设备可以分开关（`packages/server/src/server/push/index.ts` 里旧客户端的默认偏好）。
- 有任何一个客户端在 3 分钟内还有活动，就不发手机推送，改在那台最近用过的客户端上弹应用内通知（`packages/server/src/server/agent-attention-policy.ts`，`PRESENCE_THRESHOLD_MS = 180_000`）。人正看着这个代理时，连应用内通知也省掉。
- 同一次「做完了」在没人读之前只通知一遍。
- App 在前台时，推送进通知中心，不响、不弹横幅（`docs/notifications.md`）。
- 点通知按主机和代理 id 打开。代理后来换了工作区也没关系，不用通知里那个可能过期的工作区提示。

F-Droid 这种从源码编的 Android 包拿掉了 Firebase / Expo 推送原生模块，配对还能用，推送不能用（`docs/android.md`「F-Droid」，`packages/app/src/fdroid/expo-notifications.ts`）。2026 年 8 月有人要求不要依赖 FCM（国内和去谷歌的系统收不到），那个 issue 被标成重复后关掉了（[getpaseo/paseo#1292](https://github.com/getpaseo/paseo/issues/1292)）。这次检出里没有 UnifiedPush。

### 多台电脑

客户端登记簿是一个主机数组，每台有自己的名字、密码和多条连接（`packages/app/src/types/host-connection.ts` 的 `readHostRegistry`）。侧边栏可以在主机之间换（`docs/design.md` 把主机切换放在可搜索的选择器里）。换的是「现在看哪台机器」。代理、文件和终端留在启动它们的那台守护进程上，不会跟着手机把「主节点」让给另一台。没有「同一时间只有一个主、旧的自动退位」。

Hub 是另一条线：守护进程主动连 `hub.paseo.sh`，用来接 GitHub、Slack、Discord 这类事件。默认没有执行权，中继不参与这条连接（`docs/hub.md`）。这是托管的自动化入口，不是家里节点之间的主备切换。

## 4. 功能一行表

| 功能 | 做什么 | 做得怎么样 | Clio 学不学 |
| --- | --- | --- | --- |
| 守护进程加多客户端 | 活留在一台机器上，屏幕只是窗口 | 这条结构适合遥控，也是它和「手机上再跑一套大脑」的分界 | 学结构。Clio 的主节点已经是这个形状 |
| 桌面应用顺手拉起守护进程 | 打开就能用，命令行另起的进程它只附着、不乱关 | 对不想配服务器的人很合适 | 学「桌面负责把本机大脑拉起来」。实现用他们的 Electron 则不必 |
| 手机是完整客户端 | 对话、文件、差异、终端都在手机上 | 编程时够用；生活助手用这套会太像 IDE | 学「手机能把一件事做完」，界面自己画 |
| 网页 | 守护进程可以顺便把网页界面发出去 | 要先设密码再绑到网上，静态页本身不验密码 | 家用可以后做。先做密码和绑定地址 |
| 命令行 | 和界面同一套操作 | 适合脚本，不适合当主人每天的入口 | 有余力再学 |
| 多供应商 | Claude 用 SDK，Codex 用 app-server，其余大多走 ACP | 适配器多、跟着上游改，这是仓库这么吵的原因之一 | 学「一个接口、各家一个小适配器」。不要把他们的适配器目录搬进来 |
| 并行工作树 | 一件事一个目录、一个分支 | 对写代码很合适 | 编程场景可学。聊天和记忆不要塞进工作树 |
| 代理再去开代理 | 内置工具让代理建工作树、发提示、收结果 | 强，也更容易失控 | 先不要。Clio 第一期人还在环里 |
| 终端工人 | 终端比守护进程活得长，断线能把屏幕补回来 | 设计清楚；口碑里终端一直是槽点（见第 6 节） | 学「终端别跟大脑同生共死」。渲染自己做 |
| 差异和合并请求 | 和对话放在一起看 | 编程工作台的本分 | 编程视图要的话再学 |
| 内置浏览器 | 只在桌面，按工作区和配置分会话 | 重，还要处理快捷键别串到输入框 | Clio 第一期不做 |
| 语音听写 | 默认开。本机 ONNX，默认识别模型是只懂英语的 Parakeet；另有欧洲多语和号称 99 种语言的 Whisper | 听写流程完整：音量、计时、取消、采用、采用并发送 | 学这套确认，不要用它的英语默认模型 |
| 语音对话模式 | 默认关。听和说在本机或 OpenAI，推理仍走你已登录的 Claude / Codex / OpenCode | 文档写明语音和打字一样能下命令 | 人味可以后做。中文要另选模型 |
| 中继 | 不开端口就能从外面连 | 加密做得认真；要依赖他们的服务器才能看见元数据 | 学握手和「中继不可信」。Clio 的路是 Headscale 直连 |
| Tailscale / 直连 | 绑到尾网地址，或手填 IP | 和 Headscale 的地址规则对得上，未实测 | 学。这是 Clio 该用的那条 |
| SSH | 桌面和命令行转到已经在跑的守护进程 | 手机文档没把它当手机路径 | 备用即可 |
| 同机多路自动切换 | 中继和直连之间按延迟换 | 有防抖，避免抖一下就来回切 | 学这个阈值思路 |
| 多主机列表 | 手机记住多台电脑 | 各干各的，没有主备让位 | 列表可以学。让位要自己做 |
| 推送 | 做完、要人、出错 | 桌面还开着会把手机推送吃掉；国内 Android 走 FCM | 学「正看着就不推」。APNs 自己签，别绑 Expo |
| 审批卡片 | 时间线里的卡片，按钮由供应商给；没有按钮时默认拒绝和允许 | 问问题和「执行计划」分成不同卡片 | 学卡片和「跳过提问仍拦人设的规则」。待审批要自己落盘 |
| 断线补历史 | 序号、整轮、分页 | 这是这份代码里最值得抄的设计 | 学 |
| 插件 | 守护进程上跑，各端都能看见 | 和守护进程同一用户权限，文档要求只装信任的 | 先不要。人味和安全先在核心里 |
| Hub | 外面的事件来启动代理 | 托管服务，默认没有执行权 | 不要。事件入口以后用自己的节点 |
| 定时任务 | 守护进程里 cron | 机器关了就不会跑 | 有节点常开以后再学 |
| 中文界面 | `zh-CN` 在支持列表里 | 翻的是按钮和状态，不翻代理说的话 | 界面文案可以参考语气，别当翻译包来用 |
| 密码 | 可选，bcrypt | 直连和中继都能用 | 学。尾网上也要设 |
| Docker | 一个容器里跑守护进程和网页 | 要自己放进代理 CLI 和密钥 | 家里用 Mac mini 时不必先上容器 |

## 5. 界面和体验

设计文档给的性格是：空、静、少装饰。一行、一个标签、一个控件。层次靠字重和颜色，不靠把字放大。大多数界面字是同一个基准号，手机新安装默认 15px，正文（对话、输入框）单独更大（`docs/design.md`）。

触控控件默认做到 44 点高。输入框那一排是例外：整行 44 点，里面的发送、停止、语音是 36 点的圆，换状态时右边那个圆不挪地方，避免键盘上的按钮跳。一页最多一个强调色按钮。删除、移除这类红字只出现在已经点过确认之后。Android 用系统水波纹，iOS 和网页用按下时的淡色；滚动抢走手指时不给按下反馈。

手机主界面是左中右三块：代理列表、当前对话、文件。三块互斥，一次滑动，220 毫秒，缓动曲线写死在 `packages/app/src/mobile-panels/provider.tsx`（`ANIMATION_DURATION = 220`）。转屏或折叠时不弹一下，直接定到该在的位置（`docs/mobile-panels.md`）。冷启动落在对话，不记住上次拉开了哪一栏。

听写是麦克风按钮，录的时候有音量条和计时，可以取消、重试、只采用文字、或采用并马上发送（`packages/app/src/components/dictation-controls.tsx`）。语音模式另外在设置里开。默认本机模型是英语识别加英语朗读（`public-docs/voice.md` 的 `parakeet-tdt-0.6b-v2-int8` 和 `kokoro-en-v0_19`）。主人要说中文，这个默认不能用，得换 Whisper 或云端，并且要自己听过。

审批卡画在对话流里（`packages/app/src/agent-stream/view.tsx` 的 `PermissionRequestCard`）。供应商带来什么按钮就显示什么；没带时是「拒绝」和「允许」（计划类是「开始做」）。问答题走另一张表单卡。点下去等守护进程最多 15 秒。卡片跟着那次请求的 id 走，请求换了，按钮的「正在提交」状态会清掉。

这次没在真机上滑过。上面这些是设计和源码里的行为，不是手感结论。社区里夸的是「轻、顺、手机能接着干」，抱怨集中在终端和子代理卡住（下一节）。

## 6. 许可证、活跃度、评价

**许可证。** 根 `LICENSE` 和 `package.json` 都写 Apache-2.0：可以改、可以再发布，保留版权声明和 NOTICE，改过的文件要标明。同一段还写了第三方组件沿用原许可证，所以不能把整个目录都当成 Apache。例如 `packages/react-native-enriched-markdown/LICENSE` 是 MIT（Software Mansion）。GitHub 上的许可证检测是 `NOASSERTION`，因为文件开头有这段第三方说明，不是「没有许可证」。中继仓库 [getpaseo/paseo-relay](https://github.com/getpaseo/paseo-relay) 也是 Apache-2.0。没有单独的商标文件；名字和标志要不要避，这次没有书面授权条款，自己改完再分发时应换名字。

**活跃度（2026-12-13 用 GitHub API 查的）。** 约 2.8 万 star，3463 fork，2151 个未关闭 issue。贡献者列表按每页 1 人翻到最后一页，是 314 个账号。2026-11-13 之后的提交搜索结果是 1126 条。12 月 6 日到 13 日从 `v0.19.3` 发到 `v0.21.2`，大约一天一个版本。中继仓库 175 star、46 fork，最后推送停在 2026-11-25。`docs/product.md` 写明方向由维护者定。节奏快，issue 也多，适合拿来用官方发行包，不适合当成自己要长期合并的上游。

**别人怎么说。** 只记有出处的，并标明时间，因为这个项目两周就能变一截。

- App Store「Paseo - Remote Coding Agents」（[id6758887924](https://apps.apple.com/us/app/paseo-remote-coding-agents/id6758887924)）：2026-12-13 检索页上是免费、4.9 分、132 个评分，包大约 127MB。商店文案强调本机语音、工作树、实时输出和可选加密中继。
- Reddit r/PaseoAI，2026-10-01：[帖子](https://www.reddit.com/r/PaseoAI/comments/1wv7z99/paseo_is_the_only_multi_harnass_tenant_that/) 称它是用过的编排里最顺的，Android 和语音好用。评论里有人说终端发闷，有人说 iOS 更新会停在「关不掉 Paseo」。这是个别人的机器，不是普遍测量。
- 2026-11-11 的一篇评测（[andrew.ooo](https://andrew.ooo/posts/paseo-review-orchestrate-coding-agents-desktop-mobile/)）认为守护进程加多客户端这条是对的，同时提醒还在 0.x、发版很快、积压多、插件和主人权限相同。文中的 issue 数字已经过时（当时约 946，这次查询是 2151）。
- 2026-08-08 的一篇使用记（[CoderRed](https://coderred.com/posts/2026/08/paseo-self-hosted-agent-orchestrator-review/)，客户端 0.3.0、守护进程 0.2.5）喜欢「换电脑仍看同一个守护进程」，后来因为终端字形坏掉改回 Orca。那是很早的版本，不能当成现在的缺陷清单，只能说明终端曾经伤到过留存。

## 7. 对 Clio

Clio 最看重的顺序是界面顺、有人味、自己掌控。Paseo 强在前一条的编程手感和第三条的「代码留在自己机器上」。人味它不做。所以它是遥控课，不是助手的底子。

**值得学**

- 大脑在常开的那台机器上，手机只是客户端。桌面应用负责把本机守护进程拉起来，命令行另起的不随便杀掉。
- 外面连回来优先走已经有的尾网（Headscale / Tailscale 直连）。中继只作「尾网没有时」的备用，而且中继必须当成能看见元数据的陌生人：端到端加密、计数器防重放、公钥放在链接片段里。
- 同一台机器的几条路（直连、中继）按延迟换，连续几次都明显更快才切，新的没接上就留着旧的。
- 对话以落盘序号为准。直播可以丢、可以乱一下，重连按页把洞补满。创建用幂等键，重试不复制出第二个代理。
- 人正看着，或另一块屏幕 3 分钟内还在用，就不要再推一条「做完了」。推送文案带上一句结果，点进去按代理 id 找，不信通知里过期的位置。
- 审批是对话里的一张卡，按钮跟这次请求走。即使用户开了「少问」，用户自己写的硬规则和「问我一道题」仍然要停下来。
- 听写要有音量、计时、取消、先看文字再发送。
- 直连也要密码。配对材料当密钥保管。

**不要学**

- 不要把这份仓库或其中的界面嵌进 Clio。Apache-2.0 在法律上允许改编，维护成本不允许。一天一个版本，协议和适配器都在动。
- 不要用它的产品壳当生活助手。工作树、差异、内置浏览器、插件市场都是 IDE。硬套会挤掉人味。
- 不要用它的默认语音模型。英语识别和英语朗读，对主人的中文不合适。
- 不要把推送绑在 Expo 上。那是他们的 App Store 包才能用的 `projectId`；分叉后 APNs 要自己签。Android 走 FCM，国内和没有谷歌服务的机器会哑。F-Droid 包直接没有推送。
- 不要只靠配对链接当鉴权，也不要假设能按手机吊销。Clio 要的是每台设备一张可收回的凭证。Paseo 的文档写了这个模型，手机配对的代码还没做成这样。
- 不要做「多台同时都是主」。它的多主机是并列观看。Clio 已经定了一台主、点切换后旧的让位，这套得自己写。
- 不要上 Hub，也不要和 Paseo 同时驱动同一份 Claude / Codex 登录目录。
- 不要在 16GB Mac mini 上默认再开一套 Electron 桌面加本地大语音模型。这次没量到内存。若只想试官方遥控，用无界面守护进程，语音先关。

**能不能直接拿一块来用**

能装官方原版，放在 Clio 旁边，专门干编程遥控。无界面守护进程加手机，走家里的 Headscale 直连；他们的中继留着当尾网不通时的备用。不改它的代码，就不碰商标和合并。

不能当成 Clio 的库。`@getpaseo/client` 和协议包说的是它的守护进程；抽出来 Clio 的大脑接不上。加密通道在法律上可以改写进自己的程序，但那是一整套握手、分片和版本协商，而且中继服务器是另一个 Elixir 项目。Clio 已有 Headscale，再养他们的中继是第二条门卫。时间线补洞、在场才不推送、多路切换的阈值，用自己的 TypeScript 按上面的行为做一遍，比嵌这 9000 多个文件划算。

这次检出大约 9158 个文件。第三方组件的许可证要逐个看，不能因为根上写了 Apache 就把 Markdown 渲染、终端模拟那些依赖也当成可以随意改牌的代码。
