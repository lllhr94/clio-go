# Alma 调研报告

> 调研基准（2026-12-11）：[`yetone/alma-relay`](https://github.com/yetone/alma-relay)（MIT，`5d21d18`）、[`yetone/alma-plugins`](https://github.com/yetone/alma-plugins)（README 标明 MIT，`ccff74c`）、[`yetone/alma-releases`](https://github.com/yetone/alma-releases)（闭源二进制：`v0.4.2452`、`android-v7.90`）、官网 [`alma.now`](https://alma.now/) 及发布包实查（`Alma.exe`、`Alma.app`、`Alma-7.90.apk`）。

**一句话结论**：**Alma 的桌面端确实用 `egoist/mygo v0.7.4` 做了原生壳，但它的 iPhone 和 Android 版并不是 MyGo，而是原生 Swift / Kotlin Compose 开发的「纯电脑遥控器」**——它没有给 Clio #25 提供「MyGo 上架 iPhone」的现成先例，却在「MyGo 桌面端避坑、MIT 协议中继与 E2E/推送通道、Needs You 待办置顶、细粒度插件声明」上提供了最贴近 Clio 技术栈的一手参考。

---

## 1. 它是不是 MyGo 做的、怎么用的

| 端 | 实际技术栈 | 实查出处 |
| --- | --- | --- |
| 桌面端（Win/Mac/Linux） | **是 MyGo**：`github.com/egoist/mygo v0.7.4`（`./third_party/mygo` 临时替换，`-tags=mygo_noinspector`）+ Go 后端 `alma-server` + 懒唤醒 Node 24.22.3 兜底 | `v0.4.2452` `Alma.exe` `go version -m`、[`Alma.app` `THIRD_PARTY_NOTICES.md`](https://github.com/yetone/alma-releases/releases/tag/v0.4.2452) |
| Android 端 | **不是 MyGo**：原生 Kotlin + Jetpack Compose（`compose.ui 1.8.3`、`material3 1.3.2`） | `android-v7.90` `Alma-7.90.apk` `META-INF/*.version` 与 `classes.dex` |
| iOS 端 | **不是 MyGo**：原生 Swift 6.2 + 原生 iOS 26 Liquid Glass / Live Activity | `v0.4.1893`（Swift 6.2 兼容）、`v0.4.2015`（Live Activity）、[`alma.now`](https://alma.now/) 截图 |

- **它怎么用 MyGo（以及能学的用法）**：
  - **自绘 UI + WebView 混用**：主界面用 `mygo/ui`、`ui/editor`、`ui/markdown`、`plugins/glass`；内置浏览器与 Artifacts 嵌系统 WebView（Windows 补齐 HTML5 全屏同步，见 [mygo#1872](https://github.com/egoist/mygo/issues/1872)）。`Clio 用在哪`：#24 桌面端卡片与内嵌预览（ADR-0012）。`代价`：混合层仍要自己管 WebView 焦点与全屏状态同步。
  - **纯 Go `goja` 跑 JS 图表引擎**：在 `desktop-native` 里用 `dop251/goja` 跑打包好的 `beautiful-mermaid` + `elkjs`（`v0.4.2452` `THIRD_PARTY_NOTICES.md`），不为此起 Node 或隐藏 WebView。`Clio 用在哪`：#14 之后的流程图/结构化卡片渲染（ADR-0009 正文卡片插槽）。`代价`：静态资源体积增大，`goja` 维护复杂 JS 兼容的成本。
  - **多屏/多卡/全屏避坑**：推动了 MyGo 修复窗口恢复超出副屏工作区（[mygo#2443](https://github.com/egoist/mygo/issues/2443)）、全屏退出重开无窗口（[mygo#2642](https://github.com/egoist/mygo/issues/2642)）、Win 双显卡花屏绑主屏适配器（[mygo#2701](https://github.com/egoist/mygo/issues/2701)）、老 Intel Metal 禁用特化管线与按需关 `framebufferOnly`（[mygo#1566](https://github.com/egoist/mygo/issues/1566)）。`Clio 用在哪`：#24 桌面端多窗口卡片记忆与 Windows/macOS 图形兼容（ADR-0007、ADR-0012）。`代价`：它也用了 `./third_party/mygo` 临时替换，印证 ADR-0007「改了立刻推上游、不长期分叉」的必要性。
  - **没找到**：桌面端闭源，窗口拖出、手势和弹簧动效参数的代码级实现**没找到**。

---

## 2. 手机版（重点）

- **定位、平台与更新节奏**：
  - **定位是「纯遥控器」，不能独立跑本地助手**：[`alma.now/zh/`](https://alma.now/zh/) 明确写明「和电脑上的 Alma 配对后，一切都跟着你走」；实查 `Alma-7.90.apk` 无本地大模型或 Agent 循环（仅有本地 `sherpa-onnx` 离线语音听写与 `libtermux.so` 终端视图），未配对时首屏直接提示扫电脑二维码（`Alma.exe`：`还没有手机连接过 — 用手机扫描下方二维码`）。
  - **分发与节奏**：iOS 为 TestFlight 公测（[`testflight.apple.com/join/rSzrhtBH`](https://testflight.apple.com/join/rSzrhtBH)，`Join the Alma Agent beta`，App Store 公开正式版**没找到**）；Android 在 `yetone/alma-releases` 直接发 APK（最新 `android-v7.90`，与桌面端几乎同频日更，12 月 9–11 日两天连发 35+ 个 Android 版本）。
  - **对 Clio #25 的关键结论**：因为 Alma 手机端走的是原生 Swift / Compose 而不是 MyGo，它**不能证明** MyGo iOS 已通过真机/商店实战检验；#7 和 #25 的 `tsnet + MyGo` iOS 链路仍必须由 Clio 自己在真机验通。`代价`：Clio 选择三端统一用 MyGo 省掉三套 UI 代码，换来的是自己给 MyGo iOS 当先行者。
- **界面与交互细节（出处：[`alma.now`](https://alma.now/) iPhone 截图与 `alma-releases`）**：
  - **Agents 首页**（`ios-agents-light.webp`）：顶栏居中菜单 + 右上角 Liquid Glass 双键胶囊（`… / +`），下方按工作区滤镜条带状态圆点，列表强分组为 **Needs You（Wants approval / Asked you）→ Working → Settled**，把需要人拍板的会话推到最顶，底部悬浮玻璃搜索框。`Clio 用在哪`：#25 iPhone 主线与 #22 待审批汇总提醒。`代价`：多节点下需要靠状态轮询或推送保持置顶新鲜度。
  - **会话页与提问卡片**（`ios-agent-ask-light.webp`、`ios-chat-light.webp`）：顶栏左侧返回圆钮 + 居中可折叠标题（`v0.4.1696`）+ 右侧「搜索 / 终端 / 更多」胶囊；工具步骤折叠成浅灰可展开条；把 Agent 提问转成带面包屑进度条的可点击数字选项卡；底部 `+` 与「大脑」按钮直接切换当前会话的真实模型和思考强度（`v0.4.2424`，不显示含糊的 `Default`），支持按住说话（`Hold to talk`）与键盘收起按钮（`v0.4.2430` 修复中途白屏自恢复）。`Clio 用在哪`：#25 聊天页、#22 审批卡、#46 模型展示。`代价`：需要规范工具提问 schema，否则只能退回自由输入。
  - **Today 日报页**（`ios-today-light.webp`）：顶栏 `Chat / Today / Routines` 三段切换，按 `Needs you / Morning / Late night` 列出当日后台代理与例行任务摘要，无异常任务折叠到底部（`2 more with nothing to report`）。`Clio 用在哪`：第二期多助手日常汇总与「闲聊」入口。
  - **Remote Screen 远程屏幕**（`ios-remote-screen.webp`、`Alma.exe`、`Alma-7.90.apk`）：基于 WebRTC（`pion/webrtc/v4` + `libjingle_peerconnection_so.so`）在横屏全屏看控桌面，提供虚拟 `esc / tab / 方向键` 与低速降帧率保画质（`v0.4.2372`），甚至支持 `alma-screen.exe` 远程解锁电脑与系统授权弹窗。`Clio 用在哪`：Clio 第一期不做屏幕流（只管节点文件夹和会话，ADR-0002/0004），不建议引入 WebRTC 重量级依赖。
- **配对、撤销、多机与后台处理（出处：`Alma.exe`、`Alma-7.90.apk`、`alma-relay`）**：
  - **扫码配对**：桌面端本地生成 256-bit 随机连接码，生成 `alma://connect?...` 二维码与链接，开启 E2E 时二维码内含密钥材料（`Alma.exe`：`pairDescriptionE2E`）；支持手机扫码或手动粘贴（`Alma-7.90.apk` 含 `Paste pairing link`）。具体 query 字段名在闭源客户端内，**没找到**明文结构定义。
  - **单设备移除与全量吊销**：桌面端「远程访问」列出已配对手机并可**移除单台手机**（`移除「{{name}}」？`），旧版手机不支持单台登出时提示**「重新生成连接码」**一次吊销全部旧配对（`Alma.exe` `mobileRelay.phones`）。同一配对被另一台桌面端顶替时，原桌面端收到关闭码 `4000` 并提示「已被接管」不死循环重连（`PROTOCOL.md:40`、`Alma.exe`）。
  - **多机、断网与后台**：手机把所有已配对电脑的 Agent 聚在同一列表并标明来源电脑（`v0.4.2430` 更新提示写明 `On HQ`）；网络切换时在「局域网直连 `/__alma_lan__`、Tailscale、中继」间探测切换（`Alma-7.90.apk` 有 `Mac found on the LAN while the relay dialled`）；回复进行中安卓启前台服务 `ReplyKeepAlive` 保活；切后台后靠中继代发 APNs（含 iOS Live Activity）与 FCM data-only 推送。
  - **对比 Clio 本机节点（ADR-0001 / ADR-0004）**：Clio 手机自带本机节点，断网无远端节点也能直接用模型、看本地会话与记忆；Alma 手机端离了电脑即停摆。但 Alma 的 **QR 扫码+粘贴降级、单设备移除、连接码全量轮换、按电脑来源标注、待办置顶** 完全可直接用于 Clio 手机端连接远端节点（ADR-0004 / ADR-0006）。

---

## 3. 远程访问与中继（`yetone/alma-relay`，MIT）

- **它怎么做**：
  - **架构与零磁盘状态**：桌面端主动 `WSS /agent?th=<sha256_hex(token)>` 连出，中继仅在内存按 `tokenHash` 建表（支持 Node 或 Cloudflare Workers + SQLite Durable Objects WebSocket Hibernation），手机走 `HTTPS/WSS /c/<token>/*`（[`docs/PROTOCOL.md:7-24`](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/docs/PROTOCOL.md#L7-L24)）。
  - **流式与背压（Protocol 1 → 3）**：P2 用二进制帧（`HCHUNK`/`HBODY`/`WBIN`/`WTEXT`）+ 上传 `hack` 窗口（4 MiB）；P3 加下行逐流 `ack` 窗口（默认 `1 MiB`），彻底解决单台慢手机拖死整条桌面隧道的问题，SSE 响应块到达即推手机（[`docs/PROTOCOL.md:77-146`](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/docs/PROTOCOL.md#L77-L146)、[`shared.mjs`](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/shared.mjs)）。
  - **断线无感恢复（`Resume`）**：`v1.5.0` 起桌面断线后中继保留手机 WebSocket `30 s`（`RESUME_GRACE_S`）并缓存最多 `1 MiB`/套接字消息，桌面带 `resume: [id…]` 重连后无缝续接（[`docs/PROTOCOL.md:147-179`](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/docs/PROTOCOL.md#L147-L179)）。
  - **E2E 与防重放**：默认开启 E2E 时桌面只放行 `wopen /__alma_e2e__`，明文 `hreq` 直接回 `403`（[`docs/PROTOCOL.md:16-18`](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/docs/PROTOCOL.md#L16-L18)）；`alma-relay-e2e/v1` 每方向维护 64-bit 递增计数器作 AES-GCM IV（`4 zero bytes || n`）与滑动防重放窗口，每次握手重派密钥（[`docs/PROTOCOL.md:180-206`](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/docs/PROTOCOL.md#L180-L206)）。具体密钥交换算法（如 X25519/HKDF 细节）因未在 `alma-relay` 公开、在闭源端内，**没找到**。
  - **推送代发**：中继持有 APNs（支持 `liveactivity`）与 FCM 密钥，桌面发 `push` 帧由中继代发并回传失效 token 供清理（[`apns.mjs`](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/apns.mjs)、[`fcm.mjs`](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/fcm.mjs)）。
- **对比 Clio `tsnet + Headscale`（ADR-0006）**：
  - `tsnet` 强在「安全加密全交 WireGuard、同局域网自动 P2P、与代理 App 隔离」，但代价是 iOS 单项增重 `16.1 MB` 且纯依赖香港 DERP；`alma-relay` 强在「普通 HTTPS/WSS 抗极端网络/代理干扰、可免费部署 Cloudflare Workers、自带 APNs/FCM 离线唤醒」。
  - `Clio 用在哪`：**不替代 `tsnet`**，可在 ADR-0006 之后作为「tsnet 不通时的 HTTPS/WSS 备用通道」或「香港 VPS 上的轻量推送中继（MIT 可改编，需致谢）」。`代价`：若走中继传输数据，须自建 E2E 握手与防重放层（增加安全审计面，违背 ADR-0006 第一期「不自己写加密」原则，故建议仅第二期考虑，或只先借其 APNs 推送桥）。

---

## 4. 插件（`yetone/alma-plugins`）

- **它怎么做**：
  - **清单与能力声明**：`manifest.json` 声明 `id`、`engines.alma`、`type`（`tool / ui / theme / transform / provider`）、细粒度 `permissions`（如 `filesystem:read`、`shell:execute`、`network:domain:chatgpt.com`、`tools:register`、`ui:webview`）、`activationEvents` 与 `contributes`（`tools / commands / themes / providers / configuration` JSON Schema）（[`README.md`](https://github.com/yetone/alma-plugins/blob/ccff74ce/README.md)、[`openai-codex-auth/manifest.json`](https://github.com/yetone/alma-plugins/blob/ccff74ce/plugins/openai-codex-auth/manifest.json)）。
  - **加载、隔离与钩子**：入口 `activate(context)` 返回 `{ dispose }`（[`plugin-api/src/index.ts:26-28,533-612`](https://github.com/yetone/alma-plugins/blob/ccff74ce/packages/plugin-api/src/index.ts#L26-L28)）；提供按插件隔离的 `storage.local / workspace / secrets`；事件钩子含 `chat.message.willSend`（可改写 `content` 或 `cancel`）、`tool.willExecute / didExecute / onError`（[`plugin-api/src/index.ts:162-234`](https://github.com/yetone/alma-plugins/blob/ccff74ce/packages/plugin-api/src/index.ts#L162-L234)）。
  - **主题色板与市场更新**：主题包集中声明语义色板（含 `chatUserBg`、`sidebar` 与 `syntax*` 代码高亮色，[`catppuccin-theme/main.ts`](https://github.com/yetone/alma-plugins/blob/ccff74ce/plugins/catppuccin-theme/main.ts)）；内置市场由仓库 [`registry.json`](https://github.com/yetone/alma-plugins/blob/ccff74ce/registry.json) 索引，点击即安装/刷新。
- **Clio 用在哪（#26 / ADR-0009）**：
  - 权限枚举（尤其 `network:domain:<host>` 域名白名单）直接映射到 ADR-0005 的审批档位；`contributes.configuration` JSON Schema 可直接驱动 #26 的「设置项」插槽；`dispose()` 协议匹配 #26「卸载即撤回、数据先保留」。
  - `代价`：Alma 在同进程直接跑 JS，无真沙盒且进不了 iOS；Clio 仍坚持第一期纯数据主题 + 内置走插槽、第二期上 Extism/wazero（ADR-0009）。

---

## 5. 产品功能与交互（Alma 有而 Clio 尚未做）

| 功能 / 交互 | Alma 做法与出处 | Clio 对应位置与建议 | 代价 |
| --- | --- | --- | --- |
| **工作区（Workspaces）** | 侧栏按项目目录分组、多根目录、Git worktree 隔离与合并状态徽标（[`docs/zh/features/workspaces`](https://alma.now/docs/zh/features/workspaces)、`v0.4.2387`） | **#62 工作区**（第二期）：直接参考其「工作区过滤 + worktree 状态展示」 | 跨节点目录映射与状态同步复杂度 |
| **编码代理统一对话** | `herdr` 面板转结构化对话，折叠工具步骤、提问变选项、一键切真实终端（[`docs/zh/features/herdr`](https://alma.now/docs/zh/features/herdr)） | #22 / #27：把多步工具调用折叠摘要、提问工具做按钮卡片 | 要维护 CLI 输出解析与终端桥接 |
| **Today 与 Routines** | 日报页按需聚合「待我处理 + 早晚完成」并折叠静默项（[`alma.now/zh/`](https://alma.now/zh/)、`ios-today-light.webp`） | 第二期定时任务与多助手「闲聊」汇总 | 需要后台节点调度与去噪摘要 |
| **透明可编辑记忆** | 记忆可视、可改、可删，支持本地睡眠整理；`nowledge-mem` 插件支持 `recallPolicy` 分级（[`docs/zh/features/memory`](https://alma.now/docs/zh/features/memory)、[`nowledge-mem/manifest.json`](https://github.com/yetone/alma-plugins/blob/ccff74ce/plugins/nowledge-mem/manifest.json)） | **#27 助手**：用户随时改记忆 + 控制注入策略（首轮/每轮/按需查） | 睡眠整理耗 token 与提示词调优 |
| **Boards 与 Artifacts** | 看板可 `.alma/boards.json` 随 Git 共享并同步 GitHub/Gitea Issues（`v0.4.2411`–`20`）；对话内联交互预览（[`docs/zh/features/artifacts`](https://alma.now/docs/zh/features/artifacts)） | 第一期只做文件/图表正文卡片（ADR-0012），看板/Git 同步放第二期后 | 维护多外部平台同步与渲染器 |
| **阅读版式切换** | 内置 `replyStyleReading / Classic` 与 `chatWidthStandard / Narrow`（`Alma.exe` i18n） | **ADR-0010 / #54**：Clio 默认陶土主题的阅读排版，可保留窄/标准栏宽开关 | 多套排版回归截图工作量 |

---

## 6. 其他值得借鉴的工程实践

1. **Go 渐进替换 Node + Kill Switch**：桌面后端把工具和模型代理逐路由从 Node 迁到 Go（`server-go` G1~G314），每迁一条都带环境变量回退开关（如 `ALMA_NODE_LOCAL_TOKEN_LIMIT=1`，`v0.4.2414`），默认不唤醒 Node（`v0.4.2393`）。Clio 全 Go 底座无需混跑 Node，但「新老路径切分 + 一键回退开关」在 #22/#23/#27 演进时极实用。
2. **订阅 OAuth 与外部工具安全**：`openai-codex-auth` 等通过插件接入 OAuth 订阅池；`Alma-7.90.apk` 对「其他设备已读」做跨端状态同步（`android-v7.37`），避免多个端重复弹未读提醒。

---

## 最值得 Clio 学的 5 点（按价值排）

1. **「Needs You」强置顶 + 提问/审批按钮化**（对应 **#22、#25**）：多会话/多助手并行时，把「等你审批 / 等你回答」置顶到列表最前、把结构化提问直接渲染成可点击选项卡，大幅降低手机端操作摩擦；代价是需统一提问卡与审批卡的数据模型。
2. **`alma-relay` 的 30 s `resume` + APNs/FCM 离线推送桥**（对应 **ADR-0006、#25**）：保留 `tsnet` 为主网，但把 MIT 协议的 `alma-relay` 作为「极简推送代理 + 极端网络备用中继」方案，解决手机切后台后任务停在远端节点、用户收不到完成/审批提醒的痛点；代价是需维护一只极简中继进程（可复用香港 VPS）。
3. **扫码即配对 + 单台设备移除 + 连接码全量轮换**（对应 **ADR-0004、ADR-0006 节点配对**）：扫码 `alma://connect?` 同时配好地址与密钥，支持相机失效时粘贴链接降级、逐台移除已配对手机、以及「被顶替（close 4000）不死循环重连」与「一键重生成吊销全部」，体验完整且安全闭环。
4. **插件 `manifest` 细粒度权限与声明式 `configuration` Schema**（对应 **#26、ADR-0009**）：直接把 `network:domain:<host>` 级权限声明和 JSON Schema 配置项设计进 Clio 第一期内部插件接口，既无缝对接 ADR-0005 档位审批，也免去每个插件手写设置页。
5. **认清技术栈差异并吃透它踩出的 MyGo 桌面坑**（对应 **ADR-0007、#24、#25**）：Alma 手机端用原生 Swift/Kotlin 而非 MyGo，Clio 不可误以为 MyGo iOS 已过商店验证，须靠 #7/#25 自己实测兜底；同时直接吸收它在 MyGo 桌面端踩出的多屏窗口适配、Win 双显卡选主 GPU、老 Metal 降级和 `goja` 渲染 Mermaid 等经验。
