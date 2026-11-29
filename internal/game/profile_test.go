// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"strings"
	"testing"

	"github.com/playbymail/shintolin/internal/store"
)

func TestExternalURL(t *testing.T) {
	for in, want := range map[string]string{
		"":                                "",
		"   ":                             "",
		"example.com/ug.png":              "http://example.com/ug.png",
		"http://example.com/ug.png":       "http://example.com/ug.png",
		"HTTPS://example.com/a?b=c":       "https://example.com/a?b=c",
		"  https://example.com  ":         "https://example.com",
		"javascript:alert(1)":             "",
		"data:text/html,<script>":         "",
		"ftp://example.com/x":             "",
		"http://":                         "",
		"http://user:pw@example.com/":     "",
		"images/cave_art.jpg":             "http://images/cave_art.jpg",
		`example.com/"><script>x</script`: "http://example.com/%22%3E%3Cscript%3Ex%3C/script",
	} {
		if got := ExternalURL(in); got != want {
			t.Errorf("ExternalURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDescriptionHTML(t *testing.T) {
	for in, want := range map[string]string{
		"":                       "",
		"Tall & <dark>.":         "Tall &amp; &lt;dark&gt;.",
		"one\ntwo":               "one<br>two",
		"one\r\ntwo\rthree":      "one<br>two<br>three",
		"<br>":                   "&lt;br&gt;",
		DefaultUserDescription:   "A rather non-descript individual.",
		"He said \"ug\"\n\nthen": "He said &#34;ug&#34;<br><br>then",
	} {
		if got := DescriptionHTML(in); got != want {
			t.Errorf("DescriptionHTML(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEditProfile(t *testing.T) {
	inWorld(t, func(w *world) {
		ug := w.user("Ug", 0, 0, 0)
		account := func() *store.Account {
			t.Helper()
			acct, err := w.Tx.AccountByID(ug.ID)
			w.must(err)
			return acct
		}

		// Stored as typed: nothing is escaped, and the line ends are tidied.
		w.must(w.EditProfile(ug, EditDescription, "  Tall & <dark>.\r\nHandsome.\x00\r  "))
		if got, want := account().Description, "Tall & <dark>.\nHandsome."; got != want {
			t.Errorf("description = %q, want %q", got, want)
		}
		w.must(w.EditProfile(ug, EditDescription, strings.Repeat("é", MaxDescriptionLength+10)))
		if got := []rune(account().Description); len(got) != MaxDescriptionLength {
			t.Errorf("a long description is %d characters, want %d", len(got), MaxDescriptionLength)
		}

		w.must(w.EditProfile(ug, EditImage, " example.com/ug.png\n"))
		if got, want := account().Image, "example.com/ug.png"; got != want {
			t.Errorf("image = %q, want %q", got, want)
		}
		w.must(w.EditProfile(ug, EditImage, strings.Repeat("x", MaxURLLength+10)))
		if got := account().Image; len(got) != MaxURLLength {
			t.Errorf("a long image address is %d characters, want %d", len(got), MaxURLLength)
		}

		// An edit the profile does not have changes nothing.
		before := *account()
		w.must(w.EditProfile(ug, EditName, "Og"))
		w.must(w.EditProfile(ug, "", "x"))
		if *account() != before {
			t.Errorf("account = %+v\nwant      %+v", *account(), before)
		}
		w.must(w.EditProfile(ug, EditDescription, ""))
		if got := account().Description; got != "" {
			t.Errorf("description = %q after it was cleared", got)
		}
	})
}

func TestEditSettlement(t *testing.T) {
	inWorld(t, func(w *world) {
		get := str(t)
		id, err := w.Tx.CreateSettlement("Dunmoor", 0, 0, now)
		w.must(err)
		_, err = w.Tx.CreateSettlement("Farholm", 50, 50, now)
		w.must(err)
		ug, og := w.user("Ug", 0, 0, id), w.user("Og", 0, 0, id)
		town := func() *store.Settlement {
			t.Helper()
			s, err := w.Tx.SettlementByID(id)
			w.must(err)
			return s
		}

		// With no leader nobody may edit, a player with id 0 least of all.
		before := *town()
		for _, editor := range []*store.User{nil, ug, {ID: 0}} {
			if msg := get(w.EditSettlement(editor, town(), EditMotto, "Onward")); msg != "" {
				t.Errorf("msg = %q", msg)
			}
		}
		if *town() != before {
			t.Errorf("a settlement with no leader was edited: %+v", *town())
		}

		s := town()
		s.LeaderID = ug.ID
		w.must(w.Tx.UpdateSettlement(s))
		get(w.EditSettlement(og, town(), EditMotto, "Og rules"))
		if got := town().Motto; got != "" {
			t.Errorf("motto = %q after an edit by a resident", got)
		}

		for _, tc := range []struct {
			edit, text string
			field      func(*store.Settlement) string
			want       string
		}{
			{EditMotto, "  Onward & <up>\x07 ", func(s *store.Settlement) string { return s.Motto }, "Onward & <up>"},
			{EditTitle, "Chief", func(s *store.Settlement) string { return s.Title }, "Chief"},
			{EditTitle, strings.Repeat("x", 40), func(s *store.Settlement) string { return s.Title }, strings.Repeat("x", MaxTitleLength)},
			{EditImage, "example.com/huts.png", func(s *store.Settlement) string { return s.Image }, "example.com/huts.png"},
			{EditWebsite, "https://example.com/", func(s *store.Settlement) string { return s.Website }, "https://example.com/"},
			{EditDescription, "By the river.\r\nMind the wolves.", func(s *store.Settlement) string { return s.Description }, "By the river.\nMind the wolves."},
			{EditName, "  Dunmoor on Sea ", func(s *store.Settlement) string { return s.Name }, "Dunmoor on Sea"},
			// Its own name in other letters is no clash.
			{EditName, "DUNMOOR ON SEA", func(s *store.Settlement) string { return s.Name }, "DUNMOOR ON SEA"},
			{EditName, strings.Repeat("n", 40), func(s *store.Settlement) string { return s.Name }, strings.Repeat("n", MaxSettlementName)},
		} {
			if msg := get(w.EditSettlement(ug, town(), tc.edit, tc.text)); msg != "" {
				t.Errorf("%s %q: msg = %q", tc.edit, tc.text, msg)
			}
			if got := tc.field(town()); got != tc.want {
				t.Errorf("%s %q: stored %q, want %q", tc.edit, tc.text, got, tc.want)
			}
		}

		named := town().Name
		for text, want := range map[string]string{
			"":         "You must choose a name for your community.",
			"  ":       "You must choose a name for your community.",
			"a\x00b":   "You must choose a name for your community.",
			"farholm":  "There is already a settlement of that name.",
			" Farholm": "There is already a settlement of that name.",
		} {
			if got := get(w.EditSettlement(ug, town(), EditName, text)); got != want {
				t.Errorf("name %q: msg = %q, want %q", text, got, want)
			}
		}
		if got := town().Name; got != named {
			t.Errorf("name = %q after refused edits, want %q", got, named)
		}

		// Only "1" opens a settlement; no choice at all closes it.
		for _, tc := range []struct {
			option string
			want   bool
		}{{"1", true}, {"", false}, {"1", true}, {"0", false}, {"yes", false}} {
			get(w.EditSettlement(ug, town(), EditAllowNewUsers, tc.option))
			if got := town().AllowNewUsers; got != tc.want {
				t.Errorf("option %q: open = %t, want %t", tc.option, got, tc.want)
			}
		}

		before = *town()
		get(w.EditSettlement(ug, town(), "leader_id", "7"))
		get(w.EditSettlement(ug, town(), "vote", "7"))
		if *town() != before {
			t.Errorf("an unknown edit changed the settlement: %+v", *town())
		}
	})
}

func TestSettlementDescription(t *testing.T) {
	inWorld(t, func(w *world) {
		get := str(t)
		w.tile(10, 10, "grassland", "totem", 0)
		id, err := w.Tx.CreateSettlement("Dunmoor", 10, 10, now)
		w.must(err)
		s, err := w.Tx.SettlementByID(id)
		w.must(err)
		if got, want := get(w.SettlementRegion(s)), "The Midlands"; got != want {
			t.Errorf("region = %q, want %q", got, want)
		}
		if got, want := get(w.SettlementDescription(s)), "A village located in The Midlands."; got != want {
			t.Errorf("description = %q, want %q", got, want)
		}
		s.Description = "By the river."
		if got, want := get(w.SettlementDescription(s)), "By the river."; got != want {
			t.Errorf("description = %q, want %q", got, want)
		}
	})
}

func TestEditTile(t *testing.T) {
	inWorld(t, func(w *world) {
		terrain := func(key string) int { return w.Data.Terrains.Key(key).ID }
		region := func(key string) int { return w.Data.Regions.Key(key).ID }
		tile := func(x, y int) store.Tile {
			t.Helper()
			got, err := w.Tx.Tile(x, y)
			w.must(err)
			return got
		}

		// Wilderness with no row is not given one.
		w.must(w.EditTile(1, 1, terrain("wilderness"), region("Midlands")))
		if got := tile(1, 1); got.Exists {
			t.Errorf("wilderness was given a row: %+v", got)
		}

		// A new tile has 3 hp and no building, and joins the region.
		w.must(w.EditTile(1, 1, terrain("forest"), region("Midlands")))
		want := store.Tile{X: 1, Y: 1, RegionID: region("Midlands"), HP: 3, Terrain: terrain("forest"), Exists: true}
		if got := tile(1, 1); got != want {
			t.Errorf("new tile = %+v\nwant       %+v", got, want)
		}

		// The same terrain again changes nothing, the region included.
		w.must(w.EditTile(1, 1, terrain("forest"), region("Wilderness")))
		if got := tile(1, 1); got != want {
			t.Errorf("same terrain = %+v\nwant           %+v", got, want)
		}

		// A new terrain keeps what else the tile has.
		hut := w.tile(2, 2, "grassland", "hut", 30)
		hut.HP = 1
		w.must(w.Tx.UpdateTile(hut))
		w.must(w.EditTile(2, 2, terrain("forest"), region("Wilderness")))
		hut.Terrain, hut.RegionID, hut.Exists = terrain("forest"), region("Wilderness"), true
		if got := tile(2, 2); got != hut {
			t.Errorf("edited tile = %+v\nwant          %+v", got, hut)
		}

		// A tile of a terrain the data does not know reads as wilderness,
		// so setting it to wilderness leaves it be.
		odd := store.Tile{X: 3, Y: 3, RegionID: region("Midlands"), HP: 3, Terrain: 9999}
		w.must(w.Tx.SetTile(odd))
		w.must(w.EditTile(3, 3, terrain("wilderness"), region("Wilderness")))
		if got := tile(3, 3); got.Terrain != 9999 || got.RegionID != region("Midlands") {
			t.Errorf("unknown terrain = %+v", got)
		}
	})
}

func TestMarkov(t *testing.T) {
	if got := Markov(NewRand(1, 2), "  \n ", 5, 50); got != nil {
		t.Errorf("no words gave %q", got)
	}

	// With one word there is nothing else to say.
	got := Markov(NewRand(1, 2), "ug", 2, 3)
	if len(got) != 2 || got[0] != "ug ug ug" || got[1] != "ug ug ug" {
		t.Errorf("one word gave %q", got)
	}

	// Every word but the last is followed by exactly one other, so a
	// chain can leave the text's order only after its last word.
	source := "the quick brown fox jumps over a lazy dog"
	follows := map[string]string{}
	words := strings.Fields(source)
	for i, word := range words[:len(words)-1] {
		follows[word] = words[i+1]
	}
	got = Markov(NewRand(1, 2), source, 5, 50)
	if len(got) != 5 {
		t.Fatalf("%d paragraphs, want 5", len(got))
	}
	for _, paragraph := range got {
		chain := strings.Fields(paragraph)
		if len(chain) != 50 {
			t.Errorf("a paragraph of %d words, want 50: %q", len(chain), paragraph)
		}
		for i, word := range chain[:len(chain)-1] {
			if next, ok := follows[word]; ok && chain[i+1] != next {
				t.Errorf("%q is followed by %q, want %q", word, chain[i+1], next)
			} else if _, known := follows[chain[i+1]]; !ok && !known && chain[i+1] != "dog" {
				t.Errorf("%q is not a word of the text", chain[i+1])
			}
		}
	}

	// The same seed tells the same tale.
	again := Markov(NewRand(1, 2), source, 5, 50)
	if strings.Join(again, "|") != strings.Join(got, "|") {
		t.Error("the same seed gave different nonsense")
	}
}
