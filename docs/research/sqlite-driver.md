# Clio 的 SQLite 驱动

推荐 **`modernc.org/sqlite v1.64.0`**。它用 `database/sql`，默认带 FTS5 和 trigram，Windows 客户端和 Linux 节点可直接运行单个二进制。三种实测配置中，它的部署文件总量最小。它通过了 iOS/arm64 Go 包交叉编译，正式链接、签名和真机读写由 [#11](https://github.com/lllhr94/clio-go/issues/11) 验证。与 [ADR-0001](../adr/0001-agent-runs-on-nodes-and-locally.md) 一致，同一驱动可供本机节点和远端节点使用的结论，以 #11 验证通过为准。

## 候选对比

| 候选 | 许可证（兼容 GPL-3.0） | Windows / Linux 二进制增量（字节） | CGO | SQLite 动态库与下载 | iOS/arm64 交叉编译 | 上游维护 |
|---|---|---:|---|---|---|---|
| 纯 Go：`modernc.org/sqlite v1.64.0` | BSD-3-Clause | +4,647,936 / +5,001,216 | 驱动不需要 | SQLite 和 FTS5 随 Go 二进制；探针无需加载或下载 SQLite 动态库 | 驱动 Go 包通过；App 未验证 | 2026-12-01 发布 v1.64.0，含 SQLite 3.54.1 |
| Wasm 转 Go：`ncruces/go-sqlite3 v0.39.0` | MIT；生成的 `go-sqlite3-wasm/v6` 为 MIT-0 | +8,003,072 / +7,950,336 | 驱动不需要 | SQLite 和 FTS5 扩展在构建时链接为 Go 代码；探针无需加载或下载 SQLite 动态库 | 驱动及 FTS5 Go 包通过；App 未验证 | 2026-12-09 发布 v0.39.0，含 SQLite 3.55.0 |
| MyGo SQLite `v1.0.0-beta.9`（根模块当前版本） | MIT | +5,058,560 / +4,862,055；另带 DLL / SO，合计增量 +7,250,944 / +6,897,055 | 桌面 Go 构建不需要；iOS 桥接需要 | 桌面运行时加载 DLL / SO。普通开发构建缺库时可联网下载；`mygo build` 在构建时获取并打包，运行时禁用下载 | `CGO_ENABLED=0` 的 Go 包编译失败；官方有 Swift 和 XCFramework 路径，App 未验证 | 2026-12-09 发布 beta.9，插件含 SQLite 3.53.4 |

SQLite 引擎为公有领域。表中版本和许可证对应以下固定版本。 [SQLite 版权声明](https://www.sqlite.org/copyright.html) · [modernc.org/sqlite v1.64.0](https://pkg.go.dev/modernc.org/sqlite@v1.64.0) · [ncruces v0.39.0 发布记录](https://github.com/ncruces/go-sqlite3/releases/tag/v0.39.0) · [生成模块许可证](https://github.com/ncruces/go-sqlite3-wasm/blob/v6.8.35500/LICENSE) · [MyGo SQLite beta.9](https://github.com/egoist/mygo/tree/v1.0.0-beta.9/plugins/sqlite)

- ncruces 的默认连接执行 `CREATE VIRTUAL TABLE … USING fts5` 得到 `no such module: fts5`。通过 `driver.Open(path, fts5.Register)` 为每条连接注册上游扩展后通过同一探针。该版本已用 wasm2go 把 Wasm 转成 Go，注册操作使用随二进制交付的代码。 [ncruces 架构说明](https://github.com/ncruces/go-sqlite3/blob/v0.39.0/README.md) · [FTS5 注册实现](https://github.com/ncruces/go-sqlite3/blob/v0.39.0/ext/fts5/fts5.go)
- MyGo 桌面端通过 PureGo 加载 Zig 构建的动态库。普通开发构建从模块目录读取发布清单，已有本地库或通过 SHA-256 校验的缓存时直接加载，缺失时可从发布地址下载。官方打包路径在构建阶段获取库并使用 `mygo_nodownload`。iOS 由 Swift 封装链接 SQLite 的 XCFramework，运行时从 App 的 Frameworks 目录加载模块。将该插件作为节点存储还会让底座依赖 MyGo，与 [ADR-0007](../adr/0007-mygo-follow-latest.md) 的依赖方向冲突。 [发布清单](https://github.com/egoist/mygo/blob/v1.0.0-beta.9/plugins/sqlite/internal/sqlitecore/mygo-plugin.json) · [运行时加载](https://github.com/egoist/mygo/blob/v1.0.0-beta.9/ffi/ffi.go) · [构建时获取](https://github.com/egoist/mygo/blob/v1.0.0-beta.9/cmd/mygo/natives.go)

## 实测

Go 1.27.5，Windows/amd64 构建并原生运行，Linux/amd64 交叉编译后在 WSL Ubuntu 24.04.4 LTS 运行。三种配置均成功写入两条笔记，关库重开后读回第一条，然后用 FTS5 trigram 查询 `记忆库`，核对唯一命中的正文。

| 探针 | Windows EXE（字节） | Linux ELF（字节） | SQLite 附带文件（Windows / Linux，字节） | 两平台读写与 FTS5 |
|---|---:|---:|---:|---|
| 基线（无驱动） | 1,938,432 | 1,745,056 | 0 / 0 | — |
| modernc | 6,586,368 | 6,746,272 | 0 / 0 | 通过，SQLite 3.54.1 |
| ncruces（含 FTS5） | 9,941,504 | 9,695,392 | 0 / 0 | 通过，SQLite 3.55.0 |
| MyGo | 6,996,992 | 6,607,111 | 2,192,384 / 2,035,000 | 通过，SQLite 3.53.4 |

所有尺寸以 `CGO_ENABLED=0`、`-trimpath`、`-ldflags="-s -w"` 测量，增量以同平台无驱动探针为基线，包含探针调用路径和驱动引入的依赖。MyGo 探针使用 `mygo_nodownload`，预置发布清单中对应平台的动态库并核对 SHA-256。把 MyGo 的库路径指向缺失文件后，Windows 探针报加载失败并退出。

Linux 探针在仅有回环接口的独立网络命名空间中运行，三个配置均通过。modernc 的 Linux ELF 由 `ldd` 报告 `not a dynamic executable`，Windows PE 导入表只列出系统的 `kernel32.dll`。

iOS 测试使用 `GOOS=ios GOARCH=arm64 CGO_ENABLED=0`。构建 modernc 驱动包及 ncruces 驱动、FTS5 包均成功。MyGo 插件包在 PureGo 的 iOS CGO 检查和 MyGo 的移动桥接符号上失败。尝试链接三种配置的探针主程序时，Go 均报 `ios/arm64 requires external (cgo) linking, but cgo is not enabled`。modernc 上游支持表列出 Darwin/arm64，未列出独立的 iOS 目标。Go 包交叉编译结果仅覆盖编译阶段，三个 iOS App 均未验证。 [modernc 支持平台](https://pkg.go.dev/modernc.org/sqlite@v1.64.0)

## 复测

在 `probes/sqlite-driver/` 中执行。默认配置为 modernc，`-tags ncruces` 选择带 FTS5 的 Wasm 转 Go 方案，`-tags mygo,mygo_nodownload` 选择 MyGo，`-tags baseline` 构建体积基线。运行 MyGo 时，将校验过的 `Sqlitecore.dll` 或 `libSqlitecore.so` 与探针放在同一目录，对 `go test` 则可用环境变量 `MYGO_NATIVE_SQLITECORE` 指向该库。

```powershell
$env:CGO_ENABLED = '0'
go test -v ./...
$out = Join-Path ([IO.Path]::GetTempPath()) 'clio-sqlite-retest'
New-Item -ItemType Directory -Force -Path $out | Out-Null
$env:GOARCH = 'amd64'
$variants = [ordered]@{ baseline = 'baseline'; modernc = ''; ncruces = 'ncruces'; mygo = 'mygo,mygo_nodownload' }
foreach ($target in 'windows', 'linux') {
    $env:GOOS = $target
    $suffix = if ($target -eq 'windows') { '.exe' } else { '' }
    foreach ($name in $variants.Keys) {
        $file = Join-Path $out "$name-$target$suffix"
        $buildArgs = @('build', '-trimpath', '-ldflags=-s -w', '-o', $file)
        if ($variants[$name]) { $buildArgs += @('-tags', $variants[$name]) }
        go @buildArgs .
        if ($LASTEXITCODE -ne 0) { throw "Build failed for $name on $target" }
        Get-Item -LiteralPath $file | Select-Object Name, Length
    }
}
& (Join-Path $out 'modernc-windows.exe')
$linuxOut = wsl -d Ubuntu-24.04 -- wslpath -a $out.Replace('\', '/')
wsl -d Ubuntu-24.04 -- unshare --user --map-root-user --net "$linuxOut/modernc-linux"
```
