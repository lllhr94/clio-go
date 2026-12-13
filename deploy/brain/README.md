# 在 Debian 虚拟机运行 Clio 大脑

## 安装

准备 Debian 虚拟机、systemd 和位于 `/opt/node/current` 的 Node.js 26（含 npm）。如果要让手机连接，先让 Debian 的 Tailscale 和手机加入同一个 Headscale 私网。Headscale 访问规则只向需要的设备开放大脑的 TCP 7420。

在仓库根目录安装服务并打开配置文件。

```sh
sudo bash deploy/brain/install.sh
sudoedit /etc/clio/brain.env
```

在环境文件里设置 `DEEPSEEK_API_KEY`。要允许手机连接，在虚拟机上用 `tailscale ip -4` 查看本机的 Tailscale 地址，把它填入 `CLIO_BRAIN_HOST`。留空或省略时使用本机回环地址。默认端口 7420，可用 `CLIO_BRAIN_PORT` 修改。聊天时间默认按虚拟机的时区，可用 `CLIO_BRAIN_TIME_ZONE` 指定 IANA 时区。

环境文件由 root 管理，权限为 `0600`。更新配置后重启服务，再查看服务与节点状态。

```sh
sudo systemctl restart clio-brain
sudo systemctl status clio-brain
sudo -u clio-brain clio-brain node show
```

DeepSeek 请求发往官方 API，走直接 HTTPS 连接。大脑只在回环或 Debian 的 `tailscale0` 地址上接收连接。手机用私网地址访问 HTTP 配对和 WebSocket，传输由私网的 WireGuard 隧道保护。保留私网隔离，别从公网转发该端口。 [Tailscale 地址说明](https://tailscale.com/docs/concepts/tailscale-ip-addresses) · [DeepSeek 官方 API](https://api-docs.deepseek.com/)

## 启用写入并配对

新数据库的节点是备用节点。确认这台是此次唯一用于写入的大脑，再将它设为主节点并生成配对码。

```sh
sudo -u clio-brain clio-brain node promote
sudo -u clio-brain clio-brain pair
```

第二条命令输出一串 10 分钟内有效的一次性配对码，可以填进客户端的配对二维码。手机向节点的 `POST /pair` 提交配对码和设备名，随后用收到的设备令牌连 `/ws`。详细帧格式见 [WebSocket 协议 v0](../../protocol/README.md)。

先查看设备列表，再用设备 ID 撤销指定设备。

```sh
sudo -u clio-brain clio-brain device list
sudo -u clio-brain clio-brain device revoke '<device-id>'
```

吊销同时关闭该设备已有的连接。若还需要收回它的网络访问权限，到 Headscale 移除对应的设备。

## 性格、数据与更新

- 助手性格放在 `/var/lib/clio-brain/assistants/<id>/`。每个助手用 `identity.md` 写身份，用 `persona.md` 写行为和说话方式。默认助手的 ID 是 `default`。用服务账号编辑文件并重启生效。
- `/var/lib/clio-brain/brain.sqlite` 保存历史、配对状态和记忆。重启会保留它们，生成中的消息会显示「重启中断」。备份时停服务后复制数据，或用 SQLite 的在线备份功能。单独复制正在写入的数据库文件会漏掉 WAL 中的提交。
- 再次运行安装脚本可更新应用，保留数据和环境文件。日志可用 `sudo journalctl -u clio-brain -n 50` 查看。
- `node promote` 递增本机纪元。此版本只操作本机数据。Mac mini 是 ADR-0023 规划的主节点，NAS 可用于本次单节点验证或以后按切换流程接管。
