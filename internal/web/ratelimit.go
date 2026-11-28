// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package web

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// clientIP returns the address a request came from, which is what the IP
// limit counts against.
//
// Without a proxy that is the peer's address. Behind one, the peer is the
// proxy, and the client is the last address in X-Forwarded-For: the one the
// proxy added. Anything before it was sent by the client and proves nothing.
//
// Ruby: $cgi.remote_addr in ip_hit.
func clientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		forwarded := strings.Join(r.Header.Values("X-Forwarded-For"), ",")
		if _, last, ok := strings.CutLast(forwarded, ","); ok {
			forwarded = last
		}
		if addr, err := netip.ParseAddr(strings.TrimSpace(forwarded)); err == nil {
			return addr.Unmap().String()
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		return addr.Unmap().String()
	}
	return host
}

// isHTTPS reports whether the client reached the site over HTTPS, directly
// or through a trusted proxy.
func isHTTPS(r *http.Request, trustProxy bool) bool {
	return r.TLS != nil || trustProxy && r.Header.Get("X-Forwarded-Proto") == "https"
}
