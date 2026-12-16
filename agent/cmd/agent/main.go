package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/remotedesk/remotedesk/agent/internal/capture"
	"github.com/remotedesk/remotedesk/agent/internal/config"
	"github.com/remotedesk/remotedesk/agent/internal/dashboard"
	"github.com/remotedesk/remotedesk/agent/internal/input"
	"github.com/remotedesk/remotedesk/agent/internal/session"
	"github.com/remotedesk/remotedesk/pkg/protocol"
)

func main() {
	var (
		serverURL     = flag.String("server", envOrDefault("REMOTEDESK_SERVER", "ws://127.0.0.1:8080/ws"), "Signaling server WebSocket URL")
		webURL        = flag.String("web-url", envOrDefault("REMOTEDESK_WEB_URL", ""), "Public Web PWA URL for QR code generation")
		deviceID      = flag.String("id", envOrDefault("REMOTEDESK_ID", ""), "Override 9-digit device ID")
		password      = flag.String("password", envOrDefault("REMOTEDESK_PASSWORD", ""), "Set custom session password")
		mode          = flag.String("mode", envOrDefault("REMOTEDESK_MODE", "auto"), "Video mode: auto | h264 | mjpeg")
		dashboardAddr = flag.String("dashboard", envOrDefault("REMOTEDESK_DASHBOARD", "127.0.0.1:19800"), "Localhost status dashboard address (empty to disable)")
		configPath    = flag.String("config", "", "Path to config.json")
	)
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cfg, err := config.Load(*configPath)
	if err != nil {
		logger.Error("failed to load config", "err", err)
		os.Exit(1)
	}
	if *serverURL != "" {
		cfg.ServerURL = *serverURL
	}
	if *webURL != "" {
		cfg.WebURL = *webURL
	}
	if norm := protocol.NormalizeDeviceID(*deviceID); len(norm) == 9 {
		cfg.DeviceID = norm
	}
	if *password != "" {
		_ = cfg.SetPassword(*password, false)
	}
	if *mode != "" {
		cfg.PreferredMode = *mode
	}

	inj := input.NewPlatformInjector()
	capEngine := capture.NewPlatformCapturer(inj, cfg.PreferredMode)
	mgr := session.NewManager(cfg, inj, capEngine, logger)

	var mockStateFn func() any
	if mi, ok := any(inj).(interface{ SnapshotState() any }); ok {
		mockStateFn = mi.SnapshotState
	}

	fmt.Println("====================================================")
	fmt.Println("  RemoteDesk Host Agent")
	fmt.Printf("  裝置 ID  : %s\n", protocol.FormatDeviceID(cfg.DeviceID))
	fmt.Printf("  連線密碼 : %s\n", cfg.ActivePassword())
	fmt.Printf("  信令位址 : %s\n", cfg.ServerURL)
	info := capEngine.ScreenInfo(0)
	fmt.Printf("  影像引擎 : %s (%dx%d, %d 螢幕)\n", info.VideoMode, info.Width, info.Height, len(info.Monitors))
	if *dashboardAddr != "" {
		fmt.Printf("  本機面板 : http://%s\n", *dashboardAddr)
	}
	fmt.Println("====================================================")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if *dashboardAddr != "" {
		dash := dashboard.New(cfg, mgr, mockStateFn)
		dashSrv := &http.Server{
			Addr:              *dashboardAddr,
			Handler:           dash.Handler(),
			ReadHeaderTimeout: 5 * time.Second,
		}
		go func() {
			if err := dashSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				logger.Warn("dashboard server stopped", "err", err)
			}
		}()
		defer func() {
			sCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_ = dashSrv.Shutdown(sCtx)
		}()
	}

	if err := mgr.Run(ctx); err != nil && ctx.Err() == nil {
		logger.Error("agent exited with error", "err", err)
		os.Exit(1)
	}
}

func envOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
