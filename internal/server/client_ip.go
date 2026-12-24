// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// ipv6NetworkBits is the size of the network a single customer usually gets.
const ipv6NetworkBits = 64

// clientIP returns the address rate limits count a visitor by. IPv6 visitors
// are counted by network, because each one can pick among countless addresses.
//
// X-Forwarded-For is only read when the request comes from this machine, where
// the reverse proxy runs, and only its last entry counts: the proxy adds that
// one, while visitors can invent any entry before it.
func clientIP(r *http.Request) string {
	peer := strings.TrimSpace(r.RemoteAddr)
	if host, _, err := net.SplitHostPort(peer); err == nil {
		peer = host
	}
	addr, err := netip.ParseAddr(peer)
	// Unix socket peers have no IP address.
	if isLocal := err != nil || addr.IsLoopback(); isLocal {
		entries := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
		if forwarded, ferr := netip.ParseAddr(strings.TrimSpace(entries[len(entries)-1])); ferr == nil {
			addr, err = forwarded, nil
		}
	}
	if err != nil {
		return peer
	}
	addr = addr.Unmap().WithZone("")
	if addr.Is6() {
		if network, err := addr.Prefix(ipv6NetworkBits); err == nil {
			return network.String()
		}
	}
	return addr.String()
}
