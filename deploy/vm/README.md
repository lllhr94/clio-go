# 大脑虚拟机的部署脚本

这里说明家里 NAS 上那台 Debian 13 虚拟机（ADR-0014）怎样从装好系统走到能跑 Clio。所有脚本都用 root 执行，可以重复执行。订阅链接、入网钥匙、密码、节点地址一律不进仓库：装机时临时传进虚拟机，用完就删。

| 顺序 | 文件 | 做什么 |
|---|---|---|
| 1 | `01-bootstrap.sh` | 换清华源，装安全更新并开启自动安全更新，时区设为 `Asia/Shanghai`，放管理员公钥，然后让 SSH 只认钥匙。执行前要先设 `ADMIN_PUBKEY`。执行时别关当前会话，先另开一个终端确认钥匙能登录 |
| 2 | `02-tailscale.sh` | 给管理员开免密 sudo，让服务等 NTP 对准时钟后再启动，装 Tailscale 并关掉向 Tailscale 公司上传日志 |
| 3 | 入网 | 在 Headscale 上生成入网钥匙，直接管道传进虚拟机，不经过屏幕。然后执行 `tailscale up --login-server=… --auth-key=file:… --hostname=clio --accept-dns=false`。`--accept-dns=false` 的作用是让系统 DNS 保持不变，出网白名单靠它 |
| 4 | `egress/` | 出网代理 Mihomo，见下 |
| 5 | `cage/` | 笼子（ADR-0020），见下 |

## 出网代理

- 程序按版本放在 `/opt/egress/<版本>`，由 `egress` 账号运行，只监听本机。
- 配置文件 `/etc/egress/config.yaml` 由 `config.base.yaml` 加 `listeners.yaml` 拼成，要填上订阅链接和落地节点的完整名字。
  - 配置文件归 root:egress，权限 640；`/var/lib/egress` 权限 700。
  - 节点名用 `'^完整名字$'` 精确匹配，只能匹配到一个节点。
- 每次启动前，`egress-check` 都会检查配置，有一项不对就不启动：
  - 配置文件权限要对；
  - 每个入口都有同名的分流规则，并且以 `MATCH,REJECT` 结尾；
  - 入口只能是那三个，而且只听 `127.0.0.1`；
  - 选不到节点时拒绝，而不是直连（`empty-fallback: REJECT`）；
  - 没有开控制接口。

## 笼子

- **账号**：三个官方 CLI 各用一个系统账号：`clio-claude`、`clio-codex`、`clio-gemini`。
  - 家目录是 `/var/lib/clio-cli/<名字>`，权限 700。
  - 程序装在 `/opt/clis/<名字>/<版本>`，归 root，CLI 账号改不了，所以 CLI 没法自己升级。
- **启动**：只能用 `clio-cli <claude|codex|gemini> [参数]` 启动。它以 root 运行，依次做这些事：
  - 先确认程序目录归 root、别人写不了；
  - 关掉多余的文件描述符；
  - 清空环境变量，丢掉所有特权，降到对应账号；
  - 只给 CLI 它自己那个代理入口，并关掉自动更新和非必要的联网。

  大脑以后经一条固定的 sudo 规则调用它，模型自己不能 sudo。
- **防火墙**：`clio-firewall.nft` 只动 `inet clio` 这张表，不碰 Tailscale 的表。开机时它在联网之前加载，代理依赖它。
  - CLI 账号只能连 `127.0.0.1` 上自己的代理入口（7891/7892/7893）。本机其他端口、局域网、外网、DNS、IPv6 一律拒绝。
  - 大脑服务账号 `clio-brain` 直连 DeepSeek；ChatGPT 的登录和对话走它专用的入口 7894，只放行 `chatgpt.com` 和 `auth.openai.com`，别的账号连不上这个口。防火墙加载时要求 `clio-brain` 账号已存在，所以先装大脑（`deploy/brain/install.sh`）再加载防火墙。
  - 主代理入口 7890 只给 root 和管理员用。
  - `egress` 账号只能做三件事：回应已建立的本机连接、连钉死的地址、查系统 DNS。它不能主动连本机其他端口。Mihomo 的分组选不到节点时会退回直连，这条规则让那种直连也出不去。
- **域名白名单**：每个代理入口只放行自家的登录和接口域名（`egress/listeners.yaml`），其余一律拒绝，免得登录态经代理被送到别处。
- **钉死的地址**：`/etc/egress/pinned.conf` 里写死代理可以连的地址。这个文件归 root，权限 640，`egress` 账号改不了。
  1. 管理员执行 `sudo /usr/local/lib/clio/clio-egress-pin`，它会打印出订阅地址和落地节点的 IP。
  2. 核对没问题后，手动写进 `pinned.conf`。
  3. 执行 `sudo systemctl restart clio-firewall`。

  `clio-egress-allowlist` 只读这个文件和系统 DNS，什么都没钉时不放行任何地址。节点换了 IP 时代理会连不上，按上面三步重钉即可：宁可断网，也不让代理自己去解析和放行。
- **tailscaled 套接字**：本机接口只给 root 用。`clio-tssock.path` 盯着套接字，tailscaled 每次重建它，都会马上被改回 600。
- **已知不足**：管理员有完整的免密 sudo；三个 CLI 共用 `/tmp`。等大脑写好后，改用 `systemd-run` 给每次调用单独的 `/tmp`。

## 2026-12-13 第 0 步实测

以下都在虚拟机上测过：

- **CLI 账号**：
  - 直连外网、IPv6、DNS、局域网、7890、别家的入口、tailscaled 都不通；
  - 自家入口能连自家接口；
  - 连别家的域名、自家没放行的域名或裸 IP，都会被拒。
- **其他账号**：普通账号连 7890 被拒，管理员可以连。
- **`egress` 账号**：
  - 直连百度、GitHub 不通；
  - 主动连本机 22 端口不通。
- **文件描述符**：父进程手里开着的连接，经 `clio-cli` 后不会漏给 CLI，CLI 只看得到 0–3。
- **配置出错**：入口规则名写错时，`egress-check` 不让代理启动。
- **选不到节点**：把节点名改成不存在的名字，经代理什么都连不上。
- **代理停止**：CLI 完全断网，重启代理后恢复。
- **tailscaled 重启**：套接字仍是 600。
- **虚拟机重启**：防火墙先于代理起来，代理等时钟对准后再启动。
