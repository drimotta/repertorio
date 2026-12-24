// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"encoding/json"
	"strings"
)

// Membership represents a user's participation in a specific band, combining
// account-level identity fields from users with band-specific persona and
// authorization fields from band_members. StageName is optional; use DisplayName
// to show the member within the band.
type Membership struct {
	UserID     string `json:"userId"`
	BandID     string `json:"bandId"`
	Name       string `json:"name"`
	Email      string `json:"email"`
	Phone      string `json:"phone,omitempty"`
	Role       string `json:"role"`
	StageName  string `json:"stageName"`
	Instrument string `json:"instrument"`
}

// DisplayName returns the stage name, or the real name when the stage name is
// empty or only whitespace.
func (m Membership) DisplayName() string {
	if stage := strings.TrimSpace(m.StageName); stage != "" {
		return stage
	}
	return m.Name
}

// MarshalJSON adds the computed displayName, so clients share one fallback rule
// and still receive the raw stageName for editing.
func (m Membership) MarshalJSON() ([]byte, error) {
	type plain Membership // Drops this method, which would otherwise recurse.
	return json.Marshal(struct {
		plain
		DisplayName string `json:"displayName"`
	}{plain(m), m.DisplayName()})
}
