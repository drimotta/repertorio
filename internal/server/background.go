// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"context"
	"log"
	"runtime/debug"
	"time"
)

const (
	backgroundMaxJobs = 10
	backgroundTimeout = 30 * time.Second
)

// backgroundJobs runs work that a reply should not wait for. Jobs live in memory
// only, so use it for work that a user can simply ask for again.
type backgroundJobs struct {
	// Holds one entry per running job, so its size is the limit.
	slots   chan struct{}
	timeout time.Duration
}

// newBackgroundJobs allows up to limit jobs at once, each for at most timeout.
func newBackgroundJobs(limit int, timeout time.Duration) *backgroundJobs {
	return &backgroundJobs{slots: make(chan struct{}, limit), timeout: timeout}
}

// start runs job on its own and reports whether there was room for it. The job
// gets its own context because a request's is cancelled as soon as it is answered.
func (b *backgroundJobs) start(job func(ctx context.Context)) bool {
	select {
	case b.slots <- struct{}{}:
	default:
		return false // Waiting for room here would hold up the reply.
	}
	go func() {
		defer func() { <-b.slots }()
		// Outside a request, net/http does not stop a panic from ending the program.
		defer func() {
			if p := recover(); p != nil {
				log.Printf("background job panicked: %v\n%s", p, debug.Stack())
			}
		}()
		ctx, cancel := context.WithTimeout(context.Background(), b.timeout)
		defer cancel()
		job(ctx)
	}()
	return true
}

// wait returns once no job is running, or with an error when ctx ends first.
func (b *backgroundJobs) wait(ctx context.Context) error {
	// Taking every slot is only possible when no job holds one.
	taken := 0
	defer func() {
		for range taken {
			<-b.slots
		}
	}()
	for range cap(b.slots) {
		select {
		case b.slots <- struct{}{}:
			taken++
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

// WaitForBackground waits for work that outlives its request, such as sending
// password reset emails. Call it before the program exits.
func (s *Server) WaitForBackground(ctx context.Context) error {
	return s.background.wait(ctx)
}
