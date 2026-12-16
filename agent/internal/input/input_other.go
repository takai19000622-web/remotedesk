//go:build !windows

package input

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/remotedesk/remotedesk/pkg/protocol"
)

// MockDesktopState tracks interactive state for the simulated desktop used on non-Windows/CI hosts.
type MockDesktopState struct {
	mu           sync.RWMutex
	CursorX      float64   `json:"cursorX"`
	CursorY      float64   `json:"cursorY"`
	LeftDown     bool      `json:"leftDown"`
	RightDown    bool      `json:"rightDown"`
	ClickCount   int       `json:"clickCount"`
	ButtonClicks int       `json:"buttonClicks"`
	ThemeAccent  int       `json:"themeAccent"`
	TypedText    string    `json:"typedText"`
	LastKey      string    `json:"lastKey"`
	LastShortcut string    `json:"lastShortcut"`
	ScrollTotal  float64   `json:"scrollTotal"`
	Clipboard    string    `json:"clipboard"`
	LastEventAt  time.Time `json:"lastEventAt"`
	EventLog     []string  `json:"eventLog"`
}

// MockInjector implements Injector and updates MockDesktopState for E2E verification.
type MockInjector struct {
	State *MockDesktopState
}

// NewPlatformInjector returns a MockInjector on non-Windows platforms.
func NewPlatformInjector() Injector {
	return NewMockInjector()
}

// NewMockInjector creates a fresh interactive MockInjector.
func NewMockInjector() *MockInjector {
	return &MockInjector{
		State: &MockDesktopState{
			CursorX:     0.5,
			CursorY:     0.5,
			Clipboard:   "RemoteDesk Clipboard Ready",
			LastEventAt: time.Now(),
		},
	}
}

func (m *MockInjector) Monitors() []protocol.MonitorInfo {
	return []protocol.MonitorInfo{
		{
			Index:   0,
			Name:    "RemoteDesk Virtual Display 1",
			Width:   1280,
			Height:  720,
			OffsetX: 0,
			OffsetY: 0,
			Primary: true,
		},
		{
			Index:   1,
			Name:    "RemoteDesk Virtual Display 2",
			Width:   1280,
			Height:  720,
			OffsetX: 1280,
			OffsetY: 0,
			Primary: false,
		},
	}
}

func (m *MockInjector) appendLogLocked(entry string) {
	m.State.LastEventAt = time.Now()
	m.State.EventLog = append(m.State.EventLog, entry)
	if len(m.State.EventLog) > 12 {
		m.State.EventLog = m.State.EventLog[len(m.State.EventLog)-12:]
	}
}

func (m *MockInjector) MoveMouse(_ int, normX, normY float64) error {
	m.State.mu.Lock()
	defer m.State.mu.Unlock()
	m.State.CursorX = Clamp01(normX)
	m.State.CursorY = Clamp01(normY)
	return nil
}

func (m *MockInjector) MouseButton(_ int, normX, normY float64, button string, down bool) error {
	m.State.mu.Lock()
	defer m.State.mu.Unlock()
	if normX >= 0 && normY >= 0 {
		m.State.CursorX = Clamp01(normX)
		m.State.CursorY = Clamp01(normY)
	}
	if button == "left" {
		m.State.LeftDown = down
	} else if button == "right" {
		m.State.RightDown = down
	}
	if down {
		m.State.ClickCount++
		// Hit-test virtual interactive button 1 ("Click Counter" region: x in [0.12, 0.34], y in [0.35, 0.48])
		if m.State.CursorX >= 0.12 && m.State.CursorX <= 0.34 && m.State.CursorY >= 0.35 && m.State.CursorY <= 0.48 {
			m.State.ButtonClicks++
			m.appendLogLocked(fmt.Sprintf("Clicked Counter Button (#%d)", m.State.ButtonClicks))
		} else if m.State.CursorX >= 0.38 && m.State.CursorX <= 0.60 && m.State.CursorY >= 0.35 && m.State.CursorY <= 0.48 {
			m.State.ThemeAccent = (m.State.ThemeAccent + 1) % 3
			m.appendLogLocked("Toggled Desktop Accent Theme")
		} else {
			m.appendLogLocked(fmt.Sprintf("Mouse %s @ (%.2f, %.2f)", button, m.State.CursorX, m.State.CursorY))
		}
	}
	return nil
}

func (m *MockInjector) MouseWheel(_, deltaY float64) error {
	m.State.mu.Lock()
	defer m.State.mu.Unlock()
	m.State.ScrollTotal += deltaY
	m.appendLogLocked(fmt.Sprintf("Wheel deltaY=%.0f", deltaY))
	return nil
}

func (m *MockInjector) KeyEvent(code string, down bool) error {
	m.State.mu.Lock()
	defer m.State.mu.Unlock()
	if !down {
		return nil
	}
	m.State.LastKey = code
	switch code {
	case "Backspace":
		r := []rune(m.State.TypedText)
		if len(r) > 0 {
			m.State.TypedText = string(r[:len(r)-1])
		}
	case "Space":
		m.State.TypedText += " "
	case "Enter":
		m.State.TypedText += "\n"
	default:
		if strings.HasPrefix(code, "Key") && len(code) == 4 {
			m.State.TypedText += strings.ToLower(code[3:])
		} else if strings.HasPrefix(code, "Digit") && len(code) == 6 {
			m.State.TypedText += code[5:]
		}
	}
	if len([]rune(m.State.TypedText)) > 160 {
		r := []rune(m.State.TypedText)
		m.State.TypedText = string(r[len(r)-160:])
	}
	m.appendLogLocked("KeyDown " + code)
	return nil
}

func (m *MockInjector) TextInput(text string) error {
	m.State.mu.Lock()
	defer m.State.mu.Unlock()
	m.State.TypedText += text
	m.appendLogLocked("UnicodeText: " + text)
	return nil
}

func (m *MockInjector) Shortcut(name string) error {
	m.State.mu.Lock()
	defer m.State.mu.Unlock()
	m.State.LastShortcut = name
	m.appendLogLocked("Shortcut: " + name)
	return nil
}

func (m *MockInjector) GetClipboard() (string, error) {
	m.State.mu.RLock()
	defer m.State.mu.RUnlock()
	return m.State.Clipboard, nil
}

func (m *MockInjector) SetClipboard(text string) error {
	m.State.mu.Lock()
	defer m.State.mu.Unlock()
	m.State.Clipboard = text
	m.appendLogLocked("Clipboard updated")
	return nil
}

// SnapshotState exposes a thread-safe snapshot for the local dashboard verification endpoint.
func (m *MockInjector) SnapshotState() any {
	return m.State.Snapshot()
}

// Snapshot returns a thread-safe copy of the MockDesktopState.
func (s *MockDesktopState) Snapshot() MockDesktopState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cp := *s
	cp.EventLog = append([]string(nil), s.EventLog...)
	return cp
}
