// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"strings"
	"testing"

	"github.com/playbymail/shintolin/internal/store"
)

// rest gives a player their AP back.
func (w *world) rest(u *store.User) *store.User {
	w.t.Helper()
	_, err := w.Tx.ChangeAP(u.ID, 2000)
	w.must(err)
	return w.reload(u.ID)
}

// at returns the tile at (x, y).
func (w *world) at(x, y int) store.Tile {
	w.t.Helper()
	tile, err := w.Tx.Tile(x, y)
	w.must(err)
	return tile
}

func TestCraft(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		w.tile(5, 9, "grassland", "", 0)
		ug := w.user("Ug", 5, 9, 0)

		for name, tc := range map[string]struct{ item, want string }{
			"not craftable": {"thyme", "That item cannot be crafted."},
			"no skill":      {"stone_axe", "You do not have the required skills to craft that."},
			"no building":   {"digging_stick", "You must be in the vicinity of a campfire to craft a digging stick."},
			"no tool":       {"hand_axe", "You need a stone to build a hand axe."},
		} {
			if got := s(w.Craft(ug, w.item(tc.item))); got != tc.want {
				t.Errorf("%s: %q, want %q", name, got, tc.want)
			}
		}
		if got := s(w.Craft(ug, nil)); got != "" {
			t.Errorf("no item: %q", got)
		}
		w.carry(ug, "stone", 1)
		if got, want := s(w.Craft(ug, w.item("hand_axe"))), "You need a flint to build a hand axe."; got != want {
			t.Errorf("no material: %q, want %q", got, want)
		}
		if ug = w.reload(ug.ID); ug.APTenths != 1000 || ug.CraftXP != 0 {
			t.Errorf("after crafts that never were: ap %d, xp %d", ug.APTenths, ug.CraftXP)
		}

		// The tool is kept and the material used up.
		w.carry(ug, "flint", 1)
		if got, want := s(w.Craft(ug, w.item("hand_axe"))), "You craft a hand axe. "; got != want {
			t.Errorf("a hand axe: %q, want %q", got, want)
		}
		ug = w.reload(ug.ID)
		if ug.APTenths != 900 || ug.CraftXP != 10 || w.has(ug, "flint") != 0 || w.has(ug, "stone") != 1 || w.has(ug, "hand_axe") != 1 {
			t.Errorf("after a hand axe: ap %d, xp %d, flint %d, stone %d, axes %d",
				ug.APTenths, ug.CraftXP, w.has(ug, "flint"), w.has(ug, "stone"), w.has(ug, "hand_axe"))
		}

		// Some crafts make several, in a building, with something left over.
		w.tile(5, 9, "grassland", "bakery", 50)
		w.skill(ug, "baking")
		w.carry(ug, "flour_pot", 1)
		w.carry(ug, "water_pot", 1)
		bread := w.item("bread")
		if got, want := s(w.Craft(ug, bread)), "You craft six "+bread.Plural+"."; got != want {
			t.Errorf("bread: %q, want %q", got, want)
		}
		ug = w.reload(ug.ID)
		if w.has(ug, "bread") != 6 || w.has(ug, "pot") != 2 || w.has(ug, "flour_pot") != 0 || ug.HerbalXP != 4 || ug.APTenths != 820 {
			t.Errorf("after bread: bread %d, pots %d, flour %d, herbal xp %d, ap %d",
				w.has(ug, "bread"), w.has(ug, "pot"), w.has(ug, "flour_pot"), ug.HerbalXP, ug.APTenths)
		}

		// A tool may break, but only after the work is done.
		w.carry(ug, "log", 200)
		broke := false
		for range 200 {
			ug = w.rest(ug)
			if w.has(ug, "stone_axe") == 0 {
				w.carry(ug, "stone_axe", 1)
			}
			got := s(w.Craft(ug, w.item("stick")))
			w.carry(ug, "stick", -6)
			if !strings.HasPrefix(got, "You craft six sticks. ") {
				t.Fatalf("sticks: %q", got)
			}
			if strings.HasSuffix(got, "Your cherished stone axe breaks! You throw away the useless pieces in disgust.") {
				broke = true
				if w.has(ug, "stone_axe") != 0 {
					t.Error("the broken axe is still carried")
				}
			}
		}
		if !broke || w.has(ug, "stick") != 0 || w.has(ug, "log") != 0 {
			t.Errorf("after 200 crafts: broke %v, sticks %d, logs %d", broke, w.has(ug, "stick"), w.has(ug, "log"))
		}
	})
}

func TestBuild(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		w.tile(5, 9, "grassland", "", 0)
		ug := w.user("Ug", 5, 9, 0)
		id := func(key string) int { return w.Data.Buildings.Key(key).ID }

		for _, n := range []int{0, 999} {
			if got := s(w.Build(ug, n)); got != "" {
				t.Errorf("building %d: %q", n, got)
			}
		}
		if got, want := s(w.Build(ug, id("hut"))), "You don't have the required skills to build a hut."; got != want {
			t.Errorf("no skill: %q", got)
		}
		w.skill(ug, "construction")
		if got, want := s(w.Build(ug, id("hut"))), "You need twenty sticks and five staves to build a hut."; got != want {
			t.Errorf("no materials: %q, want %q", got, want)
		}
		if got, want := s(w.Build(ug, id("longhouse1"))), "A longhouse (1/2) can only be built in an established settlement."; got != want {
			t.Errorf("no settlement: %q, want %q", got, want)
		}

		w.carry(ug, "stick", 40)
		w.carry(ug, "staff", 5)
		if got := s(w.Build(ug, id("hut"))); got != w.Data.Buildings.Key("hut").BuildMsg {
			t.Errorf("a hut: %q", got)
		}
		ug = w.reload(ug.ID)
		if tile := w.at(5, 9); tile.BuildingID != id("hut") || tile.BuildingHP != 30 {
			t.Errorf("the tile after a hut: %+v", tile)
		}
		if ug.APTenths != 600 || ug.CraftXP != 25 || w.has(ug, "stick") != 20 || w.has(ug, "staff") != 0 {
			t.Errorf("after a hut: ap %d, xp %d, sticks %d, staves %d", ug.APTenths, ug.CraftXP, w.has(ug, "stick"), w.has(ug, "staff"))
		}
		if got := w.messages(ug); got != "persistent: $ACTOR built a hut\n" {
			t.Errorf("messages: %q", got)
		}

		// Nothing else goes where a building stands.
		w.carry(ug, "stone", 8)
		if got, want := s(w.Build(ug, id("stockpile"))), "You cannot build a stockpile here."; got != want {
			t.Errorf("on a hut: %q", got)
		}

		// A campfire starts small, and pays wanderer XP.
		w.tile(5, 9, "grassland", "", 0)
		s(w.Build(ug, id("campfire")))
		ug = w.reload(ug.ID)
		if tile := w.at(5, 9); tile.BuildingID != id("campfire") || tile.BuildingHP != 10 || ug.WanderXP != 5 {
			t.Errorf("after a campfire: %+v, wander xp %d", tile, ug.WanderXP)
		}

		// A field is not a building: it changes the ground.
		w.skill(ug, "agriculture")
		w.tile(5, 9, "forest", "", 0)
		if got, want := s(w.Build(ug, id("field"))), "You cannot build a field here."; got != want {
			t.Errorf("a field in a forest: %q", got)
		}
		w.tile(5, 9, "grassland", "", 0)
		if got, want := s(w.Build(ug, id("field"))), "You need a digging stick to build a field."; got != want {
			t.Errorf("a field with no tool: %q", got)
		}
		w.carry(ug, "digging_stick", 1)
		if got := s(w.Build(ug, id("field"))); !strings.HasPrefix(got, "It's tiring work, but you manage to turn over the soil") {
			t.Errorf("a field: %q", got)
		}
		ug = w.reload(ug.ID)
		if tile := w.at(5, 9); tile.Terrain != w.Data.Terrains.Key("empty_field").ID || tile.HP != 2 || tile.BuildingID != 0 || ug.HerbalXP != 10 {
			t.Errorf("after a field: %+v, herbal xp %d", tile, ug.HerbalXP)
		}
	})
}

func TestBuildTotem(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		w.tile(5, 9, "grassland", "", 0)
		w.tile(5, 8, "grassland", "hut", 30)
		ug := w.user("Ug", 5, 9, 0)
		w.skill(ug, "settling")
		w.carry(ug, "log", 1)
		totem := w.Data.Buildings.Key("totem").ID

		want := "There are only 1 huts near here; there must be at least three huts within your field of view (excluding corners) to build a new totem pole."
		if got := s(w.Build(ug, totem)); got != want || w.Redirect != "" {
			t.Errorf("one hut: %q, redirect %q", got, w.Redirect)
		}
		w.tile(6, 9, "grassland", "hut", 30)
		w.tile(7, 11, "grassland", "hut", 30) // a corner of the view: too far
		if got := s(w.Build(ug, totem)); !strings.HasPrefix(got, "There are only 2 huts") {
			t.Errorf("two huts in reach: %q", got)
		}
		w.tile(4, 11, "grassland", "hut", 30) // the edge of the view, but no corner
		w.tile(5, 29, "grassland", "totem", 30)
		if got := s(w.Build(ug, totem)); !strings.HasPrefix(got, "There is already 1 settlements near here;") {
			t.Errorf("a totem pole twenty tiles off: %q", got)
		}
		w.tile(5, 29, "grassland", "", 0)
		w.tile(5, 30, "grassland", "totem", 30)

		// The player is sent to name the settlement; nothing is built yet.
		if got := s(w.Build(ug, totem)); got == "" || w.Redirect != SettlePage {
			t.Errorf("a fine spot: %q, redirect %q", got, w.Redirect)
		}
		if tile := w.at(5, 9); tile.BuildingID != 0 || w.has(ug, "log") != 1 || w.reload(ug.ID).APTenths != 1000 {
			t.Errorf("before settling: %+v, logs %d", tile, w.has(ug, "log"))
		}
		if ok, msg, err := w.CanSettle(5, 9); err != nil || !ok || !strings.HasPrefix(msg, "This looks like a fine spot") {
			t.Errorf("CanSettle = %v, %q, %v", ok, msg, err)
		}
	})
}

func TestRepair(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		w.tile(5, 9, "grassland", "hut", 5)
		ug := w.user("Ug", 5, 9, 0)
		hut := w.Data.Buildings.Key("hut").ID

		if got, want := s(w.Build(ug, hut)), "You don't have the required skills to repair the hut."; got != want {
			t.Errorf("no skill: %q", got)
		}
		w.skill(ug, "construction")
		if got, want := s(w.Build(ug, hut)), "You need thirteen sticks and three staves to repair the hut."; got != want {
			t.Errorf("no materials: %q, want %q", got, want)
		}
		w.carry(ug, "stick", 13)
		w.carry(ug, "staff", 4)
		if got, want := s(w.Build(ug, hut)), "You repair the hut. "; got != want {
			t.Errorf("a repair: %q", got)
		}
		ug = w.reload(ug.ID)
		if tile := w.at(5, 9); tile.BuildingHP != 30 || ug.APTenths != 610 || ug.CraftXP != 16 || w.has(ug, "stick") != 0 || w.has(ug, "staff") != 1 {
			t.Errorf("after a repair: hp %d, ap %d, xp %d, sticks %d, staves %d",
				tile.BuildingHP, ug.APTenths, ug.CraftXP, w.has(ug, "stick"), w.has(ug, "staff"))
		}
		if got := w.messages(ug); got != "persistent: $ACTOR repaired a hut\n" {
			t.Errorf("messages: %q", got)
		}

		// A sound building is repaired all the same, for a third of its AP.
		if got := s(w.Build(ug, hut)); got != "You repair the hut. " {
			t.Errorf("a needless repair: %q", got)
		}
		if ug = w.reload(ug.ID); ug.APTenths != 480 || ug.CraftXP != 16 {
			t.Errorf("after a needless repair: ap %d, xp %d", ug.APTenths, ug.CraftXP)
		}
	})
}

func TestChopTree(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		w.tile(5, 9, "grassland", "", 0)
		ug := w.user("Ug", 5, 9, 0)
		if got := s(w.ChopTree(ug)); got != "There are no trees here." {
			t.Errorf("on grass: %q", got)
		}
		w.tile(5, 9, "thick_forest", "hut", 30)
		w.must(w.Tx.SetPosition(ug.ID, 5, 9, 1))
		if got := s(w.ChopTree(w.reload(ug.ID))); got != "You cannot chop down trees while inside." {
			t.Errorf("inside: %q", got)
		}
		w.must(w.Tx.SetPosition(ug.ID, 5, 9, 0))
		ug = w.reload(ug.ID)
		if got := s(w.ChopTree(ug)); got != "You need an axe to chop down trees." {
			t.Errorf("no axe: %q", got)
		}

		w.carry(ug, "hand_axe", 1)
		first := s(w.ChopTree(ug))
		if !strings.HasPrefix(first, "You chop down a tree, taking the heavy log.") {
			t.Errorf("a tree: %q", first)
		}
		ug = w.reload(ug.ID)
		if ug.APTenths != 920 || ug.WanderXP != 2 || w.has(ug, "log") != 1 {
			t.Errorf("after a tree: ap %d, xp %d, logs %d", ug.APTenths, ug.WanderXP, w.has(ug, "log"))
		}
		if got := w.messages(ug); got != "persistent: $ACTOR chopped down a tree\n" {
			t.Errorf("messages: %q", got)
		}
		w.skill(ug, "lumberjack")
		w.must(w.Tx.UpdateTile(w.tile(5, 9, "thick_forest", "", 0)))
		s(w.ChopTree(ug))
		if ug = w.reload(ug.ID); ug.APTenths != 880 {
			t.Errorf("a lumberjack's ap: %d", ug.APTenths)
		}

		// Sooner or later the forest thins, a step at a time. Ground that
		// has been searched bare ends as a dirt track.
		chopUntil := func(from, to string, hp int) {
			t.Helper()
			tile := w.tile(5, 9, from, "", 0)
			tile.HP = hp
			w.must(w.Tx.UpdateTile(tile))
			for range 500 {
				ug = w.rest(ug)
				got := s(w.ChopTree(ug))
				now := w.Terrain(w.at(5, 9)).Key
				thinned := strings.HasSuffix(got, " The tree cover in this area has been reduced.")
				if thinned != (now != from) {
					t.Fatalf("%s: %q, but the terrain is %s", from, got, now)
				}
				if thinned {
					if now != to {
						t.Errorf("%s thinned to %s, want %s", from, now, to)
					}
					return
				}
			}
			t.Errorf("%s never thinned", from)
		}
		chopUntil("thick_forest", "forest", 3)
		chopUntil("forest", "woodland", 3)
		chopUntil("woodland", "cleared_wood", 3)
		chopUntil("woodland", "dirt_track", 0)
		chopUntil("pine_forest_3", "pine_forest_2", 3)
		chopUntil("pine_forest_2", "pine_forest_1", 0)
		chopUntil("pine_forest_1", "cleared_wood", 1)
	})
}

func TestQuarry(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		w.tile(5, 9, "grassland", "", 0)
		ug := w.user("Ug", 5, 9, 0)
		if got := s(w.Quarry(ug)); got != "You cannot quarry here." {
			t.Errorf("on grass: %q", got)
		}
		w.tile(5, 9, "cliff_bottom", "", 0)
		if got := s(w.Quarry(ug)); got != "You do not have the required skills to quarry." {
			t.Errorf("no skill: %q", got)
		}
		w.skill(ug, "quarrying")
		if got := s(w.Quarry(ug)); got != "You need a pick to quarry here." {
			t.Errorf("no pick: %q", got)
		}
		if ug = w.reload(ug.ID); ug.APTenths != 1000 {
			t.Errorf("ap before quarrying: %d", ug.APTenths)
		}

		boulders, blanks, broke := 0, 0, 0
		for range 200 {
			ug = w.rest(ug)
			if w.has(ug, "bone_pick") == 0 {
				w.carry(ug, "bone_pick", 1)
			}
			got := s(w.Quarry(ug))
			switch {
			case strings.HasPrefix(got, "Chipping away at the rock face, you manage to work free a large boulder. "):
				boulders++
			case strings.HasPrefix(got, "You chip away at the rock face, but fail to remove anything. "):
				blanks++
			default:
				t.Fatalf("quarry: %q", got)
			}
			if strings.HasSuffix(got, "Your cherished bone pick breaks! You throw away the useless pieces in disgust.") {
				broke++
			}
			if ap := w.reload(ug.ID).APTenths; ap != 960 {
				t.Fatalf("ap after quarrying: %d", ap)
			}
		}
		ug = w.reload(ug.ID)
		if boulders < 70 || blanks < 70 || broke == 0 || w.has(ug, "boulder") != boulders {
			t.Errorf("200 tries: %d boulders (%d carried), %d blanks, %d picks broken", boulders, w.has(ug, "boulder"), blanks, broke)
		}
		// 2.5 XP a boulder, the half going either way.
		if ug.CraftXP < boulders*2 || ug.CraftXP > boulders*3 {
			t.Errorf("craft xp %d for %d boulders", ug.CraftXP, boulders)
		}
	})
}

func TestAddFuel(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		w.tile(5, 9, "grassland", "hut", 30)
		ug := w.user("Ug", 5, 9, 0)
		w.carry(ug, "stick", 1)
		if got := s(w.AddFuel(ug)); got != "There's nothing to add fuel to here." {
			t.Errorf("on a hut: %q", got)
		}
		w.tile(5, 9, "grassland", "campfire", 31)
		if got := s(w.AddFuel(ug)); got != "The fire is very large and is too hot to approach." {
			t.Errorf("a big fire: %q", got)
		}
		w.tile(5, 9, "grassland", "campfire", 30)
		if got := s(w.AddFuel(ug)); got != "You throw a stick on the fire." {
			t.Errorf("a stick: %q", got)
		}
		ug = w.reload(ug.ID)
		if tile := w.at(5, 9); tile.BuildingHP != 31 || w.has(ug, "stick") != 0 || ug.APTenths != 990 || ug.WanderXP != 1 {
			t.Errorf("after a stick: hp %d, sticks %d, ap %d, xp %d", tile.BuildingHP, w.has(ug, "stick"), ug.APTenths, ug.WanderXP)
		}
		w.tile(5, 9, "grassland", "campfire", 3)
		if got := s(w.AddFuel(ug)); got != "You don't have any sticks to add to the fire." {
			t.Errorf("no stick: %q", got)
		}
		if got := w.messages(ug); got != "" {
			t.Errorf("messages: %q", got)
		}
	})
}

func TestActMaking(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		w.tile(5, 9, "forest", "campfire", 10)
		ug := w.user("Ug", 5, 9, 0)
		w.carry(ug, "stick", 3)
		w.carry(ug, "hand_axe", 1)
		stick := w.item("stick").ID

		// Knocked out, a player makes nothing.
		ug = w.setHP(ug, 0)
		for _, action := range []string{"add fuel", "build", "chop tree", "craft", "quarry"} {
			in := Input{Item: w.item("digging_stick").ID, Building: w.Data.Buildings.Key("campfire").ID}
			if got := s(w.Act(ug, action, in)); got != "" {
				t.Errorf("%s while knocked out: %q", action, got)
			}
		}
		ug = w.setHP(ug, 50)
		if got := s(w.Act(ug, "add fuel", Input{})); got != "You throw a stick on the fire." {
			t.Errorf("add fuel: %q", got)
		}
		if got := s(w.Act(ug, "chop tree", Input{})); !strings.HasPrefix(got, "You chop down a tree") {
			t.Errorf("chop tree: %q", got)
		}
		if got := s(w.Act(ug, "craft", Input{Item: w.item("digging_stick").ID})); !strings.HasPrefix(got, "You craft a digging stick.") {
			t.Errorf("craft: %q", got)
		}
		if got := s(w.Act(ug, "craft", Input{Item: stick})); got != "You need a stone axe to build a stick." {
			t.Errorf("craft with no tool: %q", got)
		}
		if got := s(w.Act(ug, "quarry", Input{})); got != "You cannot quarry here." {
			t.Errorf("quarry: %q", got)
		}
		if got := s(w.Act(ug, "build", Input{Building: w.Data.Buildings.Key("stockpile").ID})); got != "You cannot build a stockpile here." {
			t.Errorf("build: %q", got)
		}
	})
}
