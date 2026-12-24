// SPDX-License-Identifier: AGPL-3.0-or-later

package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"software.drimotta.dev/repertorio/internal/store"
)

// TestSQLiteStore_UnknownEmailTakesAsLongAsWrongPassword checks that the time a
// failed sign-in takes does not tell which emails have an account. It is not
// parallel, so that other tests do not disturb the clock.
func TestSQLiteStore_UnknownEmailTakesAsLongAsWrongPassword(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	if _, err := s.CreateUser(ctx, "rita@example.com", "", "Rita", "Str0ng!Pass"); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	// The fastest of several tries is the one least affected by other programs.
	fastest := func(email string) time.Duration {
		best := time.Hour
		for range 5 {
			start := time.Now()
			if _, err := s.AuthenticateUser(ctx, email, "Wr0ng!Pass"); !errors.Is(err, store.ErrUnauthorized) {
				t.Fatalf("AuthenticateUser(%s) = %v, want ErrUnauthorized", email, err)
			}
			best = min(best, time.Since(start))
		}
		return best
	}
	known, unknown := fastest("rita@example.com"), fastest("ghost@example.com")
	// Without the extra work the gap is about forty times, so half is a safe line.
	if unknown < known/2 {
		t.Errorf("unknown email took %v, a known one %v", unknown, known)
	}
}
