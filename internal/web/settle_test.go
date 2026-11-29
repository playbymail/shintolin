// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package web

import (
	"testing"

	"github.com/playbymail/shintolin/internal/store"
)

func TestSettleJoinAndLeave(t *testing.T) {
	sc := newScene(t)
	sc.update(func(tx *store.Tx) error {
		sc.setTile(tx, 5, 8, "grassland", "hut", 30)
		sc.setTile(tx, 4, 9, "grassland", "hut", 30)
		sc.setTile(tx, 6, 9, "grassland", "hut", 30)
		if _, err := tx.ChangeInventory(sc.ug, sc.d.Items.Key("log").ID, 1); err != nil {
			return err
		}
		return tx.AddSkill(sc.ug, sc.d.Skills.Key("settling").ID)
	})
	wantNone(t, sc.page(), `value="Join Settlement"`, `value="Leave Settlement"`)

	// What the settle page posts: the name, as the text.
	body := sc.act("settle", "text", "Dun <Moor>")
	wantAll(t, body,
		`<b>You have established the settlement of Dun &lt;Moor&gt;. May it grow and prosper.</b>`,
		`AP: <b>70/100</b>`, // a totem pole's build_ap of 30
		`>Dun &lt;Moor&gt;</a>, `,
		`established the settlement of Dun &lt;Moor&gt;`,
		`totem pole here`,
		// The founder is a resident already.
		`<input type="submit" value="Leave Settlement" />`,
	)
	wantNone(t, body, `value="Join Settlement"`)
	wantAll(t, sc.act("join settlement"), `<b>You are already a resident of Dun &lt;Moor&gt;.</b>`)

	body = sc.act("leave settlement")
	wantAll(t, body, `<b>You are no longer a resident of Dun &lt;Moor&gt;.</b>`, `<input type="submit" value="Join Settlement" />`)
	wantAll(t, sc.act("leave settlement"), `<b>You are not currently a member of any settlement.</b>`)

	body = sc.act("join settlement")
	wantAll(t, body, `<b>You pledge allegiance to Dun &lt;Moor&gt;.</b>`, `<input type="submit" value="Leave Settlement" />`)
	wantNone(t, body, `value="Join Settlement"`)
}
