# 在 Debian 虚拟机运行 Clio 大脑

## 安装

准备 Debian 虚拟机、systemd 和位于 `/opt/node/current` 的 Node.js 26（含 npm）。如果要让手机连接，先让 Debian 的 Tailscale 和手机加入同一个 Headscale 私网。Headscale 访问规则只向需要的设备开放大脑的 TCP 7420。

在仓库根目录安装服务并打开配置文件。

```sh
sudo bash deploy/brain/install.sh
sudoedit /etc/clio/brain.env
```

要允许手机连接，在虚拟机上用 `tailscale ip -4` 查看本机的 Tailscale 地址，把它填入 `CLIO_BRAIN_HOST`。留空或省略时使用本机回环地址。默认端口 7420，可用 `CLIO_BRAIN_PORT` 修改。聊天时间默认按虚拟机的时区，可用 `CLIO_BRAIN_TIME_ZONE` 指定 IANA 时区。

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

## 设置模型

配对后，在 App 的「模型」设置中填写 DeepSeek 密钥。大脑向 DeepSeek 的模型列表接口验证成功后保存密钥，无需重启。旧部署的 `DEEPSEEK_API_KEY` 仍可作为后备。App 保存的密钥优先，移除后将重新使用仍配置的环境变量。

GPT 通过主人的 ChatGPT 账号使用，由 Pi 的 `openai-codex` 提供方（MIT）完成设备码登录、令牌刷新和对话，不需要在节点上安装 Codex。在 App 中开始登录后，打开提供的 ChatGPT 页面并输入设备码。登录凭据加密后存在数据目录的 `chatgpt-login.enc`，不进数据库，所以数据库复制到 NAS 时不会带走它。

连不上 chatgpt.com 的节点（比如 NAS 虚拟机）在环境文件里设 `CLIO_CHATGPT_PROXY=http://127.0.0.1:7894`，指向只放行 ChatGPT 的代理入口（见 `deploy/vm`）。只有 ChatGPT 的登录和对话走它，DeepSeek 仍然直连。Mac 上用系统级代理，不用设。

对话请求由大脑自己拼装，不带任何工具。请求体里出现工具会被拒绝发送，回复要求调用工具也按失败处理。额度窗口来自 ChatGPT 回复的 `x-codex-*` 响应头，聊过一次后才会显示。

## 性格、数据与更新

- 助手性格放在 `/var/lib/clio-brain/assistants/<id>/`。每个助手用 `identity.md` 写身份，用 `persona.md` 写行为和说话方式。默认助手的 ID 是 `default`。用服务账号编辑文件并重启生效。
- `/var/lib/clio-brain/brain.sqlite` 保存历史、配对状态和记忆。重启会保留它们，生成中的消息会显示「重启中断」。备份时停服务后复制数据，或用 SQLite 的在线备份功能。单独复制正在写入的数据库文件会漏掉 WAL 中的提交。
- DeepSeek 密钥在库中以密文存放，解密使用数据目录下单独的 `model-keyring.key`。将数据库转移到新主节点时，请单独通过受保护的路径迁移该文件，或在新节点的 App 中重新填写密钥。会话导出只需要会话数据。ChatGPT 登录（`chatgpt-login.enc`）只留在发起登录的节点，切换主节点后在 App 里重新登录。
- 再次运行安装脚本可更新应用，保留数据和环境文件。日志可用 `sudo journalctl -u clio-brain -n 50` 查看。
- `node promote` 递增本机纪元。此版本只操作本机数据。Mac mini 是 ADR-0023 规划的主节点，NAS 可用于本次单节点验证或以后按切换流程接管。
