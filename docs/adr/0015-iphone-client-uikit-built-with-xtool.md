# iPhone 客户端：UIKit 加 SwiftUI，在 WSL 里用 xtool 编

好看顺滑只取决于手机端，人味和数据都在大脑里（ADR-0014）。所以手机端用最原生的技术，只负责显示和输入，换手机、换客户端都不丢东西。

## 技术

- 聊天列表、正文、侧边栏这些要顺滑的地方用 UIKit；设置这类静态页面用 SwiftUI；用系统自带的 Liquid Glass 材质。
- 最低系统版本 iOS 26，因为语音输入要用 SpeechAnalyzer。
- 工程用 SwiftPM 组织，不依赖 Xcode 工程文件，没有 Mac 也能编。
- 聊天列表和正文搬旧 Clio 的 ChatListUIKit：UICollectionView 列表，滚动手感改编自 Telegram，正文用旧 Clio 自己的 CoreText 分块绘制，不用系统文字控件。
- 手机上只留一份随时可丢的缓存（GRDB），用来秒开和离线翻看，数据以大脑为准。
- 和大脑之间的通信格式由大脑的 Zod 定义生成 JSON Schema，再用 quicktype 生成 Swift 类型，以后的 Windows 客户端用同一份。
- 内嵌官方 libtailscale 连回家里，只在 App 打开时连着（ADR-0006）。App 关着时的提醒靠本地通知和 Telegram。
- 正文里能直接点的按钮、图表和隔离的小应用见 ADR-0018。

## 编译和出包

- 在 WSL 里用 xtool 编译 SwiftPM 工程，出 .ipa；libtailscale 也在同一个环境里交叉编译成 iOS 用的库。
- 用主人现有的签名证书和描述文件在本机签名，签名脚本只读使用证书目录，证书内容不打印；再通过数据线装到手机上。
- 退路：xtool 编不了某个依赖或 libtailscale 时，用 GitHub Actions 的 macOS 机器编译（公开仓库免费），出未签名的 IPA，下载回来在本机签名。
- 检查：iPhone 端在 WSL 里跑能跑的单元测试；涉及界面的改动装到真机上记录帧率，120Hz 下几乎每帧在 8.3 毫秒内才合并。

## Considered Options

- **继续用 MyGo（ADR-0007）**：一套 Go 代码覆盖手机和电脑。但大脑已不需要编进手机，MyGo 还在 beta、要靠临时 fork 才能在 Linux 上编 iOS，界面手感也受限于它。
- **全用 SwiftUI**：写起来快，但长聊天列表和流式出字的顺滑度不如 UIKit，旧 Clio 的教训是正文要自己分块绘制。
- **Flutter 或 React Native**：iPhone 和以后的 Windows 能共用界面代码，但离系统原生的手感和材质远一层，方案选了最原生的做法。
- **只在 GitHub Actions 的 Mac 上编**：最省事，但每次改动都要等云端，真机反馈慢，所以只当退路。

## Consequences

- iOS 部分包含改编自 Telegram 的代码，必须保持 GPL-3.0，公开时带上各方的版权声明。
- 以后做 Windows 要另写一个外壳，第二期再用同一个样例比较几种技术。大脑和通信格式不用改，侧边栏的电脑版布局现在就按两端共用来定。
- 表格、代码块、公式如果旧 Clio 的绘制不够好，就用 MarkdownView（MIT）补。用哪一套，第 0 步实测对比后再定，**待定**。
- 最低 iOS 26 意味着旧系统的手机用不了，第 0 步要先确认主人的手机已是 iOS 26。

## 来源

- [xtool-org/xtool](https://github.com/xtool-org/xtool)
- [tailscale/libtailscale](https://github.com/tailscale/libtailscale)（BSD-3-Clause）
