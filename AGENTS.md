# AGENTS.md

`CLAUDE.md` 指向本文件。

- 用中文简明回复；不确定产品或命名决定先问主人。
- 日常改动一律在分支上做，开 PR，不直接推 main。
- 合并到 main 要主人同意。
- 打版本号、发 Release 只在主人明确说「发」时做；不 force push。
- 不提交密钥、公司信息（含 logo）、用户照片或个人信息（署名写 `lllhr94`）。
- GitHub Issues 是公开的，issue 里不写真名、公司信息、密钥或未脱敏日志。
- GPL-3.0：DSH Go（AGPL）、Open Minis（GPL）只学思路，不抄代码和素材；MIT 或 Apache-2.0 的代码可以改编，但要在 README 致谢。改编时保留原版权声明。
- 改动后运行 `gofmt -l .`、`go vet ./...` 和 `go test ./...`，全部通过才能提交（`gofmt -l .` 没有任何输出才算通过）。
- 提交信息用英文，一次只提交一件事。

## Agent skills

### Issue tracker

Issues 和 spec 记在 GitHub Issues（`lllhr94/clio-go`），用 `gh` CLI。See `docs/agents/issue-tracker.md`.

### Domain docs

单上下文：根目录 `GLOSSARY.md` + `docs/adr/`。See `docs/agents/domain.md`.
