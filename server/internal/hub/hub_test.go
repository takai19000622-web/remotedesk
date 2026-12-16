package hub

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/remotedesk/remotedesk/pkg/protocol"
	"github.com/remotedesk/remotedesk/server/internal/turn"
)

func TestHubSignalingFlowAndTURN(t *testing.T) {
	h := New(Options{
		TURNConfig: turn.Config{
			STUNURLs: []string{"stun:stun.l.google.com:19302"},
			TURNURLs: []string{"turn:turn.example.com:3478"},
			Secret:   "super-secret-turn-key",
			TTL:      time.Hour,
		},
	})

	srv := httptest.NewServer(http.HandlerFunc(h.HandleWS))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// 1. Connect Host and register Device ID
	hostConn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("host dial failed: %v", err)
	}
	defer hostConn.Close(websocket.StatusNormalClosure, "")

	regMsg, _ := protocol.NewMessage(protocol.MsgRegister, "", "123456789", protocol.RegisterPayload{
		DeviceID: "123 456 789",
		ScreenInfo: protocol.ScreenInfo{
			Hostname: "WIN-DESKTOP",
			OS:       "windows",
			Width:    1920,
			Height:   1080,
		},
	})
	if err := wsjson.Write(ctx, hostConn, regMsg); err != nil {
		t.Fatalf("host register write failed: %v", err)
	}

	var regResp protocol.SignalMessage
	if err := wsjson.Read(ctx, hostConn, &regResp); err != nil {
		t.Fatalf("host register read failed: %v", err)
	}
	if regResp.Type != protocol.MsgRegistered {
		t.Fatalf("expected registered, got %s", regResp.Type)
	}
	regPayload, err := protocol.DecodePayload[protocol.RegisteredPayload](regResp)
	if err != nil || regPayload.DeviceID != "123456789" {
		t.Fatalf("unexpected registered payload: %+v err=%v", regPayload, err)
	}
	if len(regPayload.ICEServers) != 2 || regPayload.ICEServers[1].Credential == "" {
		t.Fatalf("expected STUN + TURN with HMAC credentials, got %+v", regPayload.ICEServers)
	}

	// 2. Connect Client and join the Host
	clientConn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("client dial failed: %v", err)
	}
	defer clientConn.Close(websocket.StatusNormalClosure, "")

	joinMsg, _ := protocol.NewMessage(protocol.MsgJoin, "", "", protocol.JoinPayload{DeviceID: "123-456-789"})
	if err := wsjson.Write(ctx, clientConn, joinMsg); err != nil {
		t.Fatalf("client join write failed: %v", err)
	}

	var hostNotice protocol.SignalMessage
	if err := wsjson.Read(ctx, hostConn, &hostNotice); err != nil {
		t.Fatalf("host client_join read failed: %v", err)
	}
	if hostNotice.Type != protocol.MsgClientJoin || hostNotice.SessionID == "" {
		t.Fatalf("expected client_join with sessionId, got %+v", hostNotice)
	}

	// 3. Host sends auth_challenge -> forwarded to Client
	chalMsg, _ := protocol.NewMessage(protocol.MsgAuthChallenge, hostNotice.SessionID, "123456789", protocol.AuthChallengePayload{
		Nonce:      "abcd",
		Salt:       "1234",
		Iterations: protocol.PBKDF2Iterations,
	})
	if err := wsjson.Write(ctx, hostConn, chalMsg); err != nil {
		t.Fatalf("host challenge write failed: %v", err)
	}

	var clientChal protocol.SignalMessage
	if err := wsjson.Read(ctx, clientConn, &clientChal); err != nil {
		t.Fatalf("client challenge read failed: %v", err)
	}
	if clientChal.Type != protocol.MsgAuthChallenge || clientChal.SessionID != hostNotice.SessionID {
		t.Fatalf("unexpected forwarded challenge: %+v", clientChal)
	}

	// 4. Test offline device returns device_offline error
	badJoin, _ := protocol.NewMessage(protocol.MsgJoin, "", "", protocol.JoinPayload{DeviceID: "999999999"})
	if err := wsjson.Write(ctx, clientConn, badJoin); err != nil {
		t.Fatalf("client badJoin write failed: %v", err)
	}
	var errResp protocol.SignalMessage
	if err := wsjson.Read(ctx, clientConn, &errResp); err != nil {
		t.Fatalf("client err read failed: %v", err)
	}
	if errResp.Type != protocol.MsgError {
		t.Fatalf("expected error message for offline host, got %+v", errResp)
	}
}
