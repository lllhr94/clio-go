# 阅读滑块震动（Core Haptics / UIKit）与玻璃透镜（`plugins/glass` / `ui/shader`）调研

> 调研基准：`github.com/egoist/mygo@v1.0.0-beta.9`、`github.com/ebitengine/purego@v0.11.1`、`clio-go` `origin/main`（`299d5e0`，`DESIGN.md` 第 3.4 节、`docs/adr/0007-mygo-follow-latest.md`、`probes/mygo-ios-linux/`）。

## 一句话结论 + 推荐做法

**震动不能靠 MyGo 原生模块（`//mygo:native` 在 WSL2 无 Xcode 下编不过），但可以直接在 Go 里用 `purego` + `purego/objc`（零改 MyGo、`dlopen` 加载 `CoreHaptics`）或退用 UIKit `UIImpactFeedbackGenerator` 直调走通；玻璃透镜方面，`plugins/glass` 已原生支持 iOS（Metal）与 Windows（HLSL）的真折射且能直接套在随手移动的圆钮上，如需同时控制中心放大倍率与无模糊过渡，可直接用 MyGo 公开的 `ui/shader`（`backdropSample`）写约 40 行自定义凸透镜着色器。**

**推荐做法**：
1. **震动分两步落地**：
   - **第一版**：先用 `mygo.Haptics`（`Selection` / `Medium` / `Heavy`）跑通三档节奏与磁吸；注意它在 iOS 上每次新建 generator 且不调 `prepare()`，第一下可能略慢半拍。
   - **精调版**：**在 `//go:build ios` 下用 `purego.Dlopen` + `purego/objc` 直接调 `CoreHaptics`（`CHHapticEngine`）**——无需改 MyGo、无需 `xcodebuild`、WSL2 现成编译链直接过、`purego` 已在 `go.mod` 中，且 Core Haptics 线程安全，可从 Go 触摸处理线程直接触发而免去回切 UIKit 主线程的 `DispatchQueue.main.async`。（如觉得手写 `CHHapticEngine` 的 ObjC 内存/Block 管理较繁琐，备选同原理的薄 `cgo` `.m` + `dlopen("CoreHaptics")`。）
   - **系统开关兜底**：Apple 未公开读取「系统触感反馈」开关的 API，社区/实操普遍反映 `CHHapticEngine` 可能不受该开关控制（具体在当前真机系统上的行为**未确认**，需真机实测）。若实测会忽略该开关，推荐：① 在 Clio 设置里提供独立的触感开关，或 ② 对强遵循系统开关有硬要求时，改用 `purego/objc` 直调并缓存 UIKit 的 `UIImpactFeedbackGenerator`（`.rigid` / `.medium` / `.soft` + `prepare()` + `impactOccurred(intensity:)`，自动遵循系统开关，但无法独立调 `sharpness`）。
   - **同步修订 `DESIGN.md` 第 3.4 节**：原稿写的「精调版用 MyGo 的原生模块（Swift）接 Core Haptics」在 WSL2 无 Xcode 链路下不通，应改为 Go 直调 `CoreHaptics`。
2. **玻璃透镜分两步落地**：
   - **真机首试**：直接在自定义阅读滑块的 `Draw` 里，按住时（`held > 0`）先画轨道/已滑段/圆点，再在圆钮矩形上调 `glass.Paint(p, knobRect, knobRect.H/2, glass.Glass{Style: glass.Clear})` 做真折射（白胶囊画在其上并按 `1-held` 淡出实现 150 ms 过渡）。
   - **若需中心放大与光学精调**：`plugins/glass.Glass` 只做边缘倒角折射、无放大倍率参数，且有 1 DIP 模糊与 `0.125` 提亮；如真机观感不够贴近 iOS 26 放大透镜，改用 MyGo 官方公开的 **`ui/shader`** 写一个带 `backdropSample(q)` + `BackdropBlur: 0` 的凸透镜着色器（iOS Metal、Windows D3D11 全支持，且后台预编译、每帧只读圆钮周边小区域、无需 blur pass）。
   - **纯 2D / 无障碍退路**：当开启「降低透明度」或不需要真折射时，用 `p.Clip(knobRect, knobRect.H/2, ...)` 在圆钮内把轨道画粗约 `1.25–1.35×` 叠加内高光与边缘色带模拟放大。

---

## A. 震动

### 1. MyGo iOS 端 `Haptic(kind)` 的调用链、宿主代码与传入强度的可行性

- **结论**：
  - `mygo.Haptics` 在 iOS 上最终落到 **Swift 宿主** `Host.haptic(_:)`，每次调用都会临时新建一个 UIKit `UIFeedbackGenerator` 子类实例并直接触发，既不缓存也不调 `prepare()`。
  - **通过 `mygo.Haptics` 不能传入强度（`impactOccurred(intensity:)`）**：wire 协议 `HapticCall` 只传一个 `Kind string`，宿主写死只调无参 `impactOccurred()`，任何未知字符串都会落入 `default` 播放普通 `.medium`。
  - **不改 MyGo 可以在 App 里自己传入强度**：MyGo iOS 构建已默认链接 `UIKit`（且 `CGO_ENABLED=1`），App 代码可在 `//go:build ios` 下绕过 `mygo.Haptics`，用 `purego/objc`（或 `cgo` ObjC）直接持有 `UIImpactFeedbackGenerator` 并调用 `prepare` 与 `impactOccurredWithIntensity:`（须切到 UIKit 主线程调用，例如 `dispatch_async_f(dispatch_get_main_queue(), ...)`）。但 UIKit 只能选 5 种预设 style（`.light`/`.medium`/`.heavy`/`.rigid`/`.soft`）配 `intensity`，无法像 Core Haptics 那样独立调节 `sharpness`。
- **调用链与源码依据（MyGo `v1.0.0-beta.9`）**：
  1. 公开 API：`device.go:19-46`（`HapticsModule` 提供 `Selection`/`Light`/`Medium`/`Heavy`/`Success`/`Warning`/`Error`，通过 `App.WhenReady` 调 `device().Haptic(kind)`）。
  2. 平台接口：`internal/platform/platform.go:1671-1673`（`DeviceBackend.Haptic(kind string)`）、`internal/platform/surface.go:266-267`（`Surface.Haptic(kind string)`）。
  3. 移动端封装与 wire 编码：`internal/mobile/device.go:12`（`b.call(&wire.Haptic{Kind: kind}, nil)`）、`internal/mobile/wire/gen/spec.go:141`、`internal/mobile/wire/msgs.go:77, 1403-1414`（`CallHaptic = 71`，仅含 `Kind string`）。
  4. Go → Swift 桥接：`internal/mobile/transport.go:58-130` → `internal/mobile/glue_ios.go:16, 26-41` → `internal/mobile/ios/Sources/MyGoHost/App.swift:45-62` → `internal/mobile/ios/Sources/MyGoHost/Wire.swift:929, 1689-1691`。
  5. **Swift 宿主实现**：`internal/mobile/ios/Sources/MyGoHost/Host.swift:611-621`：
     - `"selection"` → `UISelectionFeedbackGenerator().selectionChanged()`
     - `"light"` → `UIImpactFeedbackGenerator(style: .light).impactOccurred()`
     - `"heavy"` → `UIImpactFeedbackGenerator(style: .heavy).impactOccurred()`
     - `"success"` / `"warning"` / `"error"` → `UINotificationFeedbackGenerator().notificationOccurred(...)`
     - `default`（含 `"medium"`）→ `UIImpactFeedbackGenerator(style: .medium).impactOccurred()`
  6. 宿主默认链接 `UIKit` 与 `CGO_ENABLED=1`：`cmd/mygo/ios.go:115, 144-148`。
  7. Apple 官方文档：[UIImpactFeedbackGenerator.impactOccurred(intensity:)](https://developer.apple.com/documentation/uikit/uiimpactfeedbackgenerator/3375765-impactoccurred)。

### 2. 接入 Core Haptics（`CHHapticEngine`）的方案对比与 WSL2 无 Xcode 可行性

| 方案 | 所需工具 / 依赖 | WSL2 无 Xcode 能否走通 | 运行期开销与延迟 | 维护成本 / 与 ADR-0007 关系 |
|---|---|---|---|---|
| **方案 1a：MyGo 原生模块**（`examples/native-module` / `//mygo:native`） | Swift Package + **`xcodebuild`** | **不能** | 低（纯 C FFI `@_cdecl`） | 被当前 WSL2 补丁显式阻断 |
| **方案 1b（补充）：MyGo 移动插件**（`mygo-plugin.json`） | 宿主同款 `xcrun swiftc`（无需 `xcodebuild`） | **理论上能**（未实测） | **较高**（每次调要 JSON 编解码 + 跨线程往返 + `await` 回包） | 零改 MyGo，但调用形态偏重，不适合滑块高频触发 |
| **方案 2a：Go 直接 ObjC 运行时（`purego` + `purego/objc`）** | 仅 Go；`purego` 已在 `go.mod` | **能** | **最低**（Go 线程直调线程安全的 `CHHapticEngine`，零主线程跳转） | 零改 MyGo；需自行管理 ObjC 引用计数与 autorelease pool |
| **方案 2b（变体）：薄 `cgo` `.m` 文件 + `dlopen("CoreHaptics")`** | 已有 `ios-clang` + iPhoneOS SDK（`CGO_ENABLED=1`） | **能**（需 `dlopen`，不可静态链接 `CoreHaptics`） | **最低**（同上，且 Objective-C ARC 自动管内存） | 零改 MyGo；需要少量 ObjC/C 胶水代码 |
| **方案 3：给 MyGo 上游提改动** | 改 MyGo `wire`/`Host.swift`/`cmd/mygo/ios.go` | 合并前须维护临时 fork | 低（若扩展 `wire.Haptic` 并缓存引擎） | 周期不可控；ADR-0007 禁止 fork 留私有改动 |

**逐条核实依据**：

1. **MyGo 原生模块（`examples/native-module`）为什么在 WSL2 上走不通**：
   - `examples/native-module/modules/language/`、`modules/motion/` 采用 Swift Package（`Package.swift`，产物为 `.dynamic` library），由 Go 侧生成 `*_native.go` 与 Swift 侧 `*.mygo.swift`。
   - MyGo CLI 构建 iOS 原生模块走的是 `cmd/mygo/mobile_modules.go:99-191` 的 `iosModules()`：**不是调用裸 `swiftc`，而是硬依赖 `xcodebuild`**（`mobile_modules.go:109-111` 找不到 `xcodebuild` 直接报错 `"the app's native modules are Swift packages, which xcodebuild builds for iOS: install Xcode"`；`mobile_modules.go:158` 执行 `xcodebuild -scheme ... build` 产出 `.framework` 拷入 `App.app/Frameworks/`）。
   - clio-go 自己的 WSL2 补丁 `probes/mygo-ios-linux/0001-Build-unsigned-iOS-device-apps-on-Linux.patch`（改动 `cmd/mygo/ios.go:101-107`）也明确拦截了原生模块：`if t.unsigned && len(mods) > 0 { return "", errors.New("building iOS native modules requires Xcode on macOS") }`；`probes/mygo-ios-linux/README.md` 亦写明「依赖 `xcodebuild` 的 Swift 原生模块仍需在 macOS 构建」。
   - 注：`docs/native-modules.md:1155-1158` 提到的「Linux 上用 Swift 工具链编译原生模块」仅限于在 Linux 跑纯 Foundation 单元测试，不用于构建 iOS 真机 `.framework`。
2. **补充发现：MyGo 移动插件（`mygo-plugin.json`）在 WSL2 上能编，但延迟形态不适合滑块**：
   - 机制见 `cmd/mygo/mobile_plugins.go:16-40, 142-169, 218-230`、`docs/mobile/plugins.md:78-143`、示例 `plugins/sensors/mygo-plugin.json:1-7`。
   - 构建时 `cmd/mygo/ios.go:127-167` 会把插件 Swift 源码直接拷进 `host/Sources/MyGoHost/Plugin_<id>_*.swift`，并把 `frameworks`（如 `"CoreHaptics"`）直接追加到宿主 `xcrun swiftc` 链接参数，**不调用 `xcodebuild`**，与 `probes/mygo-ios-linux/build.sh` 的 `xcrun swiftc` 适配脚本完全兼容（实际编进真机**未确认**，仅按源码路径推导）。
   - 但调用入口 `mygo.Native(id).Call`（`native.go:41-85`、`internal/mobile/device.go:63-74`、`internal/mobile/ios/Sources/MyGoHost/Plugins.swift:101-121`）强制走 `json.Marshal` → `postMain` → 异步 `wire.PluginCall` → 主线程 `JSONSerialization` → 回调再 `DispatchQueue.main.async` 编码 JSON 发回 `Event.pluginResult` → Go 阻塞等待回包，开销过大。
3. **Go 直接调 Objective-C 运行时（`purego` + `purego/objc`）为什么能无缝走通**：
   - **MyGo 自身在 iOS 上即大规模采用此路径**：`internal/text/coretext_darwin.go:1, 20-21, 193-235, 299-300, 557-573` 与 `internal/gpu/metal/metal.go:1, 26-27, 162-258` 均为 `//go:build darwin`（Go 中 `GOOS=ios` 自动满足 `darwin`），在 iOS 上直接通过 `purego.Dlopen`、`purego.Dlsym`、`purego.RegisterFunc`、`purego.NewCallback` 与 `github.com/ebitengine/purego/objc` 调系统框架。
   - **依赖与 CGO 条件已齐备**：`clio-go` 的 `go.mod` 已包含 `github.com/ebitengine/purego v0.11.1`；`purego@v0.11.1/is_ios.go:4-13` 与 `cgo.go:4-19` 要求 iOS 开启 `CGO_ENABLED=1`，而 `cmd/mygo/ios.go:115` 固定传 `GOOS=ios GOARCH=arm64 CGO_ENABLED=1`。
   - **关键链接陷阱（为什么必须 `dlopen` 而不能靠 `#cgo LDFLAGS` 静态链接 `CoreHaptics`）**：`cmd/mygo/ios.go:106` 用 `-buildmode=c-archive` 把 Go 编成 `libapp.a`，再由 `cmd/mygo/ios.go:144-148, 166-167` 的 `swiftc` 链接写死的 12 个框架（`UIKit`、`WebKit`、`Metal`、`QuartzCore`、`CoreText`、`CoreGraphics`、`Security`、`CoreFoundation`、`UserNotifications`、`UniformTypeIdentifiers`、`Network`、`AVFoundation`），**不含 `CoreHaptics`**（`internal/credentials/store_ios.go` 里的 `go-keychain` 能链接是因为 `Security` 和 `CoreFoundation` 已在这 12 个框架里）。由于 `c-archive` 不把 Go 包的 `#cgo LDFLAGS` 传给最终 `swiftc` 链接步，静态引用 `CHHapticEngine` 会缺符号；而用 `purego.Dlopen("/System/Library/Frameworks/CoreHaptics.framework/CoreHaptics", purego.RTLD_NOW|purego.RTLD_GLOBAL)` 运行时从 dyld shared cache 加载即可彻底绕开链接参数限制。
   - **ABI 与 Block 支持核实**：`purego@v0.11.1/func.go:507-543` 支持 arm64 `float32`（对应 `CHHapticEventParameter.value: float`）和 `float64`（对应 `NSTimeInterval` / `CGFloat`）；`objc/objc_runtime_darwin.go:138-172` 支持 `objc.GetClass`/`RegisterName`/`Send`；`objc/objc_block_darwin.go:235-246` 支持 `objc.NewBlock`（可用于 `stoppedHandler` / `resetHandler`）。高频调用推荐像 `internal/gpu/metal/metal.go:123-129, 228-233` 那样预先用 `purego.RegisterFunc` 绑定强类型 `objc_msgSend` 函数，避免 `objc.Send` 每次反射分配。
   - **App Review 检查**：`cmd/mygo/ios.go:585-600` 的 `checkPrivateAPIs` 仅检查若干私有 selector（`_set...` 等），Core Haptics 均为 iOS 13+ 公开 API，不受影响。
   - **线程模型优势**：按 Apple 官方文档，Core Haptics 是线程安全的（`CHHapticPatternPlayer` 可从非主线程操作），Go 触摸回调线程可直接触发，无需回切 UIKit 主线程。
   - **备选薄 `cgo` `.m` 方案**：若手写 `purego/objc` 的 `NSArray`/`NSError**`/ARC 释放逻辑过繁，可在 `//go:build ios && cgo` 下写一个约 80 行 `.m` 文件（`cmd/mygo/ios.go:115` 已配置 `CC=ios-clang -target arm64-apple-ios17.0 -isysroot ...`），内部用 `dlopen("/System/Library/Frameworks/CoreHaptics.framework/CoreHaptics", RTLD_LAZY)` + `NSClassFromString(@"CHHapticEngine")` + `dlsym` 取常量 `CHHapticEventTypeHapticTransient` 等，同样无需改 MyGo 且兼容 WSL2 链。
4. **给 MyGo 上游提改动（仅评估）**：
   - `Host.swift:611-621` 复用 generator + 暴露 `prepare()` 是通用收益，值得以后给上游提轻量 issue/PR；但自定义 `intensity`/`sharpness` 接入 Core Haptics 偏特定产品精调，合并周期不确定，且 `docs/adr/0007-mygo-follow-latest.md` 规定临时 fork 只能放已提上游 PR 的补丁，不宜拿它卡住阅读滑块开发。
- **推荐**：**优先走方案 2a（Go 侧 `purego` + `purego/objc` + `dlopen("CoreHaptics")`）**；若工程实现时觉得手动管 `NSError**`/`NSArray`/Block 内存过于繁琐，退选同原理的 **方案 2b（薄 `cgo` `.m` + `dlopen`）**。两者都完全兼容 WSL2 无 Xcode 编译链、零改动 MyGo、且具备最低延迟。

### 3. 拖滑块时每次震动的延迟、线程路径与 `prepare()` 可用性

- **结论**：
  - `wire.Haptic` 是 **异步（fire-and-forget，`Wait() == false`）且跨线程** 的调用，不会阻塞 Go 线程，但整条「手指移动 → 触发震动」链路要经过两次跨线程队列切换（UIKit 主线程 → Go 主线程 → `DispatchQueue.main.async` 回 UIKit 主线程）。
  - 正常负载下，内存队列跨线程本身的耗时在亚毫秒到低毫秒级（真机实测精确耗时**未确认**），通常不会因 wire 传输本身明显脱节；**真正导致「第一下慢半拍 / 跟不上手指」的主要原因是 `Host.swift:611-621` 每次临时新建 generator 且从未调用 `prepare()`**，导致 Taptic Engine 休眠唤醒延迟暴露在首次跨档时，若此时主线程刚好忙于布局/动画，`DispatchQueue.main.async` 还会再排队。
  - **`prepare()` 能不能从 Go 调到？**
    - **通过 MyGo 自带 API：不能**（协议与宿主均无 `prepare` 接口，且 generator 不复用）。
    - **绕过 MyGo 用 `purego/objc` 直调：能**——若用 UIKit 可在 Go 侧缓存 generator 并在按下滑块时向 UIKit 主线程派发 `prepare`；若用 Core Haptics，则对应在手指按下滑块时于 Go 线程确保 `CHHapticEngine.start()` 已启动（并设 `playsHapticsOnly = true` 降延迟，拖动期间关掉或延后 `isAutoShutdownEnabled`），触发时直接从 Go 线程提交给已缓存的 player，同时省掉 `prepare()` 缺失和跨回主线程两段延迟。
- **源码与官方文档依据**：
  - 触摸进入 Go：`internal/mobile/ios/Sources/MyGoHost/SurfaceWindow.swift:281-319`（`touchesMoved` → `Go.send(Event.touch(...))`）→ `App.swift:17, 27` → `internal/mobile/glue_ios.go:58-60` → `internal/mobile/backend.go:282-308`。因 `wire.EventWaits(wire.EventTouch)` 返回 `false`（`internal/mobile/wire/msgs.go:2860-2866`），UIKit 主线程入队 `b.events` 并 `wakeLoop()` 后立即返回，由 Go 独立 OS 线程（`internal/mobile/start.go:25-28`）处理 `handleAll()`（`backend.go:174-241`）。
  - `mygo.Haptics` 入队：`device.go:26-32` 调 `App.WhenReady` → `postMain`（`app.go:179-188`、`loop.go:19-32`）；`backend.go:236-238` 在处理完该事件后立即 `b.h.Dispatch()`，仍在同一次 Go 唤醒周期内发出，无额外帧等待。
  - Go → 宿主异步跨线程：`internal/mobile/device.go:12`、`internal/mobile/wire/msgs.go:1414`（`func (*Haptic) Wait() bool { return false }`）、`internal/mobile/transport.go:58-104`（因 `EventTouch` 不等待回复，`t.waiting == 0`，触发 `t.h.post()`）→ `internal/mobile/glue_ios.go:41` → `App.swift:60-62`（`DispatchQueue.main.async { mygo_drain() }`）→ `transport.go:107-130` → `Host.swift:611-621`。
  - Apple 官方文档：
    - [UIFeedbackGenerator.prepare()](https://developer.apple.com/documentation/uikit/uifeedbackgenerator/2369818-prepare)（说明提前 `prepare()` 唤醒 Taptic Engine 以降低起振延迟）。
    - [CHHapticEngine.playsHapticsOnly](https://developer.apple.com/documentation/corehaptics/chhapticengine/3114474-playshapticsonly)（设为 `true` 忽略音频事件以降低启动延迟，且须在引擎启动前设置）。
    - [CHHapticEngine.isAutoShutdownEnabled](https://developer.apple.com/documentation/corehaptics/chhapticengine/3114470-isautoshutdownenabled)（开启后空闲自动休眠省电，但实时连续交互需保持引擎运行以免引入重启延迟）。
    - [Core Haptics / CHHapticEngine](https://developer.apple.com/documentation/corehaptics/chhapticengine)（线程安全，可在非主线程控制 player）。

### 4. 系统设置关闭「系统触感反馈」时的行为

- **结论**：
  - **`UIFeedbackGenerator`（UIKit）：会自动不震。** Apple 官方文档明确说明，只有当设备具备硬件、App 在前台、且「系统触感反馈（System Haptics）」处于开启状态时，系统才会播放触感；关闭后请求被系统静默忽略。
  - **Core Haptics（`CHHapticEngine`）：官方文档未承诺受「设置 → 声音与触感 → 系统触感反馈」开关控制；苹果开发者社区与真机经验普遍反映关闭「系统触感反馈」后 `CHHapticEngine` 仍然会震**（仅受「辅助功能 → 触控 → 振动」或系统高优先级中断影响）。但当前 iOS 26 / 本机测试机上的实机表现**未确认**，必须在真机验证。
  - **重要纠偏（针对 `DESIGN.md` 第 3.4 节「不遵守就自己读系统设置」一句）**：**Apple 没有提供任何公开 API 去读取「系统触感反馈」或「辅助功能 → 振动」的开关状态**（已核实 `developer.apple.com` 不存在 `UIAccessibility.isVibrationEnabled` 或同类公开接口；`CHHapticEngine.capabilitiesForHardware().supportsHaptics` 只检测设备硬件，不反映用户开关）。因此如果真机测出 Core Haptics 无视「系统触感反馈」，无法靠读系统设置来遵守，只能二选一：
    1. 在 Clio 设置页提供独立的「触感反馈」开关；或
    2. 优先要求严格遵循系统开关时，改用 UIKit `UIImpactFeedbackGenerator`（`.rigid` / `.medium` / `.soft` + `prepare()` + `impactOccurred(intensity:)`）。
- **官方文档依据**：
  - [Playing haptic feedback in your app](https://developer.apple.com/documentation/uikit/playing-haptic-feedback-in-your-app)（明确列出 UIKit 触感需满足「the system Haptics setting is enabled」等条件，否则由系统忽略）。
  - [UIFeedbackGenerator](https://developer.apple.com/documentation/uikit/uifeedbackgenerator)。
  - [CHHapticEngine](https://developer.apple.com/documentation/corehaptics/chhapticengine) 与 [CHHapticEngine.capabilitiesForHardware()](https://developer.apple.com/documentation/corehaptics/chhapticengine/3043544-capabilitiesforhardware)（仅暴露硬件能力，说明 OS 可由系统服务覆盖请求，未提供读取用户触感偏好的公开 API）。

### 5. 安卓端 MyGo `Haptic` 映射表

- **结论**：MyGo 安卓宿主在当前前台 `View`（`front()?.view ?: root`）上调用 `v.performHapticFeedback(k)`，7 种固定震感映射如下：

| `mygo.Haptics` / `kind` | Android `HapticFeedbackConstants` | 说明 |
|---|---|---|
| `Selection()` / `"selection"` | `CLOCK_TICK` | 旋钮/选择器轻滴答 |
| `Light()` / `"light"` | `KEYBOARD_TAP` | 轻敲 |
| `Medium()` / `"medium"` | `CONTEXT_CLICK` | 中等点击 |
| `Heavy()` / `"heavy"` | `LONG_PRESS` | 长按重震 |
| `Success()` / `"success"` | `CONFIRM`（API ≥ 30）；`VIRTUAL_KEY`（API < 30） | 成功确认 |
| `Warning()` / `"warning"` | `REJECT`（API ≥ 30）；`LONG_PRESS`（API < 30） | 拒绝/警告 |
| `Error()` / `"error"` | `REJECT`（API ≥ 30）；`LONG_PRESS`（API < 30） | 与 warning 相同 |
| 其他未知 `kind` | `VIRTUAL_KEY` | 兜底 |

- 注：`DESIGN.md` 第 3.4 节提到的 `SEGMENT_FREQUENT_TICK`（Android API 34 新增，专用于高频滑块档位）目前不在 MyGo `v1.0.0-beta.9` 的映射里。
- **依据**：
  - `internal/mobile/android/mygo/src/main/java/dev/mygo/HostImpl.kt:34, 939-951`。
  - Android 官方文档：[HapticFeedbackConstants](https://developer.android.com/reference/android/view/HapticFeedbackConstants)。

---

## B. 玻璃透镜

### 6. `plugins/glass` 的 API、套在移动圆钮上的可行性及折射/放大参数

- **公开 API 概览**：
  - `glass.Glass`（`plugins/glass/glass.go:30-57`），实现 `ui.Material`（通过 `el.Material(...)` 或随信号更新的 `el.MaterialFunc(...)` 挂载）：
    - `Style`：`glass.Regular`（默认，磨砂并提亮/压暗）或 `glass.Clear`（极低模糊、极轻色调映射，见 `glass.go:77-87`）。
    - `Tint style.Color`：按 alpha 给玻璃着色。
    - `Interactive bool`：按住 150 ms 膨胀 `1.1×0.45 DIPs`，悬停 120 ms 点亮边缘（`glass.go:99-136`）。
    - `Native bool`：仅 macOS 26+ 用 `NSGlassEffectView` 采样窗口下方（如 `ui.WebView`），其余平台及 iOS 自动回退着色器（`glass.go:41-46, 90-97`、`docs/plugins/glass.md:117-137`）。
    - `Clarity float32`（`0..1`）：仅对短边 `> 100 DIPs` 的大面板逐步生效，`<= 100 DIPs` 控件完全不生效（`glass.go:47-54, 256-292`）。
  - **`glass.Paint(p *ui.Painter, r ui.Rect, radius float32, g glass.Glass)`**（`plugins/glass/glass.go:191-195`）：可在 `Element.Draw` 内按任意坐标、尺寸、圆角直接绘制玻璃，采样并折射在它之前画出的内容。
  - `glass.NewGroup(g glass.Group) *glass.GroupElement` + `g.Pane(el)`（`plugins/glass/group.go:28-67, 174-276`）：把一行最多 8 个相近元素融合成同一张液态玻璃表面（内部基于 `ui/shader` Kage 着色器用 `smin` 融合 SDF，不适用于单颗滑块圆钮，但其实现证明了 `ui/shader` + `backdropSample` 是一等公民能力）。
  - `glass.Effect`（导出 `*scene.Effect`，`plugins/glass/effect.go:33-41`）：底层效果对象（其参数构造 `material` / `params()` 未导出，`effect.go:72-92`）。虽技术上外部包可直接传 `glass.Effect` 给 `p.Effect(glass.Effect, box, radii, blur, params)`（`ui/material.go:289` 的参数类型不暴露 `internal/scene`），但 `params` 布局属内部约定，随 MyGo 升级有破坏风险，不推荐硬编码依赖。
  - 另有 `glass.ScrollEdge`（`plugins/glass/edge.go`）和 `glass.Blur`（`plugins/glass/blur.go`）。
- **能不能套在一个小的、跟手移动的圆钮上？**
  - **完全能**。在自定义阅读滑块的 `el.Draw(func(p *ui.Painter, r ui.Rect) { ... })` 中，先画背景轨道、已滑段、推荐档圆点，再在按住态（`held > 0`）下对当前圆钮矩形 `k` 调用 `glass.Paint(p, k, k.H/2, glass.Glass{Style: glass.Clear})` 即可每帧跟手折射下方轨道。
  - **过渡细节**：`glass.Glass` 与 `Painter` 都没有整层透明度参数；做 150 ms「白胶囊 → 玻璃透镜」平滑过渡时，可在 `held > 0` 时先画 `glass.Paint`，再在其上画逐渐淡出的白胶囊底色 `face.Alpha(1-held)` 与投影/亮边，即可避免生硬跳变。
- **着色器里有没有折射/放大参数（`glass.metal` / `glass.hlsl`）？**
  - **着色器内部实现了真折射，但没有「中心放大倍率」参数，且公开 `glass.Glass` 不暴露折射/曲边调节字段**：
    - `glass.metal:9-23, 48-69` 与 `glass.hlsl:4-18, 41-62` 逻辑完全一致：参数通过 `e.p0 = (bezel, refraction, rim, rimWidth)`、`e.p1 = tint`、`e.p2 = (low, high, curve, saturation)`、`e.p3 = lightDir` 传入。
    - 折射公式：对距圆角矩形内侧距离 `t = max(-sdRoundRect(...), 0)`，当 `t < bezel` 时，按 Apple squircle 曲面 $h(x)=(1-(1-x)^4)^{1/4}$ 与折射率 $1.5$ 的斯涅尔定律计算 `glassLens(t, bezel)`，把采样点向内偏移 `q -= n * (refraction * glassLens(t, bezel))`，再经 `sampleBackdrop` 与 `glassTone` 着色，最后沿 `3 * rimWidth` 内缘加高光 `rim`。
    - 在公开 API `glass.Glass` 中，这些参数在 `paneMaterial()`（`glass.go:264-292`）里全部按短边 `m = min(box.W, box.H)` 自动算死：
      - 按 `DESIGN.md` 按住后圆钮 `54×36 pt`（`m = 36 ≤ 100`）：`bezel = min(36, m/2) = 18 DIPs`（曲边覆盖到整颗圆钮中线），`refraction = 1.6 * bezel = 28.8 DIPs`。边缘像素采样会向内拉进最多 `28.8 DIPs`，会把中央 `5 pt` 轨道折射卷曲到玻璃上下倒角边里。
      - `glass.Regular` 在浅色下会把黑映射到 `0.541`（偏乳白磨砂），不适合清透透镜；`glass.Clear` 固定 `blur = 1 DIP`、`low = 0.125, high = 1.082`，通透得多，但仍有一点模糊与轻微泛白，且圆钮正中央（`t ≈ bezel`）处 `glassLens ≈ 0`、无中心凸透镜放大效果。
    - **如需精确控制折射 + 中心放大 + 零模糊 + `held` 连续过渡**：可直接用 MyGo 官方公开的 **`github.com/egoist/mygo/ui/shader`**（`ui/shader/shader.go:1-48, 190-217, 258-269`，正是 `plugins/glass/group.go:174` 用的那套 Kage 着色器），提供 `backdropSample(q)` 和 `BackdropBlur: 0`，约 40 行即可精确写出凸透镜放大 + 边缘倒角折射 + 光学高光。
- **依据**：`plugins/glass/README.md:1-60`、`plugins/glass/glass.go:30-136, 191-292, 306-319`、`plugins/glass/effect.go:33-147`、`plugins/glass/group.go:28-140, 174-276`、`plugins/glass/glass.metal:7-70`、`plugins/glass/glass.hlsl:4-62`、`docs/plugins/glass.md:1-274`、`ui/shader/shader.go:1-48, 190-269`。

### 7. 每帧移动一个玻璃效果的性能与 Windows / iOS 平台支持

- **README / 测试里的性能数据**：
  - **无现成「GPU 每帧移动小玻璃圆钮」的基准数据（未确认真机毫秒数）**。
  - 文档与测试仅包含 **CPU 软渲染**参考值：
    - `docs/plugins/glass.md:264-274`：称 GPU 上每块玻璃是「a few small passes」；唯一具体耗时是 CPU（Apple M5）绘制整条 `1360×176 px`、`blur=24` 模糊带——均匀模糊 `1.7 ms`，渐进模糊 `9 ms`。
    - `plugins/glass/scene_test.go:99-121`（`BenchmarkGlass`）与 `plugins/glass/blur_test.go:265-286`（`BenchmarkBlur`）均只测 CPU `raster.Render`，无 GPU 基准。
- **从渲染管线源码拆解每帧移动一颗小圆钮的 GPU 成本**：
  - **只拷贝/模糊圆钮周围极小区域，不拖累整屏**：按 `54×36 pt` 圆钮、`glass.Clear`（`blur = 1 DIP`）在 iPhone @3x（`162×108 px`、`blur = 3 px`）计算，`scene.BackdropOf`（`internal/scene/effect.go:245-260, 292-295`）算得 `down = 1`、`radius = 9 px`、`reach = 10 px`，实际截取背景区 `bk.Area` 仅 **`182×128 px`（约 2.3 万像素）**。
  - **iOS（Metal）**：`internal/gpu/metal/metal.go:1447-1457, 1707-1761`：结束当前 encoder → 对 `182×128` 区域跑 1 趟 downpass + 2 趟分离高斯模糊（若用 `ui/shader` 且 `BackdropBlur: 0` 则跳掉全部模糊，仅 1 趟 downpass！）→ `loadActionLoad` 绘制 1 个圆角矩形 quad。纹理池 `fitBackdrop`（`metal.go:1742-1761`）按需扩容并预留 25% 余量复用，每帧移动和 150 ms 缩放过程**不会反复分配纹理**。
    - 两个 iOS 细节：
      1. 首次绘制 `glass.Effect` 时，因 macOS 预编译库不用于 iOS，Metal 会在设备端用 `newLibraryWithSource:options:error:` 编译一次并缓存（`metal.go:929-939`）；若改用 `ui/shader`，会在启动时自动走后台 goroutine 预编译（`internal/gpu/metal/precompile.go:20-47`），不卡首帧。
      2. 窗口中首次出现 backdrop effect 时，Metal 会把 `CAMetalLayer.framebufferOnly` 设为 `false`（`metal.go:765-778`），略降 Apple GPU TBDR 的帧缓冲压缩收益；但 Clio 顶栏玻璃三件套与底部输入框本身即用玻璃材质，因此滑块不新增额外开关代价。
  - **Windows（Direct3D 11）**：`internal/gpu/d3d11/d3d11.go:1161, 1383-1388, 1675-1740`：用 `CopySubresourceRegion` 仅拷贝 `bk.Area` 到复用的 `r.grab` 纹理 → 1 趟 downpass + 2 趟分离模糊（`blur == 0` 跳过）→ 绘制 1 个 quad，并参与局部脏区重绘（`d3d11.go:1161`、`internal/scene/damage.go:250`）。
  - 综合评估：一颗 `~180×130 px` 的移动玻璃圆钮在现代 iPhone / Windows GPU 上负载很轻，具体在真机 120 Hz 下的精确帧耗时需真机实测验证。
- **Windows（hlsl）和 iOS（metal）都支持吗？**
  - **都支持**。
    - **Windows（Direct3D 11 / HLSL）**：自带 `plugins/glass/glass.hlsl` 与预编译 DXBC 字节码 `plugins/glass/shaders_windows.go`（`//go:build windows`），由 `internal/gpu/d3d11/d3d11.go:1556-1580` 直接加载（源码不匹配时可运行期编译并写入磁盘缓存 `internal/gpu/d3d11/effectcache.go:18-41, 112-130`），有 `plugins/glass/gpu_windows_test.go` 校验。
    - **iOS（Metal / MSL）**：`plugins/glass/shaders_darwin.go:3` 标了 `//go:build darwin && !ios`（预编译 `.metallib` 仅限 macOS，iOS 走 `plugins/glass/shaders_nometal.go:1-8` 置空），但 `internal/gpu/metal/metal.go:929-939` 明确注释并在 iOS 运行期编译嵌入的 `glass.metal` 源码后缓存管线。
    - 同样，自定义 `ui/shader` 的 `ui/shader/code_darwin.go`（`//go:build darwin` 覆盖 iOS）与 `ui/shader/code_windows.go` 也原生同时支持 iOS Metal 和 Windows D3D11。

### 8. 做不到真折射时最接近的退路

在真机发现 `plugins/glass` / 自定义 `ui/shader` 观感不如预期、CPU 渲染模式或系统开启「降低透明度（Reduce Transparency）」时，纯 2D `ui.Painter` 退路（零 backdrop pass、零着色器编译）：

1. **透镜裁剪区内几何放大重绘**（基于 `p.Clip(k, k.H/2, fn)`，`ui/paint.go:1241-1245`）：
   - 先按常规画完整 `5 pt` 轨道、已滑段与推荐档 `4 pt` 圆点。
   - 按住态（`held > 0`）下以放大的圆钮胶囊 `k` 为裁剪区：
     - 铺一层极淡半透底（浅色低透明暖白 / 深色微灰底），叠加极淡上下线性渐变模拟镜面曲率；
     - 在裁剪区内将**轨道与已滑段加粗至约 `1.25–1.35×`（约 `6.5 pt`）**，并在胶囊上下内缘 `1–2 pt` 处叠加一条很淡的轨道同色（陶土橘/轨道灰）细带，模拟边缘倒角的色散/回折；
     - 若推荐档圆点位于透镜内，可做轻微径向偏移与放大重绘。
2. **多层次光学边框与投影（相对 `ui/slider.go:151-171` 升级）**：
   - 柔和悬浮投影 `p.Shadow` + 顶部偏亮/左右偏暗的双层 1 px 内外高光边（`p.Border` / 细渐变高光），替代 `ui/slider.go:117` 单纯的 `rgba(255,255,255,0.1)` 均匀提亮。
3. **无障碍回退**：`p.Preferences().ReduceTransparency` 开启时跳过透明透镜，保持高对比实心胶囊并仅做放大与轻阴影反馈（与 `plugins/glass/glass.go:213-216, 241-254` 一致）。

---

## C. 参考：iOS 26 `UISlider` 新增 API（仅供交互与视觉参考，不采用原生控件）

根据 Apple 官方 UIKit 文档核实，iOS 26 为 `UISlider` 新增的核心 API 如下（最低系统版本均为 **iOS 26.0+、iPadOS 26.0+、Mac Catalyst 26.0+、visionOS 26.0+**）：

1. **滑块样式：`UISlider.sliderStyle` / `UISlider.Style`**（ObjC：`UISliderStyle`）
   - 枚举项：
     - `.default`：带标准拇指圆钮（在 iOS 26 上默认呈 Liquid Glass 胶囊，按住膨胀为透明折射透镜）。
     - `.thumbless`：无拇指圆钮样式（纯轨道交互）。
   - 官方文档：[UISlider.Style](https://developer.apple.com/documentation/uikit/uislider/style)、[UISlider](https://developer.apple.com/documentation/uikit/uislider)。

2. **轨道与刻度配置：`UISlider.trackConfiguration` / `UISlider.TrackConfiguration`**（ObjC：`UISliderTrackConfiguration`）
   - 主要属性：
     - `ticks: [UISlider.TrackConfiguration.Tick]`（ObjC：`NSArray<UISliderTick *> *`）：轨道上显示的刻度列表。
     - `allowsTickValuesOnly: Bool`：`true` 时强制只停在刻度值；`false` 时可无极停留并保留刻度标记。
     - `neutralValue: Float`：中性/基准值，已滑轨道填充从该值向当前值方向展开（常用于平衡/正负偏差或默认中心档）。
     - `minimumEnabledValue: Float`、`maximumEnabledValue: Float`：限制轨道上可交互的有效子区间（Swift 构造中亦见 `enabledRange` 形态，具体 Swift 便捷构造器重载签名以 Xcode 26 / iOS 26 SDK 头文件为准，此处官方属性名已确认为 `minimumEnabledValue` / `maximumEnabledValue`）。
   - 主要构造方法：按均匀刻度数生成（`configurationWithNumberOfTicks:` / `TrackConfiguration(numberOfTicks:)`）或传入自定义不均匀刻度数组（`configurationWithTicks:` / `TrackConfiguration(ticks:)`）。
   - 官方文档：[UISlider.TrackConfiguration](https://developer.apple.com/documentation/uikit/uislider/trackconfiguration-swift.class)、[UISliderTrackConfiguration](https://developer.apple.com/documentation/uikit/uislidertrackconfiguration)。

3. **单个刻度：`UISlider.TrackConfiguration.Tick`**（ObjC：`UISliderTick`）
   - 构造：`init(position: Float, title: String?, image: UIImage?)`
   - 属性：`position: Float`、`title: String?`、`image: UIImage?`（遵循 `Equatable`、`Hashable`）。
   - 官方文档：[UISlider.TrackConfiguration.Tick](https://developer.apple.com/documentation/uikit/uislider/trackconfiguration/tick)。

4. **不采用说明**：以上 API 全部要求 iOS 26.0+ 且仅限 Apple 平台，无法覆盖 Clio 当前 iOS 17.0 最低目标（`probes/mygo-ios-linux/README.md`）以及 Windows / Android 跨端一致体验，因此仅作为交互手感与视觉参考。
