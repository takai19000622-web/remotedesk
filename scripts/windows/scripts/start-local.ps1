$ErrorActionPreference = "Stop"
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8

$Root = Split-Path -Parent $PSScriptRoot
Set-Location $Root

Write-Host ""
Write-Host "======================================================" -ForegroundColor Cyan
Write-Host "  RemoteDesk 本機快速測試模式" -ForegroundColor Cyan
Write-Host "======================================================" -ForegroundColor Cyan
Write-Host ""

& "$PSScriptRoot\stop.ps1" -Silent

$ServerExe = Join-Path $Root "remotedesk-server.exe"
$AgentExe  = Join-Path $Root "remote-agent.exe"
$WebDist   = Join-Path $Root "web\dist"
$PidsFile  = Join-Path $Root ".pids.json"

Write-Host "[1/2] 啟動本機伺服器..." -ForegroundColor Yellow
$serverProc = Start-Process -FilePath $ServerExe -ArgumentList "--addr", "127.0.0.1:8080", "--static", $WebDist -WorkingDirectory $Root -WindowStyle Hidden -PassThru
Start-Sleep -Milliseconds 600

Write-Host "[2/2] 啟動被控端服務..." -ForegroundColor Yellow
$agentProc = Start-Process -FilePath $AgentExe -ArgumentList "--server", "ws://127.0.0.1:8080/ws", "--web-url", "http://127.0.0.1:8080", "--dashboard", "127.0.0.1:19800" -WorkingDirectory $Root -WindowStyle Hidden -PassThru

@{
    server = $serverProc.Id
    agent = $agentProc.Id
} | ConvertTo-Json | Set-Content -Path $PidsFile -Encoding UTF8

Start-Sleep -Milliseconds 1200
Start-Process "http://127.0.0.1:19800"
Start-Process "http://127.0.0.1:8080"

Write-Host ""
Write-Host "本機測試已啟動！已自動開啟狀態面板 (19800) 與控制網頁 (8080)。" -ForegroundColor Green
Write-Host "要關閉服務請雙擊 Stop-RemoteDesk.bat。" -ForegroundColor Gray
Write-Host ""
Write-Host "按 Enter 鍵可關閉此視窗（服務會在背景繼續運作）..." -ForegroundColor DarkGray
Read-Host | Out-Null
