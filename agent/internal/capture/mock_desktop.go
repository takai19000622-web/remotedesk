//go:build !windows

package capture

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/remotedesk/remotedesk/agent/internal/input"
	"github.com/remotedesk/remotedesk/pkg/protocol"
)

// MockCapturer renders a live interactive desktop image reflecting real-time clock,
// cursor position, button clicks, and typed text for Linux/CI end-to-end verification.
type MockCapturer struct {
	injector *input.MockInjector
}

// NewPlatformCapturer returns a MockCapturer on non-Windows platforms.
func NewPlatformCapturer(inj input.Injector, _ string) Capturer {
	mi, ok := inj.(*input.MockInjector)
	if !ok {
		mi = input.NewMockInjector()
	}
	return &MockCapturer{injector: mi}
}

func (c *MockCapturer) SupportsH264() bool {
	return false
}

func (c *MockCapturer) ScreenInfo(activeMonitor int) protocol.ScreenInfo {
	mons := c.injector.Monitors()
	if activeMonitor < 0 || activeMonitor >= len(mons) {
		activeMonitor = 0
	}
	host, _ := os.Hostname()
	if host == "" {
		host = "REMOTEDESK-SIM"
	}
	return protocol.ScreenInfo{
		Hostname:    host,
		OS:          runtime.GOOS + " (interactive-sim)",
		Monitors:    mons,
		ActiveIndex: activeMonitor,
		VideoMode:   "mjpeg",
		Width:       mons[activeMonitor].Width,
		Height:      mons[activeMonitor].Height,
	}
}

func (c *MockCapturer) StartH264(_ context.Context, _ StreamSettings, _ func([]byte, time.Duration)) error {
	return fmt.Errorf("mock capturer uses mjpeg datachannel")
}

func (c *MockCapturer) CaptureJPEG(monitorIdx, maxWidth, quality int) ([]byte, int, int, error) {
	const w, h = 1280, 720
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	snap := c.injector.State.Snapshot()

	accents := []color.RGBA{
		{R: 56, G: 189, B: 248, A: 255}, // sky-400
		{R: 52, G: 211, B: 153, A: 255}, // emerald-400
		{R: 167, G: 139, B: 250, A: 255}, // violet-400
	}
	accent := accents[snap.ThemeAccent%len(accents)]
	if monitorIdx == 1 {
		accent = color.RGBA{R: 251, G: 146, B: 60, A: 255} // orange for Display 2
	}

	// Wallpaper gradient
	for y := 0; y < h; y++ {
		r := uint8(13 + (y*10)/h)
		g := uint8(18 + (y*16)/h)
		b := uint8(34 + (y*28)/h)
		row := y * img.Stride
		for x := 0; x < w; x++ {
			i := row + x*4
			img.Pix[i] = r
			img.Pix[i+1] = g
			img.Pix[i+2] = b
			img.Pix[i+3] = 255
		}
	}

	// Subtle grid
	gridCol := color.RGBA{R: 30, G: 41, B: 59, A: 255}
	for gx := 0; gx < w; gx += 64 {
		drawRect(img, gx, 0, 1, h-48, gridCol)
	}
	for gy := 0; gy < h-48; gy += 64 {
		drawRect(img, 0, gy, w, 1, gridCol)
	}

	// Main simulated Windows window
	winX, winY, winW, winH := 100, 70, 1080, 560
	drawRect(img, winX, winY, winW, winH, color.RGBA{R: 15, G: 23, B: 42, A: 255})
	drawBorder(img, winX, winY, winW, winH, 2, accent)
	// Title bar
	drawRect(img, winX+2, winY+2, winW-4, 44, color.RGBA{R: 30, G: 41, B: 59, A: 255})
	drawText(img, winX+20, winY+16, fmt.Sprintf("REMOTEDESK WINDOWS SIMULATOR - DISPLAY %d", monitorIdx+1), 2, color.RGBA{R: 241, G: 245, B: 249, A: 255})
	// Window control dots
	drawRect(img, winX+winW-86, winY+16, 14, 14, color.RGBA{R: 250, G: 204, B: 21, A: 255})
	drawRect(img, winX+winW-60, winY+16, 14, 14, color.RGBA{R: 52, G: 211, B: 153, A: 255})
	drawRect(img, winX+winW-34, winY+16, 14, 14, color.RGBA{R: 248, G: 113, B: 113, A: 255})

	// Status info
	drawText(img, 140, 145, fmt.Sprintf("CLOCK: %s   CLICKS: %d   WHEEL: %.0f", time.Now().Format("15:04:05.0"), snap.ClickCount, snap.ScrollTotal), 2, color.RGBA{R: 148, G: 163, B: 184, A: 255})
	drawText(img, 140, 185, fmt.Sprintf("CURSOR: (%.3f, %.3f)   LAST KEY: %s   SHORTCUT: %s", snap.CursorX, snap.CursorY, nonEmpty(snap.LastKey, "-"), nonEmpty(snap.LastShortcut, "-")), 2, accent)

	// Interactive Button 1: x in [0.12, 0.34] -> [154..435], y in [0.35, 0.48] -> [252..346]
	btn1Col := accent
	if snap.LeftDown {
		btn1Col = color.RGBA{R: 250, G: 204, B: 21, A: 255}
	}
	drawRect(img, 154, 252, 281, 94, btn1Col)
	drawText(img, 178, 286, fmt.Sprintf("CLICK ME: %d", snap.ButtonClicks), 3, color.RGBA{R: 15, G: 23, B: 42, A: 255})

	// Interactive Button 2: x in [0.38, 0.60] -> [486..768], y in [0.35, 0.48] -> [252..346]
	drawRect(img, 486, 252, 282, 94, color.RGBA{R: 51, G: 65, B: 85, A: 255})
	drawBorder(img, 486, 252, 282, 94, 2, accent)
	drawText(img, 514, 286, "TOGGLE THEME", 3, color.RGBA{R: 248, G: 250, B: 252, A: 255})

	// Text input echo box
	drawRect(img, 154, 385, 970, 110, color.RGBA{R: 2, G: 6, B: 23, A: 255})
	drawBorder(img, 154, 385, 970, 110, 2, color.RGBA{R: 71, G: 85, B: 105, A: 255})
	drawText(img, 174, 402, "REMOTE INPUT ECHO (ASCII + UNICODE RUNES):", 2, color.RGBA{R: 148, G: 163, B: 184, A: 255})
	preview := formatASCIIPreview(snap.TypedText)
	drawText(img, 174, 438, preview, 2, color.RGBA{R: 52, G: 211, B: 153, A: 255})
	drawText(img, 174, 468, fmt.Sprintf("TOTAL CHARS: %d   CLIPBOARD: %s", len([]rune(snap.TypedText)), formatASCIIPreview(snap.Clipboard)), 2, color.RGBA{R: 148, G: 163, B: 184, A: 255})

	// Recent event log bar
	if len(snap.EventLog) > 0 {
		lastEvt := snap.EventLog[len(snap.EventLog)-1]
		drawText(img, 154, 528, "LAST EVENT: "+formatASCIIPreview(lastEvt), 2, color.RGBA{R: 203, G: 213, B: 225, A: 255})
	}

	// Bottom taskbar
	drawRect(img, 0, h-48, w, 48, color.RGBA{R: 10, G: 15, B: 28, A: 255})
	drawRect(img, 16, h-38, 120, 28, accent)
	drawText(img, 34, h-30, "START", 2, color.RGBA{R: 15, G: 23, B: 42, A: 255})
	drawText(img, w-155, h-30, time.Now().Format("15:04:05"), 2, color.RGBA{R: 226, G: 232, B: 240, A: 255})

	// Draw live cursor arrow + crosshair
	cx := int(snap.CursorX * float64(w-1))
	cy := int(snap.CursorY * float64(h-1))
	drawRect(img, cx-12, cy-1, 25, 3, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	drawRect(img, cx-1, cy-12, 3, 25, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	drawRect(img, cx-4, cy-4, 9, 9, accent)

	resized := ResizeRGBA(img, maxWidth)
	b, err := EncodeJPEG(resized, quality)
	if err != nil {
		return nil, 0, 0, err
	}
	return b, resized.Bounds().Dx(), resized.Bounds().Dy(), nil
}

func nonEmpty(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

func formatASCIIPreview(s string) string {
	if s == "" {
		return "(WAITING FOR KEYBOARD OR MOBILE INPUT...)"
	}
	var out strings.Builder
	for _, r := range s {
		if r == '\n' {
			out.WriteString(" / ")
		} else if r >= 32 && r <= 126 {
			out.WriteRune(r)
		} else {
			out.WriteString(fmt.Sprintf("[U+%04X]", r))
		}
		if out.Len() > 62 {
			break
		}
	}
	return out.String()
}

func drawRect(img *image.RGBA, x, y, w, h int, c color.RGBA) {
	b := img.Bounds()
	x0 := max(x, b.Min.X)
	y0 := max(y, b.Min.Y)
	x1 := min(x+w, b.Max.X)
	y1 := min(y+h, b.Max.Y)
	for py := y0; py < y1; py++ {
		row := py * img.Stride
		for px := x0; px < x1; px++ {
			i := row + px*4
			img.Pix[i] = c.R
			img.Pix[i+1] = c.G
			img.Pix[i+2] = c.B
			img.Pix[i+3] = c.A
		}
	}
}

func drawBorder(img *image.RGBA, x, y, w, h, thickness int, c color.RGBA) {
	drawRect(img, x, y, w, thickness, c)
	drawRect(img, x, y+h-thickness, w, thickness, c)
	drawRect(img, x, y, thickness, h, c)
	drawRect(img, x+w-thickness, y, thickness, h, c)
}

// Minimal 5x7 uppercase/ASCII bitmap font for crisp zero-dependency simulated desktop labels.
var font5x7 = map[rune][7]uint8{
	' ': {0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00},
	'-': {0x00, 0x00, 0x00, 0x1F, 0x00, 0x00, 0x00},
	'.': {0x00, 0x00, 0x00, 0x00, 0x00, 0x0C, 0x0C},
	',': {0x00, 0x00, 0x00, 0x00, 0x00, 0x0C, 0x08},
	':': {0x00, 0x0C, 0x0C, 0x00, 0x0C, 0x0C, 0x00},
	'/': {0x01, 0x02, 0x04, 0x08, 0x10, 0x00, 0x00},
	'+': {0x00, 0x04, 0x04, 0x1F, 0x04, 0x04, 0x00},
	'(': {0x02, 0x04, 0x08, 0x08, 0x08, 0x04, 0x02},
	')': {0x08, 0x04, 0x02, 0x02, 0x02, 0x04, 0x08},
	'[': {0x0E, 0x08, 0x08, 0x08, 0x08, 0x08, 0x0E},
	']': {0x0E, 0x02, 0x02, 0x02, 0x02, 0x02, 0x0E},
	'#': {0x0A, 0x0A, 0x1F, 0x0A, 0x1F, 0x0A, 0x0A},
	'!': {0x04, 0x04, 0x04, 0x04, 0x04, 0x00, 0x04},
	'0': {0x0E, 0x11, 0x13, 0x15, 0x19, 0x11, 0x0E},
	'1': {0x04, 0x0C, 0x04, 0x04, 0x04, 0x04, 0x0E},
	'2': {0x0E, 0x11, 0x01, 0x06, 0x08, 0x10, 0x1F},
	'3': {0x1E, 0x01, 0x01, 0x0E, 0x01, 0x01, 0x1E},
	'4': {0x02, 0x06, 0x0A, 0x12, 0x1F, 0x02, 0x02},
	'5': {0x1F, 0x10, 0x1E, 0x01, 0x01, 0x11, 0x0E},
	'6': {0x0E, 0x10, 0x1E, 0x11, 0x11, 0x11, 0x0E},
	'7': {0x1F, 0x01, 0x02, 0x04, 0x08, 0x08, 0x08},
	'8': {0x0E, 0x11, 0x11, 0x0E, 0x11, 0x11, 0x0E},
	'9': {0x0E, 0x11, 0x11, 0x0F, 0x01, 0x02, 0x0C},
	'A': {0x0E, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11},
	'B': {0x1E, 0x11, 0x11, 0x1E, 0x11, 0x11, 0x1E},
	'C': {0x0E, 0x11, 0x10, 0x10, 0x10, 0x11, 0x0E},
	'D': {0x1C, 0x12, 0x11, 0x11, 0x11, 0x12, 0x1C},
	'E': {0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x1F},
	'F': {0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x10},
	'G': {0x0E, 0x11, 0x10, 0x17, 0x11, 0x11, 0x0F},
	'H': {0x11, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11},
	'I': {0x0E, 0x04, 0x04, 0x04, 0x04, 0x04, 0x0E},
	'J': {0x07, 0x02, 0x02, 0x02, 0x12, 0x12, 0x0C},
	'K': {0x11, 0x12, 0x14, 0x18, 0x14, 0x12, 0x11},
	'L': {0x10, 0x10, 0x10, 0x10, 0x10, 0x10, 0x1F},
	'M': {0x11, 0x1B, 0x15, 0x11, 0x11, 0x11, 0x11},
	'N': {0x11, 0x19, 0x15, 0x13, 0x11, 0x11, 0x11},
	'O': {0x0E, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E},
	'P': {0x1E, 0x11, 0x11, 0x1E, 0x10, 0x10, 0x10},
	'Q': {0x0E, 0x11, 0x11, 0x11, 0x15, 0x12, 0x0D},
	'R': {0x1E, 0x11, 0x11, 0x1E, 0x14, 0x12, 0x11},
	'S': {0x0F, 0x10, 0x10, 0x0E, 0x01, 0x01, 0x1E},
	'T': {0x1F, 0x04, 0x04, 0x04, 0x04, 0x04, 0x04},
	'U': {0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E},
	'V': {0x11, 0x11, 0x11, 0x11, 0x11, 0x0A, 0x04},
	'W': {0x11, 0x11, 0x11, 0x11, 0x15, 0x1B, 0x11},
	'X': {0x11, 0x11, 0x0A, 0x04, 0x0A, 0x11, 0x11},
	'Y': {0x11, 0x11, 0x0A, 0x04, 0x04, 0x04, 0x04},
	'Z': {0x1F, 0x01, 0x02, 0x04, 0x08, 0x10, 0x1F},
}

func drawText(img *image.RGBA, x, y int, s string, scale int, c color.RGBA) {
	curX := x
	for _, r := range strings.ToUpper(s) {
		glyph, ok := font5x7[r]
		if !ok {
			glyph = font5x7[' ']
		}
		for row := 0; row < 7; row++ {
			bits := glyph[row]
			for col := 0; col < 5; col++ {
				if (bits & (1 << (4 - col))) != 0 {
					drawRect(img, curX+col*scale, y+row*scale, scale, scale, c)
				}
			}
		}
		curX += 6 * scale
	}
}
