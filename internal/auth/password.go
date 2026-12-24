// SPDX-License-Identifier: AGPL-3.0-or-later

// Package auth provides password hashing, session token generation, and
// access-control domain types (User, Band, Membership) for Repertório.
package auth

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ErrWeakPassword is returned when a password does not meet minimum security requirements.
var ErrWeakPassword = errors.New("password must be at least 8 characters and include uppercase, lowercase, digit, and special character")

// ValidatePassword checks that password meets the minimum security rules:
// at least 8 characters, with uppercase, lowercase, digit, and special character.
func ValidatePassword(password string) error {
	if utf8.RuneCountInString(password) < 8 {
		return ErrWeakPassword
	}
	var hasUpper, hasLower, hasDigit, hasSpecial bool
	for _, r := range password {
		switch {
		case unicode.IsUpper(r):
			hasUpper = true
		case unicode.IsLower(r):
			hasLower = true
		case unicode.IsDigit(r):
			hasDigit = true
		case unicode.IsPunct(r) || unicode.IsSymbol(r):
			hasSpecial = true
		}
	}
	if !hasUpper || !hasLower || !hasDigit || !hasSpecial {
		return ErrWeakPassword
	}
	return nil
}

const (
	pbkdf2Iterations = 210_000
	saltBytes        = 16
	keyBytes         = 32
)

// User represents a registered account in Repertório along with lifecycle
// timestamps in unix seconds (DeletedAt is 0 while active). Locale is the default
// language the user chose, or empty when they never chose one.
type User struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	Phone     string `json:"phone,omitempty"`
	Name      string `json:"name"`
	IsAdmin   bool   `json:"isAdmin"`
	Locale    string `json:"locale,omitempty"`
	CreatedAt int64  `json:"createdAt,omitempty"`
	UpdatedAt int64  `json:"updatedAt,omitempty"`
	DeletedAt int64  `json:"deletedAt,omitempty"`
}

// Band represents a musical group that owns a set of songs (1-n) along with lifecycle
// timestamps in unix seconds (DeletedAt is 0 while active).
type Band struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Role      string `json:"role,omitempty"`
	CreatedAt int64  `json:"createdAt,omitempty"`
	UpdatedAt int64  `json:"updatedAt,omitempty"`
	DeletedAt int64  `json:"deletedAt,omitempty"`
}

// HashPassword hashes a plaintext password with a random salt using PBKDF2-HMAC-SHA256.
// Output format: pbkdf2-sha256$<iterations>$<base64-salt>$<base64-hash>
func HashPassword(password string) (string, error) {
	if strings.TrimSpace(password) == "" {
		return "", errors.New("password cannot be empty")
	}

	salt := make([]byte, saltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate password salt: %w", err)
	}

	derived, err := pbkdf2.Key(sha256.New, password, salt, pbkdf2Iterations, keyBytes)
	if err != nil {
		return "", fmt.Errorf("derive password key: %w", err)
	}

	return fmt.Sprintf(
		"pbkdf2-sha256$%d$%s$%s",
		pbkdf2Iterations,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(derived),
	), nil
}

// VerifyPassword checks a plaintext password against an encoded PBKDF2 hash
// using constant-time comparison to avoid timing side channels.
func VerifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false
	}

	iterations, err := strconv.Atoi(parts[1])
	if err != nil || iterations <= 0 {
		return false
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil || len(salt) == 0 {
		return false
	}

	expected, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil || len(expected) == 0 {
		return false
	}

	actual, err := pbkdf2.Key(sha256.New, password, salt, iterations, len(expected))
	if err != nil {
		return false
	}

	return subtle.ConstantTimeCompare(actual, expected) == 1
}

// SpendVerification does the work of checking password without having a hash to
// check it against. Call it when an account does not exist, so that the reply
// takes as long as for one that does.
func SpendVerification(password string) {
	// Same cost settings as HashPassword; the values themselves do not matter.
	_, _ = pbkdf2.Key(sha256.New, password, make([]byte, saltBytes), pbkdf2Iterations, keyBytes)
}

// NewSessionToken generates a cryptographically random 32-byte hex session token.
func NewSessionToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate session token: %w", err)
	}
	return hex.EncodeToString(buf), nil
}
