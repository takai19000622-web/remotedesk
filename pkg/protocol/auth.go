package protocol

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"
)

const (
	// PBKDF2Iterations is the shared iteration count for Web Crypto and Go key derivation.
	PBKDF2Iterations = 100_000
	// DerivedKeyLen is the derived symmetric key length in bytes (256-bit).
	DerivedKeyLen = 32
	// NonceBytes is the challenge nonce length in bytes.
	NonceBytes = 32
	// SaltBytes is the PBKDF2 salt length in bytes.
	SaltBytes = 16
)

// RandomHex generates n cryptographically random bytes encoded as lowercase hex.
func RandomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// GenerateDeviceID generates a 9-digit numeric device ID (range 100000000-999999999).
func GenerateDeviceID() (string, error) {
	max := big.NewInt(900_000_000)
	n, err := rand.Int(rand.Reader, max)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%09d", n.Int64()+100_000_000), nil
}

// NormalizeDeviceID strips spaces, dashes, and non-digit formatting from a device ID.
func NormalizeDeviceID(id string) string {
	var b strings.Builder
	b.Grow(9)
	for _, r := range id {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// FormatDeviceID formats a 9-digit device ID as "123 456 789".
func FormatDeviceID(id string) string {
	norm := NormalizeDeviceID(id)
	if len(norm) != 9 {
		return norm
	}
	return norm[0:3] + " " + norm[3:6] + " " + norm[6:9]
}

// GeneratePassword creates an easy-to-type random 8-character alphanumeric password
// avoiding visually ambiguous characters (0/O, 1/I/l).
func GeneratePassword(length int) (string, error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghjkmnpqrstuvwxyz23456789"
	if length <= 0 {
		length = 8
	}
	out := make([]byte, length)
	max := big.NewInt(int64(len(alphabet)))
	for i := range out {
		idx, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		out[i] = alphabet[idx.Int64()]
	}
	return string(out), nil
}

// DeriveKey derives a 32-byte key from a plaintext password and hex-encoded salt
// using PBKDF2-HMAC-SHA256, matching the browser Web Crypto API implementation.
func DeriveKey(password, saltHex string, iterations int) ([]byte, error) {
	salt, err := hex.DecodeString(saltHex)
	if err != nil {
		return nil, fmt.Errorf("invalid salt hex: %w", err)
	}
	if iterations <= 0 {
		iterations = PBKDF2Iterations
	}
	return pbkdf2.Key(sha256.New, password, salt, iterations, DerivedKeyLen)
}

// ComputeAuthProof computes hex(HMAC-SHA256(key, nonceHex + ":" + sessionID)).
func ComputeAuthProof(key []byte, nonceHex, sessionID string) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(nonceHex))
	mac.Write([]byte(":"))
	mac.Write([]byte(sessionID))
	return hex.EncodeToString(mac.Sum(nil))
}

// VerifyAuthProof performs a constant-time comparison of the client's HMAC proof.
func VerifyAuthProof(password, saltHex string, iterations int, nonceHex, sessionID, proofHex string) (bool, error) {
	key, err := DeriveKey(password, saltHex, iterations)
	if err != nil {
		return false, err
	}
	expected := ComputeAuthProof(key, nonceHex, sessionID)
	gotBytes, err := hex.DecodeString(strings.ToLower(strings.TrimSpace(proofHex)))
	if err != nil {
		return false, nil
	}
	expBytes, err := hex.DecodeString(expected)
	if err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare(gotBytes, expBytes) == 1, nil
}
