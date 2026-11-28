// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package web

import (
	"errors"
	"net/http"

	"github.com/playbymail/shintolin/internal/cerrs"
	"github.com/playbymail/shintolin/internal/game"
	"github.com/playbymail/shintolin/internal/store"
)

const (
	errNoSession = cerrs.Error("no session")
	errBadCSRF   = cerrs.Error("bad csrf token")
)

// actionLogOut is the value of the action field that the Log out button
// sends: its label in lower case, as html_action_form made it.
const actionLogOut = "log out"

// gamePage is what the game template shows. Until the game screen is
// ported it is little more than proof of being logged in.
type gamePage struct {
	Links Links
	Name  string
	CSRF  string
	// OverIPLimit is true when the player's address has used up its hits
	// for the day.
	OverIPLimit bool
	MaxIPHits   int
}

// game is the hub of the site, as game.cgi was: the login form posts to it,
// every action posts to it, and it shows the game screen.
//
// Ruby: game.cgi as far as the IP hit and the active flag, and
// get_validated_id. The actions and the screen are not ported yet; the only
// action is log out. Differences:
//
//   - A login is accepted only from a POST. The Ruby took the name and the
//     password from the query string as readily.
//   - After a login the browser is redirected here, so reloading the page
//     does not post the password again.
//   - Any other POST must carry the session's CSRF value.
func (s *server) game(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		if !parseForm(w, r) {
			return
		}
		// As in get_validated_id, a posted name is a login attempt even
		// from a browser that is already logged in.
		if r.PostForm.Has("username") {
			s.login(w, r)
			return
		}
	}

	token := sessionToken(r)
	if token == "" {
		s.loginFailed(w, r)
		return
	}
	tokenHash := hashToken(token)
	now := s.cfg.Now()
	ip := clientIP(r, s.cfg.TrustProxy)

	page := gamePage{Links: s.cfg.Links, MaxIPHits: game.MaxIPHits}
	loggedOut := false
	err := s.cfg.Store.Update(r.Context(), func(tx *store.Tx) error {
		session, err := tx.SessionByTokenHash(tokenHash, now)
		if errors.Is(err, store.ErrNotFound) {
			return errNoSession
		} else if err != nil {
			return err
		}
		user, err := tx.UserByID(session.UserID)
		if err != nil {
			return err
		}
		if r.Method == http.MethodPost {
			if !sameToken(r.PostForm.Get(csrfField), session.CSRF) {
				return errBadCSRF
			}
			if r.PostForm.Get("action") == actionLogOut {
				loggedOut = true
				return tx.DeleteSession(tokenHash)
			}
		}

		hits, err := game.IPHit(tx, user, ip)
		if err != nil {
			return err
		}
		if err := tx.SetActive(user.ID, true); err != nil {
			return err
		}
		if err := tx.ExtendSession(tokenHash, now.Add(sessionLifetime)); err != nil {
			return err
		}
		page.Name = user.Name
		page.CSRF = session.CSRF
		page.OverIPLimit = game.OverIPLimit(hits)
		return nil
	})
	switch {
	case errors.Is(err, errNoSession):
		s.clearSessionCookie(w, r)
		s.loginFailed(w, r)
	case errors.Is(err, errBadCSRF):
		http.Error(w, "Forbidden", http.StatusForbidden)
	case err != nil:
		s.fail(w, r, err)
	case loggedOut:
		s.clearSessionCookie(w, r)
		http.Redirect(w, r, "/index.cgi", http.StatusSeeOther)
	default:
		s.render(w, r, "game.html", page)
	}
}

// loginFailed sends the browser to the home page to try again. The Ruby
// answered the same way to a wrong password and to having no cookie at all.
func (s *server) loginFailed(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/index.cgi?msg="+msgBadPassword, http.StatusSeeOther)
}

// login checks a posted name and password and starts a session.
//
// Ruby: the first branch of get_validated_id.
func (s *server) login(w http.ResponseWriter, r *http.Request) {
	name, password := r.PostForm.Get("username"), r.PostForm.Get("password")

	var user *store.User
	err := s.cfg.Store.View(r.Context(), func(tx *store.Tx) (err error) {
		user, err = tx.UserByName(name)
		if errors.Is(err, store.ErrNotFound) {
			return nil
		}
		return err
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	stored := dummyHash()
	if user != nil {
		stored = user.Password
	}
	ok, rehash := checkPassword(stored, password)
	if !ok || user == nil {
		s.loginFailed(w, r)
		return
	}

	var newHash string
	if rehash {
		if newHash, err = hashPassword(password); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	token, now := newToken(), s.cfg.Now()
	old := sessionToken(r)
	err = s.cfg.Store.Update(r.Context(), func(tx *store.Tx) error {
		if rehash {
			if err := tx.SetPassword(user.ID, newHash); err != nil {
				return err
			}
		}
		// Tidy up: this browser's previous session, and everyone's
		// expired ones.
		if old != "" {
			if err := tx.DeleteSession(hashToken(old)); err != nil {
				return err
			}
		}
		if err := tx.DeleteExpiredSessions(now); err != nil {
			return err
		}
		return tx.CreateSession(store.Session{
			TokenHash: hashToken(token),
			UserID:    user.ID,
			CSRF:      newToken(),
			Created:   now,
			Expires:   now.Add(sessionLifetime),
		})
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.setSessionCookie(w, r, token)
	http.Redirect(w, r, "/game.cgi", http.StatusSeeOther)
}
