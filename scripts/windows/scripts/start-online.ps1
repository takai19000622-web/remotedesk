$ErrorActionPreference = "Stop"
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8

$Root = Split-Path -Parent $PSScriptRoot
Set-Location $Root

Write-Host ""
Write-Host "======================================================" -ForegroundColor Cyan
Write-Host "  RemoteDesk 外網連線一鍵啟動（Cloudflare Tunnel）" -ForegroundColor Cyan
Write-Host "======================================================" -ForegroundColor Cyan
Write-Host ""

# 1. Stop any previously running instances cleanly
& "$PSScriptRoot\stop.ps1" -Silent

# 2. Ensure cloudflared.exe exists (download official Cloudflare release if missing)
$Cloudflared = Join-Path $Root "cloudflared.exe"
if (-not (Test-Path $Cloudflared)) {
    $cmd = Get-Command cloudflared -ErrorAction SilentlyContinue
    if ($cmd) {
        $Cloudflared = $cmd.Source
    } else {
        Write-Host "[1/4] 首次使用：正在自動下載 Cloudflare Tunnel 官方工具..." -ForegroundColor Yellow
        $dlUrl = "https://github.com/cloudflare/cloudflared/releases/latest/download/cloudflared-windows-amd64.exe"
        try {
            [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
            Invoke-WebRequest -Uri $dlUrl -OutFile $Cloudflared -UseBasicParsing
            Write-Host "      下載完成！" -ForegroundColor Green
        } catch {
            Write-Host "      自動下載失敗：$($_.Exception.Message)" -ForegroundColor Red
            Write-Host "      請手動下載並放到此資料夾命名為 cloudflared.exe：" -ForegroundColor Yellow
            Write-Host "      $dlUrl" -ForegroundColor White
            exit 1
        }
    }
}

$ServerExe = Join-Path $Root "remotedesk-server.exe"
$AgentExe  = Join-Path $Root "remote-agent.exe"
$WebDist   = Join-Path $Root "web\dist"
$CfLog     = Join-Path $Root "cloudflared.log"
$PidsFile  = Join-Path $Root ".pids.json"

if (-not (Test-Path $ServerExe) -or -not (Test-Path $AgentExe)) {
    Write-Host "找不到 remotedesk-server.exe 或 remote-agent.exe，請確認完整解壓縮整個資料夾。" -ForegroundColor Red
    exit 1
}

# 3. Start local signaling + Web PWA server
Write-Host "[2/4] 正在啟動本機信令與網頁伺服器..." -ForegroundColor Yellow
$serverProc = Start-Process -FilePath $ServerExe -ArgumentList "--addr", "127.0.0.1:8080", "--static", $WebDist -WorkingDirectory $Root -WindowStyle Hidden -PassThru
Start-Sleep -Milliseconds 700

# 4. Start Cloudflare Quick Tunnel and capture the public https://*.trycloudflare.com URL
if (Test-Path $CfLog) { Remove-Item $CfLog -Force -ErrorAction SilentlyContinue }
Write-Host "[3/4] 正在建立免費安全外網通道（約需 5-10 秒）..." -ForegroundColor Yellow
$cfProc = Start-Process -FilePath $Cloudflared -ArgumentList "tunnel", "--url", "http://127.0.0.1:8080", "--no-autoupdate", "--logfile", $CfLog -WorkingDirectory $Root -WindowStyle Hidden -PassThru

$tunnelUrl = $null
for ($i = 0; $i -lt 45; $i++) {
    Start-Sleep -Milliseconds 500
    if (Test-Path $CfLog) {
        $raw = Get-Content $CfLog -Raw -ErrorAction SilentlyContinue
        if ($raw -match "https://[a-z0-9-]+\.trycloudflare\.com") {
            $tunnelUrl = $Matches[0]
            break
        }
    }
}

if (-not $tunnelUrl) {
    Write-Host "建立外網通道逾時，請檢查電腦網路連線或查看 cloudflared.log。" -ForegroundColor Red
    & "$PSScriptRoot\stop.ps1" -Silent
    exit 1
}

# 5. Start Windows Host Agent pointing its QR Code / Web URL to the live Cloudflare URL
Write-Host "[4/4] 正在啟動 Windows 被控端服務..." -ForegroundColor Yellow
$agentProc = Start-Process -FilePath $AgentExe -ArgumentList "--server", "ws://127.0.0.1:8080/ws", "--web-url", $tunnelUrl, "--dashboard", "127.0.0.1:19800" -WorkingDirectory $Root -WindowStyle Hidden -PassThru

@{
    server = $serverProc.Id
    cloudflared = $cfProc.Id
    agent = $agentProc.Id
    tunnelUrl = $tunnelUrl
} | ConvertTo-Json | Set-Content -Path $PidsFile -Encoding UTF8

# Wait for local dashboard status API
$status = $null
for ($i = 0; $i -lt 20; $i++) {
    Start-Sleep -Milliseconds 400
    try {
        $status = Invoke-RestMethod -Uri "http://127.0.0.1:19800/api/status" -TimeoutSec 2
        if ($status) { break }
    } catch {}
}

Write-Host ""
Write-Host "======================================================" -ForegroundColor Green
Write-Host "  啟動成功！現在可用手機或另一台電腦連線到這台電腦：" -ForegroundColor Green
Write-Host "======================================================" -ForegroundColor Green
if ($status) {
    Write-Host "  外網連線網址 : $($status.connectUrl)" -ForegroundColor Cyan
    Write-Host "  裝置 ID      : $($status.formattedDeviceId)" -ForegroundColor White
    Write-Host "  本次連線密碼 : $($status.password)" -ForegroundColor Yellow
} else {
    Write-Host "  外網連線網址 : $tunnelUrl" -ForegroundColor Cyan
}
Write-Host "  本機 QR 面板 : http://127.0.0.1:19800" -ForegroundColor Gray
Write-Host "======================================================" -ForegroundColor Green
Write-Host ""
Write-Host "提示：" -ForegroundColor White
Write-Host "  - 手機連線：直接掃描瀏覽器打開的 QR Code，輸入密碼即可控制！" -ForegroundColor Gray
Write-Host "  - 電腦連線：在另一台電腦瀏覽器貼上「外網連線網址」，輸入密碼即可！" -ForegroundColor Gray
Write-Host "  - 停止服務：隨時雙擊 Stop-RemoteDesk.bat 即可完全關閉。" -ForegroundColor Gray
Write-Host ""

Start-Process "http://127.0.0.1:19800"
Write-Host "按 Enter 鍵可關閉此說明視窗（遠端服務會在背景繼續運作）..." -ForegroundColor DarkGray
Read-Host | Out-Null
