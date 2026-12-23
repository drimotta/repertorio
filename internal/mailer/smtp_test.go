// SPDX-License-Identifier: AGPL-3.0-or-later

package mailer_test

import (
	"bufio"
	"context"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"software.drimotta.dev/repertorio/internal/mailer"
)

func TestLoadSMTPConfigFromEnv(t *testing.T) {
	t.Run("returns nil when unconfigured", func(t *testing.T) {
		cfg, err := mailer.LoadSMTPConfig(func(string) string { return "" })
		if err != nil {
			t.Fatalf("LoadSMTPConfig unexpected error: %v", err)
		}
		if cfg != nil {
			t.Fatalf("expected nil config when env is empty, got %+v", cfg)
		}
	})

	t.Run("loads relay settings with defaults", func(t *testing.T) {
		env := map[string]string{
			"REPERTORIO_SMTP_HOST": "smtp-relay.gmail.com",
			"REPERTORIO_SMTP_FROM": "noreply@drimotta.dev",
		}
		cfg, err := mailer.LoadSMTPConfig(func(k string) string { return env[k] })
		if err != nil {
			t.Fatalf("LoadSMTPConfig failed: %v", err)
		}
		if cfg == nil {
			t.Fatalf("expected non-nil config")
		}
		if cfg.Host != "smtp-relay.gmail.com" {
			t.Errorf("Host = %q, want smtp-relay.gmail.com", cfg.Host)
		}
		if cfg.Port != "587" {
			t.Errorf("Port = %q, want 587", cfg.Port)
		}
		if cfg.From != "noreply@drimotta.dev" {
			t.Errorf("From = %q, want noreply@drimotta.dev", cfg.From)
		}
		if cfg.HeloDomain != "drimotta.dev" {
			t.Errorf("HeloDomain = %q, want drimotta.dev", cfg.HeloDomain)
		}
	})

	t.Run("errors when only one of host or from is set", func(t *testing.T) {
		_, err := mailer.LoadSMTPConfig(func(k string) string {
			if k == "REPERTORIO_SMTP_HOST" {
				return "smtp-relay.gmail.com"
			}
			return ""
		})
		if err == nil {
			t.Fatalf("expected error when REPERTORIO_SMTP_FROM is missing")
		}
	})
}

func TestSMTPSender_Send(t *testing.T) {
	t.Parallel()

	srv := &mockSMTPServer{}
	sender := mailer.NewSMTP(mailer.SMTPConfig{
		Host:       "smtp-relay.gmail.com",
		Port:       "587",
		From:       "noreply@drimotta.dev",
		HeloDomain: "drimotta.dev",
		DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
			clientConn, serverConn := net.Pipe()
			go srv.handle(serverConn)
			return clientConn, nil
		},
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := sender.Send(ctx, mailer.Message{
		To:      "alice@example.com",
		Subject: "Recuperação de senha — Repertório",
		Body:    "Clique no link: https://repertorio.drimotta.dev/reset-password?token=abc123",
	})
	if err != nil {
		t.Fatalf("Send failed: %v", err)
	}

	got := srv.last()
	if got.helo != "drimotta.dev" {
		t.Errorf("EHLO domain = %q, want drimotta.dev", got.helo)
	}
	if got.mailFrom != "<noreply@drimotta.dev>" {
		t.Errorf("MAIL FROM = %q, want <noreply@drimotta.dev>", got.mailFrom)
	}
	if got.rcptTo != "<alice@example.com>" {
		t.Errorf("RCPT TO = %q, want <alice@example.com>", got.rcptTo)
	}
	if !strings.Contains(got.data, "From: noreply@drimotta.dev") {
		t.Errorf("DATA missing From header:\n%s", got.data)
	}
	if !strings.Contains(got.data, "To: alice@example.com") {
		t.Errorf("DATA missing To header:\n%s", got.data)
	}
	if !strings.Contains(got.data, "Content-Type: text/plain; charset=UTF-8") {
		t.Errorf("DATA missing UTF-8 Content-Type:\n%s", got.data)
	}
	if !strings.Contains(got.data, "https://repertorio.drimotta.dev/reset-password?token=abc123") {
		t.Errorf("DATA missing reset link:\n%s", got.data)
	}
}

func TestSMTPSender_RejectsHeaderInjection(t *testing.T) {
	t.Parallel()

	sender := mailer.NewSMTP(mailer.SMTPConfig{
		Host: "127.0.0.1",
		Port: "25",
		From: "noreply@drimotta.dev",
	})

	err := sender.Send(context.Background(), mailer.Message{
		To:      "victim@example.com\r\nBcc: attacker@evil.com",
		Subject: "Test",
		Body:    "Hello",
	})
	if err == nil {
		t.Fatalf("expected error for CRLF header injection in To address")
	}
}

type capturedMail struct {
	helo     string
	mailFrom string
	rcptTo   string
	data     string
}

type mockSMTPServer struct {
	mu   sync.Mutex
	mail capturedMail
}

func (m *mockSMTPServer) last() capturedMail {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.mail
}

func (m *mockSMTPServer) handle(conn net.Conn) {
	defer conn.Close()
	r := bufio.NewReader(conn)
	write := func(line string) {
		_, _ = conn.Write([]byte(line + "\r\n"))
	}

	write("220 mock-smtp.local ESMTP ready")
	var capMail capturedMail
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		upper := strings.ToUpper(line)
		switch {
		case strings.HasPrefix(upper, "EHLO ") || strings.HasPrefix(upper, "HELO "):
			capMail.helo = strings.TrimSpace(line[5:])
			write("250-mock-smtp.local")
			write("250 SIZE 10240000")
		case strings.HasPrefix(upper, "MAIL FROM:"):
			capMail.mailFrom = strings.TrimSpace(line[10:])
			write("250 OK")
		case strings.HasPrefix(upper, "RCPT TO:"):
			capMail.rcptTo = strings.TrimSpace(line[8:])
			write("250 OK")
		case upper == "DATA":
			write("354 Start mail input")
			var sb strings.Builder
			for {
				dl, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if dl == ".\r\n" || dl == ".\n" {
					break
				}
				sb.WriteString(dl)
			}
			capMail.data = sb.String()
			m.mu.Lock()
			m.mail = capMail
			m.mu.Unlock()
			write("250 Queued")
		case upper == "QUIT":
			write("221 Bye")
			return
		default:
			write("250 OK")
		}
	}
}
