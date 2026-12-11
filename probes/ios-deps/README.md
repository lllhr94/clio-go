# iOS 阅读小样依赖探针

阅读小样启动后会显示所编入依赖的自测结果：

- **Pi**：复用仓库的纯文本模拟模型，跑一轮 agent 并显示回复「收到：你好，Clio」。
- **SQLite**：在 App 沙盒的 `Library/Application Support/ClioDepsProbe/probe.db` 写入一行，关库、重开，再核对读回的值。
- **tsnet**：构造 `tsnet.Server` 和 HTTP client，检查拨号器已配置，停在实际拨号之前。构建开启 `ts_omit_logtail`，启动调用 `envknob.SetNoLogsNoSupport()`。

## 复现

在 Windows worktree 根目录执行。归档取自当前 `HEAD`，由 `clio-ios-nvme` 的 `lab` 用户解包和构建。

```powershell
$probeDistro = 'clio-ios-nvme'
$probeRoot = '/home/lab/work-clio-go'
$probeTar = 'clio-go-ios-deps-' + (git rev-parse --short HEAD) + '.tar'
$probeWsl = @('-d', $probeDistro, '-u', 'lab', '--cd', $probeRoot, '--exec')
$probeLauncher = (wsl.exe @probeWsl mktemp -d "$probeRoot/launcher.XXXXXX").Trim()
if ($LASTEXITCODE -ne 0) { throw 'mktemp failed' }
git archive -o "\\wsl.localhost\$probeDistro\home\lab\work-clio-go\$probeTar" HEAD
if ($LASTEXITCODE -ne 0) { throw 'git archive failed' }
wsl.exe @probeWsl tar -xf "$probeRoot/$probeTar" -C $probeLauncher probes/mygo-ios-linux
if ($LASTEXITCODE -ne 0) { throw 'tar failed' }
wsl.exe @probeWsl bash "$probeLauncher/probes/mygo-ios-linux/build.sh" "$probeRoot/$probeTar" ios-deps
if ($LASTEXITCODE -ne 0) { throw 'iOS build failed' }
```

构建复用 [MyGo Linux 构建脚本](../mygo-ios-linux/README.md)和已提交的补丁，在归档副本中将阅读小样放入探针模块，再为各个变体选择标签。五个变体使用同一份模块依赖图和同一套 MyGo 发布构建参数，产物分别保存在 `run.*/apps/<变体>/Clio Reading Probe.app`。遇到构建错误时，脚本会在该变体停止并输出诊断。

## 本次构建结果

体积取 WSL 中 `du -sb` 的未压缩包目录字节数。每项增量均相对同一基线。

| 变体 | 包体积（字节） | 增量（字节） | `.app` 路径 |
| --- | ---: | ---: | --- |
| 阅读小样基线 | 13,446,925 | 0 | `/home/lab/work-clio-go/run.0xZxka/apps/baseline/Clio Reading Probe.app` |
| + Pi v1.9.36 | 16,038,349 | +2,591,424 | `/home/lab/work-clio-go/run.0xZxka/apps/pi/Clio Reading Probe.app` |
| + SQLite v1.64.0 | 17,560,906 | +4,113,981 | `/home/lab/work-clio-go/run.0xZxka/apps/sqlite/Clio Reading Probe.app` |
| + tsnet v1.106.4 | 29,510,405 | +16,063,480 | `/home/lab/work-clio-go/run.0xZxka/apps/tsnet/Clio Reading Probe.app` |
| 三样全加 | 35,951,210 | +22,504,285 | `/home/lab/work-clio-go/run.0xZxka/apps/all/Clio Reading Probe.app` |

Go 1.27.5、MyGo beta.9、iPhoneOS SDK 27.2，最低目标 iOS 17.0。五个包都是 ARM64 Mach-O，无 `LC_CODE_SIGNATURE`、签名目录或嵌入的描述文件。用 `go version -m` 核对了各包中的依赖与构建标签，全量包包含上表的三个固定版本。

上表取同一轮构建。两轮之间，各变体的包体积波动最多 24 字节。基线的 16 字节差异出现在 Mach-O 符号字符串表。

Linux 宿主自测通过 SQLite 首次和重复读写、Pi 模拟回复、tsnet 离线初始化。iPhone 启动、界面显示及沙盒读写待签名装机验证。
