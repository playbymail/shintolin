// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package web

import (
	"strconv"
	"testing"
	"time"

	"github.com/playbymail/shintolin/internal/data"
	"github.com/playbymail/shintolin/internal/game"
	"github.com/playbymail/shintolin/internal/store"
)

func TestFarmForms(t *testing.T) {
	sc := newScene(t)
	// Crops are sown in Spring. The session does not last that long.
	for game.Season(sc.now) != data.Spring {
		sc.now = sc.now.Add(24 * time.Hour)
	}
	sc.cookie = sc.logIn("Ug", "secret")
	wheat := sc.d.Items.Key("wheat")
	terrain := func(key string) {
		t.Helper()
		sc.update(func(tx *store.Tx) error {
			sc.setTile(tx, 5, 9, key, "", 0)
			return nil
		})
	}
	sc.update(func(tx *store.Tx) error {
		for key, n := range map[string]int{"wheat": 12, "pot": 1} {
			if _, err := tx.ChangeInventory(sc.ug, sc.d.Items.Key(key).ID, n); err != nil {
				return err
			}
		}
		return tx.AddSkill(sc.ug, sc.d.Skills.Key("agriculture").ID)
	})
	wantNone(t, sc.page(), `value="Fill"`, `value="Sow"`, `value="Water"`, `value="Harvest`, `value="Dig`)

	terrain("stream")
	wantAll(t, sc.page(), `<input type="submit" value="Fill" />`)
	wantAll(t, sc.act("fill"), `<b>You fill a pot with water.</b>`, `AP: <b>99/100</b>`, `1 x pot of water`)

	terrain("flood_plain")
	wantAll(t, sc.page(), `<input type="submit" value="Dig: 2 ap" />`)
	wantAll(t, sc.act("dig"), `<b>You need a digging stick to dig here.</b>`, `AP: <b>99/100</b>`)

	terrain("empty_field")
	wantAll(t, sc.page(),
		`<input type="submit" value="Sow" />`,
		`<option value="`+strconv.Itoa(wheat.ID)+`">Handfuls of wheat</option>`,
	)
	body := sc.act("sow", "item", strconv.Itoa(wheat.ID))
	wantAll(t, body,
		`<b>You sow the field with handfuls of wheat.</b>`,
		`AP: <b>84/100</b>`,
		`2 x handfuls of wheat`,
		`<input type="submit" value="Water" />`,
		`<input type="submit" value="Harvest: 16ap" />`,
		`sowed the field with wheat`,
	)
	wantNone(t, body, `value="Sow"`)

	wantAll(t, sc.act("water"), `<b>You pour a pot of water on the field. `, `AP: <b>83/100</b>`, `Herbalist: <b>1</b>`)
	wantAll(t, sc.act("harvest"), `<b>You must wait until Autumn before the crops can be harvested.</b>`, `AP: <b>83/100</b>`)
}
