# T3 Code 手机端交互与实现调研

> 调研对象：`pingdotgg/t3code`（基准提交 [`6b1005d8`](https://github.com/pingdotgg/t3code/tree/6b1005d8b9e6224c238577f721e1f7f5cff86ebc)，2026-12-11）
> 对照基准：Clio 默认主题「陶土」规范（`docs/taotu-more-pages:DESIGN.md`）与 MyGo `v1.0.0-beta.9`

**一句话结论**：T3 Code 源码采用 **MIT 许可证**（可学思路，也可在保留原版权声明并在 README 致谢的前提下改编算法逻辑，但受 `TRADEMARK.md` 约束不得碰品牌与外观标识）；其正式手机端（`apps/mobile`）用 React Native + Expo + 重度自研原生模块，另有一套纯 UIKit/Nitro 试验移植版（`apps/mobile-nitro`）。它最值钱的不是某套炫技框架，而是**围绕键盘零跳动、输入框防抖动变形、流式跟底与阅读锚点、iOS 26 Liquid Glass 踩坑与融合、克制分层的震动反馈**沉淀出的参数与边界处理；但同时要避开它「iPhone 竖屏不做推开抽屉而是压栈 + 多 Tab」「字号滑块松手才更新预览」「流式出字无柔和淡入」这些不贴合 Clio 陶土定位的做法。

**最值得学的 5 条**：
1. **键盘跟随「零跳动」的双重防线（同时暴露出 MyGo 当前的底层缺口）**：`apps/mobile` 用全屏固定宿主 + 键盘动画期间锁定底边距（防 `keyboardDidHide` 二段跳）+ 聊天列表下滑 `16 pt` 即主动收键盘；`apps/mobile-nitro` 更直接用 UIKit `keyboardLayoutGuide` 隐藏 tracker 在 `layoutSubviews` 同帧驱动位移与列表 `contentInset`。对照 MyGo `v1.0.0-beta.9` 实查发现，`App.swift` 目前只上送键盘终点高度而丢弃了时长与曲线，Clio 不做处理一定会硬跳——短期需在应用层补动画过渡，长期应给 MyGo 提上游补齐动画参数。
2. **单行胶囊变多行卡片的防临界抖动 + 半程延迟显露工具栏**：记住单行紧凑槽宽（仅在未展开时更新 `compactWidth`），避免展开变宽后文本重新塞回一行引发死循环；变形时长 `220 ms`，底部工具栏延迟 `110 ms` 后再用 `110 ms` 淡入（等文字抬离原位再现身）；输入框获焦时拦截页面侧滑返回手势，防止选字误触侧边栏。
3. **流式出字跟底与「重排不丢阅读位置」的状态机**：把跟底重挂阈值设为 `0`（只在真正滚回底部才重新跟底，上翻或展开折叠块绝不抢滚）；进会话首屏先用 `opacity: 0` 等布局稳定（`distanceFromEnd <= 2` 或 `1000 ms` 兜底）再显示；切宽/改字号时记录阅读线所在行的比例锚点（`ratio`），重排后无动画精准复位；「回到底部」在松手触发而非按下触发，避免移除组件吃掉下一次点击。
4. **iOS 26 Liquid Glass 的融合容器与实战避坑清单**：把状态胶囊与「回到底部」圆钮放进同一 `GlassContainer(spacing: 12)`，在 `240 ms` 位移中自动融合/分离（直接对应 MyGo `plugins/glass` 的 `glass.NewGroup(glass.Group{Merge: 24})`）；同时明确了三个必避的坑——交互式玻璃禁止加 `overflow: hidden`（会裁掉边缘高光）、尺寸变化须逐帧同步玻璃层否则跳帧、顶栏透明玻璃配合 `scrollEdgeEffects` 柔化滚出文字（对应 MyGo `glass.ScrollEdge`）。
5. **克制分层的震动体系与「纹理感」流式微震**：全 App 严格按三档分责——`Selection`（高频轻触：滑块、切换、折叠、回到底部、流式微震）、`Light/Medium`（编辑与阈值武装：复制、多选、左滑跨过 `58%` 全滑阈值武装时 `Medium`）、`Success/Error`（任务/连接结果）。其中可选开关「流式出字震动」默认关闭、仅前台且聚焦当前会话时生效，首帧只打种子不震、同条消息节流 `320 ms`，把高频流式事件做成柔和纹理而非连续嗡鸣。

---

## 一、基本情况

| 项目 | 核查结果 | 依据 |
| --- | --- | --- |
| **仓库地址** | `https://github.com/pingdotgg/t3code` | 克隆自官方主仓库，调研基准提交 `6b1005d8b9e6224c238577f721e1f7f5cff86ebc` |
| **许可证** | **MIT License**（`Copyright (c) 2026 T3 Tools Inc.`） | [`LICENSE:1-21`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/LICENSE#L1-L21) |
| **商标与外观边界** | `TRADEMARK.md` 明确 MIT **仅适用源码**，不含 `T3 Code` / `T3 Connect` 名称、Wordmark、Logo、App 图标与商业外观（trade dress） | [`TRADEMARK.md:1-26`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/TRADEMARK.md#L1-L26) |
| **Clio 合规结论** | 可学习全部交互思路与参数；若改编其纯逻辑/算法代码，须保留原 MIT 版权声明并在 `README.md` 致谢。因两端技术栈完全不同（RN/TS/Swift vs Go/MyGo），实际以借鉴思路与参数为主，不直接抄源码、不碰任何品牌素材 | 对照 Clio `AGENTS.md` 与 `DESIGN.md` 第 9.4 节 |
| **正式手机端目录与技术栈** | **`apps/mobile`**（上架 App Store / Google Play 的正式版本）：React Native `0.88.1` + Expo `58.0.26` + React Compiler + Reanimated `4.8` + Gesture Handler `3.5` + `react-native-keyboard-controller 1.23` + `@legendapp/list` + `expo-glass-effect` + `expo-haptics` + `@expo/ui`（桥接原生 SwiftUI / Jetpack Compose 控件）+ Uniwind（Tailwind v4）；另含 2 个自维护 fork 压缩包（`apps/mobile/deps/`：`react-native-screens`、`react-native-enriched-markdown`）和 12 个本地原生模块（`apps/mobile/modules/t3-*`，Swift / Kotlin / C++） | [`apps/mobile/package.json:55-147`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/package.json#L55-L147)、[`apps/mobile/deps/README.md:1-21`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/deps/README.md#L1-L21) |
| **试验移植版目录与技术栈** | **`apps/mobile-nitro`**（Nitro UI `0.4.0` 试验移植版）：不用 React Native，直接 Hermes + UIKit / AndroidX，复用 `@t3tools/client-runtime`；其中 `Modules/T3UIKit/ios/` 的纯 Swift 宿主实现（尤其是 `HybridKeyboardInsetView.swift`）对 MyGo iOS 层很有参考价值 | [`apps/mobile-nitro/README.md:1-75`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile-nitro/README.md#L1-L75) |

---

## 二、值得学的交互和细节

### 1. 侧边栏 / 抽屉与手势冲突处理

> **先澄清事实**：T3 Code 在 **iPhone 竖屏（Compact）上并不是推开式抽屉**。按 [`apps/mobile/src/lib/layout.ts:62-66`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/lib/layout.ts#L62-L66) 定义：
> - **Compact（手机竖屏，宽 `< 600` 或高 `< 600`）**：会话列表是根页面，点进会话走原生 `UINavigationController` 压栈，底部为原生 Tab 栏；跟手返回、压暗与视差全由 UIKit 原生侧滑返回手势承担（[`createWorkspaceStackNavigator.ios.tsx:511-560`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/layout/createWorkspaceStackNavigator.ios.tsx#L511-L560)）。
> - **Medium（中屏/折叠屏竖屏，宽 `600–719` 或 iOS 折叠屏竖屏）**：侧边栏以**覆盖浮层（overlay）**盖在内容上方。iOS 26+ 直接托管给 UIKit `UISplitViewController`（`Split.Host`，`preferredSplitBehavior="overlay"` + `presentsWithGesture`，[`createWorkspaceStackNavigator.ios.tsx:326-370`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/layout/createWorkspaceStackNavigator.ios.tsx#L326-L370)）；Android 及旧版 iOS 用 Reanimated 自行驱动侧边栏与遮罩（[`AdaptiveWorkspaceLayout.tsx:820-954, 1159-1171`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/layout/AdaptiveWorkspaceLayout.tsx#L820-L954)），不支持跟手拖动，仅由按钮/点遮罩/返回键开关。
> - **Expanded（宽屏 ≥ `720`）**：侧边栏常驻左侧（`tile` / `oneBesideSecondary`），右侧支持可拖拽调宽的 Inspector 列。

尽管手机端没有自定义推开式抽屉，但 T3 在**分栏动画防重排**与**横滑/纵滚/输入手势冲突**上有四处非常硬核的做法值得 Clio 照搬：

- **它怎么做的**：
  1. **侧栏开关动画防每帧重排**（[`AdaptiveWorkspaceLayout.tsx:780-954`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/layout/AdaptiveWorkspaceLayout.tsx#L780-L954)）：Android 展开/收起侧栏时，内容区在动画开始前的**同一帧**直接按目标宽度排好版，动画期间只做 `translateX` 与父级裁剪，绝不在动画 260 ms 内每帧改宽度重排 Markdown 文本；遮罩用独立共享值 `scrimOpacity` 淡入淡出。
  2. **水平拖拽 vs 纵向滚动的手势仲裁**：
     - 列表行左滑操作（[`thread-swipe-actions.tsx:146, 211-262`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/home/thread-swipe-actions.tsx#L211-L262)）：横向手势设 `failOffsetY = [-10, 10]`；同时包了一层 `SwipeableScrollGateProvider`，只要列表竖向拖动超过 `4 pt` 就暂时禁用行横滑，松手后 `160 ms`（有惯性滚动则 `400 ms` 兜底）才解锁。
     - 可横向滑走的 Toast（[`Toast.tsx:290-312`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/components/ui/Toast.tsx#L290-L312)）：`activeOffsetX: [-10, 10]`、`failOffsetY: [-12, 12]`，释放判定同时看位移比例和甩手速度。
     - 分隔线拖宽（[`workspace-pane-divider.tsx:34-36`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/layout/workspace-pane-divider.tsx#L34-L36)）：热区宽 `44 pt`，`activeOffsetX: [-4, 4]`、`failOffsetY: [-24, 24]`。
  3. **输入框获焦时屏蔽页面侧滑手势**（[`modules/t3-composer-editor/ios/T3ComposerEditorView.swift:74-107`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/modules/t3-composer-editor/ios/T3ComposerEditorView.swift#L74-L107)）：自定义 `ComposerBackGestureBlocker` 在编辑框为 FirstResponder 时通过 `shouldBeRequiredToFail` 拦住 `interactivePopGestureRecognizer`（含 iOS 26 全屏返回 `interactiveContentPopGestureRecognizer`），让手指在输入框里滑动选字绝不会把页面拉回去。
  4. **iOS 侧栏动画不对含玻璃祖先改透明度**（[`AdaptiveWorkspaceLayout.tsx:900-904`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/layout/AdaptiveWorkspaceLayout.tsx#L900-L904)）：注释明确指出对 UIKit 玻璃节点的祖先做 `opacity` 淡变会让重挂的顶栏玻璃失效，因此 iOS 侧栏动画保持 `opacity: 1`。
- **具体参数**：
  - 侧栏宽：`clamp(width * 0.32, 280, 380)`（Medium 原生浮层宽 `350 pt`，[`lib/layout.ts:13-14, 156-162`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/lib/layout.ts#L156-L162)）
  - 侧栏/遮罩动效：`duration: 260 ms`，`Easing.inOut(Easing.cubic)`，`ReduceMotion.System`（[`workspace-pane-animation.ts:4-8`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/layout/workspace-pane-animation.ts#L4-L8)）
  - 压暗遮罩最终透明度：纯黑 `0.32`（[`AdaptiveWorkspaceLayout.tsx:866`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/layout/AdaptiveWorkspaceLayout.tsx#L866)）
  - 横滑确认阈值：Toast 为 `|dx| > width * 0.25` 或同向 `|vx| > 800 pt/s`，收尾 `160 ms`（[`Toast.tsx:218, 299-301`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/components/ui/Toast.tsx#L299-L301)）；列表行左滑弹簧 `{ damping: 26, mass: 0.7, stiffness: 330, overshootClamping: true }`（[`thread-swipe-actions.tsx:65-70`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/home/thread-swipe-actions.tsx#L65-L70)）
- **落到 MyGo 上是什么意思**：
  - Clio 手机端坚持自设计的**推开式抽屉**（主会话整页右移 + 压暗，不改主会话宽度，天然规避重排）。用 MyGo `ui/mobile/mobile.go` 同款 `DragAxis(style.Horizontal)` + `OnPointer` 追踪跟手位移 `at`，松手交给 `ui.Spring` / `ui.Snappy`（遵循 `DESIGN.md` 第 8 节动效包阻尼比）并结合速度外推（`throw = velocity * 0.15`，如 MyGo `ui/mobile/mobile.go:199`）决定开合。
  - **手势冲突必做三条**：① 纵向滚动超过约 `4–10 pt` 时锁定本轮手势给消息列表；② 宽表格横向滚动区、代码块横向滚动区、获焦输入框区域内不启动抽屉拖拽（或只在屏幕左缘热区启动）；③ 抽屉压暗遮罩用 `0.28–0.35`（按陶土浅/深色校准），且**不对含 `glass.Glass` 的悬浮顶栏/输入框改父级透明度**，避免遮罩或动画干扰玻璃采样。

---

### 2. 震动反馈（Haptics）

- **它怎么做的**：全 App 使用 `expo-haptics`，没有滥用重震，而是按交互语义严格分成三层；最具特色的是可选的**流式出字微震**（[`threadStreamHaptics.ts:16-94`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/threads/threadStreamHaptics.ts#L16-L94)）：
  - 默认关闭，在设置页提供 `Streaming haptics` 开关（[`SettingsFollowUpRouteScreen.tsx:80-87`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/settings/SettingsFollowUpRouteScreen.tsx#L80-L87)）。
  - 仅在 `screenIsFocused && appIsActive` 时挂载订阅（[`ThreadDetailScreen.tsx:375-379`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/threads/ThreadDetailScreen.tsx#L375-L379)），后台或切页绝不震。
  - **首帧静默播种（`seeded`）**：刚点进一个正在流式输出的会话时，第一包只记下当前消息 ID 和字长，不立即震动；只有后续文本增长才触发。
  - **新消息必震 + 同消息节流**：新助手消息开始流式时立刻轻震一次；同一条消息持续吐字期间，每 `320 ms` 最多震一次，注释写得很准——「so a fast stream reads as texture rather than a buzz（让高速流读起来像细微纹理，而不是连续嗡嗡声）」。
- **具体参数与完整触发时机表**：

| 触发时机 | 震感类型（`expo-haptics`） | 关键参数 / 条件 | 依据 |
| --- | --- | --- | --- |
| 流式出字微震（可选开关） | `selectionAsync()` | 节流 `320 ms`；首帧静默；仅前台且聚焦当前会话 | `threadStreamHaptics.ts:16, 35-80` |
| 点击「回到底部」 | `selectionAsync()` | 点击释放时触发 | `ThreadDetailScreen.tsx:1576` |
| 滑块提交新档位 | `selectionAsync()` | 值真正变化时触发（松手提交） | `SliderRow.tsx:32`、`SliderRow.android.tsx:24` |
| 展开/收起工作日志、切换设置选项/队列操作 | `selectionAsync()` | 每次切换触发 | `ThreadFeed.tsx:577, 650, 1661`、`ThreadSettingsSheet.tsx:455, 495` |
| 复制文本/代码/链接 | `impactAsync(Light)`（可选 `selection`） | 与写入剪贴板并发执行，失败静默吞错 | `copyTextWithHaptic.ts:42, 55-66` |
| 会话列表多选 / 批量操作 | `impactAsync(Light)` | 选中状态变化或操作有效项时 | `useThreadListActions.ts:79-80`、`ThreadListSelectionBar.tsx:156-173` |
| 列表行左滑跨越「全滑动作」阈值 | `impactAsync(Medium)` | 拖过 `max(actionsWidth + 44, rowWidth * 0.58)` 武装瞬间 | `thread-swipe-actions.tsx:296, 484-490` |
| 拖拽排序拿起条目 / Android 长按菜单 | `impactAsync(Medium)` | 触发重排或长按呼出菜单瞬间 | `ThreadRowLayoutLanes.tsx:132`、`Menu.android.tsx:20` |
| 配对扫码、Git 操作、分享保存结果 | `notificationAsync(Success / Error)` | 异步结果返回时 | `ConnectionsNewRouteScreen.tsx:171, 195-198`、`use-vcs-action-state.ts:65-68` |

- **落到 MyGo 上是什么意思**：
  - MyGo 的 `mygo.Haptics`（`mygo/device.go:19-46`，iOS 底层直接映射到 UIKit `UISelectionFeedbackGenerator` / `UIImpactFeedbackGenerator` / `UINotificationFeedbackGenerator`，`Host.swift:613-619`）与这三层**一一对应**：`Haptics.Selection()`、`Haptics.Light()` / `Haptics.Medium()` / `Haptics.Heavy()`、`Haptics.Success()` / `Haptics.Error()`。
  - Clio 可直接沿用这份分责表，并补上 T3 没有的「推开抽屉跨过开合阈值时 `Haptics.Light()`」和「阅读滑块三档齿轮震动（`DESIGN.md` 第 3.4 节）」。若未来给 Clio 加「出字微震」开关，直接复用 `320 ms` 节流 + 首帧静默 + 仅前台当前页三条防呆规则。

---

### 3. 底部输入框（双形态增长、键盘跟随、发送/停止按钮）

#### 3.1 单行胶囊 → 多行卡片变形与防临界抖动

- **它怎么做的**（[`ComposerSurface.tsx:29-238`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/components/ComposerSurface.tsx#L29-L238)、[`ThreadComposer.tsx:494-499, 863-940, 1138-1145`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/threads/ThreadComposer.tsx#L494-L499)）：
  1. **防临界抖动（Anti-collapse-loop）**：单行态时编辑框夹在左侧「＋」和右侧按钮之间（较窄），展开成上下两行后编辑框独占整宽。若只看行数，刚好溢出单行槽的一句话在展开变宽后会重新变成 1 行，立刻缩回，造成反复抖动。T3 的解法是**只在 `!isExpanded` 时记录紧凑槽宽 `compactWidth`**，展开判定同时检查高度与宽度：
     ```ts
     const isExpanded = hasContent &&
       (contentHeight > text.lineHeight * 1.5 || (compactWidth > 0 && contentSize.width > compactWidth));
     ```
  2. **文字抬升与工具栏错峰显露**：展开时编辑框靠 `top/left/right/height` 平滑抬到上方（**刻意不用 `transform`**，因 Reanimated `transform` 超前于布局帧会造成文字与边框撕裂；右边缘直接贴到目标值避免左移过程中文字反复重换行）。下方原本被文字占用的槽位让给工具栏，工具栏设**半程延迟淡入**，等文字抬走后再现身。
  3. **玻璃外壳同步高度动画**：`ComposerSurface` 把外容器、底层 `AnimatedGlassSurface`、内容层三者绑定同一套仅动画 `originY` 和 `height` 的布局过渡，防止玻璃背景先跳到最终高度、文字慢慢追上。
  4. **仅在输入中动画**：切换会话或恢复已有草稿时 `animate = false`（[`ThreadComposer.tsx:494-499`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/threads/ThreadComposer.tsx#L494-L499)），直接一步落地，不瞎播变形动画。
- **具体参数**：
  - 变形时长：`COMPOSER_TRANSITION_DURATION_MS = 220 ms`（`ReduceMotion.System`）
  - 底部工具栏淡入：`FadeIn.delay(110).duration(110)`；附件区入场 `delay(220).duration(160)`
  - 展开态底部工具栏预留高：`EXPANDED_EDITOR_BOTTOM = 52 pt`；左右内边距 `14 pt`；外层水平边距 `12 pt`
  - 单行最小行高：`44 pt`（内编辑区最小 `36 pt`，垂直内边距按字体基线与 x-height 中线 `0.562em` 微调居中）
  - 最大高度：最多 **`4 行`**（`lineHeight * 4 + 2 * inset`），未达 4 行时 `scrollEnabled = false`，满 4 行才开启框内滚动
  - 圆角：常规 `27 pt`（iPad `31 pt`），`borderCurve: "circular"`，圆角变化随 `220 ms` 过渡

#### 3.2 键盘弹出/收起不跳动的核心处理

- **它怎么做的**（两套架构都值得看）：
  1. **正式版 `apps/mobile`**：
     - 底部输入区整体包裹在 `react-native-keyboard-controller` 的 `<KeyboardStickyView offset={{ closed: 0, opened: composerKeyboardOffset }}>` 中（[`ThreadDetailScreen.tsx:636-637, 1787-1800`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/threads/ThreadDetailScreen.tsx#L1787-L1800)），在原生/UI 线程按键盘动画帧同步位移；审批卡/提问卡最大高度用 `useReanimatedKeyboardAnimation()` 在 UI 线程同帧扣减键盘高度，杜绝压进顶栏。
     - **防收起二段跳**（[`ComposerSurface.tsx:258-285`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/components/ComposerSurface.tsx#L258-L285)）：`useComposerBottomInset()` 在键盘升降期间保持固定值（优先取窗口级安全区而非可能随 Tab 栏隐藏抖动的页面安全区），注释点破常见跳动根因：「在 `keyboardDidHide` 时才改回底边距，会让输入框先落太低，再猛地弹回安全区上方」。
     - **防高度动画与键盘位移打架**（[`ThreadDetailScreen.tsx:1797-1834`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/threads/ThreadDetailScreen.tsx#L1797-L1834)）：`KeyboardStickyView` 铺满全屏（`position: "absolute", inset: 0`）当固定坐标系宿主，内部子容器再 `bottom: controlInsets.bottom` 贴底，这样输入框长高和键盘平移不会互相顶撞。
     - **聊天下拉主动收键盘**（[`ThreadFeed.tsx:397-399, 4358-4365`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/threads/ThreadFeed.tsx#L4358-L4365)）：因为悬浮输入框挡在键盘上方，UIKit 自带的 `.interactive` 要手指划过输入框、碰到底下键盘才开始收起；T3 监听列表拖拽，键盘开着时只要往旧消息方向下滑超过 **`16 pt`** 就直接 `KeyboardController.dismiss()`。
     - **Android 切后台防状态卡死**（[`ThreadDetailScreen.tsx:525-547`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/threads/ThreadDetailScreen.tsx#L525-L547)）：App 回前台时若输入框无焦点，把键盘状态标为 suspect 暂停 sticky 位移，直到系统上报新键盘事件。
  2. **试验版 `apps/mobile-nitro`（纯 UIKit 原生方案）**：
     - [`HybridKeyboardInsetView.swift:22-74, 108-161, 245-305`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile-nitro/Modules/T3UIKit/ios/HybridKeyboardInsetView.swift#L22-L161)：放一个隐藏的 1px `tracker` 视图，约束在 `keyboardLayoutGuide.topAnchor` 与容器 `bottomAnchor` 之间（`keyboardLayoutGuide.usesBottomSafeArea = false`）。UIKit 会在键盘自己的动画块以及交互式下拉的每一帧里自动调用 `layoutSubviews()`；在里面算 `overlap = max(0, tracker.frame.height - safeAreaInsets.bottom)`，同帧给输入框设 `transform.ty = -overlap`，并把消息列表的 `contentInset.bottom` 和 `contentOffset.y` 一起推高 `delta`——**完全不经过 JS 键盘事件，彻底消灭延迟与曲线错配**。

#### 3.3 发送 / 停止按钮与干活中插话/排队

- **它怎么做的**（[`ThreadComposer.tsx:214-257, 315, 1156-1181`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/threads/ThreadComposer.tsx#L214-L257)、[`composerSendPresentation.ts:30-69`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/threads/composerSendPresentation.ts#L30-L69)、[`ComposerToolbar.tsx:298-344`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/components/ComposerToolbar.tsx#L298-L344)）：
  - **空框 + 干活中** → 显示停止按钮（`stop.fill`）；**有字（哪怕在干活中）** → 自动切换回发送按钮。
  - **干活中发消息的交互与 Clio ADR-0011 高度契合**：点一下走默认策略（`steer` 插话用 `arrow.turn.left.up` 图标，或 `queue` 排队用 `list.number` 图标）；**长按发送按钮**弹出原生 `Menu`（`shouldOpenOnLongPress`），让用户临时选「Steer now（打断当前干活）」或「Queue（等这轮说完）」或「Restart turn」。
  - **防连点 + 冲刷未提交输入法候选**（[`ThreadComposer.tsx:585-588`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/threads/ThreadComposer.tsx#L585-L588)、[`T3ComposerEditor.ios.tsx:344-354`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/native/T3ComposerEditor.ios.tsx#L344-L354)）：按线程 key 加 in-flight 锁防双击重发；发送前先调 `flushPendingInput()` 主动向原生文本视图拉一次最新状态，避免点发送瞬间 iOS 刚接受自动纠错/拼音上屏但回调还没到业务层导致少字。
  - **视觉小细节**：发送键可视化圆 `30 pt`（大号 `44 pt`），但外层 `Pressable` 触控热区始终 `44 × 44 pt`；禁用态图标用 `needsOffscreenAlphaCompositing` 整层降透明（`0.38`），避免多路径矢量图标笔画交叠处出现深色接缝。
- **落到 MyGo 上是什么意思**：
  - **关键预警（实查 MyGo `v1.0.0-beta.9` 源码）**：MyGo iOS 宿主 `mygo@v1.0.0-beta.9/internal/mobile/ios/Sources/MyGoHost/App.swift:293-325, 360-380` 监听 `keyboardWillChangeFrameNotification` 时**只读取终点高度 `keyboardFrameEndUserInfoKey`**，没有读取动画时长与曲线，直接发 `Event.resized` 给 Go；Go 侧 `mygo@v1.0.0-beta.9/ui/insets.go:39-56` 立刻把根节点 `Padding.Bottom` 一步跳到终点——**如果不处理，Clio 在 iPhone 上弹键盘时输入框会整块硬跳！**
    - **短期缓解（应用层）**：Clio 把会话页设为全屏铺底，自行读 `c.SafeArea()`，拆开「常驻底边距（静态安全区 + `8–10 pt`）」与「键盘抬升量」，对抬升量套一层 `ui.NewAnimated`（近似 iOS 键盘 `250 ms` 曲线）并在收起时保持底边距恒定；同时在消息列表下行拖超 `16 pt` 时主动失焦收键盘。
    - **长期根治（推 MyGo 上游）**：给 MyGo `App.swift` 补齐 `keyboardAnimationDurationUserInfoKey` + `keyboardAnimationCurveUserInfoKey` 透传，或参考 `HybridKeyboardInsetView.swift` 在 iOS 宿主层通过 `keyboardLayoutGuide` / `CADisplayLink` 逐帧回传实时键盘高度。
  - 输入框变形可直接按 Clio `DESIGN.md` 第 6.1 节的双字号定宽判据（天然无抖动）+ T3 的 **`220 ms` 同步变形 + 工具栏半程（`110 ms`）错峰淡入 + 长按发送键切「插话/排队」菜单**来落；发消息前确保读 MyGo `TextArea` 当前真实文本并加提交锁。

---

### 4. 流式出字与自动滚动

- **它怎么做的**：
  1. **列表跟底策略**（[`ThreadFeed.tsx:4975-5073`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/threads/ThreadFeed.tsx#L4975-L5073)、[`threadFeedEndFollow.ts:1-8`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/threads/threadFeedEndFollow.ts#L1-L8)）：
     - 使用 `<KeyboardAwareLegendList>`，开启 `alignItemsAtEnd`、`initialScrollAtEnd`、`maintainVisibleContentPosition` 和 `maintainScrollAtEnd: { animated: false, on: { dataChange: true, itemLayout: true, layout: true } }`——注意流式增长跟底**关闭平滑动画（`animated: false`）**，每一批增量直接贴底，避免连续平滑滚互相追尾产生晃动。
     - **`maintainScrollAtEndThreshold = 0`**：只在用户真正滚回最底端时才重新激活自动跟底，防止用户往上翻看或拉加载历史时被强行吸回底部。
     - **停止跟底的三种触发**：① 用户手指上滑自然脱离底部；② 展开消息里的工作日志折叠块时调用 `preserveDisclosurePosition` 主动 `cancelScroll()` + `anchorVisibleContent({ key })` 把点击行钉在原位（[`ThreadFeed.tsx:4538-4544`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/threads/ThreadFeed.tsx#L4538-L4544)）；③ Android 长按文本超过 `400 ms` 进入选字时立即取消跟底并钉住锚点，防流式滚动把选中的行滚走回收（[`ThreadDetailScreen.tsx:441, 1591-1614`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/threads/ThreadDetailScreen.tsx#L1591-L1614)）。
  2. **首次打开防乱跳（`settling` 遮罩）**（[`ThreadFeed.tsx:4070-4088, 4978, 5039-5046`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/threads/ThreadFeed.tsx#L4070-L4088)）：打开长会话时，虚拟列表按估算高度跳到底后再测量真实行高常会差出几百 pt；T3 在 `settling` 期间先把列表 `opacity: 0`（且强制上报 `isAtEnd = true`，不闪现「回到底部」按钮），直到 `distanceFromEnd <= 2` 或用户离开底部才显出，外加 `1000 ms` 定时器兜底永不白屏。
  3. **重排阅读锚点（Reflow Anchor）**（[`thread-feed-scroll-position.ts:37-63`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/threads/thread-feed-scroll-position.ts#L37-L63)、[`ThreadFeed.tsx:4580-4621, 4787-4821`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/threads/ThreadFeed.tsx#L4580-L4621)）：当屏宽、字号等改变导致行高重排，且用户不在首尾时，记下当前阅读线落在该行的比例 `ratio = (readingLine - position) / size`，等该行重新测量后一帧内把滚动偏移无动画修正为 `position + rowTopOffset + ratio * (newSize - oldSize)`，正在看的那一行几乎纹丝不动（TTL `1000 ms`，用户一拖动即清空）。
  4. **「回到底部」按钮**（[`floating-working-control.tsx:29-44, 114-164, 323-398`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/threads/floating-working-control.tsx#L114-L164)、[`ThreadDetailScreen.tsx:1575-1582`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/threads/ThreadDetailScreen.tsx#L1575-L1582)）：
     - 放在**输入框正上方水平居中**，距输入框顶缘约 `8 pt`（`CONTROL_GAP = 8`），随输入框和上方弹窗实时上抬（`lift` 共享值）。
     - 按钮本身为 `44 × 44 pt` 正圆（`chevron.down`）；若同时存在工作状态胶囊，两者并排且通过 `separationProgress`（`240 ms`，`Easing.out(Easing.cubic)`）从中心丝滑分开/合并。
     - **必须在松手（`onPress`）触发，不能在 `onPressIn` 触发**：因为点了它会立刻把自己卸载，按下瞬间卸载会打断触摸响应链，导致下一秒点发送键丢点击。点击后触发 `Haptics.selectionAsync()`，平滑滚到底且**不收起键盘**（`closeKeyboard: false`）。
     - `apps/mobile` 依赖 LegendList 的 `isAtEnd / isFollowingEnd` 显隐按钮（具体像素阈值由 `@legendapp/list` 内部控制，仓库源码内未硬编码，属「未确认」）；`apps/mobile-nitro` 在 [`HybridKeyboardInsetView.swift:307-341`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile-nitro/Modules/T3UIKit/ios/HybridKeyboardInsetView.swift#L307-L341) 则明确写死：**离底超过 `320 pt` 才显示**，按钮 `40 × 40 pt`，淡入 `180 ms`、淡出 `120 ms`。
  5. **底部留白动态跟踪输入框高度**（[`ThreadDetailScreen.tsx:1178-1184, 1296-1311`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/threads/ThreadDetailScreen.tsx#L1296-L1311)）：输入框每次布局变化把最新高度写入 UI 线程共享值 `combinedContentInsetEndAdjustment`（含末条间隙 `FEED_END_GAP = 12 pt` 与悬浮条高度），流式末尾始终正好露在输入框上方。
  6. **流式文本渲染本身**：T3 并没有逐字淡入或缓冲节奏，而是由 `EnrichedMarkdownText` 原生组件随增量更新直接重绘（[`HighlightedCodeBlock.tsx:49`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/native/HighlightedCodeBlock.tsx#L49) 明确注释 `streamingAnimation` 从未启用）。
- **落到 MyGo 上是什么意思**：
  - MyGo 的 `ui.List` 已经原生内置整套跟底原语（`mygo@v1.0.0-beta.9/ui/list.go:732-789`）：
    - `FollowEnd()`：开场在底，新增行或行变高时自动跟底；用户上滑即停跟，滚回底即续跟；
    - `HoldPlace()`：直接对应 T3 的 `preserveDisclosurePosition`，用户展开思考/工具足迹或长按选字时调一下，就能把当前行钉住不跑；
    - `AtEnd()`：响应式 Signal，驱动居中的「回到底部」圆钮显隐（建议学 `mobile-nitro` 加一层迟滞阈值，例如离底超 `240–320 pt` 再显现，避免刚微晃 2 pt 就闪出按钮）；
    - `ScrollToEnd()`：点击回到底部并重挂跟底，同样保持键盘不收起 + `mygo.Haptics.Selection()`。
  - 流式出字视觉继续坚持 Clio 既定的 MyGo `markdown.Stream` + `Reveal`（`ink_seep` 墨迹渗出），不要学 T3 直接生硬吐块。

---

### 5. 设置「外观」页：文字大小滑块与刻度

- **它怎么做的**：
  - **滑块控件本质上是系统原生控件桥接**，而非自己手画滑块：
    - **iOS**（[`SliderRow.tsx:1, 44-76`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/components/ui/SliderRow.tsx#L44-L76)）：用 `@expo/ui/swift-ui` 的原生 SwiftUI `<Slider min max step value ...>`，在 iOS 26 上系统自动给出**白胶囊按住变折射玻璃透镜 + 刻度点**！
    - **Android**（[`SliderRow.android.tsx:1, 52-74`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/components/ui/SliderRow.android.tsx#L52-L74)）：用 `@expo/ui/jetpack-compose` 的原生 Material 3 `<Slider steps={...}>`，自动带离散刻度圆点。
  - **视觉排布**（[`TextAppearanceSection.tsx:102-142`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/settings/appearance/sections/TextAppearanceSection.tsx#L102-L142)、[`FontSizeSliderRow.tsx:4-14`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/settings/appearance/components/FontSizeSliderRow.tsx#L4-L14)、[`AppearancePreviews.tsx:16-35`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/settings/appearance/components/AppearancePreviews.tsx#L16-L35)）：
    - 每个设置分组顶部先放一块实时示例预览卡片（文字预览、终端预览、代码预览各自独立），底下发丝线分隔，再接滑块行。
    - 滑块行两层：上排「图标 + 标题 + 右侧当前字号 `16 pt`（静音中性色）」；下排「左小字图标 `textformat.size.smaller`（`15 pt`）+ 原生滑块（高 `44 pt` / Android `48 dp`）+ 右大字图标 `textformat.size.larger`（`22 pt`）」。
  - **等比例排版联动公式**（[`appearancePreferences.ts:10-18, 85-93, 146-189`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/lib/appearancePreferences.ts#L146-L189)）：以 `baseFontSize` 为基准算出 `scale = baseFontSize / 16`，统一派生正文行高、H1–H6 标题、代码块字号与终端字号（且支持终端/代码单独覆盖，未覆盖时随正文字号联动）。
  - **无障碍兼容细节**（[`SliderRow.tsx:60-64`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/components/ui/SliderRow.tsx#L60-L64)）：区分触摸拖拽与 VoiceOver 步进——VoiceOver 调节不会触发 `onEditingChanged(true)`，所以在 `!editing.current` 分支立刻提交。
  - **注意点（不建议照搬的部分）**：T3 在手指拖动中只把值记进 `draft.current`，**直到松手（`onEditingChanged(false)`）才调用 `onChange`、刷新预览和发 `selectionAsync()`**（原因见第三部分）。
- **具体参数**：
  - 正文字号范围：`11–22 pt`，默认 `16 pt`（行高 `23 pt`），步长 `1 pt`（共 12 档）
  - 代码字号范围：`8–18 pt`，步长 `1 pt`；行号与行高随 `scale` 联动，最小行号 `8 pt`、最小行高 `14 pt`
  - 禁用态透明度：`0.45`
- **落到 MyGo 上是什么意思**：
  - `DESIGN.md` 第 3.4 节已经明确 Clio 自绘阅读滑块（借鉴 MyGo `ui.Slider` 的 `150 ms` 玻璃透镜变形，放大触控圆钮为 `36 × 24 pt`、加 `4 pt` 推荐档圆点、`6 pt` 磁吸与三档齿轮震动），以保证 iPhone 与 Windows 外观一致。
  - 从 T3 可借两处思路：① 标题行「左名 + 右中性色数值」+ 轨道两端「小/大字形标识」的清晰信息排布；② **把「拖动期本地预览 Signal」和「松手后持久化 + 通知其他页重排」拆开**——既做到 Clio 要求的拖动实时重排预览，又避免像 T3 担心的那样拖动期间把后台隐藏的会话列表全量重排卡掉帧。

---

### 6. 玻璃效果（iOS 26 Liquid Glass）与滚动边缘

- **它怎么做的**：封装了统一组件 `GlassSurface`（[`GlassSurface.tsx:36-102`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/components/ui/GlassSurface.tsx#L36-L102)）与降级组件 `GlassBackdrop`（[`GlassBackdrop.tsx:7-33`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/components/ui/GlassBackdrop.tsx#L7-L33)）：
  - **能力探测与三级降级**：iOS 26+（`isGlassEffectAPIAvailable()`）用 `expo-glass-effect` 的原生 `GlassView`（`glassEffectStyle="regular"`）；旧版 iOS 降级为 `expo-blur` 的 `BlurView(intensity: 80)` + 半透底色；Android 降级为不透明纯色 `themeColorWithAlpha(color, 1)` + 细描边。
  - **完整使用位置清单**：

| 使用位置 | 实现方式与关键细节 | 依据 |
| --- | --- | --- |
| **底部输入框** | `AnimatedGlassSurface`（`chrome="none"`, `tintColor="transparent"`, `glassEffectStyle="regular"`）+ 外加柔和投影 `shadow-[0_6px_28px]`（浅黑 `0.15` / 深黑 `0.35`）+ 底层线性渐隐垫底（`from-screen/0 via-screen/60 to-screen/90`） | `ComposerSurface.tsx:204-227`、`ThreadComposer.tsx:803-809` |
| **悬浮状态胶囊 + 回到底部圆钮** | 放进同一个 **`GlassContainer(spacing: 12)`**，两块 `AnimatedGlassView`（`isInteractive`），回到底部圆钮用 `glassEffectStyle={{ style: show ? "regular" : "none", animate: true }}` 做液态玻璃融合/析出动画 | `floating-working-control.tsx:32, 323-355` |
| **顶部导航栏 + 按钮** | 透明顶栏 `headerTransparent: true` + `scrollEdgeEffects`（`top: "automatic"`，`bottom/left/right: "hidden"`）柔化滚到顶栏底下的对话文字；顶栏图标保持原生共享玻璃胶囊（不把每个按钮包成单独 `GlassView` 避免画出双层细胶囊） | `glass-header-options.ts:13-26`、`scrollEdgeEffects.ts:11-33`、`native-glass-header-items.ts:11-28` |
| **Toast 通知** | `GlassSurface`（iOS 圆角 `28 pt`、深色 `chrome="none"`、`tintColor={null}` 保留系统原生材质色、外挂 `blurRadius: 8` 柔和投影） | `Toast.tsx:65, 85-91, 166-181` |
| **命令面板 / 下拉补全 / 多选浮栏 / 提示卡 / 终端浮条 / 设备预览控制条** | 均复用 `GlassSurface`（默认圆角 `MOBILE_SHAPE.glass = 32 pt`，投影 `offsetY: 14, radius: 28`，浅色透明 `0.08` / 深色 `0.22`） | `GlassSurface.tsx:53-61`、`designTokens.ts:4`、`CommandPalette.tsx:726`、`ComposerCommandPopover.tsx:105`、`ThreadListSelectionBar.tsx:540` |
| **扫码框挖空毛玻璃** | 自研原生 `T3FrostedCutoutView.swift`：单个 `UIVisualEffectView` + `evenOdd` 镂空遮罩，避免四块拼接模糊出现接缝 | `T3FrostedCutoutView.swift:4-48` |

  - **T3 踩出来的 4 条 Liquid Glass 实战坑位**：
    1. **交互式玻璃别加 `overflow: hidden`**：`clipsToBounds` 会把 UIKit 按压时向外扩散的交互式玻璃高光边缘裁断（[`floating-working-control.tsx:329`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/threads/floating-working-control.tsx#L329)）。
    2. **容器展开/变高时玻璃层必须逐帧跟着变**：只给内容加布局动画，玻璃背景会一帧跳到最终大小（[`Toast.tsx:231-249`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/components/ui/Toast.tsx#L231-L249)、[`ComposerSurface.tsx:202-235`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/components/ComposerSurface.tsx#L202-L235)）。
    3. **移动宿主上首次挂载玻璃可能丢模糊**：`SwipeableToast` 入场位移动画结束后通过切 `key` 重挂一次 `GlassSurface` 才稳妥装上模糊（[`Toast.tsx:267-279`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/components/ui/Toast.tsx#L267-L279)）。
    4. **滚到顶栏底下的 `scrollEdgeEffects` 必须能采到实色底**：`mobile-nitro` 记录到，若列表本身背景透明，UIKit 滚动边缘会退化成生硬色带，需继承父级画布底色（[`HybridKeyboardInsetView.swift:225-243`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile-nitro/Modules/T3UIKit/ios/HybridKeyboardInsetView.swift#L225-L243)）。
- **落到 MyGo 上是什么意思**：
  - MyGo `plugins/glass` 的能力几乎覆盖了 T3 的全部玻璃模式，且全平台统一由 Metal / D3D / GLSL 着色器绘制（自动处理「降低透明度」降级）：
    - 顶部三件套与底部输入框用 `glass.Glass{Style: glass.Regular, Tint: ...}` + 顶部 `glass.ScrollEdge{}`（已在 `DESIGN.md` 第 6.2–6.3 节定案）；
    - 如果 Clio 未来在输入框上方并排出现多个悬浮玻璃胶囊（例如「回到底部」+ 某临时状态胶囊），可以直接用 **`glass.NewGroup(glass.Group{Radius: 20, Merge: 24})`** 实现与 T3 `GlassContainer(spacing: 12)` 完全一致的液态融合效果（`mygo@v1.0.0-beta.9/plugins/glass/group.go:13-41`）；
    - 底部输入框后方加一层柔和画布渐隐（或 `glass.Blur` 渐进遮罩），能像 T3 那样明显提升半透玻璃上文字的可读性。

---

### 7. 性能做法（长对话列表虚拟化、Markdown 渲染、重渲染控制）

- **它怎么做的**：
  1. **长对话虚拟化（`@legendapp/list`）**（[`ThreadFeed.tsx:4975-5038`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/threads/ThreadFeed.tsx#L4975-L5038)、[`thread-feed-item-size.ts:4-21`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/threads/thread-feed-item-size.ts#L4-L21)）：
     - `drawDistance={500}`、`estimatedItemSize={180}`、首次渲染前注入已知 `estimatedListSize` 减少首帧二次测量；
     - `getItemType` 按行形态细分成 6+ 种复用池（`run-fold`、`message:user`、`message:assistant`、`message:assistant-progress`、`message:compaction` 等），减少节点回收重建；
     - `getFixedItemSize` 只给真正定高的折叠行返回固定值（`42 pt` / `28 pt`），正文消息一律返回 `undefined` 让列表真实测量，杜绝截断或重叠；
     - 超过 `3000 ms` 之前的历史消息不再播入场动画（`FRESH_ENTRY_WINDOW_MS = 3_000`，[`ThreadFeed.tsx:419-423`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/threads/ThreadFeed.tsx#L419-L423)），防止虚拟列表滚回旧消息重挂时满屏乱淡入。
  2. **原生 Markdown + 原生词法高亮**（[`EnrichedMarkdownText.tsx:182-233, 398-425`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/native/EnrichedMarkdownText.tsx#L398-L425)、[`apps/mobile/deps/README.md:17-19`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/deps/README.md#L17-L19)）：
     - 不用 JS 拼 React 组件树渲染 Markdown，而是用自维护 fork 的 `react-native-enriched-markdown`（C++ `md4c` 解析 + 原生 CoreText/TextView 排版），并在 fork 里专门补了 **iOS 流式内存上限、代码块平铺绘制（tiled code blocks）、原生整段选字与 Copy as Markdown**；
     - 流式出字时故意让自定义代码/图片 `renderers` 只依赖稳定的 `baseMarkdownStyle`，不依赖随流变化的 `linkVariants`，避免流式每跳一个字就把已渲染好的代码块全拆了重建；
     - 额外自研 C++ 词法高亮模块 `modules/t3-highlights`（包装 `@pierre/highlights` 编译为原生 C，`-O2`）与原生 Diff 视图 `modules/t3-review-diff`（按可见行范围增量高亮）。
  3. **把高频动画从状态树里彻底剥离**：
     - 输入框高度动画期间，每帧只更新 UI 线程的 `contentInsetEndAdjustment` 驱动列表底距，对 React state `composerHeight` 做 `220 ms` 静默防抖，避免动画 220 ms 内整页每帧重渲染（[`ThreadDetailScreen.tsx:619-630`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/threads/ThreadDetailScreen.tsx#L619-L630)）；
     - 扫光动效（Shimmer）不用 60fps 持续动画，而是用**12 步定时步进 + 间歇停顿**（扫 `1350 ms` 分 12 步、每步 `112.5 ms`，停顿 `1450 ms` 期间零重绘，[`work-shimmer-steps.ts:1-21`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/threads/work-shimmer-steps.ts#L1-L21)）；
     - 写单测 [`reactCompilerCoverage.test.ts:169-206`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/reactCompilerCoverage.test.ts#L169-L206) 强制校验全库 React Compiler 覆盖率（bailout 白名单仅 7 个文件），并专门断言 `deriveThreadFeedPresentation` 在编译后走了缓存分支。
- **落到 MyGo 上是什么意思**：
  - 长对话列表必须用 MyGo `ui.List` 虚拟列表（`mygo@v1.0.0-beta.9/ui/virtual.go:12-28`，天然按行键锚定、不重建可视外节点），并给「已结束的旧消息」和「正在流式输出的新消息」区分渲染策略（旧消息静态缓存、仅最近 `3 s` 内新消息播 `message_enter` 入场动画，防止回收重挂时闪动）。
  - 流式出字时，MyGo `ui/markdown` 已是原生排版（无 JS 桥接开销），但要注意：**不要把输入框每帧高度写进触发整页重建的 Signal**；像工作状态呼吸、计时器、扫光这类周期性重绘，优先用 MyGo `Painter.RepaintAfter(d)`（`mygo@v1.0.0-beta.9/ui/animate.go:43-68`）按需步进重绘且滚出可视区自动停帧，省电不掉帧。

---

### 8. 其他做得特别好的细节

1. **弹底部设置 Sheet 时的键盘接力恢复**（[`use-thread-settings-sheet-presentation.ts:13-138`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/threads/use-thread-settings-sheet-presentation.ts#L13-L138)）：
   - 键盘开着时点开底部 Sheet，先触发键盘收起并 `blur()`，**下一帧**再弹 Sheet 让两段过渡重叠；Sheet 关闭时若之前键盘开着，在 `300 ms` 重叠窗口或原生 `finishTransitioning` 后自动重试聚焦（最多 20 次、每 `50 ms` 一次），同时保持输入框形态不收瘪。
   - **落到 MyGo**：Clio 点「＋」选附件或开当前会话设置后回来时，记录离开前的聚焦态，用同类状态机在浮层关完后平滑恢复焦点。
2. **离开会话切走再回来，精确还原上次读到的行与行内偏移**（[`ThreadDetailScreen.tsx:587-608`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/threads/ThreadDetailScreen.tsx#L587-L608)）：
   - 离开时若在底端则记 `undefined`（回来自动跟底），否则记 `{ rowId, offsetWithinRow, scrollOffset }`。MyGo `ui.ScrollState`（`mygo@v1.0.0-beta.9/ui/scrollstate.go:27-32`）天生内置 `rowPlace` 行级记忆，为每个会话缓存一个 `*ui.ScrollState` 即可零成本获得同等体验。
3. **粘贴超长文本自动转为附件**（[`ThreadComposer.tsx:1000-1065`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/threads/ThreadComposer.tsx#L1000-L1065)）：
   - 粘贴文本字节数超过阈值（或将撑爆单条输入上限）时自动转成文本附件芯片，避免几万字把多行输入框撑卡。Clio 后续支持长文本/日志粘贴时非常值得借鉴。
4. **全套动效统一接入系统「减弱动态效果」**：
   - 几乎每一处 `withTiming`、`FadeIn`、`LinearTransition`、`scrollToEnd` 都显式传入 `ReduceMotion.System` 或判断 `useReducedMotion()`，与 Clio `DESIGN.md` 第 8.1 节「无障碍必降级」完全一致（对应 MyGo `Painter.ReduceMotion()`）。
5. **动效时长克制统一**（[`designTokens.ts:7-11`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/lib/designTokens.ts#L7-L11)）：
   - 全局基础时长三档极简：`adjust = 120 ms`、`enter = 200 ms`、`exit = 150 ms`（折叠 `180 ms`、输入框变形 `220 ms`、面板 `260 ms`），全部落在 `120–260 ms` 的干脆区间，没有拖泥带水的慢动画。

---

## 三、不建议学的（做得一般或不适合 Clio 的地方）

1. **iPhone 端用「多 Tab 栏 + 压栈」替代推开式会话抽屉**（`WorkspaceNativeTabs.ios.tsx`、`createWorkspaceStackNavigator.ios.tsx`）：
   - T3 是面向开发者的多模块控制面（Chats / Pull Requests / Issues / Workflows / Usage / Settings），多 Tab 栏顺理成章；Clio 是专注「阅读与对话」的个人 AI 客户端，顶栏玻璃三件套 + 推开式侧边抽屉比底部常驻 Tab 栏更安静、阅读视野更完整，**不要学 T3 加底部 Tab 栏**。
2. **字号滑块拖动时不实时更新预览，松手才提交和震动**（[`SliderRow.tsx:23-34, 60-70`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/components/ui/SliderRow.tsx#L23-L34)）：
   - T3 因为调整字号会全局修改 Uniwind CSS 变量、触发整个导航栈重排，只能被迫延迟到松手提交；导致用户拖动滑块时眼睛盯着预览文本却一动不动，体验打折。Clio 的「阅读」设置页按 `DESIGN.md` 第 3.4 节要求必须**拖动中实时重排预览 + 逐档/推荐档磁吸三档齿轮震动**，不能照搬 T3 的松手提交做法。
3. **流式出字完全不做柔和显露（直接整块增量刷出）**（[`HighlightedCodeBlock.tsx:49`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/native/HighlightedCodeBlock.tsx#L49)）：
   - T3 刻意关掉 `streamingAnimation`，偏工具日志感，在模型突发吐字时观感偏硬；不符合 Clio 陶土纸面「墨迹渗出」的阅读气质，Clio 应坚持 MyGo `markdown.Stream` + `Reveal` 路线。
4. **输入框控件偏拥挤、上限仅 4 行且无全屏展开、停止键用醒目红底**（[`ThreadComposer.tsx:1132-1182`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/threads/ThreadComposer.tsx#L1132-L1182)、[`ComposerSurface.tsx:64`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/components/ComposerSurface.tsx#L64)）：
   - T3 底栏常驻附件、模型、压缩、语音、发送/红底停止键，写长提示词时只能困在 4 行高度里滚动；Clio 坚持「无语音、单点陶土墨色主按钮（有审批卡时停止键自动退为柔和环框态）、手机上限 5 行 + 超长全屏展开按钮」，克制感和长文编辑体验都更好。
5. **悬浮状态栏与多卡片叠加的高信息密度**（[`floating-working-control.tsx:208-312`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/threads/floating-working-control.tsx#L208-L312)、[`ThreadDetailScreen.tsx:1888-2068`](https://github.com/pingdotgg/t3code/blob/6b1005d8b9e6224c238577f721e1f7f5cff86ebc/apps/mobile/src/features/threads/ThreadDetailScreen.tsx#L1888-L2068)）：
   - T3 的悬浮胶囊同时塞入状态、扩展状态、子代理、队列、设备预览、浏览器预览，输入框上方还会叠审批卡、提问卡、配额卡、队列编辑横幅等十余种卡片；属于重度 IDE 代理控制面形态，Clio 应坚守「纸面为先、同屏克制焦点」原则，把工作进度收束在落笔处的粒子球与简明状态行里。
6. **高维护成本的平台碎片化与巨型单文件架构**：
   - T3 手机端背负 12 个自研原生模块 + 2 个上游重度 fork + iPhone / iPad / Android / 折叠屏 Duo 四套布局与特判，单个 `ThreadFeed.tsx` 超过 5200 行、`ThreadDetailScreen.tsx` 超过 2200 行。Clio 使用 Go + MyGo 单一 UI 栈覆盖 iPhone 和 Windows，切忌把平台差异写成网状条件分支，应把差异压在主题变量、动效包和极少量窗口宿主能力上。
