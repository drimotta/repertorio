// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"context"
	"testing"
	"time"
)

func TestBackgroundJobs(t *testing.T) {
	t.Parallel()
	jobs := newBackgroundJobs(2, time.Minute)
	release := make(chan struct{})
	for range 2 {
		if !jobs.start(func(ctx context.Context) {
			if _, ok := ctx.Deadline(); !ok {
				t.Error("the job has no time limit")
			}
			<-release
		}) {
			t.Fatal("a job was refused with room to spare")
		}
	}
	if jobs.start(func(context.Context) {}) {
		t.Error("a third job started, over the limit of two")
	}

	short, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := jobs.wait(short); err == nil {
		t.Error("wait returned while jobs were still running")
	}
	close(release)
	if err := jobs.wait(context.Background()); err != nil {
		t.Errorf("wait after the jobs ended: %v", err)
	}
	// The room must be given back, even by a job that panics.
	if !jobs.start(func(context.Context) { panic("boom") }) {
		t.Error("no room after waiting")
	}
	if err := jobs.wait(context.Background()); err != nil {
		t.Errorf("wait after a panic: %v", err)
	}
}
