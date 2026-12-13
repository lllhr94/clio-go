# 组网：Clio 内嵌 Tailscale，香港 VPS 自建 Headscale 和中转

> 状态：有效。2026-12-13 按第二版方案复核并更新：手机 App 内嵌官方 libtailscale；节点各用各的 Tailscale 身份。香港 VPS 跑 Headscale 和 DERP，第一期不当备用大脑。它可以存一份自己解不开的加密冷备份，并自建 ntfy（ADR-0022），不再是「不存任何数据」。谁是主由纪元决定，不由 Headscale 决定。

手机在 4G/5G 上要连到家里的主节点，家里没有公网 IP。我们把 Tailscale 以库的形式（官方 libtailscale）嵌进 iPhone App。NAS 的虚拟机里直接装 tailscale。Mac 主节点自己的身份跟着大脑走，见 ADR-0023。协调服务用自建的 Headscale，中转服务（DERP）也放在主人自己的香港 VPS 上。不用域名，不开公网端口。

这样选的原因：

- 加密、身份认证和打洞是安全相关代码，交给经过大量实战检验的 WireGuard 和 Tailscale，不自己写。
- iPhone 同一时间只能开一个 VPN，主人常开代理 App。内嵌方式只让 Clio 自己的流量走私有网络，不占用系统 VPN，也不弹 VPN 图标。
- Tailscale 官方的协调和中转服务器在境外，从大陆连接可能慢或不稳。放在自己的香港 VPS 上，既更稳，也符合「不经过别人的服务器」。DERP 只转加密包，看不到内容。
- 在同一个局域网里时，手机和主节点可以直连，不必绕道香港。

## 访问规则和入网

- Headscale 上配最小访问规则：手机只能访问大脑的 WebSocket 端口。知识库、文件转换只在 NAS 虚拟机内部开放，不暴露到私有网络。
- 手机扫主节点上生成的二维码入网。二维码里的 Headscale 预授权钥匙一次性、5 分钟内有效；节点不设成临时节点，免得关机一阵就被 Headscale 删掉。钥匙先绑「未配对」标签，只放行配对端口，配对完成再换成正式标签。
- 移除设备时，同时作废设备密钥、断开当前连接、用 Headscale 接口删掉它的节点。
- libtailscale 构建时带 `ts_omit_logtail`，不向 Tailscale 上传日志。

## Considered Options

- **官方 Tailscale App + 自建 Headscale**：Clio 不用写任何网络代码，但在 iPhone 上会和代理 App 抢 VPN。这是内嵌方式在 iOS 上走不通时的退路，除非主人愿意和代理 App 轮流用，否则不换。
- **全部经过 VPS 转发，自己写加密和配对**：不依赖 Tailscale，但安全代码全部自己写，风险最高。
- **NetBird、ZeroTier、Nebula、纯 WireGuard**：在 iPhone 上同样要占用系统 VPN。
- **iroh**：思路合适，但它是 Rust 写的，嵌进 iPhone App 同样需要跨语言绑定。

## Consequences

- `probes/tsnet-headscale` 已证明内嵌 Tailscale 能加入我们的 Headscale；还差在 iPhone 上验证（第二版方案第 0 步）：在 WSL 里编出 libtailscale 静态库并链进 App；开着代理 App、用 4G 在前台连大脑 1 小时不掉；手机只能访问大脑端口。编不过就改用 GitHub Actions 的 macOS 机器编这一个库。
- 整个项目里只有 libtailscale 这一小块还是 Go，会让 iPhone 包变大，这是内嵌方案的代价。
- iOS 会挂起后台的 App，所以手机只在 App 打开时连着，回到前台几秒内重连。断开期间大脑照常把这一轮跑完，手机回来后按序号补齐（见 ADR-0021）。
- 香港 VPS 承担 Headscale、中转，以及 ADR-0022 里的加密冷备份和自建 ntfy。它宕机时，人在外面连不上家里的私人网络。冷备份是加密的，钥匙不在 VPS 上；通知不带正文。VPS 被攻破也拿不到明文库和官方登录。
- Tailscale 负责网络层面的「谁能连到谁」。Clio 自己仍然要做设备配对、设备撤销和审批，连上之后还要出示设备密钥，不能因为「连得上」就默认「有授权」。配对和入网是安全代码，只由总指挥或 Codex 写。

## 来源

- [tailscale/libtailscale](https://github.com/tailscale/libtailscale)（BSD-3-Clause）
- [juanfont/headscale](https://github.com/juanfont/headscale)（BSD-3-Clause）
