# Clio v2 施工手册评估与修订执行计划

> 说明：v2 已改为独立仓库 clio-go，文中「把 v2 切到老仓库新分支」的几条不再适用。

## 目标与背景

针对工作区里的新增草案 [clio-v2-handbook.md](v2-handbook.md)（38.7 KB）及试验小样 [main.go](../main.go)，基于当前仓库 `batch-0.38`（`b1c8648`，含 432 个 Swift 文件 / 约 19.8 万行代码，云端 CI Run `48056865712` 已全绿）和本地缓存的 `mygo@v1.0.0-beta.9` 源码进行实证核查，给出：

1. 对原施工手册的客观评分与实证拆解（哪些写得好、哪些会真踩坑）。
2. 开工前必须先拍板的 4 个关键决策。
3. 获批后的「文档修订 + 分支隔离 + 第 0 步真机探路」落地计划。

---

## 一、手册总评：工程底子非常扎实，但有 4 个现实硬伤

### 做得非常好的地方（值得原样保留）

1. **先探路、不盲赌框架**：第 0 步明确要求用同一份 5,000 字 / 90 段样本过中文输入、选字、帧率和内存门槛，不行就换备选（如 Flutter），且已经写出了可运行的 [main.go](../main.go) 和 [main_test.go](../main_test.go) 并实测了 Windows 出包与 macOS 交叉编译。
2. **对旧版代码的锚点全真**：手册引用的 10 处旧版 Swift 源码行号（`Team.swift:517/1376/1465`、`Agent.swift:360`、`SQLiteEngine.swift:40`、`PermissionGate.swift:612`、`FileImportPipelineTests.swift:138`、`DocumentExtractor.swift:3`、`ArtifactIndex.swift:21`、`Snapshots.swift:103`）经逐行核对 **10/10 全部精准匹配** `b1c8648`。
3. **核心状态与文件一致性设计达到生产水准**：
   - 会话单活跃回合 + 请求 ID 幂等 + 状态与事件同事务 + 序号补齐/断档回退快照。
   - 节点独立保活（客户端退出后继续执行已授权动作、遇审批则暂停），从根本上解决手机后台被杀问题。
   - 文件使用「稳定文件 ID + 不可变内容版本（大小 + SHA-256）+ 候选稿/差异/写回分离 + 外部目录条件写回或退回另存」。
4. **`mygo v1.0.0-beta.9` 的底子确实贴合需求**：经直接查看本地源码，它为 MIT 协议（兼容 Clio 的 GPL-3.0），已内置：
   - 面向 LLM 流式回复的 `ui/markdown`（支持平滑淡入、跨段选字、表格、数学公式、自定义代码块钩子）；
   - 原生差异对比组件 `ui/editor.DiffView`（支持分屏/上下文模式与大文件后台 diff）；
   - 自带 SQLite 3.53.4（含 FTS5 / JSON / RTree，桌面端免 CGO）与 iOS/Android 的 VoiceOver/TalkBack 桥接。

### 4 个必须提前解决的现实硬伤（已查源码实证）

> [!WARNING]
> **硬伤 1：iOS / macOS 工具链与当前 Windows 开发环境不匹配，第 0 步会立刻卡住**
> - 查看 `mygo@v1.0.0-beta.9/cmd/mygo/ios.go`（第 45–48 行）：`if runtime.GOOS != "darwin" { return nil, errors.New("iOS apps build on a Mac with Xcode") }`。MyGo 编 iOS 必须用真 Mac + Xcode（CGO + `swiftc`），**无法直接复用**你现在 Windows 上给 Swift 版 Clio 搭好的 `clio-local.ps1` + WSL2 Darwin SDK 流水线。
> - 手册第 8 节把 `clio-local.ps1 device-shot` 混写进 v2 发布门禁里——该脚本只针对旧版 Swift Clio 生效，对仓库根目录的 MyGo 包无效。
> - 目前本机 Go `1.27.5` 只是临时解压在 `%TEMP%\clio-v2-mygo-beta9\go`（易被系统清理），Android SDK/NDK/JDK 尚未安装。如果手头没有常驻 Apple Silicon Mac，要求「第 0 步四端全跑通再进第 1 步」会导致开工即阻塞。

> [!WARNING]
> **硬伤 2：手册一句话带过、实操却能卡住数周的 4 个技术深水区**
> 1. **跨网穿透与节点互通没定方案（第 2 步最大空白）**：手册写了「私有网络和加密通道配对」「两台节点互通时手机断网也能接着复制」，但完全没写 4G/5G 手机如何连上家里路由器后面的电脑（Tailscale/`tsnet`？自建中继？还是只做局域网/用户自备公网域名？）。
> 2. **MyGo 手机文件选择器默认「拷贝到临时缓存」，不持久授权（直接冲突第 3 步契约）**：查看 `mygo` 源码 `HostImpl.kt:559-564` 与 `Host.swift:292-302`，Android 端 `Dialog.Open` 选完文件会直接复制到 app cache 目录，没有持久化 SAF URI 权限；iOS 端文件模式 `asCopy: true`，目录模式也没有生成可重启复用的 Security-Scoped Bookmark。要兑现手册里「下次按授权重开原文件」，必须用 MyGo Native Module 自己写 Swift + Kotlin 原生桥接。
> 3. **PDF 原生预览与书卷中文排版需要二次开发**：MyGo 原生 UI 是纯 GPU 自绘（非嵌套系统 `PDFView`），接 `Windows.Data.Pdf` / `PdfRenderer` / `PDFKit` 意味着三端各写一套原生模块将 PDF 页光栅化为位图/GPU 纹理（`native.Texture`），并自建分页缓存和文字层坐标映射；此外当前 [main.go](../main.go) 将 90 段长文整体塞入 `ui.ScrollView()`（未虚拟化），且 `ui/markdown` 未内置中文书卷模式的两字首行缩进与严格 CLREQ 禁则。
> 4. **无界面节点 `clio-node` 的 SQLite 分发问题**：`mygo/plugins/sqlite` 桌面端依赖外部预编译 Zig 动态库（开发时甚至联网下载）。面向 Linux/Windows/macOS 服务器的独立命令行 `clio-node` 应明确单文件静态/零外链策略（例如纯 Go SQLite 或随包内嵌库），避免线上节点启动失败。

> [!IMPORTANT]
> **硬伤 3：首版范围过大，很容易陷入「半年出不来日常可用版」的漫长重构**
> - 旧版 Clio 已有近 20 万行 Swift 代码；手册同时把 **5 平台客户端/节点 + 分布式跨节点网盘 + 7 类文档预览改写 + 无限画布 + 插件体系 + 旧版特色功能追平** 全压进一条主线。
> - 建议明确切出 **v2.0 Alpha（最小日常可用闭环）** 与 **v2.1+（完整协作与画布）**，避免在第 3–4 步长期看不到可日常使用的成品。

> [!CAUTION]
> **硬伤 4：仓库分支卫生与文档体积风险**
> - 目前未跟踪的 [docs/clio-v2-handbook.md](v2-handbook.md)（38.7 KB）和 [v2/](../) 直接躺在 `batch-0.38` 工作区里。`0.38` 云端 CI 已经全绿，随时准备发版，**不应把 v2 草案和试验代码混进 `0.38`**。
> - 我们此前刚通过盲法消融把仓库里 AI 基本不读的长篇 `.md` 从 411 KB 瘦身到 27.9 KB。v2 的这份手册定位应明确为**给人看的产品与阶段决策文档**，每一步给 AI 执行的硬约束应拆成可自动检查的 Go 测试 / lint / 导入边界规则，避免重新堆出无人翻阅的巨型文档。
> - 同时注意 `mygo v1.0.0-beta.9` 仍处于 beta 阶段（API 存在破坏性变动风险），需锁定版本并在每阶段用自动化测试兜底。

---

## 二、需要你拍板的 4 个问题

1. **发版与分支隔离**：要不要先把 `batch-0.38` 保持干净（`0.38` 云端 CI 已全绿，等你随时说「发」），把 `v2/` 和施工手册单独切到新分支 `v2/step0-probe`？
2. **手头有没有 Apple Silicon Mac**：如果有，第 0 步可以四端齐头并进；如果没有常驻 Mac，建议第 0 步改为 **Windows + Android + Linux 节点先落地**，macOS / iOS 通过 GitHub Actions 跑通编译验证、真机体验延后或分阶段验收，不要让缺 Mac 卡死整个开工。
3. **手机连家里电脑的网络方案（第 2 步核心选型）**：你更倾向哪种？
   - **方案 A（推荐）**：内置或配合 Tailscale / WireGuard 私有组网（NAT 穿透省心、手机在外面也能直连家里电脑和云服务器，且两台节点天然互通）；
   - **方案 B**：仅支持「公网域名/HTTPS 节点 + 局域网直连」，家里电脑不穿公网就先不直连；
   - **方案 C**：自建轻量加密中继服务。
4. **首版目标范围**：是否把手册切成两期？
   - **v2.0 Alpha（先能每天用起来）**：Go 共享底座 + 单远端节点 + 流式对话/审批 + 常用文件收发与预览（Markdown/纯文本/代码/图片/PDF），先在主力桌面端 + 手机端跑顺；
   - **v2.1+（再做重头戏）**：跨节点直传（节点→节点）、Office/CSV 往返改写、无限画布协作、插件系统、旧版特色功能（旅伴/桌宠/晨信/小组件）逐项迁回。

---

## 三、拟议实施计划（待你拍板并批准后执行）

```mermaid
flowchart LR
    P0["隔离分支 v2/step0-probe<br/>保护 batch-0.38 干净"] --> P1["修订施工手册<br/>补齐网络/权限/PDF/两期切分"]
    P1 --> P2["固化 Windows Go 工具链<br/>迁出 %TEMP% 到稳定目录"]
    P2 --> P3["补全第 0 步 5000 字样本<br/>文件卡/差异/定位/图卡/帧率指标"]
    P3 --> P4["按可用设备实测验收<br/>并固化 go test + 边界检查"]
```

### 1. 分支与工作区清理
- 保持 `batch-0.38` 零污染（不提交任何 v2 文件到 `0.38`）。
- 从 `b1c8648` 切出新分支 `v2/step0-probe`，将 [docs/clio-v2-handbook.md](v2-handbook.md) 与 [v2/](../) 纳入该分支管理。

### 2. 修订施工手册
#### [MODIFY] [clio-v2-handbook.md](v2-handbook.md)
- **第 1–2 节**：根据你是否有 Mac，明确第 0 步的平台推进顺序；把「v2.0 Alpha 最小闭环」与「v2.1 完整协作与画布」切清；注明 `mygo v1.0.0-beta.9` beta 风险兜底与锁定策略。
- **第 3 节**：明确 `clio-node` 无界面节点的 SQLite 零外链打包方式（不依赖运行期联网下载动态库）。
- **第 4 节**：落地你拍板的跨网连接方案（Tailscale / 中继 / 局域网+公网）与两节点无法直连时的降级路径。
- **第 5 节**：如实标注 MyGo 手机端 `Dialog.Open` 的「复制进缓存」现状，把 Android SAF 持久化凭据、iOS Security-Scoped Bookmark、三端 PDF 光栅化桥接单列为明确的 Native Module 工作包。
- **第 8 节**：把旧版 Swift 的 `clio-local.ps1` 门禁与 v2 Go/MyGo 门禁彻底分栏，避免误用；明确文档不作为 AI 巨型提示词，每步约束下沉到自动化测试和导入检查。

### 3. 第 0 步工具链与样本补齐（获批后立刻可落地）
#### [MODIFY] [main.go](../main.go) & [main_test.go](../main_test.go)
- 将临时目录 `%TEMP%\clio-v2-mygo-beta9\go` 中的便携 Go 1.27.5 固定到稳定路径（或系统安装，不在仓库内提交二进制）。
- 在现有阅读小样中按手册第 0 步要求补齐验证要素：
  - 文件卡（含主动作与次级菜单）+ 原文定位锚点跳转与返回；
  - 集成 MyGo 原生 `editor.DiffView` 差异摘要与展开；
  - 内嵌可交互图卡与画布平移/缩放 + 返回原阅读位置验证；
  - 帧耗时 / 内存对比打点与自动化 `ui.Tester` 回归测试。
- 如你希望本机同步验证 Android，补充安装 Android SDK / NDK / JDK 并跑通 `go tool mygo build -platform android`。

---

## 四、验证计划

### 自动化验证
- 在仓库根目录运行：
  - `go test -v ./...`
  - `go tool mygo vet`
  - `go tool mygo build -platform windows/amd64`
  - （若配置好 Android 工具链）`go tool mygo build -platform android`
- 在仓库根目录确认旧版 Clio 门禁零退化：
  - `python tools/lint.py`
  - `python -m unittest discover -s tools/tests -p "test_*.py" -v`

### 手动实机验收
- 在 Windows 直接运行构建出的 `Clio Reading Probe.exe`，手工验收：中文输入法组合、90 段长文滚动与跨段选字复制、文件卡/差异/画布往返后的阅读位置保持。
- 在你已就绪的手机/Mac 设备上按同一张验收表复测并记录帧率与内存结果，再决定是否正式锁定 MyGo 进入第 1 步。
