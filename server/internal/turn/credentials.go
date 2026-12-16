package turn

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"time"

	"github.com/remotedesk/remotedesk/pkg/protocol"
)

// Config defines STUN/TURN server settings used to generate ICE configurations.
type Config struct {
	STUNURLs []string
	TURNURLs []string
	Secret   string
	TTL      time.Duration
}

// BuildICEServers generates a list of RTCIceServer entries for a specific session/peer.
// When Secret and TURNURLs are configured, time-limited coturn HMAC-SHA1 credentials
// (RFC / coturn use-auth-secret) are issued.
func (c Config) BuildICEServers(identity string) []protocol.ICEServer {
	var servers []protocol.ICEServer

	if len(c.STUNURLs) > 0 {
		servers = append(servers, protocol.ICEServer{
			URLs: append([]string(nil), c.STUNURLs...),
		})
	}

	if len(c.TURNURLs) > 0 && c.Secret != "" {
		ttl := c.TTL
		if ttl <= 0 {
			ttl = 2 * time.Hour
		}
		username, credential := GenerateCredentials(c.Secret, identity, time.Now().Add(ttl))
		servers = append(servers, protocol.ICEServer{
			URLs:       append([]string(nil), c.TURNURLs...),
			Username:   username,
			Credential: credential,
		})
	}

	return servers
}

// GenerateCredentials creates a coturn use-auth-secret username & HMAC-SHA1 password.
func GenerateCredentials(secret, identity string, expiresAt time.Time) (username, credential string) {
	if identity == "" {
		identity = "remotedesk"
	}
	username = fmt.Sprintf("%d:%s", expiresAt.Unix(), identity)
	mac := hmac.New(sha1.New, []byte(secret))
	mac.Write([]byte(username))
	credential = base64.StdEncoding.EncodeToString(mac.Sum(nil))
	return username, credential
}
