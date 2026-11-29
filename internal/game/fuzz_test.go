// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/playbymail/shintolin/internal/data"
	"github.com/playbymail/shintolin/internal/store"
)

// fuzzWorld builds a small, busy world for FuzzActions: two players with
// every skill and some of every item, standing among buildings, terrain of
// several kinds, a settlement and animals, so most actions have something
// to act on.
func fuzzWorld(w *world) (ug, og *store.User) {
	w.t.Helper()
	for x := 3; x <= 7; x++ {
		for y := 7; y <= 11; y++ {
			w.tile(x, y, "grassland", "", 0)
		}
	}
	w.tile(5, 9, "grassland", "campfire", 6)
	w.tile(4, 9, "grassland", "hut", 20)
	w.tile(6, 9, "forest", "", 0)
	w.tile(5, 8, "cliff_bottom", "", 0)
	w.tile(5, 10, "shallow_lake", "", 0)
	w.tile(6, 10, "grassland", "stockpile", 20)
	w.tile(4, 8, "empty_field", "field", 5)
	w.tile(6, 8, "wheat_field", "", 0)
	home := w.village("Dunmoor", 4, 10)

	ug = w.user("Ug", 5, 9, 0)
	og = w.user("Og", 5, 9, home.ID)
	for s := range w.Data.Skills.All() {
		w.skill(ug, s.Key)
	}
	// Packs as full as a player may be and still move; the rest of every
	// item is in the stockpile, for take.
	ugLoad, ogLoad := 0, 0
	for it := range w.Data.Items.All() {
		if ugLoad+it.Weight <= data.MaxWeight-10 {
			w.carry(ug, it.Key, 1)
			ugLoad += it.Weight
		} else if ogLoad+it.Weight <= data.MaxWeight-10 {
			w.carry(og, it.Key, 1)
			ogLoad += it.Weight
		}
		w.pile(6, 10, it.Key, 3)
	}
	w.animal("deer", 5, 9, 20)
	w.animal("wolf", 5, 9, 15)
	w.animal("beehive", 6, 9, 10)
	return w.reload(ug.ID), w.reload(og.ID)
}

// FuzzActions performs a sequence of actions, every field of each chosen
// by the fuzzer, and checks after each that nothing failed that should
// not, and that the world is still sound: no amount below zero, no player
// with hp below zero, and no player text stored unescaped in a message.
//
// Each step of prog is six bytes: the action, the item, the number, the
// building, the offset of a move, and the target and actor. text, option
// and target are the free-text fields of every step.
func FuzzActions(f *testing.F) {
	f.Add([]byte{0, 0, 1, 0, 0, 0}, "hello", "", "")
	f.Add([]byte{1, 3, 2, 1, 0x11, 1, 2, 4, 5, 3, 0x12, 2}, "<b>x</b> & 'y'", "1", "2:user")
	f.Add([]byte{5, 9, 255, 2, 0x22, 3, 7, 1, 1, 0, 0x01, 4}, "Dunmoor", "a", "5,9:building")
	f.Add([]byte{9, 200, 128, 9, 0xff, 0x80}, strings.Repeat("ü", 300), "\x00", "-1:animal")

	actionNames := Actions()
	f.Fuzz(func(t *testing.T, prog []byte, text, option, target string) {
		if len(prog) > 6*40 {
			prog = prog[:6*40]
		}
		inWorldMemory(t, func(w *world) {
			ug, og := fuzzWorld(w)
			items, buildings := slices.Collect(w.Data.Items.All()), slices.Collect(w.Data.Buildings.All())
			for step := 0; step+6 <= len(prog); step += 6 {
				b := prog[step : step+6]
				action := actionNames[int(b[0])%len(actionNames)]
				in := Input{
					Number: int(int8(b[2])),
					X:      int(int8(b[4]<<4)) >> 4, // the low nibble, signed
					Y:      int(int8(b[4])) >> 4,    // the high nibble, signed
					Z:      int(b[5]>>6&1) - int(b[5]>>7&1),
					Text:   text,
					Option: option,
				}
				// Mostly a real item or building; sometimes any number.
				if b[1] < 230 {
					in.Item = items[int(b[1])%len(items)].ID
				} else {
					in.Item = int(int8(b[1]))
				}
				if b[3] < 230 {
					in.Building = buildings[int(b[3])%len(buildings)].ID
				} else {
					in.Building = int(int8(b[3]))
				}
				actor, other := ug, og
				if b[5]&0x20 != 0 {
					actor, other = og, ug
				}
				switch b[5] & 0x07 {
				case 0:
					in.Target = ParseTarget(target)
				case 1:
					in.Target = Target{Kind: TargetUser, ID: other.ID}
				case 2:
					in.Target = Target{Kind: TargetUser, ID: actor.ID}
				case 3:
					in.Target = Target{Kind: TargetAnimal, ID: int(b[2]%4) + 1}
				case 4:
					in.Target = Target{Kind: TargetBuilding, X: actor.X + in.X, Y: actor.Y + in.Y}
				}
				// A real request reads the player afresh, as game.cgi does.
				actor = w.reload(actor.ID)
				_, err := w.Act(actor, action, in)
				if err != nil && !errors.Is(err, ErrBadMove) {
					t.Fatalf("step %d: %s %+v: %v", step/6, action, in, err)
				}
				checkFuzzWorld(w, text, step/6, action)
				ug, og = w.reload(ug.ID), w.reload(og.ID)
			}
		})
	})
}

// checkFuzzWorld checks what must hold after any action.
func checkFuzzWorld(w *world, text string, step int, action string) {
	w.t.Helper()
	holdings, err := w.Tx.AllInventories()
	w.must(err)
	for _, h := range holdings {
		if h.Amount < 0 {
			w.t.Fatalf("step %d (%s): user %d holds %d of item %d", step, action, h.UserID, h.Amount, h.ItemID)
		}
	}
	piles, err := w.Tx.AllStockpiles()
	w.must(err)
	for _, p := range piles {
		if p.Amount < 0 {
			w.t.Fatalf("step %d (%s): the pile at (%d, %d) has %d of item %d", step, action, p.X, p.Y, p.Amount, p.ItemID)
		}
	}
	for _, id := range []int{1, 2} {
		u := w.reload(id)
		if u.HP < 0 {
			w.t.Fatalf("step %d (%s): %s has %d hp", step, action, u.Name, u.HP)
		}
	}
	// A message is stored as HTML, so player text in one must be escaped.
	if !strings.ContainsAny(text, "<>") {
		return
	}
	var all []store.Message
	chats, err := w.Tx.ChatMessages(1000)
	w.must(err)
	all = append(all, chats...)
	for x := 3; x <= 7; x++ {
		for y := 7; y <= 11; y++ {
			for z := 0; z <= 1; z++ {
				for _, id := range []int{1, 2} {
					heard, err := w.Tx.MessagesFor(x, y, z, id, time.Time{})
					w.must(err)
					all = append(all, heard...)
				}
			}
		}
	}
	for _, m := range all {
		if strings.Contains(m.Text, text) {
			w.t.Fatalf("step %d (%s): player text stored unescaped in message %d: %q", step, action, m.ID, m.Text)
		}
	}
}

// inWorldMemory is inWorld on a database in memory, which a fuzz target
// can afford to make for every input.
func inWorldMemory(t *testing.T, fn func(w *world)) {
	t.Helper()
	s, err := store.Open(store.Memory)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	if err := s.InitSchema(t.Context()); err != nil {
		t.Fatal(err)
	}
	update(t, s, func(tx *store.Tx) error {
		fn(&world{t: t, Turn: &Turn{Tx: tx, Data: loadData(t), Now: now, Rand: NewRand(1, 2)}})
		return nil
	})
}

// FuzzMarkov makes nonsense from any text: it must not fail, and every
// word it makes must be a word of the text.
func FuzzMarkov(f *testing.F) {
	f.Add("the mammoth walks by the river", uint8(5), uint8(50))
	f.Add("", uint8(1), uint8(1))
	f.Add("   \t\n ", uint8(0), uint8(0))
	f.Fuzz(func(t *testing.T, source string, paragraphs, words uint8) {
		words %= 100
		known := map[string]bool{}
		for _, w := range strings.Fields(source) {
			known[w] = true
		}
		for _, p := range Markov(NewRand(1, 2), source, int(paragraphs%10), int(words)) {
			for _, w := range strings.Fields(p) {
				if !known[w] {
					t.Fatalf("made the word %q, which is not in %q", w, source)
				}
			}
		}
	})
}
