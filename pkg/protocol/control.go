package protocol

// Control event types sent over WebRTC DataChannels ("control" and "mouse").
const (
	CtrlMouseMove     = "mouse_move"
	CtrlMouseButton   = "mouse_button"
	CtrlMouseWheel    = "mouse_wheel"
	CtrlKeyEvent      = "key_event"
	CtrlTextInput     = "text_input"
	CtrlShortcut      = "shortcut"
	CtrlClipboardSync = "clipboard_sync"
	CtrlStreamConfig  = "stream_config"
	CtrlPing          = "ping"
	CtrlPong          = "pong"
	CtrlHostInfo      = "host_info"
)

// ControlMessage is exchanged over the WebRTC DataChannel between Client and Host Agent.
type ControlMessage struct {
	Type string `json:"type"`

	// Mouse coordinates normalized to [0, 1] relative to the active monitor.
	X float64 `json:"x,omitempty"`
	Y float64 `json:"y,omitempty"`

	// Mouse button: "left", "right", "middle", "back", "forward"
	Button string `json:"button,omitempty"`
	Down   bool   `json:"down,omitempty"`

	// Mouse wheel deltas (pixels/ticks)
	DeltaX float64 `json:"deltaX,omitempty"`
	DeltaY float64 `json:"deltaY,omitempty"`

	// Keyboard event fields
	Code     string `json:"code,omitempty"`     // KeyboardEvent.code (e.g. "KeyA", "Enter", "ControlLeft")
	Key      string `json:"key,omitempty"`      // KeyboardEvent.key
	Shift    bool   `json:"shift,omitempty"`
	Ctrl     bool   `json:"ctrl,omitempty"`
	Alt      bool   `json:"alt,omitempty"`
	Meta     bool   `json:"meta,omitempty"`
	Repeat   bool   `json:"repeat,omitempty"`

	// Unicode text input (for mobile IME / CJK input) or clipboard contents
	Text string `json:"text,omitempty"`

	// Predefined shortcut name (e.g. "win_d", "alt_tab", "task_manager", "ctrl_c", "ctrl_v")
	Shortcut string `json:"shortcut,omitempty"`

	// Stream quality & monitor selection
	MonitorIndex    *int   `json:"monitorIndex,omitempty"`
	MaxWidth        int    `json:"maxWidth,omitempty"`
	FPS             int    `json:"fps,omitempty"`
	Quality         int    `json:"quality,omitempty"` // JPEG quality 30-95 or H.264 bitrate kbps
	BitrateKbps     int    `json:"bitrateKbps,omitempty"`
	RequestKeyframe bool   `json:"requestKeyframe,omitempty"`
	VideoMode       string `json:"videoMode,omitempty"`

	// Latency ping timestamp (ms)
	Timestamp int64 `json:"timestamp,omitempty"`

	// Host screen info updates (Host -> Client)
	ScreenInfo *ScreenInfo `json:"screenInfo,omitempty"`
}
