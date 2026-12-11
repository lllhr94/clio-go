# clio-go

[Clio](https://github.com/lllhr94/Clio) 的 Go 全平台重写：用一套 Go 代码和 [MyGo](https://github.com/egoist/mygo) 原生 UI，面向 Windows、macOS、Android 和 iOS。

项目刚起步，目前还没有可用的版本。

## 命令行会话

在 Windows 终端录入本机节点的 OpenAI 密钥，再发送一句话。输入密钥时屏幕不会显示字符。每份新节点数据库都需要单独录入，再次执行 `key-set` 可更换密钥。

```sh
go run ./cmd/clio-session key-set clio.db
go run ./cmd/clio-session send clio.db demo req-1 "你好"
go run ./cmd/clio-session show clio.db demo
go run ./cmd/clio-session events clio.db demo 0
```

离线体验可运行 `go run ./cmd/clio-session send --mock clio.db demo mock-1 "你好"`。模型回复过程中，在另一终端运行 `show` 或 `events` 即可读到已提交的部分。

`send` 返回这条请求的结果。用同一会话、请求 ID 和原文重试，会读回原结果。`show` 返回会话快照及其 `LastSeq`。`events` 的最后一个参数是已经读到的序号，填 `0` 可查看全部保留的事件。若所需事件已清理，重新运行 `show` 取快照。

发送超时后，可用 `result clio.db demo req-1` 查询原请求的状态。若先前已将 `show` 的输出保存为 `snapshot.json`，运行 `go run ./cmd/clio-session show clio.db demo snapshot.json` 即可从该快照补齐，遇到事件缺口时自动读取新快照。

## 阅读小样

`go run .` 打开约 5,000 字的阅读小样，用模拟模型流式出字。可以切换出字节奏，种子固定，可复现：

```sh
go run . -rhythm steady                 # 默认，每 80 ms 40 字
go run . -rhythm burst -rhythm-seed 14  # 突发：一次很多字，间隔不均
go run . -rhythm pause -rhythm-seed 14  # 停顿：正常出字，表格中间停 1.5 秒
```

表格和停止/收尾的自动检查、数据与待真机确认的点见 `docs/research/streaming-table.md`。

## 致谢

- [MyGo](https://github.com/egoist/mygo)（MIT）：用 Go 开发原生界面应用的框架。
- [Pi](https://github.com/earendil-works/pi)（MIT）：本项目参考了它的设计。
- [sky-valley/pi](https://github.com/sky-valley/pi)（MIT）提供会话引擎的模型流接口和 agent 循环，也用于审批暂停探针。
- Windows 凭据管理器与 iOS 钥匙串分别由 [wincred](https://github.com/danieljoos/wincred) 和 [go-keychain](https://github.com/keybase/go-keychain) 接入，两者均采用 MIT 许可。
- 设计研究稿中「Clio」斜体字标候选对比页（`docs/research/taotu/wordmark.html`）使用了 **EB Garamond**、**Libre Caslon Text**、**Crimson Pro** 与 **Source Serif 4** 四款开源衬线斜体（均采用 **SIL OFL 1.1** 许可，仅以 `fontTools` 导出的内联 SVG 字形展示，仓库不含字体文件）。

## 许可证

Copyright (C) 2026 lllhr94

本项目以 [GNU General Public License v3.0](LICENSE) 发布。
