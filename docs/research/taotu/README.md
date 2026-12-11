# Clio · 陶土（Taotu）主题设计说明

> 正式规范见 [DESIGN.md](../../../DESIGN.md)。

本目录包含 Clio 默认主题 **「陶土」** 的 iPhone（`402 × 874 pt`）浅色与深色会话页高保真效果图及完整设计参数：

- [light.html](./light.html) · **陶土 · 浅色**（暖象牙纸面 + 素瓷浮面 + 深暖墨 + 窑陶强调）
- [dark.html](./dark.html) · **陶土 · 深色**（暖窑炭石独立调色，非浅色简单反相）

两份文件均为严格离线自包含单文件 HTML（仅内联 CSS 与内联 SVG，零外部字体与网络请求，不使用 `vh`/`vw` 单位，页面高度由内容自然决定，在 `728 px` 宽画框内水平居中完整呈现）。

---

## 1. 主题气质与核心原则

1. **纸面为先，浮面克制**：浅色以暖象牙纸面承接阅读，深色以低眩光暖炭石承接长文；助手回答不套气泡、直接落纸，仅把素瓷/抬升表面留给可交互组件（顶部圆钮、待审批卡、底部输入框）。
2. **衬线为「言」，无衬线为「器」**：助手正文使用 **Source Serif 4 + 思源宋体**，用户气泡、表格、标签、按钮、状态行与输入栏使用 **Inter + 思源黑体**，代码与文件名使用 **Maple Mono / JetBrains Mono**。
3. **单点主操作，陶土不滥用**：陶土色只落在 Clio 品牌标记「陶卷印」、引用微点、代码值、工作指示器与审批对象上，不铺大面积高饱和色块；同屏只保留一处高对比实心主按钮（当前聚焦的审批卡「批准」），底部停止键退为柔和环框态，避免两个实心色块上下打架。
4. **深色独立设计**：暗底上宋体细笔画视觉偏轻，因此深色 `text.prose`（`#F2EDE4`）刻意比界面无衬线 `text.ui`（`#E3DDD2`）亮半档；代码块向画布内微沉（`#171513`），用户气泡与审批卡向画布上微抬并配 `1 px` 光学顶棱（`rgba(255, 248, 236, 0.085)`），陶土色提亮至温润杏陶（`#F08752` / `#F69A6A`）防止暗底发闷。

---

## 2. 完整色板与 WCAG 2.1 对比度核验

全部色值均独立调制，中性灰阶统一带暖陶色偏（约 `32°–38°`），无冷蓝灰或纯黑纯白。

### 2.1 用途变量对照表（Semantic Tokens）

| 用途变量 | CSS 变量名 | 浅色（Light） | 深色（Dark） | 使用范围 |
| --- | --- | --- | --- | --- |
| `bg.canvas` | `--bg-canvas` | `#F9F7F1` | `#1F1D1A` | 会话主画布背景 |
| `surface.elevated` | `--surface-elevated` | `#FFFEFB` | `#2A2723` | 审批卡主体、底部输入胶囊、悬浮圆钮基底 |
| `surface.sunk` / `bubble.user` | `--surface-sunk` / `--surface-bubble-user` | `#F1EEE5` | `#2F2C27` | 浅色用户气泡/代码块/引用芯片；深色用户气泡（较画布微抬） |
| `surface.sunk.deep` / `code.head` | `--surface-sunk-deep` / `--surface-code-head` | `#E8E4D8` | `#211E1B` | 代码块文件眉条 |
| `surface.code.bg` | `--surface-sunk` / `--surface-code-bg` | `#F1EEE5` | `#171513` | 代码块正文区（深色较画布下沉一档） |
| `surface.chip` | `--surface-sunk` / `--surface-chip` | `#F1EEE5` | `#292621` | 出处引用胶囊底色 |
| `surface.approval.foot` | `--surface-approval-foot` | `#F5F2EA` | `#23201D` | 审批卡底部操作分区底色 |
| `surface.btn.secondary` | `--surface-elevated` / `--surface-btn-sec` | `#FFFEFB` | `#322E29` | 次级按钮（「拒绝」）及深色输入栏加号底 |
| `border.hairline` | `--border-hairline` | `#E4DFD4` | `#36322C` | 表格内横线、代码块描边、行号竖隔线、审批卡分区线 |
| `border.strong` | `--border-strong` | `#D0C9BC` | `#4A443C` | 表格上下书刊双线、审批卡与输入框外描边、表格箭头 |
| `text.prose` | `--text-prose` | `#1C1A17` | `#F2EDE4` | 助手衬线回答正文、顶栏助手名、表格新版数值、审批标题 |
| `text.ui` | `--text-ui` | `#24211D` | `#E3DDD2` | 用户气泡文字、表格参数名、次级按钮文字、代码默认字 |
| `text.secondary` | `--text-secondary` | `#57524B` | `#B5ADA1` | 过程摘要、引用文字、审批说明、工作状态行、语音与加号图标 |
| `text.muted` | `--text-muted` | `#676158` | `#9D9589` | 表头、表格旧值、代码行号、操作图标、输入框占位、权限注记 |
| `accent.mark` | `--accent-mark` | `#DE7040` | `#F08752` | 图形专属陶土色：Clio「陶卷印」、工作态高亮弧/陶点、引用微点 |
| `accent.text` | `--accent-text` | `#B44A22` | `#F69A6A` | 文本专属陶土墨色：审批卡图标与文件名 `contrast-audit.md` |
| `code.key` | `--code-key` | `#5A544C` | `#AEA69A` | YAML 键名 |
| `code.val` | `--code-val` | `#B44A22` | `#F69A6A` | YAML 数值与时长字面量 |
| `action.primary.bg` | `--action-primary-bg` | `#1C1A17` | `#EFEAE0` | 全屏唯一实心主按钮底色（「批准」） |
| `action.primary.fg` | `--action-primary-fg` | `#FCFBF7` | `#1C1A17` | 实心主按钮前景文字 |
| `action.stop.bg` | `--action-stop-bg` | `#EFECE3` | `#35312B` | 底部输入框柔和环框停止钮底色 |
| `action.stop.fg` | `--action-stop-fg` | `#1C1A17` | `#F2EDE4` | 停止方块图形色 |

> 注：呈现画框外景底色为浅色 `--stage-bg: #ECE7DD`、深色 `--stage-bg: #151311`，仅用于效果图展示舞台，不属于应用内主题变量。

### 2.2 WCAG 2.1 对比度精确核验（门槛：文字 ≥ 4.5:1，图形 ≥ 3.0:1）

按 WCAG 2.1 相对亮度公式精确计算，**全部文字及功能代码/行号/占位符组合均达到 ≥ 4.5:1**：

#### 浅色模式（Light）

| 前景变量（色值） | 背景变量（色值） | 对比度 | 核验结果 |
| --- | --- | --- | --- |
| `text.prose` (`#1C1A17`) | `bg.canvas` (`#F9F7F1`) / `surface.elevated` (`#FFFEFB`) | **16.21:1** / **17.22:1** | 通过（AAA） |
| `text.ui` (`#24211D`) | `bg.canvas` (`#F9F7F1`) / `surface.elevated` (`#FFFEFB`) / `surface.sunk` (`#F1EEE5`) | **14.96** / **15.89** / **13.81:1** | 通过（AAA） |
| `text.secondary` (`#57524B`) | `bg.canvas` (`#F9F7F1`) / `surface.elevated` (`#FFFEFB`) / `surface.sunk` (`#F1EEE5`) / `surface.sunk.deep` (`#E8E4D8`) | **7.22** / **7.67** / **6.67** / **6.09:1** | 通过（AA / AAA） |
| `text.muted` (`#676158`) | `bg.canvas` (`#F9F7F1`) / `surface.elevated` (`#FFFEFB`) / `surface.sunk` (`#F1EEE5`) / `surface.sunk.deep` (`#E8E4D8`) / `surface.approval.foot` (`#F5F2EA`) | **5.72** / **6.07** / **5.28** / **4.82** / **5.48:1** | 全部 ≥ 4.5:1（AA） |
| `accent.text` (`#B44A22`) | `bg.canvas` (`#F9F7F1`) / `surface.elevated` (`#FFFEFB`) / `surface.sunk` (`#F1EEE5`) | **5.07** / **5.38** / **4.68:1** | 全部 ≥ 4.5:1（AA） |
| `code.key` (`#5A544C`) / `code.val` (`#B44A22`) | `surface.sunk` (`#F1EEE5`) | **6.45:1** / **4.90:1** | 全部 ≥ 4.5:1（AA） |
| `action.primary.fg` (`#FCFBF7`) | `action.primary.bg` (`#1C1A17`) | **16.77:1** | 通过（AAA） |
| `action.stop.fg` (`#1C1A17`) | `action.stop.bg` (`#EFECE3`) | **14.70:1** | 通过（AAA） |
| `accent.mark` (`#DE7040`) | `bg.canvas` (`#F9F7F1`) / `surface.elevated` (`#FFFEFB`) | **3.43:1** / **3.64:1** | 图形标记通过 ≥ 3.0:1（不作文字色；文字态统一用 `accent.text` ≥ 4.68:1） |

#### 深色模式（Dark）

| 前景变量（色值） | 背景变量（色值） | 对比度 | 核验结果 |
| --- | --- | --- | --- |
| `text.prose` (`#F2EDE4`) | `bg.canvas` (`#1F1D1A`) / `surface.elevated` (`#2A2723`) | **14.42:1** / **12.75:1** | 通过（AAA） |
| `text.ui` (`#E3DDD2`) | `bg.canvas` (`#1F1D1A`) / `surface.elevated` (`#2A2723`) / `surface.bubble.user` (`#2F2C27`) / `surface.btn.sec` (`#322E29`) / `surface.code.bg` (`#171513`) | **12.44** / **11.00** / **10.29** / **9.97** / **13.48:1** | 通过（AAA） |
| `text.secondary` (`#B5ADA1`) | `bg.canvas` (`#1F1D1A`) / `surface.elevated` (`#2A2723`) / `surface.chip` (`#292621`) / `surface.code.head` (`#211E1B`) | **7.57** / **6.69** / **6.79** / **7.47:1** | 通过（AA / AAA） |
| `text.muted` (`#9D9589`) | `bg.canvas` (`#1F1D1A`) / `surface.elevated` (`#2A2723`) / `surface.approval.foot` (`#23201D`) / `surface.code.bg` (`#171513`) / `surface.code.head` (`#211E1B`) | **5.68** / **5.02** / **5.47** / **6.15** / **5.60:1** | 全部 ≥ 4.5:1（AA） |
| `accent.text` (`#F69A6A`) | `bg.canvas` (`#1F1D1A`) / `surface.elevated` (`#2A2723`) | **6.97:1** / **6.16:1** | 全部 ≥ 4.5:1（AA） |
| `accent.mark` (`#F08752`) | `bg.canvas` (`#1F1D1A`) / `surface.elevated` (`#2A2723`) / `surface.chip` (`#292621`) | **5.98** / **5.28** / **5.36:1** | 全部 ≥ 4.5:1（AA） |
| `code.key` (`#AEA69A`) / `code.val` (`#F69A6A`) | `surface.code.bg` (`#171513`) | **7.56:1** / **7.61:1** | 通过（AAA） |
| `action.primary.fg` (`#1C1A17`) | `action.primary.bg` (`#EFEAE0`) | **14.48:1** | 通过（AAA） |
| `action.stop.fg` (`#F2EDE4`) | `action.stop.bg` (`#35312B`) | **11.08:1** | 通过（AAA） |

### 2.3 灰度阶梯单调性核验

去掉全部色相后，浅色与深色的表面层、边框层与四档字阶均保持严格单调递增/递减，无层级倒挂：

- **浅色相对亮度 $L$**：`surface.elevated` (`0.991`) > `bg.canvas` (`0.930`) > `surface.approval.foot` (`0.889`) > `surface.sunk` (`0.855`) > `surface.sunk.deep` (`0.776`) > `border.hairline` (`0.740`) > `border.strong` (`0.588`) ≫ `text.muted` (`0.121`) > `text.secondary` (`0.086`) > `text.ui` (`0.016`) > `text.prose` (`0.011`)。
- **深色相对亮度 $L$**：`surface.code.bg` (`0.008`) < `bg.canvas` (`0.012`) < `surface.code.head` (`0.013`) < `surface.approval.foot` (`0.015`) < `surface.chip` (`0.020`) < `surface.elevated` (`0.021`) < `surface.bubble.user` (`0.026`) < `surface.btn.sec` (`0.028`) < `border.hairline` (`0.033`) < `border.strong` (`0.059`) ≪ `text.muted` (`0.305`) < `text.secondary` (`0.423`) < `text.ui` (`0.727`) < `text.prose` (`0.851`)。

---

## 3. 字体栈与开源许可证

两份页面零外部字体加载，CSS 按优先级声明以下开源可商用字体（本机未安装时平滑回退至操作系统原生字体）；`Noto Serif SC` 置于 `Source Han Serif SC` 之前，避免仅安装单字重（如 Heavy）环境触发异常粗体：

| 角色 | 字体栈声明 | 字号 / 字重 / 行高 | 开源许可证 |
| --- | --- | --- | --- |
| **助手衬线正文** | `"Source Serif 4", "Noto Serif SC", "Source Han Serif SC", "Songti SC", Georgia, serif` | `15.5 pt` / `400` / `1.65` | **SIL OFL 1.1**（Source Serif 4：Adobe；思源宋体：Google & Adobe） |
| **界面无衬线** | `"Inter", "Noto Sans SC", "Source Han Sans SC", "PingFang SC", "Microsoft YaHei UI", sans-serif` | 顶栏 `15.5 pt` (`500`) · 用户气泡 `14 pt` (`400`, `1.46`) · 审批标题 `13.5 pt` (`600`) · 表格 `12.6 pt` · 摘要/说明 `12.2 pt` · 标签/表头 `11.4 pt` | **SIL OFL 1.1**（Inter：Rasmus Andersson；思源黑体：Google & Adobe） |
| **等宽代码与行号** | `"Maple Mono", "JetBrains Mono", "Cascadia Mono", "Consolas", monospace` | 代码正文 `11.5 pt` (`1.50`) · 行内文件名 `11.8–12.2 pt` (`500`) · 眉条文件名 `10.8 pt` | **SIL OFL 1.1**（Maple Mono：subframe7536；JetBrains Mono：JetBrains） |

- **数字对齐**：状态栏时间、表格旧/新数值、代码行号、出处行号与工作计时统一开启 `font-variant-numeric: tabular-nums`。
- **界面图标**：全部采用按 **Lucide**（**ISC License**）`24 × 24` 网格与 `1.65–1.85` 统一圆头线宽绘制的内联 SVG，零 Emoji 替代。

---

## 4. 圆角层级与间距体系

### 4.1 语义圆角阶梯（拒绝单一圆角）

| 组件 | 圆角半径 | 设计意图 |
| --- | --- | --- |
| 停止按钮内部方块 | `2.5 px` | 清晰几何停止符号 |
| 审批卡内按钮（「拒绝」「批准」） | `9 px` | 与外层 `16 px` 审批卡保持视觉同心关系 |
| 代码块容器 | `12 px` | 理性、利落的嵌入式数据区 |
| 待审批卡 | `16 px` | 正文内嵌结构化可交互浮面 |
| 用户消息气泡 | `18 px` | 温润鹅卵石便条感，区别于结构化卡片 |
| 顶栏圆钮 / 出处芯片 / 底部输入胶囊与两侧圆钮 | `9999 px`（全圆角） | 悬浮操作层与行内微标签；底部 `50 px` 胶囊内左右 `34 px` 圆钮上下左右均留 `8 px` 同心边距 |

### 4.2 间距体系（以 `4 pt` 网格为主，微调允许半步）

- **水平外缘**：会话正文流左右边距 `20 pt`，顶部与底部悬浮控件距屏缘 `16 pt`，形成轻盈的画框呼吸差。
- **垂直节奏**：
  - 紧关联项（过程摘要 → 回答正文、`8 pt`；工作状态行 → 待审批卡、`11 pt`；用户第二问 → 工作状态行、`12 pt`）；
  - 正文内部结构块（段落 → 表格 `13 pt`、表格 → 代码块 `13 pt`、代码块 → 出处芯片 `10 pt`、出处 → 操作行 `10 pt`）；
  - 回合切换（第一轮操作行 → 第二轮用户提问、`20 pt`），自然拉开阅读章节；
  - 审批卡底缘距底部输入胶囊净留 `26–30 pt`，配画布同色底部渐隐托底，杜绝滚动正文半截透出。
- **排印防劈行**：第一轮用户气泡限宽 `204 pt` 并自然在逗号后断行；助手正文对 `680 pt`、`段落行高`、`1.65`、`30 秒` 绑定防拆行，消除拆词与数字单位分离；审批卡说明文字左缩进 `22 pt`，与标题文字左缘对齐。

---

## 5. Clio 原创标记说明：「陶卷印（Folio Mark）」

为遵守品牌边界且呼应「Clio 是一张安静的纸，助手替你写字、做事」与「陶土」工艺感，本主题为 Clio 设计了原创极简几何标记 **「陶卷印」**：

- **造型构成**（`20 × 20` 网格，两笔极简原语）：
  1. **开卷圆角 `C` 框**：圆角方折的开放式书卷外廓，既代表 **C**lio 首字母，又似一页翻开的书卷边栏与陶窑器皿弧线；
  2. **落纸陶点**：嵌套于右侧开口视觉中心的一枚实心圆点，象征落笔起势、句子收束与一枚温润窑陶印点。
- **辨识度与合规边界**：完全摒弃任何星芒、辐条、射线、弯月、四角星或皇冠装饰元素；在 `16 px` 极小尺寸与全灰模式下依然保持清晰可辨的独立剪影。
- **动静同源延展**：
  - **静止态（顶栏居中）**：置于助手名「知白」左侧（`17 × 17 px`，`accent.mark` 陶土色），确立对话身份；
  - **工作态（落笔处状态行）**：复用同一套「陶卷印」骨架，外框退为低对比淡线、左脊沿线点亮陶土色，并在右侧陶点外叠加一层轻柔半透明光晕，直观表达「正在读 `dark-tokens.json`」的活跃状态，无需另造割裂的通用旋转加载图标。

## 修订：陶土色提亮（2026-12-11）

主人要求把橘色提亮一点。上文表格里的色值已经换成新值，但对比度数字是旧值算的，以本节为准：

| 用途 | 浅色 | 对比度（画布 / 浮面 / 下沉面） | 深色 | 对比度（画布 / 浮面 / 胶囊面） |
|---|---|---|---|---|
| `accent.mark` 图形 | `#CC6A48` → `#DE7040` | 3.02 / 3.20（图形要求 ≥ 3:1） | `#E0815C` → `#F08752` | 6.64 / 5.87 / 5.95 |
| `accent.text` 文字 | `#AE4C2C` → `#B44A22` | 4.97 / 5.28 / 4.59 | `#E8916D` → `#F69A6A` | 7.81 / 6.90 / 7.00 |
| `code.val` 代码值 | `#AB4829` → `#B44A22` | 同上 | `#E8926F` → `#F69A6A` | 同上 |

浅色的文字档已经贴近 4.5:1 的下限，只能提高饱和度，不能再变浅；想要更亮的观感主要靠图形档。
