param([switch]$Silent)
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8

$Root = Split-Path -Parent $PSScriptRoot
$PidsFile = Join-Path $Root ".pids.json"

if (Test-Path $PidsFile) {
    try {
        $data = Get-Content $PidsFile -Raw | ConvertFrom-Json
        foreach ($prop in @("agent", "cloudflared", "server")) {
            $pidVal = $data.$prop
            if ($pidVal) {
                Stop-Process -Id $pidVal -Force -ErrorAction SilentlyContinue
            }
        }
    } catch {}
    Remove-Item $PidsFile -Force -ErrorAction SilentlyContinue
}

foreach ($name in @("remote-agent", "remotedesk-server", "cloudflared")) {
    Get-Process -Name $name -ErrorAction SilentlyContinue | ForEach-Object {
        try {
            if ($_.Path -and $_.Path.StartsWith($Root, [System.StringComparison]::OrdinalIgnoreCase)) {
                Stop-Process -Id $_.Id -Force -ErrorAction SilentlyContinue
            }
        } catch {}
    }
}

if (-not $Silent) {
    Write-Host "已完全停止 RemoteDesk 相關背景服務。" -ForegroundColor Green
}
