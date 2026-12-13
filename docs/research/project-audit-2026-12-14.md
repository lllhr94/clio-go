# Clio 项目全景盘点报告（2026-12-14）

> **盘点范围**：`origin/main`（基线提交 `6196541`，即 PR #77 合并后）、全部 10 个未合并 PR（#78–#83、#85–#88）、15 个未关闭 GitHub Issue、上一位总指挥交接说明（2026-12-13 23:02）以及总指挥记忆目录（19 份记忆文件与 `MEMORY.md`）。
>
> **核实口径**：下文仅记录在仓库文件、PR diff、Issue、交接说明和记忆中亲眼看到的事实，均标注文件与行号或 PR 号；按仓规已隐藏任何个人身份、内网/公网 IP、私有节点域名、密钥路径、订阅链接与证书信息。

---

## 一、现在到底有什么

一句话概括：**`main` 上还是完整的第一版（Go + MyGo），而第二版（TypeScript 大脑 + Swift iPhone App + NAS/Mac mini 节点架构）的全部 ADR、调研、部署脚本和代码都悬在 10 个未合并的 PR 上；与此同时，VPS 与家里 NAS 虚拟机已经在线上跑起了未合并分支（PR #79、#83、#87），导致「主线代码、ADR 文档、记忆记录、线上运行态」四套事实彼此脱节。**

### 1.1 `origin/main` 上的现状

`origin/main`（`6196541`）不包含任何第二版（`brain/`、`ios/`、`protocol/`、`deploy/`、ADR-0013~0023）文件，只包含第一版产出：

| 目录 / 文件 | 内容与现状 | 是否已被第二版取代 |
| --- | --- | --- |
| `cmd/clio/`、`cmd/clio-session/`、`internal/`、`main.go`、`mygo.json` | Go + MyGo Windows 客户端、CLI 会话工具、`sky-valley/pi` 引擎、SQLite 存储与审批暂停、阅读小样 | 按 PR #78 ADR-0013:32-34 冻结，暂留作重写说明书和测试基线（84 条 `Test*`，其中 61 条需移植） |
| `probes/` | `ios-deps`、`mygo-ios-linux`、`orb-perf`、`pi-approval`、`sqlite-driver`、`tsnet-headscale` 探针 | ADR-0013:28 写明 `probes/` 保留作参考 |
| `docs/adr/0001`–`0012` | 第一版 12 篇 ADR（Go、MyGo、本机节点、VPS 主节点、sky-valley/pi 等） | 0001/0002/0004/0007/0008 在 PR #78 标为已取代；0006 在 PR #78 更新；**0009/0010/0011/0012 漏标**（见二、2.2） |
| `GLOSSARY.md`、`README.md`、`docs/v2-handbook.md`、`docs/v2-review.md` | 全套仍停留在 Go + MyGo 第一版视角；`v2-handbook.md` 甚至落后于 `DESIGN.md` 的「陶土」主题 | 均已过时（`GLOSSARY.md` 仅在 PR #78 做了部分更新） |
| `DESIGN.md`、`docs/research/taotu/`、`docs/design/themes/zhimo.md` | 默认主题「陶土（Taotu）」设计规范、高保真 HTML 样稿与候选主题「纸墨」 | 视觉与交互结构仍为第二版硬要求（记忆 `design-decisions-stick.md:11-13`），但文中 MyGo 实现细节已过时 |
| `docs/ops/headscale.md` | 自建 Headscale 和内置 DERP 部署记录，状态仍写「访问策略暂未设置」（L18, L87） | 已被 PR #83 更新（VPS 已加载 ACL） |
| `AGENTS.md`、`docs/agents/*.md` | 团队分工、派活规矩、分级、能力表与实测记录 | 检查命令、Codex 职责、Grok 定位、能力表查询日期均已滞后 |

此外，远端仓库上存在 1 个未合并且没有开 PR 的历史分支 `origin/probe/flutter-reading`（2 个提交：用于对比 MyGo 的 Flutter 阅读探针），已被第二版 Swift 原生路线（ADR-0015）自然淘汰。

### 1.2 全部 10 个未合并 PR 盘点

全部 10 个 PR 均由账号 `lllhr94` 在 **2026-12-13** 当天创建（8 个以 `main` 为 base，2 个叠加在别的 PR 分支上）：

| PR | 分支 | Base | 提交数 / 文件数 | 做了什么 | 关联 Issue / 审查状态 | 现状与时效判断 |
| --- | --- | --- | --- | --- | --- | --- |
| **#78** | `t3/clio-v2-architecture-adrs` | `main` | 19 / 18 | 标废 ADR-0001/0002/0004/0007/0008；更新 ADR-0006 与 `GLOSSARY.md`；新增 ADR-0013~0023 | 无 Issue；GitHub 0 评论/0 审查 | **核心架构依据，但部分条款已被当天更晚的 PR #83/#87 推翻或漏改**（见二、2.1–2.2） |
| **#79** | `feat/vm-deploy-cage` | `main` | 4 / 16 | NAS Debian 13 虚拟机初始化脚本、Mihomo `egress` 代理模板、nftables CLI 笼子（含 `4c5969d` 新增 7894 `brain-chatgpt` 口）、`.gitattributes` | 无 Issue；0 评论（提交 `d9a775f` 称经反方审查加固） | **已在 NAS 虚拟机运行**；但 README 漏改入口数、Gemini 笼子仍是 `gemini-cli` 而非 `agy`；与 #85 冲突 `.gitattributes` |
| **#80** | `t3/organize-research-docs` | `main` | 2 / 8 | 归档 6 份第二版底层调研（`docs/research/v2/`：Claude Agent SDK、Codex/Gemini CLI、Go→TS 测试表、Mac mini iOS 开发、Pi 大脑骨架、T3 Code 调研）；更新 `capabilities.md` Grok 套餐限制 | 无 Issue；0 评论 | 调研存档有价值；但部分文档（`mac-mini-ios-dev.md`、`codex-and-gemini-cli.md`）结论已被 ADR-0015/0016/0023 和 PR #87 取代且未标 |
| **#81** | `docs/v2-base-research` | `main` | 7 / 7 | 归档 7 份 Grok 调研（`docs/research/v2-base/`：T3 Code 审计与基座评估、DSH Go、人味层、HanaAgent 0.450.0 人味拆解、Mac mini 中枢评估） | 无 Issue；0 评论 | **PR 描述只写了 6 份（漏 `hanaagent-humane.md`）**；`mac-mini-hub.md` 结论已被 ADR-0023 推翻；2 份文件含仓外死链 |
| **#82** | `docs/v2-remote-research` | `main` | 5 / 5 | 归档 5 份远程控制调研（`docs/research/v2-remote/`：Alma、Orca、Paseo、常开 Mac 节点方案、社区动态） | 无 Issue；0 评论 | `remote-apps-and-mac-node.md` 的 Mac Lima 笼子建议已被 ADR-0023 推翻；**`orca.md:3` 漏脱敏本机用户目录绝对路径** |
| **#83** | `ops/headscale-policy` | `main` | 1 / 2 | 新增 `deploy/headscale/acl.hujson`（`tag:brain`/`tag:phone`/`tag:client`，仅放行 `7420`），更新 `docs/ops/headscale.md` | 无 Issue；0 评论 | **已在 VPS 生效**；但与 PR #78 ADR-0006:17 的「未配对标签 + 5 分钟钥匙」设计不一致 |
| **#85** | `t3/typescript-brain-foundation` | `main` | 3 / 41 | TypeScript 大脑底座：`protocol/`（Zod 协议 v0）、`brain/`（Hono + ws + `node:sqlite` + DeepSeek `pi-ai` 闲聊 + 配对/吊销/纪元/回执/候选记忆）、`deploy/brain/` systemd 部署、更新 `AGENTS.md`/`README.md`/`.gitattributes` | `Closes #84`；GitHub 0 评论 | **可运行底座，但已被 #87 叠层扩展**；监听绑定写死 `tailscale0` 不兼容 macOS；缺 HanaAgent 4 项人味细节；与 #79 冲突 `.gitattributes` |
| **#86** | `t3/ios-client-tailscale-protocol` | `main` | 13 / 56 | Swift iPhone 客户端（`ios/`，最低 iOS 26）：WSL 交叉编译 libtailscale、SOCKS5 走 `URLSession`、扫码配对、`KeychainSecureStore`、`pair-qr.ps1`、协议 v0、抽屉侧栏/聊天/记忆/设置 UI；更新 `README.md` 致谢 | 无 Issue；**总指挥已留审查意见**（建议真机配对测试后合并） | **未上真机实测**（电脑未检测到 iPhone）；PR 主描述过时（仍称钥匙串未写）；多处 UI 偏离 `DESIGN.md` |
| **#87** | `t3/model-settings` | `t3/typescript-brain-foundation`（**#85**） | 2 / 19 | 在 #85 上增加模型设置：App 内填/验 DeepSeek 密钥（AES-256-GCM 存库 + `model-keyring.key`）、ChatGPT 设备码登录（改用 `pi-ai` `openai-codex` 直连 `chatgpt.com/backend-api/codex/responses`、零工具校验、凭据存 `chatgpt-login.enc`、读 `x-codex-*` 额度）、可选 `CLIO_CHATGPT_PROXY` | 无 Issue；GitHub 0 评论 | **已在 NAS 虚拟机运行**；**直接推翻 PR #78 ADR-0016 的 Codex app-server 路线与红线**；未实测真实 GPT/DeepSeek 回复 |
| **#88** | `t3/ios-model-settings` | `t3/ios-client-tailscale-protocol`（**#86**） | 3 / 14 | 在 #86 上增加「设置 › 模型」页（DeepSeek 密钥输入、`SecretText`、ChatGPT 验证码 + `SFSafariViewController` 登录、额度进度条、默认模型）及新对话模型选择器 | 无 Issue；**总指挥已留审查意见**（建议真机检查后合并） | **与 #87 协议配套**，尚未装机实测；新增 `32 pt` 芯片和红色 `.destructive` 按钮违背 `DESIGN.md` |

### 1.3 PR 之间的依赖关系

```mermaid
flowchart LR
    M["origin/main (6196541)"]
    PR78["PR #78: 架构 ADR 0013-0023 + GLOSSARY"]
    PR79["PR #79: NAS 虚拟机与 CLI 笼子"]
    PR80["PR #80: v2 底层调研 + capabilities"]
    PR81["PR #81: v2 基座与人味调研"]
    PR82["PR #82: v2 远程与 Mac 节点调研"]
    PR83["PR #83: Headscale ACL 规则"]
    PR85["PR #85: TypeScript 大脑底座"]
    PR87["PR #87: 大脑模型设置 + pi-ai ChatGPT"]
    PR86["PR #86: iPhone 客户端 v0 + libtailscale"]
    PR88["PR #88: iPhone 模型设置页"]

    M --> PR78
    M --> PR79
    M --> PR80
    M --> PR81
    M --> PR82
    M --> PR83
    M --> PR85
    M --> PR86
    PR85 -->|"Git 分支叠加 (base)"| PR87
    PR86 -->|"Git 分支叠加 (base)"| PR88
    PR85 -.->|"运行时协议 v0 对齐"| PR86
    PR87 -.->|"运行时 models.* 协议对齐"| PR88
    PR85 -.->|"clio-brain 账号被防火墙引用"| PR79
    PR87 -.->|"7894 brain-chatgpt 代理入口"| PR79
    PR83 -.->|"tag:phone -> tag:brain:7420"| PR85
    PR83 -.->|"tag:phone 入网配对"| PR86
```

### 1.4 15 个未关闭 GitHub Issues 的现状

- **仅 1 个是第二版任务**：`#84`（`TypeScript 大脑：配对、续传、DeepSeek 闲聊与记忆`，2026-12-13，由 PR #85 `Closes #84` 覆盖）。其余 9 个开着的 PR（#78–#83、#86–#88）均未建对应 Issue。
- **其余 14 个均为 2026-12-11 第一版（Go + MyGo）遗留票**，且多数仍挂着 `ready-for-agent` 标签，容易误导子代理领取：
  - **已随 MyGo / Go 本机节点彻底作废（8 个）**：`#7`（MyGo 在 WSL2 编 iOS）、`#12`（MyGo iOS tsnet 探路，已由 PR #86 libtailscale 承接）、`#14`（MyGo 流式表格）、`#15`（MyGo iOS/Win 体验验收）、`#16`（Go 移植墨点球）、`#19`（MyGo `plugins/glass` 校准）、`#25`（MyGo iPhone 本机节点）、`#26`（Go 插件骨架）。
  - **产品需求仍有效，但验收标准绑死了 Go / MyGo 需改写（6 个）**：`#23`（插话与排队，已拆掉停止）、`#27`（第一位助手，含 HanaAgent/Kami 补充要求）、`#54`（阅读设置无极调节与触感滑块）、`#62`（想法：工作区）、`#71`（第 4 步设置页完整清单）、`#76`（流式输出要优雅，两端共用）。

### 1.5 线上运行态与代码主线的脱节

据交接说明（2026-12-13 23:02，第 21–50 行）：
- 香港 VPS 上已启用 **PR #83** 的 Headscale 访问规则（`tag:brain` 已打给 NAS 虚拟机）。
- 家里 NAS 虚拟机上已部署 **PR #79** 的防火墙与 7894 代理入口，正在运行 **PR #87** 分支的 `clio-brain`（纪元 1、主节点、监听 Tailscale 7420 端口），并已配置 `CLIO_CHATGPT_PROXY` 指向本机回环 7894 端口。
- 实测仅验证过「经 7894 发起 ChatGPT 登录拿到真验证码」与代理访问矩阵，**尚未填 DeepSeek 密钥、尚未完成 ChatGPT 登录、尚未测过真实 GPT/DeepSeek 对话，也尚未在 iPhone 真机装上 PR #88 做配对与 WebSocket 联调**。

---

## 二、哪里互相矛盾

> 格式约定：每条列出 **一边（出处与行号）** vs **另一边（出处与行号）**，并判定 **哪一边更新**；看不出谁更新的如实写「看不出来 / 需拍板」。

### 2.1 ADR 与代码 / 运维配置之间的矛盾

#### 1. ChatGPT 接入方式、令牌存放与红线（最严重）
- **一边（ADR）**：PR #78 `docs/adr/0016-three-ways-to-reach-models.md:3,15,19,30,45,55` 写明：订阅登录令牌只交给官方程序，「Clio 不读、也不另存」；GPT 首选官方 Codex app-server（额度走 `account/rateLimits/read`）；第 45 行明确列为红线「**不调 `chatgpt.com/backend-api` 的内部接口**」。
- **另一边（代码 + 代理 + 记忆）**：PR #87 `brain/src/engine/codex.ts:17,29,109,130,299-313` 与 `brain/src/cli.ts:64` 放弃了 Codex app-server（因无法保证模型侧工具清单为空），改为用 `pi-ai` 的 `openai-codex` 直连 `https://chatgpt.com/backend-api/codex/responses`，由 Clio 自己完成设备码登录和令牌刷新、把 OAuth 凭据 AES-256-GCM 加密存在 `chatgpt-login.enc`，并从 `x-codex-*` 响应头读额度。PR #79 `deploy/vm/egress/listeners.yaml:20-24,37-40` 与 `clio-firewall.nft:24` 同步给大脑开了本机 7894 `brain-chatgpt` 代理入口。记忆 `brain-stack-decision.md:14`（2026-12-13）记录了这次改道。
- **哪边更新**：PR #87 代码（13:02Z）与记忆 `brain-stack-decision.md:14` 更新；PR #78 ADR-0016（最后改动 11:33Z）未更新。**但因为这触碰了原本写进 ADR 的红线，需要主人正式确认口径。**

#### 2. 大脑出网代理机制：`NODE_USE_ENV_PROXY=1` vs 清空代理环境变量 + `CLIO_CHATGPT_PROXY`
- **一边（ADR）**：PR #78 `docs/adr/0013-typescript-brain-with-thin-pi-layer.md:24` 写「大脑用 `NODE_USE_ENV_PROXY=1` 让它走 egress，国内的服务列进 `NO_PROXY`」；`docs/adr/0020-egress-proxy-and-cli-cage.md:15` 写大脑调 OpenAI/Anthropic/Google API 经 `egress` 走出口。
- **另一边（代码 + systemd）**：PR #85 `deploy/brain/clio-brain.service:13` 主动 `UnsetEnvironment=HTTP_PROXY HTTPS_PROXY ALL_PROXY ... NODE_USE_ENV_PROXY`；PR #87 `brain/src/cli.ts:21-27` 改为读取专用环境变量 `CLIO_CHATGPT_PROXY` 并调用 `undici` 的 `setGlobalDispatcher(new ProxyAgent(...))`，DeepSeek 则在 `brain/src/engine/deepseek.ts:29,41` 绑定独立 `new Agent()` 强制直连。
- **哪边更新**：PR #85/#87 代码与 systemd 配置更新（也更安全，避免误走全局代理）；ADR-0013:24 过时。

#### 3. DeepSeek API 密钥主加密钥匙：ADR 标「待定」vs 代码已落明文密钥文件
- **一边（ADR）**：PR #78 `docs/adr/0014-brain-on-home-nas-vm.md:40` 写「加密用的主钥匙放在哪、怎么在开机时解开，方案没写，**待定**」；`docs/adr/0022-one-primary-node-with-manual-switchover.md:51,69` 沿用该待定，并写「API 密钥仍加密放在大脑的数据文件夹里……跟着库走的是这份加密后的密钥」。
- **另一边（代码）**：PR #87 `brain/src/storage/schema.ts:95-100`、`brain/src/storage/model-key.ts:49-61`、`brain/src/cli.ts:63` 已经直接落地：DeepSeek 密文存进 SQLite `model_keys` 表，解密用的 32 字节主钥匙 `model-keyring.key` 自动明文生成在数据目录里（0600 权限），与 `brain.sqlite` 同目录。`deploy/brain/README.md:60` 因此提醒：搬库到新主节点时需另行迁走 `model-keyring.key` 或在 App 重填。
- **哪边更新**：PR #87 代码已先行落地；ADR-0014:40 与 ADR-0022:69 未更新。

#### 4. Gemini CLI 笼子：ADR 改用 `agy` vs 笼子脚本仍绑死 `gemini-cli`
- **一边（ADR + 记忆）**：PR #78 `docs/adr/0016-three-ways-to-reach-models.md:19,57`（提交 `dd377bd`）与记忆 `brain-stack-decision.md:30`（2026-12-13 深夜）改定 Gemini 走 Google Antigravity 命令行 `agy`（`stream-json`），不是 npm 的 `gemini-cli`。
- **另一边（部署脚本）**：PR #79 `deploy/vm/cage/clio-cli:9` 仍指向 `/opt/clis/gemini-cli/current/bin/gemini`；`deploy/vm/egress/listeners.yaml:41-46` 放行的仍是 `gemini-cli` 的 Google API 域名。记忆 `brain-stack-decision.md:30` 也注明 NAS 上此前装的 `gemini-cli 0.73.0` 需核对替换。
- **哪边更新**：ADR-0016:19 与记忆 `brain-stack-decision.md:30` 更新；PR #79 笼子脚本落后（且 `agy` 有无 Linux 版尚未核对）。

#### 5. Headscale 入网配对：两阶段标签 + 5 分钟钥匙 vs 直接 `tag:phone` + 1 小时钥匙
- **一边（ADR）**：PR #78 `docs/adr/0006-embedded-tailscale-with-headscale.md:17` 写二维码里的 Headscale 预授权钥匙「一次性、**5 分钟内有效**……钥匙先绑 **『未配对』标签**，只放行配对端口，配对完成再换成正式标签」。
- **另一边（ACL + 脚本 + 脑端代码）**：PR #83 `deploy/headscale/acl.hujson:5-12` 和 `docs/ops/headscale.md:56,65` 只有 `tag:brain`/`tag:phone`/`tag:client` 三个标签、无「未配对」标签、无独立配对端口，且已部署到 VPS；PR #86 `ios/scripts/pair-qr.ps1:6,41` 签发的预授权钥匙直接带 `--tags tag:phone --expiration 1h`（1 小时），大脑一次性配对码有效期 10 分钟（PR #85 `brain/src/auth.ts:5`）。
- **哪边更新**：PR #83（已生效于 VPS）与 PR #86 代码更晚、已实操；ADR-0006:17 过时。

#### 6. 大脑网卡监听限制与 Mac mini 主节点不兼容
- **一边（ADR）**：PR #78 `docs/adr/0023-mac-mini-primary-node.md:5,32` 定 Mac mini 是主节点，用 launchd 跑大脑并通过内嵌方式加入 Tailscale。
- **另一边（代码）**：PR #85 `brain/src/config.ts:21` 硬编码校验 `networkInterfaces().tailscale0`，除回环地址外只允许绑定 Linux 网卡 `tailscale0` 的 IP。在 macOS 上 Tailscale 网卡名为 `utun*`，而非 `tailscale0`，代码在 Mac mini 上无法直接监听私网地址；且 `deploy/brain/` 目前仅有 Debian systemd 部署脚本。
- **哪边更新**：ADR-0023 是目标主节点架构，PR #85 先按 NAS Debian 单节点实现（`deploy/brain/README.md:51` 也承认），上 Mac 前必须改 `config.ts` 并补 launchd。

#### 7. 协议代码生成：`quicktype` 自动生成 vs 全手写 Swift
- **一边（ADR）**：PR #78 `docs/adr/0013-typescript-brain-with-thin-pi-layer.md:25` 与 `docs/adr/0015-iphone-client-uikit-built-in-wsl.md:12` 写「由大脑的 Zod 定义生成 JSON Schema，再用 `quicktype` 生成 Swift 类型」。
- **另一边（代码）**：PR #85 `protocol/src/export-schema.ts` 仅提供了导出命令，仓库没有产出 Schema 也没有接入 `quicktype`；PR #86 `ios/Packages/ClioCore/Sources/ClioCore/Protocol.swift:1-9` 和 PR #88 `ModelSettings.swift` 全部是手工对照文档手写的 Swift 编解码。
- **哪边更新**：PR #86/#88 实作更晚；需确认是要补 `quicktype` 还是改 ADR 为「手写 + Schema 测试对账」。

#### 8. iPhone 构建入口与安装覆盖旧 App 的表述不一致
- **一边（ADR）**：PR #78 `docs/adr/0015-iphone-client-uikit-built-in-wsl.md:18,20` 写「统一入口是 `E:\AI\开发环境\clio-local.ps1`」「装机用独立的测试 Bundle ID，**不覆盖手机上原有的 App**」。
- **另一边（代码 + 文档 + 交接）**：PR #86 新增了独立入口 `ios/scripts/clio-ios.ps1`（未直接调用 `clio-local.ps1`）；且 `ios/README.md:49` 与交接说明第 57 行写明，当前签名描述文件不是通配的，装机**会替换旧 Clio 的测试包**（仅不碰正式版）。
- **哪边更新**：PR #86 `ios/README.md:49` 与交接说明（已告知主人）更准确；ADR-0015:18,20 表述不准。

#### 9. iPhone 客户端缓存、渲染与多节点能力尚未兑现 ADR
- **一边（ADR）**：PR #78 `docs/adr/0015:10-11` 写正文用旧 Clio 的 CoreText 分块绘制、不用系统文字控件，本地缓存用 GRDB；`docs/adr/0022:77,82` 写连接顺序为「局域网 → 私网直连 → DERP」，两台同时称主时界面停下等人选。
- **另一边（代码）**：PR #86 `ChatCells.swift:45` 用系统 `UILabel` 渲染助手回复，`Cache.swift` 用 JSON 文件缓存（`ios/README.md:126,129` 诚实标在「还没做」）；`Pairing.swift:107-112` 与 `ClioRuntime.swift:124-127` 仅存单一大脑地址经 Tailscale SOCKS5 连接，暂无局域网优先与双主探测。
- **哪边更新**：属于第一版最小可用实现尚未追齐 ADR，需在路线图里明确区分「v0 已做」和「后续补齐」。

#### 10. iPhone UI 代码（PR #86/#88）与 `DESIGN.md` / ADR-0010 多处硬规则矛盾
- **一边（规范 + 记忆）**：`DESIGN.md`（main）§0（L19, L22, L30-34）硬要求组件代码不写裸数字、控件只能从 `46 / 36 / 28 pt` 三档挑；§1.2（L56）禁红色危险按钮；§3.1（L281）图标统一用 Lucide、不用系统原生图标；§3.3（L297-309, L320）界面字号收束到 7 档（不含 `15 pt` / `13.5 pt`），正文 `15.5 pt`、行高 `1.65`；§10（L929-930, L934-935）要求顶栏右圆钮是「设置」、中间胶囊含 `40 pt` 头像、正文两侧有 `28 pt` 头像、空会话两行问候、输入框左侧有「＋」。记忆 `design-decisions-stick.md:13` 强调已定结构是硬要求。
- **另一边（PR #86/#88 代码）**：
  - `ChatViewController.swift:117`（PR #88，PR #86 为 L113）：顶栏右圆钮做成了「新对话」（`square.and.pencil`），不是「设置」；中间 `titleButton` 无头像；输入框左右距屏边 `12 pt`（L193），既非 `DESIGN.md:395` 的 `16 pt` 也非 `ADR-0010:154` 的 `30 pt`。
  - `ChatViewController.swift:157,199`（PR #88）：新对话模型芯片字号 `13.5 pt`、高度 `Metrics.controlChip + 4`（= **`32 pt`**），打破三档尺寸与 7 档字号硬规则。
  - `ChatCells.swift:4-9,45,95-192`（PR #86）：注释写 `1.65 line height`，代码却写 `p.lineHeightMultiple = 1.3`，正文字号 `Fonts.prose(16.5)`（`Theme.swift:58`）且用系统衬线暂代思源宋体；`AssistantCell` 无头像署名行，`UserCell` 无用户头像，`GreetingCell` 仅 1 行。
  - `ModelSettingsView.swift:70,76,137,295`（PR #88）：使用 SwiftUI `role: .destructive`（系统红色按钮），且大量散落 `.font(.system(size: 15))`（L120, 157, 204, 275, 310, 354, 405, 461, 479）裸字号；全 App 图标用 SF Symbols（`Theme.swift:105`）而非 Lucide。
  - `ComposerView.swift:12-15`（PR #86）：无左侧「＋」按钮；`ChatViewController.swift:269`（PR #88）在生成中无论输入框有没有字都显示停止钮，与 ADR-0011:13-14（有字默认插话）不符。
- **哪边更新**：`DESIGN.md` 为已定设计标准；PR #86/#88 为跑通联调的最小界面（交接第 68 行也写明后续需请猫猫做设计打磨）。

#### 11. 大脑人味层与记忆设计：ADR-0017 / HanaAgent 5 条 vs PR #85 代码
- **一边（ADR + 记忆 + PR #81）**：PR #78 `docs/adr/0017:5-10,18`、PR #81 `docs/research/v2-base/hanaagent-humane.md:403-451` 与记忆 `hanaagent-is-the-humane-reference.md:17`（2026-12-13）定下第一版 5 条人味标准：逻辑日默认凌晨 4 点换日（0–8 点可调）、全局「我的资料」（仅人可改）、正事会话不加「隔了多久」、助手未改过时读内置模板以便模板更新生效、四层记忆（置顶/摘要/待确认/原始记录）+ 完整提示词存档给高级页查看；ADR-0011/0021 要求生成期间默认插话/排队。
- **另一边（PR #85 代码）**：
  - `brain/src/prompt.ts:28-45` 按自然日格式化、无逻辑日；对所有会话无条件附加「距上次聊天已过 X 小时/天」；无「我的资料」表与注入；无缓存分界线及完整提示词存档。
  - `brain/src/assistants.ts:23-29` 启动时直接把默认模板拷贝进数据目录（`COPYFILE_EXCL`），后续更新模板旧助手不会跟随。
  - `brain/src/storage/schema.ts:63-75` 只有 `proposed` / `confirmed` 两态，无置顶与摘要分层；`brain/src/brain.ts:153-155`（PR #87 L232）在生成期间收到消息一律拒为 `session_busy`。
- **哪边更新**：ADR-0017 与记忆 `hanaagent-is-the-humane-reference.md:17` 是目标规范；交接说明第 66 行已确认这些是待补缺口。

#### 12. 主备节点启动探询：ADR-0022 要求先问别节点 vs PR #85 启动即写
- **一边（ADR）**：PR #78 `docs/adr/0022:42-45` 写节点启动第一件事是问其他节点，看见更大纪元就让位，「一个节点都问不到，就不开写，等人点『我确认另一边作废』」。
- **另一边（代码）**：PR #85 `brain/src/brain.ts:55-62`（PR #87 L74）只要本地 SQLite 里 `role === 'primary'` 就直接开放写入，无跨节点纪元探询（`deploy/brain/README.md:51` 也注明当前仅操作本机数据）。
- **哪边更新**：ADR-0022 是多节点目标；PR #85 属于单节点第一阶段，尚未接主备联动。

---

### 2.2 ADR 与 ADR / `DESIGN.md` 之间的矛盾

#### 13. PR #78 漏标 4 篇仍绑死 Go / MyGo / sky-valley/pi 的旧 ADR，且未同步修订 ADR-0005
- PR #78 只给 ADR-0001/0002/0004/0007/0008 加了作废或取代头，**漏掉了 4 篇在 main 上仍看似「有效」但技术栈已完全冲突的 ADR**：
  - `docs/adr/0009-plugin-skeleton-in-phase-one.md:5,8,26`：仍写 Go `plugin` 包、纯 Go `wazero`/Extism、MyGo 原生组件画卡片（与 ADR-0013 TS 大脑、ADR-0015 Swift、ADR-0018 A2UI/Swift Charts/MCP Apps 冲突）。
  - `docs/adr/0010-default-theme-and-typesetting.md:120,124,159,165-166,207,229-230`：通篇绑定 Go 粒子球、MyGo `markdown.Stream`/`ui.TextArea`/`plugins/glass`/`ui.RegisterFont`/`pangu-go`/`ui.List`（与 ADR-0015 UIKit + CoreText + 系统 Liquid Glass 冲突）。
  - `docs/adr/0011-talk-while-assistant-works.md:3`：直接依托「`sky-valley/pi` 的 `Agent` 都已经实现了（见 ADR-0008）」（ADR-0008 已作废）。
  - `docs/adr/0012-desktop-card-layout.md:5-10`：直接依托 MyGo `NewWindow`/`Element.Draggable`/`OnDragMissed`（MyGo 已退出主线）。
- 另外，`docs/adr/0005-approval-levels-in-specialty.md:31-32` 规定重启发现执行中工具保留「结果未知」并计最多三次崩溃重启，而 PR #78 `docs/adr/0021:20` 改成标「已中断」并补结果、把「三次计数要不要留」标待定，但 ADR-0005 原文未加任何说明。
- **哪边更新**：PR #78 新增的 ADR-0013~0023 更新；0005/0009/0010/0011/0012 漏更新。

#### 14. `ADR-0010` 与 `DESIGN.md`（均在 `main` 上）内部与彼此多处打架
- **主题与标记**：`ADR-0010:7,13` 与 `DESIGN.md:7,47-53,928` 已定默认主题为「陶土」（窑陶橘，暂不用标记图形）；但 `ADR-0010:40,42,118,199` 仍写「用老版的朱印『克』」「强调色用朱砂红」「朱砂只给印章」。`DESIGN.md:920,923`（第 10 节旧条目 4 和 7）仍保留「朱印『克』」和纸墨色值 `#F2EDE2`/`#1B1916`，与同文件第 160–161 行（`#EFEAE0`/`#1C1A17`）和第 926–928 行矛盾。
- **中文对齐**：`ADR-0010:223` 写「所有中文段落**两端对齐**，最后一行左对齐」；`DESIGN.md:405,933`（2026-12-11 更晚决定）改为「中文段落一律**左对齐，不做两端对齐**」。
- **尺寸参数打架**：
  - 侧边栏左下头像：`ADR-0010:187` 写约 `40 pt` vs `DESIGN.md:32,939` 写 `46 pt`。
  - 手机边距与输入框宽：`ADR-0010:154` 写正文左右 `16 pt`、输入框距屏边 `30 pt` vs `DESIGN.md:395` 写正文左右 `20 pt`、悬浮控件距屏边 `16 pt`。
  - 手机输入框静息底距：`ADR-0010:157` 写 `24 pt` vs `DESIGN.md:935` 写 `42–44 pt`（安全区 34 + 8–10）。
- **哪边更新**：`DESIGN.md` 第 1–6 节与第 10 节第 11–15 条更新；`ADR-0010` 正文及 `DESIGN.md` L920/L923 旧条目过时。

#### 15. PR #78 内部 ADR 残留旧句且指向仓库外文档
- `docs/adr/0023-mac-mini-primary-node.md:5` 写「同一台机器仍给 iPhone 编译、签名、装机（ADR-0015）」，但同文件第 40 行与 `docs/adr/0015:18,23` 写「iPhone 平时在 Windows 的 WSL 链路里编，Mac 上的 Xcode 只在要用模拟器、量帧时才开」（提交 `313a0f3` 改回 WSL 主链时漏改了 ADR-0023 第 5 行）。
- `docs/adr/0013:5,47` 正文仍残留「大脑只有一个，放在家里 NAS 上」「大脑只在 NAS 上跑」；`docs/adr/0015:3` 仍把大脑指向 `(ADR-0014)`。
- `docs/adr/0002:3`（PR #78）写「第一期范围改以**需求确认稿第 7 节**为准」，但该确认稿**不在仓库内**，只存在于外部，任何只读仓库的代理都看不见第一期范围定义。

---

### 2.3 GLOSSARY / 手册 / README / AGENTS.md 与最新决定之间的矛盾

#### 16. `README.md`、`docs/v2-handbook.md`、`docs/v2-review.md`、`GLOSSARY.md` 全面滞后或半新半旧
- **`README.md`**：`origin/main` 的 L3 写「Go 全平台重写：用一套 Go 代码和 MyGo 原生 UI」；PR #85（L3, L5-7）虽然加了 `## TypeScript 大脑` 一节，PR #86（L68-69）加了 iOS 致谢，但两者**都没改 L3 的项目定位**，且 `README.md` 正文完全没介绍 `ios/` 目录。
- **`docs/v2-handbook.md`**：全文 304 行仍是第一版（MyGo + `sky-valley/pi` + 香港 VPS 主节点 + 朱印「克」/朱砂红 L236 + 两端对齐 L260），已被第二版彻底推翻，但既未标注作废也未归档。
- **`docs/v2-review.md`**：全文 117 行是老 Swift 仓 `batch-0.38` + `mygo@v1.0.0-beta.9` 的早期评审稿，已无指导意义。
- **`GLOSSARY.md`**：`main` 上全是第一版定义；PR #78 更新了「节点/大脑/主节点/备用节点/纪元/让位/客户端/会话/模型服务」，但同文件后半段仍残留多节点旧说法——`L104`「节点上限不同步」、`L114`「节点插件（跑在远端节点上的技能和 MCP）」、`L122`「卡片（电脑端 MyGo ADR-0012）」、`L144`「主文件夹：每位助手在每个节点上各有一个……各节点的主文件夹互不同步」。

#### 17. `AGENTS.md` 与 `docs/agents/*.md` 落后于当前工程现实与分工
- **检查命令不全**：`AGENTS.md:13`（main）和 `docs/agents/orchestration.md:23` 只写 3 项 Go 检查；PR #85 `AGENTS.md:13` 补了 `pnpm typecheck/lint/test`，但**漏了 iPhone 的 Swift 检查**（`clio-ios.ps1 test` / `build`），与 PR #78 `ADR-0013:35`「检查命令……iPhone 端另跑 Swift 检查（主人 2026-12-13 同意）。在引入 TypeScript 大脑的同一个 PR 里改 AGENTS.md」不一致。
- **Codex 职责过时**：`AGENTS.md:31`（PR #85 未改）和 `docs/agents/routing.md:17` 仍写 Codex 负责「Go 底座 / Go 业务代码」，实际 Codex 现在写的是 TypeScript 大脑和 Swift iOS 客户端。
- **Grok 分工过时**：`AGENTS.md:34` 与 `docs/agents/routing.md:21` 写 Grok Build「只在重大决定（L3）时挑毛病」，而记忆 `grok-build-quota.md:15`（2026-12-13）改为「12-15 到期前优先派文档、调研、只读审查、构建试验，省 Codex 额度」。
- **能力表日期滞后**：`docs/agents/capabilities.md:3` 仍写 `查询日期：2026-12-11`（PR #80 只改了第 11 行 Grok 说明，未刷新日期与其余行）。
- **流程规矩名存实亡**：`AGENTS.md:39,41` 要求「每个任务对应一个 issue」「所有 PR 先由总指挥审查」，但 10 个开着的 PR 中 9 个没建 Issue，8 个在 GitHub 上没有审查评论。

---

### 2.4 PR 描述与实际 diff 之间的矛盾（含脱敏遗漏）

| PR | PR 描述 / 文档写的 | 实际 diff 里的 | 哪边为准 / 问题 |
| --- | --- | --- | --- |
| **#78** | 描述 L49 写「**只改 `docs/adr/`**，不动代码」；L54/L58 仍写「0006 按一个大脑放 NAS」「0015 用 xtool 构建」 | 实际还改了根目录 `GLOSSARY.md`（+34/-14）；后半段英文 Update 覆盖了 L54/L58 但未删改上文 | 以 diff 为准；描述自相矛盾 |
| **#79** | 描述只提了 3 个 CLI 入口，未提 `brain-chatgpt`；`deploy/vm/README.md:22` 写「**入口只能是那三个**」 | 提交 `4c5969d` 后 `deploy/vm/cage/egress-check:27` 与 `listeners.yaml:3-24` 实际有 **4 个入口**（多了 7894 `brain-chatgpt`） | 以代码 diff 为准；`deploy/vm/README.md:22` 写错 |
| **#81** | 描述写「**Six** Grok Build research reports」，对照表仅 6 行 | 实际 diff 含 **7 个文件**（`88716cc` 追加了 `hanaagent-humane.md` 482 行） | 以 diff 为准；另 `humane-agent-layer.md:4,6-9` 与 `t3code-audit-client.md:199` 残留仓外本机死链（`F:/work/Antigravity/grok-context/...`） |
| **#82** | 描述写「Checked for personal info: none found」 | `docs/research/v2-remote/orca.md:3` 保留了本机 Windows 用户目录绝对路径（`C:\Users\<本机用户>\AppData\Local\Temp\grok-src\orca`） | **公开仓脱敏遗漏**，合并前必须删掉该绝对路径 |
| **#85 vs #87** | PR #85 `deploy/brain/README.md:14` 与 `install.sh:24` 要求在 `brain.env` 填 `DEEPSEEK_API_KEY` | PR #87 已按记忆 `keys-entered-by-owner-in-app.md` 改成 App 填写并从 `install.sh:24` 移除了该项（但 `install.sh:24` 未补 `# CLIO_CHATGPT_PROXY=` 提示注释） | PR #87 更新 |
| **#86** | 描述「扫码配对」与「没做的」仍写「钥匙串部分没写，留给总指挥。现在退出 App 后要重新配对」 | 提交 `758fc46` 与 `c9a3f85` 已在本分支补齐 `KeychainSecureStore.swift`（113 行）和 `pair-qr.ps1`（65 行），仅写在后续评论中 | 以代码 diff 和评论为准；主描述过时 |

---

### 2.5 调研文档（PR #80/#81/#82）与最新拍板之间的落差

以下调研报告写于 2026-12-13 早些时候，当天更晚被 ADR-0015 / ADR-0016 / ADR-0022 / ADR-0023 或 PR #87 推翻，但正文开头仍标「已采纳」或未标「已被取代」：

- PR #80 `docs/research/v2/README.md:3`：仍写「现行决定看 `docs/adr/0013` 到 `0021`」，遗漏了 `0022`、`0023`。
- PR #80 `docs/research/v2/mac-mini-ios-dev.md:1,9`：开头写「状态：已采纳」，前提是 Mac mini 当 iPhone 主编译机，已被 ADR-0015:18,23 改为 WSL 主链、Mac 辅助。
- PR #80 `docs/research/v2/codex-and-gemini-cli.md:1`：开头写「状态：已采纳」，内容围绕 Codex app-server 和 `gemini-cli` ACP，已被 ADR-0016（改 `agy`）和 PR #87（ChatGPT 改 `pi-ai`）大幅取代。
- PR #81 `docs/research/v2-base/mac-mini-hub.md:9`：结论「现在不把大脑搬上 Mac mini（方案 A）」，已被当晚主人拍板的 ADR-0023（Mac mini 当主节点）推翻，正文未标注。
- PR #82 `docs/research/v2-remote/remote-apps-and-mac-node.md:5-6,12`：方案是在 Mac 上跑 Lima 2GiB Linux 虚拟机做 CLI 笼子，已被当晚深夜主人拍板的 ADR-0023:9-19（Mac 上不做笼子、直接装 CLI 走 TUN）推翻，正文未标注。

---

### 2.6 记忆内部及记忆与仓库文件之间的矛盾

- **`t3code-main-reference.md:14` vs `brain-stack-decision.md:14`**：前者（2026-12-13 03:36Z）把 `chatgpt.com/backend-api` 列为「红线不学」；后者（2026-12-13 后续改定）改为使用 `pi-ai` 的 `openai-codex` 直连 `chatgpt.com/backend-api/codex/responses`。**后者更新**，前者未改。
- **`brain-stack-decision.md` 内部四轮叠加**：L17（大脑留 NAS）、L19（Mac mini 主节点 + Linux 虚拟机笼子）、L20（16GB 下笼子留 NAS / Lima 2GiB，且标「待主人逐条确认」）、L29（深夜改定 Mac 直接装 CLI + TUN 不做笼子）并存在同一文件里，读者容易把旧段落当现行决定。**以 L14 和 L29–L30 为最新**。
- **`needs-first-ui-priority.md:11`**：仍写「数据在自己的 VPS」（实际已在 ADR-0014/0022/0023 改为家里 Mac mini 主节点 + NAS 存数据备份，VPS 只放解不开的加密冷备份）。
- **`design-decisions-stick.md:11`**：写界面依据是外部 claude.ai 文档 `C1Hb3nmfSQ9pvvPskQNnDh`（《Clio 新版完整方案》），但仓库里没有该文档（仓库内能看到的是 `DESIGN.md` 与 `docs/research/taotu/`），子代理在仓库内无法核对原文。

---

## 三、合并会不会撞车

### 3.1 跨 PR 重叠文件与 `git merge-tree` 实测结果

在 `origin/main`（`6196541`）上对全部 8 个直接以 `main` 为 base 的 PR（#78、#79、#80、#81、#82、#83、#85、#86）做了两两全组合 `git merge-tree --write-tree` 冲突实测，并核对了叠加 PR（#87、#88）的文件交集：

| 重叠文件 | 涉及 PR | `git merge-tree` 实测 | 具体撞车点与处理办法 |
| --- | --- | --- | --- |
| **`.gitattributes`** | **#79** vs **#85**（及叠层 **#87**） | **唯一真冲突（ExitCode 1）** | 两边都在第 5 行 `testdata/** text eol=lf` 后紧接追加：#79 加 `deploy/** text eol=lf`；#85 加 `brain/src/cli.ts`、`deploy/brain/*.sh`、`deploy/brain/*.service`。`deploy/**` 已完全覆盖 `deploy/brain/*`，合并解冲突时只需保留 `deploy/** text eol=lf` 和 `brain/src/cli.ts text eol=lf` 即可。 |
| **`README.md`** | **#85** vs **#86**（及叠层 #87/#88） | **无文本冲突（ExitCode 0）** | #85 改在第 5 行和第 66 行（`- [Pi]` 后），#86 改在第 68 行（`- Windows 凭据管理器` 后），中间隔两行未改文本，可自动合；但合完后 L3 仍写「Go 全平台重写 + MyGo」，且缺 `ios/` 章节，需后续单开 PR 重写 README。 |
| **`AGENTS.md`** | 仅 **#85**（及 #87） | 无冲突 | 其余 9 个 PR 未碰，但 #85 漏补 Swift 检查和职责更新，合后需补修。 |
| **`brain/*`、`protocol/*`、`deploy/brain/*`** | **#85** → **#87** | **叠层依赖（非并发冲突）** | #87 的 base 是 #85 分支 `t3/typescript-brain-foundation`（`327afe0`）。**关键坑**：如果用 GitHub 的 **Squash Merge** 合并 #85，#87 不会干净自动转到 `main`，会产生重复提交冲突，合并 #85 后必须先 rebase #87 到新 `main`；若用 **Create a merge commit** 合 #85，则可直接把 #87 base 改到 `main` 后无冲突合并。 |
| **`ios/*`** | **#86** → **#88** | **叠层依赖（非并发冲突）** | #88 的 base 是 #86 分支 `t3/ios-client-tailscale-protocol`（`c9a3f85`）。与 #85→#87 同理：普通 merge 最省事；若 squash merge #86，必须先 rebase #88 再合。 |
| 其余所有文件（`docs/adr/`、`docs/ops/`、`docs/research/`、`deploy/vm/`、`deploy/headscale/`） | #78、#79、#80、#81、#82、#83 | **零冲突（全部 ExitCode 0）** | 彼此路径完全隔离。 |

> **运行时隐性撞车提醒（不是 Git 冲突，但部署顺序不能错）**：
> 1. **协议版本配对**：#88（iOS 模型设置）依赖 #87（大脑 `models.*` 协议）。不要把 #88 连向只合了 #85 的大脑（大脑会返回 `invalid_message`）。
> 2. **账号顺序**：#79 `deploy/vm/cage/clio-firewall-load:6` 引用了 `clio-brain` 系统账号（`deploy/vm/README.md:40` 写明需先跑 #85/#87 的 `deploy/brain/install.sh` 建号再加载防火墙）。

### 3.2 最省事的合并顺序

前提：合并前先把**公开仓脱敏与硬错误**修掉（至少清理 PR #82 `orca.md:3` 的本机绝对路径、PR #81 的死链、PR #79 `deploy/vm/README.md:22` 的入口数量笔误；若不想改别人分支，也可合入后立即在下一步清理 PR 中一次性修掉——**唯独 PR #82 的脱敏问题建议合前就改掉，不要让本机绝对路径进 `main` 历史**）。

1. **第 1 批（零冲突基础设施与档案，顺序任意）**：`#83`（VPS 已生效的 Headscale ACL）→ `#80` → `#81` → `#82`（修完脱敏后）→ `#78`（架构 ADR，或合完立刻紧跟一份 ADR 修正 PR）。
2. **第 2 批（后端大脑，解唯一冲突）**：先合 `#79`（带 `deploy/** text eol=lf`）→ 在 `#85` 上解 `.gitattributes` 冲突（仅需 2 行）并合 `#85` → 把 `#87` base 切到 `main`（若 #85 用了 squash 则 rebase #87）后合 `#87`。
3. **第 3 批（iOS 客户端，无冲突）**：合 `#86`（`README.md` 自动合无冲突）→ 把 `#88` base 切到 `main`（若 #86 用了 squash 则 rebase #88）后合 `#88`。
4. **第 4 批（收口清理 PR）**：在最新 `main` 上统一发 1–2 个清理 PR，一次性修正 ADR 矛盾、README、AGENTS.md、GLOSSARY 与历史手册标记（见五、5.2）。

---

## 四、还没定的事（全仓库「待定 / 待核对」汇总表）

共汇总出 **25 条**（按「是否挡着下一步」排序，标红星 ★ 的为**已挡住当前或近期下一步**的事项）：

| 编号 | 挡着哪一步 | 出处（文件:行号） | 还没定的事项 | 当前实情（看文件核实） |
| --- | --- | --- | --- | --- |
| **T1 ★** | **挡 PR #78/#87 合并口径** | `docs/adr/0016:15`（#78） | ChatGPT 登录走 Codex app-server 还是直连（是否算官方允许） | **代码已先跑了**：PR #87 已改用 `pi-ai` `openai-codex` 直连 `chatgpt.com/backend-api/codex/responses`；需主人正式拍板认领并改 ADR-0016 |
| **T2 ★** | **挡主备切换代码（Mac 到货即需）** | `docs/adr/0022:100`（#78） | 硬切防双主：主节点要不要向 NAS 定期「续租」才能写？ | 尚未定；ADR 写明「写大脑的主备代码之前定下来」 |
| **T3 ★** | **挡主备切换 & VPS 冷备份** | `docs/adr/0014:40`、`0022:51,101`（#78） | 数据目录主加密钥匙和 VPS 加密冷备份解密钥匙放哪、如何开机解开？ | PR #87 已在数据目录生成明文 `model-keyring.key`（未进 ADR）；VPS 冷备份钥匙仍完全未定 |
| **T4 ★** | **挡 Mac mini 到货部署（约 12-16）** | `docs/adr/0023:44`（#78） | Mac 停电后经 NAS 跳板 SSH 解锁 FileVault，登录密码放哪、怎么做手机点一下？ | 尚未定（密码不进仓库也不明文存 NAS） |
| **T5 ★** | **挡 Mac mini 到货实测（约 12-16）** | `docs/adr/0023:45,60`（#78） | Mac 解盘但无人登图形界面时，登录钥匙串上锁，三家官方 CLI 能否读到登录态？ | 需等 Mac 到货实测后再定 |
| **T6 ★** | **挡 NAS 接管后用 Gemini** | `docs/adr/0016:19,57`、`0020:21`、`0023:62`（#78） | Google Antigravity 命令行 `agy` 有没有 Linux 版？ | 待核对；核对前 NAS 笼子（PR #79）里仍是旧的 `gemini-cli` |
| **T7 ★** | **挡 Mac 上线后接考证知识库** | `docs/adr/0019:3,12-13`、`0023:47`（#78） | 知识库留在 NAS 虚拟机本机，Mac 大脑怎么连它？硅基流动用哪个向量模型？索引如何同步（NAS 同步 vs rsync）？ | 3 个子项均未定；不暴露到私人网络的前提下跨机访问方式空白 |
| T8 | 挡插话与排队开发 | `docs/adr/0021:24,26`（#78）、PR #85 描述 | 生成期间发消息怎么处理（PR #85 暂拒 `session_busy`）；排队上限多少；如何从普通插话里认出「纠正」立即打断？ | 未定；与 ADR-0011 默认插话的落差需定稿 |
| T9 | 挡审批与工具落库（Go→TS 对照迁移） | `docs/adr/0021:20,50`（#78） | ADR-0005 的「崩溃重启最多三次计数」要不要按新事件表保留？ | 未定；对照表里这一项空着 |
| T10 | 挡长会话压缩实现 | `docs/adr/0017:24`、`0021:34`（#78） | 上下文压缩阈值是多少？空闲压缩的「一段时间」和「缓存快过期」具体数字？ | 未定 |
| T11 | 挡记忆摘要层实现 | `docs/adr/0017:12`（#78） | 后台记忆整理用哪家便宜小模型、多久跑一次？ | 未定（PR #85 暂用当前会话模型直接提候选） |
| T12 | 挡后台推送通知 | `docs/adr/0022:104`（#78） | 自建 ntfy 要不要借公共上游叫醒锁屏 iPhone？ | 未定 |
| T13 | 挡第二阶段正事/编程引擎选型 | `docs/adr/0022:102`（#78） | 正事（写代码、改文件）要不要用锁死版本的 `t3 serve` 当干活子系统？ | 未定 |
| T14 | 挡官方 CLI 首次登录体验 | `docs/adr/0016:21`、`0020:41`（#78） | 无头节点上官方 CLI 首次开浏览器登录怎么最省事？ | 待试（GPT 已改设备码，主要剩 Claude Code / `agy`） |
| T15 | 挡多模型故障切换 | `docs/adr/0016:50`（#78） | 模型分组的默认先后与界面排法（学 Minis Bot，细则未写） | 未定 |
| T16 | 挡正文富文本精修 | `docs/adr/0015:39`（#78） | iPhone 表格、代码块、公式用旧 Clio CoreText 还是补 `MarkdownView`（MIT）？ | 待对比实测 |
| T17 | 挡回复内联控件/小应用 | `docs/adr/0018:11,15`（#78） | 网页小应用放大全屏的入口；从 AG-UI 借用哪些事件名？ | 未定 |
| T18 | 挡设置页完整版 | `docs/adr/0017:14`（#78）、`0020:33`（#78）、Issue #71 | 记忆页完整交互（等使用描述）；预期出口地址 1 框还是 IPv4/IPv6 各 1 框；App 锁要不要做？ | 未定（PR #86 已有最小版记忆页） |
| T19 | 挡日常人味定型 | PR #85 描述 | 默认助手的正式名字与性格真机对话验收（当前为 `default`） | 待真机聊过再定 |
| T20 | 挡电脑端与视觉精调 | `DESIGN.md:942`（main） | 电脑端发送快捷键（Enter 还是 Ctrl+Enter）；输入框撑高要不要套动效包；若干标「待校准」的真机视觉参数 | 留待真机与桌面端校准 |
| T21 | 不挡第一期 | `docs/adr/0022:103`（#78） | 香港 VPS 什么时候才当备用大脑？ | 第一期明确不当 |
| T22 | 不挡第一期 | Issue #62 | 「工作区」与主文件夹/授权文件夹的关系（需同步改 GLOSSARY） | 第二期再排 |
| **T23（已实作未回写）** | 不挡（仅文档滞后） | `docs/adr/0020:25`（#78） | NAS 笼子各 CLI 入口放行域名清单标「待定」 | PR #79 `deploy/vm/egress/listeners.yaml:25-46` 已写出 4 份清单（唯 Gemini 需核对 `agy` 域名），ADR 未消待定 |
| **T24（已实作未回写）** | 不挡（仅文档滞后） | `docs/adr/0021:10,49`（#78） | 命令缺请求号 `id` 如何拒绝标「待定」 | PR #85 `protocol/src/index.ts:60-72` + `server.ts:163-164` 已实现：Zod 严格校验拒绝并回 `invalid_message`，ADR 未消待定 |
| **T25（状态滞后）** | 不挡（待清理） | `docs/agents/evaluation.md:17-19`（main） | 子代理崩溃续跑、Matt Pocock skills、多 worktree 并行仍标「待验证」 | 属于初始化评估记录，未持续更新 |

---

## 五、建议怎么整理

### 5.1 需要主人拍板的 5 道大白话选择题

> 提示总指挥：按记忆 `one-question-at-a-time.md`，下面 5 题不要打包一次性丢给主人，每次只拿一道题问，按顺序拍板。

#### 问题 1：ChatGPT 聊天怎么接，原红线要不要放宽这一条？
现在仓库里自相矛盾：架构文档（ADR-0016）写「绝不调 `chatgpt.com/backend-api`、不自己存令牌」，但 NAS 上已经跑起来的 PR #87 因为官方 Codex 工具关不干净，改成了用开源库 `pi-ai` 走设备码登录、加密存本机文件、直接发不带工具的请求。
- **A（推荐）**：就按现在 PR #87 跑通的来。只给自己用、零工具、登录文件不离开主节点；把 ADR-0016 和记忆改成如实记录这条做法和风险，其余 5 条红线（不读 Claude 令牌、不调 Claude 用量内部接口等）照旧守死。
- **B**：死守原红线。撤掉 PR #87 里的 `pi-ai` ChatGPT 登录，GPT 闲聊改填 OpenAI API 密钥，或者等官方 Codex 支持彻底关工具再说。

#### 问题 2：10 个积压 PR 先合并对齐主线，还是先装手机实测再合？
现在 10 个 PR 全飘在分支上，线上 NAS 跑的是 PR #87，VPS 跑的是 PR #83，`main` 上却还是第一版 Go 代码。
- **A（推荐）**：先把有明显脱敏/硬伤的两三处小问题改掉（如 PR #82 的本机路径），立刻按顺序把这 10 个 PR 合进 `main`，让仓库和线上重新对齐，再发一个收口 PR 修齐矛盾文档；同时装 PR #88 上真机实测。
- **B**：先不合任何 PR，直接用现在分支上的 #88 装机、和 NAS 上的 #87 跑通真机聊天，确认能用后再一口气清理并合进 `main`（短期见效快，但分支越拖越难理）。

#### 问题 3：第一版 Go + MyGo 代码和 14 个老 Issue 怎么处置？
仓库 `main` 上还有整套 Go + MyGo 代码和 14 个第一版未关 Issue（还挂着「可领取」标签），容易让干活的 AI 误读成还在做 Go 版。
- **A（推荐）**：照 ADR-0013 原约定，Go 代码暂时留着当测试对照（等核心安全测试全部搬成 TypeScript 再单独 PR 删掉）；但**现在就把 14 个老 Issue 理干净**——已经作废的 8 个 MyGo 票直接关掉写明原因，需求还有效的 6 个（阅读设置、工作区、设置清单、优雅流式、插话排队、助手）改成第二版口径或重开。
- **B**：现在就把 Go 业务代码（`cmd/`、`internal/`）直接移除出主线（git 历史和 `probes/` 保留），只留 TypeScript + Swift，彻底告别两套代码两套检查。

#### 问题 4：Mac mini 到货后，主备切换要不要「防双主续租」和怎么管「冷备份钥匙」？
这俩问题挡着写 Mac↔NAS 主备切换代码，拆成两小问逐一确认：
- **4a（防双主）**：
  - **A（推荐）**：不搞续租，平时 NAS 重启也不耽误 Mac 聊天。万一哪天 Mac 彻底失联不得不硬切 NAS，由你手动点确认，接受极小概率下 Mac 回来后多写的那几句会被隔离让你自己看一眼。
  - **B**：加上「向 NAS 续租」，Mac 连不上 NAS 超过几分钟就自动停写，绝不出现两边各写各的，但代价是 NAS 重启升级时 Mac 也不能发消息。
- **4b（冷备份解密钥匙）**：
  - **A（推荐）**：VPS 上的加密冷备份用一把你记在自己密码管理器里的恢复口令解开（不放 Mac 也不放 VPS）；平时加密 DeepSeek 密钥继续用现在数据目录的钥匙文件，换主节点嫌搬钥匙麻烦就在 App 里重新贴一次 DeepSeek 密钥。
  - **B**：专门设计一套统一主钥匙托管与开机自动解锁方案（更安全但复杂度高，会拖慢第一版落地）。

#### 问题 5：iPhone 界面现在不完全合 `DESIGN.md`，什么时候按设计稿精修？
PR #86/#88 为了先把功能跑通，顶栏右边暂时放了「新对话」而非「设置」，缺了头像和思源宋体，模型设置页也用了系统红色按钮和未入档字号。
- **A（推荐）**：先拿 PR #88 上真机把配对、私网、DeepSeek 和 GPT 聊天全部跑通；跑通后立刻派猫猫对照 `DESIGN.md` 出一份差异整改单，再由 Codex 一次性把 UI 改齐。
- **B**：先不合 PR #86/#88，现在就把 UI 全改成严格符合 `DESIGN.md` 再装机测试（会推迟首次真机联调）。

---

### 5.2 分步整理清单（按先后顺序）

角色分工严格依据 `AGENTS.md:26-41` 与 `docs/agents/routing.md:5-22`（总指挥 = Claude 主线程；核心开发 = Codex；设计与调研 = 猫猫/Antigravity；测试与辅助 = Pi；重大决策反方审查 = Grok Build，额度到 2026-12-15）。

| 步骤 | 做什么 | 改动文件 / 对象 | 为什么排在这一步 | 谁来做（风险级） |
| --- | --- | --- | --- | --- |
| **第 1 步** | **向主人逐题确认问题 1、2、3**（ChatGPT 路线口径、合并策略、老 Issue 处置） | 无代码改动（主人拍板） | 这三项决定后续 ADR 怎么改、PR 怎么合、老 Issue 怎么关 | 总指挥（L0/L4） |
| **第 2 步** | **合并前最小纠偏与脱敏** | PR #82 `docs/research/v2-remote/orca.md:3`（删本机用户绝对路径）；PR #81 `humane-agent-layer.md`、`t3code-audit-client.md`（清仓外死链）；PR #79 `deploy/vm/README.md:22`（改「三个」为「四个」）；更新 PR #78/#81/#86 的过时描述并补齐未留评 PR 的审查意见 | 防止本机路径进入公开 `main` 历史；满足 `AGENTS.md:9-10,41` 合前审查要求 | 总指挥或派 Pi 改文档，总指挥复核（L1；#79/#83/#85/#87 安全审查限总指挥） |
| **第 3 步** | **按依赖顺序合并 10 个 PR 到 `main`** | 顺序：`#83` → `#80/#81/#82` → `#78` → `#79` → `#85`（解 `.gitattributes` 唯一冲突）→ `#87` → `#86` → `#88`（**尽量用 merge commit** 避免叠层 #87/#88 冲突） | 结束「线上跑未合并分支、main 还是旧版」的分裂状态；解除后续所有工作在旧分支上叠罗汉的风险 | 主人批准合入，总指挥执行解冲突与验证（L4） |
| **第 4 步** | **发一个「文档与规矩统一收口」PR** | ① 按问题 1 结论修订 ADR-0016（及同步消除 ADR-0006/0013/0014/0015/0020/0021/0022/0023 中已落后于代码的矛盾和已落地的待定）；② 补标 ADR-0009/0010/0011/0012 与 ADR-0005 的第二版状态；③ 清理 `ADR-0010` 与 `DESIGN.md` 内部打架的旧条目（朱印/两端对齐/旧尺寸）；④ 改 `README.md` L3 定位并补 `ios/` 说明；⑤ 给 `docs/v2-handbook.md`、`docs/v2-review.md` 和过时调研报告加「已归档/被 ADR-00xx 取代」顶栏；⑥ 补齐 `GLOSSARY.md` 残留词条；⑦ 更新 `AGENTS.md`（补 Swift 检查、更新 Codex 职责和 Grok 规则）与 `docs/agents/*.md`；⑧ 清理总指挥记忆目录中的过时段落（`t3code-main-reference.md`、`brain-stack-decision.md`、`needs-first-ui-priority.md`） | 把全仓所有「互相打架的说法」一次清零，避免后续任何子代理再读到矛盾规范 | Pi 整理文档与归档（L1/L2），总指挥审并亲自写 ADR 修订与记忆更新（L3） |
| **第 5 步** | **清理 GitHub Issues** | 关掉 8 个彻底作废的第一版 MyGo 票（#7/#12/#14/#15/#16/#19/#25/#26）；更新或重开 6 个仍有效的需求票（#23/#27/#54/#62/#71/#76）去掉 MyGo 约束；为后续第二版任务逐一建新 Issue 并打 `agent:*` 标签 | 恢复 `AGENTS.md:39` 轨道，防子代理领错老票 | 总指挥（L1） |
| **第 6 步** | **真机安装 PR #88 并跑通首次端到端联调** | 不改代码，按交接说明跑 `clio-ios.ps1 device` + `pair-qr.ps1` + App 填 DeepSeek 密钥 + ChatGPT 登录 + 真机对话，核对交接文档列出的 5 项真机风险（SOCKS5 WebSocket、Origin 头、跟底、手势冲突、登录断线重连） | 验证当前已写代码到底能不能真用，把真实问题暴露出来再修 | 主人（插线/解锁/填密钥登录）+ 总指挥排查 |
| **第 7 步** | **补齐大脑人味缺口 & Mac mini 上线准备**（待主人拍板问题 4 后） | ① `brain/src/prompt.ts`、`assistants.ts`、`storage/schema.ts`：补 HanaAgent 4 项人味缺口（凌晨 4 点逻辑日、全局「我的资料」、正事暂停计时、未改助手读内置模板）；② `brain/src/config.ts` & `deploy/brain/`：解除 `tailscale0` 硬编码以支持 macOS + 补 launchd；③ 核对 `agy` 是否有 Linux 版并同步更新 `deploy/vm/cage/clio-cli`；④ 推进 Go→TS 61 条基线测试中剩余安全与审批用例的迁移（全部过审后再单开 PR 移除旧 Go 业务代码） | 按主人需求优先级（美观流畅 > 人味 > 自主可控），且为 Mac mini 到货（约 12-16）扫平代码硬阻塞 | Codex 在独立 worktree 写代码，总指挥审查（L2/L3）；安全代码（主备/审批/密钥）限总指挥或 Codex 写并由总指挥审 |
| **第 8 步** | **iPhone 界面按 `DESIGN.md` 全面精修**（按问题 5） | `ios/Packages/ClioKit/Sources/ClioUI/*`（顶栏右改设置、补头像与两行问候、消除 `32 pt` 芯片与 `15/13.5 pt` 裸字号、去红色 `.destructive` 按钮、校准 `1.65` 行高与思源宋体、接 CoreText/GRDB、补往上翻页与选助手） | 兑现主人第一优先级「界面美观流畅」与 `DESIGN.md` 硬规范 | 猫猫（Antigravity）先出视觉差异清单与走查意见（只读/出规范），Codex 改 Swift 代码，总指挥审设计与代码（L2） |
