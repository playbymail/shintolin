// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package web

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/playbymail/shintolin/internal/cerrs"
	"github.com/playbymail/shintolin/internal/game"
	"github.com/playbymail/shintolin/internal/store"
)

// This file holds what the pages besides the game screen share: finding
// out who is asking, and answering when they may not.

// errForbidden is returned by a page that the player may not see.
const errForbidden = cerrs.Error("forbidden")

// asPlayer runs fn for the logged-in player of a request, in a write
// transaction, with the player as the turn's viewer. It reads the form of
// a POST, which must carry the session's CSRF value, and keeps the session
// alive. If there is no session, or fn fails, it answers the request and
// returns false; otherwise the caller answers.
//
// Ruby: get_validated_id, on the pages that need a player.
func (s *server) asPlayer(w http.ResponseWriter, r *http.Request, fn func(t *game.Turn, session *store.Session) error) bool {
	if r.Method == http.MethodPost && !parseForm(w, r) {
		return false
	}
	token := sessionToken(r)
	if token == "" {
		s.loginFailed(w, r)
		return false
	}
	tokenHash := hashToken(token)
	now := s.cfg.Now()
	err := s.cfg.Store.Update(r.Context(), func(tx *store.Tx) error {
		session, user, err := authenticate(tx, r, tokenHash, now)
		if err != nil {
			return err
		}
		if err := tx.ExtendSession(tokenHash, now.Add(sessionLifetime)); err != nil {
			return err
		}
		return fn(&game.Turn{Tx: tx, Data: s.cfg.Data, Now: now, Rand: s.cfg.Rand, Viewer: user}, session)
	})
	return !s.refused(w, r, err)
}

// asAdmin is asPlayer for a page only an administrator may use. Anyone
// else who is logged in is answered 403.
//
// Ruby: nothing; edit-map.cgi and terrain.cgi were open to all.
func (s *server) asAdmin(w http.ResponseWriter, r *http.Request, fn func(t *game.Turn, session *store.Session) error) bool {
	return s.asPlayer(w, r, func(t *game.Turn, session *store.Session) error {
		if !t.Viewer.IsAdmin {
			return errForbidden
		}
		return fn(t, session)
	})
}

// asVisitor runs fn for whoever sent a request to a page that anyone may
// see. A GET runs in a read transaction; the turn's viewer is the player
// if the browser is logged in and nil if it is not, and session is nil
// with it. A POST changes something, so it needs a session and its CSRF
// value as asPlayer does, and runs in a write transaction. If fn fails,
// asVisitor answers the request and returns false.
//
// Ruby: get_validated_id, on the pages that showed themselves to anyone
// and their forms to some.
func (s *server) asVisitor(w http.ResponseWriter, r *http.Request, fn func(t *game.Turn, session *store.Session) error) bool {
	if r.Method == http.MethodPost {
		return s.asPlayer(w, r, fn)
	}
	now := s.cfg.Now()
	err := s.cfg.Store.View(r.Context(), func(tx *store.Tx) error {
		turn := &game.Turn{Tx: tx, Data: s.cfg.Data, Now: now, Rand: s.cfg.Rand}
		var session *store.Session
		if token := sessionToken(r); token != "" {
			found, user, err := authenticate(tx, r, hashToken(token), now)
			switch {
			case err == nil:
				session, turn.Viewer = found, user
			case !errors.Is(err, errNoSession):
				return err
			}
		}
		return fn(turn, session)
	})
	return !s.refused(w, r, err)
}

// refused answers a request whose transaction failed, and reports whether
// it did: with no session the browser is sent to log in, a player who may
// not is answered 403, and anything else is a 500.
func (s *server) refused(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, errNoSession):
		s.clearSessionCookie(w, r)
		s.loginFailed(w, r)
	case errors.Is(err, errBadCSRF), errors.Is(err, errForbidden):
		http.Error(w, "Forbidden", http.StatusForbidden)
	default:
		s.fail(w, r, err)
	}
	return true
}

// formInt reads a whole number from the query string or the posted form.
// What is not a number is 0, nearly as Ruby's to_i had it.
func formInt(r *http.Request, name string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(r.FormValue(name)))
	return n
}

// csrfOfSession returns the CSRF value for the forms of a page, or "" for
// a visitor, who is shown no forms.
func csrfOfSession(session *store.Session) string {
	if session == nil {
		return ""
	}
	return session.CSRF
}

// redirectPHP sends requests for the pages of the PHP version that came
// before the Ruby one to the home page, and passes everything else on.
//
// Ruby: RewriteRule ^.*php$ index.cgi in .htaccess.
func redirectPHP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "php") && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			http.Redirect(w, r, "/", http.StatusMovedPermanently)
			return
		}
		next.ServeHTTP(w, r)
	})
}
