<#
Show a one-time pairing QR code for the iPhone app on this Windows screen.

What it does:
  1. On the Headscale server: makes a single-use pre-auth key tagged
     tag:phone that expires in 1 hour, and reads server_url.
  2. On the primary brain node: issues a one-time pairing code (10 minutes)
     and reads the node's tailnet IPv4 address.
  3. Builds {"v":1,"controlURL":…,"authKey":…,"brain":"<ip>:7420","code":…},
     renders it as a PNG with the qrcode npm package (MIT) through stdin,
     opens it, and deletes the PNG after -KeepSeconds.

The key and the code are never printed and never passed on a command line.
Host names and key paths come from the parameters, never from the repo.

Example:
  .\ios\scripts\pair-qr.ps1 -Headscale root@vps.example -HeadscaleKey ~\.ssh\vps `
      -Brain admin@brain.lan -BrainKey ~\.ssh\brain
#>
param(
    [Parameter(Mandatory)] [string]$Headscale,
    [Parameter(Mandatory)] [string]$HeadscaleKey,
    [Parameter(Mandatory)] [string]$Brain,
    [Parameter(Mandatory)] [string]$BrainKey,
    [int]$HeadscaleUser = 1,
    [int]$BrainPort = 7420,
    [int]$KeepSeconds = 600
)

$ErrorActionPreference = "Stop"

function Invoke-Remote([string]$Target, [string]$Key, [string]$Command) {
    $out = & ssh -T -o BatchMode=yes -o IdentitiesOnly=yes -i $Key $Target $Command
    if ($LASTEXITCODE -ne 0) { throw "ssh $Target failed ($LASTEXITCODE)" }
    return ($out -join "`n").Trim()
}

Write-Host "==> Headscale: one-time key for tag:phone"
$controlURL = Invoke-Remote $Headscale $HeadscaleKey "sed -n 's/^server_url:[[:space:]]*//p' /etc/headscale/config.yaml"
if ($controlURL -notmatch '^https?://') { throw "could not read server_url from the Headscale config" }
$keyJson = Invoke-Remote $Headscale $HeadscaleKey "headscale preauthkeys create --user $HeadscaleUser --tags tag:phone --expiration 1h --output json"
$authKey = ($keyJson | ConvertFrom-Json).key
if (-not $authKey) { throw "Headscale returned no key" }

Write-Host "==> Brain: one-time pairing code"
$brainIp = Invoke-Remote $Brain $BrainKey "sudo -n tailscale ip -4 | head -n 1"
if ($brainIp -notmatch '^\d{1,3}(\.\d{1,3}){3}$') { throw "could not read the brain's tailnet address" }
$code = Invoke-Remote $Brain $BrainKey "sudo -n -u clio-brain clio-brain pair"
if (-not $code -or $code -match '\s') { throw "the brain did not issue a pairing code (is it the primary?)" }

$payload = [ordered]@{ v = 1; controlURL = $controlURL; authKey = $authKey; brain = "${brainIp}:$BrainPort"; code = $code } |
    ConvertTo-Json -Compress
Remove-Variable authKey, code, keyJson

$png = Join-Path ([IO.Path]::GetTempPath()) ("clio-pair-" + [guid]::NewGuid().ToString("N") + ".png")
$payload | & npx -y qrcode@1.5.4 -o $png -w 640 -m 2 | Out-Null
Remove-Variable payload
if (-not (Test-Path $png)) { throw "could not render the QR code" }

Start-Process $png
Write-Host "==> QR code is open. Scan it with the Clio app within 10 minutes."
Write-Host "    The image is deleted in $KeepSeconds seconds."
Start-Sleep -Seconds $KeepSeconds
Remove-Item -LiteralPath $png -Force -ErrorAction SilentlyContinue
Write-Host "==> QR image deleted."
