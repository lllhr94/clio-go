# 自建 Headscale 和中转

Clio 内嵌 Tailscale，协调服务用自建的 Headscale，中转（DERP）用 Headscale 内置的那一个，都放在主人的香港 VPS 上（ADR-0006）。这份文档记录部署步骤，方便重装或换机器。文中尖括号里的 `<控制域名>`、`<VPS 公网 IP>`、`<IPv4 地址段>`、`<DNS 后缀>` 换成实际值，实际值只记在 VPS 的配置文件里；密钥不写进任何文件。

## 现状

| 项 | 值 |
| --- | --- |
| 版本 | Headscale v0.29.8，用官方 deb 包安装，先核对 `checksums.txt` |
| 进程 | systemd 的 `headscale.service`，开机自启，以 `headscale` 用户运行 |
| 控制地址 | `https://<控制域名>`，nginx 在 443 端口反向代理到 `127.0.0.1:18080` |
| 指标接口 | `127.0.0.1:19090`，只在本机监听 |
| gRPC | `127.0.0.1:50444`，没开不加密的远程管理；平时用本机的 unix socket |
| 中转 | 内置 DERP，区域代码 `clio-hk`，经同一个 443 端口；STUN 用 UDP 3479 |
| 地址段 | IPv4 `<IPv4 地址段>`（`100.64.0.0/10` 里的一段 `/16`），IPv6 用默认的 `fd7a:115c:a1e0::/48` |
| DNS | MagicDNS 后缀 `<DNS 后缀>`，不接管节点本机的 DNS |
| 外部中转 | 不用 Tailscale 官方的 DERP 列表（`derp.urls: []`），只用自建的这一个 |
| 访问策略 | 已设（2026-12-13）：`/etc/headscale/acl.hujson`，仓库里同一份在 `deploy/headscale/acl.hujson`，见下文「访问策略」 |

这台 VPS 上已有别的服务占用 UDP 3478 和 TCP 50443，所以 STUN 和 gRPC 都换了端口。

## 部署步骤

1. **DNS**：在 Cloudflare 加 A 记录，`<控制域名>` 指向 `<VPS 公网 IP>`，**只用 DNS，不开代理**。控制连接和中转都要直连 VPS，经过 Cloudflare 代理会断。
2. **安装**：从 GitHub Release 下载 `headscale_<版本>_linux_amd64.deb` 和 `checksums.txt`，`sha256sum -c` 通过后 `apt-get install ./headscale_<版本>_linux_amd64.deb`。deb 包装完会用默认配置自动启动，默认的 gRPC 端口可能和已有服务冲突，**装完先 `systemctl stop headscale`**。
3. **配置**：备份 `/etc/headscale/config.yaml` 为 `config.yaml.dist`，只改上表列出的几项：`server_url`、`listen_addr`、`metrics_listen_addr`、`grpc_listen_addr`、`trusted_proxies`（`127.0.0.1/32` 和 `::1/128`）、`prefixes.v4`、`derp.server`（`enabled: true`、区域代码和名字、`stun_listen_addr`、`ipv4`）、`derp.urls`、`dns.base_domain`、`dns.override_local_dns`。改完跑 `headscale configtest`。
   - `derp.server.ipv6` 留空（注释掉）。这台 VPS 虽然有 IPv6，但 DNS 只加了 A 记录，留空时客户端按域名解析，只会用 IPv4 连中转。以后要走 IPv6，同时加 AAAA 记录并填上这一项，两边要一致。
4. **权限**：如果以 root 跑过 `configtest`，它会生成归 root 所有的中转密钥，Headscale 启动时会报 `permission denied`。执行 `chown -R headscale:headscale /var/lib/headscale`。
5. **nginx 第一阶段（只开 80）**：新建站点 `/etc/nginx/sites-available/<控制域名>`，链接到 `sites-enabled`，先只写 80 端口这一段，重载后签证书（第 6 步）。

   ```nginx
   server {
       listen 80;
       listen [::]:80;
       server_name <控制域名>;
       location /.well-known/acme-challenge/ { root /var/www/certbot; }
       location / { return 301 https://$host$request_uri; }
   }
   ```

   这台机器上实际运行的是 `/usr/local/nginx/sbin/nginx`（配置 `/usr/local/nginx/conf/nginx.conf`，会加载 `/etc/nginx/sites-enabled/*`）。检查和重载都用它，分两条命令，检查通过再重载：

   ```sh
   /usr/local/nginx/sbin/nginx -t -c /usr/local/nginx/conf/nginx.conf
   /usr/local/nginx/sbin/nginx -c /usr/local/nginx/conf/nginx.conf -s reload
   ```

   `systemctl reload nginx` 对它无效。
6. **证书**：`certbot certonly --webroot -w /var/www/certbot -d <控制域名>`。在 `/etc/letsencrypt/renewal/<控制域名>.conf` 的 `[renewalparams]` 里加 `renew_hook = /usr/local/nginx/sbin/nginx -c /usr/local/nginx/conf/nginx.conf -s reload`，再用 `certbot renew --cert-name <控制域名> --dry-run --run-deploy-hooks` 试一次，确认钩子真的跑了。
7. **nginx 第二阶段（加 443）**：证书到手后，在同一个文件里追加 443 这一段，再检查、重载。

   ```nginx
   server {
       listen 443 ssl;
       listen [::]:443 ssl;
       server_name <控制域名>;
       ssl_certificate     /etc/letsencrypt/live/<控制域名>/fullchain.pem;
       ssl_certificate_key /etc/letsencrypt/live/<控制域名>/privkey.pem;
       ssl_protocols TLSv1.2 TLSv1.3;
       location / {
           proxy_pass http://127.0.0.1:18080;
           proxy_http_version 1.1;
           proxy_set_header Upgrade $http_upgrade;
           proxy_set_header Connection $connection_upgrade;
           proxy_set_header Host $host;
           # 用 nginx 看到的地址覆盖，不信客户端自己带来的头
           proxy_set_header X-Real-IP $remote_addr;
           proxy_set_header X-Forwarded-For $remote_addr;
           proxy_set_header True-Client-IP "";
           proxy_set_header CF-Connecting-IP "";
           proxy_set_header X-Forwarded-Proto $scheme;
           proxy_buffering off;
           proxy_redirect http:// https://;
           proxy_read_timeout 3600s;
           proxy_send_timeout 3600s;
       }
   }
   ```

   - `proxy_http_version 1.1` 和 `Upgrade`、`Connection` 两个头是必需的：控制连接和中转都要升级协议。`$connection_upgrade` 由主配置里的 `map $http_upgrade $connection_upgrade` 定义，新机器上要先确认有这个 map。
   - Headscale 信任 `127.0.0.1` 发来的转发头（`trusted_proxies`），所以 nginx 必须把客户端可能伪造的 `X-Real-IP`、`X-Forwarded-For`、`True-Client-IP`、`CF-Connecting-IP` 全部覆盖或清空，否则节点可以冒充来源地址。
8. **防火墙**：`ufw allow 3479/udp comment "clio-headscale-stun"`。443 原本就开着。
9. **启动**：`systemctl start headscale`。检查 `https://<控制域名>/health` 和 `https://<控制域名>/derp/probe` 都返回 200。

## 访问策略

2026-12-13 起加载 `/etc/headscale/acl.hujson`（`policy.mode: file`，`policy.path` 指向它），仓库里的同一份在 `deploy/headscale/acl.hujson`。改规则时两边一起改，先 `headscale policy check --file <文件>` 再 `systemctl restart headscale`。

- 三种标签，都归用户 `clio`：`tag:brain`（大脑节点：NAS 虚拟机、以后的 Mac mini）、`tag:phone`（手机）、`tag:client`（电脑客户端）。
- 唯一一条放行：手机和电脑客户端只能连大脑节点的 Clio 端口 `7420`。没写的一律不通：大脑连不了手机，手机之间不通，大脑之间也暂时不通。主备切换和备份（ADR-0022）要用到大脑之间的端口时，再按端口加规则。
- 网络能通只是第一道门。谁有权限由 Clio 自己的配对和设备令牌判断（ADR-0006、ADR-0022）。
- NAS 虚拟机（节点名 `clio`）已打上 `tag:brain`：`headscale nodes tag --identifier <ID> --tags tag:brain`。

## 加入网络

- 用户：`headscale users create clio`。
- 预授权密钥：测试程序用 `headscale preauthkeys create --user <用户 ID> --reusable --ephemeral --expiration 2h`。手机配对用一次性的带标签密钥：`headscale preauthkeys create --user <用户 ID> --tags tag:phone --expiration 1h`（不加 `--reusable`），大脑节点用 `--tags tag:brain`。密钥直接写进权限为 600 的文件（例如在 VPS 上 `umask 077` 后把命令输出重定向到文件），不经过终端回显，不贴进聊天、issue 或日志；用完执行 `headscale preauthkeys expire --id <密钥 ID> --force`，再删掉文件。
- 测试程序见 `probes/tsnet-headscale/`。

## 日志上传

tsnet 默认会把自己的诊断日志（节点名、地址、连接过程等）上传到 Tailscale 公司的 `log.tailscale.com`，和用不用自建 Headscale 无关。Clio 的所有 tsnet 程序都要关掉它：运行时调用 `envknob.SetNoLogsNoSupport()`（等同于设 `TS_NO_LOGS_NO_SUPPORT=true`），并用 `-tags ts_omit_logtail` 构建。

**2026-12-11 的验收测试时探针还没关这一项，那几次运行的诊断日志很可能已经上传了。** 内容是测试节点名、网内地址、VPS 和本机的公网地址；按 tsnet 的代码，没设 `TS_DEBUG_REGISTER` 时不会记录预授权密钥，而且那把密钥已作废。之后的探针已改正。

## 开着代理时

这一节只是 2026-12-11 在一台 Windows 电脑上、开着 FlClash「假 IP」模式时测到的结果，别的代理软件或系统没测。

FlClash 把域名解析成 `198.18.0.0/15` 里的地址，而 tsnet 默认把连接绑到默认路由的物理网卡上，绕过了代理的虚拟网卡，连不上控制地址，报 `dial tcp 198.18.x.x:443 ... connectex`。设置环境变量 `TS_BIND_TO_INTERFACE_BY_ROUTE=true`，让 tsnet 按路由表选网卡，就能经代理连上；连上之后，disco ping 报告两个节点之间走的是直连。

这和 ADR-0006 要验证的「开着代理 App 时连接是否正常」直接相关：Windows 客户端要么默认打开这个选项，要么提供设置项；iPhone 上的情况由 #12 验证。

## 2026-12-11 验收记录

| 项 | 结果 |
| --- | --- |
| Headscale 常驻 | `systemctl is-enabled` 为 `enabled`，`systemctl restart` 后恢复；整机重启未测（这台 VPS 上有别的服务在跑） |
| `/health`、`/derp/probe` | 都返回 200 |
| VPS 上的 tsnet 节点加入网络 | 约 2 秒 |
| Windows 上的 tsnet 节点加入网络并访问 VPS 节点的 8080 端口 | 开着代理、设置 `TS_BIND_TO_INTERFACE_BY_ROUTE=true`：加入约 5.6 秒，返回 200；设 `TS_DEBUG_ALWAYS_USE_DERP=true` 强制走中转时也返回 200。实际路径当时没有可靠测出，见下面的复测 |
| 不设该环境变量 | 加入失败，见上一节 |
| 证书续签试跑 | 通过 |
| 已有站点 | 部署前后都正常响应 |

测试结束后，测试节点已删除，预授权密钥已作废，两边的密钥文件已删除。

当时探针判断直连还是中转的方法不可靠（看的是对端登记的中转区域，不是实际路径）。同一天按审查意见改了探针（关日志上传、disco ping 报实际路径等），nginx 也补上了覆盖转发头的设置，然后复测：

| 项 | 结果 |
| --- | --- |
| 改 nginx 后 `/health`、`/derp/probe` | 都返回 200 |
| 证书续签试跑（`--dry-run --run-deploy-hooks`） | 通过 |

| 项 | HTTP | disco ping 报告的路径 |
| --- | --- | --- |
| Windows 访问 VPS 节点，开着代理（加入约 5.6 秒） | 200 | 直连到 VPS 公网地址，约 67 毫秒 |
| 同上，强制走中转 | 200 | DERP 区域 999（`clio-hk`），约 76 毫秒 |

disco ping 会同时试几条路径，报告的是最先应答的那一条；HTTP 请求走的路径没有单独测量。

复测后同样删除了节点、作废了密钥、删除了两边的文件。
