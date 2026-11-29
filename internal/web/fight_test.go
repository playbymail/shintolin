// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package web

import (
	"strconv"
	"testing"

	"github.com/playbymail/shintolin/internal/store"
)

func TestAttackAndUseForms(t *testing.T) {
	sc := newScene(t)
	item := func(key string) string { return strconv.Itoa(sc.d.Items.Key(key).ID) }
	var hive int
	sc.update(func(tx *store.Tx) (err error) {
		for _, key := range []string{"test_weapon", "thyme", "poultice"} {
			if _, err := tx.ChangeInventory(sc.ug, sc.d.Items.Key(key).ID, 1); err != nil {
				return err
			}
		}
		hive, err = tx.InsertAnimal(store.Animal{TypeID: sc.d.Animals.Key("beehive").ID, X: 5, Y: 9, HP: 5})
		return err
	})

	// The forms offer what there is to attack and to use.
	wantAll(t, sc.page(),
		`<input type="submit" value="Attack" />`,
		`<option value="`+strconv.Itoa(hive)+`:animal">`,
		`<option value="2:user">Og</option>`,
		`<input type="submit" value="Use" />`,
	)

	body := sc.act("attack", "item", item("test_weapon"), "target", "2:user")
	wantAll(t, body,
		`<b><b>You</b> cudgeled Og with a hammer of the gods for 10 hp damage. Og flinched. </b>`,
		`AP: <b>99/100</b>`, `Warrior: <b>5</b>`)
	if og := sc.user("Og"); og.HP != 40 {
		t.Errorf("Og's hp = %d", og.HP)
	}

	body = sc.act("attack", "item", item("test_weapon"), "target", strconv.Itoa(hive)+":animal")
	wantAll(t, body,
		`with a hammer of the gods, killing it! From the carcass you collect three honeycombs. </b>`,
		`3 x honeycombs`)
	wantNone(t, body, `:animal"`)

	// Knock Og out, then bring them round.
	sc.update(func(tx *store.Tx) error { return tx.SetHP(sc.og, 10) })
	wantAll(t, sc.act("attack", "item", item("test_weapon"), "target", "2:user"), `, knocking them out! One of their frags were transferred to you. </b>`)
	body = sc.act("use", "item", item("thyme"), "target", "2:user")
	wantAll(t, body, `Og</a><span class="small"> [dazed]</span> are currently dazed and must be revived before healing items have any effect.</b>`)
	body = sc.act("use", "item", item("poultice"), "target", "2:user")
	wantAll(t, body, `<b>You use a herbal poultice on Og, reviving them from their daze. They now have 5 hp.</b>`, `Herbalist: <b>13</b>`)
	body = sc.act("use", "item", item("thyme"), "target", "2:user")
	wantAll(t, body, `<b>You use a thyme sprig on Og, healing 5 hp of damage. They now have 10 hp.</b>`)
	if og := sc.user("Og"); og.HP != 10 {
		t.Errorf("Og's hp = %d", og.HP)
	}

	// Knocked out, Ug is offered no Attack form, and forging one is no use.
	sc.update(func(tx *store.Tx) error { return tx.SetHP(sc.ug, 0) })
	body = sc.act("attack", "item", item("test_weapon"), "target", "2:user")
	wantNone(t, body, `value="Attack"`, `cudgeled`)
	if og := sc.user("Og"); og.HP != 10 {
		t.Errorf("a knocked-out player hurt Og: hp %d", og.HP)
	}
}
