# TailscaleKit（摘自 libtailscale）

- 上游：<https://github.com/tailscale/libtailscale>，提交 `6e39932dde8ba75d13a79281cb0792d78e74e79f`，目录 `swift/TailscaleKit/`。
- 许可证：BSD-3-Clause，原文见同目录 `LICENSE`，各文件保留原版权头。
- 只取了 `TailscaleNode.swift`、`TailscaleError.swift`、`LogSink.swift`、`URLSession+Tailscale.swift`，以及 `OutgoingConnection.swift` 里的 `TailscaleHandle` 类型别名（`Handle.swift`）。监听、出站连接和 LocalAPI 客户端没用到，不搬。
- 改动：`TailscaleNode.swift`、`TailscaleError.swift` 加了 `import CTailscale`（SwiftPM 里 C 头文件放在单独的 `CTailscale` 模块）。其余逐字未改。
- `../CTailscale/include/tailscale.h` 是同一提交的 `tailscale.h`，逐字未改。
