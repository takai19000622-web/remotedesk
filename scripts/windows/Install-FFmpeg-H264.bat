@echo off
echo Installing FFmpeg via Windows Package Manager (winget) for 30-60 FPS H.264 streaming...
winget install -e --id Gyan.FFmpeg --accept-source-agreements --accept-package-agreements
echo.
echo Done! Please restart Start-Online-Cloudflare.bat to activate H.264 hardware streaming.
pause
