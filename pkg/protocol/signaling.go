package protocol

import "encoding/json"

// Signaling message types exchanged over WebSocket between Client, Server, and Host Agent.
const (
	MsgRegister     = "register"
	MsgRegistered   = "registered"
	MsgHeartbeat    = "heartbeat"
	MsgJoin         = "join"
	MsgClientJoin   = "client_join"
	MsgAuthChallenge = "auth_challenge"
	MsgAuthResponse = "auth_response"
	MsgAuthOK       = "auth_ok"
	MsgAuthError    = "auth_error"
	MsgSDPOffer     = "sdp_offer"
	MsgSDPAnswer    = "sdp_answer"
	MsgICECandidate = "ice_candidate"
	MsgDisconnect   = "disconnect"
	MsgError        = "error"
)

// SignalMessage is the top-level JSON envelope for all WebSocket signaling messages.
type SignalMessage struct {
	Type      string          `json:"type"`
	SessionID string          `json:"sessionId,omitempty"`
	DeviceID  string          `json:"deviceId,omitempty"`
	Payload   json.RawMessage `json:"payload,omitempty"`
}

// ICEServer represents a STUN or TURN server configuration compatible with WebRTC RTCIceServer.
type ICEServer struct {
	URLs       []string `json:"urls"`
	Username   string   `json:"username,omitempty"`
	Credential string   `json:"credential,omitempty"`
}

// MonitorInfo describes a single display monitor on the remote host.
type MonitorInfo struct {
	Index   int    `json:"index"`
	Name    string `json:"name"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	OffsetX int    `json:"offsetX"`
	OffsetY int    `json:"offsetY"`
	Primary bool   `json:"primary"`
}

// ScreenInfo describes the remote host's displays and streaming capabilities.
type ScreenInfo struct {
	Hostname    string        `json:"hostname"`
	OS          string        `json:"os"`
	Monitors    []MonitorInfo `json:"monitors"`
	ActiveIndex int           `json:"activeIndex"`
	VideoMode   string        `json:"videoMode"` // "h264" or "mjpeg"
	Width       int           `json:"width"`
	Height      int           `json:"height"`
}

// RegisterPayload is sent by the Host Agent to register its 9-digit Device ID.
type RegisterPayload struct {
	DeviceID   string     `json:"deviceId"`
	ScreenInfo ScreenInfo `json:"screenInfo"`
}

// RegisteredPayload is sent by the Signaling Server acknowledging registration.
type RegisteredPayload struct {
	DeviceID   string      `json:"deviceId"`
	ICEServers []ICEServer `json:"iceServers"`
}

// JoinPayload is sent by a Web Client requesting a session with a target Host.
type JoinPayload struct {
	DeviceID string `json:"deviceId"`
}

// ClientJoinPayload is sent by the Signaling Server to notify a Host of an incoming client.
type ClientJoinPayload struct {
	SessionID  string      `json:"sessionId"`
	ClientAddr string      `json:"clientAddr,omitempty"`
	ICEServers []ICEServer `json:"iceServers"`
}

// AuthChallengePayload is sent by the Host Agent to initiate challenge-response authentication.
type AuthChallengePayload struct {
	Nonce      string `json:"nonce"`      // hex-encoded 32-byte random nonce
	Salt       string `json:"salt"`       // hex-encoded 16-byte salt
	Iterations int    `json:"iterations"` // PBKDF2-SHA256 iteration count
}

// AuthResponsePayload is sent by the Web Client with the HMAC proof derived from the password.
type AuthResponsePayload struct {
	Proof string `json:"proof"` // hex-encoded HMAC-SHA256
}

// AuthOKPayload is sent by the Host Agent after verifying the client's proof.
type AuthOKPayload struct {
	ICEServers []ICEServer `json:"iceServers"`
	ScreenInfo ScreenInfo  `json:"screenInfo"`
}

// AuthErrorPayload is sent by the Host Agent when authentication fails or is rate-limited.
type AuthErrorPayload struct {
	Code       string `json:"code"`                 // "invalid_password", "rate_limited", "host_busy"
	Message    string `json:"message"`
	RetryAfter int    `json:"retryAfter,omitempty"` // seconds until next allowed attempt
}

// SDPPayload carries a WebRTC Session Description (offer or answer).
type SDPPayload struct {
	Type string `json:"type"`
	SDP  string `json:"sdp"`
}

// ICECandidatePayload carries a trickled WebRTC ICE candidate.
type ICECandidatePayload struct {
	Candidate        string  `json:"candidate"`
	SDPMid           *string `json:"sdpMid,omitempty"`
	SDPMLineIndex    *uint16 `json:"sdpMLineIndex,omitempty"`
	UsernameFragment *string `json:"usernameFragment,omitempty"`
}

// DisconnectPayload notifies the peer why a session is ending.
type DisconnectPayload struct {
	Reason string `json:"reason,omitempty"`
}

// ErrorPayload carries generic signaling errors (e.g., device offline).
type ErrorPayload struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// NewMessage constructs a SignalMessage by marshaling payload into RawMessage.
func NewMessage(msgType, sessionID, deviceID string, payload any) (SignalMessage, error) {
	var raw json.RawMessage
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return SignalMessage{}, err
		}
		raw = b
	}
	return SignalMessage{
		Type:      msgType,
		SessionID: sessionID,
		DeviceID:  deviceID,
		Payload:   raw,
	}, nil
}

// DecodePayload unmarshals a SignalMessage payload into dst.
func DecodePayload[T any](msg SignalMessage) (T, error) {
	var dst T
	if len(msg.Payload) == 0 {
		return dst, nil
	}
	err := json.Unmarshal(msg.Payload, &dst)
	return dst, err
}
