// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/playbymail/shintolin/internal/data"
	"github.com/playbymail/shintolin/internal/store"
)

// spend takes AP from a player.
func (w *world) spend(u *store.User, tenths int) *store.User {
	w.t.Helper()
	_, err := w.Tx.ChangeAP(u.ID, -tenths)
	w.must(err)
	return w.reload(u.ID)
}

// idle sets how long ago a player last acted.
func (w *world) idle(u *store.User, d time.Duration) *store.User {
	w.t.Helper()
	w.must(w.Tx.SetLastAction(u.ID, w.Now.Add(-d)))
	return w.reload(u.ID)
}

// animalsOnMap returns every animal.
func (w *world) animalsOnMap() []store.Animal {
	w.t.Helper()
	all, err := w.Tx.AllAnimals()
	w.must(err)
	return all
}

// tileNews returns the messages left on the ground floor of a tile in the
// last day, whoever they were for.
func (w *world) tileNews(x, y int) string {
	w.t.Helper()
	ms, err := w.Tx.MessagesFor(x, y, 0, 0, w.Now)
	w.must(err)
	var b strings.Builder
	for _, m := range ms {
		b.WriteString(m.Type + ": " + m.Text + "\n")
	}
	return b.String()
}

func TestTickGroups(t *testing.T) {
	at := func(s string) time.Time {
		tm, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return tm
	}
	for _, tc := range []struct {
		group     TickGroup
		now, want string
	}{
		{TickAP, "2026-11-28T12:00:00Z", "2026-11-28T12:00:00Z"},
		{TickAP, "2026-11-28T12:59:59Z", "2026-11-28T12:00:00Z"},
		{TickHunger, "2026-11-28T07:59:59Z", "2026-11-28T00:00:00Z"},
		{TickHunger, "2026-11-28T08:00:00Z", "2026-11-28T08:00:00Z"},
		{TickHunger, "2026-11-28T23:10:00Z", "2026-11-28T16:00:00Z"},
		{TickDay, "2026-11-28T23:59:59Z", "2026-11-28T00:00:00Z"},
		{TickDay, "2026-11-29T00:00:00Z", "2026-11-29T00:00:00Z"},
		// A clock in another zone is due at the same moments.
		{TickDay, "2026-11-28T20:30:00-05:00", "2026-11-29T00:00:00Z"},
		{TickAP, "1969-12-31T23:30:00Z", "1969-12-31T23:00:00Z"},
	} {
		if got := tc.group.Boundary(at(tc.now)); !got.Equal(at(tc.want)) {
			t.Errorf("%s boundary at %s = %s, want %s", tc.group, tc.now, got.Format(time.RFC3339), tc.want)
		}
	}
	if got := TickGroup("week").Period(); got != 0 {
		t.Errorf("period of an unknown group = %v", got)
	}
}

func TestTickRunsItsGroup(t *testing.T) {
	inWorld(t, func(w *world) {
		w.tile(5, 9, "grassland", "", 0)
		ug := w.spend(w.user("Ug", 5, 9, 0), 500)
		if _, err := w.Tx.IPHit("192.0.2.1", ug.ID); err != nil {
			t.Fatal(err)
		}

		w.must(w.Tick(TickAP))
		if ug = w.reload(ug.ID); ug.APTenths != 530 || ug.Hunger != 9 {
			t.Errorf("after the ap ticks: ap %d, hunger %d", ug.APTenths, ug.Hunger)
		}
		w.must(w.Tick(TickHunger))
		if ug = w.reload(ug.ID); ug.APTenths != 530 || ug.Hunger != 8 {
			t.Errorf("after the hunger tick: ap %d, hunger %d", ug.APTenths, ug.Hunger)
		}
		w.must(w.Tick(TickDay))
		if hits, err := w.Tx.IPHit("192.0.2.1", ug.ID); err != nil || hits != 1 {
			t.Errorf("hits after the day ticks = %d, %v; want a new count of 1", hits, err)
		}
		if ug = w.reload(ug.ID); ug.APTenths != 530 || ug.Hunger != 8 {
			t.Errorf("after the day ticks: ap %d, hunger %d", ug.APTenths, ug.Hunger)
		}
		if err := w.Tick("week"); !errors.Is(err, ErrUnknownTickGroup) {
			t.Errorf("Tick(week) = %v, want ErrUnknownTickGroup", err)
		}
	})
}

func TestTickRestoreAP(t *testing.T) {
	inWorld(t, func(w *world) {
		w.tile(5, 9, "grassland", "", 0)
		w.tile(6, 9, "grassland", "hut", 30)
		w.tile(7, 9, "hot_spring", "", 0)

		ug := w.spend(w.user("Ug", 5, 9, 0), 500)
		outside := w.spend(w.user("Outside", 6, 9, 0), 500) // by a hut, not in it
		bather := w.spend(w.user("Bather", 7, 9, 0), 500)
		dazed := w.setHP(w.spend(w.user("Dazed", 6, 9, 0), 500), 0)
		nearly := w.spend(w.user("Nearly", 5, 9, 0), 10)
		debtor := w.spend(w.user("Debtor", 5, 9, 0), 1500)
		lost := w.spend(w.user("Lost", 40, 40, 0), 500) // unmapped wilderness
		gone := w.spend(w.user("Gone", 5, 9, 0), 500)
		w.must(w.Tx.SetActive(gone.ID, false))

		w.must(w.TickRestoreAP())
		for _, tc := range []struct {
			u    *store.User
			want int
		}{
			{ug, 530}, {outside, 535}, {bather, 535}, {dazed, 510},
			{nearly, 1000}, {debtor, -470}, {lost, 530}, {gone, 500},
		} {
			if got := w.reload(tc.u.ID).APTenths; got != tc.want {
				t.Errorf("%s: ap %d, want %d", tc.u.Name, got, tc.want)
			}
		}
	})
}

func TestTickCampfires(t *testing.T) {
	inWorld(t, func(w *world) {
		// Half of a row of fires burn down by one.
		const fires = 200
		for x := range fires {
			w.tile(x, 0, "grassland", "campfire", 10)
		}
		w.tile(0, 5, "grassland", "hut", 30)
		w.must(w.TickCampfires())
		burned := 0
		for x := range fires {
			switch hp := w.at(x, 0).BuildingHP; hp {
			case 9:
				burned++
			case 10:
			default:
				t.Fatalf("fire %d has %d hp", x, hp)
			}
		}
		if burned < fires/3 || burned > fires*2/3 {
			t.Errorf("%d of %d fires burned", burned, fires)
		}
		if hut := w.at(0, 5); hut.BuildingHP != 30 {
			t.Errorf("the hut burned: %+v", hut)
		}
		if got := w.tileNews(0, 0) + w.tileNews(1, 0); got != "" {
			t.Errorf("news of a healthy fire: %q", got)
		}

		// A fire is seen to get low as it goes from five to four, and
		// then burns away. What was written on it is left behind.
		fire := w.tile(3, 7, "grassland", "campfire", 6)
		w.must(w.Tx.SetWriting(3, 7, 0, "Ug woz ere"))
		const low, out = "game: The campfire began to get low\n", "game: The campfire burned away to nothing\n"
		for range 1000 {
			before := w.at(3, 7)
			if before.BuildingID == 0 {
				break
			}
			w.must(w.TickCampfires())
			after := w.at(3, 7)
			if after.BuildingHP != before.BuildingHP && after.BuildingHP != before.BuildingHP-1 {
				t.Fatalf("fire went from %d to %d hp", before.BuildingHP, after.BuildingHP)
			}
			want := ""
			if after.BuildingHP <= 4 {
				want = low
			}
			if after.BuildingID == 0 {
				if before.BuildingHP != 1 {
					t.Fatalf("a fire with %d hp burned away", before.BuildingHP)
				}
				want = low + out
			}
			if got := w.tileNews(3, 7); got != want {
				t.Fatalf("at %d hp the news is %q, want %q", after.BuildingHP, got, want)
			}
		}
		gone := fire
		gone.BuildingID, gone.BuildingHP, gone.Exists = 0, 0, true
		if got := w.at(3, 7); got != gone {
			t.Errorf("after the fire: %+v, want %+v", got, gone)
		}
		if got, err := w.Tx.Writing(3, 7, 0); err != nil || got != "Ug woz ere" {
			t.Errorf("writing = %q, %v", got, err)
		}
	})
}

func TestTickMoveAnimals(t *testing.T) {
	inWorld(t, func(w *world) {
		for x := 4; x <= 6; x++ {
			for y := 8; y <= 10; y++ {
				w.tile(x, y, "grassland", "", 0)
				w.tile(x+20, y, "forest", "", 0)
			}
		}
		w.tile(50, 50, "grassland", "", 0) // an island in the wilderness

		wolf := w.animal("wolf", 5, 9, 50)
		boar := w.animal("boar", 5, 9, 20) // lives in forest; none is near
		hive := w.animal("beehive", 25, 9, 20)
		deer := w.animal("deer", 50, 50, 30)
		id, err := w.Tx.InsertAnimal(store.Animal{TypeID: 9999, X: 5, Y: 9, HP: 1})
		w.must(err)

		w.must(w.TickMoveAnimals())
		got, err := w.Tx.AnimalByID(wolf.ID)
		w.must(err)
		dx, dy := got.X-5, got.Y-9
		if (dx == 0 && dy == 0) || dx < -1 || dx > 1 || dy < -1 || dy > 1 || got.HP != 50 {
			t.Errorf("the wolf is at %d,%d with %d hp", got.X, got.Y, got.HP)
		}
		for name, tc := range map[string]struct{ id, x, y int }{
			"boar": {boar.ID, 5, 9}, "beehive": {hive.ID, 25, 9}, "deer": {deer.ID, 50, 50}, "unknown": {id, 5, 9},
		} {
			a, err := w.Tx.AnimalByID(tc.id)
			w.must(err)
			if a.X != tc.x || a.Y != tc.y {
				t.Errorf("the %s moved to %d,%d", name, a.X, a.Y)
			}
		}

		// The wolf never leaves the grass.
		for range 50 {
			w.must(w.TickMoveAnimals())
		}
		got, err = w.Tx.AnimalByID(wolf.ID)
		w.must(err)
		if got.X < 4 || got.X > 6 || got.Y < 8 || got.Y > 10 {
			t.Errorf("the wolf wandered off to %d,%d", got.X, got.Y)
		}
	})
}

func TestTickHunger(t *testing.T) {
	inWorld(t, func(w *world) {
		hunger := func(u *store.User, n int) *store.User { return w.stat(u, store.UserHunger, n-u.Hunger) }

		fed := w.user("Fed", 5, 9, 0)
		// Asleep with full AP for more than a day: not in play.
		asleep := w.idle(hunger(w.user("Asleep", 5, 9, 0), 0), 25*time.Hour)
		// As long asleep, but with AP still to recover.
		tired := w.spend(w.idle(w.user("Tired", 5, 9, 0), 25*time.Hour), 1)
		gone := w.user("Gone", 5, 9, 0)
		w.must(w.Tx.SetActive(gone.ID, false))

		eater := hunger(w.user("Eater", 5, 9, 0), 0)
		w.carry(eater, "bread", 1)
		w.carry(eater, "onion", 2)
		w.carry(eater, "stick", 1)
		starving := hunger(w.user("Starving", 6, 9, 0), 0)
		w.carry(starving, "rotten_food", 3)
		w.carry(starving, "noobcake", 3)
		weak := w.setHP(hunger(w.user("Weak", 7, 9, 0), 0), 2)
		w.stat(weak, store.UserMaxHP, -24) // 26
		dazed := w.setHP(hunger(w.user("Dazed", 8, 9, 0), 0), 0)
		w.stat(dazed, store.UserMaxHP, -30) // 20, below the floor

		w.must(w.TickHunger())
		for _, tc := range []struct {
			u                 *store.User
			hunger, hp, maxHP int
			news              string
		}{
			{fed, 8, 50, 50, ""},
			{asleep, 0, 50, 50, ""},
			{tired, 8, 50, 50, ""},
			{gone, 9, 50, 50, ""},
			// The first food in id order is eaten, and hunger stays at 0.
			{eater, 0, 50, 50, "action: Feeling hungry, $ACTOR ate a wild onion\n"},
			{starving, 0, 47, 48, "action: $ACTOR, weakened by lack of food, lost <b>3 hp</b>\n" +
				"action: $ACTOR, weakened by lack of food, lost <b>2 max hp</b>\n"},
			{weak, 0, 0, 25, "action: $ACTOR, weakened by lack of food, lost <b>2 hp</b>\n" +
				"action: $ACTOR, weakened by lack of food, lost <b>1 max hp</b>\n"},
			{dazed, 0, 0, 25, "action: $ACTOR, weakened by lack of food, lost <b>-5 max hp</b>\n"},
		} {
			u := w.reload(tc.u.ID)
			if u.Hunger != tc.hunger || u.HP != tc.hp || u.MaxHP != tc.maxHP {
				t.Errorf("%s: hunger %d, hp %d, max hp %d; want %d, %d, %d",
					u.Name, u.Hunger, u.HP, u.MaxHP, tc.hunger, tc.hp, tc.maxHP)
			}
			if got := w.news(u); got != tc.news {
				t.Errorf("%s: news %q, want %q", u.Name, got, tc.news)
			}
		}
		if w.has(eater, "onion") != 1 || w.has(eater, "bread") != 1 || w.has(eater, "stick") != 1 {
			t.Errorf("the eater has %d onions, %d bread, %d sticks",
				w.has(eater, "onion"), w.has(eater, "bread"), w.has(eater, "stick"))
		}
		if w.has(starving, "rotten_food") != 3 || w.has(starving, "noobcake") != 3 {
			t.Error("the starving ate what is not food")
		}

		// Nine ticks take a new player from full to starving.
		for range 7 {
			w.must(w.TickHunger())
		}
		if fed = w.reload(fed.ID); fed.Hunger != 1 || fed.HP != 50 {
			t.Errorf("after eight ticks: hunger %d, hp %d", fed.Hunger, fed.HP)
		}
		w.must(w.TickHunger())
		w.must(w.TickHunger())
		if fed = w.reload(fed.ID); fed.Hunger != 0 || fed.HP != 47 || fed.MaxHP != 48 {
			t.Errorf("after ten ticks: hunger %d, hp %d, max hp %d", fed.Hunger, fed.HP, fed.MaxHP)
		}
	})
}

func TestTickChangeLeader(t *testing.T) {
	inWorld(t, func(w *world) {
		leaderOf := func(s *store.Settlement) int {
			t.Helper()
			got, err := w.Tx.SettlementByID(s.ID)
			w.must(err)
			return got.LeaderID
		}
		vote := func(voter, candidate *store.User) {
			t.Helper()
			w.must(w.Tx.SetVote(voter.ID, candidate.ID))
		}
		dunmoor, farholm, empty := w.village("Dunmoor", 0, 0), w.village("Farholm", 30, 30), w.village("Empty", 60, 60)
		ug, og, ig := w.user("Ug", 0, 0, dunmoor.ID), w.user("Og", 0, 0, dunmoor.ID), w.user("Ig", 0, 0, dunmoor.ID)
		ag := w.user("Ag", 0, 0, dunmoor.ID)
		zed := w.user("Zed", 30, 30, farholm.ID)
		empty.LeaderID = ug.ID
		w.must(w.Tx.UpdateSettlement(empty))

		// Nobody has voted: no leader, and a stale one is removed.
		w.must(w.TickChangeLeader())
		if leaderOf(dunmoor) != 0 || leaderOf(farholm) != 0 || leaderOf(empty) != 0 {
			t.Errorf("leaders with no votes: %d, %d, %d", leaderOf(dunmoor), leaderOf(farholm), leaderOf(empty))
		}

		// A vote from another settlement does not count; one's own does.
		vote(zed, og)
		vote(ig, ig)
		w.must(w.TickChangeLeader())
		if got := leaderOf(dunmoor); got != ig.ID {
			t.Errorf("leader = %d, want Ig (%d)", got, ig.ID)
		}
		if got := leaderOf(farholm); got != 0 {
			t.Errorf("leader of Farholm = %d, want none", got)
		}

		// Among equals the first to have signed up leads.
		vote(ug, og)
		w.must(w.TickChangeLeader())
		if got := leaderOf(dunmoor); got != og.ID {
			t.Errorf("leader of a tie = %d, want Og (%d)", got, og.ID)
		}
		vote(ag, ig)
		w.must(w.TickChangeLeader())
		if got := leaderOf(dunmoor); got != ig.ID {
			t.Errorf("leader = %d, want Ig (%d) with two votes", got, ig.ID)
		}

		// A supporter who is knocked out or inactive does not count.
		w.setHP(ag, 0)
		w.must(w.TickChangeLeader())
		if got := leaderOf(dunmoor); got != og.ID {
			t.Errorf("leader = %d, want Og (%d) with Ag knocked out", got, og.ID)
		}
		w.setHP(ag, 10)
		w.must(w.Tx.SetActive(ug.ID, false))
		w.must(w.TickChangeLeader())
		if got := leaderOf(dunmoor); got != ig.ID {
			t.Errorf("leader = %d, want Ig (%d) with Ug inactive", got, ig.ID)
		}
		// Nor can an inactive player lead, whoever supports them.
		w.must(w.Tx.SetActive(ig.ID, false))
		w.must(w.TickChangeLeader())
		if got := leaderOf(dunmoor); got != 0 {
			t.Errorf("leader = %d, want none with Ig inactive", got)
		}
	})
}

func TestTickGrowFields(t *testing.T) {
	inWorld(t, func(w *world) {
		plant := func() {
			w.field(1, 0, "wheat_field", 3, 10)
			w.field(2, 0, "wheat_field", 0, 10)
			w.field(3, 0, "wheat_field", 2, 198)
			w.field(4, 0, "wheat_field", 1, 255)
			w.field(5, 0, "empty_field", 3, 10)
		}
		crops := func() [5]int {
			var got [5]int
			for i := range got {
				got[i] = w.at(i+1, 0).BuildingHP
			}
			return got
		}
		plant()
		for _, s := range []data.Season{data.Spring, data.Autumn, data.Winter} {
			w.season(s)
			w.must(w.TickGrowFields())
			if got, want := crops(), [5]int{10, 10, 198, 255, 10}; got != want {
				t.Errorf("crops in %s = %v, want %v", s, got, want)
			}
		}
		w.season(data.Summer)
		w.must(w.TickGrowFields())
		// A crop watered past 200 is cut back to it.
		if got, want := crops(), [5]int{19, 10, 200, 200, 10}; got != want {
			t.Errorf("crops in Summer = %v, want %v", got, want)
		}
		if got := w.at(1, 0); got.HP != 3 || got.Terrain != w.Data.Terrains.Key("wheat_field").ID {
			t.Errorf("growing changed the field: %+v", got)
		}
	})
}

func TestTickInactive(t *testing.T) {
	inWorld(t, func(w *world) {
		const day = 24 * time.Hour
		fresh := w.user("Fresh", 0, 0, 0)
		nearly := w.idle(w.user("Nearly", 0, 0, 0), 5*day-time.Second)
		idle := w.idle(w.user("Idle", 0, 0, 0), 5*day+time.Second)
		w.must(w.TickInactive())
		for u, want := range map[*store.User]bool{fresh: true, nearly: true, idle: false} {
			if got := w.reload(u.ID).Active; got != want {
				t.Errorf("%s: active = %v, want %v", u.Name, got, want)
			}
		}
	})
}

func TestTickRestoreSearch(t *testing.T) {
	inWorld(t, func(w *world) {
		const n = 400
		for x := range n {
			w.field(x, 0, "grassland", 0, 0)
			w.field(x, 1, "dirt_track", 0, 0)   // no chance of restoring
			w.field(x, 2, "wheat_field", 1, 30) // nor has a field
		}
		w.field(0, 5, "grassland", 3, 0)
		w.field(1, 5, "grassland", 9, 0) // beyond the limit, as the editor could make it

		w.must(w.TickRestoreSearch())
		restored := 0
		for x := range n {
			switch hp := w.at(x, 0).HP; hp {
			case 1:
				restored++
			case 0:
			default:
				t.Fatalf("grass %d has %d hp", x, hp)
			}
			if got := w.at(x, 1); got.HP != 0 || got.Terrain != w.Data.Terrains.Key("dirt_track").ID {
				t.Fatalf("track %d: %+v", x, got)
			}
			if got := w.at(x, 2); got.HP != 1 || got.BuildingHP != 30 {
				t.Fatalf("field %d: %+v", x, got)
			}
		}
		// Ten in a hundred.
		if restored < n/20 || restored > n/5 {
			t.Errorf("%d of %d tiles restored", restored, n)
		}

		// Full is three, and a tile is never pushed past it.
		for range 200 {
			w.must(w.TickRestoreSearch())
		}
		for x := range n {
			if hp := w.at(x, 0).HP; hp != 3 {
				t.Fatalf("grass %d has %d hp after 200 days", x, hp)
			}
		}
		if a, b := w.at(0, 5).HP, w.at(1, 5).HP; a != 3 || b != 3 {
			t.Errorf("full tiles have %d and %d hp", a, b)
		}
	})
}

func TestTickRestoreIP(t *testing.T) {
	inWorld(t, func(w *world) {
		for range 3 {
			if _, err := w.Tx.IPHit("192.0.2.1", 1); err != nil {
				t.Fatal(err)
			}
		}
		w.must(w.TickRestoreIP())
		if hits, err := w.Tx.IPHit("192.0.2.1", 1); err != nil || hits != 1 {
			t.Errorf("hits = %d, %v; want 1", hits, err)
		}
	})
}

func TestTickSpawnAnimals(t *testing.T) {
	inWorld(t, func(w *world) {
		// The Midlands have deer (forest and open), boar (forest) and wolves
		// (forest and open). 299 tiles of forest are too few for any.
		for i := range 299 {
			w.tile(i%50, i/50, "forest", "", 0)
		}
		w.tile(0, 99, "shallow_lake", "", 0)
		w.must(w.TickSpawnAnimals())
		if got := w.animalsOnMap(); len(got) != 0 {
			t.Fatalf("%d animals spawned on 299 tiles", len(got))
		}

		// With 1500 of forest and 300 of grass there are five lots of boar
		// and six of deer and wolf.
		for i := 299; i < 1500; i++ {
			w.tile(i%50, i/50, "forest", "", 0)
		}
		for i := range 300 {
			w.tile(i%50, 40+i/50, "grassland", "", 0)
		}
		// Another region has its own animals, and too little room for them.
		lake := w.Data.Regions.Key("Hermit_Lake").ID
		for x := range 100 {
			tile := w.tile(x, 80, "grassland", "", 0)
			tile.RegionID = lake
			w.must(w.Tx.UpdateTile(tile))
		}
		w.must(w.TickSpawnAnimals())

		count := map[string]int{}
		for _, a := range w.animalsOnMap() {
			species := w.Data.Animals.ID(a.TypeID)
			count[species.Key]++
			tile := w.at(a.X, a.Y)
			class := w.Terrain(tile).Class
			if !tile.Exists || tile.RegionID == lake || (class != "forest" && !(class == "open" && species.Key != "boar")) {
				t.Errorf("a %s spawned on %+v", species.Key, tile)
			}
			if a.HP != species.MaxHP || a.Z != 0 {
				t.Errorf("a %s spawned with %d hp on floor %d", species.Key, a.HP, a.Z)
			}
		}
		// Each count is its lots times its rate times a half to one and a
		// half, give or take the luck of each tile.
		for key, want := range map[string][2]int{"boar": {1, 30}, "deer": {1, 30}, "wolf": {0, 15}} {
			if n := count[key]; n < want[0] || n > want[1] {
				t.Errorf("%d %s spawned, want %d to %d", n, key, want[0], want[1])
			}
			delete(count, key)
		}
		if len(count) != 0 {
			t.Errorf("strangers spawned: %v", count)
		}
	})
}

func TestTickTerrainTransitions(t *testing.T) {
	inWorld(t, func(w *world) {
		const n = 300
		id := func(key string) int { return w.Data.Terrains.Key(key).ID }
		lay := func() {
			for x := range n {
				w.field(x, 0, "wheat_field", 2, 40)
				w.tile(x, 1, "dirt_track", "", 0)
				w.tile(x, 2, "forest", "", 0)
				w.tile(x, 3, "grassland", "", 0)
			}
		}
		// count returns how many tiles of a row are of a terrain.
		count := func(y int, key string) int {
			c := 0
			for x := range n {
				if w.at(x, y).Terrain == id(key) {
					c++
				}
			}
			return c
		}

		// Winter kills every crop and leaves the forest alone; a track
		// grows over two times in ten whatever the season.
		lay()
		w.season(data.Winter)
		w.must(w.TickTerrainTransitions())
		if got := count(0, "empty_field"); got != n {
			t.Errorf("%d of %d crops died in Winter", got, n)
		}
		if got := w.at(0, 0); got.HP != 2 || got.BuildingHP != 40 {
			t.Errorf("the dead field: %+v", got)
		}
		grass := count(1, "grassland")
		if grass < n/10 || grass > n*3/10 || grass+count(1, "dirt_track") != n {
			t.Errorf("%d of %d tracks grew over", grass, n)
		}
		if got := count(2, "forest"); got != n {
			t.Errorf("%d of %d forests stood still in Winter", got, n)
		}
		if got := count(3, "grassland"); got != n {
			t.Errorf("%d of %d grass tiles stayed grass", got, n)
		}

		// Summer thickens the forest three times in ten, one step a day,
		// and a crop stands.
		lay()
		w.season(data.Summer)
		w.must(w.TickTerrainTransitions())
		if got := count(0, "wheat_field"); got != n {
			t.Errorf("%d of %d crops stood in Summer", got, n)
		}
		thick := count(2, "thick_forest")
		if thick < n*2/10 || thick > n*4/10 || thick+count(2, "forest") != n {
			t.Errorf("%d of %d forests thickened", thick, n)
		}
	})
}

func TestTickRotFood(t *testing.T) {
	inWorld(t, func(w *world) {
		ug, og := w.user("Ug", 5, 9, 0), w.user("Og", 5, 9, 0)
		w.carry(ug, "cooked_meat", 1000)
		w.carry(ug, "stick", 500)
		w.carry(ug, "noobcake", 500) // not food to the data
		w.carry(og, "bread", 500)
		w.carry(og, "rotten_food", 7)
		w.pile(5, 9, "wheat", 800)
		w.pile(5, 9, "log", 300)
		w.pile(6, 9, "onion", 1)

		w.must(w.TickRotFood())
		// Four in a hundred.
		check := func(what string, left, rotten, was, had int) {
			t.Helper()
			gone := was - left
			if gone < was/100 || gone > was*8/100 || rotten != had+gone {
				t.Errorf("%s: %d of %d rotted, leaving %d rotten", what, gone, was, rotten)
			}
		}
		check("Ug's meat", w.has(ug, "cooked_meat"), w.has(ug, "rotten_food"), 1000, 0)
		check("Og's bread", w.has(og, "bread"), w.has(og, "rotten_food"), 500, 7)
		check("the wheat", w.onGround(5, 9, "wheat"), w.onGround(5, 9, "rotten_food"), 800, 0)
		if w.has(ug, "stick") != 500 || w.has(ug, "noobcake") != 500 || w.onGround(5, 9, "log") != 300 {
			t.Error("something that is not food rotted")
		}
		if left, rotten := w.onGround(6, 9, "onion"), w.onGround(6, 9, "rotten_food"); left+rotten != 1 {
			t.Errorf("the onion: %d left, %d rotten", left, rotten)
		}

		// Sooner or later the lone onion goes.
		for range 2000 {
			if w.onGround(6, 9, "onion") == 0 {
				break
			}
			w.must(w.TickRotFood())
		}
		if left, rotten := w.onGround(6, 9, "onion"), w.onGround(6, 9, "rotten_food"); left != 0 || rotten != 1 {
			t.Errorf("the onion in the end: %d left, %d rotten", left, rotten)
		}
	})
}

func TestTickDamageBuildings(t *testing.T) {
	inWorld(t, func(w *world) {
		home := w.village("Dunmoor", 0, 0)
		ug := w.user("Ug", 3, 0, home.ID)
		w.must(w.Tx.SetPosition(ug.ID, 3, 0, 1))
		w.tile(3, 0, "grassland", "hut", 30)
		w.must(w.Tx.SetWriting(3, 0, 1, "Home"))
		w.tile(4, 0, "grassland", "", 0)
		id, err := w.Tx.InsertAnimal(store.Animal{TypeID: 1, X: 4, Y: 0, HP: 1})
		w.must(err)
		// A building the data does not know.
		odd := w.tile(5, 0, "grassland", "", 0)
		odd.BuildingID, odd.BuildingHP, odd.Exists = 9999, 10, true
		w.must(w.Tx.UpdateTile(odd))

		storms, hp := 0, 30
		for day := 0; hp > 0; day++ {
			if day > 5000 {
				t.Fatal("the hut outlasted 5000 days")
			}
			// A day later, so each day's news is its own.
			w.Now = w.Now.Add(24*time.Hour + time.Second)
			w.must(w.TickDamageBuildings())
			hut, news := w.at(3, 0), w.tileNews(3, 0)
			dmg := hp - hut.BuildingHP
			if hut.BuildingID == 0 {
				// The storm did at least what hp the hut had left.
				storm, ok := strings.CutPrefix(news, "persistent: A hut was destroyed!\npersistent: A storm blew across The Midlands, doing ")
				n, err := strconv.Atoi(strings.TrimSuffix(storm, " damage to a hut\n"))
				if !ok || err != nil || n < hp || n > 9 {
					t.Fatalf("the hut fell from %d hp with the news %q", hp, news)
				}
				hp = 0
				break
			}
			want := ""
			if dmg != 0 {
				storms++
				want = "persistent: A storm blew across The Midlands, doing " + strconv.Itoa(dmg) + " damage to a hut\n"
			}
			if dmg < 0 || dmg > 9 || news != want {
				t.Fatalf("day %d: the hut went from %d to %d hp with the news %q", day, hp, hut.BuildingHP, news)
			}
			hp = hut.BuildingHP
		}
		if storms == 0 {
			t.Error("the hut fell to its first storm")
		}
		// Whoever was inside is outside, and the writing is gone.
		if ug = w.reload(ug.ID); ug.Z != 0 {
			t.Errorf("Ug is on floor %d of a hut that is gone", ug.Z)
		}
		if got, err := w.Tx.Writing(3, 0, 1); err != nil || got != "" {
			t.Errorf("writing = %q, %v", got, err)
		}
		// No storm touches a totem pole, an animal or what the data does
		// not know.
		if totem := w.at(0, 0); totem.BuildingID != w.Data.Buildings.Key("totem").ID || totem.BuildingHP != 30 {
			t.Errorf("the totem pole: %+v", totem)
		}
		if _, err := w.Tx.SettlementByID(home.ID); err != nil {
			t.Errorf("the settlement: %v", err)
		}
		if a, err := w.Tx.AnimalByID(id); err != nil || a.HP != 1 {
			t.Errorf("the animal: %+v, %v", a, err)
		}
		if got := w.at(5, 0); got != odd {
			t.Errorf("the unknown building: %+v", got)
		}
		if got := w.tileNews(0, 0) + w.tileNews(5, 0); got != "" {
			t.Errorf("news of a storm that did nothing: %q", got)
		}
	})
}

func TestBinomial(t *testing.T) {
	r := NewRand(1, 2)
	if got := r.Binomial(0, 1); got != 0 {
		t.Errorf("no trials: %d", got)
	}
	if got := r.Binomial(50, 0); got != 0 {
		t.Errorf("no chance: %d", got)
	}
	if got := r.Binomial(50, 1); got != 50 {
		t.Errorf("certain: %d", got)
	}
	if got := r.Binomial(10000, 0.04); got < 300 || got > 500 {
		t.Errorf("4%% of 10000 = %d", got)
	}
}
