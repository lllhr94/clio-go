# 大脑虚拟机的部署脚本

家里 NAS 上那台 Debian 13 虚拟机（ADR-0014）怎么从装好系统走到能跑 Clio。都用 root 执行，可以重复执行。订阅链接、入网钥匙、密码一律不进仓库，装机时临时传进虚拟机，用完就删。

| 顺序 | 文件 | 做什么 |
|---|---|---|
| 1 | `01-bootstrap.sh` | 换清华源、装安全更新并开自动安全更新、时区 `Asia/Shanghai`、放管理员公钥、SSH 只认钥匙。要先设 `ADMIN_PUBKEY` |
| 2 | `02-tailscale.sh` | 管理员免密 sudo、开机等 NTP 对准再启动服务、装 Tailscale 并关掉向 Tailscale 公司上传日志。入网钥匙在 Headscale 上生成后直接管道进虚拟机，再 `tailscale up --login-server=… --auth-key=file:…` |
| 3 | `egress/` | 出网代理 Mihomo：程序按版本放 `/opt/egress/<版本>`，配置 `/etc/egress/config.yaml`（`config.base.yaml` 加 `listeners.yaml`，填上订阅链接和落地节点名），以 `egress` 账号运行，只听本机 |
| 4 | `cage/` | 笼子（ADR-0020），见下 |

## 笼子

- 三个官方 CLI 各用一个系统账号：`clio-claude`、`clio-codex`、`clio-gemini`，家目录 `/var/lib/clio-cli/<名字>`，权限 700。程序装在 `/opt/clis/<名字>/<版本>`，归 root，CLI 账号改不了，所以它们自己升级不了。
- `clio-cli <claude|codex|gemini> [参数]`：唯一的启动方式。root 运行，清空环境变量后降到对应账号，只给它自己那个代理入口，并关掉自动更新。大脑以后经一条固定的 sudo 规则调用它，模型自己不能 sudo。
- `clio-firewall.nft`：只动 `inet clio` 这张表，不碰 Tailscale 的表。
  - CLI 账号只能连 `127.0.0.1` 上自己的那个代理入口（7891/7892/7893），本机别的端口、局域网、外网、DNS、IPv6 一律拒绝。
  - `egress` 账号只能连落地节点、订阅地址和系统 DNS。Mihomo 的分组选不到节点时会退回直连，这条规则让那种直连也出不去。
- 每个代理入口只放行自家的域名（`egress/listeners.yaml`），其余一律拒绝，免得登录态被经代理送到别处。
- `clio-egress-allowlist`：把落地节点和订阅地址解析成 IP 填进防火墙；开机时跑一次，之后每 30 分钟刷新。解析不出来就保持原样或为空，宁可断网也不放行。
- tailscaled 的本机接口只给 root（`tailscaled.service.d/10-clio-socket.conf` 把套接字设成 600）。

## 2026-12-13 第 0 步实测

以下都在虚拟机上测过：
- CLI 账号直连外网、IPv6、DNS、局域网、主代理入口、别家的入口、tailscaled 都不通；
- 自家入口能连自家接口，连别家域名和裸 IP 被拒；
- `egress` 账号直连百度、GitHub 不通；
- 停掉代理后 CLI 完全断网，重启代理后恢复；
- 把分组改成选不到节点（Mihomo 会退回直连）时，经代理什么都连不上；
- 虚拟机重启后，防火墙先于代理起来，代理等时钟对准后再启动。
