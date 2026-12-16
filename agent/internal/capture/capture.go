package capture

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"time"

	"github.com/remotedesk/remotedesk/pkg/protocol"
)

// StreamSettings controls dynamic video capture and encoding parameters.
type StreamSettings struct {
	MonitorIndex int
	MaxWidth     int
	FPS          int
	Quality      int // JPEG quality (30-95)
	BitrateKbps  int // H.264 target bitrate in kbps
}

// DefaultStreamSettings returns balanced defaults suitable for mobile & desktop connections.
func DefaultStreamSettings() StreamSettings {
	return StreamSettings{
		MonitorIndex: 0,
		MaxWidth:     1280,
		FPS:          20,
		Quality:      68,
		BitrateKbps:  2500,
	}
}

// Capturer abstracts screen capture across Windows (FFmpeg H.264 + pure Go GDI)
// and non-Windows interactive mock desktops.
type Capturer interface {
	ScreenInfo(activeMonitor int) protocol.ScreenInfo
	SupportsH264() bool
	CaptureJPEG(monitorIdx, maxWidth, quality int) ([]byte, int, int, error)
	StartH264(ctx context.Context, settings StreamSettings, onSample func(au []byte, duration time.Duration)) error
}

// ResizeRGBA scales an *image.RGBA cleanly to fit within maxWidth using fast area/nearest sampling.
func ResizeRGBA(src *image.RGBA, maxWidth int) *image.RGBA {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if maxWidth <= 0 || sw <= maxWidth {
		return src
	}
	dw := maxWidth
	dh := (sh * dw) / sw
	if dh < 2 {
		dh = 2
	}
	// Ensure even dimensions for cleaner video rendering.
	dw &^= 1
	dh &^= 1

	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		sy := (y * sh) / dh
		srcRow := sy * src.Stride
		dstRow := y * dst.Stride
		for x := 0; x < dw; x++ {
			sx := (x * sw) / dw
			si := srcRow + sx*4
			di := dstRow + x*4
			dst.Pix[di] = src.Pix[si]
			dst.Pix[di+1] = src.Pix[si+1]
			dst.Pix[di+2] = src.Pix[si+2]
			dst.Pix[di+3] = 255
		}
	}
	return dst
}

// EncodeJPEG encodes an RGBA image into a JPEG byte slice.
func EncodeJPEG(img image.Image, quality int) ([]byte, error) {
	if quality < 25 {
		quality = 25
	} else if quality > 95 {
		quality = 95
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
