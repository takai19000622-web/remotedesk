package main

import (
	"context"
	"encoding/json"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/remotedesk/remotedesk/server/internal/hub"
	"github.com/remotedesk/remotedesk/server/internal/turn"
)

func main() {
	var (
		addr           = flag.String("addr", envOrDefault("ADDR", ":8080"), "HTTP listen address")
		staticDir      = flag.String("static", envOrDefault("STATIC_DIR", "./web/dist"), "Path to built web PWA static directory")
		stunURLs       = flag.String("stun", envOrDefault("STUN_URLS", "stun:stun.l.google.com:19302,stun:stun.cloudflare.com:3478"), "Comma-separated STUN URLs")
		turnURLs       = flag.String("turn", envOrDefault("TURN_URLS", ""), "Comma-separated TURN URLs (e.g. turn:turn.example.com:3478)")
		turnSecret     = flag.String("turn-secret", envOrDefault("TURN_SECRET", ""), "Shared HMAC secret for coturn use-auth-secret")
		turnTTLSec     = flag.Int("turn-ttl", envIntOrDefault("TURN_TTL_SECONDS", 7200), "TURN ephemeral credential TTL in seconds")
		allowedOrigins = flag.String("allowed-origins", envOrDefault("ALLOWED_ORIGINS", ""), "Comma-separated WebSocket origin patterns (empty allows all)")
	)
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	signalHub := hub.New(hub.Options{
		TURNConfig: turn.Config{
			STUNURLs: splitCSV(*stunURLs),
			TURNURLs: splitCSV(*turnURLs),
			Secret:   strings.TrimSpace(*turnSecret),
			TTL:      time.Duration(*turnTTLSec) * time.Second,
		},
		AllowedOrigins: splitCSV(*allowedOrigins),
		Logger:         logger,
	})

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", signalHub.HandleWS)
	mux.HandleFunc("/api/signal/stream", signalHub.HandleSSE)
	mux.HandleFunc("/api/signal/send", signalHub.HandleSignalPost)
	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		hosts, sessions := signalHub.Stats()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":         "ok",
			"onlineHosts":    hosts,
			"activeSessions": sessions,
			"turnEnabled":    strings.TrimSpace(*turnURLs) != "" && strings.TrimSpace(*turnSecret) != "",
		})
	})

	// Serve built SPA static assets if directory exists.
	if info, err := os.Stat(*staticDir); err == nil && info.IsDir() {
		logger.Info("serving static web PWA", "dir", *staticDir)
		mux.Handle("/", spaFileServer(*staticDir))
	} else {
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = w.Write([]byte("RemoteDesk Signaling Server is running. Build web/dist to serve the Web PWA here.\n"))
		})
	}

	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		logger.Info("RemoteDesk signaling server listening", "addr", *addr)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("server failed", "err", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	logger.Info("shutting down server...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
}

func spaFileServer(root string) http.Handler {
	fs := http.FileServer(http.Dir(root))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqPath := filepath.Clean(strings.TrimPrefix(r.URL.Path, "/"))
		fullPath := filepath.Join(root, reqPath)
		if reqPath == "." || reqPath == "" {
			fs.ServeHTTP(w, r)
			return
		}
		if info, err := os.Stat(fullPath); err == nil && !info.IsDir() {
			fs.ServeHTTP(w, r)
			return
		}
		// SPA fallback to index.html for client-side routes
		http.ServeFile(w, r, filepath.Join(root, "index.html"))
	})
}

func splitCSV(v string) []string {
	var out []string
	for _, part := range strings.Split(v, ",") {
		if s := strings.TrimSpace(part); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func envOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envIntOrDefault(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}
