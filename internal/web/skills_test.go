// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package web

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/playbymail/shintolin/internal/data"
	"github.com/playbymail/shintolin/internal/store"
)

func TestSkillsPage(t *testing.T) {
	sc := newScene(t)
	skill := func(key string) string { return strconv.Itoa(sc.d.Skills.Key(key).ID) }
	skillsPage := func() string {
		t.Helper()
		rec := sc.get("/skills.cgi", sc.cookie)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /skills.cgi: status %d", rec.Code)
		}
		return rec.Body.String()
	}
	trade := func(action, key string) string {
		t.Helper()
		form := url.Values{"action": {action}, "skill": {skill(key)}, "csrf": {csrfOf(t, skillsPage())}}
		rec := sc.post("/skills.cgi", form, sc.cookie)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s %s: status %d", action, key, rec.Code)
		}
		return rec.Body.String()
	}
	buyForm := func(key, cost string) string {
		return `<input type="submit" value="Buy: ` + cost + `" />
	<input type="hidden" name="action" value="buy" />
	<input type="hidden" name="csrf" value="` + csrfOf(t, skillsPage()) + `" />
	<input type="hidden" name="skill" value="` + skill(key) + `" />`
	}

	// Nobody gets in without a session, and nothing is bought without the
	// CSRF value.
	wantRedirect(t, sc.get("/skills.cgi", nil), "/index.cgi?msg="+msgBadPassword)
	wantRedirect(t, sc.post("/skills.cgi", url.Values{"action": {"buy"}, "skill": {skill("foraging")}}, nil), "/index.cgi?msg="+msgBadPassword)
	if rec := sc.post("/skills.cgi", url.Values{"action": {"buy"}, "skill": {skill("foraging")}}, sc.cookie); rec.Code != http.StatusForbidden {
		t.Errorf("no csrf: status %d", rec.Code)
	}

	sc.update(func(tx *store.Tx) error {
		_, err := tx.GiveXP(sc.ug, data.XPWander, 100)
		return err
	})
	body := skillsPage()
	wantAll(t, body,
		`<title>Shintolin - Skills</title>`,
		`<a class="buttonlink" href="game.cgi">Return</a>`,
		`<b></b><br>`,
		`<h2>Level 0 Wanderer</h2>`,
		`You have 100 wanderer experience points.<br>`,
		`<h2>Level 0 Herbalist</h2>`,
		`You have 0 herbalist experience points.<br>`,
		`<h2>Level 0 Crafter</h2>`,
		`<h2>Level 0 Warrior</h2>`,
		`<div style="padding:8px"><b class="unbought">Foraging</b> - <i>see the availability of resources when searching</i>`,
		`<form action="skills.cgi" method="post" style="display:inline" >`,
		buyForm("foraging", "60xp"),
		// A skill that builds on another is set in, and not yet for sale.
		`<div style="padding:8px">&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;<b class="unbought">Butchering</b> - <i>obtain more meat from slain animals</i></div>`,
	)
	wantNone(t, body, `value="Sell"`, `class="bought"`, `name="skill" value="`+skill("butchering")+`"`)
	if order := []int{strings.Index(body, "Wanderer"), strings.Index(body, "Herbalist"), strings.Index(body, "Crafter"), strings.Index(body, "Warrior")}; order[0] > order[1] || order[1] > order[2] || order[2] > order[3] {
		t.Errorf("the types are out of order: %v", order)
	}

	last := sc.user("Ug").LastAction
	sc.now = sc.now.Add(time.Minute)

	// Buying shows the outcome and the player as they now are.
	body = trade("buy", "foraging")
	wantAll(t, body,
		`<b>You have learned the arts of foraging.</b><br>`,
		`<h2>Level 1 Wanderer</h2>`,
		`You have 40 wanderer experience points.<br>`,
		`<div style="padding:8px"><b class="bought">Foraging</b>`,
		buyForm("butchering", "90xp"),
		buyForm("forest_walk", "90xp"),
	)
	wantNone(t, body, `name="skill" value="`+skill("foraging")+`"`)
	wantAll(t, trade("buy", "butchering"), `<b>You do not have sufficient wanderer xp to buy that skill.</b><br>`, `You have 40 wanderer experience points.`)
	// Neither moves the time of the last action.
	if got := sc.user("Ug").LastAction; !got.Equal(last) {
		t.Errorf("last action moved from %v to %v", last, got)
	}

	// A skill can be sold from a forged form at any level.
	wantAll(t, trade("sell", "foraging"), `<i>"Everything new I learn pushes some old stuff out of my brain".</i>  You have forgetten the arts of foraging.</b><br>`,
		`<h2>Level 0 Wanderer</h2>`, `You have 40 wanderer experience points.`)
	// An action or a skill that does not exist does nothing.
	form := url.Values{"action": {"buy"}, "skill": {"999"}, "csrf": {csrfOf(t, skillsPage())}}
	if rec := sc.post("/skills.cgi", form, sc.cookie); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `<b></b><br>`) {
		t.Errorf("skill 999: status %d", rec.Code)
	}
	wantAll(t, trade("steal", "foraging"), `<b></b><br>`, `<h2>Level 0 Wanderer</h2>`)

	// At the maximum level the page offers what can be sold instead.
	sc.update(func(tx *store.Tx) error {
		for _, key := range []string{"foraging", "butchering"} {
			if err := tx.AddSkill(sc.ug, sc.d.Skills.Key(key).ID); err != nil {
				return err
			}
		}
		n := 2
		for sk := range sc.d.Skills.All() {
			if n < data.MaxLevel && sk.Type != data.SkillWanderer {
				if err := tx.AddSkill(sc.ug, sk.ID); err != nil {
					return err
				}
				n++
			}
		}
		return nil
	})
	body = skillsPage()
	wantAll(t, body,
		`<h2>Level 2 Wanderer</h2>`,
		`<input type="submit" value="Sell" />
	<input type="hidden" name="action" value="sell" />
	<input type="hidden" name="csrf" value="`+csrfOf(t, body)+`" />
	<input type="hidden" name="skill" value="`+skill("butchering")+`" />`,
	)
	wantNone(t, body, `value="Buy`, `name="skill" value="`+skill("foraging")+`"`)
	wantAll(t, trade("buy", "tracking"), `<b>You have reached the current maximum level; you must unlearn some skills before you can learn any more.</b>`)

	// The Skills button of the game screen leads here.
	wantAll(t, sc.page(), `<a class="buttonlink" href="skills.cgi">Skills</a>`)
}
