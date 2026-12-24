// SPDX-License-Identifier: AGPL-3.0-or-later

package server_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"software.drimotta.dev/repertorio/internal/mailer"
	"software.drimotta.dev/repertorio/internal/server"
)

// blockedMailer stands in for a slow mail server: Send ends when told to.
type blockedMailer struct {
	spyMailer
	release chan struct{}
}

func (m *blockedMailer) Send(ctx context.Context, msg mailer.Message) error {
	select {
	case <-m.release:
		return m.spyMailer.Send(ctx, msg)
	case <-ctx.Done():
		return ctx.Err()
	}
}

// TestServer_ForgotPasswordDoesNotWaitForTheEmail checks that the reply does not
// depend on work that is only done for emails with an account.
func TestServer_ForgotPasswordDoesNotWaitForTheEmail(t *testing.T) {
	t.Parallel()
	f := newBandFixture(t)
	mail := &blockedMailer{release: make(chan struct{})}
	srv := server.New(f.st, nil).WithMailer(mail).WithBaseURL("https://real.example")
	h := srv.Handler()

	ctx, cancel := context.WithCancel(context.Background())
	replied := make(chan int, 1)
	go func() {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/auth/forgot-password",
			strings.NewReader(`{"email":"`+f.member.Email+`"}`)))
		replied <- rec.Code
	}()
	select {
	case code := <-replied:
		if code != http.StatusOK {
			t.Errorf("reply = %d, want 200", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the reply waited for the email to be sent")
	}

	// net/http cancels the request once it is answered; the email must survive it.
	cancel()
	close(mail.release)
	if err := srv.WaitForBackground(context.Background()); err != nil {
		t.Fatalf("WaitForBackground: %v", err)
	}
	if sent := mail.messages(); len(sent) != 1 || !strings.Contains(sent[0].Body, "https://real.example/reset-password/") {
		t.Errorf("sent %+v, want one email with the link", sent)
	}
}
