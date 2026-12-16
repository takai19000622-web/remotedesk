package hub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/google/uuid"
	"github.com/remotedesk/remotedesk/pkg/protocol"
	"github.com/remotedesk/remotedesk/server/internal/turn"
	"golang.org/x/time/rate"
)

// Peer represents a single connected signaling client (WebSocket or SSE fallback).
type Peer struct {
	id         string
	remoteAddr string
	writeMu    sync.Mutex
	sendFn     func(ctx context.Context, msg protocol.SignalMessage) error
	closeFn    func(reason string)

	isHost     bool
	deviceID   string
	screenInfo protocol.ScreenInfo
}

func (p *Peer) Send(ctx context.Context, msg protocol.SignalMessage) error {
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	if p.sendFn == nil {
		return errors.New("peer closed")
	}
	return p.sendFn(ctx, msg)
}

func (p *Peer) Close(reason string) {
	if p.closeFn != nil {
		p.closeFn(reason)
	}
}

// Session links a requesting Web Client with a registered Host Agent.
type Session struct {
	ID     string
	Host   *Peer
	Client *Peer
}

// Options configures the signaling Hub.
type Options struct {
	TURNConfig     turn.Config
	AllowedOrigins []string
	Logger         *slog.Logger
}

// Hub manages all active Host registrations and Client-Host signaling sessions.
type Hub struct {
	opts   Options
	logger *slog.Logger

	mu       sync.RWMutex
	hosts    map[string]*Peer    // normalized 9-digit deviceID -> Host Peer
	sessions map[string]*Session // sessionID -> Session
	peerSess map[string]map[string]struct{}
	httpPeer map[string]*Peer    // peerID -> active SSE Peer for HTTP POST ingress

	rateMu   sync.Mutex
	limiters map[string]*ipLimiter
}

type ipLimiter struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// New creates a new signaling Hub.
func New(opts Options) *Hub {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Hub{
		opts:     opts,
		logger:   logger,
		hosts:    make(map[string]*Peer),
		sessions: make(map[string]*Session),
		peerSess: make(map[string]map[string]struct{}),
		httpPeer: make(map[string]*Peer),
		limiters: make(map[string]*ipLimiter),
	}
}

// Stats returns current online host and active session counts.
func (h *Hub) Stats() (onlineHosts int, activeSessions int) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.hosts), len(h.sessions)
}

func (h *Hub) allowIP(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	h.rateMu.Lock()
	defer h.rateMu.Unlock()

	now := time.Now()
	entry, ok := h.limiters[host]
	if !ok {
		entry = &ipLimiter{
			limiter:  rate.NewLimiter(rate.Limit(5), 30),
			lastSeen: now,
		}
		h.limiters[host] = entry
	} else {
		entry.lastSeen = now
	}

	if len(h.limiters) > 1000 {
		for k, v := range h.limiters {
			if now.Sub(v.lastSeen) > 15*time.Minute {
				delete(h.limiters, k)
			}
		}
	}
	return entry.limiter.Allow()
}

// HandleWS upgrades an HTTP connection to WebSocket and processes signaling messages.
func (h *Hub) HandleWS(w http.ResponseWriter, r *http.Request) {
	clientIP := clientIPFromRequest(r)
	if !h.allowIP(clientIP) {
		http.Error(w, "too many requests", http.StatusTooManyRequests)
		return
	}

	acceptOpts := &websocket.AcceptOptions{
		InsecureSkipVerify: len(h.opts.AllowedOrigins) == 0,
		OriginPatterns:     h.opts.AllowedOrigins,
	}
	conn, err := websocket.Accept(w, r, acceptOpts)
	if err != nil {
		h.logger.Warn("websocket accept failed", "err", err, "remote", clientIP)
		return
	}
	conn.SetReadLimit(1 << 20)

	peer := &Peer{
		id:         uuid.NewString(),
		remoteAddr: clientIP,
		sendFn: func(ctx context.Context, msg protocol.SignalMessage) error {
			wCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			return wsjson.Write(wCtx, conn, msg)
		},
		closeFn: func(reason string) {
			_ = conn.Close(websocket.StatusPolicyViolation, reason)
		},
	}
	defer func() {
		h.cleanupPeer(peer)
		_ = conn.Close(websocket.StatusNormalClosure, "bye")
	}()

	ctx := r.Context()
	pingDone := make(chan struct{})
	go func() {
		ticker := time.NewTicker(25 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				pCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
				err := conn.Ping(pCtx)
				cancel()
				if err != nil {
					_ = conn.Close(websocket.StatusGoingAway, "ping timeout")
					return
				}
			case <-pingDone:
				return
			case <-ctx.Done():
				return
			}
		}
	}()
	defer close(pingDone)

	for {
		var msg protocol.SignalMessage
		if err := wsjson.Read(ctx, conn, &msg); err != nil {
			var ce websocket.CloseError
			if !errors.As(err, &ce) && !errors.Is(err, context.Canceled) {
				h.logger.Debug("ws read closed", "peer", peer.id, "err", err)
			}
			return
		}
		h.handleMessage(ctx, peer, msg)
	}
}

// HandleSSE provides an HTTP Server-Sent Events signaling transport fallback for proxies
// or corporate firewalls that block WebSocket upgrades.
func (h *Hub) HandleSSE(w http.ResponseWriter, r *http.Request) {
	clientIP := clientIPFromRequest(r)
	if !h.allowIP(clientIP) {
		http.Error(w, "too many requests", http.StatusTooManyRequests)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	peerID := uuid.NewString()
	done := make(chan struct{})
	var closeOnce sync.Once
	closePeer := func() {
		closeOnce.Do(func() { close(done) })
	}

	peer := &Peer{
		id:         peerID,
		remoteAddr: clientIP,
		sendFn: func(_ context.Context, msg protocol.SignalMessage) error {
			b, err := json.Marshal(msg)
			if err != nil {
				return err
			}
			if _, err := fmt.Fprintf(w, "event: signal\ndata: %s\n\n", b); err != nil {
				return err
			}
			flusher.Flush()
			return nil
		},
		closeFn: func(_ string) {
			closePeer()
		},
	}

	h.mu.Lock()
	h.httpPeer[peerID] = peer
	h.mu.Unlock()

	defer func() {
		h.mu.Lock()
		delete(h.httpPeer, peerID)
		h.mu.Unlock()
		h.cleanupPeer(peer)
	}()

	// Emit ready event with assigned peerId so client can POST messages to /api/signal/send.
	peer.writeMu.Lock()
	_, _ = fmt.Fprintf(w, "event: ready\ndata: {\"peerId\":%q}\n\n", peerID)
	flusher.Flush()
	peer.writeMu.Unlock()

	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-done:
			return
		case <-ticker.C:
			peer.writeMu.Lock()
			_, err := fmt.Fprint(w, ": keepalive\n\n")
			if err == nil {
				flusher.Flush()
			}
			peer.writeMu.Unlock()
			if err != nil {
				return
			}
		}
	}
}

// HandleSignalPost receives signaling messages from an active SSE peer.
func (h *Hub) HandleSignalPost(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	peerID := strings.TrimSpace(r.URL.Query().Get("peerId"))
	if peerID == "" {
		http.Error(w, "missing peerId", http.StatusBadRequest)
		return
	}

	h.mu.RLock()
	peer, ok := h.httpPeer[peerID]
	h.mu.RUnlock()
	if !ok {
		http.Error(w, "unknown peer", http.StatusNotFound)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var msg protocol.SignalMessage
	if err := json.NewDecoder(r.Body).Decode(&msg); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}

	h.handleMessage(r.Context(), peer, msg)
	w.WriteHeader(http.StatusAccepted)
}

func (h *Hub) handleMessage(ctx context.Context, peer *Peer, msg protocol.SignalMessage) {
	switch msg.Type {
	case protocol.MsgHeartbeat:
		_ = peer.Send(ctx, protocol.SignalMessage{Type: protocol.MsgHeartbeat})

	case protocol.MsgRegister:
		h.handleRegister(ctx, peer, msg)

	case protocol.MsgJoin:
		h.handleJoin(ctx, peer, msg)

	case protocol.MsgAuthChallenge, protocol.MsgAuthResponse, protocol.MsgAuthOK,
		protocol.MsgAuthError, protocol.MsgSDPOffer, protocol.MsgSDPAnswer,
		protocol.MsgICECandidate:
		h.forwardSessionMessage(ctx, peer, msg)

	case protocol.MsgDisconnect:
		h.handleDisconnect(ctx, peer, msg)

	default:
		h.sendError(ctx, peer, msg.SessionID, "unknown_type", "unsupported signaling message type")
	}
}

func (h *Hub) handleRegister(ctx context.Context, peer *Peer, msg protocol.SignalMessage) {
	payload, err := protocol.DecodePayload[protocol.RegisterPayload](msg)
	if err != nil {
		h.sendError(ctx, peer, "", "invalid_payload", "failed to decode register payload")
		return
	}
	deviceID := protocol.NormalizeDeviceID(payload.DeviceID)
	if len(deviceID) != 9 {
		h.sendError(ctx, peer, "", "invalid_device_id", "device ID must be 9 digits")
		return
	}

	h.mu.Lock()
	if prev, exists := h.hosts[deviceID]; exists && prev.id != peer.id {
		prev.Close("replaced by new host registration")
	}
	peer.isHost = true
	peer.deviceID = deviceID
	peer.screenInfo = payload.ScreenInfo
	h.hosts[deviceID] = peer
	h.mu.Unlock()

	h.logger.Info("host registered", "deviceId", deviceID, "hostname", payload.ScreenInfo.Hostname, "remote", peer.remoteAddr)

	resp, err := protocol.NewMessage(protocol.MsgRegistered, "", deviceID, protocol.RegisteredPayload{
		DeviceID:   deviceID,
		ICEServers: h.opts.TURNConfig.BuildICEServers("host-" + deviceID),
	})
	if err == nil {
		_ = peer.Send(ctx, resp)
	}
}

func (h *Hub) handleJoin(ctx context.Context, client *Peer, msg protocol.SignalMessage) {
	payload, err := protocol.DecodePayload[protocol.JoinPayload](msg)
	if err != nil {
		h.sendError(ctx, client, "", "invalid_payload", "failed to decode join payload")
		return
	}
	targetID := protocol.NormalizeDeviceID(payload.DeviceID)
	if len(targetID) != 9 {
		h.sendError(ctx, client, "", "invalid_device_id", "請輸入有效的 9 位數裝置 ID")
		return
	}

	h.mu.Lock()
	host, online := h.hosts[targetID]
	if !online {
		h.mu.Unlock()
		h.sendError(ctx, client, "", "device_offline", "目標電腦目前離線或裝置 ID 不存在")
		return
	}

	sessionID := uuid.NewString()
	sess := &Session{
		ID:     sessionID,
		Host:   host,
		Client: client,
	}
	h.sessions[sessionID] = sess
	h.addPeerSessionLocked(host.id, sessionID)
	h.addPeerSessionLocked(client.id, sessionID)
	h.mu.Unlock()

	h.logger.Info("session created", "sessionId", sessionID, "deviceId", targetID, "client", client.remoteAddr)

	joinNotice, err := protocol.NewMessage(protocol.MsgClientJoin, sessionID, targetID, protocol.ClientJoinPayload{
		SessionID:  sessionID,
		ClientAddr: client.remoteAddr,
		ICEServers: h.opts.TURNConfig.BuildICEServers("sess-" + sessionID),
	})
	if err != nil {
		return
	}
	if err := host.Send(ctx, joinNotice); err != nil {
		h.removeSession(sessionID)
		h.sendError(ctx, client, sessionID, "host_unreachable", "無法通知遠端電腦，請稍後再試")
	}
}

func (h *Hub) forwardSessionMessage(ctx context.Context, sender *Peer, msg protocol.SignalMessage) {
	if msg.SessionID == "" {
		h.sendError(ctx, sender, "", "missing_session", "sessionId is required")
		return
	}

	h.mu.RLock()
	sess, ok := h.sessions[msg.SessionID]
	h.mu.RUnlock()
	if !ok {
		h.sendError(ctx, sender, msg.SessionID, "session_not_found", "連線工作階段已結束")
		return
	}

	var target *Peer
	switch sender.id {
	case sess.Host.id:
		target = sess.Client
	case sess.Client.id:
		target = sess.Host
	default:
		h.sendError(ctx, sender, msg.SessionID, "forbidden", "not a participant of this session")
		return
	}

	if msg.Type == protocol.MsgAuthOK && sender.id == sess.Host.id {
		if okPayload, err := protocol.DecodePayload[protocol.AuthOKPayload](msg); err == nil {
			if len(okPayload.ICEServers) == 0 {
				okPayload.ICEServers = h.opts.TURNConfig.BuildICEServers("client-" + sess.ID)
				if b, err := json.Marshal(okPayload); err == nil {
					msg.Payload = b
				}
			}
		}
	}

	if err := target.Send(ctx, msg); err != nil {
		h.logger.Debug("forward failed", "sessionId", msg.SessionID, "type", msg.Type, "err", err)
	}

	if msg.Type == protocol.MsgAuthError {
		h.removeSession(msg.SessionID)
	}
}

func (h *Hub) handleDisconnect(ctx context.Context, sender *Peer, msg protocol.SignalMessage) {
	if msg.SessionID == "" {
		return
	}
	sess := h.removeSession(msg.SessionID)
	if sess == nil {
		return
	}
	var other *Peer
	if sender.id == sess.Host.id {
		other = sess.Client
	} else if sender.id == sess.Client.id {
		other = sess.Host
	}
	if other != nil {
		_ = other.Send(ctx, msg)
	}
}

func (h *Hub) cleanupPeer(peer *Peer) {
	h.mu.Lock()
	if peer.isHost && peer.deviceID != "" {
		if current, ok := h.hosts[peer.deviceID]; ok && current.id == peer.id {
			delete(h.hosts, peer.deviceID)
			h.logger.Info("host disconnected", "deviceId", peer.deviceID)
		}
	}

	var orphaned []*Session
	if sessSet, ok := h.peerSess[peer.id]; ok {
		for sid := range sessSet {
			if sess, exists := h.sessions[sid]; exists {
				orphaned = append(orphaned, sess)
				delete(h.sessions, sid)
				if otherID := otherPeerID(sess, peer.id); otherID != "" {
					if m, ok := h.peerSess[otherID]; ok {
						delete(m, sid)
					}
				}
			}
		}
		delete(h.peerSess, peer.id)
	}
	h.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for _, sess := range orphaned {
		other := sess.Host
		reason := "client_disconnected"
		if peer.id == sess.Host.id {
			other = sess.Client
			reason = "host_disconnected"
		}
		if other != nil {
			disc, err := protocol.NewMessage(protocol.MsgDisconnect, sess.ID, peer.deviceID, protocol.DisconnectPayload{
				Reason: reason,
			})
			if err == nil {
				_ = other.Send(ctx, disc)
			}
		}
	}
}

func (h *Hub) addPeerSessionLocked(peerID, sessionID string) {
	if h.peerSess[peerID] == nil {
		h.peerSess[peerID] = make(map[string]struct{})
	}
	h.peerSess[peerID][sessionID] = struct{}{}
}

func (h *Hub) removeSession(sessionID string) *Session {
	h.mu.Lock()
	defer h.mu.Unlock()
	sess, ok := h.sessions[sessionID]
	if !ok {
		return nil
	}
	delete(h.sessions, sessionID)
	if m, ok := h.peerSess[sess.Host.id]; ok {
		delete(m, sessionID)
	}
	if m, ok := h.peerSess[sess.Client.id]; ok {
		delete(m, sessionID)
	}
	return sess
}

func otherPeerID(sess *Session, peerID string) string {
	if sess.Host != nil && sess.Host.id != peerID {
		return sess.Host.id
	}
	if sess.Client != nil && sess.Client.id != peerID {
		return sess.Client.id
	}
	return ""
}

func (h *Hub) sendError(ctx context.Context, peer *Peer, sessionID, code, message string) {
	errMsg, err := protocol.NewMessage(protocol.MsgError, sessionID, "", protocol.ErrorPayload{
		Code:    code,
		Message: message,
	})
	if err == nil {
		_ = peer.Send(ctx, errMsg)
	}
}

func clientIPFromRequest(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		if ip := strings.TrimSpace(parts[0]); ip != "" {
			return ip
		}
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		return xri
	}
	return r.RemoteAddr
}
