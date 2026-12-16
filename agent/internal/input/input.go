package input

import "github.com/remotedesk/remotedesk/pkg/protocol"

// Injector abstracts OS-level mouse, keyboard, Unicode text, and clipboard injection.
type Injector interface {
	Monitors() []protocol.MonitorInfo
	MoveMouse(monitorIdx int, normX, normY float64) error
	MouseButton(monitorIdx int, normX, normY float64, button string, down bool) error
	MouseWheel(deltaX, deltaY float64) error
	KeyEvent(code string, down bool) error
	TextInput(text string) error
	Shortcut(name string) error
	GetClipboard() (string, error)
	SetClipboard(text string) error
}

// Clamp01 clamps a floating-point coordinate to [0, 1].
func Clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// NormalizedToVirtualDesktop converts normalized [0,1] coordinates within a specific monitor
// into Windows SendInput MOUSEEVENTF_ABSOLUTE | MOUSEEVENTF_VIRTUALDESK coordinates [0, 65535].
func NormalizedToVirtualDesktop(
	mon protocol.MonitorInfo,
	normX, normY float64,
	virtualX, virtualY, virtualW, virtualH int,
) (absX, absY int32) {
	nx := Clamp01(normX)
	ny := Clamp01(normY)

	px := float64(mon.OffsetX) + nx*float64(max(mon.Width-1, 1))
	py := float64(mon.OffsetY) + ny*float64(max(mon.Height-1, 1))

	if virtualW <= 1 {
		virtualW = max(mon.Width, 1)
	}
	if virtualH <= 1 {
		virtualH = max(mon.Height, 1)
	}

	rx := (px - float64(virtualX)) * 65535.0 / float64(virtualW-1)
	ry := (py - float64(virtualY)) * 65535.0 / float64(virtualH-1)

	if rx < 0 {
		rx = 0
	} else if rx > 65535 {
		rx = 65535
	}
	if ry < 0 {
		ry = 0
	} else if ry > 65535 {
		ry = 65535
	}
	return int32(rx + 0.5), int32(ry + 0.5)
}
