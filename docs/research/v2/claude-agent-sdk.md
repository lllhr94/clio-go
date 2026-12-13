日期：2026-12-13。来源：Claude 调研子代理。状态：已采纳。

# Claude Agent SDK 0.3.346：换账号启动、额度、中断、遥测、登录

核验日期：2026-12-13。npm `latest` 为 `@anthropic-ai/claude-agent-sdk@0.3.346`（镜像 `registry.npmmirror.com` 的 `dist-tags.latest`；官方 registry 元数据同一版本）。该版 changelog 写明与 Claude Code **v2.1.346** 对齐。

实现不在 GitHub 仓库里。`anthropics/claude-agent-sdk-typescript` 的 `main` 只有 CHANGELOG、examples、scripts，没有 `sdk.mjs`。下面的行号来自解包后的 npm 包 `sdk.d.ts` / `sdk.mjs`。`sdk.mjs` 是单行超长的打包文件，行号能定位，片段用字符串检索。

官方文档：<https://code.claude.com/docs/en/agent-sdk/typescript>  
changelog：<https://github.com/anthropics/claude-agent-sdk-typescript/blob/main/CHANGELOG.md>

---

## 1. 怎么指定可执行文件和参数

### 四个名字

| 选项 | 类型 | 实际行为 |
|---|---|---|
| `pathToClaudeCodeExecutable` | `string` | 不传则用包内嵌的本机二进制。传入的路径会先被检查是否存在。 |
| `executable` | `'bun' \| 'deno' \| 'node'` | 只在要跑的是 JS 入口时当运行时。默认 `bun` 存在则用 bun，否则 node。 |
| `executableArgs` | `string[]` | 类型注释写的是「传给 JS 运行时的额外参数」。0.3.346 的实现里，**原生二进制也会把它们接到 CLI 参数前面**。 |
| `spawnClaudeCodeProcess` | `(options: SpawnOptions) => SpawnedProcess` | 传入后完全取代默认 `spawn`。文档用途是 VM / 容器 / 远程。 |

类型：`sdk.d.ts` 1872–1876、2221、2746–2765、11004–11037。  
文档表：<https://code.claude.com/docs/en/agent-sdk/typescript> 的 `Options` / `SpawnOptions`。

`SpawnOptions` 字段是 `command`、`args`、`cwd?`、`env`、`signal`。`ChildProcess` 满足 `SpawnedProcess`（要有 `stdin`/`stdout`/`kill`/`exit`/`error`）。

### 0.3.346 实际怎么拼命令

`sdk.mjs` 第 186 行：

```text
function Qst(e){return![".js",".mjs",".tsx",".ts",".jsx"].some((n)=>e.endsWith(n))}
let ct=Qst(l), Ee=ct?l:s, qe=ct?i:[...i,l], He=[...qe,...B]
```

- `l` = `pathToClaudeCodeExecutable`，`s` = `executable`，`i` = `executableArgs`，`B` = CLI 参数。
- 路径**不是** `.js/.mjs/.ts/.tsx/.jsx` 结尾：`command = 该路径`，`args = executableArgs + CLI 参数`。
- 路径是这些扩展名：`command = bun|node`，`args = executableArgs + [脚本路径] + CLI 参数`。

CLI 参数固定以这四项开头（同一行，全文只出现一次 `input-format`，**没有** `--print` / `-p`）：

```text
--output-format stream-json --verbose --input-format stream-json
```

后面按选项追加，包括 `--permission-mode`、`--resume`、`--session-id`、`--add-dir`、`--permission-prompt-tool=stdio`（设了 `canUseTool` 时）、`--await-initialize` 等。

官方 headless 文档的示例都带 `claude -p`：<https://code.claude.com/docs/en/headless>。SDK 自己不传 `-p`。二进制是否把 `--input-format stream-json` 当成 print 模式：**未核实**（CLI 参数解析不在这个 npm 包里）。

裸命令名（`"claude"` 而不是绝对路径）在 0.2.45 会因 `existsSync` 失败：<https://github.com/anthropics/claude-agent-sdk-typescript/issues/205>。0.2.63 起 changelog 写已按 PATH 解析。0.3.346 仍建议写绝对路径。

### 能不能改成 `sudo -n /usr/local/sbin/clio-cli claude <SDK 参数>`

可以，两条路：

**推荐：`spawnClaudeCodeProcess`。** 钩子拿到的 `args` 就是 SDK 本来要传给二进制的那串（含上面的 `stream-json`）。忽略 `command`，自己：

```text
sudo -n /usr/local/sbin/clio-cli claude <options.args>
```

`cwd`、`env`、`signal` 原样带上。`signal` 不是调用方的 `AbortController`：SDK 先关 stdin，再等约 2 秒，然后才 abort 这个 signal（`sdk.d.ts` 11015–11036；源码 `var qst=2000`，`sdk.mjs` 第 186 行）。

**类型没写、但 0.3.346 代码做得到：**  
`pathToClaudeCodeExecutable: "/usr/bin/sudo"`（必须是真实文件），`executableArgs: ["-n", "/usr/local/sbin/clio-cli", "claude"]`。  
因为 sudo 不是 JS 扩展名，拼出来就是 `sudo -n /usr/local/sbin/clio-cli claude <CLI 参数>`。  
这把 `executableArgs` 当成「插在目标二进制前面的参数」用，和类型注释（JS 运行时参数）不一致。脚本若把 `claude` 解析成目标用户 PATH 里的另一个版本，就和 SDK 自带的 2.1.346 对不上。

不要把 sudo 参数塞进「指向真正 claude 二进制」的 `executableArgs`：那些参数会进 claude，未知 flag 会直接退出。

### SDK 放进子进程环境的变量

`options.env` **整表替换**，不与 `process.env` 合并。不传则拷贝 `process.env`。类型注释：`sdk.d.ts` 1850–1866。

在这份环境上，SDK 还会改这些（`sdk.mjs` 第 186 行和第 194 行）：

| 变量 | 何时写入 | 不写会怎样 |
|---|---|---|
| `CLAUDE_CODE_ENTRYPOINT=sdk-ts` | 未设置时强制写上 | CLI 不会把自己当成 TS SDK。另一次会话的入口（如 `claude-desktop`）会换一套系统提示、缓存前缀对不上。见 <https://github.com/anthropics/claude-agent-sdk-typescript/issues/520> |
| `CLAUDE_AGENT_SDK_VERSION=0.3.346` | 未设置时 | 标识用。缺了是否拒绝启动：**未核实** |
| `CLAUDE_CODE_SDK_READS_SESSION_STATE=1` | 任意大小写都没有时 | SDK 用来打开会话状态上报。缺了的具体表现：**未核实** |
| `CLAUDE_CODE_SDK_READS_STARTUP_MARKS=1` | 同上，且另有一个内部条件为真时 | 同上，**未核实** |
| `CLAUDE_CODE_ENABLE_SDK_FILE_CHECKPOINTING=true` | 开了 `enableFileCheckpointing` | 文件回退功能依赖它 |
| `CLAUDE_CODE_SDK_HAS_OAUTH_REFRESH=1` / `CLAUDE_CODE_SDK_HAS_HOST_AUTH_REFRESH=1` | 宿主提供了对应回调时 | 刷新登录用 |
| `CLAUDE_CONFIG_DIR` | 调用方指定了配置目录时 | 同时写 `CLAUDE_SECURESTORAGE_CONFIG_DIR` |
| 删掉 `NODE_OPTIONS` | 总是 | 防止把宿主的 Node 参数带给子进程 |
| `DEBUG` | 仅当 `DEBUG_CLAUDE_AGENT_SDK` 为真时设为 `1`，否则删除 | |
| `BUN_ENABLE_CRASH_REPORTING=0` | 两个 BUN crash 变量都空时 | 关掉 Bun 崩溃上报 |

另外原样保留调用方放进 `env` 的一切，包括 `HTTPS_PROXY`、`CLAUDE_CODE_OAUTH_TOKEN`、`ANTHROPIC_API_KEY`。用户设置文件里的 `env` 块还能盖过这些，除非 `settingSources` 不含 `user`（changelog 0.2.73）。

**脚本如果先清空环境再 exec，上面这张表全部丢失。** `spawn` 的 `env` 只作用在 SDK 直接拉起的那个进程上（`sdk.mjs` 第 186 行把这份 `env` 交给 `spawn`）。脚本再清空之后，Claude Code 看到的是空环境。`HOME` / `PATH` SDK 不负责改，清掉之后家目录和外部命令一起没了。sudo 是否在脚本运行前就做了 `env_reset`：本次没打开 sudoers(5)，**未核实**；不依赖它，脚本自己的清空已经够把这些变量丢掉。

### stdin / stdout 协议

双向都是一行一个 JSON（NDJSON）。

- 写出：`sdk.mjs` 第 192 行 `se(s)+` 加换行（打包源码里是模板字符串换行），再 `transport.write`。`se` 是 JSON 序列化。
- 控制请求形状（第 190 行）：`{ type: "control_request", request_id, request: { subtype, ... } }`。
- 第一条必须是 `initialize`。不是的话，Claude Code v2.1.317+ 以启动失败 `initialize_not_first` 退出。文档：<https://code.claude.com/docs/en/agent-sdk/typescript> 的 `SDKStartupFailureReason`。包装脚本不能往 stdout 打任何字，也不能先读掉 stdin。
- stdout 上的 `type` 包括 `control_request`、`control_response`、`control_cancel_request`、普通消息（`sdk.mjs` 第 187–188 行）。`can_use_tool` 走这条管道，回调在**宿主进程**里执行。
- stderr 单独读，不进协议。`options.stderr` 收文本。

headless 对 `stream-json` 的说明（一行一个 JSON 事件）：<https://code.claude.com/docs/en/headless>。

---

## 2. 子进程换成另一个 Linux 账号

协议本身不看 uid。`cwd`、权限模式、`canUseTool` 都还能用，但文件系统和家目录换成 `clio-claude` 的。

### 工作目录

`options.cwd` 默认 `process.cwd()`，原样传给 `spawn` 的 `cwd`（`sdk.d.ts` 554；`sdk.mjs` 第 186 行 `spawnLocalProcess`）。目录不存在时，启动错误会写明 `options.cwd`（同一行 `executable_launch_failed` 文案）。

`sudo` 是否保住这个 cwd 取决于 sudoers（进不了该目录时，sudo 可能改到目标用户家目录）。**未在本机 sudo 上核实。** Claude 的项目键是进程真正的 cwd。会话文件落在：

`~/.claude/projects/<把 cwd 编成目录名>/`

官方例子：`/home/user/work/my-repo` → `~/.claude/projects/-home-user-work-my-repo`。  
<https://code.claude.com/docs/en/claude-directory>

这里的 `~` 是 **clio-claude 的 HOME**，不是后端账号。后端进程直接去读自己的 `~/.claude/projects` 会对不上。SDK 的 `sessionStore` 也有这句警告（`sdk.mjs` 第 194 行）：自定义 spawn / 容器导致子进程 `CLAUDE_CONFIG_DIR` 和父进程不一致时，镜像帧会被丢掉。

`clio-claude` 必须能进入并按工具需要读写 `cwd`。`bypassPermissions` 只跳过 Claude 的确认，不跳过操作系统权限。

### 会话文件

明文 JSONL，在目标用户的 `~/.claude/projects/`（或 `CLAUDE_CONFIG_DIR/projects/`）。内容包括工具读过的文件和命令输出。默认保留约 30 天。  
<https://code.claude.com/docs/en/claude-directory>

`persistSession: false` 对应 `--no-session-persistence`，不落盘（`sdk.d.ts` 的 `persistSession`；headless 文档同一选项）。

### `cwd` 选项

就是上一节的 spawn cwd，同时是项目设置、`.claude/`、会话目录的根。`projectConfigRoot`（Claude Code ≥ 2.1.275）可以让项目配置读另一个检出，而 `CLAUDE.md` 仍从 `cwd` 读。文档 `Options.projectConfigRoot`。

### 权限模式

`permissionMode` 变成 `--permission-mode`。取值 `default | acceptEdits | bypassPermissions | plan | dontAsk | auto`（`sdk.d.ts` 2222–2235）。`bypassPermissions` 还必须 `allowDangerouslySkipPermissions: true`。不传时 CLI 自己选（设置里的 `defaultMode`，否则在可用时用 `auto`）。换 uid 不改变这条旗标，只改变工具真正动到的文件属主。

### `canUseTool`

回调在后端进程里跑，经 stdin/stdout 的 `can_use_tool` 控制请求往返，不在 `clio-claude` 里跑。设了回调就会加 `--permission-prompt-tool=stdio`（`sdk.mjs` 第 186 行）。自动放行的调用（`allowedTools`、allow 规则、权限模式本身放行的）**不会**进回调。文档 `CanUseTool`：<https://code.claude.com/docs/en/agent-sdk/typescript>。

管道被掐掉就失效，见第 4 节的 issue。包装脚本必须把三条标准流原样交给最终二进制（`exec`，不要经过会读 stdin 的 shell）。

---

## 3. 额度

没有叫 `getUsage()` 的稳定方法。实验入口是：

```ts
usage_EXPERIMENTAL_MAY_CHANGE_DO_NOT_RELY_ON_THIS_API_YET(opts?: {
  skipBehaviors?: boolean
}): Promise<SDKControlGetUsageResponse>
```

`sdk.d.ts` 3542–3561。注释写明 EXPERIMENTAL，名字稳定前还会改。对应控制请求 `subtype: 'get_usage'`，可选 `skip_behaviors`（`sdk.d.ts` 4864–4874）。changelog 在 **0.3.169** 加入。

### `get_usage` 响应（0–100，ISO 时间）

`SDKControlGetUsageResponse`（`sdk.d.ts` 4879–4993）：

- `session`：本会话费用与 token（`total_cost_usd` 等），是本地估算。
- `subscription_type`：`'pro' | 'max' | 'team' | 'enterprise'` 或 `null`。
- `rate_limits_available: false` 且 `rate_limits: null`：API key、Bedrock、Vertex，或 **缺少 `user:profile` scope**。
- `rate_limits` 用**键名**区分窗口，不是一个带 type 的数组：
  - `five_hour`：5 小时
  - `seven_day`：7 天
  - 另外还有 `seven_day_oauth_apps`、`seven_day_opus`、`seven_day_sonnet`
  - `model_scoped[]`：按模型的周窗口，`display_name` + 同样的利用率字段（0.3.191 起）
- 每个窗口：`utilization` 注释为 **0–100 的百分比**；`resets_at` 为 **ISO 8601 字符串**；`utilization_precise` 为一位小数，0.3.335 起，只用于显示。是否触顶看 `utilization`，不要看 precise（注释写被封禁的账号这里可以略低于 100）。
- `extra_usage`：加量额度，金额是货币的最小单位（美元为分）。
- `behaviors`：扫本机最近转录，**不是**套餐窗口。`day` = 最近 24 小时，`week` = 最近 7 天。`skipBehaviors: true` 时为 null。0.3.305 起有 `recommendations` 和 `fix`。

### `rate_limit_event`（单位官方类型没写死）

`sdk.d.ts` 6637–6681，是正式导出类型，**没有**标实验。

```ts
{
  type: "rate_limit_event";
  rate_limit_info: {
    status: "allowed" | "allowed_warning" | "rejected";
    resetsAt?: number;
    rateLimitType?: "five_hour" | "seven_day" | "seven_day_opus"
      | "seven_day_sonnet" | "seven_day_overage_included" | "overage";
    utilization?: number;
    overageStatus?: ...;
    overageResetsAt?: number;
    // 以及 overageDisabledReason、isUsingOverage、limitScope、
    // errorCode: "credits_required" 等
  };
  uuid: string;
  session_id: string;
}
```

5 小时和 7 天靠 `rateLimitType`，不是靠两套消息类型。

- `utilization`、`resetsAt` 在类型里只是 `number`，**没有写 0–1 还是 0–100，也没有写秒还是毫秒。单位未核实。**
- 不要和 `get_usage` 的 0–100 / ISO 混用。网上有客户端把事件的 `utilization` 乘 100、把 `resetsAt` 当 Unix 秒（例如 T3 自己的 `claudeUsageLimits.ts`）。那是消费者的读法，不是这份类型的契约。
- 0.3.346 的 `SDKRateLimitInfo` **没有** `unifiedWindows`。有人在 Claude Code 2.1.259 / SDK 0.3.257 的线上消息里看到过该字段，且 `status: "allowed"` 时顶层 `utilization` 缺失、桶里的数像 0–1 小数：<https://github.com/anthropics/claude-code/issues/91857>。当前类型未收录，不能当契约。
- 文档页上的 `SDKRateLimitEvent` 比 0.3.346 的 `sdk.d.ts` 少字段（缺 `rateLimitType` 等）。以包内类型为准。
- 类型进 SDK 的时间：Claude Code v2.1.45 的 changelog 声称加入，但 0.2.45 的 `sdk.d.ts` 只在联合类型里引用、没写出声明：<https://github.com/anthropics/claude-agent-sdk-typescript/issues/184>。`errorCode` 等三个字段在 SDK **0.3.181**（Claude Code v2.1.181）。`overageEnabled` 在 **0.3.295**。
- 超限后大约每 30 秒会再发一次（changelog 0.3.280 附近）。`CLAUDE_CODE_RETRY_WATCHDOG` 在开始等待时发 `rejected` + `resetsAt`。

第三条通道：把 `/usage` 当提示发给会话，助手消息上会有实验性 `usage_report`（`SDKUsageReport`，SDK ≥ 0.3.273）。那里的 `percent` 是 0–100，`resets_at` 是 ISO。和 `get_usage` 不是同一个对象。文档：同一页的 `SDKUsageReport`。`setup-token` 默认只有 `user:inference`，这条结构化报告默认不会附上。

---

## 4. 中断和停止

| 做法 | 行为 |
|---|---|
| `query.interrupt()` | 只在 **streaming input**（prompt 是异步可迭代）下可用。向 CLI 发 `{ subtype: "interrupt" }`（`sdk.mjs` 第 190 行）。CLI 声明了 `interrupt_receipt_v1`（Claude Code ≥ 2.1.205）时，返回 `still_queued` 等；更老的 CLI 解析为 `undefined`。文档 `Query.interrupt`。 |
| `options.abortController.abort()` | 先 `stdin.end()`，等 `qst`（2000 ms），再 abort `SpawnOptions.signal`。自定义 spawn 若把这个 signal 交给 `child_process`，强杀发生在这两秒之后。要立刻杀，听自己的 `AbortController`。 |
| `query.close()` | 立刻 `stdin.end()`。直接子进程还活着的话：等 2000 ms，`SIGTERM`，再过 5000 ms 仍未退出则 `SIGKILL`（Windows 只走 `SIGKILL`）。`sdk.mjs` 第 186 行。`close()` 不等待进程真正退出：<https://github.com/anthropics/claude-agent-sdk-typescript/issues/494>。 |

`interrupt()` 在转录里写成「用户打断了」。宿主自己停机时，没有公开参数能改这句措辞：<https://github.com/anthropics/claude-agent-sdk-typescript/issues/545>。

### 已知卡住

- 收到最终 `result` 后 `for await` 仍不结束，`interrupt()` 也不把生成器关掉。子进程空转在 stdio 上。打开：<https://github.com/anthropics/claude-agent-sdk-typescript/issues/279>（0.2.132 上有人复现；评论里的权宜之计是看到本轮 `result` 就跳出循环）。
- streaming 输入在第一轮 `result` 之后关掉 stdin，后台子代理再要 `canUseTool` 就永久失败：`Tool permission request failed: Error: Stream closed`。打开：<https://github.com/anthropics/claude-agent-sdk-typescript/issues/376>。进程内 MCP 工具同样：<https://github.com/anthropics/claude-agent-sdk-typescript/issues/348>。
- changelog 0.3.160：PostToolUse hook 里 abort 曾经把调用进程挂死，该条写的是已修。以当时版本为准，不能外推到 279/348/376。

正确停掉一次查询：streaming 模式下先 `interrupt()`，读到这轮的 result（或带 `aborted: true` 的助手消息，SDK ≥ 0.3.214），再 `close()`。字符串 prompt 的单轮查询没有 `interrupt()`。只 `abort()` 不 `close()` 时，强杀要等 stdin EOF 加约 2 秒。

直接子进程若是 `sudo`，`SIGTERM` 打在 sudo 上。sudo 会不会转给 `clio-claude` 里的 claude：**未核实**。自定义 `SpawnedProcess.kill` 可以改成杀进程组。

---

## 5. 遥测和出站域名

npm 包的 `sdk.mjs` 里没有 `datadoghq`、`sentry.io`、`statsig`、`storage.googleapis.com` 这些主机名（全文检索为零）。登录、模型和遥测是 **Claude Code 进程**发出去的，不是 Node SDK 自己另开一套。

当前官方清单：<https://code.claude.com/docs/en/network-config>  
关掉非必要流量的说明：<https://code.claude.com/docs/en/data-usage>、<https://code.claude.com/docs/en/env-vars>

### 落在 `*.anthropic.com` / `*.claude.ai` / `*.claude.com` 里的

| 主机 | 用途 |
|---|---|
| `api.anthropic.com` | 模型、WebFetch 域名检查、feature flag、遥测事件上报 |
| `claude.ai` | claude.ai 账号认证 |
| `platform.claude.com` | Console 登录；**claude.ai 账号的 token 交换、刷新、吊销也走这里** |
| `sso.claude.com` | 组织 SSO |
| `claude.com` | 浏览器登录页（再跳到 claude.ai）；文档 WebFetch |
| `downloads.claude.ai` | 插件可执行文件、原生安装器、更新检查 |
| `mcp-proxy.anthropic.com` | claude.ai 连接器。可关：`ENABLE_CLAUDEAI_MCP_SERVERS=false` |
| `code.claude.com` | 文档查找 |

只放行这三个后缀的子域，**模型调用和订阅登录的刷新是够的**。`platform.claude.com` 必须通，否则刷新失败。

### 不在这三个后缀里

| 主机 | 用途 | 不放行的后果 |
|---|---|---|
| `http-intake.logs.us5.datadoghq.com` | 运营遥测。仅直连 Anthropic API 时 | 可关。见下 |
| `browser-intake-us5-datadoghq.com` | 错误上报。直连 API，且服务端开关打开时 | 可关 |
| `storage.googleapis.com` | `/plugin` 的安装计数；**2.1.116 之前**的原生更新 | 插件市场元数据缺失；新版本更新不走这里 |
| `hcaptcha.com`、`*.hcaptcha.com`、`challenges.cloudflare.com` | **浏览器**登录页的人机验证 | CLI 的 HTTP 代理拦不到浏览器。无界面机器上本来就不要在这台机器上开浏览器 |
| `registry.npmjs.org` | npm 插件依赖、`npx` MCP | 这类安装失败 |
| `github.com`、`api.github.com`、`raw.githubusercontent.com` | 插件 git 克隆、PR 状态、`/release-notes` | 对应功能失败；非交互会话不拉 changelog |
| `bridge.claudeusercontent.com`、`*.frame.claudeusercontent.com` | Chrome 扩展桥、Artifact | 不用这些功能就可以不放行 |

当前这份 network-config **没有** `sentry.io`，也没有 `statsig.anthropic.com` / `statsig.com`。2026-06 有人发现 devcontainer 防火墙还留着已经 NXDOMAIN 的 `statsig.anthropic.com`：<https://github.com/anthropics/claude-code/pull/64728>。那份 PR 的正文还把错误上报说成 sentry.io，和**现在**的官方表（Datadog）不一致。某个 2.1.x 二进制是否仍会去碰旧主机：**未核实**。以 network-config 为准，并在代理日志里看一次真实启动。

错误上报默认开启的条件（data-usage）：订阅是 Pro / Max / Ultra、Claude Code ≥ 2.1.198、直连 Claude API、组织没有零数据保留或 HIPAA。Bedrock / Vertex / Foundry 默认关。

建议在**清完环境之后**仍保留：

- `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1`  
  任何非空值都算打开，**包括 `0` 和 `false`**。要恢复必须 unset。它关掉自动更新、遥测、错误上报、`/feedback`、feature flag（Remote Control 会不可用）。官方插件市场自动安装不在其中。
- 或分开：`DISABLE_TELEMETRY`、`DISABLE_ERROR_REPORTING`、`DO_NOT_TRACK`。`DISABLE_TELEMETRY` 同样是「设了就关」，包括设成 `0`。

代理变量顺序：`https_proxy`，然后 `HTTPS_PROXY`，然后 `http_proxy`，然后 `HTTP_PROXY`，用第一个已设置的。不支持 SOCKS。连到 `localhost` / `::1` / `127.0.0.0/8` 的 WebSocket 不走代理。  
<https://code.claude.com/docs/en/network-config>

---

> 注：已被 ADR-0016 取代

## 6. 无图形界面的 Linux 上首次登录（订阅）

SDK 拉起的是非交互会话。`/login` 这类只在终端界面里的命令不可用：<https://code.claude.com/docs/en/headless>。不要指望后端第一次 `query()` 时弹出登录。

### 做法

1. **长期令牌（给 CI / 脚本的官方路径）。** 在有浏览器的机器上跑 `claude setup-token`。浏览器走和 `/login` 一样的授权，令牌打在终端上，**命令自己不保存**。把值放进子进程的 `CLAUDE_CODE_OAUTH_TOKEN`。有效期一年，账号须为 Pro / Max / Ultra / Team / Enterprise。不能开 Remote Control，也不能拉 claude.ai 连接器。`--bare` 不读这个变量。  
   <https://code.claude.com/docs/en/authentication> 「Generate a long-lived token」。
2. **在 `clio-claude` 的家目录里做一次交互登录。** `claude` 打不开浏览器时，按 `c` 把 URL 拷出来，在别的机器上打开；页面若给出 code，再贴回 `Paste code here if prompted`。这需要 TTY，所以要在 `clio-claude` 的一次 `ssh -t`（或等价）里做，而不是经 SDK。完成后凭据留在该用户家里，以后 SDK 不用再登。

凭证优先级里，`CLAUDE_CODE_OAUTH_TOKEN` 排在「`/login` 写下的订阅 OAuth」前面（第 5 位 vs 第 7 位）。两边都有时用令牌。同一页「Authentication precedence」。

`setup-token` 默认只有 `user:inference`。`/usage` 的结构化 `usage_report` 因此默认不附带（文档 `SDKUsageReport`）。`get_usage` 在缺少 `user:profile` 时 `rate_limits` 为 null（`sdk.d.ts` 4896–4900）。类型注释没有点名 setup-token，但是同一条 scope 条件。要用套餐额度数字，需要一次完整 `/login` 写进 `.credentials.json`，而不是只有 setup-token。**setup-token 的 get_usage 是否必为 null：未单独写明，按 scope 注释推断。**

### 凭据放哪、权限

Linux：`~/.claude/.credentials.json`，模式 **0600**。设了 `CLAUDE_CONFIG_DIR` 就改放那个目录下的同名文件。由 `/login` 和 `/logout` 管理。  
<https://code.claude.com/docs/en/authentication> 「Credential management」。

对这个方案，`~` 必须是 `/home/clio-claude`（或脚本明确设置的 `HOME`）。文件属主是 `clio-claude`，后端账号默认读不了。不要把后端的 `~/.claude` 拷过去还留着别的属主。

另外：`~/.claude.json` 是全局状态（账号细节、个人 MCP），也在同一家目录。会话转录在 `~/.claude/projects/`。

刷新已保存的 OAuth 会访问 `platform.claude.com`（network-config 表）。代理必须放行。

---

## 对我们方案的建议

脚本行为：清空环境、降到 `clio-claude`、只留一个本机 HTTP 代理、再 exec 二进制。下面按容易踩的顺序。

1. **用 `spawnClaudeCodeProcess`，不要用 `executableArgs` 假装包装器。** 钩子里 `spawn("sudo", ["-n", "/usr/local/sbin/clio-cli", "claude", ...options.args], { cwd: options.cwd, env: options.env, stdio: ["pipe","pipe","pipe"], signal: options.signal })`。`args` 已经是 SDK 的 CLI 参数。脚本的 `claude` 子命令必须 exec **这一份 SDK 自带的二进制**（`@anthropic-ai/claude-agent-sdk-linux-x64` 的 glibc 版，版本 2.1.346），不要 exec 目标用户 PATH 里另一份 `claude`。musl 包在 glibc 主机上会 ENOENT，报错还像「找不到文件」。

2. **清空环境会丢掉 SDK 刚写上的变量。** `options.env` 只在 SDK 直接 spawn 的那个进程上。脚本若先清空再 exec，最终二进制看不到它们。sudo 在这之前会不会再清一次：**未核实**。脚本应显式保留并传给最终进程：`CLAUDE_CODE_ENTRYPOINT`、`CLAUDE_AGENT_SDK_VERSION`、`CLAUDE_CODE_SDK_READS_SESSION_STATE`、`CLAUDE_CODE_SDK_READS_STARTUP_MARKS`、`CLAUDE_CONFIG_DIR`（若宿主设了）、`CLAUDE_CODE_OAUTH_TOKEN` 或确保 `HOME` 指向已登录的家目录、代理变量、以及上面的关闭遥测变量。实现上可以让 sudoers 对这一条规则 `SETENV`，脚本从自己的环境里挑白名单，而不是 `env -i` 之后只剩代理。

3. **白名单里一定要有目标用户的 `HOME`、`USER`、`LOGNAME`、`PATH`。** 凭据和 `projects/` 都看 `HOME`。`PATH` 至少要能找到脚本会调用的 `git` 等。不要把后端进程的整份 `process.env` 拷进去：后端若由 Claude Code 拉起，会带上 `CLAUDECODE`、父会话 id。issue 520 说明这些会改变子会话的入口和缓存。

4. **stdout 必须是干净的 JSON 行。** 脚本和 sudo 都不能在 exec 前打印。不要 `sudo -t`。不要用会自己读 stdin 的 `su -`。第一条 stdin 是 `initialize`。

5. **`kill` 要打到真正的 claude。** SDK 默认只向直接子进程发 `SIGTERM`（2 秒）再 `SIGKILL`（再 5 秒）。直接子进程是 sudo。请在一台机器上确认 `sudo -n` 会把信号转给子进程；否则在自定义 `kill` 里杀进程组。未核实前不要假设 close 能收干净。

6. **cwd 用双方都能进入的目录，会话只从 `clio-claude` 的家目录读。** 后端不要去读自己的 `~/.claude/projects`。`resume` 交给 CLI（同一 `HOME`、同一 cwd）即可。目录属主和模式要让 `clio-claude` 能写转录。

> 注：已被 ADR-0016 取代

7. **登录做在 `clio-claude` 上，且不要指望 SDK 会话里 `/login`。** 要额度数字就做一次完整登录，让 `.credentials.json` 以 0600 留在该用户家里。`setup-token` 能调用模型，但默认没有 `user:profile`，`get_usage` 的套餐窗口很可能是 null。令牌若用环境变量传递，脚本的白名单必须保留 `CLAUDE_CODE_OAUTH_TOKEN`。

8. **代理放行 `api.anthropic.com` 和 `platform.claude.com` 就够模型与刷新。** 同时在清环境之后仍然设置 `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1`，否则订阅账号会去 Datadog（不在三个后缀里）。确认代理环境变量在最终进程里是 `https_proxy` 或 `HTTPS_PROXY`；只设了别的名字会被忽略。不支持 SOCKS。

9. **命令行上不要放密钥。** 默认 `settingsDelivery` 仍是 `argv`（0.3.345 起不设置会被标为废弃，未来默认改成 `initialize`）。`initialize` 需要 Claude Code ≥ 2.1.327；自带的 2.1.346 满足。MCP 的 `env` / `headers` 同理，保持 `mcpServersDelivery: "initialize"`（≥ 2.1.326），否则出现在 `ps` 里所有用户都能看见。

10. **停会话用 streaming prompt + `interrupt()`，再 `close()`。** 不要在后台任务还要 `canUseTool` 时结束输入迭代（issue 376，仍开着）。`for await` 在 `result` 之后可能不返回（issue 279，仍开着）。

11. **额度用实验方法，窗口用字段名。** `usage_EXPERIMENTAL_MAY_CHANGE_DO_NOT_RELY_ON_THIS_API_YET({ skipBehaviors: true })`。`five_hour` / `seven_day` 的 `utilization` 是 0–100，`resets_at` 是 ISO 字符串。流里的 `rate_limit_event.utilization` 单位官方没写，不要和 0–100 混算，直到在 2.1.346 上抓一条真实消息。
