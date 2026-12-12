# Flutter 阅读小样

和仓库根目录的 MyGo 阅读小样做同一件事：用模拟模型流式写出同一份约 5,000 字的长文（`assets/reading-sample.md` 是 `testdata/reading-sample.md` 的副本），里面有代码块、十列宽表格、图表卡、图卡和文件卡。目的是在同一台 iPhone 上把两个小样放在一起比手感，再决定界面层要不要从 MyGo 换到 Flutter。

只是探针，不接底座，也不进 main。

## 拿到 iOS 包

推到 `probe/flutter-reading` 分支后，GitHub Actions 的「Flutter probe (iOS, unsigned)」在 macOS 机器上编出未签名的 IPA，作为构建产物 `Clio-Flutter-Probe-unsigned` 上传，保留 14 天。下载 zip，解压出 `Clio-Flutter-Probe-<编号>-unsigned.ipa`，用自己的 p12 和 LcSign 签名安装。也可以在 Actions 页面手动运行这个工作流。

桌面图标名为「Flutter 小样」，Bundle ID `io.github.lllhr94.clioFlutterProbe`，和 MyGo 小样可以同时装着。

ADR-0007 定了开发期不在 Actions 上编 iOS；这个工作流只为这次对照，只在这个分支上跑。Flutter 编 iOS 必须有 Xcode，WSL2 那条链路用不上。

## 怎么对比

两个小样各开一次，每项都在同一台 iPhone、同样的亮度和电量模式下做，最好关掉低电量模式。

| 项 | 怎么做 | MyGo 小样的已知表现（#15） |
| --- | --- | --- |
| 慢速拖动 | 等文字写完，手指按在正文上慢慢往上推，推满几屏 | 一顿一顿，约一半的帧错过刷新 |
| 从文字上开始拖 | 手指直接落在一段文字上拖动 | 原先会变成选字，PR #77 后改为滚动、手机上不能选字 |
| 选字 | 长按一段文字，拖选区把手跨过几段，点「拷贝」 | 绕过之后手机上暂时不能选 |
| 甩动和回弹 | 快速甩到底，再甩回顶部 | 惯性滑动稳定 120 帧 |
| 跟随出字 | 点「重新出字」，看页面是否平滑地跟着新字往下走；中途手指一拖就停止跟随，点「跟随出字」恢复 | Windows 上跟随时每来一段就跳一下（#14） |
| 表格 | 选「停顿」节奏，看表格写到一半停 1.5 秒时列会不会跳；左右滑动表格 | 待真机确认 |
| 中文输入 | 在底部输入框用拼音组字，看候选、上屏和光标 | 待真机确认 |
| 图卡 | 点「展开图卡」，双指缩放、拖动，再返回，看正文位置是否还在原处 | 待真机确认 |

右上角的小胶囊实时显示手指按住时的帧间隔：「拖动准时」是相邻两帧只隔一次刷新的比例（120 Hz 下约 8.3 ms）。点开能看到完整数字，按「复制」把结果发回来就能和 #15 的数据对照。超过 100 ms 的间隔算页面停住，不计入。

小样打开了 Flutter 的触摸重采样（按屏幕刷新取手指位置），Info.plist 里也已设 `CADisableMinimumFrameDurationOnPhone`，允许 120 Hz。

## 本地开发

需要 Flutter 3.50.3（stable）。

```sh
cd probes/flutter-reading
flutter pub get
flutter analyze
flutter test
```

测试覆盖：样本解析成和 MyGo 小样相同的块；表格表头在分隔行到之前先不显示；手指在文字上按住再拖会滚动；iOS 上长按出现「Copy」；稳定节奏能写完并一直跟到底；拖动停止跟随、点按钮恢复；帧间隔分档。

## 依赖与查过的方案

- Markdown 解析用 dart-lang 的 [`markdown`](https://pub.dev/packages/markdown)（BSD-3-Clause），渲染自己写，为的是把整篇放进一个 `SelectionArea` 跨段选字，并把 `clio-` 开头的代码块画成卡片。
- 查过 `flutter_markdown`（官方已停止维护）、`flutter_markdown_plus` 和 `markdown_widget`：都能渲染，但流式出字时表格的处理、卡片的自定义和跨段选择不如自己控制方便；正式版再评估。
- 界面组件用 Flutter 3.50 起独立出来的 `material_ui` 包。
