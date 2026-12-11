# 组网：Clio 内嵌 Tailscale，香港 VPS 自建 Headscale 和中转

客户端和节点要跨网络互连：手机在 4G/5G 上要连到家里路由器后面的电脑和香港 VPS。我们把 Tailscale 以库的形式（tsnet / libtailscale）嵌进 Clio 客户端和节点程序，协调服务用自建的 Headscale，中转服务（DERP）也放在主人自己的香港 VPS 上。

这样选的原因：

- 加密、身份认证和打洞是安全相关代码，交给经过大量实战检验的 WireGuard 和 Tailscale，不自己写。
- iPhone 同一时间只能开一个 VPN，主人常开代理 App。内嵌方式只让 Clio 自己的流量走私有网络，不占用系统 VPN。
- Tailscale 官方的协调和中转服务器在境外，从大陆连接可能慢或不稳。放在自己的香港 VPS 上，既更稳，也符合「不经过别人的服务器」。
- 在同一个局域网里时，手机和家里电脑可以直连，不必绕道香港。

## Considered Options

- **官方 Tailscale App + 自建 Headscale**：Clio 不用写任何网络代码，但在 iPhone 上会和代理 App 抢 VPN。这是内嵌方式在 iOS 上走不通时的退路。
- **全部经过 VPS 转发，自己写加密和配对**：不依赖 Tailscale，但安全代码全部自己写，风险最高。
- **NetBird、ZeroTier、Nebula、纯 WireGuard**：在 iPhone 上同样要占用系统 VPN。
- **iroh**：思路合适，但它是 Rust 写的，嵌进 Go 程序需要跨语言绑定。

## Consequences

- 第一期要先做一次探路，验证三件事：tsnet 能否编进 MyGo 的 iOS 包；App 在前台时能否连上 Headscale 并访问节点；开着代理 App 时连接是否正常。任何一项不通过，iOS 就退回到官方 Tailscale App。
- tsnet 让 iOS 包明显变大：#11 实测基线 13.4 MB，单加 tsnet 增加约 16.1 MB，Pi、SQLite、tsnet 全加上共 36.0 MB（见 `probes/ios-deps/README.md`）。这是内嵌方案的代价，第一期接受；以后要瘦身，先看 tsnet 的构建标签能裁掉哪些功能。
- 手机客户端只在 App 运行时在线。这和 ADR-0001 一致：需要持续执行的任务交给远端节点。
- 香港 VPS 同时承担主节点、Headscale 和中转三个角色，这台机器宕机时跨网连接和助手同步都会中断，但各节点自己的工作不受影响。
- Tailscale 负责网络层面的「谁能连到谁」。Clio 自己仍然要做节点配对、设备撤销和审批，不能因为「连得上」就默认「有授权」。
