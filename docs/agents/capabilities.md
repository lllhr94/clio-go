# 各家现在能用什么

查询日期：2026-12-11。模型会变，派活前用 `orchestrator_capabilities` 重新查一次，有变化就改这张表。

| Agent | 可用模型 | 状态 | 备注 |
|---|---|---|---|
| Codex | gpt-6.2-sol、gpt-6.2-astra、gpt-6.1-terra、gpt-6.1-sol、gpt-6-sol、gpt-6-astra、gpt-6-luna、gpt-5.6-luna | 能用 | 能开单独的 worktree |
| Claude | opus-5-5、sonnet-5-5、fable-5-2、haiku-5-5 | 能用 | 总指挥本身；子代理只能以 Claude 的名义干活 |
| Antigravity | gemini-4-neon、gemini-4-carbon、gemini-4-hydrogen 等 | 能用 | 跑命令要主人点批准，派活尽量只读文件 |
| Pi | deepseek-v4.1-flash（只有这一个） | 能用 | 适合便宜的杂活 |
| Grok Build（cursor 提供方） | grok-4.7、grok-4.6 等 Grok 系列 | 能用，额度少 | 订阅 2026-12-15 到期，之后只作备用。套餐只含 Grok 系列模型，Claude Opus 等不在套餐内（2026-12-13 实测派 Opus 报 not included） |

已停用：OpenCode、fx、Kiro、acpRegistry_deepseek、Muse。

T3 编排支持：派子任务、后台运行、取消、批量建线程（最多 20 个）、管理线程、增量读线程、定时任务。
