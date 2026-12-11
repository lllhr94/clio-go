# 在 WSL2 构建未签名的 iOS 阅读小样

`mygo build -platform ios` 生成 `dist/ios-arm64/Clio Reading Probe.app`。脚本在 `clio-ios-nvme` 发行版中以 `lab` 运行，使用已安装的 iPhoneOS SDK 和 Linux 工具，所有工作目录和缓存都在 `/home/lab/work-clio-go/` 下。

## 复现

在 Windows 的 clio-go worktree 根目录运行 PowerShell。`git archive` 使用 `HEAD` 中的阅读小样。

```powershell
$probeDistro = 'clio-ios-nvme'
$probeRoot = '/home/lab/work-clio-go'
$probeRepo = (wsl -d $probeDistro -u lab --exec wslpath -a (Get-Location).Path).Trim()
$probeTar = 'clio-go-' + (git rev-parse --short HEAD) + '.tar'
wsl -d $probeDistro -u lab --exec mkdir -p $probeRoot
git archive -o "\\wsl.localhost\$probeDistro\home\lab\work-clio-go\$probeTar" HEAD
if ($LASTEXITCODE -ne 0) { throw 'git archive failed' }
wsl -d $probeDistro -u lab --exec bash "$probeRepo/probes/mygo-ios-linux/build.sh" "$probeRoot/$probeTar"
```

脚本克隆 MyGo `v1.0.0-beta.9`（`a2ee2441a52726bc53281b41c80d349265b121e2`），用 `git am` 应用补丁，再编译 MyGo CLI 和阅读小样。若已有包含该标签的本地 MyGo clone，可设置 `MYGO_REPOSITORY` 加快克隆。脚本输出产物路径、实际字节数和 Mach-O 架构，并检查可执行文件的 `LC_CODE_SIGNATURE` 以及包中的签名目录和描述文件。

## 所用工具

| 工具 | 实测版本及用途 |
| --- | --- |
| Go | 1.27.5（Linux amd64），编译 MyGo CLI 和 iOS ARM64 Go 归档 |
| iPhoneOS SDK | 27.2（24B8118），目标最低版本 iOS 17.0 |
| Swift / Clang / LLVM | Swift 6.4.3 工具链的 `swiftc`、`clang`、`llvm-ar`、`llvm-nm` 和 `plutil` |
| Darwin 链接器 | sweetpad 提供的 LLD 23.1.5，以 `ld64.lld` 名称调用 |
| 资源目录工具 | Linux `actool` 27.0（25098） |

Linux 上的 `xcrun` 适配脚本用 SDK 自身的元数据回答版本查询，用 Linux Swift 编译器与 Darwin Swift 资源编译宿主，由 Clang 和 `ld64.lld` 链接。`llvm-ar` 生成 Mach-O 静态归档，`llvm-nm -j` 提供隐私清单所需的符号名，Linux `plutil` 转换 `actool` 生成的 plist。补丁在 Linux 的设备构建中跳过 `security`、`codesign` 和 `ditto`，也跳过 `xcodebuild` 的版本查询。依赖 `xcodebuild` 的 Swift 原生模块仍需在 macOS 构建。

## 实测

| 步骤 | 首次 | 复跑（复用缓存） |
| --- | ---: | ---: |
| C 样本编译并链接 iPhoneOS SDK | 0.217 秒 | — |
| Swift/UIKit 样本编译 | 35.687 秒 | — |
| Swift/UIKit 样本链接 | 0.187 秒 | — |
| 克隆 MyGo | 0.422 秒（本地） | 7.852 秒（GitHub） |
| 编译 MyGo CLI | 2.144 秒 | 1.689 秒 |
| 构建未签名阅读小样（命令总耗时） | 65.698 秒 | 12.287 秒 |

阅读小样复跑产物为 `/home/lab/work-clio-go/run.5qGWGL/src/dist/ios-arm64/Clio Reading Probe.app`，共 13,377,477 字节。包内有 `Info.plist`、`PrivacyInfo.xcprivacy` 和 ARM64 Mach-O 可执行文件。另在临时样本中加入启动页背景色，构建用时 12.764 秒，并生成 18,043 字节的 `Assets.car`。签名、装机、真机冷启动及 macOS 上的实际构建均未验证。

clio-go 的 `go vet ./...` 和 `go test ./...` 均通过。Windows worktree 中 `gofmt -l .` 列出 `main.go` 和 `main_test.go`，两文件在工作区为 CRLF。将各自的 `HEAD` 内容传给 `gofmt -l`，均无输出。

MyGo 的 `go vet ./...` 通过。补丁前后运行 `gofmt -l .` 都列出以下八个文件，补丁涉及的 `cmd/mygo/ios.go` 和 `cmd/mygo/mobile_dev.go` 均无格式差异。

```text
benchmarks/run/usage_other.go
internal/gpu/vulkan/vulkan.go
internal/text/raster.go
internal/text/text_test.go
ui/layout.go
ui/layout_bench_test.go
ui/layout_flex.go
ui/text_width_test.go
```

## MyGo upstream PR draft

**Build unsigned iOS device apps on Linux**

Allow `mygo build -platform ios` on Linux when a Darwin cross-toolchain is already installed. Reuse MyGo's iOS host, resource, and bundle build steps through an `xcrun`-compatible tool dispatcher. Use `llvm-ar` for the Go archive and disable the Darwin linker's ad-hoc signature. The Linux build produces `dist/ios-arm64/<name>.app` for signing in a separate step, without invoking profile discovery or packaging an IPA. macOS still uses its existing Xcode and signing paths. Simulator, development, and native Swift package builds still use macOS.

Validated on WSL2 with Go 1.27.5, Swift 6.4.3, LLD 23.1.5, and iPhoneOS SDK 27.2. The sample build produced an ARM64 Mach-O app with no `LC_CODE_SIGNATURE` load command, `_CodeSignature` directory, or embedded provisioning profile.
