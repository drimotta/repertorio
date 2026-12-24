// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"fmt"
	"testing"
	"time"
)

func TestRateLimiter_RefundGivesAnAttemptBack(t *testing.T) {
	t.Parallel()
	l, now := newRateLimiter(2, time.Minute), time.Unix(1000, 0)
	l.allow("a", now)
	l.allow("a", now)
	l.refund("a")
	if !l.allow("a", now) {
		t.Error("attempt after a refund was refused")
	}
	if l.allow("a", now) {
		t.Error("a refund gave back more than one attempt")
	}
	l.refund("unknown") // Must not panic.
}

func TestRateLimiter_ForgetsIdleKeys(t *testing.T) {
	t.Parallel()
	l, now := newRateLimiter(2, time.Minute), time.Unix(1000, 0)
	for i := range 1000 {
		l.allow(fmt.Sprint(i), now)
	}
	l.allow("late", now.Add(2*time.Minute))
	if len(l.hits) != 1 {
		t.Errorf("%d keys kept, want only the active one", len(l.hits))
	}
}
