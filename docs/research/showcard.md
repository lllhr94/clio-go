# Showcard 规范与桌面伴侣（MyGo）调研

> 调研对象：`liliMozi/showcard`（基准提交 [`d8fe6f7`](https://github.com/liliMozi/showcard/tree/d8fe6f7fae14d39323637875670a080c272208e8)，2026-12-11）
> 对照基准：Clio ADRs（`0001`、`0002`、`0005`、`0007`、`0009`、`0010`、`0012`）与 MyGo `v1.0.0-beta.9` / `v1.0.0-beta.10`

**一句话结论**：Showcard 规范（CC BY 4.0）与 `desktop/` 代码（Apache-2.0）工程质量很高、与 Clio 的「暖纸感 + 多端卡片 + 严格审批」气质高度共鸣，但**第一期不适合把完整的自由 HTML/WebView 卡片作为 Clio「正文卡片」的主格式**，建议把完整 HTML Showcard 放到**第二期**（与脚本插件、无限画布同步开放）；**第一期推荐做法**是采用「**原生优先 + 借用契约**」：正文卡片直接借用 `desktop/` 中 `hana-folio-*` 的**结构化 JSON State 契约**并用 MyGo 原生组件绘制（自动遵循 ADR-0010 陶土排版与主题切换），同时在底座协议与安全层直接吸收 Showcard 的「`card.state`（≤64 KiB）+ `Envelope` 不抛错返回 + Pin=Fork 独立实体 + 5 条秘密扫描正则 + 声明纪元防提权」与无框浮窗 Chrome 写法。

---

## A. 规范本身

### 1. 卡片格式、Recipe 与 MCP Apps 的关系

- **卡片是什么格式**：**纯自包含静态网页（HTML/CSS/JS），不是结构化组件树或专用模板语言**。
  - 规范定义卡片是一个目录包（`index.html` 完整 HTML 文档 + 可选 `assets/` 目录），零资产时可退化为单文件 `*.card.html`，分享时打包为根平铺的 `.card.zip`（[`spec/1.0.md:11-22, 118-126, 954-1000`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/spec/1.0.md#L11-L22)）。
  - 卡片内仅允许两个静态 `<script type="application/json">` 声明块：`data-card-manifest`（能力声明、可选 `display.preferredWidthPx`、可选 `stateSchema` / `dataSchema`）与 `data-card-state`（初始/导出状态快照），**明确禁止占位符替换式模板语言**（[`spec/1.0.md:181-278, 521, 862-867`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/spec/1.0.md#L181-L278)）。
  - 常见交互提供 3 个静态声明糖（`data-invoke`、`data-persist`、`data-result`），可在零 JS 下工作（[`spec/1.0.md:487-500`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/spec/1.0.md#L487-L500)）。
- **「Recipe（配方）」是什么**：**兼容标准 Agent Skills 的「铸卡技能包」**。
  - 本质是一个合法的 Agent Skill（`.skill` / `.recipe` 等价双后缀），在 `SKILL.md` frontmatter 中声明 `profile: card-skill`；`assets/` 目录存放初始态模板卡片；普通不认识 Showcard 的 Skill 宿主可忽略该字段直接当普通 Skill 使用并产出合法卡片（[`spec/1.0.md:1196-1236`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/spec/1.0.md#L1196-L1236)、[`creator/SKILL.md:10-15`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/creator/SKILL.md#L10-L15)）。
  - 配方只用散文写「意图」（例如「需要读取天气」），由 Agent 在铸造（Mint）时刻翻译成当前宿主的具体 `toolBindings` 接线（[`spec/1.0.md:1245-1256`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/spec/1.0.md#L1245-L1256)）。
- **和 MCP Apps 标准是什么关系**：**规范层面正交、桌面参考宿主做了「MCP Apps 桥接封装」**。
  - `spec/1.0.md` 本身不依赖 MCP Apps，只要求宿主服务卡片并在页面头部注入 `window.card`（基于 `window.parent.postMessage` 的 `card:request` / `card:response`，[`spec/1.0.md:502-510`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/spec/1.0.md#L502-L510)）；正文仅在 §4.2 注记提到宿主可把 MCP 工具暴露为 `toolBindings` 目标（[`spec/1.0.md:738`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/spec/1.0.md#L738)）。
  - `desktop/` 的定位是「**跨 Agent MCP Apps 伴侣应用**」（[`README.zh.md:13`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/README.zh.md#L13)）：其 stdio MCP 服务的 `show_card` / `update_card` 工具返回 `_meta.ui.resourceUri: "ui://showcard/card-v2.html"`（MIME `text/html;profile=mcp-app`，[`desktop/internal/control/mcp/server.go:19-21, 623-632`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/internal/control/mcp/server.go#L19-L21)）；该内联壳层用 MCP Apps JSON-RPC 2.0 协议（`ui/initialize`、`ui/notifications/tool-result`、`tools/call`、`ui/message`、`ui/notifications/size-changed`）运行，并在内部把 `window.card.state` / `emit` 转接为对 MCP 工具（`card_state_set`、`card_hydrate`）与 `ui/message` 的调用（[`desktop/internal/core/shell/shell.go:468-575, 723-768`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/internal/core/shell/shell.go#L468-L575)）。

---

### 2. 状态存储与恢复、双向通信、多 Agent 协调

- **状态怎么存、怎么恢复**：
  - 首次加载由入口 HTML 内的 `<script type="application/json" data-card-state>` 播种；之后读写全走 `window.card.state.get(key?)` / `set(...)`（上限 **64 KiB** JSON，超限返回 `CARD_HOST_STATE_TOO_LARGE`，禁止静默截断，[`spec/1.0.md:255-278, 450-455`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/spec/1.0.md#L255-L278)）。
  - 宿主按**宿主分配的实体身份**（不写进包内）持久化状态，跨重渲染与重启存活（`desktop/` 存在 `cards.json`，带单调递增的 `stateRevision`）；单键写入 `state.set(key, value)` 按顶层键原子合并与串行化（[`spec/1.0.md:456-459`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/spec/1.0.md#L456-L459)、[`desktop/internal/core/card/store.go:53-59, 300-348`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/internal/core/card/store.go#L300-L348)）。
  - **钉住（Pin）语义是 Fork**：把当前状态拓印成新实体，新旧各自独立、不互相回写（[`spec/1.0.md:607-614`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/spec/1.0.md#L607-L614)）。分享导出时把当刻状态回烧进 `data-card-state`；L0 裸浏览器降级到 `localStorage`（键由 `location.pathname` 派生，[`spec/1.0.md:460-464, 1007`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/spec/1.0.md#L460-L464)）。
- **卡片和 Agent 之间怎么双向通信**：
  - **卡内全局 API 五件套**（全返回永不 reject 的 `Promise<Envelope>`，统一 `{ ok, result }` / `{ ok: false, code, error, result }`）：`card.state.get/set`、`card.invoke(bindingId, input?)`、`card.emit(name, payload?, to?)`、`card.request(cap, payload?)`、`card.capabilities()`（[`spec/1.0.md:368-446`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/spec/1.0.md#L368-L446)）。
  - **传输格式**：规范层通过 `postMessage`（`type: "card:request"` / `"card:response"` + `requestId` 配对）；`desktop/` 的嵌入式 iframe 桥接则通过 `postMessage`（`__showcardFrame` / `__showcardHost`）+ 守护进程 SSE `/api/cards/{id}/events`（推送 `state` 与 `ui_action` 事件，[`desktop/web/src/core/api.ts:267-292, 341-438`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/web/src/core/api.ts#L267-L292)、[`desktop/internal/core/server/server.go:536-575`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/internal/core/server/server.go#L536-L575)）。
  - **边界**：规范明确**禁止 `card.ask` 类「卡片直呼 LLM」接口**；`card.emit` 只是带受理回执的发出即忘单向事件上报（≤ 8192 bytes，[`spec/1.0.md:390-416, 514-518`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/spec/1.0.md#L390-L416)）。Agent 向卡片传数据/改 UI 走宿主侧「读卡、铸造、热更新（保留身份与状态）」或可选扩展 `card.data.onChange`（[`spec/1.0.md:571-576, 848-889`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/spec/1.0.md#L848-L889)）。
- **多个 Agent 同时操作怎么协调**：
  - **可见性隔离**：对话里即时铸造的临时卡默认私有于来源 `sourceClient`（`SHOWCARD_HOST_ID`），其他 Agent 请求会返回 `403 CARD_PRIVATE_TO_SOURCE_APP`；只有用户显式 Fork/放到共享「无限黑板」后，其他 Agent 才可通过 `list_board_cards` 看到并协作（[`spec/1.0.md:934-940`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/spec/1.0.md#L934-L940)、[`desktop/internal/core/server/server.go:894-913`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/internal/core/server/server.go#L894-L913)）。
  - **状态并发**：`card.state.set(key, value)` 按顶层键原子串行化合并，避免不同主体写不同键互相覆盖（[`spec/1.0.md:457-459`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/spec/1.0.md#L457-L459)）。
  - **合成 UI 交互与归属反馈**：多个 Agent 可通过 `card_action`（`describe_elements`、`click_element`、`click_sequence` 支持 `startAtUnixMs` 多 Agent 定时合奏、`type_text`、`drag_element`）驱动活卡片。`ActionHub` 向所有 SSE 订阅者与内联轮询者广播动作，`requestId` **先到达者解决**；在卡片内通过 `UIActionEngineJS` 为每个 `agentName` 分配专属颜色的触点涟漪与浮动署名徽标（[`spec/1.0.md:941-946`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/spec/1.0.md#L941-L946)、[`desktop/internal/core/server/action_hub.go:27-39, 284-305`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/internal/core/server/action_hub.go#L27-L39)、[`desktop/internal/core/shell/ui_action.go:239-312`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/internal/core/shell/ui_action.go#L239-L312)）。

---

### 3. 安全模型：沙箱、联网、宿主能力与权限声明

- **沙箱隔离**：
  - 规范要求在隔离源运行（`iframe sandbox` 只给 `allow-scripts`、opaque origin，禁止 `allow-same-origin`、顶层导航、弹窗、表单出站、文件系统与凭据访问），每个实例分配独立作用域凭证路径 `/cards/{cardId}/t/{ticket}/index.html`（[`spec/1.0.md:135-139, 1063-1075`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/spec/1.0.md#L1063-L1075)）。
  - `desktop/` 实测：内嵌 `<iframe>` 设置 `sandbox="allow-scripts allow-forms"`（缩略图仅 `allow-scripts`），服务端响应头下发 `Content-Security-Policy: default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:`（[`desktop/web/src/board/main.ts:1571, 2103`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/web/src/board/main.ts#L1571)、[`desktop/internal/core/server/server.go:819-826`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/internal/core/server/server.go#L819-L826)）。
- **能不能联网**：规范支持两条路径，均是「**默认拒绝、显式放行**」：
  1. **直连网络（§3.5 / §7.2）**：卡片写 `fetch` / `<img>` 等，首次被实例 CSP 拦下后宿主弹窗征询，同意后把该主机加入该卡实例的 CSP 允许列表，**下次加载生效，宿主不代理字节**。无宿主环境（L0）靠卡片自带 `<meta>` CSP 阻断外联（[`spec/1.0.md:666-695, 1085-1097, 1162-1192`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/spec/1.0.md#L666-L695)）。注：`desktop/` 目前的 CSP 写死禁止外网（尚未实现 §3.5 运行时放行 UI）。
  2. **宿主代理读取（§4.2 `fetch.request`）**：由宿主网关代发请求（解决 CORS/体积限制/审计），强制仅 HTTPS、封锁内网与回环地址、剥离敏感请求头（[`spec/1.0.md:745-764`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/spec/1.0.md#L745-L764)）。
- **能调用宿主哪些能力 & 权限怎么声明**：
  - **结构化能力声明**：静态写在 `data-card-manifest` 的 `toolBindings` 中，铸卡时把工具名与参数形状（如域名白名单 `hosts`、固定命令或填空槽位）钉死，**运行时输入不能改变调用形状**（[`spec/1.0.md:179-197, 700-744`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/spec/1.0.md#L700-L744)）。
  - **四类授权与防提权**：授权记忆按 `(授权种类, 主体)`（网络访问/程序执行/工具调用/文件范围）绑定到卡片实体，支持「只这一次 / 本次会话内 / 始终」三档及独立撤销；同时拥有文件读取与外送能力时需给出组合警告；热更新改变 `toolBindings` 规范化摘要时使**声明纪元（epoch）**递增并作废整卡旧授权，导入新卡信任归零（[`spec/1.0.md:787-840, 905-930, 1150-1155`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/spec/1.0.md#L787-L840)）。
  - **硬性条款**：凭据永不入卡；校验必含 5 条秘密扫描正则（AWS AKIA、OpenAI `sk-`、GitHub `ghp_`、PEM 私钥、`Bearer` token）且日志禁止回显命中内容（[`spec/1.0.md:1099-1114`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/spec/1.0.md#L1099-L1114)、[`desktop/internal/core/card/store.go:31-50`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/internal/core/card/store.go#L31-L50)）。

---

### 4. 许可证核查与 Clio 合规结论

| 文件 / 范围 | 许可证 | 依据 | Clio 能否改编 |
|---|---|---|---|
| `LICENSE-SPEC`（`spec/` 规范文本） | **CC BY 4.0** | [`LICENSE-SPEC`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/LICENSE-SPEC)、[`README.zh.md:126`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/README.zh.md#L126) | 可参考/改编，需署名并标明改动（注意：Clio 自身代码库若引用规范文档，按 CC BY 4.0 署名） |
| `LICENSE-CODE`（含 `desktop/`、`reference/`、`conformance/`、`packages/showcard/LICENSE`） | **Apache-2.0** | [`LICENSE-CODE:1-100`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/LICENSE-CODE#L1-L100)、[`packages/showcard/LICENSE:1-25`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/packages/showcard/LICENSE#L1-L25) | **可以改编**，需保留原版权与许可声明、标明修改文件，并在 README 致谢（兼容 Clio GPL-3.0） |
| `docs/examples/LICENSE-RECIPES` | **Apache-2.0** | [`docs/examples/LICENSE-RECIPES:1-100`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/docs/examples/LICENSE-RECIPES#L1-L100) | **可以改编**，同 Apache-2.0 要求 |
| `docs/examples/LICENSE-RUNTIME` | **Apache-2.0** | [`docs/examples/LICENSE-RUNTIME:1-100`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/docs/examples/LICENSE-RUNTIME#L1-L100) | **可以改编**，同 Apache-2.0 要求 |
| `docs/examples/` 第三方素材 | 混合（**CC BY-SA 3.0** 便笺插画、**MIT** 天气图标、**SIL OFL 1.1** Young Serif 字体） | [`docs/credits.html:4-5`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/docs/credits.html#L4-L5)、[`docs/examples/note/ARTWORK.md:1-10`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/docs/examples/note/ARTWORK.md#L1-L10)、[`LICENSE-Young-Serif.txt:1-26`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/tools/win-installer/assets/LICENSE-Young-Serif.txt#L1-L26) | Clio 有自己的陶土设计语言（ADR-0010），无需也不建议搬运这些示例图片与字体；若用 Meteocons（MIT）需留声明，CC BY-SA 3.0 插画不建议混入仓库 |

注：`desktop/internal/core/hosts/dsh_plugin.go` 是为 DeepSeek Harness 生成客户端配置与插件胶水 JS 的代码，属于 Showcard 仓库自写代码（Apache-2.0），不含 AGPL 代码。

---

## B. 桌面 App 用 MyGo 的写法

### 5. 窗口、无框浮窗、托盘、网页视图、安装包做法与 beta.10 新特性

| 维度 | Showcard Desktop 写法 | 依据 |
|---|---|---|
| **主窗口 / 商店窗** | 全网页 `mygo.NewWindow(WindowOptions{ URL: ..., TitleBarStyle: mygo.TitleBarHidden, HideWindowButtons: runtime.GOOS == "windows", TrafficLightPosition: &mygo.Point{X:16, Y:14}, StateKey: ... })`，并装上下文菜单守卫仅放行可编辑区原生菜单 | [`desktop/internal/app/app.go:312-326`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/internal/app/app.go#L312-L326)、[`store_window.go:39-53`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/internal/app/store_window.go#L39-L53)、[`window_guard.go:23-32`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/internal/app/window_guard.go#L23-L32) |
| **无框独立卡片窗** | `TitleBarHidden` + `HideWindowButtons: true`（隐藏 macOS 红绿灯与 Windows 按钮）+ `AlwaysOnTop` + `StateKey: "card-"+c.ID`，内部用自绘 HTML 标题栏调 `/api/windows/{id}/{action}` 驱动 `Close`/`Minimize`/`ToggleFullScreen`/`SetAlwaysOnTop`/`CapturePage` | [`desktop/internal/app/card_window.go:154-172, 206-291`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/internal/app/card_window.go#L154-L172) |
| **系统托盘 & 原生浮窗** | **刻意不用 WebView 做托盘菜单**，而是 `mygo.NewTray`（纯 Go 代码画 32×32 PNG 模板图标）+ `mygo.NewFlyout` 挂载 `ui.View` 原生 GPU 绘制浮窗（自绘 squircle 阴影卡片，`trayFlyout` 用 `PreventDefault` + 异步 `after` 规避 `windowShouldClose` 重入；Windows 用 `PlacementTopStart`，macOS 用 `PlacementBottomStart` 并按显示器工作区手算对齐图标左缘）；全窗关闭时不退出，切 `ActivationPolicyAccessory` 后台常驻 | [`desktop/internal/app/app.go:184-260`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/internal/app/app.go#L184-L260)、[`tray_native.go:140-267`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/internal/app/tray_native.go#L140-L267)、[`tray_native_windows.go:10-25`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/internal/app/tray_native_windows.go#L10-L25)、[`tray_native_other.go:23-61`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/internal/app/tray_native_other.go#L23-L61)、[`tray_flyout.go:28-105`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/internal/app/tray_flyout.go#L28-L105) |
| **网页视图（`ui.WebView` / `Window.NewWebView`）** | **实际完全没有使用 `Window.NewWebView` 或 `ui.WebView`**。它采用「整窗 WebView（`mygo.NewWindow`）+ HTML `<iframe sandbox="allow-scripts allow-forms">`」来渲染卡片；为兼容音频自动播放限制，额外用 `Hidden: true` 的 `mygo.NewWindow` 创建隐藏 `WKWebView` 作为音频伴侣 | [`desktop/internal/app/card_window.go:53-99`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/internal/app/card_window.go#L53-L99)、[`desktop/web/src/board/main.ts:1569-1578`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/web/src/board/main.ts#L1569-L1578) |
| **Windows 安装包** | 纯 Go 自研零管理员单文件自解压安装器（无 NSIS/WiX）：`winres` 生成 PE `.syso` 资源 → `CGO_ENABLED=0` 交叉编译 `Showcard.exe`、`setup.exe`（MyGo `Frameless: true` + `Transparent: true` + `mygo.BindAs("Installer", svc)` 图形向导）、`sfx.exe`（仅把 `setup.exe` 解到临时目录启动，避免锁住主程序）→ `pack` 用 zstd solid 压缩拼装为 `Setup-x64.exe`；`shortcut_windows.go` 用 COM `IShellLinkW` 建开始菜单/桌面快捷方式并写 HKCU 注册表支持自启与卸载 | [`desktop/tools/win-installer/build.sh:61-114`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/tools/win-installer/build.sh#L61-L114)、[`cmd/setup/main_windows.go:87-121`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/tools/win-installer/cmd/setup/main_windows.go#L87-L121)、[`cmd/sfx/main_windows.go:80-119`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/tools/win-installer/cmd/sfx/main_windows.go#L80-L119)、[`shortcut_windows.go:63-198`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/tools/win-installer/cmd/setup/shortcut_windows.go#L63-L198) |

- **从 MyGo `v1.0.0-beta.9` 到 `v1.0.0-beta.10` 用到了哪些新东西**（经对 `mygo@v1.0.0-beta.9` 与 `v1.0.0-beta.10` 源码逐文件 diff 及 `gh release view v1.0.0-beta.10 -R egoist/mygo` 核实）：
  1. `beta.10` **未新增任何公开 Go API**（根包仅 `Version` 与 `flyout.go` 的内部 `escape() bool` 等改动），主要是一个**稳定性与性能修复版**。
  2. 对 `showcard/desktop` 真正有用的 `beta.10` 修复项是：
     - **Windows 启动不再白屏闪一下**（`internal/windows/window.go:1397-1411` 用 `showDrawn()` 替换原 `uncloak() + fillUnder()`，Release 说明 #3232/#3234）。
     - **Windows 10 `TitleBarHidden` 窗口去白线**（`internal/windows/window.go:1137` 将 `frameBorder()` 条件从 `!w.frameless` 放宽为 `!w.captionless()`，修复激活时左/右/底边白线，Release 说明 #3197/#3206）。
     - **Windows 精确触控板经 DirectManipulation 平滑滚动**（新增 `internal/windows/dmanip.go`，Release 说明 #2511/#3201/#3209）。
     - **`ui.Theme.Radius` 对内置控件生效 + D3D11 blur 缓存加速**（`ui/theme.go:74-79`、`internal/gpu/d3d11/d3d11.go`，Release 说明 #3185/#3215）。

---

### 6. 值得 Clio 借鉴的结构与坑

- **值得借鉴的结构**：
  1. **纯标准库控制面先分流**：`main.go` 在触碰 `mygo` 前先处理 `mcp` / `ctl` 子命令（[`desktop/main.go:15-18`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/main.go#L15-L18)），保证 CLI/子进程不拉起 GUI 与 Dock 图标。
  2. **托盘浮窗用纯原生 `ui.View` 规避 WebView 冷启动**：[`desktop/internal/app/app.go:203`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/internal/app/app.go#L203) 注释直言「zero NSMenu, zero WebView cold start」。
  3. **多进程防脑裂自愈**：GUI 启动发现已有 headless daemon 时，先 `/api/shutdown` 让其落盘退出再接管数据（[`desktop/internal/app/app.go:47-82`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/internal/app/app.go#L47-L82)）。
  4. **单页内联折叠阈值**：对话内联卡片在高度超过 `900px` 时自动折叠并叠渐变遮罩 + 底部圆钮（[`desktop/internal/core/shell/shell.go:444, 504-512`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/internal/core/shell/shell.go#L444)）。
- **必须避开的坑**：
  1. **`desktop/` 走「整窗 WebView + 多个 `<iframe>`」而非原生界面 + `ui.WebView`**：收藏页里每个小卡片都放 `<iframe loading="lazy">`（[`board/main.ts:2101-2107, 2492-2498`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/web/src/board/main.ts#L2101-L2107)），这在桌面端可行，但 Clio 的主界面是 MyGo 原生 UI（ADR-0010），不能照搬整窗 WebView。
  2. **`GOGC=50` 压内存**：`desktop/main.go:24` 主动把 `GOGC` 设为 50 以压低 Go 驻留内存，桌面伴侣常驻可行，但在 iOS 端需实测权衡 CPU/内存。
  3. **无框窗口关掉后需显式清理 + 重入保护**：`trayFlyout` 用 `folding` 状态锁 + `after(0, ...)` 延迟二次 `Close()`，避免 MyGo 同步重入崩溃（[`tray_flyout.go:28-105`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/internal/app/tray_flyout.go#L28-L105)）。

---

## C. Clio 手机端让卡片「活着、能互动」的可行性核实

### 7. 只让屏幕上的卡片活着（最多 2 个活网页视图 + 截图回收 + 复用）

- **MyGo `ui.WebView` 能不能截图（含 iOS `WKWebView.takeSnapshot`）**：**能**。
  - Go 公开接口：`(*mygo.WebView).CapturePage() ([]byte, error)` 已提供（[`mygo/webview.go:151`](https://github.com/egoist/mygo/blob/v1.0.0-beta.9/webview.go#L151)），返回 PNG 字节流，可直接交给 `ui.DecodeImage(pngBytes)` + `ui.Image(...)` 在原生列表中绘制静态快照（[`mygo/ui/bitmap.go:87`](https://github.com/egoist/mygo/blob/v1.0.0-beta.9/ui/bitmap.go#L87)、[`mygo/ui/image.go:343`](https://github.com/egoist/mygo/blob/v1.0.0-beta.9/ui/image.go#L343)）。
  - iOS 宿主已接线：`internal/mobile/window.go:429` 经 `wire.CapturePage` 调用 Swift 端 `Host.swift:246-258`，底层就是 `w.webView.takeSnapshot(with: nil)` 转 `pngData()`。
  - **关键限制**：① 不能用 `Window.CapturePage()`，它在 `ui.WebView` 位置只是一块透明挖洞（[`mygo/docs-zh/ui/web-view.md:200`](https://github.com/egoist/mygo/blob/v1.0.0-beta.9/docs-zh/ui/web-view.md#L200)）；② `SurfaceWindow.swift:260` 会在 `ui.WebView` 滑出视口后立刻把它的容器 `clip.isHidden = true`。**必须在回收/隐藏之前（仍可见且有非零尺寸时）抢先截完图**；`isHidden = true` 之后 `takeSnapshot` 能否稳定返回画面，**未确认（未真机实测）**。
- **创建一个网页视图大概多慢、能不能复用**：
  - **耗时**：仓库与 MyGo 源码中**没有 iOS 创建耗时基准数据（未确认具体毫秒数）**。代码层可见的开销包括：`Window.NewWebView` 在 iOS 需经 Go/Swift wire 同步创建 `WKWebViewConfiguration`、`WKWebView`、注入 `WKUserScript` 和 `WKScriptMessageHandler` 并拉起 WebContent 进程（[`WebWindow.swift:16-46`](https://github.com/egoist/mygo/blob/v1.0.0-beta.9/internal/mobile/ios/Sources/MyGoHost/WebWindow.swift#L16-L46)、[`internal/mobile/window.go:105-140`](https://github.com/egoist/mygo/blob/v1.0.0-beta.9/internal/mobile/window.go#L105-L140)）。
  - **能否复用**：**可以做长度为 2 的 `*mygo.WebView` 池复用**。`ui.WebView(v)` 在元素隐藏或移除时不销毁页面，只有在调用 `v.Destroy()` 时才关闭（[`mygo/ui/webview.go:27-30`](https://github.com/egoist/mygo/blob/v1.0.0-beta.9/ui/webview.go#L27-L30)）。复用同一个 `v` 时可调用 `v.Page().LoadURL(...)` 或 `LoadHTML(...)` 切卡；但为防旧卡 JS 全局变量或 DOM 残留串卡，切卡时应使用带独立作用域前缀/baseURL 的新文档加载（参考 `spec/1.0.md` §1.1）。

---

### 8. 状态存下来：规范能否支持「回收后按状态重建」

- **结论**：**能支持，这是 Showcard 规范原本就设计好的路径**，但有两条前提。
  - **支持点**：状态是宿主按卡片实体保存的 JSON（≤ 64 KiB），卡片挂载时注入层用宿主最新状态播种 `card.state`（[`spec/1.0.md:271-276, 450-459`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/spec/1.0.md#L450-L459)）。回收 `WKWebView` 后，只要再把最新 `state` 烧进 `data-card-state` 并重新加载，就能完整重建界面状态。
  - **前提与边界**：① 规范明确**无后台生命周期**（§2.9、§7.7），滑出回收后 JS 定时器（如番茄钟倒计时）、未写入 `card.state` 的临时 DOM 状态（页面内滚动位置、未落盘的画布输入）不会继续运行或保留，需要配方本身把关键状态（如截止时间戳而非剩余秒数）实时写回 `card.state`；② 按 §3.2「历史诚实」原则，重建后的卡不应在无用户新手势时自动触发工具绑定。

---

### 9. 常见卡片用原生界面画

- **规范正文（`spec/1.0.md`）**：**没有**结构化 UI 卡片类型，卡片只能是 HTML；`stateSchema` 只是校验状态 JSON 的辅助声明（§1.4、§2.9）。
- **`desktop/` 配方层（可直接借用）**：**有**。[`desktop/internal/core/recipe/catalog.go:37-354`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/internal/core/recipe/catalog.go#L37-L354) 中有 8 套 `castMode: "state"` 的官方 Hana 配方，Agent 只需传 JSON `state` 不传 HTML：
  - 阅读/展示类：`hana-folio-overview`（正文/列表/表格/来源/结论）、`hana-folio-comparison`（多维对比表）、`hana-folio-timeline`（阶段时间线）、`hana-folio-slides`（含 `metrics`、`chart` 7 种图表、`table`、`timeline` 等 12 种页型）。
  - 交互类：`hana-magic-todo`、`hana-magic-note`、`hana-magic-pomodoro`、`hana-magic-piano`。
- **对 Clio 的可行性**：Clio 完全可以把高频的阅读/展示类与简单交互类（对比表、概览、时间线、指标/图表、待办、文件预览）定义为**基于结构化 JSON 的原生卡片**，用 MyGo 组件直接渲染——既免去 `WKWebView` 内存与截图回收成本，又自动跟随 Clio 陶土/主题包字体排版（ADR-0010）。

---

### 10. 点一下让卡片接管手势（嵌入 `ui.ScrollView` 列表）

- **MyGo 在 iOS 怎么分配手势**：
  - **重要踩坑点：`ScrollToContainer` 在 iOS 端未实现**。`WebViewOptions.ScrollToContainer` 仅在 macOS（`internal/darwin/webview.go:514`）、Windows（`internal/windows/webview_embed.go:473`）和 Linux（`internal/linux/webview.go:99`）将滚轮转交外层 `ui.ScrollView`；iOS 端 [`WebWindow.swift`](https://github.com/egoist/mygo/blob/v1.0.0-beta.9/internal/mobile/ios/Sources/MyGoHost/WebWindow.swift)、[`SurfaceWindow.swift`](https://github.com/egoist/mygo/blob/v1.0.0-beta.9/internal/mobile/ios/Sources/MyGoHost/SurfaceWindow.swift) 和 `internal/mobile/` **均未读取 `ScrollToContainer`**。在 iOS 上直接把手指放在裸露的 `ui.WebView` 上，触摸会直接落入 `WKWebView`。
  - **iOS 实际的事件路由机制（`Covers` 挖洞遮罩）**：`ui/webview.go` 每帧计算绘制在 `ui.WebView` 之上且 `takesPointer(id)` 为真的原生节点矩形列表 `Covers`（包含带 `OnClick` / 悬停 / 焦点 / `onScroll` 的元素以及上层浮层，[`mygo/ui/webview.go:431-466`](https://github.com/egoist/mygo/blob/v1.0.0-beta.9/ui/webview.go#L431-L466)、[`mygo/ui/platform.go:65-75`](https://github.com/egoist/mygo/blob/v1.0.0-beta.9/ui/platform.go#L65-L75)）。在 iOS 端 `SurfaceWindow.hitTest` 仅在 `!clip.isHidden && box.contains(p) && !covers.contains { $0.contains(p) }` 时把触摸交还 `WKWebView`；**只要坐标落进 `Covers`，`hitTest` 就返回 `self`（`SurfaceWindow`）**，触摸直接进入 Go 的 `ui/touch.go` 识别和外层 `ui.ScrollView` 滚动（[`SurfaceWindow.swift:267-277`](https://github.com/egoist/mygo/blob/v1.0.0-beta.9/internal/mobile/ios/Sources/MyGoHost/SurfaceWindow.swift#L267-L277)）。
- **结论：「先由列表接管、点一下后交给网页」在现有 MyGo 上可行**。
  - 具体写法：把 `ui.WebView(v)` 放在占位框里，未激活时在其上方覆盖一个子元素（如带 `.OnClick(...)` 的透明 `ui.Box` 遮罩）。因为该遮罩带有 `flagClickable`，`takesPointer` 为真，自动进入 `Covers`——此时手指在卡片上滑动会丝滑滚动外层会话列表；用户轻点卡片触发 `OnClick` 后，切换信号隐藏该遮罩（并可调用 `v.Focus()`），下一帧 `Covers` 变空，所有手势随即交由 `WKWebView` 接管（滑出视口或点卡片外退出互动态时再恢复遮罩）。

---

### 11. 卡片与节点上助手的交互链路 & 接入 ADR-0005 审批

- **客户端—节点结构下的通信走法**：
  - 按 ADR-0001，助手跑在远端节点或本机内置节点上，客户端只负责呈现会话与界面；不能照搬 `showcard/desktop` 的本地 `localhost` HTTP/SSE 环回模型。
  - **推荐链路（节点为权威源、客户端为呈现代理）**：
    1. **铸卡与下行**：节点上的助手/工具生成卡片（或结构化 JSON 载荷 + `recipeId`）与初始状态，通过客户端—节点加密信道（Tailscale/Headscale 之上，ADR-0006）下发给客户端缓存并在沙箱内渲染。
    2. **用户操作上行**：卡片内触发 `card.state.set`、`card.emit` 或 `card.invoke`，由客户端的原生宿主桥接拦截并转发给所属节点；节点原子合并状态（`stateRevision++`）或执行工具后，将最新状态广播回所有连着该节点的客户端。
    3. **助手回推结果**：**优先走「节点写状态 / 热更新 → 客户端 `state.onChange` 重绘」**，不要把 `showcard/desktop` 那套依赖活 DOM 的 `ActionHub` 合成点击（`describe_elements` / `click_element`）当成主要路径——手机端离屏卡片已被截图回收、没有活 DOM，强依赖活 DOM 会经常撞上 `UI_ACTION_NO_SURFACE`。
- **会改动东西的操作怎么接 ADR-0005 的审批**：
  - Showcard 的 `toolBindings` 静态形状钉死（§4.2）、声明摘要/纪元防静默提权（§5.8）可无缝作为 ADR-0005 的前置校验，但**裁决权与记忆位置必须按 ADR-0005 改写**：
    1. **双层裁剪（助手专精 ∧ 节点上限）**：`manifest.toolBindings` 只代表卡片「想调什么」，执行前必须发回**实际执行节点**，由节点按 `minStrict(助手专精档位, 节点工具上限)` 结算为「不许 / 每次问 / 放行」，客户端无权放行。
    2. **审批进「待确认」列表且永不超时**：Showcard §3.2 允许「只这一次 / 本次会话 / 始终」记在卡片实体上；接入 Clio 时应统一归入 ADR-0005——「每次问」的操作挂起为待确认事项，汇总进客户端「待确认」列表（标明助手、节点与完整钉死参数），任意连着该节点的客户端先批算数，不设超时自动拒绝/批准。
    3. **执行前双重核对**：用户点击批准后、节点真正动手前，同时核对 **ADR-0005（操作对象与档位是否调严）** 与 **Showcard §5.8（卡片 `toolBindings` 声明纪元是否变化）**，任一改变即打回重新请求审批。

---

## D. 建议

### 12. 适不适合当 Clio「正文卡片」格式？放第一期还是第二期？

- **总建议**：**不适合在第一期把完整 Showcard（自由 HTML + WebView 沙箱）作为 Clio「正文卡片」的主格式；完整 Showcard 建议放到第二期（与 ADR-0009 脚本插件、ADR-0002/0012 无限画布一起落地）。**
- **为什么第一期不做完整 HTML Showcard**：
  1. **排期与稳定性**：第一期核心目标是「少而精、替换老版」（ADR-0002）。完整接入 Showcard 意味着同时在 iPhone + Windows 维护 `WKWebView`/`WebView2` 复用池、离屏截图回收、多端手势遮罩切换、按实例 CSP 征询、跨节点资源传输与代理网关，工程复杂度极高。
  2. **体验一致性（ADR-0010）**：Clio 第一期强调「默认陶土主题统一（回答衬线、界面无衬线）、中西文间距、主题包全量截图回归」。第三方自由 HTML 卡片即使注入 CSS 变量，仍难以阻止版式撕裂、字体回退错乱与桌面/手机观感割裂。
  3. **第一期已有更稳的替代方案**：ADR-0009 的「正文卡片」插槽与 ADR-0012 的「对话内文件卡/图表卡取出成独立窗口」，用**有限几类原生 MyGo 卡片**即可完全满足第一期需求，零 WebView 开销。
- **哪些部分可以现在（第一期）直接借用**：
  1. **状态与信封模型**：直接把 `card.state`（≤64 KiB JSON、顶层键原子合并、`stateRevision`）与永不抛异常的 `Envelope`（`{ ok, code, error, result }`）借用到 Clio 内置正文卡片与节点通信协议中。
  2. **`hana-folio-*` 结构化卡片 Schema**：把 [`desktop/internal/core/recipe/catalog.go`](https://github.com/liliMozi/showcard/blob/d8fe6f7fae14d39323637875670a080c272208e8/desktop/internal/core/recipe/catalog.go#L37-L268) 中的对比表、概览、时间线、指标/图表 Schema 借用为第一期原生卡片的 JSON 数据契约，用 MyGo 组件直接画；第二期开放 HTML Showcard 时同一份数据可无缝升迁。
  3. **安全与生命周期纪律**：5 条秘密模式正则扫描、`Pin = Fork` 独立实体（与原对话卡解耦）、静态 `toolBindings` 接线 + 声明纪元防热更新提权（与 ADR-0005 结合）。
  4. **桌面 UI 细节（参考但不抄代码或注意 Apache-2.0 致谢）**：无框独立窗写法（`TitleBarHidden` + `HideWindowButtons`）、对话卡片 `900px` 超长折叠渐隐遮罩、纯原生 `ui.View` 托盘浮窗，以及纯 Go Windows 单文件安装器方案。
