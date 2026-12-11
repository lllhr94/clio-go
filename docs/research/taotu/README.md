# Clio · 陶土（Taotu）主题设计说明

> 正式规范见 [DESIGN.md](../../../DESIGN.md)。

本目录包含 Clio 默认主题 **「陶土」** 的高保真效果图及完整设计参数：

- [light.html](./light.html) · **陶土 · 浅色会话页**（`402 × 874 pt`，暖象牙纸面 + 顶栏玻璃三件套 + 双侧头像 + 陶土橘 120 点粒子球 + 素瓷审批卡 + 底部单行磨砂玻璃输入胶囊）
- [dark.html](./dark.html) · **陶土 · 深色会话页**（`402 × 874 pt`，暖窑炭石独立调色，非浅色反相）
- [empty.html](./empty.html) · **陶土 · 空会话欢迎页**（`402 × 874 pt`，浅色：顶栏左右圆钮、正中陶土橘「陶卷印」+ 宋体问候、其余全空、底部单行输入胶囊）
- [composer.html](./composer.html) · **陶土 · 输入框六态对照**（浅色 2 × 3 并排：空的单行胶囊、一行大字、两行小字、五行到顶含展开键、键盘弹出变宽、干活时停止键）

全部文件均为严格离线自包含单文件 HTML（仅内联 CSS 与内联 SVG，零外部字体与网络请求，不使用 `vh`/`vw` 单位与 `min-height: 100vh`，页面高度由内容自然决定，在 `728 px` 宽画框内水平居中完整呈现）。

---

## 1. 主题气质与核心原则

1. **纸面为先，浮面克制**：浅色以暖象牙纸面承接阅读，深色以低眩光暖炭石承接长文；助手回答不套气泡、直接落纸，仅把素瓷/抬升或半透磨砂玻璃表面留给可交互组件（顶栏玻璃三件套、待审批卡、底部输入框）。
2. **衬线为「言」，系统黑体为「器」**：助手正文与空会话欢迎问候使用 **Source Serif 4 + 思源宋体**；界面一律使用**系统黑体**（`"PingFang SC", "Microsoft YaHei UI", sans-serif`，不打包 Inter 与思源黑体）；代码与文件名使用 **Maple Mono**。中文段落统一**左对齐**，不做两端对齐。
3. **单点主操作，陶土不滥用**：陶土橘只落在 Clio 标记「陶卷印」、**粒子球**、引用微点、代码值与审批对象上，不铺大面积高饱和色块；同屏只保留一处高对比实心主按钮（审批卡「批准」、有字发送键，或无审批卡时的停止键）；同屏有审批卡时，底部停止键退为柔和环框态。
4. **深色独立设计**：暗底上宋体细笔画视觉偏轻，深色 `text.prose`（`#F2EDE4`）刻意比界面黑体 `text.ui`（`#E3DDD2`）亮半档；代码块向画布内微沉（`#171513`），用户气泡与审批卡向画布上微抬并配 `1 px` 光学顶棱（`rgba(255, 248, 236, 0.085)`），陶土色提亮至温润杏陶（`#F08752` / `#F69A6A`）防止暗底发闷。

---

## 2. 完整色板与 WCAG 2.1 对比度核验

全部色值均独立调制，中性灰阶统一带暖陶色偏（约 `32°–38°`），无冷蓝灰或常规纯黑纯白。

### 2.1 用途变量对照表（Semantic Tokens）

| 用途变量 | CSS 变量名 | 浅色（Light） | 深色（Dark） | 使用范围 |
| --- | --- | --- | --- | --- |
| `bg.canvas` | `--bg-canvas` | `#F9F7F1` | `#1F1D1A` | 会话与空会话主画布背景 |
| `surface.elevated` | `--surface-elevated` | `#FFFEFB` | `#2A2723` | 审批卡主体、玻璃降级实心底 |
| `surface.glass` | `--surface-glass` | `rgba(255, 254, 251, 0.72)` | `rgba(42, 39, 35, 0.74)` | 顶栏玻璃三件套与底部磨砂玻璃输入框静态基底 |
| `surface.sunk` / `bubble.user` | `--surface-sunk` / `--surface-bubble-user` | `#F1EEE5` | `#2F2C27` | 浅色用户气泡/代码块/芯片/输入框「＋」小圆；深色用户气泡（较画布微抬） |
| `surface.sunk.deep` / `code.head` | `--surface-sunk-deep` / `--surface-code-head` | `#E8E4D8` | `#211E1B` | 代码块文件眉条 |
| `surface.code.bg` | `--surface-sunk` / `--surface-code-bg` | `#F1EEE5` | `#171513` | 代码块正文区（深色较画布下沉一档） |
| `surface.chip` | `--surface-sunk` / `--surface-chip` | `#F1EEE5` | `#292621` | 出处引用胶囊底色 |
| `surface.approval.foot` | `--surface-approval-foot` | `#F5F2EA` | `#23201D` | 审批卡底部操作分区底色 |
| `surface.btn.secondary` | `--surface-elevated` / `--surface-btn-sec` | `#FFFEFB` | `#322E29` | 次级按钮（「拒绝」）及深色输入框「＋」小圆钮底 |
| `border.hairline` | `--border-hairline` | `#E4DFD4` | `#36322C` | 表格内横线、代码块描边、行号竖隔线、审批卡分区线 |
| `border.strong` | `--border-strong` | `#D0C9BC` | `#4A443C` | 表格上下书刊双线、审批卡外描边、表格箭头 |
| `text.prose` | `--text-prose` | `#1C1A17` | `#F2EDE4` | 助手衬线正文、空会话问候、顶栏助手名、正文署名、表格新版数值、审批标题 |
| `text.ui` | `--text-ui` | `#24211D` | `#E3DDD2` | 用户气泡文字、输入框输入字、表格参数名、次级按钮文字、代码默认字 |
| `text.secondary` | `--text-secondary` | `#57524B` | `#B5ADA1` | 过程摘要、引用文字、审批说明、工作状态行、「＋」与展开图标 |
| `text.muted` | `--text-muted` | `#676158` | `#9D9589` | 表头、表格旧值、代码行号、操作图标、输入框占位、权限注记 |
| `accent.mark` | `--accent-mark` | `#DE7040` | `#F08752` | 图形专属陶土色：粒子球（前景实色、中远景降透明度）、空会话「陶卷印」、引用微点 |
| `accent.text` | `--accent-text` | `#B44A22` | `#F69A6A` | 文本专属陶土墨色：审批卡图标与文件名 `contrast-audit.md` |
| `code.key` | `--code-key` | `#5A544C` | `#AEA69A` | YAML 键名 |
| `code.val` | `--code-val` | `#B44A22` | `#F69A6A` | YAML 数值与时长字面量 |
| `action.primary.bg` | `--action-primary-bg` | `#1C1A17` | `#EFEAE0` | 全屏唯一实心主按钮底色（「批准」、有字发送键、无审批卡停止键） |
| `action.primary.fg` | `--action-primary-fg` | `#FCFBF7` | `#1C1A17` | 实心主按钮前景文字与图标 |
| `action.stop.bg` | `--action-stop-bg` | `#EFECE3` | `#35312B` | 底部输入框柔和环框停止钮底色（同屏有审批卡时退让） |
| `action.stop.fg` | `--action-stop-fg` | `#1C1A17` | `#F2EDE4` | 停止方块图形色 |
| `action.disabled.bg` | `--action-disabled-bg` | `#E8E4D8` | `#322E29` | 空闲无内容发送键底色 |
| `action.disabled.fg` | `--action-disabled-fg` | `#676158` | `#9D9589` | 空闲无内容发送键图标 |

> 注：呈现画框外景底色为浅色 `--stage-bg: #ECE7DD`、深色 `--stage-bg: #151311`，仅用于效果图展示舞台，不属于应用内主题变量。

### 2.2 WCAG 2.1 对比度精确核验（门槛：文字 ≥ 4.5:1，图形 ≥ 3.0:1）

按提亮后的正式色值重新计算，全部文字、代码、行号与占位符组合均达到 ≥ `4.5:1`，图形强调色达到 ≥ `3.0:1`：

#### 浅色模式（Light）

| 前景变量（色值） | 背景变量（色值） | 对比度 | 核验结果 |
| --- | --- | --- | --- |
| `text.prose` (`#1C1A17`) | `bg.canvas` (`#F9F7F1`) / `surface.elevated` (`#FFFEFB`) | **16.21:1** / **17.22:1** | 通过（AAA） |
| `text.ui` (`#24211D`) | `bg.canvas` (`#F9F7F1`) / `surface.elevated` (`#FFFEFB`) / `surface.sunk` (`#F1EEE5`) | **14.96** / **15.89** / **13.81:1** | 通过（AAA） |
| `text.secondary` (`#57524B`) | `bg.canvas` (`#F9F7F1`) / `surface.elevated` (`#FFFEFB`) / `surface.sunk` (`#F1EEE5`) / `surface.sunk.deep` (`#E8E4D8`) | **7.22** / **7.67** / **6.67** / **6.09:1** | 通过（AA / AAA） |
| `text.muted` (`#676158`) | `bg.canvas` (`#F9F7F1`) / `surface.elevated` (`#FFFEFB`) / `surface.sunk` (`#F1EEE5`) / `surface.sunk.deep` (`#E8E4D8`) / `surface.approval.foot` (`#F5F2EA`) | **5.72** / **6.07** / **5.28** / **4.82** / **5.48:1** | 全部 ≥ 4.5:1（AA） |
| `accent.text` / `code.val` (`#B44A22`) | `bg.canvas` (`#F9F7F1`) / `surface.elevated` (`#FFFEFB`) / `surface.sunk` (`#F1EEE5`) | **4.97** / **5.28** / **4.59:1** | 全部 ≥ 4.5:1（AA，浅色已贴下限不得再调浅） |
| `code.key` (`#5A544C`) | `surface.sunk` (`#F1EEE5`) | **6.45:1** | 通过（AA） |
| `action.primary.fg` (`#FCFBF7`) | `action.primary.bg` (`#1C1A17`) | **16.77:1** | 通过（AAA） |
| `action.stop.fg` (`#1C1A17`) | `action.stop.bg` (`#EFECE3`) | **14.70:1** | 通过（AAA） |
| `action.disabled.fg` (`#676158`) | `action.disabled.bg` (`#E8E4D8`) | **4.82:1** | 通过（AA） |
| `accent.mark` / `orb.dot.near` (`#DE7040`) | `bg.canvas` (`#F9F7F1`) / `surface.elevated` (`#FFFEFB`) | **3.02:1** / **3.20:1** | 图形与粒子球通过 ≥ 3.0:1（不作文字色） |

#### 深色模式（Dark）

| 前景变量（色值） | 背景变量（色值） | 对比度 | 核验结果 |
| --- | --- | --- | --- |
| `text.prose` (`#F2EDE4`) | `bg.canvas` (`#1F1D1A`) / `surface.elevated` (`#2A2723`) | **14.42:1** / **12.75:1** | 通过（AAA） |
| `text.ui` (`#E3DDD2`) | `bg.canvas` (`#1F1D1A`) / `surface.elevated` (`#2A2723`) / `surface.bubble.user` (`#2F2C27`) / `surface.btn.sec` (`#322E29`) / `surface.code.bg` (`#171513`) | **12.44** / **11.00** / **10.29** / **9.97** / **13.48:1** | 通过（AAA） |
| `text.secondary` (`#B5ADA1`) | `bg.canvas` (`#1F1D1A`) / `surface.elevated` (`#2A2723`) / `surface.chip` (`#292621`) / `surface.code.head` (`#211E1B`) | **7.57** / **6.69** / **6.79** / **7.47:1** | 通过（AA / AAA） |
| `text.muted` (`#9D9589`) | `bg.canvas` (`#1F1D1A`) / `surface.elevated` (`#2A2723`) / `surface.approval.foot` (`#23201D`) / `surface.code.bg` (`#171513`) / `surface.code.head` (`#211E1B`) | **5.68** / **5.02** / **5.47** / **6.15** / **5.60:1** | 全部 ≥ 4.5:1（AA） |
| `accent.text` (`#F69A6A`) | `bg.canvas` (`#1F1D1A`) / `surface.elevated` (`#2A2723`) / `surface.chip` (`#292621`) | **7.81** / **6.90** / **7.00:1** | 通过（AA / AAA） |
| `accent.mark` / `orb.dot.near` (`#F08752`) | `bg.canvas` (`#1F1D1A`) / `surface.elevated` (`#2A2723`) / `surface.chip` (`#292621`) | **6.64** / **5.87** / **5.95:1** | 图形与粒子球均高对比通过 |
| `code.key` (`#AEA69A`) / `code.val` (`#F69A6A`) | `surface.code.bg` (`#171513`) | **7.56:1** / **8.45:1** | 通过（AAA） |
| `action.primary.fg` (`#1C1A17`) | `action.primary.bg` (`#EFEAE0`) | **14.48:1** | 通过（AAA） |
| `action.stop.fg` (`#F2EDE4`) | `action.stop.bg` (`#35312B`) | **11.08:1** | 通过（AAA） |
| `action.disabled.fg` (`#9D9589`) | `action.disabled.bg` (`#322E29`) | **4.55:1** | 通过（AA） |

### 2.3 灰度阶梯单调性核验

去掉全部色相后，浅色与深色的表面层、边框层与四档字阶均保持严格单调，无层级倒挂：

- **浅色相对亮度 $L$**：`surface.elevated` (`0.991`) > `bg.canvas` (`0.930`) > `surface.approval.foot` (`0.889`) > `surface.sunk` (`0.855`) > `surface.sunk.deep` (`0.776`) > `border.hairline` (`0.740`) > `border.strong` (`0.588`) ≫ `text.muted` (`0.121`) > `text.secondary` (`0.086`) > `text.ui` (`0.016`) > `text.prose` (`0.011`)。
- **深色相对亮度 $L$**：`surface.code.bg` (`0.008`) < `bg.canvas` (`0.012`) < `surface.code.head` (`0.013`) < `surface.approval.foot` (`0.015`) < `surface.chip` (`0.020`) < `surface.elevated` (`0.021`) < `surface.bubble.user` (`0.026`) < `surface.btn.sec` (`0.028`) < `border.hairline` (`0.033`) < `border.strong` (`0.059`) ≪ `text.muted` (`0.305`) < `text.secondary` (`0.423`) < `text.ui` (`0.727`) < `text.prose` (`0.851`)。

---

## 3. 字体栈与开源许可证

全部页面零外部字体加载，CSS 声明如下；`Noto Serif SC` 置于 `Source Han Serif SC` 之前，避免仅装单字重环境触发异常粗体：

| 角色 | 字体栈声明 | 字号 / 字重 / 行高 | 许可证 |
| --- | --- | --- | --- |
| **助手衬线正文与欢迎语** | `"Source Serif 4", "Noto Serif SC", "Source Han Serif SC", "Songti SC", Georgia, serif` | 欢迎语 `23 pt` (`400`) · 正文 `15.5 pt` (`400`, `1.62–1.65`, 左对齐) | **SIL OFL 1.1**（Source Serif 4：Adobe；思源宋体：Google & Adobe） |
| **界面系统黑体** | `"PingFang SC", "Microsoft YaHei UI", sans-serif` | 输入框大/小 `17 / 15 pt` · 顶栏 `15.5 pt` (`500`) · 用户气泡 `14 pt` · 审批标题 `13.5 pt` (`600`) · 助手署名 `13 pt` (`500`) · 表格 `12.5 pt` · 摘要/说明 `12.2 pt` · 标签/表头 `11.4 pt` | 系统自带（不打包 Inter 与思源黑体） |
| **等宽代码与行号** | `"Maple Mono", "JetBrains Mono", "Cascadia Mono", "Consolas", monospace` | 代码正文 `11.5 pt` (`1.46–1.50`) · 行内文件名 `11.8–12.2 pt` (`500`) · 眉条文件名 `10.8 pt` | **SIL OFL 1.1**（Maple Mono：subframe7536；JetBrains Mono：JetBrains） |

- **数字对齐**：状态栏时间、表格旧/新数值、代码行号、出处行号与工作计时统一开启 `font-variant-numeric: tabular-nums`。
- **界面图标**：全部采用按 **Lucide**（**ISC License**）`24 × 24` 网格与 `1.65–1.85` 统一圆头线宽绘制的内联 SVG，零 Emoji 替代。

---

## 4. 关键界面结构（按最终决定修订）

1. **顶栏与头像**：
   - **会话页**（`light.html` / `dark.html`）：左菜单圆钮、中**助手玻璃胶囊（`30 pt` 几何占位头像 + 名字「知白」）**、右设置圆钮，高 `46 pt`，全浮于内容之上；正文流内双侧均显示头像——每段助手回答前单起一行「`20 pt` 头像 + 名字」，下文铺满正文栏；用户气泡旁挂 `26 pt` 几何占位头像（在正文栏右线以内，顶部对齐）。
   - **空会话页**（`empty.html`）：顶部仅留左菜单圆钮与右设置圆钮，中间留空；屏幕正中为 `42 pt` 陶土橘「陶卷印」+ 宋体问候，其余全空，底部放单行磨砂玻璃输入胶囊。
2. **粒子球**：
   - 干活时在助手署名行下的落笔处显示约 **120 点粒子球**（`18 × 18 pt`），颜色取主题强调色 `accent.mark`（浅 `#DE7040` / 深 `#F08752`），前景点实色，中远景同色降低不透明度表现三维景深；`light.html` / `dark.html` 与 `composer.html` 第 6 格均呈现「查东西」扫描波带与「正在读 `dark-tokens.json` · 4 秒」。
3. **输入框双形态与六态（`composer.html`）**：
   - **无麦克风**；「＋」置于浅色下沉圆钮（`36 pt`）内，右侧配同尺寸发送/停止圆钮（陶土墨色实心，不用蓝色）。
   - **空态 / 单行大字（约 `17 pt`）**：单行全圆角磨砂玻璃胶囊（高 `52 pt`）。
   - **多行态**：文字按大字号放不进一行（或换行）即切为小字号（约 `15 pt`）并平滑变形为圆角约 `28 pt` 的上下双区大圆角玻璃卡片，此后保持小字号不再回跳；手机最多 **5 行**、电脑最多 **8 行**，超出后跟随光标滚动、顶部有滚走内容时渐隐并在右上角出现 `maximize-2` 展开按钮进入全屏编辑。
   - **键盘弹出**：卡片横向变宽（左右留白由 `16 pt` 收窄至 `8–10 pt`），紧贴键盘顶缘上方 `6–8 pt`。
   - **干活停止与插话**：助手干活且空输入时显示停止键（无审批卡为墨色实心，同屏有审批卡时退为柔和环框态）；有字时切回墨色实心发送键，点一下默认插话，长按选排队。

---

## 5. Clio 暂用标记：「陶卷印（Folio Mark）」

- **定位**：暂用于**空会话欢迎页**正中及关于页等品牌落位（后续若有更佳设计可直接替换）；会话页顶栏中间为助手玻璃胶囊，不放置标记。
- **造型构成**（`20 × 20` 网格，两笔极简原语）：圆角开放式 `C` 形书卷轮廓拥抱右侧开口中心的实心陶点，摒弃任何星芒、辐条、射线、弯月或皇冠装饰元素。
