日期：2026-12-13。来源：Claude 调研子代理。状态：已采纳。

# Go 测试 ↔ TypeScript 对照表

只读清点，2026-12-13。范围是仓库里全部 `*_test.go`（根目录、`internal/`、`cmd/`、`probes/`）。函数名用 `^func Test` / `^func Benchmark` 对过源码，没有 `Example`、没有 `Fuzz`。下面每一行的测试名都在对应文件里。

**怎么数。** 「测试」指 `Test*` 函数，共 84 个。表驱动测试一行一个函数，子用例写在「保证了什么」里。`Benchmark*` 另表，不进总数，也不进「需要移植」。按源码计，不按某一台机器 `go test` 能编过的计。

**大脑指什么。** 这里把「大脑」收成节点上的会话、审批、存储、模型接入、工具、密钥和写进模型上下文的时间。阅读探针（根目录 `main` / `stream_test.go`）和粒子球探针（`probes/orb-perf`）不算大脑。若 TypeScript 也重写这两块界面，第 6 节标成「不需要」的那 18 条要改判。

**平台。** `cmd/clio/settings_windows_test.go` 只在 Windows 编译。`internal/credentials/store_linux_test.go` 只在 Linux 编译。`TestSessionOwnershipSurvivesPathChanges` 的 `rename-lock`、`unlink-lock`，以及整个 `TestSessionLockRechecksReplacedEntry`，在非 Linux 上 `Skip`。

**仓库里没有的。** 没有节点配对、Headscale 登录、钥匙串 API 的测试。带密钥的 tailnet 拨号是最接近「配对之后怎么连」的一条，见 `TestKeyedHTTPUsesExplicitTailnetDialer`。没有名为污点的包；不把密钥、路径和供应商原文写进事件或模型请求的，归在第 3 节。

---

## 1. 总表

领域只用一个主领域。安全相关的行在第 3 节再列一遍，那里写明必须移植。

### 1.1 会话

| 文件 | 测试 | 保证了什么 | 领域 | TS 等价 |
|---|---|---|---|---|
| `cmd/clio/application_test.go` | `TestClientSendsStreamsStopsAndReopens` | 发出去的回合带着设备时区；流式半截可以停下，已写出的文字留下，草稿还在，不会多排出一个回合；关掉再开，侧栏和这条已中断的回合都还在。子用例：`send and stop`、`reopen`。 | 会话 | 需要。这是发送、停止、重开的用户可见契约。点击界面的写法不用照搬。 |
| `cmd/clio-session/main_test.go` | `TestMockSendReopenAndReplay` | 同一次请求再发一次，结果与第一次相同；按请求号查、看快照、从上次序号拉事件，都对得上；拿旧快照追平之后，和整份快照一致。 | 会话 | 需要。重放和追平是会话契约，入口不必是这个 CLI。 |
| `cmd/clio-session/main_test.go` | `TestStopCommand` | 停止先被记下，当时回合仍在进行；回合收尾时变成已中断，再停一次还是已中断。 | 会话 | 需要。停止必须落盘，不能只停在内存里。 |
| `internal/store/stop_test.go` | `TestStopStreamingTurn` | 停一个已经完成的回合、或一个不存在的请求，不会碰当前正在流的回合；停当前回合会取消模型、留下已写出的半截，并标成未完成；历史里下一轮能看见这半截。 | 会话 | 需要。停错回合或丢掉半截回复都会毁对话。 |
| `internal/session/batch_test.go` | `TestBatchesFlushOnTimerAndReturn` | 紧挨着的增量合成一批再交出，安静一会儿后的下一段单独成批；模型流中断时，已经交出的批次还在。 | 会话 | 需要。合并窗口的毫秒数是实现参数，等价测试锁「会合并、会再刷出、错误能传出去」即可。 |
| `internal/session/batch_test.go` | `TestBatchWriteErrorCancelsProducer` | 批次写不下去时，生成侧被取消，调用方得到的是保存失败，而不是继续往下写。 | 会话 | 需要。否则磁盘满了模型还在生成。 |
| `internal/agent/pi/limits_test.go` | `TestTurnModelCallLimit` | 一轮模型调用到 100 步就停，已完成的工具步骤都留在历史里。子用例：`repeated tool calls`（第 100 步仍要调工具则失败并停下）、`last allowed call completes`（第 100 步直接答完则整轮完成）、`approval survives restart`（第 99 步停在审批，关掉库再打开，批准后继续，并仍受这 100 步限制）。 | 会话 | 需要。步数上限要移植；其中审批子用例见第 3 节，必须有。 |
| `internal/timeline/time_test.go` | `TestPromptPrefix` | 写进模型的用户消息带上本地时间；距上一条够久才写间隔；没有时间就写「时间未知」；Unix 起点也算出钟点。子用例：`unknown`、`no predecessor`、`short gap`、`one hour`、`three days`、`epoch is known`。 | 会话 | 需要。前缀会进模型上下文，错了历史对不上。 |
| `internal/store/turn_test.go` | `TestConcurrentCommandsAndReplay` | 同一请求正在跑时，重复提交会等到同一次结果，不会再叫一次模型；同时另起一条请求得到「忙」；另一个会话不受影响；同一个请求号配上不同正文会被拒绝；下一轮拿到的历史是完成了的那一轮。 | 会话 | 需要。这是回合所有权和重放。 |
| `internal/store/turn_test.go` | `TestFailedRunReplaysPartialResult` | 模型失败后，已写出的半截留下，对外只给固定的失败说明；再提交同一次请求不会再叫模型。失败正文里的密钥和网址不会进事件。没有回复的失败，下一轮历史里标成未完成。 | 会话 | 需要。半截回复的重放要移植；不落密钥见第 3 节。 |
| `internal/store/turn_test.go` | `TestKilledOwnerKeepsPartialReply` | 执行进程被硬杀掉之后，已提交的半截回复还在，未提交的那截可以没了；重开后这条回合是已中断，再跑下一轮时历史里带着这半截。 | 会话 | 需要。崩溃不能吞掉已经落盘的回复。 |

### 1.2 审批

| 文件 | 测试 | 保证了什么 | 领域 | TS 等价 |
|---|---|---|---|---|
| `cmd/clio/application_test.go` | `TestClientApprovalAfterReopen` | 回合停在等审批时可以关掉再打开，界面上仍能批准或拒绝；批准后演示操作做完，拒绝后工具不跑。两边都把审批卡片收掉。子用例：`批准`、`拒绝`，各自先 `pause` 再 `answer`。 | 审批 | 需要。必须有。批准和拒绝都不能在重开后丢失。 |
| `internal/store/stop_test.go` | `TestStopWaitingApproval` | 还在等审批时停止，工具不执行，模型不续跑，审批卡片在回放后关上；迟到的批准或拒绝不再改变结果。 | 审批 | 需要。必须有。停掉的审批不能事后补跑。 |
| `internal/store/approval_test.go` | `TestLegacyApprovalEventRetainsItsRestartCount` | 用旧的审批答复事件回放时，回合上已经记下的崩溃重启次数还在，不会被盖成零。 | 审批 | 需要。必须有，前提是还要读现有事件。见第 6 节。 |
| `internal/store/approval_test.go` | `TestApprovalDecisionAndReplay` | 等审批时工具不跑、模型不续；同一请求再发一次仍是在等；别的请求插不进来；答错请求号无效。批准才执行被问的那一次，同批其余调用明确标成没执行；拒绝则一次都不执行。重复答复不再执行。历史里留下工具结果。子用例：`approved`、`denied`。 | 审批 | 需要。必须有。这是审批主路径。 |
| `internal/store/approval_test.go` | `TestApprovalRevalidatesAtExecutionNode` | 用户点批准时，若目标和参数变了、专精被放宽、或节点上限变严，旧审批作废，工具不跑，要重新问；节点上限变成不许时，直接拒绝执行，不再问。旧审批号不能通过新的那张卡片。子用例：`target`、`parameters`、`specialty loosened`、`node ceiling tightened`、`node ceiling denied`。 | 审批 | 需要。必须有。否则批准的是一件事，执行的是另一件。 |
| `internal/store/approval_test.go` | `TestConcurrentApprovalsUseFirstAnswer` | 两处同时答复同一张审批时，先开始执行的那次算数，工具只跑一次，两边看到同一结果。 | 审批 | 需要。必须有。 |
| `internal/store/approval_test.go` | `TestApprovalEventFailureRollsBackApproval` | 审批事件写不进库时，整段暂停失败，库里没有审批行，工具不执行，模型不续跑。 | 审批 | 需要。必须有。不能出现「没记下审批却已经执行」。 |
> 注：已被 ADR-0021 取代

| `internal/store/approval_test.go` | `TestKilledApprovalNode` | 进程在审批的各个时点被杀掉，重开后的状态符合那一时点，不会把没做完的工具再说成做完。子用例：`waiting`（反复重开仍在等，次数到上限后仍可手动批准并执行）、`answered`（已经记下的批准在被杀后照原样执行，后到的拒绝无效）、`answer-limit`（已答复且崩溃次数到上限则停止续跑，同批调用都标成未执行，不再准备工具、不再叫模型）、`executing`（执行中被杀则整轮中断，结果标成未知，同批其余未执行，重放不再执行）、`stopped-answered`、`stopped-executing`（停过之后被杀，重开仍是已中断，再批准也不会跑）。上限在源码里是 3 次（`MaxCrashRestarts`）。 | 审批 | 需要。必须有。 |
| `internal/agent/pi/approval_test.go` | `TestPiContinuesFromDurableToolResults` | 模型提出两个工具调用后停在审批；关掉库再打开并批准，只执行被问的那一次，续跑时交给模型的是落盘的工具结果，用户原文不被改写。 | 审批 | 需要。必须有。重启不能把同一次副作用做两遍，也不能丢掉结果。 |
| `probes/pi-approval/main_test.go` | `TestApprovalSurvivesProcessKill` | 独立小程序：等审批时杀掉进程，再打开仍在等，批准会写入那条笔记，拒绝则不写；再打开一次只重复打印已经结束的结果。子用例：`approve`、`deny`。它用的是探针自己的 `turn` 表，不是产品库。 | 审批 | 不需要移植这个探针。同一类保证已由 `TestKilledApprovalNode` 和 `TestPiContinuesFromDurableToolResults` 承担，那两条必须移植。 |

### 1.3 存储

| 文件 | 测试 | 保证了什么 | 领域 | TS 等价 |
|---|---|---|---|---|
| `internal/store/store_test.go` | `TestSQLiteBusyAndRetry` | 库被另一处事务占住时，领取回合会失败而不是写出半截；锁放开后重试，事件只有一条。 | 存储 | 需要。锁冲突不能弄脏回合。不必照搬 SQLite 的 `SQLITE_BUSY` 错误码。 |
| `internal/store/store_test.go` | `TestSQLiteFullRollsBackPartialDelta` | 空间不够、写不下新增量时，已经保存的回复还在，序号不前进；腾出空间后可以再写。 | 存储 | 需要。半截增量不能留在库里。不必照搬 `SQLITE_FULL`。 |
| `internal/store/store_test.go` | `TestMigrationFailureLeavesOriginalDatabase` | 打开一个打不开的旧结构时，迁移失败，版本号不动，原表和原数据还在，新产品的表不会留下一半。 | 存储 | 需要「失败不能写坏已有库」。是否还要兼容这次冲突的具体表，见第 6 节。 |
| `internal/store/store_test.go` | `TestCorruptDatabasePreserved` | 文件头就不是数据库时，打开失败，磁盘上的字节原样留下。 | 存储 | 需要。坏文件不能被打开逻辑覆盖掉。 |
| `internal/store/store_test.go` | `TestExistingNodeMigratesToWAL` | 按当前结构先写好的库，再打开后历史不变，节点编号稳定且再次打开还是同一个。测试还检查日志模式变成 WAL。 | 存储 | 需要「历史和节点编号在再次打开后不变」。WAL 是 SQLite 细节，换引擎可以不测日志模式。 |
| `internal/store/store_test.go` | `TestVersionTwoApprovalMigration` | 第 2 版库升上来之后：节点编号保留；已完成的回合还在；当时还开着的回合变成已中断；忙的回执还在；外键干净；再打开一次结果相同。 | 存储 | 需要，若 TS 还要打开现有节点库。见第 6 节。 |
| `internal/store/store_test.go` | `TestVersionThreeMigrationRollsBack` | 第 3 版迁移撞上已有的同名索引时，整次迁移撤回，版本停在 2，原事件还在，不会留下改了一半的表。 | 存储 | 需要「迁移失败整次回滚」。具体索引名是否要复现，见第 6 节。 |
| `internal/store/store_test.go` | `TestVersionFourTimelineMigration` | 还没有事件时间的旧库升上来后，回合正文不变，旧事件的创建时间是空的，再打开一次相同。 | 存储 | 需要，若还要读这种旧库。见第 6 节。 |
| `internal/store/store_test.go` | `TestVersionFiveBackfillsPausedModelCalls` | 给停在审批、或已经答复的旧回合补上模型调用次数：两个工具步骤记 2，一个记 1；再打开一次不重复加。 | 存储 | 需要，若还要读这种旧库，否则步数上限会算错。见第 6 节。 |
| `internal/store/store_test.go` | `TestCorruptBtreePreserved` | 文件头还在、内部页坏了时，打开失败并报损坏，文件内容不被改写。 | 存储 | 需要。和文件头损坏是同一类保证，针对另一种坏法。 |
| `internal/store/store_test.go` | `TestEventAppendFailureRollsBackStateAndSequence` | 事件插入被拒时，增量和收尾都不生效，回复和状态停在失败之前，序号不前进。 | 存储 | 需要。事件和回合状态必须一起成功或一起失败。 |
| `internal/store/store_test.go` | `TestCatchUpAfterCommitAndPruning` | 已经应用过的事件再送一次不会把回复写两遍；中间事件被删掉后，追平发现缺口并改拿整份快照，结果与库一致；事件全删光时也一样。 | 存储 | 需要。客户端追平不能在缺口上接错。 |
| `internal/store/locks_test.go` | `TestSessionOwnershipSurvivesPathChanges` | 一个回合正在执行时，另一条连接不能插进来跑，也不能改掉已写出的半截；原执行者结束后所有权放开，下一次才能跑。子用例：`hard-link`（各平台）、`rename-lock`、`unlink-lock`（仅 Linux：锁文件被改名或删掉再补一个同名文件，仍认原来的执行者）。 | 存储 | 需要「同一会话同时只有一个执行者」。后两个子用例是 Linux 文件锁语义，TS 若不用这套锁可以不照搬，见第 6 节。 |
| `internal/store/locks_test.go` | `TestSessionLockRechecksReplacedEntry` | 拿到锁之后锁文件被改名，目录里的新条目仍被占住，被换走的旧条目不再算锁。仅 Linux。 | 存储 | 不需要。这是 Linux `flock` 的实现细节，不是会话契约。所有权契约看上一行。 |

### 1.4 模型接入

| 文件 | 测试 | 保证了什么 | 领域 | TS 等价 |
|---|---|---|---|---|
| `internal/agent/pi/openai_test.go` | `TestOpenAIStreamHistory` | 兼容接口按选定模型、以流式送出历史：未完成的回复有标记，没有回复的回合和当前问题拼在一起，时间未知就如实写；增量按到达顺序交出。请求用的是节点自己的密钥，环境变量里的 Authorization 被忽略。 | 模型接入 | 需要。历史怎么拼要移植；不用环境变量里的密钥见第 3 节。 |
| `internal/agent/pi/openai_test.go` | `TestOpenAIFailuresReopenAndReplay` | 各类失败和成功都落成稳定的回合结果，关掉再打开、再提交同一次请求，不再访问密钥、结果不变。供应商返回的密钥、网址和 HTML 不会进库、也不会进事件。子用例：`unauthorized`、`forbidden`、`limited`、`offline`、`truncated`、`html`、`completed`、`empty stream`。 | 模型接入 | 需要。失败分类要移植；不落原文见第 3 节。 |
| `internal/agent/pi/openai_test.go` | `TestWrappedErrorDetailIsFixed` | 包在固定错误外面的密钥文字，给用户看的说明只剩那句固定错误。 | 模型接入 | 需要。必须有。这是不泄漏。 |
| `internal/agent/pi/timeline_test.go` | `TestTimelineAnthropicHistoryStable` | 隔了几天再发，已经送出的历史字节保持不变；系统说明只写偏移、不写时区名、也不写钟点；缓存断点挪到最新一条时，旧的那条正文不变；换时区只影响新的一条和系统说明；事件都有创建时间。 | 模型接入 | 需要。历史一变，缓存和模型看到的上下文就漂了。 |
| `internal/agent/pi/wire_test.go` | `TestProviderWireHistoryAndToolPairs` | 五家供应商的线上格式里，工具调用和结果成对、顺序对；带密钥的工具输出在请求里被打成 `[REDACTED]`；环境变量塞进来的额外头和密钥头不会发出去。库里的历史原文不被这次发送改掉。子用例：`deepseek`、`openai`、`anthropic`、`google`、`radius`。 | 模型接入 | 需要。必须有。换一家也不能把密钥或工具原文送错顺序。 |
| `cmd/clio-session/main_test.go` | `TestKeyEntryIsLocalToNode` | 密钥不能当命令参数传进去；只从输入读入，且不回显。密钥按节点和模型服务分开存，不进会话库，也不出现在命令输出里。另一个节点、另一个服务拿不到这把钥匙。空的、带空白的、以及占位符不会盖掉已经存好的钥匙。官方 OpenAI 的钥匙绑在官方源站上。 | 模型接入 | 需要。必须有。 |
| `cmd/clio-session/main_test.go` | `TestCLISendsWithSelectedServiceAndModel` | 发送时用的是选中的服务和模型：请求打到该服务的兼容接口，带上该服务的密钥，正文里的模型名是选定的那个。 | 模型接入 | 需要。必须有。密钥不能跟错服务或错模型。 |
| `internal/credentials/store_linux_test.go` | `TestLinuxModelKeysArePrivateAndSeparate` | 同一目录里，不同节点、不同服务的钥匙互不覆盖；轮换时来源和钥匙一起换；文件保持仅本人可读写；文件里原有的无关内容还在；未知节点读不到钥匙。仅 Linux，测的是 `.env` 文件。 | 模型接入 | 需要隔离、轮换、读不到别人的钥匙。文件权限和 `.env` 版式是否照搬，见第 6 节。安全上不能少。 |
| `internal/credentials/store_linux_test.go` | `TestLinuxRejectsUnsafeEnv` | 权限过宽、软链接、管道这几种钥匙文件，既不能读出旧内容，也不能被写成新钥匙。子用例：`0644 file`、`0700 file`、`symlink`、`fifo`。仅 Linux。 | 模型接入 | 需要「不安全的存储拒绝读写」。具体是不是 `.env`，见第 6 节。安全上不能少。 |
| `internal/agent/pi/service_test.go` | `TestCatalogModelSelection` | 目录里的五家服务各自落到对应的接口和模型；目录外的模型名被拒绝；Azure、Bedrock、Vertex 不在目录里；官方服务的地址不能改成别的站点。子用例按服务：`openai`、`anthropic`、`deepseek`、`google`、`radius`。 | 模型接入 | 需要。否则钥匙会发到目录外的地址。 |
| `internal/agent/pi/service_test.go` | `TestCompatibleEndpointPolicy` | 兼容接口的地址会收成规范化的源（主机小写、默认端口补上）。带用户名密码、查询串、片段、空白、换行、非法端口的地址被拒绝，且不会把这些内容回显出来。 | 模型接入 | 需要。必须有。地址里夹带的秘密不能被收下。 |
| `internal/agent/pi/service_test.go` | `TestKeyOriginCheckedBeforeSending` | 没有钥匙时不会改用环境变量里的钥匙。钥匙上的源和真正要连的地址不一致时，请求发不出去。 | 模型接入 | 需要。必须有。 |
| `internal/agent/pi/service_test.go` | `TestRedirectsNeverSendKeyOrTranscript` | 模型接口若返回重定向，无论跳到同一站点还是另一站点，都不跟随，密钥和对话不会被带到下一跳。 | 模型接入 | 需要。必须有。 |
| `internal/agent/pi/service_test.go` | `TestLegacyOpenAIKeyRemainsBoundToOfficialOrigin` | 只存了一串钥匙、没有结构的旧记录，仍然只属于官方 OpenAI，不能被别的服务名读成自己的钥匙。 | 模型接入 | 需要，若还要读已经存下的旧钥匙。见第 6 节。安全上不能把旧钥匙借给别的服务。 |
| `internal/agent/pi/http_policy_test.go` | `TestHTTPDestinationPolicy` | 明文 HTTP 只有少数目的地可以连。放行：带钥匙的本机回环（IPv4、IPv6、映射地址）；走 tailnet 时带钥匙的 CGNAT；不带钥匙的内网（10/8、172.16/12、192.168/16、ULA、IPv6 链路本地）；走 tailnet 时带钥匙的局域网。拒绝：不走 tailnet 的 CGNAT（有钥匙或没有）；IPv4 链路本地；不走 tailnet 却带钥匙的局域网和 IPv6 内网；公网地址（有钥匙或没有）；还没解析的主机名。共 18 个子用例。 | 模型接入 | 需要。必须有。这是密钥能送到哪里。 |
| `internal/agent/pi/http_policy_test.go` | `TestHTTPPolicyAfterDNSResolution` | 主机名要等解析出地址再判定。解析到公网、或解析到局域网但请求带钥匙、或解析到 CGNAT 却没走 tailnet，明文连接都被拒绝。 | 模型接入 | 需要。必须有。不能只看名字、不看解析结果。 |
| `internal/agent/pi/http_policy_test.go` | `TestKeyedHTTPUsesExplicitTailnetDialer` | 带钥匙去连 CGNAT 地址时，普通网络直接拒绝，一次都不拨；只有显式走 tailnet 的拨号才会发出去，并且带上节点钥匙。 | 模型接入 | 需要。必须有。这是仓库里唯一和 tailnet 授权有关的测试。 |
| `internal/agent/pi/http_policy_test.go` | `TestKeylessServiceSendsNoAuthorization` | 标明无需密钥的服务，请求上没有 Authorization，也不会把环境变量里的钥匙补上去。 | 模型接入 | 需要。必须有。 |

### 1.5 工具

| 文件 | 测试 | 保证了什么 | 领域 | TS 等价 |
|---|---|---|---|---|
| `internal/store/stop_test.go` | `TestStopExecutingTool` | 工具还在跑时停止，会取消它，模型不续跑。工具若已经做完，结果照实留下；若没做完，记成结果未知。同批里还没开始的调用标成未执行。子用例：`unfinished`、`completed`。 | 工具 | 需要。停在半截不能假装没跑，也不能丢掉已经做成的结果。 |
| `internal/store/approval_test.go` | `TestToolFailureReportsSafeCause` | 工具失败后回合继续，交给模型和记进事件的是固定说法（空间不足、权限不足），路径、输出和内部上下文不会出现。再提交不会再执行一次。子用例：`allowed`（放行档，磁盘满）、`approved`（先审批再执行，权限不足）。 | 工具 | 需要。必须有。这是不把本机路径泄漏给模型和事件。 |
| `internal/store/approval_test.go` | `TestToolTimeoutContinuesTurn` | 工具满十分钟被取消后，回合继续，模型和回合说明里都是超时，不是工具自己的报错。放行档下同批另一个调用同样按超时交代。子用例：`allow`、`ask`。 | 工具 | 需要。超时不能把整轮卡死，也不能把内部错误原文交出去。 |
| `internal/store/approval_test.go` | `TestToolSuccessAtDeadlineKeepsOutput` | 工具在截止点返回成功时，输出照实交给模型，回合说明是空的，不记成超时。 | 工具 | 需要。和上一条配对：刚好做完的不能被说成超时。 |
| `internal/store/approval_test.go` | `TestUncertainEffectStopsTheTurn` | 工具说不清自己有没有做成时，整轮失败，模型不续跑，该次结果标成不确定，同批其余标成未执行。再提交不会再执行。子用例：`allow`、`ask`。 | 工具 | 需要。必须有。不确定的副作用不能交给模型接着编。 |
| `internal/agent/pi/openai_test.go` | `TestCompatibleToolsNeedCompleteCalls` | 兼容接口只有在工具参数完整、且流正常结束时才暂停成交给审批或执行的一批。参数截断、或流没结束，都当成模型错误，不会当成完整的一批。子用例：`complete tool without text`、`truncated arguments`、`truncated stream`。 | 工具 | 需要。残缺调用不能拿去执行。 |

### 1.6 流式（阅读探针，不是大脑）

这三支和 `main_test.go` 里走完整篇样例的测试，都依赖嵌入的 `testdata/reading-sample.md`。文件关系见第 4 节。

| 文件 | 测试 | 保证了什么 | 领域 | TS 等价 |
|---|---|---|---|---|
| `stream_test.go` | `TestBurstRhythmReplaysFromItsSeed` | 同一种突发节奏、同一个种子，每一帧写出的字数相同；换一个种子就不同。 | 流式 | 不需要。这是阅读界面的演示节奏，不是模型流。 |
| `stream_test.go` | `TestTableHoldsThroughModelRhythms` | 宽表在匀速、突发、停顿三种节奏下都不会盖住前后的段落，列只变宽或不动、不往左跳，已经显示的字不会变少。停顿节奏要真的停大约一秒。子用例：`steady`、`burst`、`pause`。 | 流式 | 不需要。排版验收，不是大脑。 |
| `stream_test.go` | `TestStopAndFinishDoNotJump` | 表还在往外写时停下，或让它正常写完，表和周围文字的位置不跳，已显示的字不变少，表不会消失。子用例：`burst/stop`、`burst/finish`、`pause/stop`、`pause/finish`。 | 流式 | 不需要。同上。 |

### 1.7 配置

| 文件 | 测试 | 保证了什么 | 领域 | TS 等价 |
|---|---|---|---|---|
| `cmd/clio/settings_windows_test.go` | `TestClientSettingsStoresAndDeletesServices` | 可以添一个无需密钥的本地服务，再添一个带密钥的服务。输入密钥时界面上看不到明文；关掉再开，只看见模型名，看不见密钥；确认删除后服务列表为空。子用例：`add`、`reopen and delete`。仅 Windows 编译。 | 配置 | 需要。必须有。密钥不回显、删除要真删。界面控件不必照搬。 |
| `internal/timeline/time_test.go` | `TestLocationFallback` | 合法的时区名能解析；空的或非法的名字退回节点自己的本地时区，而不是一个编出来的时区。 | 配置 | 需要。非法时区不能让模型拿到一个假偏移。 |
| `internal/timeline/time_test.go` | `TestOffsetName` | 偏移秒数印成 `UTC±hh:mm`，含零点、整点、半点和负偏移。 | 配置 | 需要。系统说明里的偏移就是这个格式，见 `TestTimelineAnthropicHistoryStable`。 |
| `cmd/clio/application_test.go` | `TestSidebarLabelsAndDeviceZone` | 侧栏用第一行当标题，并分成今天、昨天、更早；没有时间就写「时间未知」。设备时区优先用环境变量，否则用本机时区名，非法时区得到空字符串。 | 配置 | 需要其中的时区选择，它会随回合送给模型。侧栏文案若界面另做，可以并进时间标签，不必单独成套。见第 6 节。 |

### 1.8 其他

| 文件 | 测试 | 保证了什么 | 领域 | TS 等价 |
|---|---|---|---|---|
| `main_test.go` | `TestSampleIsLongOriginalProse` | 阅读样例有 90 段、大约五千汉字、至少一张八列以上的宽表，以及各一块图卡、图表、文件卡和代码。图卡夹在两段正文之间。 | 其他 | 不需要。这是在锁样例稿本身，不是大脑行为。 |
| `main_test.go` | `TestStreamShowsTheWholeSample` | 样例是逐字出现的，不会一次铺开，也不会把一个字从中间切开，字数只增不减；写完后全文都在，并且长过窗口、可以滚动。 | 其他 | 不需要。阅读探针的界面流式。 |
| `main_test.go` | `TestImageCardExpandsPansZoomsAndReturns` | 图卡夹在两段之间；展开后能捏合缩放、拖动平移；返回后阅读位置和图卡位置不变，还能再打开。 | 其他 | 不需要。阅读界面。 |
| `main_test.go` | `TestChartCardOpensAndReturnsToReply` | 图表能展开，点第五根柱标出对应的一天；返回后阅读位置和选中的那天都还在，图表还能再打开。 | 其他 | 不需要。阅读界面。 |
| `main_test.go` | `TestFileCardShowsItsPathAndCanBeChosen` | 文件卡显示路径，点选之后界面上能看出选中了哪一个。 | 其他 | 不需要。阅读界面。 |
| `main_test.go` | `TestFingerDragScrollsReplyOnPhones` | 在按手机尺寸、并当作触摸屏时，手指按住正文再拖，回复会跟着滚动。 | 其他 | 不需要。阅读界面。 |
| `imports_test.go` | `TestNodeImportBoundaries` | 上游 agent 库只许引擎适配包引用；界面库只许阅读探针和客户端引用；节点本体的依赖里不能带上界面库。 | 其他 | 不需要。这是 Go 模块边界，TypeScript 的包边界要另写。 |
| `internal/timeline/time_test.go` | `TestRelative` | 把一个时刻标成相对说法，并分进今天、昨天、本周、上周、上个月或更早。覆盖刚刚、分钟、当天钟点、未知时间、跨日、同一时刻在上海和 UTC 的不同归类，以及纽约夏令时回拨和春拨。共 15 个子用例。 | 其他 | 不需要。这是界面上的时间标签。写进模型的前缀是 `TestPromptPrefix`，那条要移植。 |
| `probes/orb-perf/orb_test.go` | `TestErrorMorphSettlesIntoAClosedRing` | 从连接形状变成出错形状后，会停成一个没有连线、铺满 24 个扇区的环。 | 其他 | 不需要。粒子球探针，不是大脑。 |
| `probes/orb-perf/orb_test.go` | `TestConnectingKeepsNearbyLinksAndAtMostFourPulses` | 连接形状的连线不重复、不超过 18 条，同时闪烁的不超过 4 条；变成等待形状后连线消失，并且因为一直在转，仍需要下一帧。 | 其他 | 不需要。粒子球探针。 |
| `probes/orb-perf/orb_test.go` | `TestEveryShapeSettlesInOneValuePerDot` | 每种形状结算后都是同样多的点，坐标和透明度都是有限数；该停的形状不再要帧，一直转的还要；只有连接形状留着连线。 | 其他 | 不需要。粒子球探针。 |
| `probes/orb-perf/orb_test.go` | `TestOrbIsDeterministic` | 两个同样形状的球，走同样的帧，每个点都一样。没有额外的随机。 | 其他 | 不需要。粒子球探针。 |
| `probes/orb-perf/orb_test.go` | `TestProjectionPutsTheFrontDotInTheMiddle` | 球正面的点投到画布正中，背面的更小更淡，边缘的点仍在画布内。 | 其他 | 不需要。粒子球探针。 |
| `probes/orb-perf/app_test.go` | `TestOrbFramesPaintTheOrbAlone` | 球在静止页面上转一秒，页面不再重新测量、排布或整形文字，画出来的主要是球自己。子用例：聊天尺寸 30 帧、聊天尺寸 18 帧、240 DIP 30 帧。 | 其他 | 不需要。界面性能验收。 |
| `probes/orb-perf/app_test.go` | `TestOrbFramesAfterAShapeChange` | 从一种形状变到另一种时，点在动，页面仍然不会为此重新排布。 | 其他 | 不需要。界面性能验收。 |
| `probes/orb-perf/app_test.go` | `TestControlPerFrameTextLaysThePageOut` | 若每一帧都改一段文字，测量、排布和整形计数都会上去。用来证明上一类测试里的零不是计数器坏了。 | 其他 | 不需要。只为粒子球那套计数器服务。 |
| `probes/orb-perf/app_test.go` | `TestOrbDrawsItsDots` | 每种形状都在自己的盒子里画出墨点，盒子外没有墨。 | 其他 | 不需要。粒子球绘制。 |
| `probes/sqlite-driver/main_test.go` | `TestSQLite` | 所选的 SQLite 驱动能建库、做一次磁盘往返，并且 FTS5 的 MATCH 能用。没有驱动时跳过。 | 其他 | 不需要。这是选型探针。产品库的行为在 `internal/store` 那些测试里。 |

---

## 2. 基准（不计入测试总数）

`probes/orb-perf/orb_bench_test.go` 里 4 个基准，都是粒子球一帧要花多少时间，没有行为断言。TypeScript 大脑不需要等价物。

| 文件 | 基准 | 量的是什么 | TS 等价 |
|---|---|---|---|
| `probes/orb-perf/orb_bench_test.go` | `BenchmarkAdvance` | 每种形状推进一帧。子基准是 10 种形状：`waiting`、`thinking`、`searching`、`working`、`writing`、`connecting`、`approval`、`complete`、`stopped`、`error`。 | 不需要 |
| `probes/orb-perf/orb_bench_test.go` | `BenchmarkProject` | 把一帧里的点投到画布上。 | 不需要 |
| `probes/orb-perf/orb_bench_test.go` | `BenchmarkFrame` | 推进再投影，一整帧算术。 | 不需要 |
| `probes/orb-perf/orb_bench_test.go` | `BenchmarkPageFrame` | 在内存里画一帧带球的页面，不含窗口和 GPU。 | 不需要 |

---

## 3. 安全相关：TS 必须有等价测试

下面这些都在第 1 节里，这里按「审批 / 污点 / 密钥 / 网络授权」再列，避免搬代码时漏掉。判定栏与第 1 节一致。没有单独的配对登录测试。

### 3.1 审批

| 测试 | 必须守住的行为 | 子用例 |
|---|---|---|
| `TestClientApprovalAfterReopen` | 重开之后仍能批准或拒绝，拒绝不执行 | `批准`、`拒绝` |
| `TestStopWaitingApproval` | 等待中停止则不执行；迟到的答复无效 | 批准、拒绝两种迟到答复 |
| `TestLegacyApprovalEventRetainsItsRestartCount` | 旧答复事件不抹掉崩溃次数 | 无 |
| `TestApprovalDecisionAndReplay` | 未答复不执行；批准只跑被问的那次；拒绝一次不跑；重放不重复执行 | `approved`、`denied` |
| `TestApprovalRevalidatesAtExecutionNode` | 批准时目标和档位变了就作废；节点上限为不许则直接拒绝 | `target`、`parameters`、`specialty loosened`、`node ceiling tightened`、`node ceiling denied` |
| `TestConcurrentApprovalsUseFirstAnswer` | 并发答复以先执行的那次为准，工具只跑一次 | 无 |
| `TestApprovalEventFailureRollsBackApproval` | 审批写盘失败则没有审批行、工具不跑 | 无 |
> 注：已被 ADR-0021 取代

| `TestKilledApprovalNode` | 各时点被杀后的恢复；次数到上限停止续跑；停过的不再执行 | `waiting`、`answered`、`answer-limit`、`executing`、`stopped-answered`、`stopped-executing` |
| `TestPiContinuesFromDurableToolResults` | 重启后续跑用的是已落盘的工具结果，不把副作用做第二遍 | 无 |
| `TestTurnModelCallLimit` 的 `approval survives restart` | 停在审批时关掉再打开，批准后续跑，步数仍然算在这一轮的上限里 | 该函数另有两个非审批子用例，整函数都要移植 |

`TestApprovalSurvivesProcessKill` 是探针，不单独移植。产品侧必须有的是上表里的 `TestKilledApprovalNode` 和 `TestPiContinuesFromDurableToolResults`。

### 3.2 污点（不把秘密和本机细节写出去）

| 测试 | 必须守住的行为 | 子用例 |
|---|---|---|
| `TestToolFailureReportsSafeCause` | 模型和事件里只有固定说法，没有路径、输出和内部上下文 | `allowed`、`approved` |
| `TestUncertainEffectStopsTheTurn` | 说不清是否做成则整轮停止，模型不续跑，内部上下文不出现在说明里 | `allow`、`ask` |
| `TestFailedRunReplaysPartialResult` | 模型失败的原文（含 Bearer 和网址）不进事件 | 无 |
| `TestOpenAIFailuresReopenAndReplay` | 供应商正文里的密钥、网址、HTML 不进库、不进事件 | 8 个，见总表 |
| `TestWrappedErrorDetailIsFixed` | 裹在固定错误外的密钥文字不会成为给用户的说明 | 无 |
| `TestProviderWireHistoryAndToolPairs` | 工具输出里的钥匙在请求体里打成 `[REDACTED]`；环境变量里的密钥头和额外头不发出去 | `deepseek`、`openai`、`anthropic`、`google`、`radius` |

### 3.3 密钥

| 测试 | 必须守住的行为 | 子用例 |
|---|---|---|
| `TestKeyEntryIsLocalToNode` | 密钥不进参数、不回显、不进会话文件；按节点和服务分开；坏输入不覆盖旧钥匙 | 空串、换行、空格、`[REDACTED]`、`****` |
| `TestClientSettingsStoresAndDeletesServices` | 输入和再次打开时都看不见密钥明文 | `add`、`reopen and delete` |
| `TestLinuxModelKeysArePrivateAndSeparate` | 节点与服务之间钥匙不串；未知节点读不到 | 仅 Linux 的 `.env` 实现，见第 6 节 |
| `TestLinuxRejectsUnsafeEnv` | 不安全的钥匙文件不能读、不能写 | `0644 file`、`0700 file`、`symlink`、`fifo` |
| `TestCompatibleEndpointPolicy` | 地址里的用户名、查询串、片段被拒绝且不回显 | 见总表那串非法地址 |
| `TestKeyOriginCheckedBeforeSending` | 没有钥匙不用环境变量；源不匹配则一个字节都不发 | 无 |
| `TestRedirectsNeverSendKeyOrTranscript` | 不跟随重定向，密钥和对话不到下一跳 | 同源、跨源 |
| `TestLegacyOpenAIKeyRemainsBoundToOfficialOrigin` | 旧的一串钥匙不能被别的服务名读走 | 无。是否还要读旧格式见第 6 节 |
| `TestKeylessServiceSendsNoAuthorization` | 无需密钥的服务不带 Authorization，也不捡环境变量 | 无 |
| `TestCLISendsWithSelectedServiceAndModel` | 钥匙只送到选中的那个服务，模型名是选中的那个 | 无 |
| `TestOpenAIStreamHistory` | 请求头用节点钥匙，不用环境变量里的 Authorization | 历史拼接本身不是安全项，但这条断言必须留下 |
| `TestHTTPDestinationPolicy` | 明文连接按地址类别放行或拒绝，带钥匙时更严 | 18 个，见总表 |
| `TestHTTPPolicyAfterDNSResolution` | 解析之后再判定，不能被名字骗过 | 公网、带钥匙的局域网、不走 tailnet 的 CGNAT |
| `TestKeyedHTTPUsesExplicitTailnetDialer` | 带钥匙访问 CGNAT 必须走显式 tailnet，普通网络一次都不拨 | 无 |

### 3.4 配对授权

仓库里没有节点配对、邀请、Headscale 登录或授权名单的测试。和「连到哪、带不带钥匙」有关、因而必须移植的，就是 3.3 最后三行，尤其是 `TestKeyedHTTPUsesExplicitTailnetDialer`。档位和节点上限的授权在 `TestApprovalRevalidatesAtExecutionNode`，不在配对流程里。

---

## 4. 依赖 `testdata/` 的测试

全仓库只有一个样例文件：`testdata/reading-sample.md`。`main.go` 用 `//go:embed testdata/reading-sample.md` 嵌进变量 `sample`。测试不按路径去读它。没有别的 `testdata/` 目录，也没有录制好的 HTTP 报文文件。模型测试里的 SSE 报文写在 Go 源码里，要复用就从那些测试抄字符串，不是从 `testdata/` 拿。

TypeScript 若做阅读探针，可以直接复用这份稿。大脑的测试用不到它。

| 样例 | 测试 | 用它保证什么 |
|---|---|---|
| `testdata/reading-sample.md` | `TestSampleIsLongOriginalProse` | 稿的篇幅、宽表和四种块都在 |
| 同上 | `TestStreamShowsTheWholeSample` | 整篇能流完、能滚动 |
| 同上 | `TestImageCardExpandsPansZoomsAndReturns` | 稿里的图卡能展开再回去 |
| 同上 | `TestChartCardOpensAndReturnsToReply` | 稿里的图表能点选再回去 |
| 同上 | `TestFileCardShowsItsPathAndCanBeChosen` | 稿里的文件卡显示路径并可点选 |
| 同上 | `TestFingerDragScrollsReplyOnPhones` | 这篇长稿在手机上能用手指滚动 |
| 同上 | `TestBurstRhythmReplaysFromItsSeed` | 同一篇稿，节奏由种子决定 |
| 同上 | `TestTableHoldsThroughModelRhythms` | 稿里的宽表在三种节奏下不跳动 |
| 同上 | `TestStopAndFinishDoNotJump` | 这篇稿写到表时停下或写完，版面不跳 |

这 9 条在总表里都是「不需要」。

---

## 5. 统计

| 项 | 数量 |
|---|---|
| `*_test.go` 文件 | 26 |
| `Test*` 函数 | 84 |
| 需要移植 | 61 |
| 不需要移植 | 23 |
| `Benchmark*`（另计，都不需要） | 4 |
| 安全相关且需要移植的函数 | 30 |
| 安全探针（行为由产品测试承担，不单独移植） | 1（`TestApprovalSurvivesProcessKill`） |
| 依赖 `testdata/reading-sample.md` | 9 |

需要移植的 61，按领域：

| 领域 | 测试函数 | 其中需要移植 |
|---|---|---|
| 会话 | 11 | 11 |
| 审批 | 10 | 9 |
| 存储 | 14 | 13 |
| 模型接入 | 18 | 18 |
| 工具 | 6 | 6 |
| 流式 | 4 | 0 |
| 配置 | 4 | 4 |
| 其他 | 17 | 0 |
| 合计 | 84 | 61 |

不需要的 23 条：阅读探针 9 条（`main_test.go` 6 条加 `stream_test.go` 3 条）、粒子球 9 条、`TestNodeImportBoundaries`、`TestRelative`、`TestSQLite`、`TestSessionLockRechecksReplacedEntry`、`TestApprovalSurvivesProcessKill`。

安全相关的 30 条是这 61 条的子集，不是额外加出来的：审批 9 条，加上 `TestTurnModelCallLimit`（因为含审批重启），污点 6 条，密钥 14 条。

---

## 6. 拿不准的几行

这些行的「需要 / 不需要」取决于 TypeScript 还要不要读现有 Go 数据、还用不用同一种钥匙文件。行为上的安全保证仍然必须有，变的是要不要复现某一种旧格式。

1. **`TestVersionTwoApprovalMigration`、`TestVersionThreeMigrationRollsBack`、`TestVersionFourTimelineMigration`、`TestVersionFiveBackfillsPausedModelCalls`。** 我标了需要，前提是 TS 要打开已经在用的节点库。若从空库重来，这四条的具体版本步骤可以不搬，但「迁移失败不能留下半张表」仍要有，那一部分已由 `TestMigrationFailureLeavesOriginalDatabase` 和 `TestVersionThreeMigrationRollsBack` 表达。第 5 版那条还会影响步数上限：旧的暂停回合若没有补上调用次数，100 步限制会算错。

2. **`TestMigrationFailureLeavesOriginalDatabase`、`TestExistingNodeMigratesToWAL`。** 需要的是「打不开就别改文件」和「节点编号、历史在再次打开后不变」。WAL、`user_version`、冲突表名是 SQLite 的说法。换了存储引擎，等价测试要改写成那个引擎的失败方式。

3. **`TestLegacyApprovalEventRetainsItsRestartCount`。** 只在还回放旧的审批事件 JSON 时必须有。新库若从不写出那种不带崩溃次数的事件，这条可以不搬。漏了它的后果是：旧事件把重启次数盖成 0，崩溃上限失效。

4. **`TestLegacyOpenAIKeyRemainsBoundToOfficialOrigin`。** 只在还要读「文件里只有一串钥匙」的旧记录时必须有。新的钥匙格式若总是带服务名和源，这条的具体样例可以不搬，但「一把钥匙不能被另一个服务名读走」不能丢。

5. **`TestLinuxModelKeysArePrivateAndSeparate`、`TestLinuxRejectsUnsafeEnv`。** 隔离、轮换、拒绝不安全存储，这些必须有等价测试。`0600`、软链接、管道、`.env` 里保留无关行，是 Linux 文件实现。TS 若改用系统钥匙串，要改写成钥匙串的威胁（读到别的服务、写进一个链接、权限过宽），不要照搬文件用例。这两条现在也只在 Linux 上编译，Windows 和 macOS 的钥匙存储没有对应测试。

6. **`TestSessionOwnershipSurvivesPathChanges`。** 「同时只有一个执行者」必须有。`hard-link` 在各平台都跑。`rename-lock` 和 `unlink-lock` 只在 Linux 上证明文件锁被换掉后仍认原主。TS 若不用这套锁文件，后两个子用例不需要照搬。`TestSessionLockRechecksReplacedEntry` 我标了不需要，它几乎只是 `flock` 的回归。

7. **`TestSidebarLabelsAndDeviceZone` 和 `TestRelative`。** 时区怎么选（环境变量、本机、非法则空）会进模型请求，我把整条侧栏测试标成需要。侧栏的「5 分钟前 / 昨天 / 时间未知」和 `TestRelative` 的 15 种标签是界面文案，我把 `TestRelative` 标成不需要。若客户端和大脑一起搬，这两条应该合成一套时间标签测试，而不是只留时区解析。

8. **阅读探针 9 条和粒子球 9 条。** 在「只搬大脑」的前提下标成不需要。若 TS 重写也包括这篇阅读稿和粒子球，这 18 条都要改成需要，样例文件可以原样复用。

9. **`TestOpenAIStreamHistory`、`TestCLISendsWithSelectedServiceAndModel`。** 主保证是历史拼接和选中的模型，我仍把它们算进第 3 节，因为各自断言了钥匙送到哪、不用环境变量。若安全清单只收「专门测泄漏」的函数，这两条可以从 30 里拿出去，但总表里仍是需要移植。拿出去之后，安全且需要移植的是 28 条。
