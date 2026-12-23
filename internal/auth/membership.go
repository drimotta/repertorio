// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

// Membership represents a user's participation in a specific band, combining
// account-level identity fields from users with band-specific persona and
// authorization fields from band_members.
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
