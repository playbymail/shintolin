// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package web

import (
	"net/http"
	"net/url"
	"strconv"
	"testing"

	"github.com/playbymail/shintolin/internal/store"
)

func TestCraftAndBuildForms(t *testing.T) {
	sc := newScene(t)
	item := func(key string) string { return strconv.Itoa(sc.d.Items.Key(key).ID) }
	building := func(key string) string { return strconv.Itoa(sc.d.Buildings.Key(key).ID) }
	sc.update(func(tx *store.Tx) error {
		for key, n := range map[string]int{"stone": 9, "flint": 1, "stick": 15, "log": 1} {
			if _, err := tx.ChangeInventory(sc.ug, sc.d.Items.Key(key).ID, n); err != nil {
				return err
			}
		}
		return tx.AddSkill(sc.ug, sc.d.Skills.Key("settling").ID)
	})

	body := sc.act("craft", "item", item("hand_axe"))
	wantAll(t, body, `<b>You craft a hand axe. </b>`, `AP: <b>90/100</b>`, `1 x hand axe`, `Crafter: <b>10</b>`)

	body = sc.act("build", "building", building("campfire"))
	wantAll(t, body,
		`Eventually you produce a few embers, and soon there is a roaring fire in front of you.</b>`,
		`There is a damaged campfire here.`,
		`<input type="hidden" name="action" value="add fuel" />`,
		`built a campfire`,
	)
	wantAll(t, sc.act("add fuel"), `<b>You throw a stick on the fire.</b>`, `AP: <b>79/100</b>`)
	// What is posted for a damaged building is its repair.
	wantAll(t, sc.act("build", "building", building("campfire")), `<b>You repair the campfire. </b>`, `There is a campfire here.`)

	sc.update(func(tx *store.Tx) error {
		sc.setTile(tx, 5, 9, "forest", "", 0)
		return nil
	})
	wantAll(t, sc.act("chop tree"), `<b>You chop down a tree, taking the heavy log.`, `2 x logs`)
	wantAll(t, sc.act("quarry"), `<b>You cannot quarry here.</b>`)

	// A totem pole is built by settling: with three huts about, the
	// browser is sent to name the settlement.
	sc.update(func(tx *store.Tx) error {
		sc.setTile(tx, 5, 9, "grassland", "", 0)
		return nil
	})
	wantAll(t, sc.act("build", "building", building("totem")), `<b>There are only 0 huts near here;`)
	sc.update(func(tx *store.Tx) error {
		sc.setTile(tx, 5, 8, "grassland", "hut", 30)
		sc.setTile(tx, 4, 9, "grassland", "hut", 30)
		sc.setTile(tx, 6, 9, "grassland", "hut", 30)
		return nil
	})
	form := url.Values{"action": {"build"}, "building": {building("totem")}, "csrf": {csrfOf(t, sc.page())}}
	rec := sc.post("/game.cgi", form, sc.cookie)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/settle.cgi" {
		t.Errorf("building a totem pole: status %d, Location %q", rec.Code, rec.Header().Get("Location"))
	}
	wantNone(t, sc.page(), `totem pole here`)
}
