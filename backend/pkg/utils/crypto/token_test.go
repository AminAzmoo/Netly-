package crypto

import (
	"encoding/hex"
	"strings"
	"testing"
)

func TestGenerateSecureToken(t *testing.T) {
	token, err := GenerateSecureToken()
	if err != nil {
		t.Fatalf("Failed to generate token: %v", err)
	}

	// Check prefix
	if !strings.HasPrefix(token, "node-") {
		t.Errorf("Token should start with 'node-', got %s", token)
	}

	// Check length
	// "node-" is 5 chars. 16 bytes hex encoded is 32 chars. Total 37.
	if len(token) != 37 {
		t.Errorf("Token length should be 37, got %d", len(token))
	}

	// Check uniqueness (basic check)
	token2, _ := GenerateSecureToken()
	if token == token2 {
		t.Error("Generated tokens should be unique")
	}
}

func TestHashToken(t *testing.T) {
	token := "node-1234567890abcdef1234567890abcdef"
	hash1 := HashToken(token)
	hash2 := HashToken(token)

	if hash1 != hash2 {
		t.Error("Hash should be deterministic")
	}

	if len(hash1) != 64 { // SHA-256 hex string length
		t.Errorf("Hash length should be 64, got %d", len(hash1))
	}

	// Verify it's actually a hex string
	_, err := hex.DecodeString(hash1)
	if err != nil {
		t.Errorf("Hash should be a valid hex string: %v", err)
	}
}
