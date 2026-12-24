// SPDX-License-Identifier: AGPL-3.0-or-later

package sealed_test

import (
	"bytes"
	"strings"
	"testing"

	"software.drimotta.dev/repertorio/internal/sealed"
)

func TestBox(t *testing.T) {
	t.Parallel()
	box, err := sealed.NewBox(bytes.Repeat([]byte{1}, sealed.KeySize))
	if err != nil {
		t.Fatal(err)
	}

	text := box.Seal("refresh-token", "user-1")
	if strings.Contains(text, "refresh") || text == box.Seal("refresh-token", "user-1") {
		t.Errorf("sealed text leaks or repeats: %q", text)
	}
	if got, err := box.Open(text, "user-1"); err != nil || got != "refresh-token" {
		t.Errorf("Open = %q, %v", got, err)
	}

	other, _ := sealed.NewBox(bytes.Repeat([]byte{2}, sealed.KeySize))
	for name, open := range map[string]func() (string, error){
		"other context": func() (string, error) { return box.Open(text, "user-2") },
		"other key":     func() (string, error) { return other.Open(text, "user-1") },
		"tampered":      func() (string, error) { return box.Open("AAAA"+text[4:], "user-1") },
		"truncated":     func() (string, error) { return box.Open(text[:8], "user-1") },
		"not base64":    func() (string, error) { return box.Open("%%%", "user-1") },
	} {
		if got, err := open(); err == nil {
			t.Errorf("%s: opened as %q", name, got)
		}
	}
	if _, err := sealed.NewBox([]byte("short")); err == nil {
		t.Error("NewBox accepted a short key")
	}
}
