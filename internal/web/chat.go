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

// chatLines is how many messages the chat page shows.
//
// Ruby: html_chat_box(100) in chat.cgi.
const chatLines = 100

// chatPage is what chat.html lays out.
type chatPage struct {
	CSRF      string
	MaxLength int
	// Chats are the messages, newest first, each the HTML that
	// game.DescribeMessage made.
	Chats []template.HTML
}

// chat shows the chat page, where every player in the game can talk to
// every other, and takes what a player says there.
//
// Ruby: chat.cgi and html_chat_box. As there, chatting here costs nothing,
// does not count against the IP limit and does not move the time of the
// player's last action. Differences:
//
//   - The page does not take a login; only game.cgi does.
//   - A message must be posted with the session's CSRF value.
//   - After a message the browser is redirected here, so reloading the
//     page does not say it again.
func (s *server) chat(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost && !parseForm(w, r) {
		return
	}
	token := sessionToken(r)
	if token == "" {
		s.loginFailed(w, r)
		return
	}
	tokenHash := hashToken(token)
	now := s.cfg.Now()

	page := chatPage{MaxLength: game.MaxTextLength}
	err := s.cfg.Store.Update(r.Context(), func(tx *store.Tx) error {
		session, user, err := authenticate(tx, r, tokenHash, now)
		if err != nil {
			return err
		}
		if err := tx.ExtendSession(tokenHash, now.Add(sessionLifetime)); err != nil {
			return err
		}
		turn := &game.Turn{Tx: tx, Data: s.cfg.Data, Now: now, Rand: s.cfg.Rand, Viewer: user}
		if r.Method == http.MethodPost {
			if r.PostForm.Get("action") == "chat" {
				_, err = turn.Chat(user, r.PostForm.Get("text"))
			}
			return err
		}

		page.CSRF = session.CSRF
		chats, err := tx.ChatMessages(chatLines)
		if err != nil {
			return err
		}
		for _, m := range chats {
			line, err := turn.DescribeMessage(m)
			if err != nil {
				return err
			}
			page.Chats = append(page.Chats, template.HTML(line))
		}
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
	case r.Method == http.MethodPost:
		http.Redirect(w, r, "/chat.cgi", http.StatusSeeOther)
	default:
		s.render(w, r, "chat.html", page)
	}
}
