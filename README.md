# clio-go

[Clio](https://github.com/lllhr94/Clio) 的 Go 全平台重写：用一套 Go 代码和 [MyGo](https://github.com/egoist/mygo) 原生 UI，面向 Windows、macOS、Android 和 iOS。

## TypeScript 大脑

第二版大脑在 `brain/`。开发环境使用 Node.js 26 和 pnpm 12.3.4。运行 `pnpm install --frozen-lockfile` 后，可用 `node brain/src/cli.ts --help` 查看命令。Debian 私网部署见 [部署文档](deploy/brain/README.md)，客户端对接见 [WebSocket 协议 v0](protocol/README.md)。

## Windows 客户端

在仓库根目录运行 `go run ./cmd/clio`，或构建并启动可执行文件：

```powershell
go build -o "$env:TEMP\clio.exe" ./cmd/clio
& "$env:TEMP\clio.exe"
```

点击侧边栏左下角的头像，进入「设置 → 模型服务」。添加服务时选择服务类型和模型。OpenAI 兼容服务需要填写 API 基础地址和模型 ID，并可选择「无需密钥」。会话默认保存在 `%APPDATA%\clio-go\client\clio.db`，模型密钥由 Windows 凭据管理器保管。可用 `-data-dir` 指定资料目录。

离线试用运行 `go run ./cmd/clio -demo`。发送一条消息即可查看流式回复和停止，输入 `/审批` 可试用批准和拒绝。演示会话保存在资料目录的 `demo` 子目录。

## 命令行会话

先查看模型服务和模型列表，再在这个节点配置一个有名字的模型服务。`send` 每次都要指定服务名和模型 ID。下面用 OpenAI 举例，输入密钥时终端不会显示字符。

```sh
go run ./cmd/clio-session providers
go run ./cmd/clio-session providers openai
go run ./cmd/clio-session key-set clio.db personal-openai openai
go run ./cmd/clio-session send --service personal-openai --model gpt-5.4-mini clio.db demo req-1 "你好"
go run ./cmd/clio-session show clio.db demo
go run ./cmd/clio-session events clio.db demo 0
```

可以在一个节点配置多家服务，也可以为同一家服务使用多个名字。再次执行 `key-set` 可更换该服务的密钥。旧版录入的 OpenAI 密钥仍可用 `--service openai` 选中。

使用 OpenAI 兼容服务时，填写 API 基础地址。无密钥的本地模型用 `--no-key` 显式配置，模型 ID 以所接服务为准。

```sh
go run ./cmd/clio-session key-set --no-key clio.db local openai-compatible http://127.0.0.1:11434/v1
go run ./cmd/clio-session send --service local --model qwen2.5:7b clio.db demo local-1 "你好"
```

模型服务连接默认要求 HTTPS。普通 HTTP 连接只可拨到回环地址，或拨到已配为无密钥的私有局域网服务。模型服务的地址规则见 [ADR-0008](docs/adr/0008-agent-engine-on-sky-valley-pi.md#模型服务地址和密钥绑定)。

Linux 节点的凭据存在数据库目录的 `.env`。文件须由运行节点的用户拥有，权限为 `600`。备份节点时请排除 `.env` 和 `.env.clio-*` 临时文件。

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
- 助手文件夹及默认性格的写法参考了 HanaAgent 公开版的 `core/persona-source.ts` 和 `skills2set/character-creator/`。默认性格在 Clio 中重新编写。 [openhanako](https://github.com/liliMozi/openhanako/tree/9a6cabf) · [Apache-2.0，Copyright 2025 liliMozi](brain/data/assistants/OPENHANAKO-LICENSE)
- [sky-valley/pi](https://github.com/sky-valley/pi)（MIT）提供会话引擎的模型流接口和 agent 循环，也用于审批暂停探针。
- Windows 凭据管理器与 iOS 钥匙串分别由 [wincred](https://github.com/danieljoos/wincred) 和 [go-keychain](https://github.com/keybase/go-keychain) 接入，两者均采用 MIT 许可。
- 设计研究稿中「Clio」斜体字标候选对比页（`docs/research/taotu/wordmark.html`）使用了 **EB Garamond**、**Libre Caslon Text**、**Crimson Pro** 与 **Source Serif 4** 四款开源衬线斜体（均采用 **SIL OFL 1.1** 许可，仅以 `fontTools` 导出的内联 SVG 字形展示，仓库不含字体文件）。

## 许可证

Copyright (C) 2026 lllhr94

本项目以 [GNU General Public License v3.0](LICENSE) 发布。
