package session

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
	"github.com/remotedesk/remotedesk/agent/internal/capture"
	"github.com/remotedesk/remotedesk/agent/internal/config"
	"github.com/remotedesk/remotedesk/agent/internal/input"
	"github.com/remotedesk/remotedesk/pkg/protocol"
)

const (
	maxAuthFailures   = 5
	authLockDuration  = 60 * time.Second
	frameChunkPayload = 16384 // 16 KiB per SCTP chunk for universal browser compatibility
	frameHeaderBytes  = 12
)

// ActiveSessionInfo summarizes a connected remote client for the local dashboard.
type ActiveSessionInfo struct {
	SessionID   string    `json:"sessionId"`
	ClientAddr  string    `json:"clientAddr"`
	State       string    `json:"state"`
	VideoMode   string    `json:"videoMode"`
	ConnectedAt time.Time `json:"connectedAt"`
}

type authPending struct {
	sessionID  string
	clientAddr string
	nonce      string
	salt       string
	iterations int
	iceServers []protocol.ICEServer
	createdAt  time.Time
}

type activePeer struct {
	sessionID   string
	clientAddr  string
	connectedAt time.Time
	pc          *webrtc.PeerConnection
	controlDC   *webrtc.DataChannel
	framesDC    *webrtc.DataChannel
	videoTrack  *webrtc.TrackLocalStaticSample

	mu           sync.Mutex
	settings     capture.StreamSettings
	videoMode    string
	streamCancel context.CancelFunc
	closed       bool
}

// Manager maintains the Host Agent's connection to the Signaling Server and manages
// authenticated WebRTC remote desktop sessions.
type Manager struct {
	cfg      *config.Config
	injector input.Injector
	capturer capture.Capturer
	logger   *slog.Logger

	wsMu      sync.Mutex
	wsConn    *websocket.Conn
	connected bool
	lastErr   string

	mu            sync.Mutex
	pendingAuth   map[string]*authPending
	peers         map[string]*activePeer
	failedCount   int
	lockedUntil   time.Time
	iceServers    []protocol.ICEServer
}

// NewManager creates a new Host Agent session manager.
func NewManager(cfg *config.Config, inj input.Injector, cap capture.Capturer, logger *slog.Logger) *Manager {
	if logger == nil {
		logger = slog.Default()
	}
	return &Manager{
		cfg:         cfg,
		injector:    inj,
		capturer:    cap,
		logger:      logger,
		pendingAuth: make(map[string]*authPending),
		peers:       make(map[string]*activePeer),
	}
}

// Status returns signaling connectivity and active session snapshots.
func (m *Manager) Status() (signalingConnected bool, lastErr string, sessions []ActiveSessionInfo) {
	m.wsMu.Lock()
	signalingConnected = m.connected
	lastErr = m.lastErr
	m.wsMu.Unlock()

	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range m.peers {
		p.mu.Lock()
		mode := p.videoMode
		p.mu.Unlock()
		sessions = append(sessions, ActiveSessionInfo{
			SessionID:   p.sessionID,
			ClientAddr:  p.clientAddr,
			State:       p.pc.ConnectionState().String(),
			VideoMode:   mode,
			ConnectedAt: p.connectedAt,
		})
	}
	return signalingConnected, lastErr, sessions
}

// DisconnectAll terminates all active remote sessions (dashboard kill switch).
func (m *Manager) DisconnectAll(reason string) {
	m.mu.Lock()
	peers := make([]*activePeer, 0, len(m.peers))
	for _, p := range m.peers {
		peers = append(peers, p)
	}
	m.mu.Unlock()

	for _, p := range peers {
		m.closePeer(p.sessionID, reason)
	}
}

// Run connects to the Signaling Server and reconnects automatically until ctx is canceled.
func (m *Manager) Run(ctx context.Context) error {
	backoff := time.Second
	for {
		if ctx.Err() != nil {
			m.DisconnectAll("agent_shutdown")
			return ctx.Err()
		}

		err := m.runOnce(ctx)
		if ctx.Err() != nil {
			m.DisconnectAll("agent_shutdown")
			return ctx.Err()
		}
		m.setWSState(nil, false, errString(err))
		m.logger.Warn("signaling disconnected, retrying", "err", err, "backoff", backoff)

		select {
		case <-time.After(backoff):
			backoff = min(backoff*2, 15*time.Second)
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (m *Manager) runOnce(ctx context.Context) error {
	dialCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	conn, _, err := websocket.Dial(dialCtx, m.cfg.ServerURL, nil)
	cancel()
	if err != nil {
		return fmt.Errorf("dial signaling %s: %w", m.cfg.ServerURL, err)
	}
	conn.SetReadLimit(1 << 20)
	defer conn.Close(websocket.StatusNormalClosure, "shutdown")

	m.setWSState(conn, true, "")

	// Register this host device ID and screen info.
	regMsg, err := protocol.NewMessage(protocol.MsgRegister, "", m.cfg.DeviceID, protocol.RegisterPayload{
		DeviceID:   m.cfg.DeviceID,
		ScreenInfo: m.capturer.ScreenInfo(0),
	})
	if err != nil {
		return err
	}
	if err := m.sendSignal(ctx, regMsg); err != nil {
		return fmt.Errorf("send register: %w", err)
	}

	hbDone := make(chan struct{})
	go func() {
		ticker := time.NewTicker(25 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				_ = m.sendSignal(ctx, protocol.SignalMessage{Type: protocol.MsgHeartbeat})
			case <-hbDone:
				return
			case <-ctx.Done():
				return
			}
		}
	}()
	defer close(hbDone)

	for {
		var msg protocol.SignalMessage
		if err := wsjson.Read(ctx, conn, &msg); err != nil {
			return err
		}
		m.handleSignal(ctx, msg)
	}
}

func (m *Manager) setWSState(conn *websocket.Conn, connected bool, lastErr string) {
	m.wsMu.Lock()
	m.wsConn = conn
	m.connected = connected
	m.lastErr = lastErr
	m.wsMu.Unlock()
}

func (m *Manager) sendSignal(ctx context.Context, msg protocol.SignalMessage) error {
	m.wsMu.Lock()
	defer m.wsMu.Unlock()
	if m.wsConn == nil {
		return errors.New("signaling not connected")
	}
	wCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return wsjson.Write(wCtx, m.wsConn, msg)
}

func (m *Manager) handleSignal(ctx context.Context, msg protocol.SignalMessage) {
	switch msg.Type {
	case protocol.MsgRegistered:
		if p, err := protocol.DecodePayload[protocol.RegisteredPayload](msg); err == nil {
			m.mu.Lock()
			m.iceServers = p.ICEServers
			m.mu.Unlock()
			m.logger.Info("registered with signaling server", "deviceId", protocol.FormatDeviceID(p.DeviceID), "iceServers", len(p.ICEServers))
		}

	case protocol.MsgClientJoin:
		m.handleClientJoin(ctx, msg)

	case protocol.MsgAuthResponse:
		m.handleAuthResponse(ctx, msg)

	case protocol.MsgSDPOffer:
		m.handleSDPOffer(ctx, msg)

	case protocol.MsgICECandidate:
		m.handleICECandidate(msg)

	case protocol.MsgDisconnect:
		m.closePeer(msg.SessionID, "remote_disconnect")

	case protocol.MsgHeartbeat:
		// noop

	case protocol.MsgError:
		if p, err := protocol.DecodePayload[protocol.ErrorPayload](msg); err == nil {
			m.logger.Warn("signaling error", "code", p.Code, "msg", p.Message)
		}
	}
}

func (m *Manager) handleClientJoin(ctx context.Context, msg protocol.SignalMessage) {
	payload, err := protocol.DecodePayload[protocol.ClientJoinPayload](msg)
	if err != nil {
		return
	}
	sid := msg.SessionID
	if sid == "" {
		sid = payload.SessionID
	}

	m.mu.Lock()
	now := time.Now()
	if now.Before(m.lockedUntil) {
		retryAfter := int(time.Until(m.lockedUntil).Seconds()) + 1
		m.mu.Unlock()
		errMsg, _ := protocol.NewMessage(protocol.MsgAuthError, sid, m.cfg.DeviceID, protocol.AuthErrorPayload{
			Code:       "rate_limited",
			Message:    fmt.Sprintf("密碼錯誤次數過多，請 %d 秒後再試", retryAfter),
			RetryAfter: retryAfter,
		})
		_ = m.sendSignal(ctx, errMsg)
		return
	}

	nonce, err1 := protocol.RandomHex(protocol.NonceBytes)
	salt, err2 := protocol.RandomHex(protocol.SaltBytes)
	if err1 != nil || err2 != nil {
		m.mu.Unlock()
		return
	}
	ice := payload.ICEServers
	if len(ice) == 0 {
		ice = m.iceServers
	}
	m.pendingAuth[sid] = &authPending{
		sessionID:  sid,
		clientAddr: payload.ClientAddr,
		nonce:      nonce,
		salt:       salt,
		iterations: protocol.PBKDF2Iterations,
		iceServers: ice,
		createdAt:  now,
	}
	m.mu.Unlock()

	chal, _ := protocol.NewMessage(protocol.MsgAuthChallenge, sid, m.cfg.DeviceID, protocol.AuthChallengePayload{
		Nonce:      nonce,
		Salt:       salt,
		Iterations: protocol.PBKDF2Iterations,
	})
	_ = m.sendSignal(ctx, chal)
}

func (m *Manager) handleAuthResponse(ctx context.Context, msg protocol.SignalMessage) {
	payload, err := protocol.DecodePayload[protocol.AuthResponsePayload](msg)
	if err != nil {
		return
	}

	m.mu.Lock()
	pending, ok := m.pendingAuth[msg.SessionID]
	if ok {
		delete(m.pendingAuth, msg.SessionID)
	}
	if !ok || time.Since(pending.createdAt) > 2*time.Minute {
		m.mu.Unlock()
		errMsg, _ := protocol.NewMessage(protocol.MsgAuthError, msg.SessionID, m.cfg.DeviceID, protocol.AuthErrorPayload{
			Code:    "challenge_expired",
			Message: "驗證已逾時，請重新連線",
		})
		_ = m.sendSignal(ctx, errMsg)
		return
	}
	m.mu.Unlock()

	valid, err := protocol.VerifyAuthProof(
		m.cfg.ActivePassword(),
		pending.salt,
		pending.iterations,
		pending.nonce,
		pending.sessionID,
		payload.Proof,
	)

	if err != nil || !valid {
		m.mu.Lock()
		m.failedCount++
		remaining := maxAuthFailures - m.failedCount
		retryAfter := 0
		code := "invalid_password"
		errText := fmt.Sprintf("連線密碼錯誤（尚餘 %d 次機會）", max(remaining, 0))
		if m.failedCount >= maxAuthFailures {
			m.lockedUntil = time.Now().Add(authLockDuration)
			m.failedCount = 0
			retryAfter = int(authLockDuration.Seconds())
			code = "rate_limited"
			errText = fmt.Sprintf("密碼錯誤次數過多，已鎖定 %d 秒", retryAfter)
		}
		m.mu.Unlock()

		m.logger.Warn("authentication failed", "sessionId", pending.sessionID, "client", pending.clientAddr)
		errMsg, _ := protocol.NewMessage(protocol.MsgAuthError, pending.sessionID, m.cfg.DeviceID, protocol.AuthErrorPayload{
			Code:       code,
			Message:    errText,
			RetryAfter: retryAfter,
		})
		_ = m.sendSignal(ctx, errMsg)
		return
	}

	// Authentication succeeded! Reset failed attempt counter and prepare WebRTC PeerConnection.
	m.mu.Lock()
	m.failedCount = 0
	m.mu.Unlock()

	peer, err := m.createPeer(pending)
	if err != nil {
		m.logger.Error("failed to create webrtc peer", "err", err)
		errMsg, _ := protocol.NewMessage(protocol.MsgAuthError, pending.sessionID, m.cfg.DeviceID, protocol.AuthErrorPayload{
			Code:    "webrtc_init_failed",
			Message: "無法初始化遠端連線引擎",
		})
		_ = m.sendSignal(ctx, errMsg)
		return
	}

	m.mu.Lock()
	m.peers[pending.sessionID] = peer
	m.mu.Unlock()

	m.logger.Info("client authenticated", "sessionId", pending.sessionID, "client", pending.clientAddr, "videoMode", peer.videoMode)

	okMsg, _ := protocol.NewMessage(protocol.MsgAuthOK, pending.sessionID, m.cfg.DeviceID, protocol.AuthOKPayload{
		ICEServers: pending.iceServers,
		ScreenInfo: m.capturer.ScreenInfo(0),
	})
	_ = m.sendSignal(ctx, okMsg)
}

func (m *Manager) createPeer(pending *authPending) (*activePeer, error) {
	rtcICE := make([]webrtc.ICEServer, 0, len(pending.iceServers))
	for _, s := range pending.iceServers {
		rtcICE = append(rtcICE, webrtc.ICEServer{
			URLs:       s.URLs,
			Username:   s.Username,
			Credential: s.Credential,
		})
	}
	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{
		ICEServers: rtcICE,
	})
	if err != nil {
		return nil, err
	}

	settings := capture.DefaultStreamSettings()
	videoMode := "mjpeg"
	if m.capturer.SupportsH264() {
		videoMode = "h264"
		settings.FPS = 30
	}

	ap := &activePeer{
		sessionID:   pending.sessionID,
		clientAddr:  pending.clientAddr,
		connectedAt: time.Now(),
		pc:          pc,
		settings:    settings,
		videoMode:   videoMode,
	}

	if videoMode == "h264" {
		track, err := webrtc.NewTrackLocalStaticSample(
			webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeH264},
			"video",
			"remotedesk-screen",
		)
		if err == nil {
			if _, err := pc.AddTrack(track); err == nil {
				ap.videoTrack = track
			}
		}
	}

	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}
		init := c.ToJSON()
		msg, err := protocol.NewMessage(protocol.MsgICECandidate, ap.sessionID, m.cfg.DeviceID, protocol.ICECandidatePayload{
			Candidate:        init.Candidate,
			SDPMid:           init.SDPMid,
			SDPMLineIndex:    init.SDPMLineIndex,
			UsernameFragment: init.UsernameFragment,
		})
		if err == nil {
			_ = m.sendSignal(context.Background(), msg)
		}
	})

	pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		m.logger.Info("webrtc state changed", "sessionId", ap.sessionID, "state", state.String())
		switch state {
		case webrtc.PeerConnectionStateConnected:
			m.startStreaming(ap)
		case webrtc.PeerConnectionStateFailed, webrtc.PeerConnectionStateClosed, webrtc.PeerConnectionStateDisconnected:
			if state != webrtc.PeerConnectionStateDisconnected {
				m.closePeer(ap.sessionID, state.String())
			}
		}
	})

	pc.OnDataChannel(func(dc *webrtc.DataChannel) {
		label := dc.Label()
		m.logger.Debug("datachannel opened", "sessionId", ap.sessionID, "label", label)
		switch label {
		case "control":
			ap.mu.Lock()
			ap.controlDC = dc
			ap.mu.Unlock()
			dc.OnMessage(func(msg webrtc.DataChannelMessage) {
				m.handleControlPacket(ap, msg.Data)
			})
		case "mouse":
			dc.OnMessage(func(msg webrtc.DataChannelMessage) {
				m.handleControlPacket(ap, msg.Data)
			})
		case "frames":
			ap.mu.Lock()
			ap.framesDC = dc
			ap.mu.Unlock()
			dc.OnOpen(func() {
				ap.mu.Lock()
				mode := ap.videoMode
				ap.mu.Unlock()
				if mode == "mjpeg" {
					m.startStreaming(ap)
				}
			})
		}
	})

	return ap, nil
}

func (m *Manager) handleSDPOffer(ctx context.Context, msg protocol.SignalMessage) {
	payload, err := protocol.DecodePayload[protocol.SDPPayload](msg)
	if err != nil {
		return
	}

	m.mu.Lock()
	ap, ok := m.peers[msg.SessionID]
	m.mu.Unlock()
	if !ok {
		return
	}

	offer := webrtc.SessionDescription{
		Type: webrtc.SDPTypeOffer,
		SDP:  payload.SDP,
	}
	if err := ap.pc.SetRemoteDescription(offer); err != nil {
		m.logger.Error("set remote description failed", "err", err)
		return
	}

	answer, err := ap.pc.CreateAnswer(nil)
	if err != nil {
		m.logger.Error("create answer failed", "err", err)
		return
	}
	if err := ap.pc.SetLocalDescription(answer); err != nil {
		m.logger.Error("set local description failed", "err", err)
		return
	}

	ansMsg, _ := protocol.NewMessage(protocol.MsgSDPAnswer, ap.sessionID, m.cfg.DeviceID, protocol.SDPPayload{
		Type: answer.Type.String(),
		SDP:  answer.SDP,
	})
	_ = m.sendSignal(ctx, ansMsg)
}

func (m *Manager) handleICECandidate(msg protocol.SignalMessage) {
	payload, err := protocol.DecodePayload[protocol.ICECandidatePayload](msg)
	if err != nil || payload.Candidate == "" {
		return
	}
	m.mu.Lock()
	ap, ok := m.peers[msg.SessionID]
	m.mu.Unlock()
	if !ok {
		return
	}
	_ = ap.pc.AddICECandidate(webrtc.ICECandidateInit{
		Candidate:        payload.Candidate,
		SDPMid:           payload.SDPMid,
		SDPMLineIndex:    payload.SDPMLineIndex,
		UsernameFragment: payload.UsernameFragment,
	})
}

func (m *Manager) startStreaming(ap *activePeer) {
	ap.mu.Lock()
	if ap.closed {
		ap.mu.Unlock()
		return
	}
	if ap.streamCancel != nil {
		ap.streamCancel()
	}
	streamCtx, cancel := context.WithCancel(context.Background())
	ap.streamCancel = cancel
	settings := ap.settings
	mode := ap.videoMode
	track := ap.videoTrack
	ap.mu.Unlock()

	if mode == "h264" && track != nil && m.capturer.SupportsH264() {
		go func() {
			err := m.capturer.StartH264(streamCtx, settings, func(au []byte, dur time.Duration) {
				_ = track.WriteSample(media.Sample{
					Data:     au,
					Duration: dur,
				})
			})
			if err != nil && streamCtx.Err() == nil {
				m.logger.Warn("h264 stream failed, falling back to mjpeg datachannel", "err", err)
				ap.mu.Lock()
				ap.videoMode = "mjpeg"
				ap.mu.Unlock()
				m.sendHostInfo(ap)
				m.startStreaming(ap)
			}
		}()
		return
	}

	// MJPEG chunked DataChannel streaming loop (zero-dependency GDI or Mock Desktop).
	go m.streamMJPEG(streamCtx, ap, settings)
}

func (m *Manager) streamMJPEG(ctx context.Context, ap *activePeer, settings capture.StreamSettings) {
	fps := settings.FPS
	if fps <= 0 {
		fps = 18
	}
	interval := time.Second / time.Duration(fps)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	var frameID uint32
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			ap.mu.Lock()
			dc := ap.framesDC
			closed := ap.closed
			ap.mu.Unlock()
			if closed {
				return
			}
			if dc == nil || dc.ReadyState() != webrtc.DataChannelStateOpen {
				continue
			}
			// Backpressure: skip frame if SCTP send buffer still holds pending data.
			if dc.BufferedAmount() > 192*1024 {
				continue
			}

			jpegBytes, w, h, err := m.capturer.CaptureJPEG(settings.MonitorIndex, settings.MaxWidth, settings.Quality)
			if err != nil || len(jpegBytes) == 0 {
				continue
			}
			frameID++
			sendChunkedFrame(dc, frameID, uint16(w), uint16(h), jpegBytes)
		}
	}
}

func sendChunkedFrame(dc *webrtc.DataChannel, frameID uint32, width, height uint16, data []byte) {
	totalChunks := (len(data) + frameChunkPayload - 1) / frameChunkPayload
	if totalChunks == 0 || totalChunks > 65535 {
		return
	}
	for i := 0; i < totalChunks; i++ {
		start := i * frameChunkPayload
		end := min(start+frameChunkPayload, len(data))
		pkt := make([]byte, frameHeaderBytes+(end-start))
		binary.BigEndian.PutUint32(pkt[0:4], frameID)
		binary.BigEndian.PutUint16(pkt[4:6], uint16(i))
		binary.BigEndian.PutUint16(pkt[6:8], uint16(totalChunks))
		binary.BigEndian.PutUint16(pkt[8:10], width)
		binary.BigEndian.PutUint16(pkt[10:12], height)
		copy(pkt[frameHeaderBytes:], data[start:end])
		if err := dc.Send(pkt); err != nil {
			return
		}
	}
}

func (m *Manager) handleControlPacket(ap *activePeer, raw []byte) {
	var cmd protocol.ControlMessage
	if err := json.Unmarshal(raw, &cmd); err != nil {
		return
	}

	ap.mu.Lock()
	monIdx := ap.settings.MonitorIndex
	ap.mu.Unlock()

	switch cmd.Type {
	case protocol.CtrlMouseMove:
		_ = m.injector.MoveMouse(monIdx, cmd.X, cmd.Y)

	case protocol.CtrlMouseButton:
		_ = m.injector.MouseButton(monIdx, cmd.X, cmd.Y, cmd.Button, cmd.Down)

	case protocol.CtrlMouseWheel:
		_ = m.injector.MouseWheel(cmd.DeltaX, cmd.DeltaY)

	case protocol.CtrlKeyEvent:
		_ = m.injector.KeyEvent(cmd.Code, cmd.Down)

	case protocol.CtrlTextInput:
		_ = m.injector.TextInput(cmd.Text)

	case protocol.CtrlShortcut:
		_ = m.injector.Shortcut(cmd.Shortcut)

	case protocol.CtrlClipboardSync:
		if cmd.Text != "" {
			_ = m.injector.SetClipboard(cmd.Text)
		} else if clip, err := m.injector.GetClipboard(); err == nil {
			m.sendControl(ap, protocol.ControlMessage{
				Type: protocol.CtrlClipboardSync,
				Text: clip,
			})
		}

	case protocol.CtrlPing:
		m.sendControl(ap, protocol.ControlMessage{
			Type:      protocol.CtrlPong,
			Timestamp: cmd.Timestamp,
		})

	case protocol.CtrlStreamConfig:
		m.applyStreamConfig(ap, cmd)
	}
}

func (m *Manager) applyStreamConfig(ap *activePeer, cmd protocol.ControlMessage) {
	ap.mu.Lock()
	if cmd.MonitorIndex != nil {
		ap.settings.MonitorIndex = *cmd.MonitorIndex
	}
	if cmd.MaxWidth > 0 {
		ap.settings.MaxWidth = cmd.MaxWidth
	}
	if cmd.FPS > 0 {
		ap.settings.FPS = min(max(cmd.FPS, 5), 60)
	}
	if cmd.Quality > 0 {
		ap.settings.Quality = min(max(cmd.Quality, 30), 95)
	}
	if cmd.BitrateKbps > 0 {
		ap.settings.BitrateKbps = min(max(cmd.BitrateKbps, 300), 15000)
	}
	if cmd.VideoMode == "mjpeg" {
		ap.videoMode = "mjpeg"
	} else if cmd.VideoMode == "h264" && m.capturer.SupportsH264() && ap.videoTrack != nil {
		ap.videoMode = "h264"
	}
	ap.mu.Unlock()

	m.sendHostInfo(ap)
	m.startStreaming(ap)
}

func (m *Manager) sendHostInfo(ap *activePeer) {
	ap.mu.Lock()
	monIdx := ap.settings.MonitorIndex
	mode := ap.videoMode
	ap.mu.Unlock()

	info := m.capturer.ScreenInfo(monIdx)
	info.VideoMode = mode
	m.sendControl(ap, protocol.ControlMessage{
		Type:       protocol.CtrlHostInfo,
		ScreenInfo: &info,
	})
}

func (m *Manager) sendControl(ap *activePeer, msg protocol.ControlMessage) {
	ap.mu.Lock()
	dc := ap.controlDC
	ap.mu.Unlock()
	if dc == nil || dc.ReadyState() != webrtc.DataChannelStateOpen {
		return
	}
	if b, err := json.Marshal(msg); err == nil {
		_ = dc.SendText(string(b))
	}
}

func (m *Manager) closePeer(sessionID, reason string) {
	m.mu.Lock()
	ap, ok := m.peers[sessionID]
	if ok {
		delete(m.peers, sessionID)
	}
	delete(m.pendingAuth, sessionID)
	m.mu.Unlock()
	if !ok {
		return
	}

	ap.mu.Lock()
	if ap.closed {
		ap.mu.Unlock()
		return
	}
	ap.closed = true
	if ap.streamCancel != nil {
		ap.streamCancel()
	}
	ap.mu.Unlock()

	_ = ap.pc.Close()
	m.logger.Info("session closed", "sessionId", sessionID, "reason", reason)
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
