# 实测记录

只记真实跑过的结果。没测过的写「待验证」，不写「通过」。

## 2026-12-11 初始化

| 编号 | 测什么 | 用谁 | 结果 |
|---|---|---|---|
| INIT-1 | 能不能读懂自己的角色、列出工具 | Codex gpt-6.2-sol | 通过 |
| INIT-2 | 同上 | Antigravity | 失败：没登录 |
| INIT-3 | 同上 | Pi deepseek-v4.1-flash | 通过 |
| INIT-4 | 同上 | Grok composer-2.5 | 通过 |
| INIT-5 | 在单独的 worktree 里改文件，不影响主工作区 | Codex | 通过 |
| INIT-6 | 中途取消，取消原因能传回来 | — | 通过 |
| INIT-7 | 指定不存在的模型，会直接被拒 | — | 通过 |
| — | 用 AskUserQuestion 向主人提选择题 | Claude | 通过 |
| — | 子代理崩溃后能不能接着做 | — | 待验证 |
| — | 子代理能不能用上 Matt Pocock skills | — | 待验证 |
| — | 几家同时在不同 worktree 里改文件 | — | 待验证 |
