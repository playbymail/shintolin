// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package web

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/playbymail/shintolin/internal/cerrs"
	"github.com/playbymail/shintolin/internal/game"
	"github.com/playbymail/shintolin/internal/store"
)

const errNoSession = cerrs.Error("no session")

// actionLogOut is the value of the action field that the Log out button
// sends: its label in lower case, as html_action_form made it.
const actionLogOut = "log out"

// game is the hub of the site, as game.cgi was: the login form posts to it,
// every action posts to it, and it shows the game screen.
//
// Ruby: game.cgi and get_validated_id. The screen is built by
// buildGamePage, and the actions are performed by game.Turn.Act; an action
// that is not ported yet shows the screen as refresh does. Differences:
//
//   - A login is accepted only from a POST. The Ruby took the name and the
//     password from the query string as readily.
//   - After a login the browser is redirected here, so reloading the page
//     does not post the password again.
//   - An action is performed only for a POST. The Ruby performed one from
//     a link as readily.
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

	var page gamePage
	loggedOut, redirect := false, ""
	err := s.cfg.Store.Update(r.Context(), func(tx *store.Tx) error {
		_, user, err := authenticate(tx, tokenHash, now)
		if err != nil {
			return err
		}
		if r.Method == http.MethodPost && r.PostForm.Get("action") == actionLogOut {
			loggedOut = true
			return tx.DeleteSession(tokenHash)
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

		turn := &game.Turn{
			Tx: tx, Data: s.cfg.Data, Now: now, Rand: s.cfg.Rand,
			Viewer: user, IPHits: hits,
		}
		outcome := ""
		if r.Method == http.MethodPost {
			outcome, err = turn.Act(user, r.PostForm.Get("action"), actionInput(r.PostForm))
			if err != nil {
				return err
			}
			if turn.Redirect != "" {
				redirect = turn.Redirect
				return nil
			}
		}

		// Read the player again: the screen shows them as they are now.
		if user, err = tx.UserByID(user.ID); err != nil {
			return err
		}
		turn.Viewer = user
		page, err = buildGamePage(turn, user, outcome, r.PostForm)
		page.Links = s.cfg.Links
		return err
	})
	switch {
	case errors.Is(err, errNoSession):
		s.clearSessionCookie(w, r)
		s.loginFailed(w, r)
	case errors.Is(err, game.ErrBadMove):
		http.Error(w, "Bad Request", http.StatusBadRequest)
	case err != nil:
		s.fail(w, r, err)
	case loggedOut:
		s.clearSessionCookie(w, r)
		http.Redirect(w, r, "/index.cgi", http.StatusSeeOther)
	case redirect != "":
		// Ruby: $header['Location'], set by build for a totem pole.
		http.Redirect(w, r, "/"+redirect, http.StatusSeeOther)
	default:
		s.render(w, r, "game.html", page)
	}
}

// actionInput reads what a form sent with its action. Numbers are read as
// Ruby's to_i read them, nearly: what is not a number is 0.
//
// Ruby: the reads of $params in input_action.
func actionInput(form url.Values) game.Input {
	num := func(name string) int {
		n, _ := strconv.Atoi(strings.TrimSpace(form.Get(name)))
		return n
	}
	return game.Input{
		Item:     num("item"),
		Number:   num("number"),
		Building: num("building"),
		X:        num("x"),
		Y:        num("y"),
		Z:        num("z"),
		Text:     form.Get("text"),
		Option:   form.Get("option"),
		Target:   game.ParseTarget(form.Get("target")),
	}
}

// authenticate finds the session with the given token hash and the player
// it belongs to. With no live session it returns errNoSession.
//
// Ruby: the cookie branch of get_validated_id.
func authenticate(tx *store.Tx, tokenHash string, now time.Time) (*store.Session, *store.User, error) {
	session, err := tx.SessionByTokenHash(tokenHash, now)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil, errNoSession
	} else if err != nil {
		return nil, nil, err
	}
	user, err := tx.UserByID(session.UserID)
	if err != nil {
		return nil, nil, err
	}
	return session, user, nil
}

// loginFailed sends the browser to the home page to try again. The Ruby
// answered the same way to a wrong password and to having no cookie at all.
func (s *server) loginFailed(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/index.cgi?msg="+msgBadPassword, http.StatusSeeOther)
}

// login checks a posted name and password and starts a session.
//
// An address that has failed too often is refused before the password is
// looked at, so it learns nothing about the password until it may try again
// (loginLimiter).
//
// Ruby: the first branch of get_validated_id.
func (s *server) login(w http.ResponseWriter, r *http.Request) {
	name, password := r.PostForm.Get("username"), r.PostForm.Get("password")
	ip := clientIP(r, s.cfg.TrustProxy)
	if !s.logins.allow(ip, s.cfg.Now()) {
		http.Redirect(w, r, "/index.cgi?msg="+msgTooManyTries, http.StatusSeeOther)
		return
	}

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
		s.logins.fail(ip, s.cfg.Now())
		s.loginFailed(w, r)
		return
	}
	s.logins.succeed(ip)

	var newHash string
	if rehash {
		if newHash, err = HashPassword(password); err != nil {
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
		if err := s.checkRoom(tx, user, now); err != nil {
			return err
		}
		return tx.CreateSession(store.Session{
			TokenHash: hashToken(token),
			UserID:    user.ID,
			Created:   now,
			Expires:   now.Add(sessionLifetime),
		})
	})
	if errors.Is(err, errWorldFull) {
		http.Redirect(w, r, "/index.cgi?msg="+msgWorldFull, http.StatusSeeOther)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.setSessionCookie(w, r, token)
	http.Redirect(w, r, "/game.cgi", http.StatusSeeOther)
}

// errWorldFull is returned by checkRoom when as many players are online as
// Config.MaxOnline allows.
const errWorldFull = cerrs.Error("too many players online")

// checkRoom returns errWorldFull if the user may not log in because as
// many players are online as Config.MaxOnline allows. Administrators and
// donors are always let in, and so is a player who is online already, from
// another browser, since logging in again adds nobody. It runs in the
// login's transaction, so two logins cannot both take the last place.
//
// New: the original had no such limit.
func (s *server) checkRoom(tx *store.Tx, user *store.User, now time.Time) error {
	if s.cfg.MaxOnline <= 0 || user.IsAdmin || user.Donated {
		return nil
	}
	online, err := tx.UserIsOnline(user.ID, now)
	if err != nil || online {
		return err
	}
	n, err := tx.CountOnlineUsers(now)
	if err != nil {
		return err
	}
	if n >= s.cfg.MaxOnline {
		return errWorldFull
	}
	return nil
}
