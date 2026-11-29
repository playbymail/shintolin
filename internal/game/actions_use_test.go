// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"testing"

	"github.com/playbymail/shintolin/internal/data"
	"github.com/playbymail/shintolin/internal/store"
)

func (w *world) stat(u *store.User, column string, change int) *store.User {
	w.t.Helper()
	bound := 1000
	if change < 0 {
		bound = 0
	}
	_, err := w.Tx.ChangeUserStat(u.ID, column, change, bound)
	w.must(err)
	return w.reload(u.ID)
}

func TestUseOddments(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		ug := w.user("Ug", 5, 9, 0)
		og := w.user("Og", 5, 8, 0)
		w.Viewer = ug
		onion := w.item("onion")

		if got := s(w.Use(ug, Target{}, onion)); got != "You don't have any wild onions." {
			t.Errorf("nothing to use: %q", got)
		}
		if got := s(w.Use(ug, Target{}, nil)); got != "" {
			t.Errorf("no item: %q", got)
		}
		w.carry(ug, "onion", 1)
		if got := s(w.Use(ug, Target{Kind: TargetUser, ID: og.ID}, onion)); got != "That person isn't in the vicinity." {
			t.Errorf("someone far off: %q", got)
		}
		for key, want := range map[string]string{
			"stick":    "Use the 'Attack' button to attack.",
			"raw_meat": "You must cook the meat before it can be eaten.",
			"log":      "You try using a log, but it doesn't seem to achieve much.",
		} {
			w.carry(ug, key, 1)
			if got := s(w.Use(ug, Target{}, w.item(key))); got != want {
				t.Errorf("using a %s: %q", key, got)
			}
			if w.has(ug, key) != 1 {
				t.Errorf("using a %s used it up", key)
			}
		}
	})
}

func TestFeed(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		ug := w.user("Ug", 5, 9, 0)
		og := w.user("O<g", 5, 9, 0)
		w.Viewer = ug
		onion := w.item("onion")
		w.carry(ug, "onion", 5)
		toOg := Target{Kind: TargetUser, ID: og.ID}
		hungry := ug.Hunger
		if hungry >= data.MaxHunger {
			t.Fatalf("a new player's hunger is %d", hungry)
		}

		// Eating restores some of a starved player's maximum hp. A target
		// that is not a player is oneself.
		ug = w.stat(ug, store.UserMaxHP, -10)
		for _, target := range []Target{{}, {Kind: TargetAnimal, ID: og.ID}} {
			if got := s(w.Use(ug, target, onion)); got != "You eat a wild onion." {
				t.Errorf("eating: %q", got)
			}
			ug = w.reload(ug.ID)
		}
		if ug.Hunger != hungry+2 || ug.MaxHP != 46 || ug.APTenths != 1000 || w.has(ug, "onion") != 3 {
			t.Errorf("after two onions: hunger %d, maxhp %d, ap %d, %d left", ug.Hunger, ug.MaxHP, ug.APTenths, w.has(ug, "onion"))
		}
		ug = w.stat(ug, store.UserMaxHP, 3)
		if got := s(w.Use(ug, Target{}, onion)); got != "You eat a wild onion." {
			t.Errorf("eating: %q", got)
		}
		if ug = w.reload(ug.ID); ug.MaxHP != data.MaxHP {
			t.Errorf("maxhp = %d", ug.MaxHP)
		}
		ug = w.stat(ug, store.UserHunger, data.MaxHunger)
		if got := s(w.Use(ug, Target{}, onion)); got != "You're not feeling hungry at the moment." {
			t.Errorf("eating when full: %q", got)
		}

		if got := s(w.Use(ug, toOg, onion)); got != "You feed a wild onion to O&lt;g." {
			t.Errorf("feeding: %q", got)
		}
		if og = w.reload(og.ID); og.Hunger != hungry+1 || w.has(ug, "onion") != 1 {
			t.Errorf("after feeding: hunger %d, %d left", og.Hunger, w.has(ug, "onion"))
		}
		if ms := w.heardAt(5, 9, 0, og.ID); len(ms) != 1 || ms[0].Type != store.MsgAction || ms[0].Text != "$ACTOR fed $TARGET a wild onion" {
			t.Errorf("messages: %+v", ms)
		}
		og = w.stat(og, store.UserHunger, data.MaxHunger)
		if got := s(w.Use(ug, toOg, onion)); got != "You try offering a wild onion to O&lt;g, but they're not hungry." {
			t.Errorf("feeding the full: %q", got)
		}
		if w.has(ug, "onion") != 1 {
			t.Error("an onion nobody ate is gone")
		}
	})
}

func TestNoobcake(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		ug := w.user("Ug", 5, 9, 0)
		og := w.user("Og", 5, 9, 0)
		w.Viewer = ug
		cake := w.item("noobcake")
		w.carry(ug, "noobcake", 5)
		toOg := Target{Kind: TargetUser, ID: og.ID}

		want := "You eat a noobcake. You particularly enjoy the sugary frosting - it's decorated with a picture of a cuddly bear surrounded by hearts."
		if got := s(w.Use(ug, Target{}, cake)); got != want {
			t.Errorf("a noob's cake: %q", got)
		}
		if got := s(w.Use(ug, toOg, cake)); got != "You feed a noobcake to Og." {
			t.Errorf("a cake for a noob: %q", got)
		}
		// One skill is still a noob; two are not.
		w.skill(ug, "agriculture")
		if got := s(w.Use(ug, Target{}, cake)); got != want {
			t.Errorf("with one skill: %q", got)
		}
		w.skill(ug, "artisanship")
		w.skill(og, "agriculture")
		w.skill(og, "artisanship")
		want = "Suddenly the sickly sweet noobcakes done seem quite so tempting anymore. Try finding a different source of food."
		if got := s(w.Use(ug, Target{}, cake)); got != want {
			t.Errorf("with two skills: %q", got)
		}
		if got := s(w.Use(ug, toOg, cake)); got != "You offer a noobcake to Og. They wrinkle their nose in disgust." {
			t.Errorf("a cake for a veteran: %q", got)
		}
		if w.has(ug, "noobcake") != 2 {
			t.Errorf("%d cakes left", w.has(ug, "noobcake"))
		}
	})
}

func TestHeal(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		ug := w.user("Ug", 5, 9, 0)
		og := w.user("O<g", 5, 9, 0)
		w.Viewer = ug
		thyme := w.item("thyme")
		w.carry(ug, "thyme", 5)
		toOg := Target{Kind: TargetUser, ID: og.ID}

		if got := s(w.Use(ug, Target{}, thyme)); got != "You're already at full health." {
			t.Errorf("healthy: %q", got)
		}
		if got := s(w.Use(ug, toOg, thyme)); got != "O&lt;g is already at full health." {
			t.Errorf("healthy patient: %q", got)
		}

		// Thyme heals 5, and no further than the maximum.
		ug = w.setHP(ug, 48)
		if got := s(w.Use(ug, Target{}, thyme)); got != "You use a thyme sprig on yourself, healing 2 hp" {
			t.Errorf("healing oneself: %q", got)
		}
		if ug = w.reload(ug.ID); ug.HP != 50 || ug.APTenths != 990 || ug.HerbalXP != 2 || w.has(ug, "thyme") != 4 {
			t.Errorf("after healing: hp %d, ap %d, xp %d, %d left", ug.HP, ug.APTenths, ug.HerbalXP, w.has(ug, "thyme"))
		}
		og = w.setHP(og, 40)
		if got := s(w.Use(ug, toOg, thyme)); got != "You use a thyme sprig on O&lt;g, healing 5 hp of damage. They now have 45 hp." {
			t.Errorf("healing another: %q", got)
		}
		// Half of 5 and one more: 3 or 4.
		if ug = w.reload(ug.ID); ug.HerbalXP != 5 && ug.HerbalXP != 6 {
			t.Errorf("herbal xp = %d", ug.HerbalXP)
		}
		if og = w.reload(og.ID); og.HP != 45 {
			t.Errorf("patient hp = %d", og.HP)
		}
		if ms := w.heardAt(5, 9, 0, og.ID); len(ms) != 1 || ms[0].Text != "$ACTOR used a thyme sprig on $TARGET, healing 5 hp" {
			t.Errorf("messages: %+v", ms)
		}
		// A herbalist does better.
		w.skill(ug, "herb_lore")
		og = w.setHP(og, 40)
		if got := s(w.Use(ug, toOg, thyme)); got != "You use a thyme sprig on O&lt;g, healing 7 hp of damage. They now have 47 hp." {
			t.Errorf("a herbalist: %q", got)
		}

		// The dazed must be revived first.
		og = w.setHP(og, 0)
		link := s(w.UserLink(og, false, false))
		if got := s(w.Use(ug, toOg, thyme)); got != link+" are currently dazed and must be revived before healing items have any effect." {
			t.Errorf("healing the dazed: %q", got)
		}
		ug = w.setHP(ug, 0)
		if got := s(w.Use(ug, Target{}, thyme)); got != "<b>You</b> are currently dazed and must be revived before healing items have any effect." {
			t.Errorf("healing oneself, dazed: %q", got)
		}
		if w.has(ug, "thyme") != 2 {
			t.Errorf("%d sprigs left", w.has(ug, "thyme"))
		}
	})
}

func TestRevive(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		ug := w.user("Ug", 5, 9, 0)
		og := w.user("O<g", 5, 9, 0)
		w.Viewer = ug
		poultice := w.item("poultice")
		w.carry(ug, "poultice", 2)
		toOg := Target{Kind: TargetUser, ID: og.ID}
		const noEffect = ", however it doesn't have any effect. Try using it on someone who has been knocked out."

		if got := s(w.Use(ug, toOg, poultice)); got != "You try using a herbal poultice on O&lt;g"+noEffect {
			t.Errorf("reviving the well: %q", got)
		}
		if got := s(w.Use(ug, Target{}, poultice)); got != "You try using a herbal poultice on <b>yourself</b>"+noEffect {
			t.Errorf("reviving oneself, well: %q", got)
		}

		og = w.setHP(og, 0)
		w.Now = now.Add(48 * 3600 * 1e9)
		if got := s(w.Use(ug, toOg, poultice)); got != "You use a herbal poultice on O&lt;g, reviving them from their daze. They now have 5 hp." {
			t.Errorf("reviving: %q", got)
		}
		ug, og = w.reload(ug.ID), w.reload(og.ID)
		if og.HP != 5 || ug.APTenths != 900 || ug.HerbalXP != 13 || w.has(ug, "poultice") != 1 {
			t.Errorf("after reviving: hp %d, ap %d, xp %d, %d left", og.HP, ug.APTenths, ug.HerbalXP, w.has(ug, "poultice"))
		}
		if w.account(ug).Revives != 1 || !w.account(og).LastRevive.Equal(w.Now) {
			t.Errorf("revives %d, last revived %v", w.account(ug).Revives, w.account(og).LastRevive)
		}
		ms, err := w.Tx.MessagesFor(5, 9, 0, og.ID, w.Now)
		w.must(err)
		if len(ms) != 1 || ms[0].Text != "$ACTOR used a herbal poultice on $TARGET, reviving them from their daze." {
			t.Errorf("messages: %+v", ms)
		}

		ug = w.setHP(ug, 0)
		if got := s(w.Use(ug, Target{}, poultice)); got != "You cannot revive yourself." {
			t.Errorf("reviving oneself: %q", got)
		}
	})
}
