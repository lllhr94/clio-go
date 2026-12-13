# iPhone 客户端：UIKit 加 SwiftUI，在 Windows 的 WSL 链路里编

好看顺滑只取决于手机端，人味和数据都在大脑里（ADR-0014）。所以手机端用最原生的技术，只负责显示和输入，换手机、换客户端都不丢东西。

## 技术

- 聊天列表、正文、侧边栏这些要顺滑的地方用 UIKit；设置这类静态页面用 SwiftUI；用系统自带的 Liquid Glass 材质。
- 最低系统版本 iOS 26，因为语音输入要用 SpeechAnalyzer。
- 工程用 SwiftPM 组织，代码放 Swift 包里，外面只套一个很薄的 App 工程，方便 Xcode 和命令行都能编。
- 聊天列表和正文搬旧 Clio 的 ChatListUIKit：UICollectionView 列表，滚动手感改编自 Telegram，正文用旧 Clio 自己的 CoreText 分块绘制，不用系统文字控件。
- 手机上只留一份随时可丢的缓存（GRDB），用来秒开和离线翻看，数据以大脑为准。
- 和大脑之间的通信格式由大脑的 Zod 定义生成 JSON Schema，再用 quicktype 生成 Swift 类型，以后的 Windows 客户端用同一份。
- 内嵌官方 libtailscale 连回家里，只在 App 打开时连着（ADR-0006）。App 关着时的提醒，第一期用自建 ntfy，只写「有一件事」，详情打开 App 后经自家网络取（ADR-0022）。
- 正文里能直接点的按钮、图表和隔离的小应用见 ADR-0018。

## 编译和出包

- 主线是主人 Windows 电脑上现成的免 Mac 链路，老 Swift 版 Clio 一直这样出包：独立的 WSL2 里装着 Xcode 27.2 的 Darwin SDK（经 xtool / sweetpad 导入），XcodeGen 生成工程，Swift 编译，rcodesign 签名，再装到主人的 iPhone 上并自动截图。统一入口是 `E:\AI\开发环境\clio-local.ps1`，用法见同目录的 `LOCAL_CI_GUIDE.md`。每次都要传 `-SourceDir <仓库或 worktree>`，它只读同步到 WSL，不改仓库。
  - `check` 约 4 秒；`build -Config Debug` 约 20 秒出未签名 IPA；`device-shot` 约 35 秒编译、签名、装机、截图；`test-build` 编测试代码。
  - 装机用独立的测试 Bundle ID，不覆盖手机上原有的 App。
  - `E:\AI\开发环境\` 只读，不改脚本和证书。证书不打印、不进仓库；签名工具的输出里有证书持有人姓名，不转述。真机截图里有个人信息，只看不提交。
- libtailscale 也走这条链路编成 iOS 用的库。
- 家里的 Mac mini（ADR-0023）到了以后，Xcode 只在要用模拟器、Instruments 量帧、界面测试时才用；不是出包的前提。
- 检查：涉及界面的改动先用 `device-shot` 在真机上看图；量帧要用 Mac 上的 Instruments，120Hz 下几乎每帧在 8.3 毫秒内才合并。
- 退路：GitHub Actions 的 macOS 机器出未签名 IPA，只在本机链路坏掉时用。

## Considered Options

- **继续用 MyGo（ADR-0007）**：一套 Go 代码覆盖手机和电脑。但大脑已不需要编进手机，MyGo 还在 beta、要靠临时 fork 才能在 Linux 上编 iOS，界面手感也受限于它。
- **全用 SwiftUI**：写起来快，但长聊天列表和流式出字的顺滑度不如 UIKit，旧 Clio 的教训是正文要自己分块绘制。
- **Flutter 或 React Native**：iPhone 和以后的 Windows 能共用界面代码，但离系统原生的手感和材质远一层，方案选了最原生的做法。
- **只在 Mac mini 上用 Xcode 编**：有模拟器和 Instruments，但要等 Mac 到货，而 WSL 链路已经能编译、签名、装真机、自动截图，老 Clio 一直这样用。Mac 上的 Xcode 只作补充。
- **只在 GitHub Actions 的 Mac 上编**：每次改动都要等云端，真机反馈慢，只当退路。

## Consequences

- iOS 部分包含改编自 Telegram 的代码，必须保持 GPL-3.0，公开时带上各方的版权声明。
- 以后做 Windows 要另写一个外壳，第二期再用同一个样例比较几种技术。大脑和通信格式不用改，侧边栏的电脑版布局现在就按两端共用来定。
- 表格、代码块、公式如果旧 Clio 的绘制不够好，就用 MarkdownView（MIT）补。用哪一套，第 0 步实测对比后再定，**待定**。
- 最低 iOS 26 意味着旧系统的手机用不了，第 0 步要先确认主人的手机已是 iOS 26。

## 来源

- [xtool-org/xtool](https://github.com/xtool-org/xtool)（WSL 链路导入 SDK 时用到）
- [tailscale/libtailscale](https://github.com/tailscale/libtailscale)（BSD-3-Clause）
