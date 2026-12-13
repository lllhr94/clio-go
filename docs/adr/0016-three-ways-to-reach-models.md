# 三种模型接法：密钥、官方订阅登录、官方 CLI

模型有三种接法，可以同时配。每位助手在专精里选自己用哪一种、哪一个模型。额度只从官方接口拿。订阅登录只走官方流程，令牌只交给官方程序，Clio 不读、也不另存。

## API 密钥

用 `pi-ai` 自带的接口，接 DeepSeek、Anthropic 和各种 OpenAI 兼容接口。密钥加密放在大脑的数据文件夹里（ADR-0014）。DeepSeek 直连；OpenAI、Anthropic、Google 走不走代理，见 ADR-0020。

## 官方允许的订阅登录

只用官方自己的登录。Clio 不把一家的订阅登录转给别人用。

Claude 用官方 Claude Agent SDK 驱动官方 Claude Code。条款限制的是第三方开发者把 Claude 订阅登录提供给他们的用户。Clio 只给用户自己用，跑的是官方 Claude Code，书面上不属于这种情况。这只是书面上的口子，不是稳定许可：官方写的是 Agent SDK「目前」仍走订阅额度，消费者条款限制自动化访问，全天自动续跑可能被认为超出正常个人使用。所以额度恢复后自动继续默认关（ADR-0021）。地区政策按人所在地算，见 ADR-0020。

用 ChatGPT 登录时，首选官方开源的 Codex app-server，登录、调用、读额度都走它。第 0 步要验证两件事：能不能套上我们自己的人设，发出去的请求里是不是一个工具都没有。Codex 没有公开保证能把工具全关掉（[openai/codex#52780](https://github.com/openai/codex/issues/52780) 写作时还开着）。关不干净，就不拿它当闲聊模型。退路是照旧 Clio 的流程直连；那算不算官方允许，要先确认再问主人，**待定**。

## 官方 CLI

第一期只当模型管道：Claude Code 走官方 Agent SDK，Codex 走 app-server，Gemini 走 Google Antigravity 的命令行 `agy`。调用时用 `--input-format` 和 `--output-format stream-json`，也可以指定 `--model`、`--effort`、`--mode`。这不是 npm 上的 `gemini-cli`，也不走 `gemini --acp`。`agy` 有没有 Linux 版，**待核对**。这几家自带的读写文件和跑命令关掉，或者在执行前一律拒绝。读写文件和跑命令是第二期的事。

在 NAS 上跑的时候，每个程序用单独的系统账号，关在笼子里，网络只能走出网代理（ADR-0020）。Mac 主节点上不做笼子（ADR-0023）。官方订阅登录只留在当前主节点，不复制到备用节点，不进备份，VPS 上永远不放（ADR-0022）。登录在这台主节点上走它自己的官方流程。过期，或者切到一台还没有登录的节点时，界面用人话提示，比如「要在这台主节点上重新登录 Claude」。浏览器具体怎么开，第 0 步再试，**待定**。

## 额度

每次调用记下 token 数。金额按 models.dev 的价格表算，订阅的标「按 API 价估算」。

额度只走官方通道：

- Claude：5 小时和每周的额度，由 Claude Code 经 Agent SDK 报上来（`get_usage` 和回复里带的额度事件）。
- Codex：app-server 的 `account/rateLimits/read`。
- 过去 30 天的用量和花费，扫当前主节点上官方程序自己的对话记录（Claude Code 在它的 `~/.claude/projects`，Codex 同样扫它自己的记录）。只抄次数和 token 数，不存原文。这个目录不进 Litestream 备份。
- 大脑自己另存 92 天用量，不靠那份大约 30 天就清的记录。
- 只统计在当前主节点上跑的会话。额度百分比是整个账号的，在别的电脑上用掉的也算在里面。
- 重置时间看卡住的那个窗口（5 小时或每周）官方给的 `resetsAt`，不自己猜。
- 某一家经 ACP 拿不到额度，就改接它的官方 SDK 或 app-server。还是拿不到，那一家就不显示，不另找接口。Gemini 改走 `agy` 之后，报不出额度也不显示，不另找接口。

闲聊里问「这周用了多少」，助手调一个只读的用量工具，回一张小图。

这些不做：

- 不直接调 `api.anthropic.com/api/oauth/usage`。
- 不读 Claude Code 的登录令牌。
- 不调接口兑换额度重置券。
- 不冒充官方客户端的 User-Agent。
- 不调 `chatgpt.com/backend-api` 的内部接口。
- 不用中转中心汇集多个账号。

## 分组和故障切换

分组和切换自己写。界面上看分组的样子学 Minis Bot，只学效果。切换规则学 PydanticAI：调用失败、回复为空、回复被截断时才换下一个。换了模型，之前的缓存就用不上了。分组由用户自己配。默认先后和界面上怎么排，方案只说学 Minis Bot 的样子，没写具体规则，**待定**。

## Considered Options

- **只留 API 密钥**：实现最少，订阅额度用不上。
- **自己做订阅登录、自己读令牌、自己调上面列出的内部接口**：方案明确不做。
- **第一期就把官方 CLI 当完整的编程代理**：读写文件和跑命令留到第二期。第一期只走模型管道。
- **Gemini 用 npm 上的 `gemini-cli`，走 ACP（`gemini --acp`）**：主人用的是 Google Antigravity 的命令行 `agy`。Linux 版有没有，待核对。

## Consequences

- 三种接法的登录、额度和失败后的去向不一样。界面要分得清「官方额度」和「按 API 价估算」。
- 官方规则变了就跟着改。最坏的情况，那一家改回 API 密钥。
- 人设、会话和审批仍在大脑自己的库里（ADR-0013）。NAS 接管时的进程和账号隔离见 ADR-0020。Mac 主节点上官方 CLI 和人同一账号，不做笼子（ADR-0023）。

## 来源

- [openai/codex](https://github.com/openai/codex)（Apache-2.0）：Codex app-server
- [agentclientprotocol/typescript-sdk](https://github.com/agentclientprotocol/typescript-sdk)（Apache-2.0）：ACP 客户端
- 官方 Claude Agent SDK：Anthropic 商业条款，只作依赖
- [pingdotgg/t3code](https://github.com/pingdotgg/t3code)（MIT）：Claude 额度的拿法、扫记录时抄哪些字段、怎样去重、价格怎么分档。价格表用 models.dev。改编代码时保留原版权声明，不用它的名字和标识
- [anomalyco/models.dev](https://github.com/anomalyco/models.dev)（MIT）：模型价格
- [pydantic/pydantic-ai](https://github.com/pydantic/pydantic-ai)（MIT）：只学「失败、空回复、被截断才切换」，自己写
