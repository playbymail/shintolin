// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package web

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

const (
	// loginBurst is how many failed logins an address may make in a row.
	loginBurst = 10
	// loginRefill is how long it takes an address to earn back one failed
	// login, so a guesser is held to one try in that time once the burst is
	// spent, and an address that stops is forgiven loginBurst*loginRefill
	// (15 minutes) later.
	loginRefill = 90 * time.Second
	// loginSweepAt is the number of addresses the limiter holds before it
	// forgets those that have earned back every try.
	loginSweepAt = 1024
)

// loginLimiter limits failed logins per client address, as a token bucket
// for each address: a failure spends a token, tokens come back at one per
// loginRefill up to loginBurst, and an address with no token may not try.
//
// It is new: neither the Ruby nor the port before it limited how often a
// password could be guessed (PORTING.md section 7). The counts live in
// memory, so a restart forgives everyone, which is acceptable for a
// single-process server.
type loginLimiter struct {
	mu      sync.Mutex
	buckets map[string]loginBucket
}

// loginBucket is one address's tokens as of a moment.
type loginBucket struct {
	tokens float64
	at     time.Time
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{buckets: map[string]loginBucket{}}
}

// refilled returns b's tokens at now.
func (b loginBucket) refilled(now time.Time) float64 {
	return min(loginBurst, b.tokens+float64(now.Sub(b.at))/float64(loginRefill))
}

// allow reports whether ip may try to log in at now.
func (l *loginLimiter) allow(ip string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	b, ok := l.buckets[ip]
	return !ok || b.refilled(now) >= 1
}

// fail records a failed login from ip at now.
func (l *loginLimiter) fail(ip string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	tokens := float64(loginBurst)
	if b, ok := l.buckets[ip]; ok {
		tokens = b.refilled(now)
	}
	l.buckets[ip] = loginBucket{tokens: max(0, tokens-1), at: now}
	if len(l.buckets) >= loginSweepAt {
		for addr, b := range l.buckets {
			if b.refilled(now) >= loginBurst {
				delete(l.buckets, addr)
			}
		}
	}
}

// succeed forgets the failures of ip: whoever is there knows a password.
func (l *loginLimiter) succeed(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.buckets, ip)
}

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
