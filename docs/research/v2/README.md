# 第二版调研

2026-12-13 Claude 调研子代理的原文，只做了脱敏。现行决定看 `docs/adr/0013` 到 `0021`。某段前面写着「已被 ADR-00xx 取代」的，那段不要再当现行做法。

- [claude-agent-sdk.md](claude-agent-sdk.md)：Claude Agent SDK 怎么指定程序、看额度、中断和登录。对应 ADR-0016、ADR-0020。
- [codex-and-gemini-cli.md](codex-and-gemini-cli.md)：Codex app-server 和 Gemini CLI 的 ACP 怎么开会话、看额度、关掉改文件。对应 ADR-0016。
- [mac-mini-ios-dev.md](mac-mini-ios-dev.md)：家里的 Mac mini 不接显示器时，怎么编译、签名、装到 iPhone，以及编 libtailscale。对应 ADR-0015。
- [pi-brain-skeleton.md](pi-brain-skeleton.md)：大脑只用 Pi 的两个包时，存储、事件表和重启怎么接。对应 ADR-0013、ADR-0021。
- [go-to-ts-test-table.md](go-to-ts-test-table.md)：现有 Go 测试里，哪些要写成 TypeScript 测试。对应 ADR-0013、ADR-0021。
- [t3code-survey.md](t3code-survey.md)：T3 Code 里哪些做法可以学、哪些不能抄。对应 ADR-0016、ADR-0018、ADR-0021。
