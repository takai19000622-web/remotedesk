package session_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/pion/webrtc/v4"
	"github.com/remotedesk/remotedesk/agent/internal/capture"
	"github.com/remotedesk/remotedesk/agent/internal/config"
	"github.com/remotedesk/remotedesk/agent/internal/input"
	"github.com/remotedesk/remotedesk/agent/internal/session"
	"github.com/remotedesk/remotedesk/pkg/protocol"
)

// miniRelay is a minimal in-process WebSocket signaling relay for self-contained WebRTC E2E tests.
type miniRelay struct {
	mu      sync.Mutex
	host    *websocket.Conn
	clients map[string]*websocket.Conn
}

func (r *miniRelay) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	conn, err := websocket.Accept(w, req, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	defer conn.Close(websocket.StatusNormalClosure, "")
	ctx := req.Context()
	for {
		var msg protocol.SignalMessage
		if err := wsjson.Read(ctx, conn, &msg); err != nil {
			return
		}
		r.mu.Lock()
		switch msg.Type {
		case protocol.MsgRegister:
			r.host = conn
			resp, _ := protocol.NewMessage(protocol.MsgRegistered, "", msg.DeviceID, protocol.RegisteredPayload{DeviceID: msg.DeviceID})
			_ = wsjson.Write(ctx, conn, resp)
		case protocol.MsgJoin:
			sid := msg.SessionID
			if sid == "" {
				sid = "test-sess-" + time.Now().Format("150405.000000")
			}
			r.clients[sid] = conn
			if r.host != nil {
				notice, _ := protocol.NewMessage(protocol.MsgClientJoin, sid, "482910374", protocol.ClientJoinPayload{SessionID: sid})
				_ = wsjson.Write(ctx, r.host, notice)
			}
		default:
			if conn == r.host {
				if c, ok := r.clients[msg.SessionID]; ok {
					_ = wsjson.Write(ctx, c, msg)
				}
			} else if r.host != nil {
				_ = wsjson.Write(ctx, r.host, msg)
			}
		}
		r.mu.Unlock()
	}
}

func TestAgentWebRTCEndToEnd(t *testing.T) {
	relay := &miniRelay{clients: make(map[string]*websocket.Conn)}
	srv := httptest.NewServer(relay)
	defer srv.Close()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")

	cfg := &config.Config{
		DeviceID:      "482910374",
		ServerURL:     wsURL,
		PreferredMode: "auto",
	}
	_ = cfg.SetPassword("DemoPass88", false)

	inj := input.NewMockInjector()
	capEngine := capture.NewPlatformCapturer(inj, "auto")
	mgr := session.NewManager(cfg, inj, capEngine, nil)

	agentCtx, agentCancel := context.WithCancel(context.Background())
	defer agentCancel()
	go func() { _ = mgr.Run(agentCtx) }()

	// Wait for host to register
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		connected, _, _ := mgr.Status()
		if connected {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	// 1. Verify wrong password is rejected
	{
		cConn, _, err := websocket.Dial(ctx, wsURL, nil)
		if err != nil {
			t.Fatalf("dial failed: %v", err)
		}
		defer cConn.Close(websocket.StatusNormalClosure, "")

		joinMsg, _ := protocol.NewMessage(protocol.MsgJoin, "sess-bad", "", protocol.JoinPayload{DeviceID: "482910374"})
		_ = wsjson.Write(ctx, cConn, joinMsg)

		var chalMsg protocol.SignalMessage
		if err := wsjson.Read(ctx, cConn, &chalMsg); err != nil {
			t.Fatalf("read challenge failed: %v", err)
		}
		chal, _ := protocol.DecodePayload[protocol.AuthChallengePayload](chalMsg)
		key, _ := protocol.DeriveKey("WrongPassword", chal.Salt, chal.Iterations)
		proof := protocol.ComputeAuthProof(key, chal.Nonce, chalMsg.SessionID)
		resp, _ := protocol.NewMessage(protocol.MsgAuthResponse, chalMsg.SessionID, "", protocol.AuthResponsePayload{Proof: proof})
		_ = wsjson.Write(ctx, cConn, resp)

		var result protocol.SignalMessage
		if err := wsjson.Read(ctx, cConn, &result); err != nil {
			t.Fatalf("read auth error failed: %v", err)
		}
		if result.Type != protocol.MsgAuthError {
			t.Fatalf("expected auth_error for wrong password, got %s", result.Type)
		}
	}

	// 2. Verify valid password -> WebRTC P2P -> live JPEG frame -> mouse click + Traditional Chinese Unicode input
	cConn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("dial failed: %v", err)
	}
	defer cConn.Close(websocket.StatusNormalClosure, "")

	joinMsg, _ := protocol.NewMessage(protocol.MsgJoin, "sess-good", "", protocol.JoinPayload{DeviceID: "482910374"})
	_ = wsjson.Write(ctx, cConn, joinMsg)

	var chalMsg protocol.SignalMessage
	if err := wsjson.Read(ctx, cConn, &chalMsg); err != nil {
		t.Fatalf("read challenge failed: %v", err)
	}
	chal, _ := protocol.DecodePayload[protocol.AuthChallengePayload](chalMsg)
	key, _ := protocol.DeriveKey("DemoPass88", chal.Salt, chal.Iterations)
	proof := protocol.ComputeAuthProof(key, chal.Nonce, chalMsg.SessionID)
	resp, _ := protocol.NewMessage(protocol.MsgAuthResponse, chalMsg.SessionID, "", protocol.AuthResponsePayload{Proof: proof})
	_ = wsjson.Write(ctx, cConn, resp)

	var okMsg protocol.SignalMessage
	if err := wsjson.Read(ctx, cConn, &okMsg); err != nil {
		t.Fatalf("read auth_ok failed: %v", err)
	}
	if okMsg.Type != protocol.MsgAuthOK {
		t.Fatalf("expected auth_ok, got %s", okMsg.Type)
	}

	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatalf("new pc failed: %v", err)
	}
	defer pc.Close()

	controlDC, _ := pc.CreateDataChannel("control", nil)
	framesDC, _ := pc.CreateDataChannel("frames", nil)

	controlOpen := make(chan struct{})
	controlDC.OnOpen(func() { close(controlOpen) })

	frameReceived := make(chan []byte, 4)
	var curID uint32
	var curParts [][]byte
	var curGot int
	framesDC.OnMessage(func(msg webrtc.DataChannelMessage) {
		if len(msg.Data) <= 12 {
			return
		}
		fid := binary.BigEndian.Uint32(msg.Data[0:4])
		idx := int(binary.BigEndian.Uint16(msg.Data[4:6]))
		total := int(binary.BigEndian.Uint16(msg.Data[6:8]))
		if fid != curID {
			curID = fid
			curParts = make([][]byte, total)
			curGot = 0
		}
		if idx < len(curParts) && curParts[idx] == nil {
			curParts[idx] = append([]byte(nil), msg.Data[12:]...)
			curGot++
		}
		if curGot == len(curParts) {
			var full bytes.Buffer
			for _, p := range curParts {
				full.Write(p)
			}
			select {
			case frameReceived <- full.Bytes():
			default:
			}
		}
	})

	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}
		j := c.ToJSON()
		m, _ := protocol.NewMessage(protocol.MsgICECandidate, chalMsg.SessionID, "", protocol.ICECandidatePayload{
			Candidate:        j.Candidate,
			SDPMid:           j.SDPMid,
			SDPMLineIndex:    j.SDPMLineIndex,
			UsernameFragment: j.UsernameFragment,
		})
		_ = wsjson.Write(ctx, cConn, m)
	})

	offer, err := pc.CreateOffer(nil)
	if err != nil {
		t.Fatalf("create offer: %v", err)
	}
	_ = pc.SetLocalDescription(offer)
	offMsg, _ := protocol.NewMessage(protocol.MsgSDPOffer, chalMsg.SessionID, "", protocol.SDPPayload{
		Type: offer.Type.String(),
		SDP:  offer.SDP,
	})
	_ = wsjson.Write(ctx, cConn, offMsg)

	go func() {
		for {
			var m protocol.SignalMessage
			if err := wsjson.Read(ctx, cConn, &m); err != nil {
				return
			}
			switch m.Type {
			case protocol.MsgSDPAnswer:
				ans, _ := protocol.DecodePayload[protocol.SDPPayload](m)
				_ = pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: ans.SDP})
			case protocol.MsgICECandidate:
				cand, _ := protocol.DecodePayload[protocol.ICECandidatePayload](m)
				_ = pc.AddICECandidate(webrtc.ICECandidateInit{
					Candidate:        cand.Candidate,
					SDPMid:           cand.SDPMid,
					SDPMLineIndex:    cand.SDPMLineIndex,
					UsernameFragment: cand.UsernameFragment,
				})
			}
		}
	}()

	select {
	case <-controlOpen:
	case <-ctx.Done():
		t.Fatal("timeout waiting for WebRTC control DataChannel open")
	}

	select {
	case frame := <-frameReceived:
		img, err := jpeg.Decode(bytes.NewReader(frame))
		if err != nil {
			t.Fatalf("decoded invalid JPEG frame: %v", err)
		}
		if img.Bounds().Dx() < 640 || img.Bounds().Dy() < 360 {
			t.Fatalf("unexpected frame size: %v", img.Bounds())
		}
		t.Logf("received valid live WebRTC JPEG frame: %dx%d (%d bytes)", img.Bounds().Dx(), img.Bounds().Dy(), len(frame))
	case <-ctx.Done():
		t.Fatal("timeout waiting for remote desktop frame")
	}

	sendCmd := func(cmd protocol.ControlMessage) {
		b, _ := json.Marshal(cmd)
		if err := controlDC.SendText(string(b)); err != nil {
			t.Fatalf("send control failed: %v", err)
		}
	}
	sendCmd(protocol.ControlMessage{Type: protocol.CtrlMouseButton, X: 0.23, Y: 0.41, Button: "left", Down: true})
	sendCmd(protocol.ControlMessage{Type: protocol.CtrlMouseButton, X: 0.23, Y: 0.41, Button: "left", Down: false})
	sendCmd(protocol.ControlMessage{Type: protocol.CtrlTextInput, Text: "你好 RemoteDesk！"})
	sendCmd(protocol.ControlMessage{Type: protocol.CtrlShortcut, Shortcut: "win_d"})

	waitDeadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(waitDeadline) {
		snap := inj.State.Snapshot()
		if snap.ButtonClicks == 1 && snap.TypedText == "你好 RemoteDesk！" && snap.LastShortcut == "win_d" {
			t.Logf("verified E2E control injection: buttonClicks=%d typedText=%q shortcut=%q", snap.ButtonClicks, snap.TypedText, snap.LastShortcut)
			return
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatalf("host state mismatch after control events: %+v", inj.State.Snapshot())
}
