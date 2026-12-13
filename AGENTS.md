# AGENTS.md

`CLAUDE.md` 指向本文件。

- 用中文简明回复；不确定产品或命名决定先问主人。
- 日常改动一律在分支上做，开 PR，不直接推 main。
- 合并到 main 要主人同意。
- 打版本号、发 Release 只在主人明确说「发」时做；不 force push。
- 不提交密钥、公司信息（含 logo）、用户照片或个人信息（署名写 `lllhr94`）。
- GitHub Issues 是公开的，issue 里不写真名、公司信息、密钥或未脱敏日志。
- GPL-3.0：DSH Go（AGPL）、Open Minis（GPL）只学思路，不抄代码和素材；MIT 或 Apache-2.0 的代码可以改编，但要在 README 致谢。改编时保留原版权声明。
- 先找现成的再自己写：做任何组件前，先查 GitHub 上有没有现成方案，能直接当依赖用就用。确认都不合适才自己写，并在 PR 或 ADR 里写明查过哪些、各自为什么不行（许可证、能否编进 iOS、依赖体积、维护状况）。
- Go 代码仍在主线时，改动后同时运行 `gofmt -l .`、`go vet ./...`、`go test ./...` 和 `pnpm typecheck`、`pnpm lint`、`pnpm test`。全部通过才能提交，`gofmt -l .` 须无输出。
- 提交信息用英文，一次只提交一件事。

## Agent skills

### Issue tracker

Issues 和 spec 记在 GitHub Issues（`lllhr94/clio-go`），用 `gh` CLI。See `docs/agents/issue-tracker.md`.

### Domain docs

单上下文：根目录 `GLOSSARY.md` + `docs/adr/`。See `docs/agents/domain.md`.

## 团队分工

| 角色 | Agent | 负责 | 不碰 |
|---|---|---|---|
| 总指挥 | Claude（只限和主人直接对话的主线程） | 拆任务、写验收标准、派活、审所有 PR、写安全相关的核心代码 | — |
| 核心开发 | Codex | Go 底座、会话、存储等业务代码 | — |
| 设计与调研 | Antigravity | 界面原型、视觉与排版、交互细节；查资料、比方案，结论写进 `docs/research/` | 不直接改正式业务代码 |
| 测试与辅助 | Pi | 补测试、做移植翻译、写文档、批量杂活 | 安全相关代码 |
| 反方审查 | Grok Build | 只在重大决定（L3）时挑毛病；额度到 2026-12-15，之后只作备用 | 不写正式代码 |

- 你被派来做子任务时，只做分到的那一件，不当总指挥，不再往下派活。
- 派活、分级和审查的规矩见 `docs/agents/orchestration.md`、`docs/agents/routing.md`；各家现在能不能用见 `docs/agents/capabilities.md`。
- 安全相关代码（审批、污点追踪、密钥与钥匙串、节点配对与授权）只由总指挥或 Codex 编写，必须经总指挥审查。
- 每个任务对应一个 issue，用 `agent:claude` / `agent:codex` / `agent:antigravity` / `agent:grok` / `agent:pi` 标签标明负责方。领任务前先确认标签是自己的。
- 每个任务在独立 worktree 和分支上完成，开 PR，不直接推 main。
- 所有 PR 先由总指挥审查：跑四项检查、核对是否符合 ADR，给出「建议合并」或「要改」；最终由主人合并。
- 上下文快满或要换人接手时，用 `/handoff` 写交接说明。
