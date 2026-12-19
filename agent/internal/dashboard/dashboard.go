package dashboard

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strings"

	"github.com/remotedesk/remotedesk/agent/internal/config"
	"github.com/remotedesk/remotedesk/agent/internal/session"
	"github.com/remotedesk/remotedesk/pkg/protocol"
	qrcode "github.com/skip2/go-qrcode"
)

// Server exposes a localhost-only dashboard showing Device ID, password, QR Code,
// active remote connections, and a kill switch.
type Server struct {
	cfg           *config.Config
	manager       *session.Manager
	mockStateFunc func() any
}

// New creates a new local dashboard server.
func New(cfg *config.Config, mgr *session.Manager, mockStateFunc func() any) *Server {
	return &Server{
		cfg:           cfg,
		manager:       mgr,
		mockStateFunc: mockStateFunc,
	}
}

func (s *Server) connectURL() string {
	base := strings.TrimRight(s.cfg.WebURL, "/")
	if base == "" {
		// Derive HTTP URL from WebSocket signaling URL
		u, err := url.Parse(s.cfg.ServerURL)
		if err == nil {
			scheme := "http"
			if u.Scheme == "wss" {
				scheme = "https"
			}
			base = fmt.Sprintf("%s://%s", scheme, u.Host)
		} else {
			base = "http://127.0.0.1:8080"
		}
	}
	return fmt.Sprintf("%s/?id=%s", base, url.QueryEscape(s.cfg.DeviceID))
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/api/status", s.handleStatus)
	mux.HandleFunc("/api/regenerate-password", s.handleRegenPassword)
	mux.HandleFunc("/api/disconnect-all", s.handleDisconnectAll)
	mux.HandleFunc("/api/mock-state", s.handleMockState)
	return mux
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	connected, lastErr, sessions := s.manager.Status()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"deviceId":           s.cfg.DeviceID,
		"formattedDeviceId":  protocol.FormatDeviceID(s.cfg.DeviceID),
		"password":           s.cfg.ActivePassword(),
		"connectUrl":         s.connectURL(),
		"signalingConnected": connected,
		"lastError":          lastErr,
		"sessions":           sessions,
	})
}

func (s *Server) handleMockState(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if s.mockStateFunc == nil {
		_ = json.NewEncoder(w).Encode(map[string]any{"mock": false})
		return
	}
	_ = json.NewEncoder(w).Encode(s.mockStateFunc())
}

func (s *Server) handleRegenPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	pw, err := s.cfg.RegenerateSessionPassword()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"password": pw})
}

func (s *Server) handleDisconnectAll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.manager.DisconnectAll("disconnected_by_host")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	connected, lastErr, sessions := s.manager.Status()
	connURL := s.connectURL()
	qrDataURI := ""
	if png, err := qrcode.Encode(connURL, qrcode.Medium, 220); err == nil {
		qrDataURI = "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
	}

	data := map[string]any{
		"DeviceID":   protocol.FormatDeviceID(s.cfg.DeviceID),
		"Password":   s.cfg.ActivePassword(),
		"ConnectURL": connURL,
		"QRDataURI":  template.URL(qrDataURI),
		"Connected":  connected,
		"LastError":  lastErr,
		"Sessions":   sessions,
		"ServerURL":  s.cfg.ServerURL,
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = dashboardTmpl.Execute(w, data)
}

var dashboardTmpl = template.Must(template.New("dash").Parse(`<!doctype html>
<html lang="zh-Hant">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1" />
<title>RemoteDesk 本機狀態面板</title>
<style>
  body { margin:0; font-family: system-ui, -apple-system, sans-serif; background:#0b1120; color:#e2e8f0; display:flex; justify-content:center; padding:24px; }
  .card { width:100%; max-width:560px; background:#111827; border:1px solid #1f2937; border-radius:16px; padding:24px; box-shadow:0 20px 50px rgba(0,0,0,.45); }
  h1 { margin:0 0 6px; font-size:22px; color:#38bdf8; }
  .sub { color:#94a3b8; font-size:13px; margin-bottom:20px; }
  .badge { display:inline-block; padding:4px 10px; border-radius:999px; font-size:12px; font-weight:600; }
  .ok { background:#064e3b; color:#6ee7b7; }
  .bad { background:#7f1d1d; color:#fca5a5; }
  .grid { display:grid; grid-template-columns:1fr auto; gap:20px; align-items:center; background:#0f172a; padding:18px; border-radius:12px; border:1px solid #1e293b; }
  .label { font-size:12px; color:#94a3b8; text-transform:uppercase; letter-spacing:.05em; }
  .val { font-size:28px; font-weight:700; letter-spacing:2px; color:#f8fafc; margin:4px 0 14px; font-family:ui-monospace, monospace; }
  .qr { background:#fff; padding:8px; border-radius:10px; width:150px; height:150px; }
  .actions { display:flex; gap:10px; margin-top:16px; flex-wrap:wrap; }
  button { cursor:pointer; border:0; border-radius:10px; padding:10px 14px; font-weight:600; font-size:13px; }
  .btn-primary { background:#0284c7; color:#fff; }
  .btn-danger { background:#dc2626; color:#fff; }
  .btn-ghost { background:#1e293b; color:#e2e8f0; }
  .sessions { margin-top:20px; padding-top:16px; border-top:1px solid #1f2937; }
  .sess-item { display:flex; justify-content:space-between; background:#0f172a; padding:10px 12px; border-radius:8px; margin-top:8px; font-size:13px; }
</style>
</head>
<body>
<div class="card">
  <div style="display:flex;justify-content:space-between;align-items:center;">
    <h1>RemoteDesk 被控端</h1>
    {{if .Connected}}<span class="badge ok">信令已連線</span>{{else}}<span class="badge bad">信令重連中</span>{{end}}
  </div>
  <div class="sub">伺服器：{{.ServerURL}} {{if .LastError}}（{{.LastError}}）{{end}}</div>
  <div class="grid">
    <div>
      <div class="label">裝置 ID</div>
      <div class="val" id="device-id">{{.DeviceID}}</div>
      <div class="label">一次性連線密碼</div>
      <div class="val" id="password">{{.Password}}</div>
    </div>
    {{if .QRDataURI}}<img class="qr" src="{{.QRDataURI}}" alt="掃描連線 QR Code" />{{end}}
  </div>
  <div style="margin-top:14px;background:#0f172a;border:1px solid #1e293b;border-radius:10px;padding:12px 14px;">
    <div class="label">遠端連線網址（手機掃 QR Code，或在另一台電腦瀏覽器打開）</div>
    <div id="connect-url" style="margin-top:6px;font-family:ui-monospace,monospace;font-size:13px;color:#38bdf8;word-break:break-all;user-select:all;">{{.ConnectURL}}</div>
  </div>
  <div class="actions">
    <button class="btn-primary" onclick="regen()">重新產生密碼</button>
    <button class="btn-ghost" id="copy-btn" onclick="copyLink()">複製連線網址</button>
    <button class="btn-danger" onclick="killAll()">中斷全部遠端連線</button>
  </div>
  <div class="sessions">
    <div class="label">目前連線工作階段 ({{len .Sessions}})</div>
    {{range .Sessions}}
      <div class="sess-item">
        <span>{{.ClientAddr}} ({{.VideoMode}})</span>
        <span>{{.State}}</span>
      </div>
    {{else}}
      <div style="color:#64748b;font-size:13px;margin-top:8px;">目前無外部裝置連線</div>
    {{end}}
  </div>
</div>
<script>
async function regen(){
  const r = await fetch('/api/regenerate-password', {method:'POST'});
  const d = await r.json();
  document.getElementById('password').textContent = d.password;
}
function copyLink(){
  const url = document.getElementById('connect-url').textContent;
  navigator.clipboard?.writeText(url).then(() => {
    const btn = document.getElementById('copy-btn');
    btn.textContent = '已複製網址！';
    setTimeout(() => { btn.textContent = '複製連線網址'; }, 1800);
  });
}
async function killAll(){
  await fetch('/api/disconnect-all', {method:'POST'});
  location.reload();
}
</script>
</body>
</html>`))
