// SPDX-License-Identifier: AGPL-3.0-or-later

// Package mailer delivers transactional emails for Repertório over SMTP using
// Go's standard library net/smtp package.
package mailer

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/smtp"
	"strings"
	"time"
)

const (
	defaultSMTPPort    = "587"
	defaultDialTimeout = 10 * time.Second
)

// Message represents a plain-text UTF-8 transactional email.
type Message struct {
	To      string
	Subject string
	Body    string
}

// Sender defines the email delivery contract used by HTTP handlers so tests
// and deployments can swap out the SMTP transport cleanly.
type Sender interface {
	Send(ctx context.Context, msg Message) error
}

// SMTPConfig holds connection and sender settings for an IP-authenticated
// SMTP relay (such as Google Workspace's smtp-relay.gmail.com).
type SMTPConfig struct {
	Host       string
	Port       string
	From       string
	HeloDomain string
	// DialContext optionally overrides the network dialer (primarily for
	// deterministic in-memory tests using net.Pipe).
	DialContext func(ctx context.Context, network, addr string) (net.Conn, error)
}

// LoadSMTPConfig reads SMTP relay settings from environment variables using
// getenv. If neither REPERTORIO_SMTP_HOST nor REPERTORIO_SMTP_FROM is set, it
// returns (nil, nil) so the server can run without outbound email configured.
//
// Using an injected getenv lookup keeps configuration parsing deterministic in
// unit tests without mutating process-wide environment variables.
func LoadSMTPConfig(getenv func(string) string) (*SMTPConfig, error) {
	host := strings.TrimSpace(getenv("REPERTORIO_SMTP_HOST"))
	from := strings.TrimSpace(getenv("REPERTORIO_SMTP_FROM"))
	port := strings.TrimSpace(getenv("REPERTORIO_SMTP_PORT"))
	helo := strings.TrimSpace(getenv("REPERTORIO_SMTP_HELO"))

	if host == "" && from == "" {
		return nil, nil
	}
	if host == "" {
		return nil, errors.New("REPERTORIO_SMTP_HOST is required when REPERTORIO_SMTP_FROM is set")
	}
	if from == "" || !strings.Contains(from, "@") {
		return nil, errors.New("REPERTORIO_SMTP_FROM must be a valid email address when REPERTORIO_SMTP_HOST is set")
	}
	if port == "" {
		port = defaultSMTPPort
	}
	if helo == "" {
		// Google Workspace SMTP Relay requires a real domain in EHLO rather
		// than net/smtp's default "localhost", so default to the sender domain.
		parts := strings.SplitN(from, "@", 2)
		if len(parts) == 2 && strings.TrimSpace(parts[1]) != "" {
			helo = strings.TrimSpace(parts[1])
		}
	}

	return &SMTPConfig{
		Host:       host,
		Port:       port,
		From:       from,
		HeloDomain: helo,
	}, nil
}

// SMTPSender sends transactional emails via a configured SMTP relay using
// net/smtp without requiring SMTP AUTH credentials (suited for fixed-IP relay
// allowlists).
type SMTPSender struct {
	cfg SMTPConfig
}

// NewSMTP creates an SMTPSender from cfg.
func NewSMTP(cfg SMTPConfig) *SMTPSender {
	if cfg.Port == "" {
		cfg.Port = defaultSMTPPort
	}
	return &SMTPSender{cfg: cfg}
}

// Send dials the configured SMTP relay, negotiates TLS (implicit on port 465
// or STARTTLS when advertised), and transmits msg as a UTF-8 plain-text email.
func (s *SMTPSender) Send(ctx context.Context, msg Message) error {
	if containsCRLF(msg.To) || containsCRLF(s.cfg.From) || containsCRLF(msg.Subject) {
		return errors.New("mailer: header fields must not contain CR or LF characters")
	}
	to := strings.TrimSpace(msg.To)
	if to == "" || !strings.Contains(to, "@") {
		return errors.New("mailer: invalid recipient email")
	}

	addr := net.JoinHostPort(s.cfg.Host, s.cfg.Port)
	dialer := &net.Dialer{Timeout: defaultDialTimeout}

	var (
		conn net.Conn
		err  error
	)
	tlsCfg := &tls.Config{
		ServerName: s.cfg.Host,
		MinVersion: tls.VersionTLS12,
	}

	if s.cfg.DialContext != nil {
		conn, err = s.cfg.DialContext(ctx, "tcp", addr)
	} else if s.cfg.Port == "465" {
		tlsDialer := &tls.Dialer{NetDialer: dialer, Config: tlsCfg}
		conn, err = tlsDialer.DialContext(ctx, "tcp", addr)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("mailer: dial %s: %w", addr, err)
	}
	defer conn.Close()

	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}

	client, err := smtp.NewClient(conn, s.cfg.Host)
	if err != nil {
		return fmt.Errorf("mailer: create smtp client: %w", err)
	}
	defer client.Close()

	// Explicitly send EHLO with the configured domain before STARTTLS so
	// relays like smtp-relay.gmail.com accept the session.
	if s.cfg.HeloDomain != "" {
		if err := client.Hello(s.cfg.HeloDomain); err != nil {
			return fmt.Errorf("mailer: ehlo: %w", err)
		}
	}

	if s.cfg.Port != "465" {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(tlsCfg); err != nil {
				return fmt.Errorf("mailer: starttls: %w", err)
			}
		}
	}

	if err := client.Mail(s.cfg.From); err != nil {
		return fmt.Errorf("mailer: mail from: %w", err)
	}
	if err := client.Rcpt(to); err != nil {
		return fmt.Errorf("mailer: rcpt to: %w", err)
	}

	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("mailer: data: %w", err)
	}
	if _, err := w.Write(formatMessage(s.cfg.From, to, msg.Subject, msg.Body)); err != nil {
		_ = w.Close()
		return fmt.Errorf("mailer: write body: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("mailer: close data: %w", err)
	}

	if err := client.Quit(); err != nil {
		return fmt.Errorf("mailer: quit: %w", err)
	}
	return nil
}

// formatMessage builds an RFC 5322 plain-text UTF-8 email payload with MIME
// Q-encoded Subject headers so accented Portuguese/Spanish subjects render
// cleanly across mail clients.
func formatMessage(from, to, subject, body string) []byte {
	encodedSubject := mime.QEncoding.Encode("UTF-8", subject)
	normalizedBody := strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\n", "\r\n")

	var b strings.Builder
	b.WriteString("From: ")
	b.WriteString(from)
	b.WriteString("\r\nTo: ")
	b.WriteString(to)
	b.WriteString("\r\nSubject: ")
	b.WriteString(encodedSubject)
	b.WriteString("\r\nDate: ")
	b.WriteString(time.Now().UTC().Format(time.RFC1123Z))
	b.WriteString("\r\nMIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n\r\n")
	b.WriteString(normalizedBody)
	if !strings.HasSuffix(normalizedBody, "\r\n") {
		b.WriteString("\r\n")
	}
	return []byte(b.String())
}

func containsCRLF(s string) bool {
	return strings.ContainsAny(s, "\r\n")
}
