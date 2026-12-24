// SPDX-License-Identifier: AGPL-3.0-or-later

package server_test

import (
	"testing"

	"software.drimotta.dev/repertorio/internal/server"
)

func TestCheckBaseURL(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		url        string
		production bool
		ok         bool
	}{
		{"https://repertorio.example", true, true},
		{" https://repertorio.example/ ", true, true},
		{"", true, false},
		{"http://repertorio.example", true, false},
		{"repertorio.example", true, false},
		{"https://", true, false},
		{"https://repertorio.example/app", true, false},
		{"https://repertorio.example?x=1", true, false},
		{"https://user@repertorio.example", true, false},
		{"", false, true},
		{"http://localhost:8080", false, true},
		{"localhost:8080", false, false},
	} {
		if err := server.CheckBaseURL(tc.url, tc.production); (err == nil) != tc.ok {
			t.Errorf("CheckBaseURL(%q, production=%v) = %v, want ok=%v", tc.url, tc.production, err, tc.ok)
		}
	}
}
