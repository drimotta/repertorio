// SPDX-License-Identifier: AGPL-3.0-or-later

package auth_test

import (
	"encoding/json"
	"testing"

	"software.drimotta.dev/repertorio/internal/auth"
)

// TestMembership_DisplayName verifies that blank stage names fall back to the
// real name in the API, while stageName itself stays blank for edit forms.
func TestMembership_DisplayName(t *testing.T) {
	t.Parallel()
	for stage, want := range map[string]string{
		"": "Arnaldo", " \t\n": "Arnaldo", "\u00a0\u3000": "Arnaldo", " Loki ": "Loki",
	} {
		raw, err := json.Marshal([]auth.Membership{{Name: "Arnaldo", StageName: stage}})
		if err != nil {
			t.Fatal(err)
		}
		var got []map[string]any
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatal(err)
		}
		if got[0]["displayName"] != want || got[0]["stageName"] != stage || got[0]["name"] != "Arnaldo" {
			t.Errorf("stage name %q: got %v, want displayName %q", stage, got[0], want)
		}
	}
}
