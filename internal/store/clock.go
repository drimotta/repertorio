// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import "time"

// unixNow returns the current time as unix seconds, the unit used by every
// *_at column and by the timestamps exposed in the JSON API.
func unixNow() int64 {
	return time.Now().Unix()
}

// unixExpired reports whether the unix-seconds instant expiresAt has been
// reached. The boundary second counts as expired so this agrees with the
// `expires_at > now` filter used by SQL listings.
func unixExpired(expiresAt int64) bool {
	return unixNow() >= expiresAt
}
