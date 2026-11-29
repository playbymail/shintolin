// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"strings"
	"testing"

	"github.com/playbymail/shintolin/internal/store"
)

// goTo puts a player on a tile.
func (w *world) goTo(u *store.User, x, y int) *store.User {
	w.t.Helper()
	w.must(w.Tx.SetPosition(u.ID, x, y, 0))
	return w.reload(u.ID)
}

// village founds a settlement with its totem pole at (x, y).
func (w *world) village(name string, x, y int) *store.Settlement {
	w.t.Helper()
	w.tile(x, y, "grassland", "totem", 30)
	id, err := w.Tx.CreateSettlement(name, x, y, w.Now)
	w.must(err)
	s, err := w.Tx.SettlementByID(id)
	w.must(err)
	return s
}

func TestSettlementName(t *testing.T) {
	for in, want := range map[string]string{
		"  Dunmoor \n":                   "Dunmoor",
		"":                               "",
		"   ":                            "",
		"Dun\x00moor":                    "",
		"Dun\xffmoor":                    "",
		"Dún <Mór>":                      "Dún <Mór>",
		strings.Repeat("é", 40):          strings.Repeat("é", 32),
		strings.Repeat("a", 31) + " bcd": strings.Repeat("a", 31),
	} {
		if got := settlementName(in); got != want {
			t.Errorf("settlementName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSettle(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		w.tile(5, 9, "grassland", "", 0)
		w.tile(5, 8, "grassland", "hut", 30)
		w.tile(6, 9, "grassland", "hut", 30)
		ug := w.user("Ug", 5, 9, 0)
		totem := w.Data.Buildings.Key("totem").ID

		if got := s(w.Settle(ug, "Dunmoor")); !strings.HasPrefix(got, "There are only 2 huts near here;") {
			t.Errorf("two huts: %q", got)
		}
		w.tile(4, 11, "grassland", "hut", 30)
		if got, want := s(w.Settle(ug, "Dunmoor")), "You don't have the required skills to build a totem pole."; got != want {
			t.Errorf("no skill: %q, want %q", got, want)
		}
		w.skill(ug, "settling")
		if got, want := s(w.Settle(ug, "Dunmoor")), "You need a log to build a totem pole."; got != want {
			t.Errorf("no log: %q, want %q", got, want)
		}
		w.carry(ug, "log", 2)
		for _, name := range []string{"", "  ", "Dun\x07moor"} {
			if got, want := s(w.Settle(ug, name)), "You must choose a name for your new community."; got != want {
				t.Errorf("the name %q: %q, want %q", name, got, want)
			}
		}
		away := w.village("DUNMOOR", 50, 50)
		w.must(w.Tx.SetSettlement(ug.ID, away.ID))
		if got, want := s(w.Settle(ug, "Dunmoor")), "There is already a settlement of that name."; got != want {
			t.Errorf("a name in use: %q, want %q", got, want)
		}
		if tile := w.at(5, 9); tile.BuildingID != 0 || w.has(ug, "log") != 2 {
			t.Errorf("before settling: %+v, logs %d", tile, w.has(ug, "log"))
		}

		got := s(w.Settle(ug, " Dun <Mór> "))
		if want := "You have established the settlement of Dun &lt;Mór&gt;. May it grow and prosper. You are no longer a resident of DUNMOOR."; got != want {
			t.Errorf("settle: %q, want %q", got, want)
		}
		// A log and the 30 AP of building a totem pole, which pays no XP;
		// the totem pole stands at its full hp.
		ug = w.reload(ug.ID)
		if tile := w.at(5, 9); tile.BuildingID != totem || tile.BuildingHP != w.Data.Buildings.Key("totem").MaxHP {
			t.Errorf("the tile after settling: %+v", tile)
		}
		if w.has(ug, "log") != 1 || ug.APTenths != 1000-300 || ug.CraftXP != 0 {
			t.Errorf("after settling: logs %d, ap %d, xp %d", w.has(ug, "log"), ug.APTenths, ug.CraftXP)
		}
		made, err := w.Tx.SettlementByName("Dun <Mór>")
		w.must(err)
		if made.X != 5 || made.Y != 9 || made.LeaderID != ug.ID || !made.Founded.Equal(w.Now) {
			t.Errorf("the settlement: %+v", made)
		}
		// The founder lives there and supports themselves, so the day's
		// tick keeps them as leader.
		if acct := w.account(ug); acct.SettlementID != made.ID || acct.Vote != ug.ID {
			t.Errorf("the founder: settlement %d, vote %d", acct.SettlementID, acct.Vote)
		}
		w.must(w.TickChangeLeader())
		if after, err := w.Tx.SettlementByID(made.ID); err != nil || after.LeaderID != ug.ID {
			t.Errorf("after the day's tick: %+v, %v", after, err)
		}
		if got, want := w.messages(ug), "persistent: $ACTOR established the settlement of Dun &lt;Mór&gt;\n"; got != want {
			t.Errorf("messages: %q, want %q", got, want)
		}

		// There is a totem pole here now.
		if got := s(w.Settle(ug, "Twice")); !strings.HasPrefix(got, "There is already 1 settlements near here;") {
			t.Errorf("settling twice: %q", got)
		}
	})
}

func TestJoinAndLeave(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		w.tile(5, 9, "grassland", "hut", 30)
		ug := w.user("Ug", 5, 9, 0)
		home := func() int { return w.account(ug).SettlementID }

		if got, want := s(w.Join(ug)), "You must be at a totem pole to join a settlement."; got != want {
			t.Errorf("at a hut: %q, want %q", got, want)
		}
		if got, want := s(w.Leave(ug)), "You are not currently a member of any settlement."; got != want {
			t.Errorf("leaving nothing: %q, want %q", got, want)
		}

		moor := w.village("Dun <Moor>", 5, 9)
		if got, want := s(w.Join(ug)), "You pledge allegiance to Dun &lt;Moor&gt;."; got != want {
			t.Errorf("join: %q, want %q", got, want)
		}
		if home() != moor.ID || w.reload(ug.ID).APTenths != 1000 {
			t.Errorf("after joining: settlement %d, ap %d", home(), w.reload(ug.ID).APTenths)
		}
		if got, want := s(w.Join(ug)), "You are already a resident of Dun &lt;Moor&gt;."; got != want {
			t.Errorf("joining twice: %q, want %q", got, want)
		}

		// Joining another settlement leaves the first. The vote stays.
		w.must(w.Tx.SetVote(ug.ID, ug.ID))
		fen := w.village("Fenby", 5, 40)
		ug = w.goTo(ug, 5, 40)
		if got, want := s(w.Join(ug)), "You pledge allegiance to Fenby. You are no longer a resident of Dun &lt;Moor&gt;."; got != want {
			t.Errorf("moving house: %q, want %q", got, want)
		}
		if acct := w.account(ug); acct.SettlementID != fen.ID || acct.Vote != ug.ID {
			t.Errorf("after moving house: %+v", acct)
		}

		// A player may leave from anywhere.
		ug = w.goTo(ug, 0, 0)
		if got, want := s(w.Leave(ug)), "You are no longer a resident of Fenby."; got != want {
			t.Errorf("leave: %q, want %q", got, want)
		}
		if acct := w.account(ug); acct.SettlementID != 0 || acct.Vote != ug.ID {
			t.Errorf("after leaving: %+v", acct)
		}

		// A totem pole in reach of another belongs to no settlement.
		w.village("Near", 6, 41)
		ug = w.goTo(ug, 5, 40)
		if got, want := s(w.Join(ug)), "You must be at a totem pole to join a settlement."; got != want {
			t.Errorf("two totem poles: %q, want %q", got, want)
		}
		if home() != 0 {
			t.Errorf("joined settlement %d", home())
		}
	})
}

func TestVote(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		moor := w.village("Dun <Moor>", 5, 9)
		fen := w.village("Fenby", 5, 40)
		ug := w.user("Ug", 5, 9, 0)
		og := w.user("<Og>", 5, 9, moor.ID)
		ig := w.user("Ig", 5, 40, fen.ID)
		vote := func() int { return w.account(ug).Vote }

		if got, want := s(w.Vote(ug, og.ID)), "You are not currently a member of any settlement."; got != want {
			t.Errorf("homeless: %q, want %q", got, want)
		}
		w.must(w.Tx.SetSettlement(ug.ID, moor.ID))
		for name, id := range map[string]int{"a stranger": ig.ID, "nobody": 999, "no id": 0} {
			if got, want := s(w.Vote(ug, id)), "You cannot support that person."; got != want {
				t.Errorf("%s: %q, want %q", name, got, want)
			}
		}
		if vote() != 0 {
			t.Errorf("vote = %d before voting", vote())
		}

		if got, want := s(w.Vote(ug, og.ID)), "You pledge your support for &lt;Og&gt; as Leader of Dun &lt;Moor&gt;."; got != want {
			t.Errorf("vote: %q, want %q", got, want)
		}
		if vote() != og.ID {
			t.Errorf("vote = %d, want %d", vote(), og.ID)
		}

		// A player may support themselves, and the title is the settlement's.
		moor.Title = "Chief & Elder"
		w.must(w.Tx.UpdateSettlement(moor))
		if got, want := s(w.Vote(ug, ug.ID)), "You pledge your support for Ug as Chief &amp; Elder of Dun &lt;Moor&gt;."; got != want {
			t.Errorf("voting for oneself: %q, want %q", got, want)
		}
		if vote() != ug.ID {
			t.Errorf("vote = %d, want %d", vote(), ug.ID)
		}
	})
}

func TestActSettlement(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		moor := w.village("Dunmoor", 5, 9)
		ug := w.user("Ug", 5, 9, 0)

		// Knocked out, a player neither joins nor leaves nor settles.
		ug = w.setHP(ug, 0)
		for _, action := range []string{"join settlement", "leave settlement", "settle"} {
			if got := s(w.Act(ug, action, Input{Text: "Fenby"})); got != "" {
				t.Errorf("%s while knocked out: %q", action, got)
			}
		}
		ug = w.setHP(ug, 50)
		if got, want := s(w.Act(ug, "join settlement", Input{})), "You pledge allegiance to Dunmoor."; got != want {
			t.Errorf("join settlement: %q, want %q", got, want)
		}
		if home := w.account(ug).SettlementID; home != moor.ID {
			t.Errorf("settlement %d, want %d", home, moor.ID)
		}
		if got := s(w.Act(ug, "settle", Input{Text: "Fenby"})); !strings.HasPrefix(got, "There is already 1 settlements near here;") {
			t.Errorf("settle: %q", got)
		}
		if got, want := s(w.Act(ug, "leave settlement", Input{})), "You are no longer a resident of Dunmoor."; got != want {
			t.Errorf("leave settlement: %q, want %q", got, want)
		}
		if ug = w.reload(ug.ID); !ug.LastAction.Equal(w.Now) {
			t.Errorf("last action = %v, want %v", ug.LastAction, w.Now)
		}
	})
}
