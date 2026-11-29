// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package web

import (
	"errors"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"github.com/playbymail/shintolin/internal/data"
	"github.com/playbymail/shintolin/internal/game"
	"github.com/playbymail/shintolin/internal/store"
)

// skillsPage is what skills.html lays out.
type skillsPage struct {
	CSRF string
	// Outcome is what buying or selling came to, as HTML.
	Outcome template.HTML
	Types   []skillGroup
}

// skillGroup is the skills of one type.
type skillGroup struct {
	Level int
	Name  string // "Wanderer"
	Type  string // "wanderer"
	XP    int
	Rows  []skillRow
}

// skillRow is one skill. Button is "Buy: 60xp" or "Sell" when the player
// may do that, and Action is then what the form sends.
type skillRow struct {
	ID     int
	Indent template.HTML
	Class  string // bought or unbought
	Name   string
	Desc   string
	Button string
	Action string
}

// skillIndent is the space that sets a skill in from the one it builds on.
const skillIndent = "&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;"

// skills shows the skills page, and buys or sells a skill for a player.
//
// Ruby: skills.cgi. As there, the page does not count against the IP limit
// or move the time of the player's last action, and it is open to a player
// who is knocked out or out of AP. Differences:
//
//   - The page needs a session. The Ruby acted on user "false" without one.
//   - Buying and selling are POSTs with the session's CSRF value.
func (s *server) skills(w http.ResponseWriter, r *http.Request) {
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

	var page skillsPage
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
			id, _ := strconv.Atoi(strings.TrimSpace(r.PostForm.Get("skill")))
			skill := s.cfg.Data.Skills.ID(id)
			var outcome string
			switch r.PostForm.Get("action") {
			case "buy":
				outcome, err = turn.BuySkill(user.ID, skill)
			case "sell":
				outcome, err = turn.SellSkill(user.ID, skill)
			}
			if err != nil {
				return err
			}
			page.Outcome = template.HTML(outcome)
			// The page shows the player as they now are.
			if user, err = tx.UserByID(user.ID); err != nil {
				return err
			}
		}
		page.CSRF = session.CSRF
		page.Types, err = skillGroups(turn, user)
		return err
	})
	switch {
	case errors.Is(err, errNoSession):
		s.clearSessionCookie(w, r)
		s.loginFailed(w, r)
	case errors.Is(err, errBadCSRF):
		http.Error(w, "Forbidden", http.StatusForbidden)
	case err != nil:
		s.fail(w, r, err)
	default:
		s.render(w, r, "skills.html", page)
	}
}

// skillGroups lists every skill for the skills page, by type, each set in
// under the one it builds on. A player below the maximum level is offered
// what they may buy; one at it, what they may sell.
//
// Ruby: html_skills_list and html_skill.
func skillGroups(t *game.Turn, u *store.User) ([]skillGroup, error) {
	total, err := t.Level(u.ID, "")
	if err != nil {
		return nil, err
	}
	buying := total < data.MaxLevel

	var groups []skillGroup
	for _, skillType := range game.SkillTypes {
		level, err := t.Level(u.ID, skillType)
		if err != nil {
			return nil, err
		}
		group := skillGroup{Level: level, Name: game.Capitalize(skillType), Type: skillType, XP: game.SkillXP(u, skillType)}
		cost := strconv.Itoa(game.SkillCost(level)) + "xp"

		var add func(skill *data.Skill, indent int) error
		add = func(skill *data.Skill, indent int) error {
			row := skillRow{
				ID:     skill.ID,
				Indent: template.HTML(strings.Repeat(skillIndent, indent)),
				Class:  "unbought",
				Name:   game.Capitalize(skill.Name),
				Desc:   skill.Desc,
			}
			if has, err := t.Tx.HasSkill(u.ID, skill.ID); err != nil {
				return err
			} else if has {
				row.Class = "bought"
			}
			if buying {
				if can, err := t.CanBuySkill(u.ID, skill); err != nil {
					return err
				} else if can {
					row.Button, row.Action = "Buy: "+cost, "buy"
				}
			} else {
				if can, err := t.CanSellSkill(u.ID, skill); err != nil {
					return err
				} else if can {
					row.Button, row.Action = "Sell", "sell"
				}
			}
			group.Rows = append(group.Rows, row)
			for _, sub := range t.Subskills(skill) {
				if err := add(sub, indent+1); err != nil {
					return err
				}
			}
			return nil
		}
		for _, root := range t.RootSkills(skillType) {
			if err := add(root, 0); err != nil {
				return nil, err
			}
		}
		groups = append(groups, group)
	}
	return groups, nil
}
