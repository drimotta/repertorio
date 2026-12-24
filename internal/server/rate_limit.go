// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"sync"
	"time"
)

// rateWindow is the period over which every rate limit counts.
const rateWindow = 15 * time.Minute

// rateLimiter caps how many attempts each key, such as an address, can make in
// a sliding window. It lives in memory, so a restart forgets every attempt.
type rateLimiter struct {
	mu      sync.Mutex
	maxReqs int
	window  time.Duration
	hits    map[string][]time.Time
}

func newRateLimiter(maxReqs int, window time.Duration) *rateLimiter {
	return &rateLimiter{
		maxReqs: maxReqs,
		window:  window,
		hits:    make(map[string][]time.Time),
	}
}

// allow records an attempt for key and reports whether the caller is still
// within the rate limit window.
func (l *rateLimiter) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	kept := l.recent(key, now)
	if len(kept) >= l.maxReqs {
		l.hits[key] = kept
		return false
	}
	l.hits[key] = append(kept, now)
	return true
}

// recent returns the attempts of key still inside the window. Callers hold mu.
func (l *rateLimiter) recent(key string, now time.Time) []time.Time {
	cutoff := now.Add(-l.window)
	kept := l.hits[key][:0]
	for _, ts := range l.hits[key] {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	return kept
}
