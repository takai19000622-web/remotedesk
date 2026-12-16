package capture

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/remotedesk/remotedesk/pkg/protocol"
)

// FindFFmpeg locates ffmpeg next to the agent executable or on PATH.
func FindFFmpeg() string {
	exeName := "ffmpeg"
	if runtime.GOOS == "windows" {
		exeName = "ffmpeg.exe"
	}
	if self, err := os.Executable(); err == nil {
		local := filepath.Join(filepath.Dir(self), exeName)
		if info, err := os.Stat(local); err == nil && !info.IsDir() {
			return local
		}
	}
	if p, err := exec.LookPath(exeName); err == nil {
		return p
	}
	return ""
}

// DetectBestH264Encoder checks which low-latency H.264 encoder is supported by the local FFmpeg build.
func DetectBestH264Encoder(ffmpegPath string) string {
	out, err := exec.Command(ffmpegPath, "-hide_banner", "-encoders").CombinedOutput()
	if err != nil {
		return "libx264"
	}
	text := string(out)
	candidates := []string{"h264_nvenc", "h264_qsv", "h264_amf", "h264_mf", "libx264"}
	if runtime.GOOS != "windows" {
		candidates = []string{"libx264"}
	}
	for _, enc := range candidates {
		if strings.Contains(text, enc) {
			return enc
		}
	}
	return "libx264"
}

// RunWindowsFFmpegH264 launches FFmpeg on Windows capturing the specified monitor and
// emits Annex-B H.264 access units to onSample suitable for pion/webrtc TrackLocalStaticSample.
func RunWindowsFFmpegH264(
	ctx context.Context,
	ffmpegPath string,
	mon protocol.MonitorInfo,
	settings StreamSettings,
	onSample func(au []byte, duration time.Duration),
) error {
	fps := settings.FPS
	if fps <= 0 {
		fps = 30
	}
	bitrate := settings.BitrateKbps
	if bitrate <= 0 {
		bitrate = 2500
	}
	maxW := settings.MaxWidth
	if maxW <= 0 {
		maxW = 1280
	}
	encoder := DetectBestH264Encoder(ffmpegPath)

	args := buildWindowsFFmpegArgs(mon, fps, maxW, bitrate, encoder)
	cmd := exec.CommandContext(ctx, ffmpegPath, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start ffmpeg: %w", err)
	}

	frameDur := time.Second / time.Duration(fps)
	readErr := StreamAnnexBNALUs(ctx, stdout, frameDur, onSample)
	_ = cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if readErr != nil && readErr != io.EOF {
		return fmt.Errorf("ffmpeg h264 stream (%s): %w (%s)", encoder, readErr, strings.TrimSpace(stderrBuf.String()))
	}
	return nil
}

func buildWindowsFFmpegArgs(mon protocol.MonitorInfo, fps, maxW, bitrateKbps int, encoder string) []string {
	scaleFilter := fmt.Sprintf("scale='min(%d,iw)':-2,format=yuv420p", maxW)
	args := []string{
		"-hide_banner",
		"-loglevel", "error",
		"-f", "gdigrab",
		"-framerate", strconv.Itoa(fps),
		"-offset_x", strconv.Itoa(mon.OffsetX),
		"-offset_y", strconv.Itoa(mon.OffsetY),
		"-video_size", fmt.Sprintf("%dx%d", mon.Width, mon.Height),
		"-draw_mouse", "1",
		"-i", "desktop",
		"-vf", scaleFilter,
		"-c:v", encoder,
		"-b:v", fmt.Sprintf("%dk", bitrateKbps),
		"-maxrate", fmt.Sprintf("%dk", bitrateKbps*12/10),
		"-bufsize", fmt.Sprintf("%dk", bitrateKbps),
		"-g", strconv.Itoa(fps * 2),
		"-bf", "0",
	}

	switch encoder {
	case "libx264":
		args = append(args, "-preset", "ultrafast", "-tune", "zerolatency", "-profile:v", "constrained_baseline")
	case "h264_nvenc":
		args = append(args, "-preset", "p1", "-tune", "ull", "-zerolatency", "1", "-profile:v", "baseline")
	case "h264_mf":
		args = append(args, "-rate_control", "cbr", "-scenario", "live_streaming")
	default:
		args = append(args, "-profile:v", "baseline")
	}

	args = append(args, "-f", "h264", "pipe:1")
	return args
}

// StreamAnnexBNALUs reads an Annex-B H.264 byte stream and groups NAL units into
// complete access units (SPS+PPS+IDR or P-slice) before invoking onSample.
func StreamAnnexBNALUs(
	ctx context.Context,
	r io.Reader,
	frameDuration time.Duration,
	onSample func(au []byte, duration time.Duration),
) error {
	br := bufio.NewReaderSize(r, 256*1024)
	var acc bytes.Buffer
	var nalBuf bytes.Buffer
	var zeroCount int
	inNAL := false

	flushNAL := func() {
		if nalBuf.Len() == 0 {
			return
		}
		nal := nalBuf.Bytes()
		nalType := nal[0] & 0x1F
		nalBuf.Reset()

		// Append start code + NAL unit to current access unit.
		acc.Write([]byte{0x00, 0x00, 0x00, 0x01})
		acc.Write(nal)

		// NAL types 1 (non-IDR slice) and 5 (IDR slice) terminate an access unit for single-slice encoding.
		if nalType == 1 || nalType == 5 {
			au := make([]byte, acc.Len())
			copy(au, acc.Bytes())
			acc.Reset()
			onSample(au, frameDuration)
		}
	}

	buf := make([]byte, 32*1024)
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		n, err := br.Read(buf)
		if n > 0 {
			for i := 0; i < n; i++ {
				b := buf[i]
				if b == 0 {
					zeroCount++
					continue
				}
				if b == 1 && zeroCount >= 2 {
					// Start code encountered! Flush any trailing extra zeros (beyond 3-byte start code) into previous NAL.
					if inNAL {
						for z := 0; z < zeroCount-3; z++ {
							nalBuf.WriteByte(0)
						}
						flushNAL()
					}
					inNAL = true
					zeroCount = 0
					continue
				}
				if inNAL {
					for z := 0; z < zeroCount; z++ {
						nalBuf.WriteByte(0)
					}
					nalBuf.WriteByte(b)
				}
				zeroCount = 0
			}
		}
		if err != nil {
			if inNAL {
				flushNAL()
			}
			return err
		}
	}
}
