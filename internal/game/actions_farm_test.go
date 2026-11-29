// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"strings"
	"testing"
	"time"

	"github.com/playbymail/shintolin/internal/data"
	"github.com/playbymail/shintolin/internal/store"
)

// season moves the clock forward to the next day of a season.
func (w *world) season(s data.Season) {
	w.t.Helper()
	for w.Season() != s {
		w.Now = w.Now.Add(3 * 24 * time.Hour)
	}
}

// news returns the messages a player would see at the turn's own time.
func (w *world) news(u *store.User) string {
	w.t.Helper()
	ms, err := w.Tx.MessagesFor(u.X, u.Y, u.Z, u.ID, w.Now)
	w.must(err)
	var b strings.Builder
	for _, m := range ms {
		b.WriteString(m.Type + ": " + m.Text + "\n")
	}
	return b.String()
}

// field puts a field on a tile: its terrain, how fertile it is and the
// size of its crop.
func (w *world) field(x, y int, terrain string, hp, crop int) {
	w.t.Helper()
	tile := w.tile(x, y, terrain, "", 0)
	tile.HP, tile.BuildingHP = hp, crop
	w.must(w.Tx.UpdateTile(tile))
}

func TestDig(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		w.tile(5, 9, "grassland", "", 0)
		ug := w.user("Ug", 5, 9, 0)
		if got, want := s(w.Dig(ug)), "You cannot dig here."; got != want {
			t.Errorf("on grass: %q, want %q", got, want)
		}
		w.tile(5, 9, "flood_plain", "", 0)
		if got, want := s(w.Dig(ug)), "You need a digging stick to dig here."; got != want {
			t.Errorf("no stick: %q, want %q", got, want)
		}

		// Only a find costs AP and pays XP; the stick may break either way.
		const broken = "Your cherished digging stick breaks! You throw away the useless pieces in disgust."
		finds, holes, breaks := 0, 0, 0
		for range 300 {
			ug = w.rest(ug)
			if w.has(ug, "digging_stick") == 0 {
				w.carry(ug, "digging_stick", 1)
			}
			xp, clay := ug.WanderXP, w.has(ug, "clay")
			got := s(w.Dig(ug))
			ug = w.reload(ug.ID)
			rest, found := "", false
			switch {
			case strings.HasPrefix(got, "You dig a hole, but find nothing of use. "):
				rest = strings.TrimPrefix(got, "You dig a hole, but find nothing of use. ")
				holes++
			case strings.HasPrefix(got, "Digging a hole, you find "):
				_, rest, _ = strings.Cut(got, ". ")
				found = true
				finds++
			default:
				t.Fatalf("dig: %q", got)
			}
			wantAP, wantXP := 1000, xp
			if found {
				wantAP, wantXP = 980, xp+1
			}
			if ug.APTenths != wantAP || ug.WanderXP != wantXP {
				t.Fatalf("after %q: ap %d, xp %d, want %d and %d", got, ug.APTenths, ug.WanderXP, wantAP, wantXP)
			}
			if strings.HasPrefix(got, "Digging a hole, you find "+w.item("clay").Desc+".") != (w.has(ug, "clay") == clay+1) {
				t.Fatalf("after %q: clay went from %d to %d", got, clay, w.has(ug, "clay"))
			}
			switch rest {
			case "":
				if w.has(ug, "digging_stick") != 1 {
					t.Fatalf("after %q the stick is gone", got)
				}
			case broken:
				breaks++
				if w.has(ug, "digging_stick") != 0 {
					t.Fatalf("after %q the stick is still carried", got)
				}
			default:
				t.Fatalf("dig: %q", got)
			}
		}
		// About half the holes hold something, and one stick in five breaks.
		if finds < 100 || holes < 100 || breaks < 30 || breaks > 100 {
			t.Errorf("300 holes: %d finds, %d empty, %d sticks broken", finds, holes, breaks)
		}
		if w.has(ug, "clay") < 80 || w.has(ug, "stone") == 0 {
			t.Errorf("found %d clay and %d stones", w.has(ug, "clay"), w.has(ug, "stone"))
		}
	})
}

func TestFill(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		w.tile(5, 9, "grassland", "", 0)
		ug := w.user("Ug", 5, 9, 0)
		w.carry(ug, "pot", 1)
		if got, want := s(w.Fill(ug)), "You cannot fill a pot here."; got != want {
			t.Errorf("on grass: %q, want %q", got, want)
		}
		w.tile(5, 9, "stream", "", 0)
		if got, want := s(w.Fill(ug)), "You fill a pot with water."; got != want {
			t.Errorf("fill: %q, want %q", got, want)
		}
		ug = w.reload(ug.ID)
		if ug.APTenths != 990 || w.has(ug, "pot") != 0 || w.has(ug, "water_pot") != 1 {
			t.Errorf("after filling: ap %d, pots %d, full pots %d", ug.APTenths, w.has(ug, "pot"), w.has(ug, "water_pot"))
		}
		if got, want := s(w.Fill(ug)), "You don't have any container to fill with water."; got != want {
			t.Errorf("no pot: %q, want %q", got, want)
		}
		if ug = w.reload(ug.ID); ug.APTenths != 990 {
			t.Errorf("ap after filling nothing: %d", ug.APTenths)
		}
	})
}

func TestSow(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		w.field(5, 9, "grassland", 3, 0)
		ug := w.user("Ug", 5, 9, 0)
		wheat := w.item("wheat")

		w.season(data.Summer)
		if got, want := s(w.Sow(ug, wheat)), "Crops can only be planted in Spring."; got != want {
			t.Errorf("in Summer: %q, want %q", got, want)
		}
		w.season(data.Spring)
		if got, want := s(w.Sow(ug, wheat)), "You have not yet discovered the secrets of agriculture."; got != want {
			t.Errorf("no skill: %q, want %q", got, want)
		}
		w.skill(ug, "agriculture")
		if got, want := s(w.Sow(ug, wheat)), "You cannot plant anything here."; got != want {
			t.Errorf("on grass: %q, want %q", got, want)
		}
		w.field(5, 9, "empty_field", 3, 0)
		if got := s(w.Sow(ug, nil)); got != "" {
			t.Errorf("no item: %q", got)
		}
		if got, want := s(w.Sow(ug, w.item("stick"))), "You cannot plant sticks."; got != want {
			t.Errorf("sticks: %q, want %q", got, want)
		}
		w.carry(ug, "wheat", 9)
		if got, want := s(w.Sow(ug, wheat)), "You must have at least ten handfuls of wheat to plant a field."; got != want {
			t.Errorf("nine handfuls: %q, want %q", got, want)
		}
		if ug = w.reload(ug.ID); ug.APTenths != 1000 || w.has(ug, "wheat") != 9 || w.Terrain(w.at(5, 9)).Key != "empty_field" {
			t.Errorf("after sowing nothing: ap %d, wheat %d, terrain %s", ug.APTenths, w.has(ug, "wheat"), w.Terrain(w.at(5, 9)).Key)
		}

		w.carry(ug, "wheat", 3)
		if got, want := s(w.Sow(ug, wheat)), "You sow the field with handfuls of wheat."; got != want {
			t.Errorf("sow: %q, want %q", got, want)
		}
		ug = w.reload(ug.ID)
		tile := w.at(5, 9)
		if ug.APTenths != 850 || w.has(ug, "wheat") != 2 || w.Terrain(tile).Key != "wheat_field" || tile.BuildingHP != 0 {
			t.Errorf("after sowing: ap %d, wheat %d, tile %+v", ug.APTenths, w.has(ug, "wheat"), tile)
		}
		if ug.CraftXP+ug.HerbalXP+ug.WanderXP != 0 {
			t.Errorf("sowing paid xp: %+v", ug)
		}
		if got, want := w.news(ug), "persistent: $ACTOR sowed the field with wheat\n"; got != want {
			t.Errorf("messages: %q, want %q", got, want)
		}
		if got, want := s(w.Sow(ug, wheat)), "You cannot plant anything here."; got != want {
			t.Errorf("on a sown field: %q, want %q", got, want)
		}

		// One sowing in five wears the ground down, to nothing in the end,
		// and it is a field all the same.
		worn := 0
		for range 60 {
			ug = w.rest(ug)
			w.carry(ug, "wheat", 10)
			w.field(5, 9, "empty_field", 3, 0)
			if got := s(w.Sow(ug, wheat)); got != "You sow the field with handfuls of wheat." {
				t.Fatalf("sow: %q", got)
			}
			switch tile := w.at(5, 9); {
			case w.Terrain(tile).Key != "wheat_field":
				t.Fatalf("sown, the tile is %+v", tile)
			case tile.HP == 2:
				worn++
			case tile.HP != 3:
				t.Fatalf("sown, the tile has %d hp", tile.HP)
			}
		}
		if worn < 3 || worn > 30 {
			t.Errorf("60 sowings wore the ground %d times", worn)
		}
		for hp := 1; hp >= 0; hp-- {
			for range 30 {
				ug = w.rest(ug)
				w.carry(ug, "wheat", 10)
				w.field(5, 9, "empty_field", hp, 0)
				if got := s(w.Sow(ug, wheat)); got != "You sow the field with handfuls of wheat." {
					t.Fatalf("sow on ground with %d hp: %q", hp, got)
				}
				if tile := w.at(5, 9); w.Terrain(tile).Key != "wheat_field" || tile.HP > hp {
					t.Fatalf("sown on ground with %d hp, the tile is %+v", hp, tile)
				}
			}
		}
		if w.has(ug, "wheat") != 2 {
			t.Errorf("wheat left: %d", w.has(ug, "wheat"))
		}
	})
}

func TestWater(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		const (
			poured = "You pour a pot of water on the field. "
			grew   = poured + "You can almost hear the wheat growing."
			sodden = poured + "This area appears to be be waterlogged, damaging the crops."
		)
		w.field(5, 9, "empty_field", 3, 0)
		ug := w.user("Ug", 5, 9, 0)
		w.carry(ug, "water_pot", 1)
		if got, want := s(w.Water(ug)), "You cannot water here."; got != want {
			t.Errorf("an empty field: %q, want %q", got, want)
		}
		w.carry(ug, "water_pot", -1)
		w.field(5, 9, "wheat_field", 3, 0)
		if got, want := s(w.Water(ug)), "You dont have any water."; got != want {
			t.Errorf("no water: %q, want %q", got, want)
		}

		// Out of season the water only wears the ground down.
		w.season(data.Autumn)
		w.carry(ug, "water_pot", 1)
		if got := s(w.Water(ug)); got != poured {
			t.Errorf("in Autumn: %q, want %q", got, poured)
		}
		ug = w.reload(ug.ID)
		if tile := w.at(5, 9); tile.HP != 2 || tile.BuildingHP != 0 {
			t.Errorf("the tile after Autumn water: %+v", tile)
		}
		if ug.APTenths != 990 || ug.HerbalXP != 1 || w.has(ug, "water_pot") != 0 || w.has(ug, "pot") != 1 {
			t.Errorf("after watering: ap %d, xp %d, full pots %d, pots %d",
				ug.APTenths, ug.HerbalXP, w.has(ug, "water_pot"), w.has(ug, "pot"))
		}

		// pour waters a field of one size many times, and returns how often
		// the crop grew, stood still and shrank.
		pour := func(crop int) (up, same, down int) {
			t.Helper()
			for range 200 {
				ug = w.rest(ug)
				w.carry(ug, "water_pot", 1)
				w.field(5, 9, "wheat_field", 3, crop)
				got := s(w.Water(ug))
				tile := w.at(5, 9)
				change := tile.BuildingHP - crop
				switch {
				case change > 0 && change <= 3 && got == grew && tile.HP == 3:
					up++
				case change == 0 && got == poured && tile.HP == 2:
					same++
				case change < 0 && change >= -10 && got == sodden && tile.HP == 2:
					down++
				default:
					t.Fatalf("a crop of %d: %q, and the tile is %+v", crop, got, tile)
				}
			}
			return up, same, down
		}
		w.season(data.Spring)
		if up, same, down := pour(14); up < 120 || same < 20 || down != 0 {
			t.Errorf("a small crop: grew %d, stood %d, shrank %d", up, same, down)
		}
		w.season(data.Summer)
		if up, same, down := pour(15); up < 20 || up > 80 || same == 0 || down < 100 {
			t.Errorf("a large crop: grew %d, stood %d, shrank %d", up, same, down)
		}

		// A waterlogged crop cannot fall below nothing, nor the ground.
		for range 50 {
			ug = w.rest(ug)
			w.carry(ug, "water_pot", 1)
			tile := w.tile(5, 9, "wheat_field", "", 0)
			tile.HP, tile.BuildingHP = 0, 250
			w.must(w.Tx.UpdateTile(tile))
			s(w.Water(ug))
			s(w.Water(ug))
		}
		if tile := w.at(5, 9); tile.HP != 0 || tile.BuildingHP > MaxCrop {
			t.Errorf("the tile after much water: %+v", tile)
		}
	})
}

func TestWaterStopsAtTheLimits(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		w.season(data.Summer)
		ug := w.user("Ug", 5, 9, 0)
		for range 100 {
			ug = w.rest(ug)
			w.carry(ug, "water_pot", 1)
			w.field(5, 9, "wheat_field", 0, 254)
			s(w.Water(ug))
			if tile := w.at(5, 9); tile.BuildingHP > MaxCrop || tile.HP != 0 {
				t.Fatalf("a crop of 254, watered: %+v", tile)
			}
			w.carry(ug, "water_pot", 1)
			w.field(5, 9, "wheat_field", 0, 16)
			s(w.Water(ug))
			if tile := w.at(5, 9); tile.BuildingHP > 19 || tile.BuildingHP < 6 {
				t.Fatalf("a crop of 16, watered: %+v", tile)
			}
		}
	})
}

func TestHarvest(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		w.field(5, 9, "empty_field", 3, 0)
		ug := w.user("Ug", 5, 9, 0)

		w.season(data.Summer)
		if got, want := s(w.Harvest(ug)), "You must wait until Autumn before the crops can be harvested."; got != want {
			t.Errorf("in Summer: %q, want %q", got, want)
		}
		w.season(data.Autumn)
		if got, want := s(w.Harvest(ug)), "You have not yet discovered the secrets of agriculture."; got != want {
			t.Errorf("no skill: %q, want %q", got, want)
		}
		w.skill(ug, "agriculture")
		if got, want := s(w.Harvest(ug)), "There is nothing to harvest here."; got != want {
			t.Errorf("an empty field: %q, want %q", got, want)
		}
		w.field(5, 9, "wheat_field", 2, 23)
		if got, want := s(w.Harvest(ug)), "You need an sickle or an axe to harvest crops."; got != want {
			t.Errorf("no blade: %q, want %q", got, want)
		}
		if ug = w.reload(ug.ID); ug.APTenths != 1000 {
			t.Errorf("ap after harvests that never were: %d", ug.APTenths)
		}

		// Ten measures at a time, for 16 AP with an axe.
		w.carry(ug, "hand_axe", 1)
		if got, want := s(w.Harvest(ug)), "You harvest 10 measures of wheat from the field."; got != want {
			t.Errorf("harvest: %q, want %q", got, want)
		}
		ug = w.reload(ug.ID)
		if tile := w.at(5, 9); w.Terrain(tile).Key != "wheat_field" || tile.BuildingHP != 13 || tile.HP != 2 {
			t.Errorf("the tile after one harvest: %+v", tile)
		}
		if ug.APTenths != 840 || w.has(ug, "wheat") != 10 || ug.CraftXP+ug.HerbalXP+ug.WanderXP != 0 {
			t.Errorf("after one harvest: ap %d, wheat %d, %+v", ug.APTenths, w.has(ug, "wheat"), ug)
		}
		if got, want := w.news(ug), "persistent: $ACTOR harvested 10 measures of wheat from the field\n"; got != want {
			t.Errorf("messages: %q, want %q", got, want)
		}

		// A sickle halves the work. The last of the crop empties the field.
		w.carry(ug, "stone_sickle", 1)
		w.carry(ug, "hand_axe", -1)
		s(w.Harvest(ug))
		if got, want := s(w.Harvest(ug)), "You harvest 3 measures of wheat from the field."; got != want {
			t.Errorf("the last of it: %q, want %q", got, want)
		}
		ug = w.reload(ug.ID)
		if tile := w.at(5, 9); w.Terrain(tile).Key != "empty_field" || tile.BuildingHP != 0 || tile.HP != 2 {
			t.Errorf("the tile after the last harvest: %+v", tile)
		}
		if ug.APTenths != 680 || w.has(ug, "wheat") != 23 {
			t.Errorf("after the last harvest: ap %d, wheat %d", ug.APTenths, w.has(ug, "wheat"))
		}

		// A field where nothing grew costs its AP and is cleared.
		w.field(5, 9, "wheat_field", 0, 0)
		if got, want := s(w.Harvest(ug)), "You harvest 0 measures of wheat from the field."; got != want {
			t.Errorf("a bare field: %q, want %q", got, want)
		}
		if ug = w.reload(ug.ID); ug.APTenths != 600 || w.Terrain(w.at(5, 9)).Key != "empty_field" {
			t.Errorf("after a bare field: ap %d, terrain %s", ug.APTenths, w.Terrain(w.at(5, 9)).Key)
		}

		// A crop of exactly ten is all taken at once.
		w.field(5, 9, "wheat_field", 3, 10)
		s(w.Harvest(ug))
		if tile := w.at(5, 9); w.Terrain(tile).Key != "empty_field" || tile.BuildingHP != 0 {
			t.Errorf("the tile after a crop of ten: %+v", tile)
		}
	})
}

func TestActFarming(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		w.season(data.Spring)
		w.field(5, 9, "empty_field", 3, 0)
		ug := w.user("Ug", 5, 9, 0)
		w.skill(ug, "agriculture")
		w.carry(ug, "wheat", 10)
		w.carry(ug, "pot", 1)
		w.carry(ug, "water_pot", 1)
		w.carry(ug, "digging_stick", 1)
		in := Input{Item: w.item("wheat").ID}

		// Knocked out, a player works no land.
		ug = w.setHP(ug, 0)
		for _, action := range []string{"dig", "fill", "harvest", "sow", "water"} {
			if got := s(w.Act(ug, action, in)); got != "" {
				t.Errorf("%s while knocked out: %q", action, got)
			}
		}
		ug = w.setHP(ug, 50)
		if got, want := s(w.Act(ug, "dig", in)), "You cannot dig here."; got != want {
			t.Errorf("dig: %q, want %q", got, want)
		}
		if got, want := s(w.Act(ug, "fill", in)), "You cannot fill a pot here."; got != want {
			t.Errorf("fill: %q, want %q", got, want)
		}
		if got, want := s(w.Act(ug, "sow", in)), "You sow the field with handfuls of wheat."; got != want {
			t.Errorf("sow: %q, want %q", got, want)
		}
		if got := s(w.Act(ug, "water", in)); !strings.HasPrefix(got, "You pour a pot of water on the field. ") {
			t.Errorf("water: %q", got)
		}
		if got, want := s(w.Act(ug, "harvest", in)), "You must wait until Autumn before the crops can be harvested."; got != want {
			t.Errorf("harvest: %q, want %q", got, want)
		}
		if ug = w.reload(ug.ID); !ug.LastAction.Equal(w.Now) {
			t.Errorf("last action = %v, want %v", ug.LastAction, w.Now)
		}
	})
}
