# tsnet-headscale

验证内嵌的 Tailscale（tsnet）能加入自建的 Headscale 网络，并访问另一个 tsnet 节点。部署和结果见 `docs/ops/headscale.md`。

```sh
# 远端节点上
tsnet-headscale serve -control https://<控制域名> -authkey-file authkey -state state-serve

# 客户端上（开着「假 IP」代理时先设 TS_BIND_TO_INTERFACE_BY_ROUTE=true）
tsnet-headscale fetch -control https://<控制域名> -authkey-file authkey -state state-fetch
```

- 预授权密钥从文件读取，不放在命令行参数里。
- 节点是临时节点（ephemeral），断开一段时间后由 Headscale 自动删除。
- `fetch` 打印加入用时、HTTP 结果，以及到对端走的是直连还是中转。设置 `TS_DEBUG_ALWAYS_USE_DERP=true` 可以强制走中转。
- `-v` 打印 tsnet 的详细日志。
