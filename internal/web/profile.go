// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package web

import (
	"errors"
	"html/template"
	"net/http"

	"github.com/playbymail/shintolin/internal/game"
	"github.com/playbymail/shintolin/internal/store"
)

// noneHTML stands where a link to a player or a settlement would, when
// there is none. Ruby: Settlement#link for a settlement that is gone.
const noneHTML = template.HTML("<i>None</i>")

// profilePage is what profile.html lays out.
type profilePage struct {
	CSRF  string
	Found bool
	ID    int
	Name  string
	// Description is the player's description as HTML.
	Description template.HTML
	// Own is true when the player is looking at their own profile, and
	// may change it.
	Own             bool
	EditDescription string
	EditImage       string
	MaxDescription  int
	MaxURL          int

	Donated    bool
	Settlement template.HTML
	CanLeave   bool
	Level      int
	Joined     string
	Dazed      bool
	AliveSince string
	Frags      int
	Kills      int
	Deaths     int
	Revives    int
	Image      string
}

// profile shows a player's profile to anyone, and lets the player change
// their own description and picture.
//
// Ruby: profile.cgi, with User#donated?, User#joined and User#lastrevive.
// Differences:
//
//   - A change is a POST from the player's own session, with its CSRF
//     value. The Ruby took one from a link.
//   - The description is stored as typed and escaped when shown, and the
//     picture must be an http or https address; anything else shows the
//     cave painting.
//   - The boxes for editing hold what the player typed. The Ruby put the
//     stand-in description and picture in them when there was nothing.
//   - A player who does not exist is answered 404, with the same words.
func (s *server) profile(w http.ResponseWriter, r *http.Request) {
	page := profilePage{MaxDescription: game.MaxDescriptionLength, MaxURL: game.MaxURLLength}
	ok := s.asVisitor(w, r, func(t *game.Turn, session *store.Session) error {
		u, err := t.Tx.UserByID(formInt(r, "id"))
		if errors.Is(err, store.ErrNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		own := t.Viewer != nil && t.Viewer.ID == u.ID
		if own && r.Method == http.MethodPost {
			if err := t.EditProfile(u, r.PostForm.Get("action"), r.PostForm.Get("text")); err != nil {
				return err
			}
		}
		acct, err := t.Tx.AccountByID(u.ID)
		if errors.Is(err, store.ErrNotFound) {
			return nil
		} else if err != nil {
			return err
		}

		page.Found, page.ID, page.Name, page.Own = true, u.ID, u.Name, own
		page.CSRF = csrfOfSession(session)
		page.EditDescription, page.EditImage = acct.Description, acct.Image
		desc := acct.Description
		if desc == "" {
			desc = game.DefaultUserDescription
		}
		page.Description = template.HTML(game.DescriptionHTML(desc))
		if page.Image = game.ExternalURL(acct.Image); page.Image == "" {
			page.Image = game.DefaultUserImage
		}

		page.Donated = u.Donated
		page.Settlement = noneHTML
		if acct.SettlementID != 0 {
			home, err := t.Tx.SettlementByID(acct.SettlementID)
			switch {
			case err == nil:
				link, err := t.SettlementLink(home)
				if err != nil {
					return err
				}
				page.Settlement = template.HTML(link)
			case !errors.Is(err, store.ErrNotFound):
				return err
			}
			page.CanLeave = own
		}
		if page.Level, err = t.Level(u.ID, ""); err != nil {
			return err
		}
		page.Joined = game.Ago(acct.Joined, t.Now)
		page.Dazed, page.AliveSince = u.HP == 0, game.Ago(acct.LastRevive, t.Now)
		page.Frags, page.Kills, page.Deaths, page.Revives = acct.Frags, acct.Kills, acct.Deaths, acct.Revives
		return nil
	})
	if !ok {
		return
	}
	status := http.StatusOK
	if !page.Found {
		status = http.StatusNotFound
	}
	s.renderStatus(w, r, status, "profile.html", page)
}
