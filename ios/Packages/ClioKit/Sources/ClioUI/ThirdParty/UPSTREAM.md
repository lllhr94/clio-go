# 第三方代码来源（GPL）

这个目录里的代码改编自 Telegram-iOS，经旧版 Swift Clio（`F:\work\Antigravity\Clio`，只读）带过来。Telegram-iOS 是 GPL-2.0-or-later，Clio 保持 GPL-3.0（见仓库根目录 `LICENSE`）。不引入 Telegram 的名字、图标、素材或依赖库。

| 本仓库文件 | 上游（Telegram-iOS `24638bc69bd083981b178dd1e7f921eebbf7fc46`） | 改动 |
|---|---|---|
| `TextRevealController.swift` | `submodules/TelegramUI/Components/StreamingTextReveal/Sources/TextRevealController.swift` | 逐字照搬，只在文件头加了来源说明 |
| `ClioScrollPhysics.swift` | `submodules/TelegramUI/Components/CoreList/CoreListDemo/ScrollPhysics/ReleaseDecision.swift`、`Deceleration.swift`、`Transition/CoreListSpringAnimation.swift` | 旧 Clio 的改编版原样搬来（连续快速甩动加速、减速落点、3 倍屏边界吸附、平滑跳转弹簧），只在文件头加了来源说明 |

旧 Clio 里这两份的完整对照记录在它的 `App/Sources/Reading/ThirdParty/TelegramReveal/UPSTREAM.md`。
