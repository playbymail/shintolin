// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"strings"
	"testing"

	"github.com/playbymail/shintolin/internal/data"
	"github.com/playbymail/shintolin/internal/store"
)

func TestWords(t *testing.T) {
	for _, tc := range []struct{ got, want string }{
		{AAn("axe"), "an axe"},
		{AAn("hut"), "a hut"},
		{AAn("Axe"), "a Axe"}, // the Ruby looked for lower case only
		{AAn(""), "a "},
		{IsAre(1), "is"},
		{IsAre(0), "are"},
		{IsAre(2), "are"},
		{Capitalize("stone AXE"), "Stone axe"},
		{Capitalize(""), ""},
		{UpcaseFirst("stone AXE"), "Stone AXE"},
		{UpcaseFirst("9 lives"), "9 lives"},
		{DescribeList(nil), ""},
		{DescribeList([]string{"1"}), "1"},
		{DescribeList([]string{"1", "2"}), "1 and 2"},
		{DescribeList([]string{"1", "2", "3", "4"}), "1, 2, 3 and 4"},
	} {
		if tc.got != tc.want {
			t.Errorf("got %q, want %q", tc.got, tc.want)
		}
	}
}

func TestDescribeNumber(t *testing.T) {
	for n, want := range map[int]string{
		0: "no", 1: "one", 13: "thirteen", 20: "twenty", 21: "twenty-one",
		29: "twenty-nine", 30: "thirty", 35: "thirty-five", 40: "forty",
		49: "forty-nine", 50: "loads of", 1000: "loads of", -1: "loads of",
	} {
		if got := DescribeNumber(n); got != want {
			t.Errorf("DescribeNumber(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestDirections(t *testing.T) {
	for _, tc := range []struct {
		dx, dy, dz  int
		short, long string
	}{
		{-1, -1, 0, "NW", "Northwest"},
		{0, -1, 0, "N", "North"},
		{1, -1, 0, "NE", "Northeast"},
		{-1, 0, 0, "W", "West"},
		{0, 0, 0, "", ""},
		{1, 0, 0, "E", "East"},
		{-1, 1, 0, "SW", "Southwest"},
		{0, 1, 0, "S", "South"},
		{1, 1, 0, "SE", "Southeast"},
		{0, 0, 1, "In", "inside"},
		{0, 0, -1, "Out", "outside"},
		{2, 0, 0, "", ""},
		{0, -2, 0, "", ""},
		{0, 0, 2, "", ""},
	} {
		if got := OffsetToDir(tc.dx, tc.dy, tc.dz, false); got != tc.short {
			t.Errorf("OffsetToDir(%d,%d,%d) = %q, want %q", tc.dx, tc.dy, tc.dz, got, tc.short)
		}
		if got := OffsetToDir(tc.dx, tc.dy, tc.dz, true); got != tc.long {
			t.Errorf("OffsetToDir(%d,%d,%d, long) = %q, want %q", tc.dx, tc.dy, tc.dz, got, tc.long)
		}
		// Every compass button leads back to its offset.
		if tc.dz == 0 && tc.short != "" {
			dx, dy, dz, ok := DirToOffset(tc.short)
			if !ok || dx != tc.dx || dy != tc.dy || dz != 0 {
				t.Errorf("DirToOffset(%q) = %d,%d,%d,%v", tc.short, dx, dy, dz, ok)
			}
		}
	}
	for dir, dz := range map[string]int{"Enter": 1, "In": 1, "Up": 1, "Exit": -1, "Out": -1, "Down": -1} {
		if dx, dy, got, ok := DirToOffset(dir); !ok || dx != 0 || dy != 0 || got != dz {
			t.Errorf("DirToOffset(%q) = %d,%d,%d,%v", dir, dx, dy, got, ok)
		}
	}
	if _, _, _, ok := DirToOffset("North"); ok {
		t.Error(`DirToOffset("North") is a direction; the Ruby never matched it`)
	}
}

func TestDescribeItemsAndAnimals(t *testing.T) {
	d := loadData(t)
	axe, wolf := d.Items.Key("stone_axe"), d.Animals.Key("wolf")
	for _, tc := range []struct{ got, want string }{
		{DescribeItems(0, axe, false, " "), ""},
		{DescribeItems(1, axe, false, " "), "1 stone axe"},
		{DescribeItems(1, axe, false, " x "), "1 x stone axe"},
		{DescribeItems(1, axe, true, " x "), "a stone axe"},
		{DescribeItems(3, axe, false, " x "), "3 x stone axes"},
		{DescribeItems(3, axe, true, " "), "three stone axes"},
		{DescribeAnimals(0, wolf, false), ""},
		{DescribeAnimals(1, wolf, false), "wolf"},
		{DescribeAnimals(1, wolf, true), "a wolf"},
		{DescribeAnimals(4, wolf, false), "4 wolves"},
		{DescribeAnimals(4, wolf, true), "four wolves"},
	} {
		if tc.got != tc.want {
			t.Errorf("got %q, want %q", tc.got, tc.want)
		}
	}
}

func TestDescribeCraftAndBuild(t *testing.T) {
	s, d := newStore(t), loadData(t)
	update(t, s, func(tx *store.Tx) error {
		turn := &Turn{Tx: tx, Data: d, Now: now}
		for key, want := range map[string]string{
			"stone_axe": "Stone axe (10ap, 1 x stick, 1 x hand axe)",
			"stick":     "6 sticks (6ap, a stone axe, 1 x log)",
		} {
			if got := turn.DescribeCraft(d.Items.Key(key)); got != want {
				t.Errorf("DescribeCraft(%s) = %q, want %q", key, got, want)
			}
		}

		hut := d.Buildings.Key("hut")
		tile := store.Tile{BuildingID: hut.ID, BuildingHP: hut.MaxHP}
		if got := turn.Improvements(tile); len(got) != 1 || got[0].Building.Key != "hunters_shrine" || got[0].Repair {
			t.Errorf("improvements to a sound hut = %+v", got)
		}
		for _, tc := range []struct {
			hp   int
			want string
		}{
			// 40 AP, 20 sticks and 5 staves, scaled by the damage.
			{29, "Repair Hut (13ap, , )"},
			{15, "Repair Hut (26ap, 6 x sticks, 1 x staff)"},
			{5, "Repair Hut (39ap, 13 x sticks, 3 x staves)"},
		} {
			tile.BuildingHP = tc.hp
			list := turn.Improvements(tile)
			if len(list) != 1 || !list[0].Repair {
				t.Fatalf("improvements at %d hp = %+v", tc.hp, list)
			}
			if got := turn.DescribeBuild(list[0]); got != tc.want {
				t.Errorf("repair at %d hp = %q, want %q", tc.hp, got, tc.want)
			}
		}
		if hut.Materials["stick"] != 20 {
			t.Error("pricing a repair changed the static data")
		}

		bare := turn.Improvements(store.Tile{})
		var keys []string
		for _, b := range bare {
			keys = append(keys, b.Building.Key)
		}
		if got, want := strings.Join(keys, " "), "hut stockpile totem campfire signpost field dirt_track kiln longhouse1 cottage1"; got != want {
			t.Errorf("buildable on bare ground = %q, want %q", got, want)
		}
		if got, want := turn.DescribeBuild(bare[0]), "Hut (40ap, 20 x sticks, 5 x staves)"; got != want {
			t.Errorf("DescribeBuild(hut) = %q, want %q", got, want)
		}
		return nil
	})
}

// world is a turn over a new database, with helpers to fill it.
type world struct {
	t *testing.T
	*Turn
}

func (w *world) user(name string, x, y, settlement int) *store.User {
	w.t.Helper()
	id, err := w.Tx.CreateUser(store.NewUser{Name: name, Password: "h", X: x, Y: y, SettlementID: settlement, Now: now})
	if err != nil {
		w.t.Fatal(err)
	}
	return w.reload(id)
}

func (w *world) reload(id int) *store.User {
	w.t.Helper()
	u, err := w.Tx.UserByID(id)
	if err != nil {
		w.t.Fatal(err)
	}
	return u
}

func (w *world) tile(x, y int, terrain, building string, buildingHP int) store.Tile {
	w.t.Helper()
	tile := store.Tile{X: x, Y: y, RegionID: w.Data.Regions.Key("Midlands").ID, HP: 3, Terrain: w.Data.Terrains.Key(terrain).ID}
	if building != "" {
		tile.BuildingID, tile.BuildingHP = w.Data.Buildings.Key(building).ID, buildingHP
	}
	if err := w.Tx.SetTile(tile); err != nil {
		w.t.Fatal(err)
	}
	return tile
}

func (w *world) skill(u *store.User, key string) {
	w.t.Helper()
	if err := w.Tx.AddSkill(u.ID, w.Data.Skills.Key(key).ID); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) must(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

// inWorld runs fn inside one transaction on a new database.
func inWorld(t *testing.T, fn func(w *world)) {
	t.Helper()
	s, d := newStore(t), loadData(t)
	update(t, s, func(tx *store.Tx) error {
		fn(&world{t: t, Turn: &Turn{Tx: tx, Data: d, Now: now, Rand: NewRand(1, 2)}})
		return nil
	})
}

// str unwraps a (string, error) result.
func str(t *testing.T) func(string, error) string {
	return func(s string, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
}

func TestUserLink(t *testing.T) {
	inWorld(t, func(w *world) {
		get := str(t)
		home, err := w.Tx.CreateSettlement("Dunmoor", 0, 0, now)
		w.must(err)
		ug, og := w.user("Ug", 0, 0, home), w.user("Og", 0, 0, home)
		zed := w.user(`Z<e>"d`, 0, 0, 0)

		// Nobody is looking: everyone is neutral.
		if got, want := get(w.UserLink(ug, false, false)), `<a href="profile.cgi?id=1" class="neutral" title="">Ug</a>`; got != want {
			t.Errorf("link = %s\nwant   %s", got, want)
		}
		w.Viewer = ug
		for _, tc := range []struct {
			u    *store.User
			want string
		}{
			{ug, `class="ally"`},
			{og, `class="ally"`},
			{zed, `class="neutral" title="">Z&lt;e&gt;&#34;d</a>`},
		} {
			if got := get(w.UserLink(tc.u, false, false)); !strings.Contains(got, tc.want) {
				t.Errorf("link to %s = %s, want it to contain %s", tc.u.Name, got, tc.want)
			}
		}
		// The homeless have no allies but themselves.
		w.Viewer = zed
		if got := get(w.UserLink(w.user("Loner", 0, 0, 0), false, false)); !strings.Contains(got, `class="neutral"`) {
			t.Errorf("two homeless players are allies: %s", got)
		}

		// Hurt shows only when asked for; dazed always shows.
		_, err = w.Tx.ChangeUserStat(og.ID, store.UserHP, -20, 0)
		w.must(err)
		og = w.reload(og.ID)
		if got := get(w.UserLink(og, false, false)); strings.Contains(got, "[") {
			t.Errorf("hp shown unasked: %s", got)
		}
		if got := get(w.UserLink(og, false, true)); !strings.HasSuffix(got, `<span class="small"> [30/50]</span>`) {
			t.Errorf("hp not shown: %s", got)
		}
		_, err = w.Tx.ChangeUserStat(og.ID, store.UserHP, -30, 0)
		w.must(err)
		if got := get(w.UserLink(w.reload(og.ID), false, false)); !strings.HasSuffix(got, `<span class="small"> [dazed]</span>`) {
			t.Errorf("dazed not shown: %s", got)
		}
	})
}

func TestSettlementAtAndLink(t *testing.T) {
	inWorld(t, func(w *world) {
		id, err := w.Tx.CreateSettlement(`The "Moor"`, 10, 10, now)
		w.must(err)
		for _, tc := range []struct {
			x, y int
			in   bool
		}{
			{10, 10, true}, {12, 11, true}, {11, 12, true}, {8, 9, true},
			{12, 12, false}, // a corner: the square of the distance is 8
			{13, 10, false},
		} {
			got, err := w.SettlementAt(tc.x, tc.y)
			w.must(err)
			if (got != nil) != tc.in {
				t.Errorf("SettlementAt(%d,%d) = %v, want in=%v", tc.x, tc.y, got, tc.in)
			}
		}

		st, err := w.Tx.SettlementByID(id)
		w.must(err)
		w.tile(10, 10, "grassland", "totem", 30)
		want := `<a href="settlement.cgi?id=1" class="neutral" title="A village located in The Midlands." >The &#34;Moor&#34;</a>`
		if got := str(t)(w.SettlementLink(st)); got != want {
			t.Errorf("link = %s\nwant   %s", got, want)
		}
		w.Viewer = w.user("Ug", 10, 10, id)
		if got := str(t)(w.SettlementLink(st)); !strings.Contains(got, `class="ally"`) {
			t.Errorf("a member's link = %s", got)
		}
		if got, want := str(t)(w.LocationBar(w.Viewer)), "</a>, The Midlands - Mid Winter"; !strings.HasSuffix(got, want) {
			t.Errorf("location bar = %s", got)
		}

		// A second totem pole in reach: the tile between belongs to neither.
		_, err = w.Tx.CreateSettlement("Rival", 12, 10, now)
		w.must(err)
		if got, _ := w.SettlementAt(11, 10); got != nil {
			t.Errorf("a tile in reach of two settlements belongs to %s", got.Name)
		}
		// And the totem pole there has nothing to say, where the Ruby crashed.
		if got := str(t)(w.DescribeBuilding(w.tile(10, 10, "grassland", "totem", 30), 0)); got != "There is a totem pole here." {
			t.Errorf("contested totem pole = %q", got)
		}
	})
}

func TestDescribeLocation(t *testing.T) {
	inWorld(t, func(w *world) {
		get := str(t)
		// Unmapped wilderness, south-east of the origin.
		ug := w.user("Ug", 5, 9, 0)
		w.Viewer = ug
		want := "You are wandering through a seemingly endless wilderness. " +
			"A cold wind whistles through the desolate landscape.  " +
			"Civilisation is somewhere to the Northwest.  "
		if got := get(w.DescribeLocation(ug)); got != want {
			t.Errorf("wilderness = %q\nwant         %q", got, want)
		}
		if got := get(w.LocationBar(ug)); got != "The Wilderness - Mid Winter" {
			t.Errorf("location bar = %q", got)
		}

		// A damaged hut on grassland, with animals and company.
		w.tile(5, 9, "grassland", "hut", 15)
		wolf, deer := w.Data.Animals.Key("wolf"), w.Data.Animals.Key("deer")
		for _, kind := range []*data.Animal{wolf, deer, wolf} {
			_, err := w.Tx.InsertAnimal(store.Animal{TypeID: kind.ID, X: 5, Y: 9, HP: kind.MaxHP})
			w.must(err)
		}
		og := w.user("Og", 5, 9, 0)
		w.user("Elsewhere", 5, 8, 0)
		w.must(w.Tx.SetActive(w.user("Asleep", 5, 9, 0).ID, false))
		w.must(w.Tx.SetWriting(5, 9, 0, `Ug's <hut>`))
		w.must(w.Tx.SetWriting(5, 9, 1, "Wipe your feet"))

		got := get(w.DescribeLocation(ug))
		want = "You are walking through a grassland. Frost has hardened the ground, and there is little sign of life. " +
			"There is a damaged hut here. Written on the hut are the words <i>\"Ug&#39;s &lt;hut&gt;\"</i> " +
			"A deer and two wolves are here. " +
			`Standing here is <a href="profile.cgi?id=2" class="neutral" title="">Og</a>.`
		if got != want {
			t.Errorf("outside = %q\nwant      %q", got, want)
		}

		// Inside: no terrain, no animals, and only those inside.
		w.must(w.Tx.SetPosition(ug.ID, 5, 9, 1))
		ug = w.reload(ug.ID)
		want = "You are inside a crude hut. Shafts of sunlight break through the wooden staves. " +
			`Written on the wall are the words <i>"Wipe your feet"</i> `
		if got := get(w.DescribeLocation(ug)); got != want {
			t.Errorf("inside = %q\nwant     %q", got, want)
		}

		// Triage shows how hurt the others are.
		w.must(w.Tx.SetPosition(ug.ID, 5, 9, 0))
		ug = w.reload(ug.ID)
		_, err := w.Tx.ChangeUserStat(og.ID, store.UserHP, -1, 0)
		w.must(err)
		w.skill(ug, "triage")
		if got := get(w.DescribeOccupants(ug)); !strings.Contains(got, "[49/50]") {
			t.Errorf("triage shows no hp: %s", got)
		}
	})
}

func TestDescribeStockpile(t *testing.T) {
	inWorld(t, func(w *world) {
		tile := w.tile(0, 0, "grassland", "stockpile", 10)
		if got, want := str(t)(w.DescribeBuilding(tile, 0)), "There is a stockpile here, containing <span class=\"small\">\n</span>."; got != want {
			t.Errorf("empty stockpile = %q", got)
		}
		for key, n := range map[string]int{"log": 3, "stick": 1, "stone_axe": 2} {
			_, err := w.Tx.ChangeStockpile(0, 0, w.Data.Items.Key(key).ID, n)
			w.must(err)
		}
		got := str(t)(w.DescribeBuilding(tile, 0))
		want := "There is a stockpile here, containing <span class=\"small\">\n" +
			`<div title="a sturdy wooden stick" style="display:inline">1 stick</div>, ` +
			`<div title="a stone axe" style="display:inline">2 stone axes</div> and ` +
			`<div title="a heavy wooden log" style="display:inline">3 logs</div></span>.`
		if got != want {
			t.Errorf("stockpile = %q\nwant        %q", got, want)
		}
	})
}

func TestInsertNames(t *testing.T) {
	inWorld(t, func(w *world) {
		get := str(t)
		ug, og := w.user("Ug", 0, 0, 0), w.user("O$1g", 0, 0, 0)
		const msg = "$ACTOR hit $TARGET. $ACTOR laughed.  $TARGET did not, but $ACTOR and $TARGET made up."
		const ogLink = `<a href="profile.cgi?id=2" class="neutral" title="">O$1g</a>`
		const ugLink = `<a href="profile.cgi?id=1" class="neutral" title="">Ug</a>`

		w.Viewer = ug
		want := "<b>You</b> hit " + ogLink + ". <b>You</b> laughed.  " + ogLink + " did not, but <b>you</b> and " + ogLink + " made up."
		if got := get(w.InsertNames(msg, ug.ID, og.ID, "", true)); got != want {
			t.Errorf("as the actor = %s\nwant           %s", got, want)
		}
		w.Viewer = og
		want = ugLink + " hit <b>you</b>. " + ugLink + " laughed.  <b>You</b> did not, but " + ugLink + " and <b>you</b> made up."
		if got := get(w.InsertNames(msg, ug.ID, og.ID, "", true)); got != want {
			t.Errorf("as the target = %s\nwant            %s", got, want)
		}
		// Without links, and with a target that is not a player.
		want = "Ug hit the deer. Ug laughed.  the deer did not, but Ug and the deer made up."
		if got := get(w.InsertNames(msg, ug.ID, 0, "the deer", false)); got != want {
			t.Errorf("against a deer = %s\nwant             %s", got, want)
		}
		// A player who is gone leaves a gap, not a crash.
		if got := get(w.InsertNames("$ACTOR left.", 99, 0, "", true)); got != " left." {
			t.Errorf("a missing actor = %q", got)
		}
	})
}

func TestDescribeMessage(t *testing.T) {
	inWorld(t, func(w *world) {
		ug, og, zed := w.user("Ug", 0, 0, 0), w.user("Og", 0, 0, 0), w.user("Zed", 0, 0, 0)
		link := func(u *store.User) string { return str(t)(w.UserLink(u, false, false)) }
		const ago = `<span class="time"> 5 minutes ago.</span>`
		then := now.Add(-5 * 60 * 1e9)

		for _, tc := range []struct {
			name   string
			viewer *store.User
			m      store.Message
			want   string
		}{
			{"talk, speaker", ug, store.Message{Type: store.MsgTalk, Text: "hi", SpeakerID: ug.ID},
				`<b>You</b> said <i>"hi"</i>`},
			{"talk, target", og, store.Message{Type: store.MsgTalk, Text: "hi", SpeakerID: ug.ID, TargetID: og.ID},
				link(ug) + ` said <i>"hi"</i> to <b>you</b>`},
			{"shout, bystander", zed, store.Message{Type: store.MsgShout, Text: "oi", SpeakerID: ug.ID, TargetID: og.ID},
				link(ug) + ` shouted <i>"oi"</i> to ` + link(og)},
			{"distant", zed, store.Message{Type: store.MsgDistant, Text: "oi", SpeakerID: ug.ID},
				`Someone nearby shouted <i>"oi"</i>`},
			{"mumble, speaker", ug, store.Message{Type: store.MsgWhisper, Text: "psst", SpeakerID: ug.ID},
				`<b>You</b> mumbled something under your breath`},
			{"mumble, bystander", zed, store.Message{Type: store.MsgWhisper, Text: "psst", SpeakerID: ug.ID},
				link(ug) + ` mumbled something under their breath`},
			{"whisper, speaker", ug, store.Message{Type: store.MsgWhisper, Text: "psst", SpeakerID: ug.ID, TargetID: og.ID},
				`<b>You</b> whispered <i>"psst"</i> to ` + link(og)},
			{"whisper, target", og, store.Message{Type: store.MsgWhisper, Text: "psst", SpeakerID: ug.ID, TargetID: og.ID},
				link(ug) + ` whispered <i>"psst"</i> to <b>you</b>`},
			{"whisper, bystander", zed, store.Message{Type: store.MsgWhisper, Text: "psst", SpeakerID: ug.ID, TargetID: og.ID},
				link(ug) + ` whispered something to ` + link(og)},
			{"game", zed, store.Message{Type: store.MsgGame, Text: "The fire <b>dies</b>."},
				`The fire <b>dies</b>.`},
			{"action", og, store.Message{Type: store.MsgAction, Text: "$ACTOR gave $TARGET a stick.", SpeakerID: ug.ID, TargetID: og.ID},
				link(ug) + ` gave <b>you</b> a stick.`},
			{"persistent", zed, store.Message{Type: store.MsgPersistent, Text: "$ACTOR built a hut.", SpeakerID: ug.ID},
				link(ug) + ` built a hut.`},
			{"slash me", ug, store.Message{Type: store.MsgSlashMe, Text: "$ACTOR dances.", SpeakerID: ug.ID},
				`<b>You</b> dances.`},
			{"chat", zed, store.Message{Type: store.MsgChat, Text: "hello all", SpeakerID: ug.ID},
				link(ug) + `: hello all`},
		} {
			w.Viewer = tc.viewer
			tc.m.Time = then
			if got := str(t)(w.DescribeMessage(tc.m)); got != tc.want+ago {
				t.Errorf("%s:\n got %s\nwant %s", tc.name, got, tc.want+ago)
			}
		}
		if got := str(t)(w.DescribeMessage(store.Message{Type: store.MsgReply, Text: "x", Time: then})); got != "" {
			t.Errorf("a reply is shown: %q", got)
		}
	})
}
