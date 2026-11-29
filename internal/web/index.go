// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package web

import (
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/playbymail/shintolin/internal/cerrs"
	"github.com/playbymail/shintolin/internal/game"
	"github.com/playbymail/shintolin/internal/store"
)

// The limits signup.cgi put on a new account. The Ruby counted bytes; names
// are counted in characters here.
const (
	minNameLen     = 2
	maxNameLen     = 24
	minPasswordLen = 4
	maxEmailLen    = 100
)

// The values of the msg query parameter that index.cgi understands.
const (
	msgBadPassword = "bad_pw"
	msgAccountMade = "account_made"
	msgTooLong     = "too_long"
	msgTooShort    = "too_short"
	msgNameTaken   = "name_taken"
	msgMismatch    = "pw_not_match"
	msgBadName     = "bad_name"  // new: the Ruby took any characters
	msgBadEmail    = "bad_email" // new: the Ruby took any length
	// new: the Ruby did not limit failed logins
	msgTooManyTries = "too_many_tries"
	// new: the Ruby did not limit how many players were online
	msgWorldFull = "world_full"
)

const errPasswordMismatch = cerrs.Error("passwords do not match")

// indexPage is what the index template shows.
type indexPage struct {
	Links       Links
	ActiveUsers int
	// Online is how many players are logged in now, and MaxOnline how
	// many may be (Config.MaxOnline); 0 is no limit.
	Online    int
	MaxOnline int
	// IdleMinutes is how long a session lasts unused (sessionLifetime).
	IdleMinutes int
	Settlements int
	Tiles       int
	// Msg and Username come from the query string of a redirect.
	Msg      string
	Username string
	// OpenSettlements are the settlements a new player may start in, and
	// Settlement is the one to preselect. Ruby: settlement_box.
	OpenSettlements []*store.Settlement
	Settlement      int
	News            template.HTML
}

// index serves the home page: the counts, the login and signup forms, and
// the news.
//
// Ruby: index.cgi.
func (s *server) index(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page := indexPage{
		Links:       s.cfg.Links,
		MaxOnline:   s.cfg.MaxOnline,
		IdleMinutes: int(sessionLifetime / time.Minute),
		Msg:         q.Get("msg"),
		Username:    q.Get("username"),
		News:        s.news,
	}
	page.Settlement, _ = strconv.Atoi(q.Get("settlement"))

	err := s.cfg.Store.View(r.Context(), func(tx *store.Tx) (err error) {
		if page.ActiveUsers, err = tx.CountActiveUsers(); err != nil {
			return err
		}
		if page.Online, err = tx.CountOnlineUsers(s.cfg.Now()); err != nil {
			return err
		}
		if page.Settlements, err = tx.CountSettlements(); err != nil {
			return err
		}
		if page.Tiles, err = tx.CountTiles(); err != nil {
			return err
		}
		page.OpenSettlements, err = tx.SettlementsOpenToNewUsers()
		return err
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "index.html", page)
}

// signup creates an account from the form on the home page and sends the
// browser back there, with msg saying how it went.
//
// Ruby: signup.cgi, with the checks in its order. Differences:
//
//   - The Ruby tested the length of a field named "password)_1", which does
//     not exist, so a password was never too long. bcrypt hashes at most 72
//     bytes, so that is now the limit.
//   - Spaces around the name are dropped, and a name with control
//     characters is refused.
//   - An e-mail address of more than 100 bytes is refused.
func (s *server) signup(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	name := strings.TrimSpace(r.PostForm.Get("username"))
	email := strings.TrimSpace(r.PostForm.Get("email"))
	password1 := r.PostForm.Get("password_1")
	password2 := r.PostForm.Get("password_2")
	settlement := r.PostForm.Get("settlement")

	back := func(msg string) {
		q := url.Values{"settlement": {settlement}, "msg": {msg}}
		if msg == msgAccountMade {
			q.Set("username", name)
		}
		http.Redirect(w, r, "/index.cgi?"+q.Encode(), http.StatusSeeOther)
	}

	nameLen := utf8.RuneCountInString(name)
	switch {
	case nameLen > maxNameLen || len(password1) > maxPasswordBytes:
		back(msgTooLong)
		return
	case nameLen < minNameLen || len(password1) < minPasswordLen:
		back(msgTooShort)
		return
	case !validName(name):
		back(msgBadName)
		return
	case len(email) > maxEmailLen:
		back(msgBadEmail)
		return
	}

	hash, err := HashPassword(password1)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	settlementID, _ := strconv.Atoi(settlement)

	err = s.cfg.Store.Update(r.Context(), func(tx *store.Tx) error {
		// The Ruby reported a taken name before unequal passwords.
		_, err := tx.UserByName(name)
		switch {
		case err == nil:
			return store.ErrNameTaken
		case !errors.Is(err, store.ErrNotFound):
			return err
		}
		if password1 != password2 {
			return errPasswordMismatch
		}
		_, err = game.Signup(tx, s.cfg.Data, s.cfg.Rand, s.cfg.Now(), game.NewPlayer{
			Name: name, PasswordHash: hash, Email: email, SettlementID: settlementID,
		})
		return err
	})
	switch {
	case err == nil:
		back(msgAccountMade)
	case errors.Is(err, store.ErrNameTaken):
		back(msgNameTaken)
	case errors.Is(err, errPasswordMismatch):
		back(msgMismatch)
	default:
		s.fail(w, r, err)
	}
}

// NameOK reports whether the signup form would take a name.
func NameOK(name string) bool {
	n := utf8.RuneCountInString(name)
	return n >= minNameLen && n <= maxNameLen && validName(name)
}

// validName reports whether a name is made of characters that can be shown.
func validName(name string) bool {
	if !utf8.ValidString(name) {
		return false
	}
	for _, c := range name {
		if !unicode.IsPrint(c) {
			return false
		}
	}
	return true
}
