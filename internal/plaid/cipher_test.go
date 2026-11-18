package plaid

import (
	"bytes"
	"encoding/base64"
	"testing"
)

func TestEncryptDecryptAccessTokenRoundTrip(t *testing.T) {
	key := bytes.Repeat([]byte{7}, 32)
	keyB64 := base64.StdEncoding.EncodeToString(key)

	blob, err := EncryptAccessToken(keyB64, "access-sandbox-token")
	if err != nil {
		t.Fatalf("EncryptAccessToken: %v", err)
	}
	if len(blob) < 12+1 {
		t.Fatalf("blob too short: %d", len(blob))
	}

	got, err := DecryptAccessToken(keyB64, blob)
	if err != nil {
		t.Fatalf("DecryptAccessToken: %v", err)
	}
	if got != "access-sandbox-token" {
		t.Fatalf("got %q, want access token", got)
	}

	blob2, err := EncryptAccessToken(keyB64, "access-sandbox-token")
	if err != nil {
		t.Fatalf("EncryptAccessToken second: %v", err)
	}
	if bytes.Equal(blob, blob2) {
		t.Fatal("ciphertext must use a random nonce")
	}
}

func TestDecryptAccessTokenWrongKey(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1}, 32))
	other := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{2}, 32))

	blob, err := EncryptAccessToken(key, "secret")
	if err != nil {
		t.Fatalf("EncryptAccessToken: %v", err)
	}
	if _, err := DecryptAccessToken(other, blob); err == nil {
		t.Fatal("expected error for wrong key")
	}
}

func TestTokenKeyValidation(t *testing.T) {
	short := base64.StdEncoding.EncodeToString([]byte{1, 2, 3})
	if _, err := EncryptAccessToken(short, "secret"); err == nil {
		t.Fatal("expected error for short key")
	}
	if _, err := EncryptAccessToken("", "secret"); err == nil {
		t.Fatal("expected error for empty key")
	}
	if _, err := EncryptAccessToken("%%%notbase64%%%", "secret"); err == nil {
		t.Fatal("expected error for invalid base64 key")
	}
}
