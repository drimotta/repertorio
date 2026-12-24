// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"errors"
	"net/url"
	"strings"
)

// CheckBaseURL reports why raw cannot be used as REPERTORIO_BASE_URL, the public
// address put in emailed links.
//
// Production needs one: without it, links use the address named in the request,
// so an attacker could have a password reset link sent out that leads to their
// own site. Development may leave it empty.
func CheckBaseURL(raw string, production bool) error {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	if raw == "" {
		if production {
			return errors.New("REPERTORIO_BASE_URL is required, such as https://repertorio.example (set ENV=development to run locally without it)")
		}
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
		u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("REPERTORIO_BASE_URL must hold only a scheme and host, such as https://repertorio.example")
	}
	if production && u.Scheme != "https" {
		return errors.New("REPERTORIO_BASE_URL must start with https://")
	}
	return nil
}
