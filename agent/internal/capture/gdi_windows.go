//go:build windows

package capture

import (
	"context"
	"fmt"
	"image"
	"os"
	"runtime"
	"time"
	"unsafe"

	"github.com/remotedesk/remotedesk/agent/internal/input"
	"github.com/remotedesk/remotedesk/pkg/protocol"
	"golang.org/x/sys/windows"
)

var (
	modUser32                  = windows.NewLazySystemDLL("user32.dll")
	modGdi32                   = windows.NewLazySystemDLL("gdi32.dll")
	procGetDC                  = modUser32.NewProc("GetDC")
	procReleaseDC              = modUser32.NewProc("ReleaseDC")
	procCreateCompatibleDC     = modGdi32.NewProc("CreateCompatibleDC")
	procDeleteDC               = modGdi32.NewProc("DeleteDC")
	procCreateCompatibleBitmap = modGdi32.NewProc("CreateCompatibleBitmap")
	procSelectObject           = modGdi32.NewProc("SelectObject")
	procDeleteObject           = modGdi32.NewProc("DeleteObject")
	procBitBlt                 = modGdi32.NewProc("BitBlt")
	procGetDIBits              = modGdi32.NewProc("GetDIBits")
)

const (
	srccopy       = 0x00CC0020
	captureblt    = 0x40000000
	dibRGBColors  = 0
	biRGB         = 0
)

type bitmapInfoHeader struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

type bitmapInfo struct {
	BmiHeader bitmapInfoHeader
	BmiColors [1]uint32
}

// WindowsCapturer supports dual-engine capture on Windows:
// FFmpeg H.264 when available, and zero-dependency pure Go Win32 GDI BitBlt JPEG fallback.
type WindowsCapturer struct {
	injector   input.Injector
	ffmpegPath string
	forceMJPEG bool
}

// NewPlatformCapturer creates the Windows screen capturer.
func NewPlatformCapturer(inj input.Injector, preferredMode string) Capturer {
	ffmpeg := ""
	forceMJPEG := preferredMode == "mjpeg"
	if !forceMJPEG {
		ffmpeg = FindFFmpeg()
	}
	return &WindowsCapturer{
		injector:   inj,
		ffmpegPath: ffmpeg,
		forceMJPEG: forceMJPEG,
	}
}

func (c *WindowsCapturer) SupportsH264() bool {
	return !c.forceMJPEG && c.ffmpegPath != ""
}

func (c *WindowsCapturer) resolveMonitor(idx int) protocol.MonitorInfo {
	mons := c.injector.Monitors()
	if idx >= 0 && idx < len(mons) {
		return mons[idx]
	}
	return mons[0]
}

func (c *WindowsCapturer) ScreenInfo(activeMonitor int) protocol.ScreenInfo {
	mons := c.injector.Monitors()
	if activeMonitor < 0 || activeMonitor >= len(mons) {
		activeMonitor = 0
	}
	host, _ := os.Hostname()
	mode := "mjpeg"
	if c.SupportsH264() {
		mode = "h264"
	}
	return protocol.ScreenInfo{
		Hostname:    host,
		OS:          runtime.GOOS,
		Monitors:    mons,
		ActiveIndex: activeMonitor,
		VideoMode:   mode,
		Width:       mons[activeMonitor].Width,
		Height:      mons[activeMonitor].Height,
	}
}

func (c *WindowsCapturer) CaptureJPEG(monitorIdx, maxWidth, quality int) ([]byte, int, int, error) {
	mon := c.resolveMonitor(monitorIdx)
	img, err := captureGDIMonitor(mon)
	if err != nil {
		return nil, 0, 0, err
	}
	resized := ResizeRGBA(img, maxWidth)
	b, err := EncodeJPEG(resized, quality)
	if err != nil {
		return nil, 0, 0, err
	}
	return b, resized.Bounds().Dx(), resized.Bounds().Dy(), nil
}

func (c *WindowsCapturer) StartH264(ctx context.Context, settings StreamSettings, onSample func(au []byte, duration time.Duration)) error {
	if !c.SupportsH264() {
		return fmt.Errorf("ffmpeg not available")
	}
	mon := c.resolveMonitor(settings.MonitorIndex)
	return RunWindowsFFmpegH264(ctx, c.ffmpegPath, mon, settings, onSample)
}

func captureGDIMonitor(mon protocol.MonitorInfo) (*image.RGBA, error) {
	w, h := mon.Width, mon.Height
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("invalid monitor dimensions %dx%d", w, h)
	}

	hdcScreen, _, err := procGetDC.Call(0)
	if hdcScreen == 0 {
		return nil, fmt.Errorf("GetDC failed: %w", err)
	}
	defer procReleaseDC.Call(0, hdcScreen)

	hdcMem, _, err := procCreateCompatibleDC.Call(hdcScreen)
	if hdcMem == 0 {
		return nil, fmt.Errorf("CreateCompatibleDC failed: %w", err)
	}
	defer procDeleteDC.Call(hdcMem)

	hBitmap, _, err := procCreateCompatibleBitmap.Call(hdcScreen, uintptr(w), uintptr(h))
	if hBitmap == 0 {
		return nil, fmt.Errorf("CreateCompatibleBitmap failed: %w", err)
	}
	defer procDeleteObject.Call(hBitmap)

	oldObj, _, _ := procSelectObject.Call(hdcMem, hBitmap)
	defer procSelectObject.Call(hdcMem, oldObj)

	ret, _, err := procBitBlt.Call(
		hdcMem,
		0, 0, uintptr(w), uintptr(h),
		hdcScreen,
		uintptr(mon.OffsetX), uintptr(mon.OffsetY),
		uintptr(srccopy|captureblt),
	)
	if ret == 0 {
		return nil, fmt.Errorf("BitBlt failed: %w", err)
	}

	var bi bitmapInfo
	bi.BmiHeader.BiSize = uint32(unsafe.Sizeof(bi.BmiHeader))
	bi.BmiHeader.BiWidth = int32(w)
	bi.BmiHeader.BiHeight = -int32(h) // top-down DIB
	bi.BmiHeader.BiPlanes = 1
	bi.BmiHeader.BiBitCount = 32
	bi.BmiHeader.BiCompression = biRGB

	buf := make([]byte, w*h*4)
	lines, _, err := procGetDIBits.Call(
		hdcMem,
		hBitmap,
		0, uintptr(h),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&bi)),
		dibRGBColors,
	)
	if lines == 0 {
		return nil, fmt.Errorf("GetDIBits failed: %w", err)
	}

	// Convert BGRA (Windows DIB) to RGBA in-place.
	for i := 0; i < len(buf); i += 4 {
		buf[i], buf[i+2] = buf[i+2], buf[i]
		buf[i+3] = 255
	}

	return &image.RGBA{
		Pix:    buf,
		Stride: w * 4,
		Rect:   image.Rect(0, 0, w, h),
	}, nil
}
