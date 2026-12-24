// SPDX-License-Identifier: AGPL-3.0-or-later

package server_test

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

const (
	loginLimitPerIP      = 10
	loginLimitPerAccount = 30
)

// signIn posts credentials from the given address and returns the status.
func signIn(h http.Handler, ip, email, password string) int {
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login",
		bytes.NewBufferString(fmt.Sprintf(`{"email":%q,"password":%q}`, email, password)))
	req.RemoteAddr = ip + ":4000"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

func TestServer_LoginLimitsFailuresPerAddress(t *testing.T) {
	t.Parallel()
	f := newBandFixture(t)
	for i := range loginLimitPerIP {
		// Trying other accounts must not give extra attempts.
		if code := signIn(f.h, "203.0.113.1", fmt.Sprintf("user%d@example.com", i), "wrong"); code != http.StatusUnauthorized {
			t.Fatalf("failure %d = %d, want 401", i+1, code)
		}
	}
	if code := signIn(f.h, "203.0.113.1", f.owner.Email, "Str0ng!Pass"); code != http.StatusTooManyRequests {
		t.Errorf("sign-in past the limit = %d, want 429", code)
	}
	if code := signIn(f.h, "203.0.113.2", f.owner.Email, "Str0ng!Pass"); code != http.StatusOK {
		t.Errorf("sign-in from another address = %d, want 200", code)
	}
}

func TestServer_LoginLimitsFailuresPerAccount(t *testing.T) {
	t.Parallel()
	f := newBandFixture(t)
	// Existing and unknown accounts are limited alike, so the limit does not
	// tell which emails are registered.
	for _, email := range []string{f.owner.Email, "ghost@example.com"} {
		for i := range loginLimitPerAccount {
			if code := signIn(f.h, fmt.Sprintf("203.0.113.%d", i), email, "wrong"); code != http.StatusUnauthorized {
				t.Fatalf("%s: failure %d = %d, want 401", email, i+1, code)
			}
		}
		if code := signIn(f.h, "198.51.100.1", " "+email+" ", "wrong"); code != http.StatusTooManyRequests {
			t.Errorf("%s: failure past the limit = %d, want 429", email, code)
		}
	}
	if code := signIn(f.h, "198.51.100.1", f.member.Email, "Str0ng!Pass"); code != http.StatusOK {
		t.Errorf("sign-in to another account = %d, want 200", code)
	}
}

func TestServer_LoginDoesNotLimitSuccesses(t *testing.T) {
	t.Parallel()
	f := newBandFixture(t)
	for i := range loginLimitPerIP + 1 {
		if code := signIn(f.h, "203.0.113.1", f.owner.Email, "Str0ng!Pass"); code != http.StatusOK {
			t.Fatalf("sign-in %d = %d, want 200", i+1, code)
		}
	}
}
