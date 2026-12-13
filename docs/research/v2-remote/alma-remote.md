# Alma 远程控制
1. 手机是遥控器。电脑主动连出 `WSS /agent`，手机访问 `/c/<路由令牌>/…`，明文只走 `/__alma_e2e__`（[`PROTOCOL.md` 7–18、180–183 行](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/docs/PROTOCOL.md#L7-L18)，`5d21d18`）。
2. 开源仓库没有密钥交换代码。官方只写带认证的 ECDH、AES-256-GCM、连接码参与派生、每次握手换新密钥（[`README.md` 236–240 行](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/README.md#L236-L240)）。曲线和 HKDF 没找到。
3. 中继是管道，信箱在电脑上。闪断最多等 30 秒、每条连接攒 1MB（[`index.mjs` 102–106 行](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/index.mjs#L102-L106)）；锁屏之后靠推送叫醒，连上再向电脑要历史。
4. 多台电脑是多份配对。同一配对被第二台注册时，旧的收到 `4000` 并不再死循环重连（[`PROTOCOL.md` 35 行](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/docs/PROTOCOL.md#L35)），等人点「使用这台电脑」（[手机文档](https://alma.now/docs/zh/guide/mobile)）。
5. 跨机器派活是先配对那台电脑，再在它自己的 herdr 上开线程。路线是局域网、Tailscale，最后才是中继；可选「只走 Tailscale」（[v0.4.2112](https://github.com/yetone/alma-releases/releases/tag/v0.4.2112)、[v0.4.2107](https://github.com/yetone/alma-releases/releases/tag/v0.4.2107)）。
6. 官方中继可以换掉：Docker、Node 或 Cloudflare 免费套餐，个人用量是一条不落盘的 WebSocket。自建中继给不了官方 iOS App 发推送（[中文 README 126–131 行](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/README.zh-CN.md#L126-L131)）。
7. 推送正文在加密隧道外，中继和苹果、谷歌看得到。[#189](https://github.com/yetone/alma-releases/issues/189) 于 2026-12-06 转到 Discord，公开日志里没找到已改成加密或空叫醒。
8. Clio 切换主节点时要留每台机器自己的身份。`4000` 会把旧电脑整条掐掉；主节点只是会让位的角色，审批和离线消息落在执行节点的磁盘上。
9. 改编实质代码时保留 `Copyright (c) 2025-2026 yetone` 和 MIT 全文（[`LICENSE` 1–13 行](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/LICENSE#L1-L13)）。能改编转发、续接、顶号、流控和推送代发。E2E 握手没有源码可抄。

> 这篇只补远程控制。产品总览仍以 [alma.md](../alma.md)（2026-12-11）为准。源码：[`yetone/alma-relay`](https://github.com/yetone/alma-relay) `5d21d184a92acaef148b80a32403487342d137ac`（2026-12-08，v1.9.0，MIT）。插件 [`yetone/alma-plugins`](https://github.com/yetone/alma-plugins) `c5cb83f`（2026-12-12）没有中继客户端，也没有 lead / legion / swarm。闭源行为只标官网、发布说明或公开 issue。

---

## 1. 手机怎样遥控电脑

两端说的是同一套线协议。中继只认识这套帧；Alma 自己的 API 和端到端加密都裹在里面，中继不解析（[`PROTOCOL.md` 1–4 行](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/docs/PROTOCOL.md#L1-L4)）。仓库里没有 Swift，也没有 Compose。iOS / Android 的差别，到中继这里只剩推送走 APNs 还是 FCM。

```
电脑 ──主动 WSS /agent?th=<tokenHash>──▶ 中继 ◀── HTTPS/WSS /c/<token>/… ── 手机
```

电脑在家里或公司网络后面，自己拨出去，所以不用端口转发。手机永远连中继（或下面说的局域网 / Tailscale 直连），中继再从这条已经接通的插座把请求塞回电脑。

### 地址和两把钥匙

电脑本地生成 256 位连接码。默认开着端到端加密时，手机用来找电脑的是**路由令牌**，协议只说它是连接码的单向推导，具体函数没写在仓库里。关掉加密时，令牌就是连接码本身（[`PROTOCOL.md` 12–15 行](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/docs/PROTOCOL.md#L12-L15)）。

电脑注册时交的是 `sha256` 十六进制（[`index.mjs` 311 行](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/index.mjs#L311)、[`PROTOCOL.md` 19–21 行](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/docs/PROTOCOL.md#L19-L21)）。令牌形态是 `[A-Za-z0-9_-]{16,128}`。中继内存里只留哈希。手机请求的 URL 路径里带着令牌，中继现算哈希来找电脑，所以进程看得到令牌；仓库写明连接码、令牌和内容不写磁盘、不写日志（[`README.md` 245–247 行](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/README.md#L245-L247)）。前面的反向代理若打开访问日志，路径仍会落下，这是部署问题，不是密码学保证。

另外还有一把可选的「谁可以在这台中继上开隧道」的钥匙，和连接码不是一回事（[`shared.mjs` 508–525 行](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/shared.mjs#L508-L525)）：

| 环境变量 | 桌面端注册时要带什么 | 失败关闭码 |
| --- | --- | --- |
| 两个都不设 | 谁都能开隧道。个人自用官方认为够用，因为没有连接码仍然进不了你的电脑 | — |
| `RELAY_REGISTRATION_KEY` | 共享密钥，贴到 Alma 的令牌栏 | `4003` |
| `RELAY_TOKEN_SECRET` | HS256 JWT，`aud` 必须是 `alma-relay`，带 `sub` 和可选 `exp` | `4401` |

JWT 的 `sub` 会写进日志（[`worker.mjs` 1329 行](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/cloudflare/worker.mjs#L1329)）。注册帧里的电脑名字只在内存里留 64 字，不参与找人，也不转给手机（[`index.mjs` 404、1162 行](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/index.mjs#L404)）。手机上显示的电脑名来自配对时自己记下的，或来自加密通道里的应用数据。

### 帧：中继实际搬什么

桌面插座上是 JSON 文本帧。协议 2 起，大块内容改走二进制帧，避免 base64 把 32MB 上限吃掉。

| 帧 | 谁发给谁 | 干什么 |
| --- | --- | --- |
| `register` / `registered` | 电脑 → 中继，再应答 | 第一帧。带 `tokenHash`、可选 `key`、`proto`、`resume`。10 秒内不注册就掐掉 |
| `hreq` / `hres` / `hchunk` / `hend` / `herr` / `hcancel` | 双向 | 把手机的一次 HTTP 搬进电脑再搬出来。响应头 120 秒不到就放弃。SSE 是边到边推 |
| `wopen` / `wopened` / `wmsg` / `wclose` / `werr` | 双向 | 桥接一条手机 WebSocket。`wopened` 之前手机发来的数据先排队，超过 4MB 就用 `1009` 关掉 |
| `push` / `pushed` | 电脑 → 中继，再应答 | 请中继代发通知。这是明文，见第 7 节 |
| 关闭码 `4000` | 中继 → 旧电脑 | 同一个哈希又有一台注册了。不要循环重拨 |
| 关闭码 `1012` | 中继 → 手机 | 电脑隧道没了，手机应重拨，不要对着死隧道说话 |

协议按连接协商，旧桌面继续能用（[`PROTOCOL.md` 62–75 行](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/docs/PROTOCOL.md#L62-L75)）：

| 电脑提出 | 中继 | 结果 |
| --- | --- | --- |
| 不提 `proto` | 任意 | 协议 1 |
| `proto: 2` | ≥ 1.2.0 | 协议 2：二进制帧，上传按 `hack` 流控，未确认最多 4MB |
| `proto: 3` | ≥ 1.4.0 | 协议 3：下行也按流给额度，默认每条流 1MB |
| 任意 | `RELAY_PROTOCOL=1` 或 `2` | 强制降级，当总闸 |

协议 3 要解决的事：一台读得慢的手机，以前会让中继停读整条电脑插座，这台电脑上的其他手机一起卡住。现在电脑自己按 `ack` 停住那一条流（[`PROTOCOL.md` 119–145 行](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/docs/PROTOCOL.md#L119-L145)）。Node 版在手机套接字上还有 8MB / 1MB 的高低水位兜底；暂停读电脑插座时，中继每 5 秒主动发 pong，免得电脑以为中继死了又重连（[`index.mjs` 107–140 行](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/index.mjs#L107-L140)）。

端到端加密打开时，电脑只接受路径 `/__alma_e2e__` 的 `wopen`。明文 `hreq` 直接 `403`，别的 `wopen` 回 `werr`。这是 Alma ≥ 0.4.329 的桌面端行为，中继自己不替它挡（[`PROTOCOL.md` 16–18 行](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/docs/PROTOCOL.md#L16-L18)）。代码注释把热路径写成「单条 E2E 套接字」（[`index.mjs` 412–413 行](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/index.mjs#L412-L413)）：握手之后，聊天、审批、herdr，都是这条桥接套接字上的密文帧。中继看得到的是「有一条叫 `/__alma_e2e__` 的套接字」，以及每帧的长度和时间。

---

## 2. 加密、配对、推送、断线和离线

### 端到端加密：仓库里有规则，没有握手代码

`docs/PROTOCOL.md` 180–206 行写明：下面这些中继一律不解析，写在这里是给实现接收端的人看的。中继正是 E2E 要防的那一方。被攻破的中继可以重放、乱序或丢掉**这一次会话**里的帧；下一次握手会派生新密钥，旧会话的材料过不去。

已经写死的帧规则：

- 每个方向各自一个 64 位计数器，从 0 开始。
- AES-GCM 的 IV 是 `4 个 0 字节 || 计数器`（大端），并放在密文前面。
- 接收端按方向留一个重放窗口。见过的、或老于窗口的帧直接丢掉，不当请求处理。所以重放的 `hreq` / `wopen` / `wmsg` 死在会话层。
- 缺一帧不算把整段会话作废。电脑插座掉线时，半空中的帧本来就会丢；并发封的两帧也可能乱序。Alma 在更上面一层给每条消息编号，缺号就丢掉这一条桥接套接字，让手机重新握手（[`PROTOCOL.md` 175–178 行](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/docs/PROTOCOL.md#L175-L178)）。

官方安全说明只多这几句：带认证的 ECDH，派生 AES-256-GCM，连接码参与密钥推导，因此管中继的人不能冒充任何一方或解开内容；会话有前向保密（[`README.md` 236–240 行](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/README.md#L236-L240)）。椭圆曲线、HKDF 的盐和标签、确认消息的字节格式，在 `alma-relay` 里**没找到**。

公开 issue [#189](https://github.com/yetone/alma-releases/issues/189)（2026-11-06，作者说自己读了 macOS 0.4.477 的安装包）写成：临时 P-256 ECDH、用配对码加盐的 HKDF、双方做密钥确认。那是第三方对闭源包的说法。本调研没有反编译，不能把它当成已核对的源码。

### 配对在中继外面完成

中继没有「扫码」接口，也没有设备表。官网把配对写成（[中文手机文档](https://alma.now/docs/zh/guide/mobile)）：

1. 电脑打开设置 › 远程访问，登录 Alma 账号，或粘贴社区发的中继 token。官方中继对 Alma 用户免费。
2. 打开开关，出现二维码。密钥在二维码里，只给自己的手机看。
3. 手机相机扫，或把链接粘到 App 的设置 › 连接。手机不用单独填中继地址，链接里已经带着。换中继之后要重新配对。
4. 配对链接等于这台 Alma 的完全访问权。重新生成连接码，所有已配对手机会一起失效。二维码下面的列表可以单独移除一台手机。

链接的具体 query 字段在开源中继里**没找到**。`alma.md` 已从桌面端字符串里看到 `alma://connect`，这里不重复拆那次实查。

单独移除一台手机，中继做不到：谁拿着路由令牌都能拨 `/c/<token>/`。移除只能是电脑在加密会话里认设备、拒绝旧设备。连接码一换，哈希变了，旧隧道对不上，这才是中继层的全量吊销。

同一配对同一时间只服务一台电脑。另一台 Alma 用同一个配对注册，中继给旧插座发 `4000`（原因字符串是 `Replaced by a newer connection`，[`index.mjs` 1168–1184 行](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/index.mjs#L1168-L1184)）。官网写：原来那台保持断开，直到人在它上面点「使用这台电脑」。协议要求收到 `4000` 的一侧不要循环重拨。

### 推送：中继代发，桌面端不碰苹果和谷歌的密钥

iOS 锁屏后保持不住这条 WebSocket，所以「回复好了」「有问题要问你」走推送。电脑发：

```json
{ "t": "push", "id": "…", "notifications": [{ "token": "…", "environment": "production", "platform": "android?", "collapseId": "…", "pushType": "liveactivity?", "priority": 5, "payload": {} }] }
```

中继按条回 `pushed`。一批最多 64 条，多出来的每条回 `BatchTooLarge`，桌面端仍能对上号（[`fcm.mjs` 277–302 行](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/fcm.mjs#L277-L302)）。两种密钥都没配时，回 `unsupported: true`，桌面端之后就不再请求。失效 token（例如 FCM 的 `UNREGISTERED`）原样送回，供桌面端删掉。

| | iOS | Android |
| --- | --- | --- |
| 怎么认 | `platform` 不是 `android` | `platform: "android"` |
| 密钥 | APNs ES256，`.p8`，`APNS_KEY_ID` + `APNS_TEAM_ID`。主题默认 `me.yetone.alma` | Firebase 服务账号 JSON，换成 OAuth，再打 FCM HTTP v1 |
| 线上的样子 | `apns-push-type: alert`，优先级默认 10；`pushType: liveactivity` 时主题加上 `.push-type.liveactivity`，类型改成 `liveactivity`。`priority: 5` 才降成低优先级（[`apns.mjs` 185–195 行](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/apns.mjs#L185-L195)） | 只发 data，不要通知栏载荷。`priority: HIGH`，`ttl: 86400s`（24 小时）。注释里的数据字段是 `title`、`body`、`kind`、`threadId`（[`fcm.mjs` 1–12、188–192 行](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/fcm.mjs#L188-L192)） |
| 载荷上限 | 4096 字节 | 数据约 4000 字节，且每个值必须是字符串 |
| 提供者 token | 缓存 45 分钟。Cloudflare 上全局部署共用一个，避免苹果的 `TooManyProviderTokenUpdates` | 提前 5 分钟续；Cloudflare 把 access token 放进 Durable Object 存储，避免每个隔离区都做一次 RSA |

源码**没有**设置 `apns-expiration`。苹果默认存多久，以苹果当时的文档为准，这里不猜。FCM 这 24 小时是谷歌帮你留着这条 data 消息，中继自己不留。

Live Activity 只出现在 APNs 这条路上。Android 没有对应的 `pushType`。

### 断线重连：只补同一台电脑的闪断

`resume` 从中继 1.5.0 起就有，和协议 1/2/3 无关。电脑在 `register` 里带上自己还握着的桥接套接字 id（第一次是空数组）。

时序（Node 与 Cloudflare 同一套语义，[`index.mjs` 702–714、1164–1202、1377–1387 行](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/index.mjs#L702-L714)，[`worker.mjs` 1574–1680 行](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/cloudflare/worker.mjs#L1574-L1680)）：

1. 电脑插座断开，且它注册时带了 `resume`：正在飞的 HTTP 以 `502` 失败；已经桥接的手机套接字留着，默认 30 秒（`RESUME_GRACE_S`）。
2. 这 30 秒里，**新的** HTTP 和新的 WebSocket 直接 `502`（`liveAgent` 把「正在等待续接」的电脑当成不在，[`index.mjs` 889–893、1097–1100 行](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/index.mjs#L889-L893)）。只有断线前已经连上的那些手机套接字还能往里说话。
3. 每条这样的套接字最多攒 1MB，超出用 `1012` 关掉。作者在注释里写：他们的桌面端十次里有九次在 4 秒内回来，p99 是 23 秒。这是 Alma 客户端的观测，不是协议保证。
4. 电脑带 `resume: [id…]` 再注册：名单里还活着的留下，先回 `resumed`，再按顺序交出积压。名单外的用 `1012` 关掉。协议 3 的发送额度清零重计，旧的未确认字节不会再有 `ack`。
5. 不带 `resume`、或 30 秒内没回来：所有手机套接字丢掉。Cloudflare 上 Durable Object 若在等待期间被赶走，队列也丢，桌面端靠 E2E 的缺号发现。
6. 半空中的帧两个方向都可能丢。中继无法知道丢了哪一帧，上面那层必须自己知道。

手机自己的网络闪断，协议里**没有**手机侧的 resume。那条套接字关掉，电脑收到 `wclose`，手机重新 `wopen` 并重新做 E2E 握手。

心跳：每 30 秒 ping 一次电脑。错过 pong 就拆掉。流控把插座暂停时不靠这个心跳判死。

### 离线时消息放在哪

| 手机状态 | 中继做什么 | 消息本身在哪 |
| --- | --- | --- |
| App 在前台，套接字还在，电脑还没 `wopened` | 最多排队 4MB，再多就 `1009` | 只在内存 |
| 电脑闪断 30 秒内，这条套接字还在 | 最多 1MB | 只在内存，不落盘 |
| 手机锁屏、进程被收走、根本没有套接字 | 不存聊天，也不存审批 | 电脑自己的磁盘。中继只负责把 `push` 交给苹果或谷歌。FCM 的 data 消息最多在谷歌放 24 小时 |
| 人过了一小时再打开 App | 没有补发队列 | 手机重新握手，向电脑拉历史 |

所以「离线排队」在 Alma 里是电脑上的产品状态，加上一条叫醒。中继的 30 秒 / 1MB 只覆盖网络抖一下。

---

## 3. 多台电脑、herdr、跨机器派活

### 一个手机管多台电脑

中继的一张表是 `tokenHash → 这一条电脑插座`。没有「这个账号下面有哪些电脑」。账号 JWT 只决定谁可以占用中继，不把多台电脑编成一组。

手机侧的模型在官网，不在中继里（[中文手机文档](https://alma.now/docs/zh/guide/mobile)，[首页](https://alma.now/)）：

- 一台手机可以配对多台电脑，在 App 的设置里切换。
- 所有已配对电脑的 Agent 可以出现在同一张列表里，每条标明来自哪台电脑，回复送回那一台。`alma.md` 已记下 v0.4.2430 的更新文案会写电脑名（例如 “On HQ”），这里不重复那次实查。
- 桌面端之间也一样：在「添加电脑…」里粘贴另一台电脑的远程访问配对链接（[中文 herdr 文档](https://alma.now/docs/zh/features/herdr)）。

发现电脑的办法就是这份配对链接，没有单独的目录服务。中继不会告诉手机「现在哪台是主的」。

### 连接路线：局域网，Tailscale，然后才是中继

同一 Wi-Fi 时，手机直连电脑，直连失败才走中继。防火墙挡住端口时，远程访问页会提示怎么放行（[手机文档](https://alma.now/docs/zh/guide/mobile)）。

发布说明把失败后的顺序写清楚了：

- [v0.4.2107](https://github.com/yetone/alma-releases/releases/tag/v0.4.2107)（2026-12-09）：某个局域网地址 TCP 通了但握手失败时，不再死咬这个地址、直接掉进中继空转。先试下一个地址，**包括 tailnet**，再走中继。
- [v0.4.2112](https://github.com/yetone/alma-releases/releases/tag/v0.4.2112)（2026-12-09）：iOS 和 Android 可以选「只走 Tailscale」。只用这台 Mac 的 Tailscale 地址，不走局域网，也不走中继；Tailscale 断了就明说，不偷偷换别的路。Android 上这是菜单里的一行。

中继源码里没有 Tailscale。这条路线是闭源客户端自己拨的。直连走通时，业务流量不到中继；推送仍然要有人拿着 APNs / FCM 密钥代发，官方中继或自建中继都可以干这件事，直连替代不了推送。

贡献者墙还记了一笔：`v0.4.2130` 起 `alma sing` 不再默认使用私有局域网地址或 ssh（[contributors](https://alma.now/docs/contributors)）。具体命令行行为没有公开规格，这里只记有这条变更。

### herdr、lead、legion、swarm 怎样跨机器

herdr 是 Agent 跑着的地方（Claude Code、Codex、pi 等），关掉终端也不停。Alma 是它的图形客户端：侧栏点一个面板，就把终端会话画成对话；你打的字送进那个面板，像在本机键盘上打的一样。侧栏按「等你输入 / 正在做 / 做完」分组，做完的未读会标出来。可以静音一个工作区或一个标签（[herdr 文档](https://alma.now/docs/features/herdr)）。

跨机器没有单独的「派活帧」。文档写的是：一台 Alma 连上另一台电脑的 Alma，然后看、答、新建那台电脑上的 herdr 代理。贡献者墙把边界写得很具体（[contributors](https://alma.now/docs/contributors)）：

- `v0.4.1925`：在另一台机器的空间里新建标签，标签开在那台机器上。
- `v0.4.2184`、`v0.4.2202`：另一台 herdr core 机器上的文件，在那台机器上列、预览、读取。同名本地路径不会被拿来冒充。
- `v0.4.546`、`v0.4.549`：聊天卡片打开的是「herdr 真正跑在哪台电脑」上的那个会话。

lead、legion、swarm 的状态在那台电脑上，不在中继里：

| 名字 | 公开资料里它是什么 | 跨机器 |
| --- | --- | --- |
| lead | 一个主对话，下面缩进挂着它拉起的线程。设置里可以把已收起的线程折进主行（[v0.4.2102](https://github.com/yetone/alma-releases/releases/tag/v0.4.2102) 的「Fold a Lead's Chats Under It」；贡献者墙 `v0.4.1646`） | 线程的文件链接打开的是那些线程自己的目录（`v0.4.2060`）。目录在哪台电脑，活就在哪台电脑 |
| legion | 小队界面：阵型、营房、基地。空页有「添加项目」（贡献者墙 `v0.4.2049`、`v0.4.2286`）。今天的 [v0.4.2645](https://github.com/yetone/alma-releases/releases/tag/v0.4.2645)（2026-12-13）仍在给 Legion 里的成员选模型 | `v0.4.2267`：lead 和 legion 小队从 Node 原来存放的位置重新读出来。存放点是电脑本地 |
| swarm | 工人列在协调者下面，只列一次（贡献者墙 `v0.4.1228`）。[v0.4.2122](https://github.com/yetone/alma-releases/releases/tag/v0.4.2122) 提到桌面端对 chat swarm 的后台轮询做了省电 | 没找到「中继把一个 swarm 调度到备用电脑」的协议。工人跟协调者在同一套 herdr 里 |

`alma-plugins` 的插件目录是 `catppuccin-theme`、`cursor-auth`、`hello-world`、`nowledge-mem`、`openai-codex-auth`、`prompt-enhancer`、`token-counter`、`tool-monitor`、`xai-grok-auth`。代码搜索 `legion` 的命中数是 0。这三样都在闭源客户端里。

和 Clio 的对应关系：Alma 的「在别的电脑上开线程」等于「客户端已经配对了那台节点，然后让那台节点自己的 herdr 开工」。会话留在创建它的那台电脑上。这和 Clio「会话归创建它的节点所有，不自动迁移」（ADR-0001）是同一类约束。Alma 没有把一台 Mac mini 选成唯一大脑、NAS 和 VPS 自动接班的协议。

---

## 4. 自建中继和 Tailscale 直连

可以完全不经过 `relay.alma.now`。桌面端设置里选「使用自建中继」，填 `https://` 地址。手机跟着配对链接走。

三条部署，都在中文 README 里：

| 办法 | 要什么 | 空闲时 |
| --- | --- | --- |
| Cloudflare Workers | 免费套餐即可。SQLite Durable Object + WebSocket 休眠。`npx wrangler deploy` | 官方写：一个空闲配对几乎不产生费用。隧道状态在内存；休眠后内存队列会丢，所以续接窗口里用定时器硬把对象撑醒（[`worker.mjs` 544–550 行](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/cloudflare/worker.mjs#L544-L550)）。真正写入 DO 存储的是共用的 APNs / FCM 提供者 token，不是聊天 |
| Docker Compose | 一台开了 80/443 的机器、一个域名。Caddy 自动申请证书，中继进程只听容器内 8787 | 镜像是 `node:22-alpine`，依赖只有 `ws`，以用户 `node` 跑，不写隧道磁盘（[`Dockerfile`](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/Dockerfile)） |
| 自己的反代 | Node ≥ 20，或 `ghcr.io/yetone/alma-relay` 只绑 `127.0.0.1:8787`。反代要放行 WebSocket，并关掉响应缓冲 | 同上 |

默认上限远大于一个人用：同时 10000 台电脑、每台 256 路 HTTP 加 256 路 WebSocket、协议 1 的请求体在内存里合计 512MB（流式上传不计入）、单请求体 128MB（[`index.mjs` 74–80 行](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/index.mjs#L74-L80)、[`PROTOCOL.md` 216–230 行](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/docs/PROTOCOL.md#L216-L230)）。一台电脑平时就是一条出站 WebSocket。本调研没有在机器上量过这个进程的常驻内存，不报一个 MB 数。

屏幕串流是另一笔账。`/turn` 只签发短命的 TURN 凭据，音视频不经过中继进程；Docker 的 `turn` profile 会再跑 coturn，要放行 UDP/TCP 3478 和 UDP 49160–49200。Clio 第一期不做远程屏幕的话，不必开 TURN。Cloudflare 也可以改用他们托管的 TURN，按出站流量计费（和 Realtime SFU 一起用时官方说免费）。

和「只用 Tailscale」放在一起看：

- Alma 的默认产品是「能直连就直连，否则走自己的 HTTPS 中继」。Tailscale 是后来加上的一条客户端路线，而且可以设成唯一路线。
- Clio 已经决定数据面用内嵌 Tailscale + 自己的 Headscale（ADR-0006）。Alma 这段经历支持的是：尾网不通时，再考虑一条普通 HTTPS 备用；尾网通时，业务不要再绕第三方或再绕一跳中继。
- 推送是中继现在比 Tailscale 多出来的那块。Tailscale 不代发 APNs / FCM。

自建中继的硬限制：苹果只接受「给这个 App 签名的那个团队」的 APNs 密钥。自建中继可以跑隧道，**不能**给官方 Alma iOS App 发通知。Android 同理，Firebase 只把推送送给这个服务账号所属项目里的 App。Clio 若自己签名、自己建 Firebase 项目，才能把 `apns.mjs` / `fcm.mjs` 配上自己的密钥。

---

## 5. Needs You、Live Activity、通知分级

三层「等你」，不要混成一个词：

| 层 | 公开说法 | 出处 |
| --- | --- | --- |
| 营销和手机首页 | 等你回答、或等你批准的 Agent 排到最前；它们一停就把推送送到手机。点按就能回答、批准一条命令，或往终端里打字 | [首页](https://alma.now/) |
| herdr 侧栏 | Needs input / Working / Done。桌面通知在「需要你」或「做完了」时响。工作区或标签可以静音 | [herdr 文档](https://alma.now/docs/features/herdr) |
| 手机列表的具体分组用词 | `alma.md` 已根据官网截图写成 Needs You（Wants approval / Asked you）→ Working → Settled | 不在这篇重复 |

Live Activity：

- 中继把 `pushType: "liveactivity"` 送到 `<topic>.push-type.liveactivity`，优先级可以降到 5（省电，可能晚到）。
- [v0.4.2015](https://github.com/yetone/alma-releases/releases/tag/v0.4.2015)（2026-12-09）：Go 服务器的 Live Activity 对齐原来的 Node 实现，并带了自动测试。
- [v0.4.2102](https://github.com/yetone/alma-releases/releases/tag/v0.4.2102) 的变更记录写着：Herdr on Go 从 0.4.2087 起支持手机推送和 Live Activity。更早的 0.4.2086 才是这套 Go 运行时的起点，当时还在实验开关后面。
- [#189](https://github.com/yetone/alma-releases/issues/189) 说 Live Activity 的内容态里有最多 3 条回合标题、工作区名字和 Agent 状态，而且 ActivityKit 的远程更新没法像普通通知那样在扩展里解密。这仍是那位作者的报告，不是协议字段。中继只要求 `payload` 是个对象，并且不超过 4096 字节。

通知分级，以 [v0.4.2122](https://github.com/yetone/alma-releases/releases/tag/v0.4.2122)（2026-12-09）为准。英文发布说明写的是 Android：

- 到达手机的内容可以选：全部、仅在需要时、关闭。
- 可以开关声音。
- 可以改成每 5、15 或 60 分钟一次汇总，而不是条条都响。
- 修了「一台手机配了多台电脑，同一条 Agent 通知重复响」。
- 已经织进网格的 Agent 只通知一次。

贡献者墙把同一版本写成手机的 Settings → Notifications：选什么能到手机、响不响、多久一次。iOS 是否逐项相同，这份英文发布说明没有单独列出。

另外两则和「别吵」有关，出处是贡献者墙而不是协议：`v0.4.1915` 前台打开着时，做完的 Agent 通知安静到达；herdr 文档允许按工作区或标签静音。

Clio 第一期 ADR-0005 不做 iPhone 系统推送。上面这套分级仍然值得先做进 App 内的「待确认」列表：需要批准的留在最前；做完的可以折叠成摘要；同一件事在手机和电脑上只响一次。真要做系统推送时，再把「仅在需要时 / 汇总」做成开关，并让推送正文保持空，见下一节。

---

## 6. 中继能看见什么，和 Clio 的审批怎么对

默认开着 E2E、并且桌面端 ≥ 0.4.329 时：

| 中继看得到 | 中继看不到 |
| --- | --- |
| 电脑和手机的 IP、连接时间、帧的长度 | 连接码。路由令牌是它的单向推导；URL 里出现的是令牌，代码声称不落日志 |
| 路由令牌的 SHA-256；URL 路径里的令牌本身（进程内存里有） | 加密帧里面的聊天、文件、审批参数 |
| `wopen` 的路径，所以知道这是 `/__alma_e2e__` | 下一次握手的密钥。每次握手换新的 |
| `push` 的完整 JSON：设备 token，以及桌面端放进 `payload` 的标题、正文、问题、终端摘录 | 官方声称：只有令牌、没有连接码时，完不成带连接码的 ECDH，也不能冒充任一方。握手代码不在本仓库，这条是 README 的保证，不是这篇对着实现核对过的 |
| 若开了 JWT：日志里的 `sub`。`/healthz` 在 Node 版还会报当前电脑插座数量 | 哪一台手机被「单独移除」。中继没有设备表 |
| 关掉 E2E 时：令牌等于连接码，HTTP 明文整段可见 | — |

被攻破的中继，在**当前这次**会话里可以丢帧、乱序、重放。重放窗口会丢掉已经接受过的计数器。它不能靠这次会话的材料解开下一次。它也可以干脆不转发。这些都是可用性攻击，README 认为不是解密。

推送是明文旁路。[#189](https://github.com/yetone/alma-releases/issues/189) 记录的载荷包括：权限提问的那一行、大约 20 行终端画面、回合标题、回复开头约 110 字、问用户的那句话、Live Activity 上的标题。终端画面里常有命令、路径，有时有凭据。作者还说：手机系统设置里关掉 Alma 通知，并不会让桌面端停发，因为没看到注销设备 token 的路径。维护者在 2026-12-06 把 issue 关掉，理由是改到 Discord 跟踪，**没有**写「已经改成加密」或「已经改成空叫醒」。从那天到 2026-12-13 的公开发布说明里，本调研没找到对应的修复条目。不能断言现在仍是这样，也不能断言已经好了。

配对链接被盗：官网的原话是它等于这台 Alma 的完全访问权。盗链的人可以自己做完握手，直到主人重新生成连接码，或电脑在会话层拒绝这台设备。中继帮不上「只踢这一台」——它分不出手机。二维码等于密码，不能截图进聊天、不能进仓库。

和 Clio 两条要求对一下：

| Clio | Alma 公开行为 | 该怎么用 |
| --- | --- | --- |
| 连得上不等于有授权（手册第 2 步，ADR-0006） | 中继只证明「这个令牌对上了一条电脑插座」。配对链接等于完全访问 | 尾网成员身份、节点配对、审批，继续分成三道门。不要因为 WebSocket 通了就接受批准 |
| 应答接口单独认证，节点上的工具进程拿不到 | 中继没有应答接口。批准是加密隧道里的一条普通消息，送到桌面端进程。公开资料没写「工具进程和应答入口分开」 | 这条不能向 Alma 抄。Clio 仍要自己把应答入口和工具进程隔开 |
| 审批先落库，再暂停；重启后从库里把卡片摆回来（ADR-0005） | 中继不存审批。30 秒队列只在内存，而且只覆盖闪断 | 审批记录放在**执行那台节点**的库里。中继或推送最多带一句「有事」，卡片内容以库为准 |
| 任何一台连着的客户端都能批，先提交的生效；执行前再核对对象和档位（ADR-0005） | 中继不管竞态。发布说明只做到「织进网格的 Agent 只通知一次」「一台手机配多台电脑时不要重复响」 | 通知去重可以学。批准的胜负和复核仍按 ADR-0005，在节点上做 |

---

## 7. 对 Clio 多节点的启发

现在的结构是：Mac mini 当主节点，NAS 存数据和备份并兼备用，香港 VPS 当 Headscale 门卫并兼备用，Windows / iPhone / 以后的安卓是客户端，可以选连哪一台。同一时间只有一个主节点，主人点切换后旧主让位。

Alma 有两套机制，正好对应两件不同的事，混用会出事。

**第一套：每台电脑一份配对。** 手机和另一台电脑的 Alma 各自保存一份。列表里能同时看见所有电脑，回复回到持有那个会话的那一台。这和「客户端可选连哪个节点」以及「会话不自动迁移」相符。Mac mini、NAS、VPS 应该各有各的身份（在 Clio 里就是尾网上的节点身份），客户端记住这三台，界面上标明会话在哪一台。

**第二套：同一个配对被第二台注册，旧的收到 `4000` 并停住，等人亲手点「使用这台电脑」。** 这适合「两个进程抢同一个身份」，例如一台机器上的节点程序崩溃重启、新进程接过这条隧道，旧进程不许死循环重连。它不适合「主人把主节点从 Mac mini 换成 NAS」：顶号拆的是整条隧道，那台机器上还在跑的会话、还没续传完的文件，客户端会一起看到 `1012` 或 `502`。备用节点若和主节点共用一个令牌，它在当备用的时候就是断开的，主人没法先连上去看一眼再切换。

所以让位应该让的是**主节点这个角色**，不是那台机器的网络身份：

1. 客户端发现节点，靠 Headscale 上已经有的节点名单，不靠中继当目录。Alma 没有目录，是因为每台电脑自己发配对链接；Clio 的协调服务已经在 VPS 上。
2. 主节点是一份租约或一条记录：谁持有、哪一代。客户端订阅或刷新这份记录。切换时新主写下一代，旧主看到代数变了就停止「以我为准的同步」，并继续接待自己名下的会话。
3. 旧主不要因为让位去拆掉正在看这条会话的客户端。那些客户端本来就连的是「这台节点」，不是「当前主节点」这个角色。只有把主节点当成默认同步对象的操作，才改道到新主。
4. 切换瞬间会丢的，是半空中的帧，不是已经落库的审批。Alma 的续接也迁移不了会话：新进程若不带旧的套接字 id，旧手机连接会被 `1012` 关掉，E2E 重新握手，历史向节点要。Clio 的审批按 ADR-0005 先落库，重连后从库里摆出卡片，而不是指望 30 秒内存队列。
5. 两台同时认为自己是主的时候，用代数或租约裁决，输的一方停止主职责，并且不要自动抢回来。Alma「收到 `4000` 就停，等人点使用这台电脑」教的是这个停手，不是教两台机器共用一个令牌。
6. 路线可以学 v0.4.2107 / v0.4.2112：同一局域网先直连；握手失败就换下一个地址，包括尾网，不要死磕一个 TCP 通了但协议不对的地址；提供「只走我的尾网」，失败就说失败，不悄悄改走别人的中继。

香港 VPS 上已有 Headscale。再放一个 `alma-relay` 进程，就个人一两台电脑而言，只是多一条出站 WebSocket，和 16GB 的 Mac mini 不是一笔资源账。要不要放，取决于有没有尾网盖不住的网络。第一期数据面仍按 ADR-0006 走尾网。中继若以后要做，只适合当「尾网不通时的备用管道」或「空内容的推送桥」，并且推送密钥用 Clio 自己的，不把聊天正文放进 `payload`。

### 哪些代码能改编，版权怎么留

许可证是 MIT。条件是：所有副本和实质部分都带上版权声明和许可声明全文（[`LICENSE` 1–13 行](https://github.com/yetone/alma-relay/blob/5d21d184a92acaef148b80a32403487342d137ac/LICENSE#L1-L13)）。

文件头至少保留：

```text
Copyright (c) 2025-2026 yetone

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.
```

后面的免责声明也在同一份 `LICENSE` 里，实质改编要整份带上，不要只留版权行。README 若致谢上游，写 `yetone/alma-relay` 和这个 commit。

值得搬的是行为已经在 MIT 树里的这些文件（都在 `5d21d18`）：

| 文件 | 搬什么 | 不必搬什么 |
| --- | --- | --- |
| `docs/PROTOCOL.md` | 帧、续接、背压、E2E 帧计数的**规则说明** | 它不包含握手实现 |
| `shared.mjs` | 协议协商、二进制帧、`/c/<token>` 解析、JWT 门闩、按流窗口 | — |
| `index.mjs`、`cloudflare/worker.mjs` | `4000` 顶号、30 秒续接、1MB / 4MB 队列、慢手机只拖自己那条流 | Cloudflare 的多区域 `LOCATION_HINT`。Clio 没有这个拓扑 |
| `apns.mjs`、`fcm.mjs` | 代发、批量 64、失效 token 回传、Live Activity 主题后缀、FCM data-only | 官方 Alma 的密钥和主题 `me.yetone.alma`。Clio 用自己的 |

E2E 的 ECDH / HKDF **没有可改编的源码**。若 Clio 第二期要在备用 HTTPS 通道上加密，要么自己设计并审计，要么继续让 Tailscale 承担加密（ADR-0006 第一期「不自己写加密」）。不要从闭源 App 里把握手抠出来。

改写成 Go 时：若是照着这些文件翻译的实质部分，同样带上上面的版权和 MIT 全文。只学「30 秒后续接、顶号就停手、推送与业务通道分开」这几句话，不复制代码，就在文档里致谢，不必把许可全文贴进每个 Go 文件。
