# clio-go

[Clio](https://github.com/lllhr94/Clio) 的 Go 全平台重写：用一套 Go 代码和 [MyGo](https://github.com/egoist/mygo) 原生 UI，面向 Windows、macOS、Android 和 iOS。

项目刚起步，目前还没有可用的版本。

## 命令行会话

用模拟模型发送一句话，再用独立进程重开同一个数据库。命令均在仓库根目录执行，无需模型密钥。

```sh
go run ./cmd/clio-session send clio.db demo req-1 "你好"
go run ./cmd/clio-session show clio.db demo
go run ./cmd/clio-session events clio.db demo 0
```

`send` 返回这条请求的结果。用同一会话、请求 ID 和原文重试，会读回原结果。`show` 返回会话快照及其 `LastSeq`。`events` 的最后一个参数是已经读到的序号，填 `0` 可查看全部保留的事件。若所需事件已清理，重新运行 `show` 取快照。

发送超时后，可用 `result clio.db demo req-1` 查询原请求的状态。若先前已将 `show` 的输出保存为 `snapshot.json`，运行 `go run ./cmd/clio-session show clio.db demo snapshot.json` 即可从该快照补齐，遇到事件缺口时自动读取新快照。

## 致谢

- [MyGo](https://github.com/egoist/mygo)（MIT）：用 Go 开发原生界面应用的框架。
- [Pi](https://github.com/earendil-works/pi)（MIT）：本项目参考了它的设计。
- [sky-valley/pi](https://github.com/sky-valley/pi)（MIT）提供会话引擎的模型流接口和 agent 循环，也用于审批暂停探针。

## 许可证

Copyright (C) 2026 lllhr94

本项目以 [GNU General Public License v3.0](LICENSE) 发布。
