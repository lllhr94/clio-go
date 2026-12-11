# 墨点球性能探针（Windows 半段）

issue #16 的第 0 步：确认 MyGo 能高效地画出墨点球（ADR-0010），并且画它的时候只重画它自己，不让整个会话重新排版。本探针只测性能，不做六种形状的正式设计。

- 粒子计算是从老版 0.38 的 `ChatWorkOrbMotion` 直接移植的 Go 代码，120 个墨点、10 种形状、形状之间平滑变形。
- 会话页是一个模拟页：几段静态中文正文，墨点球在正文末尾的落笔处，按 30 帧/秒转动。
- Windows 半段已测（本文数据）；iPhone 半段未测，步骤见文末。

## 文件

| 文件 | 内容 |
| --- | --- |
| `orb.go` | `ChatWorkOrbMotion.swift` 的移植：粒子种子、10 种形状的目标位置、缓动、连线与扫描线 |
| `orb_test.go` | `ChatWorkOrbMotionTests.swift` 前两个用例的移植，另加每个形状都收敛、结果确定、投影三条 |
| `orb_bench_test.go` | 粒子计算的基准测试，以及整页一帧的基准测试 |
| `app.go` | 模拟会话页与绘制（`ChatWorkOrbSurface.draw` 的移植） |
| `app_test.go` | 用 MyGo 的 `ui.Stats` 量「只重画自己、不重新排版」，附一个会重排版的对照；另用像素检查每种形状都在自己的框里画出墨 |
| `summary.go` | 窗口关闭时打印这次运行的帧间隔：p50/p95/最差、迟到帧数 |
| `main.go` | 命令行参数与窗口 |
| `cmd/frametimes` | 解析 `MYGO_FRAME_STATS` 的日志，汇总每帧耗时、排版计数与重画区域 |

## 移植说明

**照搬的**：种子（`row`、`latitude`、`longitude`、`y`、`jitter`、`phase`、`grain`）、`hash`、10 种形状的目标位置与各参数、旋转（tilt/yaw）、`advance` 的 `1 - exp(-dt * 7.4)` 缓动、扫描线、连线的刷新与脉冲规则、`Projection` 的透视（`0.417 / (1 - 0.17z)`）、终端形状（对勾、暂停、感叹号）的落点。绘制侧照搬了点的大小、透明度、光晕、叠放次序、连线贝塞尔、脉冲点。

**有意不同的**：

- 颜色。老版用 `Ink.orbDust` 到 `Ink.accent` 的 17 级色板，本探针按 ADR-0010「墨点球一律用墨色」，用主题 `Text` 到 `Background` 混合出的 17 级灰。形状、透明度、光晕的公式不变，只换色。
- 帧率与省电。老版看 `RuntimeBudgetGovernor` 分档（30/18/0 帧），本探针用 `-fps` 参数；`Painter.ReduceMotion()` 为真时只显示静止形状，等价于老版「减弱动态效果」。
- 落墨与状态机。老版视图里的 `pendingTerminalReveal` 状态机没有移植；探针直接以某个终端形状启动时会补一次「登场」（`replayReveal`），然后停住。
- `settle()`。老版在连线形状下第一次 `settle` 会先刷新连线再填粒子，移植版先把 120 个点放到位再连线，否则读空数组。行为只在「以连线形状直接构造」时不同。

## 怎么跑

在 `probes/orb-perf` 目录下。要求 Go 1.27.5、MyGo v1.0.0-beta.9（见 `go.mod`）。

### 窗口、帧间隔

```powershell
go run . -mode thinking -size 22 -fps 30
```

参数：`-mode`（`waiting|thinking|searching|working|writing|connecting|approval|complete|stopped|error`）、`-size`（墨点球边长，DIP，默认 22，约一个正文字）、`-fps`（30 正常、18 省电、0 静止）、`-seconds`（到点自己关窗，便于复现测量）。窗口关闭后打印一行：

```
orb thinking, 22 DIPs across, asked 30 frames a second: 809 frames, 40.5 a second; after the first second, 767 frames, 40.5 a second, 24.7 ms between (p50 24.6, p95 25.0, worst 25.7); 0 over the 33.3 ms asked, 0 over 66.7 ms; the longest frame of the run was a startup one, 34.8 ms
```

### 每帧都做了多少事（MyGo 自带）

```powershell
$env:MYGO_FRAME_STATS = 'all'      # 每帧一行到 stderr：各段耗时、测/排/塑/绘/复用/移动的节点数、重画区域
go run . -seconds 20 2> frames.log
go run ./cmd/frametimes frames.log
```

对照组：`$env:MYGO_PARTIAL='0'` 让每帧整帧重画（比较部分重绘省了什么）；`$env:MYGO_UNCAPPED='1'` 不等刷新，日志每秒打一行「N frames a second, uncapped」。

### 基准测试

```powershell
go test -run XXX -bench . -benchtime 2s -count 3 -benchmem
go test -v ./...                 # 含 ui.Stats 的排版计数
```

### 四项检查

```powershell
gofmt -l .                # 无输出才算通过
go vet ./...
go test ./...
cd ../.. ; go tool mygo vet ./probes/orb-perf   # mygo 的检查在仓库根目录跑，参数是这个探针目录
```

## 测量方法

三路互相独立的证据，都不靠人眼看帧率：

1. **粒子计算**：`go test -bench`，只跑数学（`advance` = 120 个目标位置 + 120 次缓动；`project` = 120 次投影）。这是每帧算术成本的直接测量。
2. **真实窗口**：`MYGO_FRAME_STATS=all` 是 MyGo 自己的逐帧统计，一行里给出 animation/layout/paint/present 各段耗时，和 `measured / arranged / shaped / painted / reused / moved` 六个计数（`ui.Stats` 的字段），还有这一帧实际重画了哪一块像素。`cmd/frametimes` 只做汇总。这同时回答两件事：帧时间够不够，以及这一帧有没有排版。
3. **排版计数（可重复，不依赖机器）**：`app_test.go` 用 `ui.Tester` 在内存里画同一页，取 `ui.Stats()` 的两次差值。为了证明这套计数不是摆设，另有一个对照用例：每帧写一个信号的文字（老式「每帧改文字」做法）必须让 measured/arranged/shaped 全部大于 0。

「只重画它自己」的判据是三条一起看：

- `measured = arranged = shaped = 0`：没有重新测量、重新排版、重新塑字；
- 每帧 `painted` 只有 5 个节点：墨点球自己的 Box，加上 op 区间要跟着它的 4 个祖先（root、两层 Column、状态 Row）；兄弟节点是 `reused`（每帧 8 个），整页一次全画是 33 个节点；
- 窗口日志里这一帧的重画区域就是墨点球的包围盒（22 DIP 时 23×23 像素）。

## Windows 实测数据

环境：Windows 11 26200、AMD Ryzen 7 9800X3D、NVIDIA RTX 4090（Direct3D 11 渲染）、显示器 144 Hz、Go 1.27.5、MyGo v1.0.0-beta.9、窗口 820×720。取同一台机器、同一轮测量，基准数据是 `-count 3` 的中位数。

### 1. 粒子计算（每帧算术成本）

| 形状 | ns/op | 说明 |
| --- | ---: | --- |
| 等回复 `waiting` | 4,620 | |
| 正在想 `thinking` | 5,700 | |
| 查东西 `searching` | 9,460 | 多了扫描线的三角函数 |
| 动手 `working` | 7,250 | |
| 联络 `connecting` | 6,170 | 156 B/op：每 0.13 秒刷新连线时建一次 map |
| 等你批准 `approval` | 2,710 | |
| 完成 / 停止 / 出错 | 3,170 / 8,780 / 3,190 | 终端形状，`replayReveal` 后逐帧收敛 |
| 120 点投影 | 4,240 | |
| **一帧（advance + project）** | **约 10,000** | 9.96 µs，占 30 帧一秒里 33.3 ms 的 **0.03%** |
| 整页一帧（内存里排版+绘制，无 GPU） | 12,300 | `ui.Recorder`，只搭场景，含 5 次分配 / 173 B |

粒子计算每帧分配 0 次（连线形状平均 156 B/op 来自连线刷新时的 map）。

### 2. 窗口帧间隔（每轮 20 秒，`-seconds 20`，首秒是启动，单列）

| 运行 | 帧数 | 帧/秒 | p50 | p95 | 最差 | 超过 33.3 ms 的帧 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| thinking，22 DIP，请求 30 | 809 | 40.5 | 24.6 ms | 25.0 ms | 25.7 ms | **0** |
| thinking，240 DIP，请求 30 | 810 | 40.5 | 24.6 ms | 25.0 ms | 25.5 ms | **0** |
| connecting，22 DIP，请求 30 | 811 | 40.6 | 24.7 ms | 25.1 ms | 25.6 ms | **0** |
| thinking，22 DIP，请求 18（10 秒） | 191 | 19.2 | 52.4 ms | 52.8 ms | 53.2 ms | **0**（相对 55.6 ms） |
| thinking，不等刷新（`MYGO_UNCAPPED=1`，10 秒） | 138,792 | 13,879 | — | — | 每帧 0.07 ms | — |

- 请求 30 帧/秒，实际画了 **40.5 帧/秒**：144 Hz 屏上 MyGo 把 30 帧折算成「每 4 个刷新一帧」，但定时器提前半个刷新（3.5 个刷新 ≈ 24.5 ms），所以画得比请求的更快，不会更慢。ADR-0010 的 30 帧在这套 pacing 下是下界。
- 每轮 20 秒里超过 33.3 ms 的帧是 0；唯一超过的是启动那一帧（34.8 / 40.1 ms），已在打印里单独标出。
- 240 DIP 的大球（像素面积是 22 DIP 的 100 倍）帧间隔与 22 DIP 完全一样，说明瓶颈不在墨点球的像素量。

### 3. 每帧的工作量与重画范围（`MYGO_FRAME_STATS` + `cmd/frametimes`）

| 运行 | 整帧 avg / p95 / 最差 | paint p95 | present p95 | 每帧节点：measured·arranged·shaped·painted·reused | 重画区域（中位数） | 重新排版的帧 |
| --- | --- | ---: | ---: | --- | --- | ---: |
| thinking，22 DIP | 0.10 / 0.50 / 6.10 ms | 0.00 | 0.50 | 0.07 · 0.01 · 0.02 · **5.07** · 7.98 | **23×23 px** | 1 / 810（首帧） |
| thinking，240 DIP | 0.10 / 0.50 / 4.70 ms | 0.00 | 0.50 | 0.07 · 0.01 · 0.02 · 5.07 · 7.98 | **202×206 px** | 1 / 811（首帧） |
| connecting，22 DIP | 0.14 / 0.60 / 5.60 ms | 0.00 | 0.50 | 0.07 · 0.01 · 0.02 · 5.15 · 7.98 | 636×211 px（见下） | 1 / 810（首帧） |
| thinking，22 DIP，请求 18 | 0.13 / 0.50 / 5.80 ms | 0.00 | 0.50 | 0.28 · 0.03 · 0.09 · 5.29 · 7.92 | 22×23 px | 1 / 192（首帧） |
| thinking，整帧重画（`MYGO_PARTIAL=0`） | 0.09 / 0.50 / 4.60 ms | 0.00 | 0.50 | 0.13 · 0.01 · 0.04 · 5.21 · 7.94 | 无（整帧） | 1 / 407（首帧） |

几点说明：

- MyGo 的逐帧耗时精确到 0.1 ms，墨点球的 paint 低于 0.05 ms，所以表里显示 0.00。更细的算术成本看第 1 节和不等刷新的 0.07 ms/帧。
- 每帧那 5 个 painted 节点是墨点球的 Box 加 4 个祖先（op 区间），兄弟节点全部 reused；整页一次全画是 33 个节点。窗口日志给出同一结论：部分重画 804/810 帧，中位区域 23×23 像素。
- 首帧以后没有任何一帧重新测量、重新排版或重新塑字。

### 4. 排版计数（`ui.Tester`，可重复）

`go test -v ./...` 的输出（Windows，820×720，60 刷新的测试时钟）：

| 场景 | 帧 | measured | arranged | shaped | painted | reused | bindings |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 墨点球转 1 秒，22 DIP，30 帧/秒 | 30 | **0** | **0** | **0** | 150 | 240 | 0 |
| 同上，18 帧/秒 | 18 | **0** | **0** | **0** | 90 | 144 | 0 |
| 同上，240 DIP | 30 | **0** | **0** | **0** | 150 | 240 | 0 |
| 形状变形 0.5 秒（waiting → connecting） | 16 | **0** | **0** | **0** | 80 | 128 | 0 |
| 整页重排一次（`Resize`，基线） | 1 | 0 | 2 | 0 | 33 | 0 | — |
| 对照：每帧写一个信号的文字 | 32 | 64 | 64 | 32 | 96 | 128 | — |

前三行每帧 5 个 painted、8 个 reused，与真实窗口一致；对照用例里同样的计数立刻升到每帧 2 次测量、2 次排版、1 次塑字——说明这套计数能看见重新排版，前几行的 0 不是测量不到。

## 结论

1. **能高效地画出 120 个点。** 一帧的粒子算术约 10 µs，整页一帧的排版加绘制（只搭场景，不含光栅化与 GPU）约 12 µs；真实窗口里整帧 p95 0.5 ms、重画 23×23 像素，不等刷新能跑到 1.4 万帧/秒。按 30 帧/秒算，画这颗球用掉的不到这台机器绘制能力的 0.3%。
2. **画墨点球不会拖累整个会话。** 墨点球转动的每一帧：measured/arranged/shaped 都是 0，每帧只画墨点球本身（兄弟节点复用），重画区域就是墨点球自己的包围盒。三次 20 秒加一次 10 秒的 2400 多帧里，除首帧外没有一帧重新排版，也没有一帧迟到。
3. **30 帧稳定。** 22 DIP 和 240 DIP 的大球都一样：p95 25 ms、0 帧超过 33.3 ms。省电档请求 18 帧实测 19.2 帧/秒，同样 0 帧迟到。
4. **两个 MyGo 行为要记下来：**
   - **30 帧实际画成 40.5 帧/秒。** `Painter.AnimationFrameRate(30)` 在 144 Hz 上取「4 个刷新一帧」，但定时器提前半个刷新（3.5 个刷新 = 24.5 ms），于是画得比请求的密。ADR 的 30 帧当下界没问题；要严格 30 帧/秒，得等 MyGo 的 pacing 精确到整数刷新，或由 Clio 自己按 `p.Now()` 控帧。转速本身按真实时间推进，不受影响。
   - **连线（路径描边）会连带重画正文。** `connecting` 形状每帧画 18 条贝塞尔描边，描边用的是和文字共用的遮罩图集；图集一换，MyGo 认为共享那些格子的文字字形也变了，于是把段落区域（636×211 像素）一起重画。这仍然只是重画像素，没有重新排版（实测三计数为 0），present p95 仍是 0.5 ms。若以后会话很长、连接形状又常驻，值得按 ADR-0007 的顺序向 MyGo 提：路径遮罩与文字字形分图集，或缓存描边遮罩。
5. **不需要更复杂的画法。** 120 个点用 `Painter.Fill` 逐个画已经远低于预算；`ui/shader` 的 `DrawInstances`（一次调用画很多四边形）留作 iPhone 上如果不达标时的升级路径。

### 查过的现成方案

这次直接读了 MyGo v1.0.0-beta.9 的源码与示例，按「能不能直接拿来用」排了一遍：

- `plugins/loading`：29 个加载指示器，每个都是「一个 `ui.Box().Draw` + `Painter.AnimationFrame`」，画的时候只重画自己。墨点球照这个做法，换成 `Painter.AnimationFrameRate(fps)` 以按 ADR 的帧率跑。
- `examples/confetti`：120 片到 1500 片粒子，一个 `Draw` 每帧画全部、`ui.OnFrame` 推进物理，同样不建节点、不排版。做法可抄，但墨点球的粒子位置是纯数学，不需要每帧跑绑定，因此本探针把推进放在 `Draw` 里。
- `examples/chat-glow` + `ui/shader`：助手头像的「球」是片元着色器画的（`shader.Options`），另有 `DrawInstances` 一次画很多四边形。这是「更省的一次 draw call」路线，但要写 Kage 着色器、且毛刺感与老版粒子球的手感不同，本阶段不用。
- `plugins/glass`、`ui.Bar`、`markdown.Stream`：与墨点球无关，未用。

## iPhone 待测步骤

Windows 半段证明的是「MyGo 的绘制与排版模型够用」；iPhone 半段要证明的是同一份数学 + 同一套绘制在真机上也能 30 帧，而且 iPhone 上文字排版（Core Text）与 Windows（DirectWrite）不影响「只重画自己」这个结论。

1. **构建。** 复用 `probes/mygo-ios-linux` 的 Linux 构建链和 `probes/ios-deps` 的探针打包方式（`build-variants.sh` 里挑一个变体，把 `probes/orb-perf` 当成 app 模块编进去），或者在有 Xcode 的 Mac 上 `mygo build`。目标：iPhone 17 Pro 一档的真机 + 模拟器各一份。
2. **跑起来。** 探针的窗口就是整个页面，墨点球在正文末尾；`-seconds 20` 会在 20 秒后自己关窗并打印那一行帧间隔。iOS 上没有关闭按钮也能靠这个参数结束。
3. **帧间隔。** 两种取法，二选一或都做：
   - 在 Xcode 的 scheme 里加环境变量 `MYGO_FRAME_STATS=all`、`MYGO_UNCAPPED`（需要时），Console 里能看到 MyGo 的逐帧日志；`-seconds` 到点后看应用打印的那行汇总。真机上用 `idevicesyslog` 或 Console.app 抓。
   - 若真机拿不到环境变量，把 `summary()` 的打印改成写文件（App 沙盒 `Documents/orb-perf-summary.txt`），用 Xcode 的 Devices 窗口导出。
4. **对照项（与 Windows 数据同表）：**
   - `thinking`、`connecting` 两个形状各 20 秒：帧/秒、p50/p95/最差间隔、超过 33.3 ms 的帧数；
   - `-fps 18` 一轮；
   - `MYGO_FRAME_STATS=all` 下的 measured/arranged/shaped 是否为 0、重画区域是否为墨点球包围盒（Metal 一侧同样有部分重画，日志里的 `redrew W×H at x,y` 应同样只在墨点球附近）；
   - 系统开「减弱动态效果」时是否静止（`Painter.ReduceMotion()`）。
5. **判据。** 与 Windows 相同：真机 20 秒内 0 帧超过 33.3 ms、p95 小于 33.3 ms；墨点球转动的帧 measured/arranged/shaped 全为 0；重画区域等于墨点球包围盒。`connecting` 若在 iOS 上也出现正文被连带重画，记录区域大小，作为同一个上游问题的第二份证据。
6. **在 Mac 上先跑一遍单元测试**（`go test ./...`，与平台无关，排版计数在 `ui.Tester` 里出），确认移植代码在 darwin 上结果一致；真机只补「窗口、Metal、真实刷新率」这一段。

## 致谢

粒子球的位置、形状与节奏移植自主人自己写的老版 0.38（`ChatWorkOrbMotion`、`ChatWorkOrbView`）。MyGo 的 `plugins/loading`（MIT）与 `examples/confetti` 示范了「一个 Box + Draw 每帧重画」的做法。
