// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package web

import (
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	// sessionCookie is the name of the cookie, as it was in the original.
	sessionCookie = "shintolin"
	// sessionLifetime is how long a session lasts after its last use.
	//
	// Ruby: the cookie set at login expired after 1800 seconds.
	sessionLifetime = 30 * time.Minute
	// maxPasswordBytes is the longest password bcrypt will hash.
	maxPasswordBytes = 72
	// csrfField is the form field that carries the session's CSRF value.
	csrfField = "csrf"
)

// hashPassword returns the form of a password that is stored.
//
// Ruby: encrypt, which was an unsalted MD5. PORTING.md decision 3 asks for
// bcrypt at its minimum cost.
func hashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	return string(hash), err
}

// checkPassword reports whether password is the one stored. rehash is true
// when it is, but stored is an MD5 from the original game and should be
// replaced with the result of hashPassword.
//
// Ruby: validate_user. That also accepted the stored hash itself as the
// password, because the cookie carried the hash; this does not, so a leaked
// hash is no longer a way in.
func checkPassword(stored, password string) (ok, rehash bool) {
	if len(password) > maxPasswordBytes {
		return false, false
	}
	if isMD5Hex(stored) {
		sum := md5.Sum([]byte(password))
		got := hex.EncodeToString(sum[:])
		return subtle.ConstantTimeCompare([]byte(got), []byte(stored)) == 1, true
	}
	return bcrypt.CompareHashAndPassword([]byte(stored), []byte(password)) == nil, false
}

// isMD5Hex reports whether s looks like the output of the Ruby encrypt:
// 32 lower-case hexadecimal digits.
func isMD5Hex(s string) bool {
	if len(s) != 2*md5.Size {
		return false
	}
	for _, c := range []byte(s) {
		if !('0' <= c && c <= '9' || 'a' <= c && c <= 'f') {
			return false
		}
	}
	return true
}

// dummyHash is a hash that no password is checked against for its answer.
// A login for a name that does not exist checks against it anyway, so that
// it takes as long as one for a name that does.
var dummyHash = sync.OnceValue(func() string {
	hash, err := hashPassword(rand.Text())
	if err != nil {
		panic(err) // bcrypt fails only on a password that is too long
	}
	return hash
})

// newToken returns a new unguessable value, for a session or its CSRF field.
func newToken() string {
	return rand.Text()
}

// hashToken returns the form of a session token that is stored.
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// sameToken compares two tokens without leaking where they differ.
func sameToken(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// setSessionCookie gives the browser a session token. The cookie has no
// expiry of its own: the browser drops it when it closes, and the server
// stops honouring it when the session expires.
func (s *server) setSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   isHTTPS(r, s.cfg.TrustProxy),
		SameSite: http.SameSiteLaxMode,
	})
}

// clearSessionCookie makes the browser forget its session token.
//
// Ruby: logout, whose "delete cookies" was a comment with nothing under it.
func (s *server) clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   isHTTPS(r, s.cfg.TrustProxy),
		SameSite: http.SameSiteLaxMode,
	})
}

// sessionToken returns the session token the browser sent, or "".
func sessionToken(r *http.Request) string {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return ""
	}
	return c.Value
}
