// SPDX-License-Identifier: AGPL-3.0-or-later

// Package sealed encrypts small secrets, such as third-party tokens, before
// they are written to the database or handed to the browser.
package sealed

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"errors"
	"fmt"
)

// KeySize is the length of a key in bytes, selecting AES-256.
const KeySize = 32

// ErrInvalid is returned for text that was altered, sealed with another key, or
// sealed for another context.
var ErrInvalid = errors.New("sealed: cannot open text")

// Box seals and opens text with one key using AES-256-GCM.
type Box struct {
	aead cipher.AEAD
}

// NewBox creates a Box from a key of KeySize random bytes.
func NewBox(key []byte) (*Box, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("sealed: key must have %d bytes, got %d", KeySize, len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("sealed: %w", err)
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, fmt.Errorf("sealed: %w", err)
	}
	return &Box{aead: aead}, nil
}

// Seal encrypts text into URL-safe base64. sealedFor names what the text belongs
// to, such as a user ID, and must be repeated to open it, so a value copied to
// another user's row is useless.
func (b *Box) Seal(text, sealedFor string) string {
	return base64.RawURLEncoding.EncodeToString(b.aead.Seal(nil, nil, []byte(text), []byte(sealedFor)))
}

// Open decrypts text produced by Seal, or returns ErrInvalid.
func (b *Box) Open(text, sealedFor string) (string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(text)
	if err != nil {
		return "", ErrInvalid
	}
	plain, err := b.aead.Open(nil, nil, raw, []byte(sealedFor))
	if err != nil {
		return "", ErrInvalid
	}
	return string(plain), nil
}
