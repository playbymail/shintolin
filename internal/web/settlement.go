// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package web

import (
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"strconv"

	"github.com/playbymail/shintolin/internal/game"
	"github.com/playbymail/shintolin/internal/store"
)

// settlementPage is what settlement.html lays out.
type settlementPage struct {
	CSRF  string
	Found bool
	ID    int
	Name  string
	Motto string
	// Msg is what a vote or an edit came to, as HTML.
	Msg template.HTML
	// Website is the settlement's website, or "" if it has none that can
	// be linked to.
	Website     string
	SignupLink  string
	Description template.HTML

	// Leader is true when the leader is looking, and may change the page.
	Leader          bool
	Title           string
	EditDescription string
	MaxDescription  int
	Edits           []settlementEdit
	Open            bool

	Region      string
	LeaderLink  template.HTML
	Population  int
	Founded     string
	Inhabitants template.HTML
	Image       string

	// Resident is true when a resident is looking, and may vote.
	Resident   bool
	Candidates []selectOption
}

// settlementEdit is one of the leader's one-line forms.
type settlementEdit struct {
	Label     template.HTML
	Note      string
	Action    string
	Value     string
	MaxLength int
	ID        int
	CSRF      string
}

// settlement shows a settlement's page to anyone. Its leader may change
// it there, and its residents choose whom they support as leader.
//
// Ruby: settlement.cgi, with Settlement#inhabitants,
// Settlement#inhabitant_links, Settlement#leader_link and
// Settlement#population. Differences:
//
//   - A change or a vote is a POST from a session, with its CSRF value.
//   - The description is stored as typed and escaped when shown; the
//     picture and the website must be http or https addresses.
//   - A new name is checked as settle checks one, and the leader is told
//     when it is refused. The Ruby stored anything and said nothing.
//   - The signup link names the host the request came to, where the Ruby
//     had www.shintolin.co.uk.
//   - A settlement that does not exist is answered 404, with the same
//     words.
func (s *server) settlement(w http.ResponseWriter, r *http.Request) {
	page := settlementPage{MaxDescription: game.MaxDescriptionLength}
	ok := s.asVisitor(w, r, func(t *game.Turn, session *store.Session) error {
		st, err := t.Tx.SettlementByID(formInt(r, "id"))
		if errors.Is(err, store.ErrNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		home := 0
		if t.Viewer != nil {
			acct, err := t.Tx.AccountByID(t.Viewer.ID)
			if err != nil && !errors.Is(err, store.ErrNotFound) {
				return err
			}
			if acct != nil {
				home = acct.SettlementID
			}
		}
		page.Resident = home == st.ID

		if r.Method == http.MethodPost {
			action := r.PostForm.Get("action")
			text := r.PostForm.Get("text")
			if action == game.EditAllowNewUsers {
				text = r.PostForm.Get("option")
			}
			msg, err := t.EditSettlement(t.Viewer, st, action, text)
			if err != nil {
				return err
			}
			if page.Resident && action == "vote" {
				candidate, _ := strconv.Atoi(r.PostForm.Get("option"))
				if msg, err = t.Vote(t.Viewer, candidate); err != nil {
					return err
				}
			}
			page.Msg = template.HTML(msg)
			// The page shows the settlement as it now is.
			if st, err = t.Tx.SettlementByID(st.ID); err != nil {
				return err
			}
		}

		page.Found, page.ID, page.Name, page.Motto, page.Title = true, st.ID, st.Name, st.Motto, st.Title
		page.CSRF = csrfOfSession(session)
		page.Website = game.ExternalURL(st.Website)
		page.SignupLink = r.Host + "/index.cgi?settlement=" + strconv.Itoa(st.ID)
		desc, err := t.SettlementDescription(st)
		if err != nil {
			return err
		}
		page.Description = template.HTML(game.DescriptionHTML(desc))
		if page.Image = game.ExternalURL(st.Image); page.Image == "" {
			page.Image = game.DefaultSettlementImage
		}

		page.Leader = t.Viewer != nil && st.LeaderID != 0 && st.LeaderID == t.Viewer.ID
		if page.Leader {
			page.EditDescription, page.Open = st.Description, st.AllowNewUsers
			edit := func(label, note, action, value string, maxLength int) {
				page.Edits = append(page.Edits, settlementEdit{
					Label: template.HTML(label), Note: note, Action: action, Value: value,
					MaxLength: maxLength, ID: st.ID, CSRF: page.CSRF,
				})
			}
			edit("Edit name:", "", game.EditName, st.Name, game.MaxSettlementName)
			edit("Update image <i>(Enter image URL):</i>",
				"Images must be hosted on external sites. Offensive content will be removed.",
				game.EditImage, st.Image, game.MaxURLLength)
			edit("Edit motto:", "", game.EditMotto, st.Motto, game.MaxMottoLength)
			edit("Edit Leader Title:", "", game.EditTitle, st.Title, game.MaxTitleLength)
			edit("Update website <i>(Enter website URL):</i>", "", game.EditWebsite, st.Website, game.MaxURLLength)
		}

		if page.Region, err = t.SettlementRegion(st); err != nil {
			return err
		}
		page.LeaderLink = "None"
		if leader, err := t.Tx.UserByID(st.LeaderID); err == nil {
			link, err := t.UserLink(leader, false, false)
			if err != nil {
				return err
			}
			page.LeaderLink = template.HTML(link)
		} else if !errors.Is(err, store.ErrNotFound) {
			return err
		}
		page.Founded = st.Founded.Format("2006-01-02")

		ids, err := t.Tx.InhabitantIDs(st.ID)
		if err != nil {
			return err
		}
		page.Population = len(ids)
		var links []string
		for _, id := range ids {
			u, err := t.Tx.UserByID(id)
			if err != nil {
				return err
			}
			link, err := t.UserLink(u, false, false)
			if err != nil {
				return err
			}
			links = append(links, link)
			if page.Resident {
				n, err := t.Tx.CountSupporters(st.ID, id)
				if err != nil {
					return err
				}
				page.Candidates = append(page.Candidates,
					option(strconv.Itoa(id), fmt.Sprintf("%s (%d supporters)", u.Name, n)))
			}
		}
		page.Inhabitants = template.HTML(game.DescribeList(links))
		return nil
	})
	if !ok {
		return
	}
	status := http.StatusOK
	if !page.Found {
		status = http.StatusNotFound
		page.Name = "None"
	}
	s.renderStatus(w, r, status, "settlement.html", page)
}
