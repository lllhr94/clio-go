# agent 引擎：直接依赖 sky-valley/pi，自己只补审批暂停和存档

引擎要能编进 iPhone App 里的本机节点，所以不能用 TypeScript 写的 Pi 本身。我们直接依赖 [sky-valley/pi](https://github.com/sky-valley/pi)（MIT），用它的模型层（`ai`：Anthropic Messages、OpenAI Chat 和 Responses、兼容接口，流式和工具调用都支持）和 agent 循环（`agent`）。它是 Pi 的 Go 移植，用法和 HanaAgent 依赖的 Pi 同源，并且有对照测试，逐条比对自己和真 Pi 发出的请求。

我们只自己写它没有的一层：遇到「每次问」档位的工具调用时，把待审批状态写进 SQLite 并暂停，进程重启后读出来继续等待，批准后接着执行（规则见 ADR-0005）。这层设计参考 Pi 的 `durable` 包：只追加的事件记录、检查点、崩溃重启次数上限。

引擎外面包一层我们自己的小接口，其余代码只认这层接口，不直接引用 sky-valley/pi。以后要换实现，只改这一层。

## 模型服务不设默认，由用户自己选

Clio 不内置默认的模型服务。用户第一次用时，自己选一家模型服务并录入密钥。可选的服务就是 sky-valley/pi 已经支持的那些：OpenAI、Anthropic、DeepSeek、Gemini 等，外加一项「OpenAI 兼容（自填地址）」，用来接自己的中转站或别的兼容接口。密钥按「节点 + 模型服务」分开存放（存放位置见 ADR-0004），一个节点可以同时配好几家。每位助手在 **专精** 里选默认用哪个模型服务和哪个模型，不同助手可以用不同的模型。#21 先写死 OpenAI 一家，只是为了验证整条路能走通，以后按这里改。

## Considered Options

2026 年 12 月 11 日实测，以 darwin/arm64 二进制为准，体积为相对只用标准库时的增加量：

- **sky-valley/pi**：增加 3.9 MB，实际链接 3 个模块。自己直接发 HTTP 请求，不包官方 SDK。
- **PiG（另一个 Pi 的 Go 移植）**：增加 8.7 MB，自带持久任务包，但没有现成的审批暂停。仍是 0.x 版，整体更像一个编程 agent 产品。
- **cloudwego/eino**：增加 27.3 MB，是唯一自带中断、恢复和检查点的方案。但要整套接受它的框架概念（图编排、Runner、检查点），以后很多事都得按它的方式做。
- **Anthropic 和 OpenAI 官方 Go SDK**：增加 24.6 MB，主要来自 Bedrock 和 Vertex 认证带进来的 AWS、谷歌云、gRPC 和遥测依赖。只有底层接口，没有 agent 循环。
- **charmbracelet/fantasy**：增加 53.7 MB，没有审批和恢复。

## Consequences

- sky-valley/pi 是 2026 年 6 月才创建的项目，只有一个人维护。万一停更，因为它是 MIT 协议，我们可以把代码收进仓库自己维护，并保留原版权声明。
- 模型服务出了新功能，要等它跟进，或者由我们给它提 PR。
- 不支持通过 AWS Bedrock、Google Vertex、Azure 调用模型。用户用自己的密钥直连模型服务，第一期用不到。
- README 致谢里要加上 sky-valley/pi。
