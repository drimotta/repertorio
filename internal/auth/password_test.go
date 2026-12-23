// SPDX-License-Identifier: AGPL-3.0-or-later

package auth_test

import (
	"testing"

	"software.drimotta.dev/repertorio/internal/auth"
)

func TestHashAndVerifyPassword(t *testing.T) {
	t.Parallel()

	hash, err := auth.HashPassword("super-secret-123")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if hash == "" || hash == "super-secret-123" {
		t.Fatalf("expected encoded hash, got %q", hash)
	}

	if !auth.VerifyPassword("super-secret-123", hash) {
		t.Fatalf("expected valid password to verify")
	}
	if auth.VerifyPassword("wrong-password", hash) {
		t.Fatalf("expected wrong password to fail verification")
	}
	if auth.VerifyPassword("super-secret-123", "malformed") {
		t.Fatalf("expected malformed hash to fail verification")
	}
}

func TestHashPasswordRejectsEmpty(t *testing.T) {
	t.Parallel()

	if _, err := auth.HashPassword(""); err == nil {
		t.Fatalf("expected error for empty password")
	}
	if _, err := auth.HashPassword("   "); err == nil {
		t.Fatalf("expected error for whitespace-only password")
	}
}

func TestValidatePassword(t *testing.T) {
	t.Parallel()

	valid := []string{
		"Str0ng!Pass",
		"Abcdef1!",
		"Mús1c@2026",
	}
	for _, pw := range valid {
		if err := auth.ValidatePassword(pw); err != nil {
			t.Errorf("expected %q to be valid, got %v", pw, err)
		}
	}

	invalid := []string{
		"",
		"Short1!",
		"alllowercase1!",
		"ALLUPPERCASE1!",
		"NoDigitsHere!",
		"NoSpecial123",
	}
	for _, pw := range invalid {
		if err := auth.ValidatePassword(pw); err == nil {
			t.Errorf("expected %q to be rejected", pw)
		}
	}
}
