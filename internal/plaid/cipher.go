package plaid

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
)

const (
	tokenKeyVersion = 1
	tokenAAD        = "budget-plaid-access-token-v1"
	tokenNonceSize  = 12
	tokenKeySize    = 32
)

// TokenKeyVersion is the access token encryption key version.
const TokenKeyVersion = tokenKeyVersion

// EncryptAccessToken encrypts a Plaid access token.
// keyB64 must contain a base64-encoded 32-byte key.
func EncryptAccessToken(keyB64, token string) ([]byte, error) {
	key, err := decodeTokenKey(keyB64)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create access token cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create access token cipher: %w", err)
	}
	nonce := make([]byte, tokenNonceSize)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("create access token nonce: %w", err)
	}
	sealed := gcm.Seal(nil, nonce, []byte(token), []byte(tokenAAD))
	out := make([]byte, 0, len(nonce)+len(sealed))
	out = append(out, nonce...)
	out = append(out, sealed...)
	return out, nil
}

// DecryptAccessToken decrypts a Plaid access token.
// keyB64 must contain a base64-encoded 32-byte key.
func DecryptAccessToken(keyB64 string, blob []byte) (string, error) {
	key, err := decodeTokenKey(keyB64)
	if err != nil {
		return "", err
	}
	if len(blob) < tokenNonceSize+1 {
		return "", fmt.Errorf("access token data is not valid")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("create access token cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("create access token cipher: %w", err)
	}
	nonce := blob[:tokenNonceSize]
	ciphertext := blob[tokenNonceSize:]
	plain, err := gcm.Open(nil, nonce, ciphertext, []byte(tokenAAD))
	if err != nil {
		return "", fmt.Errorf("decrypt access token: invalid key or data")
	}
	return string(plain), nil
}

func decodeTokenKey(keyB64 string) ([]byte, error) {
	if keyB64 == "" {
		return nil, fmt.Errorf("plaid token key is required")
	}
	key, err := base64.StdEncoding.DecodeString(keyB64)
	if err != nil {
		return nil, fmt.Errorf("decode plaid token key: %w", err)
	}
	if len(key) != tokenKeySize {
		return nil, fmt.Errorf("plaid token key must be 32 bytes")
	}
	return key, nil
}
