package protocol

import (
	"encoding/hex"
	"testing"
)

func TestDeviceIDGenerationAndFormatting(t *testing.T) {
	id, err := GenerateDeviceID()
	if err != nil {
		t.Fatalf("GenerateDeviceID failed: %v", err)
	}
	if len(id) != 9 {
		t.Fatalf("expected 9-digit id, got %q", id)
	}
	formatted := FormatDeviceID(id)
	if len(formatted) != 11 || formatted[3] != ' ' || formatted[7] != ' ' {
		t.Fatalf("unexpected formatted ID: %q", formatted)
	}
	if got := NormalizeDeviceID(" 123-456 789 "); got != "123456789" {
		t.Fatalf("NormalizeDeviceID mismatch: got %q", got)
	}
}

func TestAuthChallengeResponseVector(t *testing.T) {
	// Deterministic test vector also verified on the Web Crypto TypeScript side.
	password := "TestPass123!"
	saltHex := "00112233445566778899aabbccddeeff"
	nonceHex := "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"
	sessionID := "sess-vector-001"

	key, err := DeriveKey(password, saltHex, PBKDF2Iterations)
	if err != nil {
		t.Fatalf("DeriveKey failed: %v", err)
	}
	proof := ComputeAuthProof(key, nonceHex, sessionID)
	t.Logf("vector key=%s proof=%s", hex.EncodeToString(key), proof)

	ok, err := VerifyAuthProof(password, saltHex, PBKDF2Iterations, nonceHex, sessionID, proof)
	if err != nil || !ok {
		t.Fatalf("expected valid proof to verify, ok=%v err=%v", ok, err)
	}

	ok, err = VerifyAuthProof("WrongPassword", saltHex, PBKDF2Iterations, nonceHex, sessionID, proof)
	if err != nil || ok {
		t.Fatalf("expected wrong password to fail, ok=%v err=%v", ok, err)
	}

	ok, err = VerifyAuthProof(password, saltHex, PBKDF2Iterations, nonceHex, "different-session", proof)
	if err != nil || ok {
		t.Fatalf("expected mismatched sessionID to fail, ok=%v err=%v", ok, err)
	}
}
