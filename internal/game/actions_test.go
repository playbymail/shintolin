// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/playbymail/shintolin/internal/store"
)

// has returns how many of an item a player carries.
func (w *world) has(u *store.User, item string) int {
	w.t.Helper()
	n, err := w.Tx.InventoryAmount(u.ID, w.Data.Items.Key(item).ID)
	w.must(err)
	return n
}

// onGround returns how many of an item lie on a tile.
func (w *world) onGround(x, y int, item string) int {
	w.t.Helper()
	n, err := w.Tx.StockpileAmount(x, y, w.Data.Items.Key(item).ID)
	w.must(err)
	return n
}

func (w *world) carry(u *store.User, item string, n int) {
	w.t.Helper()
	_, err := w.Tx.ChangeInventory(u.ID, w.Data.Items.Key(item).ID, n)
	w.must(err)
}

func (w *world) pile(x, y int, item string, n int) {
	w.t.Helper()
	_, err := w.Tx.ChangeStockpile(x, y, w.Data.Items.Key(item).ID, n)
	w.must(err)
}

// messages returns the bodies of the messages a player would see.
func (w *world) messages(u *store.User) string {
	w.t.Helper()
	ms, err := w.Tx.MessagesFor(u.X, u.Y, u.Z, u.ID, now)
	w.must(err)
	var b strings.Builder
	for _, m := range ms {
		b.WriteString(m.Type + ": " + m.Text + "\n")
	}
	return b.String()
}

func TestParseTarget(t *testing.T) {
	for in, want := range map[string]Target{
		"7:user":        {Kind: TargetUser, ID: 7},
		"12:animal":     {Kind: TargetAnimal, ID: 12},
		"5,-9:building": {Kind: TargetBuilding, X: 5, Y: -9},
		"x:user":        {Kind: TargetUser},
		"7":             {},
		"7:tree":        {},
		"":              {},
	} {
		if got := ParseTarget(in); got != want {
			t.Errorf("ParseTarget(%q) = %+v, want %+v", in, got, want)
		}
	}
}

func TestRandHelpers(t *testing.T) {
	r := NewRand(1, 2)
	ones := 0
	for range 1000 {
		switch n := r.ToInt(0.3); n {
		case 0:
		case 1:
			ones++
		default:
			t.Fatalf("ToInt(0.3) = %d", n)
		}
	}
	if ones < 250 || ones > 350 {
		t.Errorf("ToInt(0.3) was 1 %d times in 1000", ones)
	}
	if n := r.ToInt(2); n != 2 {
		t.Errorf("ToInt(2) = %d", n)
	}

	if _, ok := r.Select(nil, 100); ok {
		t.Error("Select chose from nothing")
	}
	if _, ok := r.Select([]float64{0, 0}, 100); ok {
		t.Error("Select chose an option with no chance")
	}
	if i, ok := r.Select([]float64{0, 100}, 100); !ok || i != 1 {
		t.Errorf("Select with a certainty = %d, %v", i, ok)
	}
	counts := [2]int{}
	none := 0
	for range 1000 {
		if i, ok := r.Select([]float64{10, 30}, 100); ok {
			counts[i]++
		} else {
			none++
		}
	}
	if counts[0] < 60 || counts[0] > 140 || counts[1] < 250 || counts[1] > 350 || none < 540 {
		t.Errorf("Select chose %v and nothing %d times", counts, none)
	}
	// Out of their own total, something is always chosen.
	for range 100 {
		if _, ok := r.Select([]float64{1, 3}, 0); !ok {
			t.Fatal("Select with no denominator chose nothing")
		}
	}
}

func TestMove(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		w.tile(5, 9, "grassland", "hut", 30)
		w.tile(5, 8, "grassland", "", 0)
		w.tile(6, 9, "deep_lake", "", 0)
		w.tile(4, 9, "dirt_track", "", 0)
		w.tile(4, 8, "forest", "", 0)
		ug := w.user("Ug", 5, 9, 0)

		if _, err := w.Move(ug, 2, 0, 0); !errors.Is(err, ErrBadMove) {
			t.Errorf("a move of two steps: %v", err)
		}
		if _, err := w.Move(ug, 0, 0, -2); !errors.Is(err, ErrBadMove) {
			t.Errorf("a move of two floors: %v", err)
		}

		// In and out of the hut.
		if got := s(w.Move(ug, 0, 0, -1)); got != "You cannot move there." {
			t.Errorf("down from the ground: %q", got)
		}
		if got := s(w.Move(ug, 0, 0, 1)); got != "You head inside." {
			t.Errorf("in: %q", got)
		}
		ug = w.reload(ug.ID)
		if ug.Z != 1 || ug.APTenths != 990 {
			t.Errorf("inside: z %d, ap %d", ug.Z, ug.APTenths)
		}
		if got := s(w.Move(ug, 0, -1, 0)); got != "You must leave the building before you can move North." {
			t.Errorf("north from inside: %q", got)
		}
		if got := s(w.Move(ug, 0, 0, 1)); got != "You cannot move there." {
			t.Errorf("up from a hut: %q", got)
		}
		if got := s(w.Move(ug, 0, 0, -1)); got != "You head outside." {
			t.Errorf("out: %q", got)
		}
		ug = w.reload(ug.ID)

		// Across the map.
		if got := s(w.Move(ug, 1, 0, 0)); got != "You cannot move there." {
			t.Errorf("into the lake: %q", got)
		}
		if got := s(w.Move(ug, -1, 0, 0)); got != "You head West." {
			t.Errorf("west: %q", got)
		}
		ug = w.reload(ug.ID)
		if ug.X != 4 || ug.Y != 9 || ug.APTenths != 975 {
			t.Errorf("on the track: (%d, %d), ap %d", ug.X, ug.Y, ug.APTenths)
		}
		if got := s(w.Move(ug, 0, -1, 0)); got != "You head North." {
			t.Errorf("north: %q", got)
		}
		ug = w.reload(ug.ID)
		if ug.X != 4 || ug.Y != 8 || ug.APTenths != 955 {
			t.Errorf("in the forest: (%d, %d), ap %d", ug.X, ug.Y, ug.APTenths)
		}
		if got := s(w.Move(ug, 1, 1, 0)); got != "You head Southeast." {
			t.Errorf("southeast: %q", got)
		}
		ug = w.reload(ug.ID)

		// A player who was inside a building that has gone walks off.
		w.must(w.Tx.SetPosition(ug.ID, 5, 8, 1))
		ug = w.reload(ug.ID)
		if got := s(w.Move(ug, 0, 1, 0)); got != "You head South." {
			t.Errorf("out of a building that is gone: %q", got)
		}
		ug = w.reload(ug.ID)
		if ug.Z != 0 {
			t.Errorf("z = %d after walking off", ug.Z)
		}

		// Too much to carry.
		w.carry(ug, "boulder", 60)
		before := ug.APTenths
		if got := s(w.Move(ug, 0, -1, 0)); got != "You are over-encumbered and cannot move." {
			t.Errorf("over-encumbered: %q", got)
		}
		if ug = w.reload(ug.ID); ug.Y != 9 || ug.APTenths != before {
			t.Errorf("an over-encumbered player moved: y %d, ap %d", ug.Y, ug.APTenths)
		}
	})
}

func TestMoveGivesXP(t *testing.T) {
	inWorld(t, func(w *world) {
		w.tile(5, 9, "forest", "", 0)
		w.tile(5, 8, "forest", "", 0)
		ug := w.user("Ug", 5, 9, 0)
		xp := w.Data.Terrains.Key("forest").XP
		if xp <= 0 || xp >= 1 {
			t.Fatalf("forest xp = %v; the test wants a fraction", xp)
		}
		const steps = 40
		for i := range steps {
			_, err := w.Move(ug, 0, 1-2*(i%2), 0)
			w.must(err)
			ug = w.reload(ug.ID)
		}
		if ug.WanderXP == 0 || ug.WanderXP == steps {
			t.Errorf("wander xp = %d after %d steps at %v each", ug.WanderXP, steps, xp)
		}
	})
}

func TestSearch(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		w.tile(5, 9, "forest", "hut", 30)
		ug := w.user("Ug", 5, 9, 0)

		// Inside a building.
		w.must(w.Tx.SetPosition(ug.ID, 5, 9, 1))
		ug = w.reload(ug.ID)
		if got := s(w.Search(ug)); got != "You look around the building, but find nothing of use." {
			t.Errorf("inside: %q", got)
		}
		w.must(w.Tx.SetPosition(ug.ID, 5, 9, 0))
		ug = w.reload(ug.ID)
		if ug.APTenths != 990 {
			t.Errorf("ap = %d after one search", ug.APTenths)
		}

		// Many searches of a forest: each find is one item and one xp, and
		// now and then the tile is worn down.
		finds, nothing := 0, 0
		for range 60 {
			got := s(w.Search(ug))
			switch {
			case strings.HasPrefix(got, "Searching the area, you find nothing of use."):
				nothing++
			case strings.HasPrefix(got, "Searching the area, you find "):
				finds++
			default:
				t.Fatalf("search: %q", got)
			}
			if strings.Contains(got, "resources") {
				t.Fatalf("a player without foraging was told %q", got)
			}
		}
		ug = w.reload(ug.ID)
		inv, err := w.Tx.Inventory(ug.ID)
		w.must(err)
		carried := 0
		for _, held := range inv {
			carried += held.Amount
		}
		if finds == 0 || nothing == 0 || carried != finds || ug.WanderXP != finds {
			t.Errorf("%d finds, %d nothing, %d carried, %d xp", finds, nothing, carried, ug.WanderXP)
		}
		if ug.APTenths != 1000-610 {
			t.Errorf("ap = %d after 61 searches", ug.APTenths)
		}
		tile, err := w.Tx.Tile(5, 9)
		w.must(err)
		if tile.HP < 0 || tile.HP > 3 {
			t.Errorf("tile hp = %d", tile.HP)
		}
	})
}

func TestSearchPickedClean(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		tile := w.tile(5, 9, "forest", "", 0)
		tile.HP = 0
		w.must(w.Tx.SetTile(tile))
		ug := w.user("Ug", 5, 9, 0)
		want := "Searching the area, you find nothing of use. This area appears to have been picked clean."
		if got := s(w.Search(ug)); got != want {
			t.Errorf("a bare tile: %q", got)
		}

		// A hundred of something on the ground are sure to be found, ten
		// at a time.
		w.pile(5, 9, "stick", 100)
		want = "Searching the area, you find ten sticks which someone has abandoned. This area appears to have been picked clean."
		if got := s(w.Search(ug)); got != want {
			t.Errorf("abandoned items: %q", got)
		}
		if w.has(ug, "stick") != 10 || w.onGround(5, 9, "stick") != 90 {
			t.Errorf("%d carried, %d left", w.has(ug, "stick"), w.onGround(5, 9, "stick"))
		}

		// A stockpile is not searched.
		tile.BuildingID, tile.BuildingHP = w.Data.Buildings.Key("stockpile").ID, 10
		w.must(w.Tx.SetTile(tile))
		if got := s(w.Search(ug)); !strings.HasPrefix(got, "Searching the area, you find nothing of use.") {
			t.Errorf("on a stockpile: %q", got)
		}

		// Terrain with nothing to find.
		w.tile(5, 9, "deep_lake", "", 0)
		if got := s(w.Search(ug)); got != "There appears to be nothing to find here." {
			t.Errorf("in a lake: %q", got)
		}
	})
}

func TestResourceMsg(t *testing.T) {
	for _, tc := range []struct {
		total   float64
		forager bool
		want    string
	}{
		{0, false, "This area appears to have been picked clean."},
		{0, true, "This area appears to have been picked clean."},
		{40, false, ""},
		{5, true, "This area appears to have very limited resources."},
		{10.5, true, "This area appears to have very limited resources."},
		{11, true, "This area appears to have limited resources."},
		{21, true, "This area appears to have average resources."},
		{30.9, true, "This area appears to have average resources."},
		{31, true, "This area appears to have abundant resources."},
	} {
		if got := resourceMsg(tc.total, tc.forager); got != tc.want {
			t.Errorf("resourceMsg(%v, %v) = %q, want %q", tc.total, tc.forager, got, tc.want)
		}
	}
}

func TestSearchWildernessMessage(t *testing.T) {
	inWorld(t, func(w *world) {
		// No tile row: wilderness, where a search finds only words.
		ug := w.user("Ug", 50, 50, 0)
		got, err := w.Search(ug)
		w.must(err)
		if !strings.HasPrefix(got, "You ") {
			t.Errorf("in the wilderness: %q", got)
		}
		if inv, _ := w.Tx.Inventory(ug.ID); len(inv) != 0 {
			t.Errorf("found %v in the wilderness", inv)
		}
	})
}

func TestDrop(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		w.tile(5, 9, "grassland", "", 0)
		ug := w.user("Ug", 5, 9, 0)
		stick := w.Data.Items.Key("stick")
		w.carry(ug, "stick", 3)

		if got := s(w.Drop(ug, stick, 2)); got != "You drop two sticks." {
			t.Errorf("drop 2: %q", got)
		}
		if got := s(w.Drop(ug, stick, 5)); got != "You drop a stick." {
			t.Errorf("drop 5 of 1: %q", got)
		}
		// A negative amount once made items out of nothing.
		if got := s(w.Drop(ug, stick, -5)); got != "You drop ." {
			t.Errorf("drop -5: %q", got)
		}
		if got := s(w.Drop(ug, nil, 1)); got != "" {
			t.Errorf("drop nothing: %q", got)
		}
		if w.has(ug, "stick") != 0 || w.onGround(5, 9, "stick") != 3 {
			t.Errorf("%d carried, %d on the ground", w.has(ug, "stick"), w.onGround(5, 9, "stick"))
		}
		if ug = w.reload(ug.ID); ug.APTenths != 1000 {
			t.Errorf("dropping cost ap: %d", ug.APTenths)
		}
	})
}

func TestTake(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		w.tile(5, 9, "grassland", "", 0)
		ug := w.user("Ug", 5, 9, 0)
		stick := w.Data.Items.Key("stick")
		w.pile(5, 9, "stick", 4)

		if got := s(w.Take(ug, 1, stick)); got != "There is nothing you can take here." {
			t.Errorf("no stockpile: %q", got)
		}
		w.tile(5, 9, "grassland", "stockpile", 10)
		if got := s(w.Take(ug, 3, stick)); got != "You take three sticks from the stockpile." {
			t.Errorf("take 3: %q", got)
		}
		if got := s(w.Take(ug, -3, stick)); got != "There aren't any sticks on the stockpile." {
			t.Errorf("take -3: %q", got)
		}
		if got := s(w.Take(ug, 3, stick)); got != "You take a stick from the stockpile." {
			t.Errorf("take 3 of 1: %q", got)
		}
		if got := s(w.Take(ug, 3, stick)); got != "There aren't any sticks on the stockpile." {
			t.Errorf("take from nothing: %q", got)
		}
		if w.has(ug, "stick") != 4 || w.onGround(5, 9, "stick") != 0 {
			t.Errorf("%d carried, %d on the stockpile", w.has(ug, "stick"), w.onGround(5, 9, "stick"))
		}
		if ug = w.reload(ug.ID); ug.APTenths != 980 {
			t.Errorf("ap = %d after two takes", ug.APTenths)
		}
		if got := w.messages(ug); !strings.Contains(got, "persistent: $ACTOR took three sticks from the stockpile") {
			t.Errorf("messages:\n%s", got)
		}

		// A settlement's stockpile serves its citizens only.
		w.pile(5, 9, "stick", 4)
		id, err := w.Tx.CreateSettlement("Ugville <b>", 5, 9, now)
		w.must(err)
		if got := s(w.Take(ug, 1, stick)); got != "You are not a citizen of Ugville &lt;b&gt;, and cannot take items from their stockpile." {
			t.Errorf("a stranger: %q", got)
		}
		og := w.user("Og", 5, 9, id)
		if got := s(w.Take(og, 1, stick)); got != "You take a stick from the stockpile." {
			t.Errorf("a citizen: %q", got)
		}
	})
}

func TestGive(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		w.tile(5, 9, "grassland", "hut", 30)
		w.tile(5, 8, "grassland", "stockpile", 10)
		ug := w.user("Ug", 5, 9, 0)
		og := w.user("O<g", 5, 9, 0)
		stick := w.Data.Items.Key("stick")
		w.carry(ug, "stick", 5)
		toOg := Target{Kind: TargetUser, ID: og.ID}

		if got := s(w.Give(ug, toOg, 2, stick)); got != "You give two sticks to O&lt;g." {
			t.Errorf("give 2: %q", got)
		}
		// A negative amount once picked the receiver's pocket.
		if got := s(w.Give(ug, toOg, -2, stick)); got != "You give  to O&lt;g." {
			t.Errorf("give -2: %q", got)
		}
		if w.has(ug, "stick") != 3 || w.has(og, "stick") != 2 {
			t.Errorf("ug has %d, og has %d", w.has(ug, "stick"), w.has(og, "stick"))
		}
		if ug = w.reload(ug.ID); ug.APTenths != 980 {
			t.Errorf("ap = %d after two gifts", ug.APTenths)
		}
		if got := w.messages(og); !strings.Contains(got, "action: $ACTOR gave two sticks to $TARGET") {
			t.Errorf("messages:\n%s", got)
		}

		// Nobody, somebody who is not there, and things that are not
		// players.
		for _, target := range []Target{{}, {Kind: TargetUser}, {Kind: TargetUser, ID: 99}, {Kind: TargetAnimal, ID: og.ID}} {
			if got := s(w.Give(ug, target, 1, stick)); got != "" {
				t.Errorf("give to %+v: %q", target, got)
			}
		}
		if got := s(w.Give(ug, toOg, 1, nil)); got != "" {
			t.Errorf("give no item: %q", got)
		}
		w.must(w.Tx.SetPosition(og.ID, 5, 9, 1))
		if got := s(w.Give(ug, toOg, 1, stick)); got != "O&lt;g is not in the vicinity." {
			t.Errorf("give to someone indoors: %q", got)
		}

		// Buildings.
		here := Target{Kind: TargetBuilding, X: 5, Y: 9}
		if got := s(w.Give(ug, here, 1, stick)); got != "You cannot leave items in the hut." {
			t.Errorf("give to a hut: %q", got)
		}
		there := Target{Kind: TargetBuilding, X: 5, Y: 8}
		if got := s(w.Give(ug, there, 1, stick)); got != "the stockpile is not in the vicinity." {
			t.Errorf("give to a far stockpile: %q", got)
		}
		if got := s(w.Give(ug, Target{Kind: TargetBuilding, X: 9, Y: 9}, 1, stick)); got != "" {
			t.Errorf("give to no building: %q", got)
		}
		w.must(w.Tx.SetPosition(ug.ID, 5, 8, 0))
		ug = w.reload(ug.ID)
		if got := s(w.Give(ug, there, 2, stick)); got != "You give two sticks to the stockpile." {
			t.Errorf("give to the stockpile: %q", got)
		}
		if w.has(ug, "stick") != 1 || w.onGround(5, 8, "stick") != 2 {
			t.Errorf("ug has %d, the stockpile %d", w.has(ug, "stick"), w.onGround(5, 8, "stick"))
		}
		if got := w.messages(ug); !strings.Contains(got, "persistent: $ACTOR dropped two sticks on the stockpile") {
			t.Errorf("messages:\n%s", got)
		}
	})
}

func TestAct(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		w.tile(5, 9, "grassland", "", 0)
		w.tile(5, 8, "grassland", "", 0)
		ug := w.user("Ug", 5, 9, 0)
		w.Viewer = ug
		w.carry(ug, "stick", 3)
		stick := w.Data.Items.Key("stick").ID
		w.Now = now.Add(90 * time.Minute)

		for _, action := range []string{"refresh", "no such action", ""} {
			if got := s(w.Act(ug, action, Input{})); got != "" {
				t.Errorf("%q: %q", action, got)
			}
		}
		if ug = w.reload(ug.ID); !ug.LastAction.Equal(now) {
			t.Errorf("doing nothing moved the last action to %v", ug.LastAction)
		}
		if got := s(w.Act(ug, "drop", Input{Item: stick, Number: 2})); got != "You drop two sticks." {
			t.Errorf("drop: %q", got)
		}
		if ug = w.reload(ug.ID); !ug.LastAction.Equal(w.Now) {
			t.Errorf("last action = %v, want %v", ug.LastAction, w.Now)
		}
		if got := s(w.Act(ug, "move", Input{Y: -1})); got != "You head North." {
			t.Errorf("move: %q", got)
		}
		ug = w.reload(ug.ID)

		// With no AP left there is nothing a player can do.
		_, err := w.Tx.ChangeAP(ug.ID, -ug.APTenths)
		w.must(err)
		ug = w.reload(ug.ID)
		if got := s(w.Act(ug, "move", Input{Y: 1})); got != "" {
			t.Errorf("move with no ap: %q", got)
		}
		if ug = w.reload(ug.ID); ug.Y != 8 {
			t.Errorf("a player with no ap moved to y %d", ug.Y)
		}
	})
}

func TestActions(t *testing.T) {
	got := Actions()
	if len(got) != len(actions) || !slices.IsSorted(got) {
		t.Errorf("Actions() = %q", got)
	}
	for _, name := range got {
		if actions[name] == nil {
			t.Errorf("Actions() has %q, which Act does not", name)
		}
	}
}
