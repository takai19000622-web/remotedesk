# RemoteDesk 跨裝置遠端桌面

透過 **手機或電腦的瀏覽器（Web / PWA）**，輸入 9 位數裝置 ID 與密碼（或掃描 QR Code），即可從外網即時觀看並操控遠端的 **Windows 電腦**。

## 核心特色

- **跨裝置零安裝控制端（Web / PWA）**：支援 iOS Safari、Android Chrome 與桌面瀏覽器，可加入手機主畫面以全螢幕 App 模式開啟。
- **專為手機最佳化的操控體驗**：
  - 虛擬觸控板模式（單指滑動移動游標、輕點左鍵、雙指輕點右鍵、雙指上下滾輪、雙擊按住拖曳）與直接觸控模式即時切換
  - 雙指縮放與平移（Pinch-to-Zoom & Pan）
  - 懸浮修飾鍵列（`Ctrl`、`Alt`、`Win`、`Shift`、`Esc`、`Tab`、`Del`、方向鍵、`Alt+Tab`、`Win+D`、工作管理員）
  - **繁體中文 / Unicode 輸入支援**：直接以手機原生輸入法輸入中文字串，遠端 Windows 以 `KEYEVENTF_UNICODE` 精準寫入
- **雙引擎 Windows 被控端（單一 `.exe`）**：
  - **零依賴內建模式**：直接以純 Go Win32 `BitBlt` 擷取畫面，單獨執行 `remote-agent-windows-amd64.exe` 即可立即連線。
  - **高效能 H.264 模式**：偵測到同目錄或系統 PATH 中的 `ffmpeg.exe` 時，自動啟用低延遲 H.264 WebRTC 視訊軌（優先選用 `h264_nvenc` / `h264_qsv` / `h264_mf` 硬體加速，或 `libx264`）。
- **端對端加密與防暴力破解**：
  - 密碼透過 PBKDF2-SHA256 + HMAC-SHA256 挑戰-回應驗證，信令伺服器無法取得明文密碼。
  - 連續 5 次錯誤自動鎖定 60 秒；畫面與輸入全程走 WebRTC DTLS-SRTP 加密。
- **外網穿透架構**：支援 WebRTC P2P 直連，並在 4G/5G CGNAT 或嚴格防火牆下透過自架 `coturn` TURN 時效性憑證中繼。

---

## 快速開始（本機開發 / 區網測試）

### 1. 建置所有元件
```bash
make build-all
```
產出檔案位於 `dist/`：
- `dist/remotedesk-server`（信令伺服器 + 內建託管 Web PWA）
- `dist/remote-agent-windows-amd64.exe`（Windows 被控端執行檔）
- `dist/remote-agent-linux-amd64`（Linux 互動模擬桌面被控端，供開發與端對端測試）

### 2. 啟動信令與網頁伺服器
```bash
./dist/remotedesk-server --addr :8080 --static ./web/dist
```

### 3. 在 Windows 電腦啟動被控端
將 `dist/remote-agent-windows-amd64.exe` 複製到目標 Windows 電腦並執行：
```powershell
.\remote-agent-windows-amd64.exe --server wss://your-domain.com/ws --web-url https://your-domain.com
```
啟動後會於終端機顯示 **9 位數裝置 ID** 與 **一次性連線密碼**，並同時開啟本機狀態面板（預設 `http://127.0.0.1:19800`），內含 **手機掃碼直連 QR Code**、密碼重設與強制中斷連線開關。

> **啟用硬體加速 H.264（建議）**：於 Windows 執行 `winget install Gyan.FFmpeg` 或將 `ffmpeg.exe` 放在與 `remote-agent-windows-amd64.exe` 相同資料夾內，重新啟動被控端即會自動切換為 H.264 串流模式。

---

## 外網 VPS 一鍵部署（含自動 HTTPS 與 TURN 中繼）

1. 準備一台具公開 IP 的 Linux VPS，並將網域 A 記錄（如 `remote.example.com`）指向該 IP。
2. 開放防火牆埠：`80/tcp`、`443/tcp`、`3478/tcp+udp`、`49152-49252/udp`。
3. 複製並編輯環境變數：
```bash
cd deploy
cp .env.example .env
# 編輯 .env 填入 DOMAIN、PUBLIC_IP 與隨機生成的 TURN_SECRET
docker compose up -d --build
```
4. 手機或電腦打開 `https://your-domain.com` 即可從任意外網安全連線！

---

## 測試指令

```bash
make test
```
