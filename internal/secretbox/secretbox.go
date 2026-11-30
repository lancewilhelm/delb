// Package secretbox encrypts credentials at rest with AES-256-GCM under a key
// derived from the server's auth secret.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
)

// MinSecretLength is the shortest auth secret that may protect credentials.
const MinSecretLength = 32

var (
	ErrShortSecret = errors.New("the auth secret is too short to encrypt credentials")
	ErrInvalid     = errors.New("invalid credential")
)

// Box seals values for one purpose. Each purpose derives its own key, so a
// value sealed for one feature cannot be opened by another.
type Box struct {
	aead cipher.AEAD
}

// New derives the key sha256(purpose || 0x00 || secret).
func New(secret, purpose string) (*Box, error) {
	if len(secret) < MinSecretLength {
		return nil, ErrShortSecret
	}
	h := sha256.New()
	_, _ = h.Write([]byte(purpose + "\x00"))
	_, _ = h.Write([]byte(secret))
	block, err := aes.NewCipher(h.Sum(nil))
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

// Seal returns base64(iv[12] || tag[16] || ciphertext). The additional data
// binds the value to its owner and field; Open must pass the same value.
func (b *Box) Seal(plaintext []byte, additionalData string) (string, error) {
	iv := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(iv); err != nil {
		return "", err
	}
	sealed := b.aead.Seal(nil, iv, plaintext, []byte(additionalData))
	split := len(sealed) - b.aead.Overhead()
	combined := make([]byte, 0, len(iv)+len(sealed))
	combined = append(combined, iv...)
	combined = append(combined, sealed[split:]...)
	combined = append(combined, sealed[:split]...)
	return base64.StdEncoding.EncodeToString(combined), nil
}

func (b *Box) Open(encoded, additionalData string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	ivLen, tagLen := b.aead.NonceSize(), b.aead.Overhead()
	if err != nil || len(raw) < ivLen+tagLen {
		return nil, ErrInvalid
	}
	sealed := make([]byte, 0, len(raw)-ivLen)
	sealed = append(sealed, raw[ivLen+tagLen:]...)
	sealed = append(sealed, raw[ivLen:ivLen+tagLen]...)
	plain, err := b.aead.Open(nil, raw[:ivLen], sealed, []byte(additionalData))
	if err != nil {
		return nil, ErrInvalid
	}
	return plain, nil
}
