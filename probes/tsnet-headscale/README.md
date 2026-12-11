# tsnet-headscale

验证内嵌的 Tailscale（tsnet）能加入自建的 Headscale 网络，并访问另一个 tsnet 节点。部署和结果见 `docs/ops/headscale.md`。

```sh
go build -tags ts_omit_logtail -trimpath -o tsnet-headscale .

# 远端节点上
tsnet-headscale serve -control https://<控制域名> -authkey-file authkey -state state-serve

# 客户端上（开着「假 IP」代理时先设 TS_BIND_TO_INTERFACE_BY_ROUTE=true）
tsnet-headscale fetch -control https://<控制域名> -authkey-file authkey -state state-fetch
```

- 不向 `log.tailscale.com` 上传日志：程序启动时调用 `envknob.SetNoLogsNoSupport()`，构建时再加 `ts_omit_logtail`。
- 预授权密钥从文件读取，不放在命令行参数里；文件为空时直接退出（否则 tsnet 会改读 `TS_AUTHKEY`）。设了 `TS_DEBUG_REGISTER` 时拒绝运行，因为它会把密钥写进日志。
- 节点是临时节点（ephemeral），断开一段时间后由 Headscale 自动删除。
- `fetch` 只找在线、且名字唯一的对端；名字重复时报错，等旧的临时节点被删掉再试。
- `fetch` 打印加入用时、HTTP 结果（不跟随重定向，只认对端自己的回答），再用 disco ping 报告路径：直连（对端地址）、对端中转，或 DERP 区域号。disco ping 同时试几条路径，报告的是最先应答的那一条；ping 失败时程序以非零状态退出。设置 `TS_DEBUG_ALWAYS_USE_DERP=true` 可以强制走中转。
- 入网最多等 1 分钟，访问对端最多等 30 秒。
- `-v` 把 tsnet 的详细日志打印到控制台，打印出来的密钥会被替换成 `[redacted]`。脱敏只管控制台这一路；不加 `ts_omit_logtail` 构建时，tsnet 本地的日志缓冲仍先收到原文（但不会上传）。
