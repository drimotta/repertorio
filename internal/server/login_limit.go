// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"crypto/sha256"
	"net/http"
	"strings"
	"time"
)

// Failed sign-ins allowed per rateWindow. The account limit stops guesses spread
// over many addresses. It is higher than the address limit so that nobody can
// lock someone else out from a single address.
const (
	loginMaxPerIP      = 10
	loginMaxPerAccount = 30
)

// allowLogin counts an attempt to sign in as email, reporting whether it may go
// on. Callers use refund when it succeeds, since only failures should count.
func (s *Server) allowLogin(r *http.Request, email string) (refund func(), ok bool) {
	now, ip := time.Now(), clientIP(r)
	if !s.loginIPs.allow(ip, now) {
		return nil, false
	}
	// Unknown emails count too, or the limit would tell which ones exist. The
	// hash keeps a huge "email" from staying in memory.
	digest := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(email))))
	account := string(digest[:])
	if !s.loginAccounts.allow(account, now) {
		return nil, false
	}
	return func() {
		s.loginIPs.refund(ip)
		s.loginAccounts.refund(account)
	}, true
}
