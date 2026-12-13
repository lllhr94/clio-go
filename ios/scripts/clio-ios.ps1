<#
.SYNOPSIS
  Build, test, sign, install and screenshot the Clio iPhone app from Windows,
  using the clio-ios-nvme WSL toolchain. Reuses the tools and the signing and
  install scripts in E:\AI\开发环境 without changing them.
.EXAMPLE
  .\ios\scripts\clio-ios.ps1 test          # ClioCore unit tests (Linux Swift)
  .\ios\scripts\clio-ios.ps1 check         # unit tests + xcodegen
  .\ios\scripts\clio-ios.ps1 build         # device build, unsigned IPA
  .\ios\scripts\clio-ios.ps1 test-build    # simulator build-for-testing
  .\ios\scripts\clio-ios.ps1 device -Shots "chat,sidebar,memory,settings"
  .\ios\scripts\clio-ios.ps1 screen
#>
param(
    [Parameter(Position = 0)]
    [ValidateSet("test", "check", "libtailscale", "build", "test-build", "sign", "device", "shot", "screen")]
    [string]$Action = "build",

    [ValidateSet("Debug", "Release")]
    [string]$Config = "Debug",

    [string]$Shots = "chat,chat-stream,sidebar,memory,settings,pair",

    [double]$ShotDelay = 3.0,

    [string]$OutDir = ""
)

$ErrorActionPreference = "Stop"

# Defaults; override in ios/scripts/local.ps1 (not committed, see local.example.ps1).
$Distro = "clio-ios-nvme"
$DistroUser = "lab"
$DevEnv = "E:\AI\开发环境"
$BundleId = ""   # empty: iphone_ctl.py reads it from the provisioning profile
$Udid = ""       # empty: first iPhone on USB
$DefaultOutDir = Join-Path $env:LOCALAPPDATA "clio-v2\shots"

$local = Join-Path $PSScriptRoot "local.ps1"
if (Test-Path $local) { . $local }
if (-not $OutDir) { $OutDir = $DefaultOutDir }

$IosDir = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
$Python = Join-Path $DevEnv "device-venv\Scripts\python.exe"
$IphoneCtl = Join-Path $DevEnv "scripts\iphone_ctl.py"

function ConvertTo-WslPath([string]$WinPath) {
    $full = (Resolve-Path -LiteralPath $WinPath).Path -replace '\\', '/'
    if ($full -match '^([A-Za-z]):/(.*)$') { return "/mnt/$($Matches[1].ToLower())/$($Matches[2])" }
    throw "unsupported path: $WinPath"
}

function Invoke-Wsl([string]$Command) {
    $lf = $Command -replace "`r`n", "`n"
    $b64 = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($lf))
    wsl -d $Distro -u $DistroUser -- bash -c "echo $b64 | base64 -d | bash"
    if ($LASTEXITCODE -ne 0) { throw "WSL step failed ($LASTEXITCODE)" }
}

function Invoke-Script([string]$Name, [string]$Arguments = "") {
    $src = ConvertTo-WslPath $IosDir
    # Strip CR in case the checkout has Windows line endings.
    Invoke-Wsl "tmp=`$(mktemp -d); for f in '$src'/scripts/wsl/*.sh; do tr -d '\r' < `"`$f`" > `"`$tmp/`$(basename `"`$f`")`"; done; LIBTAILSCALE_SCRIPT=`"`$tmp/build-libtailscale.sh`" bash `"`$tmp/$Name`" $Arguments; rc=`$?; rm -rf `"`$tmp`"; exit `$rc"
}

function Invoke-IphoneCtl([string[]]$CtlArgs) {
    $all = @($IphoneCtl)
    if ($Udid) { $all += @("--udid", $Udid) }
    $all += $CtlArgs
    & $Python @all
    if ($LASTEXITCODE -ne 0) {
        throw "iphone_ctl failed ($LASTEXITCODE). A locked phone makes install and launch fail: unlock it and run again."
    }
}

function Get-SignedIpa {
    $src = ConvertTo-WslPath $IosDir
    $out = Invoke-Script "sign.sh" $Config | Out-String
    $line = ($out -split "`n" | Where-Object { $_ -like "SIGNED_IPA=*" } | Select-Object -Last 1)
    if (-not $line) { throw "signing failed" }
    $wsl = $line.Substring(11).Trim()
    if ($wsl -match '^/mnt/([a-z])/(.*)$') { return "$($Matches[1].ToUpper()):\$($Matches[2] -replace '/', '\')" }
    throw "unexpected IPA path: $wsl"
}

function Invoke-Shots {
    New-Item -ItemType Directory -Force $OutDir | Out-Null
    $a = @("shot", "--shots", $Shots, "--out-dir", $OutDir, "--delay", "$ShotDelay")
    if ($BundleId) { $a += @("--bundle-id", $BundleId) }
    Invoke-IphoneCtl $a
    Write-Host "==> screenshots in $OutDir (personal data: look, do not commit)"
}

$src = ConvertTo-WslPath $IosDir
switch ($Action) {
    "test" { Invoke-Script "test-core.sh" "'$src'" }
    "check" {
        Invoke-Script "test-core.sh" "'$src'"
        Invoke-Script "build-app.sh" "--src '$src' --mode check"
    }
    "libtailscale" { Invoke-Script "build-libtailscale.sh" }
    "build" { Invoke-Script "build-app.sh" "--src '$src' --mode build --config $Config" }
    "test-build" { Invoke-Script "build-app.sh" "--src '$src' --mode test-build" }
    "sign" { Write-Host "==> $(Get-SignedIpa)" }
    "device" {
        Invoke-Script "build-app.sh" "--src '$src' --mode build --config $Config"
        $ipa = Get-SignedIpa
        $a = @("install", $ipa)
        if ($BundleId) { $a += @("--bundle-id", $BundleId) }
        Invoke-IphoneCtl $a
        Invoke-Shots
    }
    "shot" { Invoke-Shots }
    "screen" {
        New-Item -ItemType Directory -Force $OutDir | Out-Null
        Invoke-IphoneCtl @("screen", (Join-Path $OutDir "screen-now.png"))
    }
}
