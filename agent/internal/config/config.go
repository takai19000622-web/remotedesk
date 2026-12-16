package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"github.com/remotedesk/remotedesk/pkg/protocol"
)

// Config holds persisted and runtime settings for the Host Agent.
type Config struct {
	mu            sync.RWMutex
	path          string
	DeviceID      string `json:"deviceId"`
	FixedPassword string `json:"fixedPassword,omitempty"`
	ServerURL     string `json:"serverUrl"`
	WebURL        string `json:"webUrl,omitempty"`
	PreferredMode string `json:"preferredMode"` // "auto", "h264", "mjpeg", "mock"

	sessionPassword string
}

// DefaultConfigPath returns the OS-standard config file path for RemoteDesk Agent.
func DefaultConfigPath() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		dir = "."
	}
	return filepath.Join(dir, "RemoteDesk", "config.json")
}

// Load reads config from disk or initializes a new one with a random 9-digit Device ID.
func Load(path string) (*Config, error) {
	if path == "" {
		path = DefaultConfigPath()
	}
	cfg := &Config{
		path:          path,
		ServerURL:     "ws://127.0.0.1:8080/ws",
		PreferredMode: "auto",
	}

	data, err := os.ReadFile(path)
	if err == nil {
		_ = json.Unmarshal(data, cfg)
	}

	changed := false
	cfg.DeviceID = protocol.NormalizeDeviceID(cfg.DeviceID)
	if len(cfg.DeviceID) != 9 {
		id, err := protocol.GenerateDeviceID()
		if err != nil {
			return nil, err
		}
		cfg.DeviceID = id
		changed = true
	}
	if cfg.PreferredMode == "" {
		cfg.PreferredMode = "auto"
		changed = true
	}

	pw, err := protocol.GeneratePassword(8)
	if err != nil {
		return nil, err
	}
	cfg.sessionPassword = pw

	if changed {
		_ = cfg.Save()
	}
	return cfg, nil
}

// Save writes persistent settings to disk (excluding the ephemeral session password).
func (c *Config) Save() error {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(c.path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(c.path, b, 0o600)
}

// ActivePassword returns FixedPassword if configured, otherwise the current session password.
func (c *Config) ActivePassword() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.FixedPassword != "" {
		return c.FixedPassword
	}
	return c.sessionPassword
}

// SetPassword overrides the active session password (and clears fixed password if sessionOnly is true).
func (c *Config) SetPassword(pw string, persist bool) error {
	c.mu.Lock()
	if persist {
		c.FixedPassword = pw
		c.sessionPassword = pw
	} else {
		c.FixedPassword = ""
		c.sessionPassword = pw
	}
	c.mu.Unlock()
	if persist {
		return c.Save()
	}
	return nil
}

// RegenerateSessionPassword creates a fresh 8-character one-time password.
func (c *Config) RegenerateSessionPassword() (string, error) {
	pw, err := protocol.GeneratePassword(8)
	if err != nil {
		return "", err
	}
	c.mu.Lock()
	c.FixedPassword = ""
	c.sessionPassword = pw
	c.mu.Unlock()
	return pw, nil
}
