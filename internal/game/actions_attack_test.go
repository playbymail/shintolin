// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"errors"
	"strings"
	"testing"

	"github.com/playbymail/shintolin/internal/data"
	"github.com/playbymail/shintolin/internal/store"
)

// The data has two weapons made for tests: test_weapon always hits, for 10
// hp, and test_weapon2 misses 99 times in 100. Neither breaks.

func (w *world) item(key string) *data.Item {
	w.t.Helper()
	item := w.Data.Items.Key(key)
	if item == nil {
		w.t.Fatalf("no item %q", key)
	}
	return item
}

func (w *world) animal(key string, x, y, hp int) Target {
	w.t.Helper()
	id, err := w.Tx.InsertAnimal(store.Animal{TypeID: w.Data.Animals.Key(key).ID, X: x, Y: y, HP: hp})
	w.must(err)
	return Target{Kind: TargetAnimal, ID: id}
}

func (w *world) account(u *store.User) *store.Account {
	w.t.Helper()
	a, err := w.Tx.AccountByID(u.ID)
	w.must(err)
	return a
}

func (w *world) setHP(u *store.User, hp int) *store.User {
	w.t.Helper()
	w.must(w.Tx.SetHP(u.ID, hp))
	return w.reload(u.ID)
}

func TestAttackPlayer(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		ug := w.user("Ug", 5, 9, 0)
		og := w.user("McO<g", 5, 9, 0)
		w.Viewer = ug
		hammer, dud := w.item("test_weapon"), w.item("test_weapon2")
		toOg := Target{Kind: TargetUser, ID: og.ID}

		if got := s(w.Attack(ug, toOg, hammer)); got != "You don't have a hammer of the gods" {
			t.Errorf("no weapon: %q", got)
		}
		w.carry(ug, "test_weapon", 1)
		w.carry(ug, "test_weapon2", 1)
		w.carry(ug, "thyme", 1)
		if got := s(w.Attack(ug, toOg, w.item("thyme"))); got != "You can't attack with that." {
			t.Errorf("with a herb: %q", got)
		}
		for _, target := range []Target{{}, {Kind: TargetUser}, {Kind: TargetUser, ID: 99}, {Kind: TargetUser, ID: ug.ID},
			{Kind: TargetAnimal, ID: 99}, {Kind: TargetBuilding, X: 5, Y: 9}} {
			if got := s(w.Attack(ug, target, hammer)); got != "" {
				t.Errorf("attack on %+v: %q", target, got)
			}
		}
		if got := s(w.Attack(ug, toOg, nil)); got != "" {
			t.Errorf("with no item: %q", got)
		}
		if ug = w.reload(ug.ID); ug.APTenths != 1000 || ug.HP != 50 {
			t.Errorf("after attacks that never were: ap %d, hp %d", ug.APTenths, ug.HP)
		}

		// A hit.
		want := "<b>You</b> cudgeled McO&lt;g with a hammer of the gods for 10 hp damage. McO&lt;g flinched. "
		if got := s(w.Attack(ug, toOg, hammer)); got != want {
			t.Errorf("a hit:\n got %q\nwant %q", got, want)
		}
		ug, og = w.reload(ug.ID), w.reload(og.ID)
		if og.HP != 40 || ug.APTenths != 990 || ug.WarriorXP != 5 {
			t.Errorf("after a hit: og hp %d, ug ap %d xp %d", og.HP, ug.APTenths, ug.WarriorXP)
		}
		ms := w.heardAt(5, 9, 0, og.ID)
		if len(ms) != 1 || ms[0].Type != store.MsgAction || ms[0].TargetID != og.ID ||
			ms[0].Text != "$ACTOR cudgeled $TARGET with a hammer of the gods for 10 hp damage. $TARGET flinched." {
			t.Errorf("messages: %+v", ms)
		}

		// A miss says so, and leaves no message. With a fist, which
		// nobody needs to carry.
		got := s(w.Attack(ug, toOg, dud))
		if want := "<b>You</b> lunged at McO&lt;g with a unusable test weapon, but missed! McO&lt;g flinched."; got != want {
			t.Errorf("a miss:\n got %q\nwant %q", got, want)
		}
		if got := s(w.Attack(ug, toOg, w.item("fist"))); !strings.Contains(got, " McO&lt;g with a fist") {
			t.Errorf("with a fist: %q", got)
		}
		if og = w.reload(og.ID); og.HP < 39 || len(w.heardAt(5, 9, 0, og.ID)) > 2 {
			t.Errorf("after a miss and a punch: hp %d", og.HP)
		}

		// The knockout: xp, a kill, a death, and half the loser's frags,
		// rounded up. Everyone starts with one frag.
		og = w.setHP(og, 10)
		_, err := w.Tx.ChangeAccountStat(og.ID, store.AccountFrags, 4)
		w.must(err)
		ug = w.reload(ug.ID)
		xp := ug.WarriorXP
		want = "<b>You</b> cudgeled McO&lt;g with a hammer of the gods, knocking them out! Three of their frags were transferred to you. "
		if got := s(w.Attack(ug, toOg, hammer)); got != want {
			t.Errorf("the knockout:\n got %q\nwant %q", got, want)
		}
		ug, og = w.reload(ug.ID), w.reload(og.ID)
		ua, oa := w.account(ug), w.account(og)
		if og.HP != 0 || ug.WarriorXP != xp+30 || ua.Kills != 1 || oa.Deaths != 1 || ua.Frags != 4 || oa.Frags != 2 {
			t.Errorf("after the knockout: hp %d, xp +%d, kills %d, deaths %d, frags %d and %d",
				og.HP, ug.WarriorXP-xp, ua.Kills, oa.Deaths, ua.Frags, oa.Frags)
		}
		if got := s(w.Attack(ug, toOg, hammer)); got != "You attack McO&lt;g, but they're already knocked out." {
			t.Errorf("kicking them when they're down: %q", got)
		}

		// Out of reach. The capital is Ruby's, which flattens the rest.
		og = w.setHP(og, 50)
		w.must(w.Tx.SetPosition(og.ID, 5, 9, 1))
		if got := s(w.Attack(ug, toOg, hammer)); got != "Mco&lt;g isn't in the vicinity." {
			t.Errorf("out of reach: %q", got)
		}
	})
}

func TestTransferFrags(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		ug, og := w.user("Ug", 0, 0, 0), w.user("Og", 0, 0, 0)
		// Everyone starts with one frag.
		if got := s(w.transferFrags(ug.ID, og.ID)); got != "One of their frags were transferred to you." {
			t.Errorf("one frag: %q", got)
		}
		if a, b := w.account(ug).Frags, w.account(og).Frags; a != 2 || b != 0 {
			t.Errorf("frags %d and %d", a, b)
		}
		if got := s(w.transferFrags(ug.ID, og.ID)); got != "" {
			t.Errorf("no frags: %q", got)
		}
		if a, b := w.account(ug).Frags, w.account(og).Frags; a != 2 || b != 0 {
			t.Errorf("frags %d and %d after taking none", a, b)
		}
	})
}

func TestAttackAnimal(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		w.tile(5, 9, "forest", "hut", 30)
		ug := w.user("Ug", 5, 9, 0)
		w.Viewer = ug
		w.carry(ug, "test_weapon", 1)
		hammer := w.item("test_weapon")
		hive := w.animal("beehive", 5, 9, 20)

		// A beehive stays where it is and stings four times in five.
		got := s(w.Attack(ug, hive, hammer))
		const hit = "<b>You</b> cudgeled the beehive with a hammer of the gods for 10 hp damage. "
		const sting = "The beehive is surrounded by a swarm of angry bees, which sting you, for 1 hp damage. "
		if got != hit+" " && got != hit+sting {
			t.Errorf("a hit: %q", got)
		}
		ug = w.reload(ug.ID)
		if stung := strings.Contains(got, "sting"); stung != (ug.HP == 49) {
			t.Errorf("stung %v, hp %d", stung, ug.HP)
		}
		a, err := w.Tx.AnimalByID(hive.ID)
		w.must(err)
		if a.HP != 10 || a.X != 5 || a.Y != 9 {
			t.Errorf("the hive: %+v", a)
		}

		// From indoors an animal is out of reach.
		w.must(w.Tx.SetPosition(ug.ID, 5, 9, 1))
		if got := s(w.Attack(w.reload(ug.ID), hive, hammer)); got != "The beehive isn't in the vicinity." {
			t.Errorf("from indoors: %q", got)
		}
		w.must(w.Tx.SetPosition(ug.ID, 5, 9, 0))
		ug = w.reload(ug.ID)

		// The kill.
		xp := ug.WarriorXP
		want := "<b>You</b> cudgeled the beehive with a hammer of the gods, killing it! From the carcass you collect three honeycombs. "
		if got := s(w.Attack(ug, hive, hammer)); got != want {
			t.Errorf("the kill:\n got %q\nwant %q", got, want)
		}
		if _, err := w.Tx.AnimalByID(hive.ID); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("the hive is still there: %v", err)
		}
		if ug = w.reload(ug.ID); w.has(ug, "honeycomb") != 3 || ug.WarriorXP != xp+30 {
			t.Errorf("after the kill: %d honeycombs, xp +%d", w.has(ug, "honeycomb"), ug.WarriorXP-xp)
		}
		if got := s(w.Attack(ug, hive, hammer)); got != "" {
			t.Errorf("attacking a dead animal: %q", got)
		}
		// Nobody is told.
		if ms := w.heardAt(5, 9, 0, 0); len(ms) != 0 {
			t.Errorf("messages: %+v", ms)
		}
	})
}

func TestAnimalFleesAndBites(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		ug := w.user("Ug", 5, 9, 0)
		w.Viewer = ug
		w.carry(ug, "test_weapon2", 1)
		dud := w.item("test_weapon2")

		// With wilderness all round a deer has nowhere to run.
		w.tile(5, 9, "forest", "", 0)
		deer := w.animal("deer", 5, 9, 30)
		for range 30 {
			if got := s(w.Attack(ug, deer, dud)); strings.Contains(got, "flees") {
				t.Fatalf("a deer fled into the wilderness: %q", got)
			}
		}
		// Given forest, it goes.
		for x := 4; x <= 6; x++ {
			for y := 8; y <= 10; y++ {
				w.tile(x, y, "forest", "", 0)
			}
		}
		fled := false
		for range 30 {
			got := s(w.Attack(ug, deer, dud))
			if fled = strings.HasSuffix(got, "but missed! The deer flees the area."); fled {
				break
			}
		}
		a, err := w.Tx.AnimalByID(deer.ID)
		w.must(err)
		if !fled || (a.X == 5 && a.Y == 9) || a.X < 4 || a.X > 6 || a.Y < 8 || a.Y > 10 {
			t.Errorf("fled %v, the deer is at (%d, %d)", fled, a.X, a.Y)
		}
		if got := s(w.Attack(ug, deer, dud)); got != "The deer isn't in the vicinity." {
			t.Errorf("after it fled: %q", got)
		}

		// A weak hunter is knocked out by what they hunt.
		ug = w.setHP(ug, 1)
		hive := w.animal("beehive", 5, 9, 20)
		out := false
		for range 30 {
			got := s(w.Attack(ug, hive, dud))
			if out = strings.HasSuffix(got, "which sting you, knocking <b>you</b> out!"); out {
				break
			}
		}
		if ug = w.reload(ug.ID); !out || ug.HP != 0 || w.account(ug).Deaths != 1 {
			t.Errorf("knocked out %v, hp %d, deaths %d", out, ug.HP, w.account(ug).Deaths)
		}
	})
}

func TestAttackBuilding(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		w.tile(5, 9, "grassland", "hut", 2)
		ug := w.user("Ug", 5, 9, 0)
		og := w.user("Og", 5, 9, 0)
		w.Viewer = ug
		w.must(w.Tx.SetPosition(og.ID, 5, 9, 1))
		w.must(w.Tx.SetWriting(5, 9, 1, "home"))
		w.carry(ug, "test_weapon", 1)
		hammer := w.item("test_weapon")
		hut := Target{Kind: TargetBuilding, X: 5, Y: 9}

		// One point of damage one time in three, whatever the weapon.
		const stem = "<b>You</b> cudgeled the hut with a hammer of the gods"
		blows, grazes := 0, 0
		for {
			got := s(w.Attack(ug, hut, hammer))
			blows++
			if got == stem+", destroying it! " {
				break
			}
			switch got {
			case stem + " for 0 hp damage.  ":
				grazes++
			case stem + " for 1 hp damage.  ":
			default:
				t.Fatalf("blow %d: %q", blows, got)
			}
			if blows > 100 {
				t.Fatal("the hut will not fall")
			}
		}
		if blows-grazes != 2 {
			t.Errorf("%d blows, %d of them grazes, to take 2 hp", blows, grazes)
		}
		tile, err := w.Tx.Tile(5, 9)
		w.must(err)
		if tile.BuildingID != 0 || tile.BuildingHP != 0 {
			t.Errorf("the tile: %+v", tile)
		}
		if og = w.reload(og.ID); og.Z != 0 {
			t.Errorf("Og is still on floor %d", og.Z)
		}
		if got := s(w.Tx.Writing(5, 9, 1)); got != "" {
			t.Errorf("the writing survived: %q", got)
		}
		var texts []string
		for _, m := range w.heardAt(5, 9, 0, 0) {
			if m.Type != store.MsgPersistent {
				t.Errorf("message %+v", m)
			}
			texts = append(texts, m.Text)
		}
		if len(texts) != blows+1 || texts[0] != "$ACTOR attacked a hut" || texts[len(texts)-2] != "A hut was destroyed!" {
			t.Errorf("messages: %q", texts)
		}
		if ug = w.reload(ug.ID); ug.APTenths != 1000-10*blows || ug.WarriorXP != 20+1+1 {
			t.Errorf("ap %d after %d blows, xp %d", ug.APTenths, blows, ug.WarriorXP)
		}

		// A building with no hp left reads oddly, as it always did.
		w.tile(5, 9, "grassland", "stockpile", 0)
		if got := s(w.Attack(ug, hut, hammer)); got != "You attack the stockpile, but they're already knocked out." {
			t.Errorf("a building with no hp: %q", got)
		}
		// From the next tile.
		w.tile(5, 8, "grassland", "hut", 30)
		if got := s(w.Attack(ug, Target{Kind: TargetBuilding, X: 5, Y: 8}, hammer)); got != "The hut isn't in the vicinity." {
			t.Errorf("a far building: %q", got)
		}
	})
}

func TestAttackTotem(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		w.tile(5, 9, "grassland", "totem", 1)
		w.tile(6, 10, "grassland", "hut", 30)
		w.tile(4, 9, "grassland", "longhouse1", 30)
		w.tile(5, 8, "grassland", "stockpile", 10)
		w.tile(8, 9, "grassland", "hut", 30) // too far to count
		id, err := w.Tx.CreateSettlement("Ug<ville>", 5, 9, now)
		w.must(err)
		far, err := w.Tx.CreateSettlement("Farville", 7, 9, now)
		w.must(err)
		ug := w.user("Ug", 5, 9, 0)
		og := w.user("Og", 5, 9, id)
		zed := w.user("Zed", 7, 9, far)
		w.Viewer = ug
		w.carry(ug, "test_weapon", 1)
		hammer := w.item("test_weapon")
		totem := Target{Kind: TargetBuilding, X: 5, Y: 9}

		want := "There are still 2 large buildings in the vicinity. You must destroy all the buildings in the area before you can attack the totem pole."
		if got := s(w.Attack(ug, totem, hammer)); got != want {
			t.Errorf("a guarded totem: %q", got)
		}
		if ug = w.reload(ug.ID); ug.APTenths != 1000 {
			t.Errorf("a refused attack cost ap: %d", ug.APTenths)
		}
		w.tile(6, 10, "grassland", "", 0)
		w.tile(4, 9, "grassland", "", 0)

		for i := 0; ; i++ {
			got := s(w.Attack(ug, totem, hammer))
			if strings.HasSuffix(got, ", destroying it! ") {
				break
			}
			if i > 100 {
				t.Fatal("the totem will not fall")
			}
		}
		// The settlement founded there goes with it, though another totem
		// stands in reach; the other settlement stays.
		if _, err := w.Tx.SettlementByID(id); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("the settlement is still there: %v", err)
		}
		if _, err := w.Tx.SettlementByID(far); err != nil {
			t.Errorf("the other settlement: %v", err)
		}
		if w.account(og).SettlementID != 0 || w.account(zed).SettlementID != far {
			t.Errorf("Og belongs to %d, Zed to %d", w.account(og).SettlementID, w.account(zed).SettlementID)
		}
		found := false
		for _, m := range w.heardAt(5, 9, 0, 0) {
			found = found || m.Text == "The settlement of Ug&lt;ville&gt; was destroyed!"
		}
		if !found {
			t.Errorf("no word of the settlement's end: %+v", w.heardAt(5, 9, 0, 0))
		}
	})
}

func TestWeaponBreaks(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		ug := w.user("Ug", 5, 9, 0)
		og := w.user("Og", 5, 9, 0)
		w.Viewer = ug
		w.carry(ug, "stick", 1)
		stick := w.item("stick")
		toOg := Target{Kind: TargetUser, ID: og.ID}

		// A stick hits one time in four and breaks on one hit in ten.
		broke := false
		for range 400 {
			w.setHP(og, 50)
			got := s(w.Attack(ug, toOg, stick))
			if strings.Contains(got, "missed") && strings.Contains(got, "breaks") {
				t.Fatalf("a stick broke on a miss: %q", got)
			}
			if broke = strings.HasSuffix(got, " Your cherished stick breaks! You throw away the useless pieces in disgust."); broke {
				break
			}
		}
		if !broke || w.has(ug, "stick") != 0 {
			t.Errorf("broke %v, %d sticks left", broke, w.has(ug, "stick"))
		}
		if got := s(w.Attack(ug, toOg, stick)); got != "You don't have a stick" {
			t.Errorf("with a broken stick: %q", got)
		}
	})
}

// A player who is knocked out can do what their page offers and no more.
func TestActWhenKnockedOut(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		w.tile(5, 9, "grassland", "stockpile", 10)
		w.tile(5, 8, "grassland", "", 0)
		ug := w.user("Ug", 5, 9, 0)
		og := w.user("Og", 5, 9, 0)
		w.carry(ug, "test_weapon", 1)
		w.carry(ug, "hand_axe", 1)
		w.pile(5, 9, "stick", 3)
		ug = w.setHP(ug, 0)
		w.Viewer = ug
		hammer, stick := w.item("test_weapon").ID, w.item("stick").ID

		for action, in := range map[string]Input{
			"attack": {Item: hammer, Target: Target{Kind: TargetUser, ID: og.ID}},
			"take":   {Item: stick, Number: 1},
			"write":  {Text: "x"},
		} {
			if got := s(w.Act(ug, action, in)); got != "" {
				t.Errorf("%s while knocked out: %q", action, got)
			}
		}
		if og = w.reload(og.ID); og.HP != 50 || w.onGround(5, 9, "stick") != 3 {
			t.Errorf("og hp %d, %d sticks on the pile", og.HP, w.onGround(5, 9, "stick"))
		}
		if got := s(w.Act(ug, "drop", Input{Item: hammer, Number: 1})); got != "You drop a hammer of the gods." {
			t.Errorf("drop while knocked out: %q", got)
		}
		if got := s(w.Act(ug, "move", Input{Y: -1})); got != "You head North." {
			t.Errorf("move while knocked out: %q", got)
		}
	})
}
