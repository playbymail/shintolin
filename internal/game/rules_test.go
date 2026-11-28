// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"slices"
	"strings"
	"testing"

	"github.com/playbymail/shintolin/internal/store"
)

func TestCanActAndUserActions(t *testing.T) {
	inWorld(t, func(w *world) {
		ug := w.user("Ug", 0, 0, 0)
		actions := func(u *store.User, tile store.Tile) string {
			return strings.Join(w.UserActions(u, tile), " ")
		}

		wild, err := w.Tx.Tile(0, 0)
		w.must(err)
		if got, want := actions(ug, wild), "attack build craft search give use drop speak"; got != want {
			t.Errorf("in the wilderness: %q, want %q", got, want)
		}
		forest := w.tile(0, 0, "forest", "stockpile", 10)
		if got, want := actions(ug, forest), "attack build craft write take give chop_tree search give use drop speak"; got != want {
			t.Errorf("by a stockpile in a forest: %q, want %q", got, want)
		}

		// Dazed: no fighting or making.
		_, err = w.Tx.ChangeUserStat(ug.ID, store.UserHP, -50, 0)
		w.must(err)
		if got, want := actions(w.reload(ug.ID), forest), "offer search give use drop speak"; got != want {
			t.Errorf("dazed: %q, want %q", got, want)
		}

		// Out of AP, or out of hits: nothing.
		w.IPHits = MaxIPHits + 1
		if w.CanAct(ug) || actions(ug, forest) != "no_ap" {
			t.Error("a player over the IP limit can act")
		}
		w.IPHits = MaxIPHits
		if !w.CanAct(ug) {
			t.Error("a player on the last hit cannot act")
		}
		_, err = w.Tx.ChangeAP(ug.ID, -1000)
		w.must(err)
		if tired := w.reload(ug.ID); w.CanAct(tired) || actions(tired, forest) != "no_ap" {
			t.Error("a player with no AP can act")
		}
	})
}

func TestAPCost(t *testing.T) {
	inWorld(t, func(w *world) {
		ug := w.user("Ug", 0, 0, 0)
		terrain := w.Data.Terrains.Key
		cost := func(dest, start string, userID int) (float64, bool) {
			t.Helper()
			var from = terrain(start)
			if start == "" {
				from = nil
			}
			ap, ok, err := w.APCost(terrain(dest), from, userID)
			w.must(err)
			return ap, ok
		}
		check := func(name string, ap float64, ok bool, wantAP float64, wantOK bool) {
			t.Helper()
			if ok != wantOK || (ok && ap != wantAP) {
				t.Errorf("%s: %v, %v; want %v, %v", name, ap, ok, wantAP, wantOK)
			}
		}

		ap, ok := cost("grassland", "grassland", ug.ID)
		check("flat", ap, ok, 1, true)
		ap, ok = cost("dirt_track", "grassland", ug.ID)
		check("a track", ap, ok, 0.5, true)
		ap, ok = cost("forest", "grassland", ug.ID)
		check("forest", ap, ok, 2, true)
		ap, ok = cost("deep_lake", "grassland", ug.ID)
		check("deep water, no swimming", ap, ok, 0, false)
		ap, ok = cost("deep_lake", "", 0)
		check("deep water, nobody", ap, ok, 0, false)
		ap, ok = cost("low_hilltop", "grassland", ug.ID)
		check("uphill", ap, ok, terrain("low_hilltop").AP.Default+2, true)
		ap, ok = cost("low_hilltop", "", ug.ID)
		check("uphill, height ignored", ap, ok, terrain("low_hilltop").AP.Default, true)
		ap, ok = cost("grassland", "low_hilltop", ug.ID)
		check("downhill", ap, ok, 1, true)
		_, ok = cost("mid_hilltop", "grassland", ug.ID)
		check("two levels up", 0, ok, 0, false)
		// The Ruby refuses two levels down as well as two up.
		_, ok = cost("grassland", "mid_hilltop", ug.ID)
		check("two levels down", 0, ok, 0, false)

		w.skill(ug, "forest_walk")
		w.skill(ug, "swimming")
		w.skill(ug, "mountaineering")
		ap, ok = cost("forest", "grassland", ug.ID)
		check("forest, with forest walk", ap, ok, 1, true)
		ap, ok = cost("forest", "grassland", 0)
		check("forest, nobody", ap, ok, 2, true)
		ap, ok = cost("deep_lake", "grassland", ug.ID)
		check("deep water, swimming", ap, ok, 4, true)
		ap, ok = cost("low_hilltop", "grassland", ug.ID)
		check("uphill, mountaineering", ap, ok, terrain("low_hilltop").AP.Default+1, true)
		ap, ok = cost("low_cliff_face", "cliff_bottom", ug.ID)
		check("a cliff", ap, ok, 6, true)
	})
}

func TestAPRecovery(t *testing.T) {
	inWorld(t, func(w *world) {
		ug := w.user("Ug", 0, 0, 0)
		recovery := func() float64 {
			t.Helper()
			ap, err := w.APRecovery(w.reload(ug.ID))
			w.must(err)
			return ap
		}
		if got := recovery(); got != 3 {
			t.Errorf("in the open = %v, want 3", got)
		}
		// The bonus is for the tile: it counts outside the hut too.
		w.tile(0, 0, "hot_spring", "hut", 30)
		if got := recovery(); got != 4 {
			t.Errorf("by a hut in a hot spring = %v, want 4", got)
		}
		_, err := w.Tx.ChangeUserStat(ug.ID, store.UserHP, -50, 0)
		w.must(err)
		if got := recovery(); got != 1 {
			t.Errorf("dazed = %v, want 1", got)
		}

		_, err = w.Tx.ChangeAP(ug.ID, -1065) // to -6.5 AP
		w.must(err)
		if got, want := str(t)(w.MsgNoAP(w.reload(ug.ID))), "You must wait for your AP to recover (about 6 hours, 61 minutes) before you can act."; got != want {
			t.Errorf("MsgNoAP = %q", got)
		}
	})
}

func TestItemStat(t *testing.T) {
	inWorld(t, func(w *world) {
		ug := w.user("Ug", 0, 0, 0)
		item := w.Data.Items.Key
		stat := func(key, stat string) int {
			t.Helper()
			n, err := w.ItemStat(item(key), stat, ug)
			w.must(err)
			return n
		}
		for _, tc := range []struct {
			key, stat string
			want      int
		}{
			{"stone_axe", StatAccuracy, 20},
			{"stone_axe", StatEffect, 2},
			{"stick", StatAccuracy, 25},
			{"thyme", StatEffect, 5},
			{"thyme", StatAccuracy, 100}, // no accuracy: it cannot miss
			{"log", StatEffect, 0},
		} {
			if got := stat(tc.key, tc.stat); got != tc.want {
				t.Errorf("%s %s = %d, want %d", tc.key, tc.stat, got, tc.want)
			}
		}

		// The best value among the skills held, not the last bought.
		w.skill(ug, "axe4")
		w.skill(ug, "axe1")
		w.skill(ug, "herb_lore")
		if got := stat("stone_axe", StatAccuracy); got != 40 {
			t.Errorf("accuracy with axe4 = %d, want 40", got)
		}
		if got := stat("stone_axe", StatEffect); got != 3 {
			t.Errorf("effect with axe1 = %d, want 3", got)
		}
		if got, want := str(t)(w.DescribeWeapon(item("stone_axe"), ug)), "Stone axe (40%, 3 dmg)"; got != want {
			t.Errorf("DescribeWeapon = %q, want %q", got, want)
		}

		// A hospital helps only those with the skill to use it: 7 x 1.5,
		// rounded down.
		w.tile(0, 0, "grassland", "hospital", 50)
		if got := stat("thyme", StatEffect); got != 7 {
			t.Errorf("thyme in a hospital without medicine = %d, want 7", got)
		}
		w.skill(ug, "medicine")
		if got := stat("thyme", StatEffect); got != 10 {
			t.Errorf("thyme in a hospital = %d, want 10", got)
		}
		if got := stat("stone_axe", StatEffect); got != 3 {
			t.Errorf("an axe in a hospital = %d, want 3", got)
		}
		if item("stone_axe").Accuracy.Skills["axe2"] != 30 || len(item("stone_axe").Accuracy.Skills) != 2 {
			t.Error("working out a stat changed the static data")
		}
	})
}

func TestBuildAndCraftLists(t *testing.T) {
	inWorld(t, func(w *world) {
		ug := w.user("Ug", 0, 0, 0)
		builds := func() string {
			t.Helper()
			list, err := w.BuildList(ug.ID, store.Tile{})
			w.must(err)
			var keys []string
			for _, b := range list {
				keys = append(keys, b.Building.Key)
			}
			return strings.Join(keys, " ")
		}
		crafts := func() []string {
			t.Helper()
			list, err := w.CraftList(ug.ID)
			w.must(err)
			var keys []string
			for _, i := range list {
				keys = append(keys, i.Key)
			}
			return keys
		}

		before := builds()
		if strings.Contains(" "+before+" ", " hut ") || !strings.Contains(before, "stockpile") {
			t.Errorf("unskilled build list = %q", before)
		}
		if got := crafts(); slices.Contains(got, "stone_axe") || !slices.Contains(got, "hand_axe") {
			t.Errorf("unskilled craft list = %v", got)
		}
		w.skill(ug, "construction")
		w.skill(ug, "hafting")
		if got := builds(); !strings.HasPrefix(got, "hut ") {
			t.Errorf("build list with construction = %q", got)
		}
		if got := crafts(); !slices.Contains(got, "stone_axe") {
			t.Errorf("craft list with hafting = %v", got)
		}

		if got, _ := w.Level(ug.ID, ""); got != 2 {
			t.Errorf("level = %d, want 2", got)
		}
		if got, _ := w.Level(ug.ID, w.Data.Skills.Key("hafting").Type); got != 1 && got != 2 {
			t.Errorf("level in one type = %d", got)
		}

		if ap, _ := w.ChopTreeAP(ug.ID); ap != 8 {
			t.Errorf("chop tree = %d, want 8", ap)
		}
		w.skill(ug, "lumberjack")
		if ap, _ := w.ChopTreeAP(ug.ID); ap != 4 {
			t.Errorf("chop tree as a lumberjack = %d, want 4", ap)
		}
		if ap, _ := w.HarvestAP(ug.ID); ap != 16 {
			t.Errorf("harvest = %d, want 16", ap)
		}
		_, err := w.Tx.ChangeInventory(ug.ID, w.Data.Items.Key("stone_sickle").ID, 1)
		w.must(err)
		if ap, _ := w.HarvestAP(ug.ID); ap != 8 {
			t.Errorf("harvest with a sickle = %d, want 8", ap)
		}
	})
}

func TestTileDir(t *testing.T) {
	inWorld(t, func(w *world) {
		ug := w.user("Ug", 3, 3, 0)
		dir := func(x, y int) string {
			t.Helper()
			return str(t)(w.TileDir(ug, x, y))
		}
		if got := dir(2, 2); got != "NW" {
			t.Errorf("the tile to the north-west = %q", got)
		}
		if got := dir(5, 3); got != "" {
			t.Errorf("a tile two steps away = %q", got)
		}
		if got := dir(3, 3); got != "" {
			t.Errorf("the player's own tile, with nothing to enter = %q", got)
		}
		w.tile(3, 3, "grassland", "stockpile", 10)
		if got := dir(3, 3); got != "" {
			t.Errorf("a stockpile can be entered: %q", got)
		}
		w.tile(3, 3, "grassland", "hut", 30)
		if got := dir(3, 3); got != "Enter" {
			t.Errorf("a hut = %q, want Enter", got)
		}
		for z, want := range map[int]bool{-1: false, 0: true, 1: true, 2: false} {
			if ok, _ := w.ValidLocation(3, 3, z); ok != want {
				t.Errorf("ValidLocation(z=%d) = %v", z, ok)
			}
		}

		w.must(w.Tx.SetPosition(ug.ID, 3, 3, 1))
		ug = w.reload(ug.ID)
		if got := dir(3, 3); got != "Exit" {
			t.Errorf("from inside = %q, want Exit", got)
		}
		if got := dir(2, 2); got != "" {
			t.Errorf("a neighbouring tile from inside = %q", got)
		}
	})
}
