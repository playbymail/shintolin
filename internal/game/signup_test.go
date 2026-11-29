// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/playbymail/shintolin/internal/data"
	"github.com/playbymail/shintolin/internal/store"
)

var now = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

func newStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if err := s.InitSchema(t.Context()); err != nil {
		t.Fatal(err)
	}
	return s
}

func loadData(t *testing.T) *data.Data {
	t.Helper()
	d, err := data.Load()
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func update(t *testing.T, s *store.Store, fn func(tx *store.Tx) error) {
	t.Helper()
	if err := s.Update(t.Context(), fn); err != nil {
		t.Fatal(err)
	}
}

func TestRandIsRepeatable(t *testing.T) {
	a, b := NewRand(1, 2), NewRand(1, 2)
	for range 100 {
		if x, y := a.IntN(1000), b.IntN(1000); x != y {
			t.Fatalf("same seeds gave %d and %d", x, y)
		}
	}
}

func TestSignupInTheWild(t *testing.T) {
	s, d, rng := newStore(t), loadData(t), NewRand(1, 2)
	update(t, s, func(tx *store.Tx) error {
		closed, err := tx.CreateSettlement("Closed", 500, 500, now)
		if err != nil {
			return err
		}
		// Asking for no settlement, a closed one, or one that does not
		// exist all start the player near the origin and homeless.
		asks := []int{0, closed, closed + 99}
		var xs, ys []int
		for i := range 200 {
			id, err := Signup(tx, d, rng, now, NewPlayer{
				Name: fmt.Sprintf("p%d", i), PasswordHash: "hash", Email: "p@example.com",
				SettlementID: asks[i%len(asks)],
			})
			if err != nil {
				return err
			}
			u, err := tx.UserByID(id)
			if err != nil {
				return err
			}
			acct, err := tx.AccountByID(id)
			if err != nil {
				return err
			}
			if acct.SettlementID != 0 || acct.Email != "p@example.com" || !acct.Joined.Equal(now) {
				t.Fatalf("account = %+v", *acct)
			}
			if u.Password != "hash" || u.Z != 0 {
				t.Fatalf("user = %+v", *u)
			}
			xs, ys = append(xs, u.X), append(ys, u.Y)
		}
		// rand(40) - 20 is -20..19, and 200 players reach both ends.
		for _, v := range [][]int{xs, ys} {
			if lo, hi := slices.Min(v), slices.Max(v); lo != -20 || hi != 19 {
				t.Errorf("coordinates span %d..%d, want -20..19", lo, hi)
			}
		}
		return nil
	})
}

func TestSignupInASettlement(t *testing.T) {
	s, d, rng := newStore(t), loadData(t), NewRand(3, 4)
	update(t, s, func(tx *store.Tx) error {
		home, err := tx.CreateSettlement("Dunmoor", 100, -50, now)
		if err != nil {
			return err
		}
		st, _ := tx.SettlementByID(home)
		st.AllowNewUsers = true
		if err := tx.UpdateSettlement(st); err != nil {
			return err
		}

		var xs, ys []int
		for i := range 100 {
			id, err := Signup(tx, d, rng, now, NewPlayer{Name: fmt.Sprintf("p%d", i), PasswordHash: "h", SettlementID: home})
			if err != nil {
				return err
			}
			u, _ := tx.UserByID(id)
			acct, _ := tx.AccountByID(id)
			if acct.SettlementID != home {
				t.Fatalf("settlement = %d, want %d", acct.SettlementID, home)
			}
			xs, ys = append(xs, u.X), append(ys, u.Y)
		}
		if lo, hi := slices.Min(xs), slices.Max(xs); lo != 98 || hi != 102 {
			t.Errorf("x spans %d..%d, want 98..102", lo, hi)
		}
		if lo, hi := slices.Min(ys), slices.Max(ys); lo != -52 || hi != -48 {
			t.Errorf("y spans %d..%d, want -52..-48", lo, hi)
		}
		return nil
	})
}

func TestSignupGivesNoobcakes(t *testing.T) {
	s, d, rng := newStore(t), loadData(t), NewRand(5, 6)
	update(t, s, func(tx *store.Tx) error {
		id, err := Signup(tx, d, rng, now, NewPlayer{Name: "Ug", PasswordHash: "h"})
		if err != nil {
			return err
		}
		inv, err := tx.Inventory(id)
		if err != nil {
			return err
		}
		want := []store.ItemAmount{{ItemID: d.Items.Key("noobcake").ID, Amount: 9}}
		if !slices.Equal(inv, want) {
			t.Errorf("inventory = %+v, want %+v", inv, want)
		}

		if _, err := Signup(tx, d, rng, now, NewPlayer{Name: "ug", PasswordHash: "h"}); !errors.Is(err, store.ErrNameTaken) {
			t.Errorf("second Ug = %v, want ErrNameTaken", err)
		}
		return nil
	})
}

func TestIPHit(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *store.Tx) error {
		id, err := tx.CreateUser(store.NewUser{Name: "Ug", Password: "h", Now: now})
		if err != nil {
			return err
		}
		u, _ := tx.UserByID(id)
		for want := 1; want <= 3; want++ {
			if got, err := IPHit(tx, u, "192.0.2.1"); err != nil || got != want {
				t.Errorf("IPHit = %d, %v; want %d", got, err, want)
			}
		}
		// A donor is not counted, and does not add to the address's total.
		u.Donated = true
		if got, err := IPHit(tx, u, "192.0.2.1"); err != nil || got != 0 {
			t.Errorf("donor IPHit = %d, %v; want 0", got, err)
		}
		u.Donated = false
		if got, _ := IPHit(tx, u, "192.0.2.1"); got != 4 {
			t.Errorf("IPHit after the donor's request = %d, want 4", got)
		}
		return nil
	})
	if OverIPLimit(MaxIPHits) || !OverIPLimit(MaxIPHits+1) {
		t.Error("the limit is 330 hits allowed, the 331st refused")
	}
}

// A new player starts on a tile they can walk off: never deep water or a
// cliff face, in the wild or beside a settlement.
func TestSignupStartsOnLand(t *testing.T) {
	s, d, rng := newStore(t), loadData(t), NewRand(5, 6)
	lake, cliff, grass := d.Terrains.Key("deep_lake").ID, d.Terrains.Key("low_cliff_face").ID, d.Terrains.Key("grassland").ID
	region := d.Regions.Key("Hermit_Lake").ID
	update(t, s, func(tx *store.Tx) error {
		// The starting square is lake and cliff but for a strip of grass.
		for x := -20; x < 20; x++ {
			for y := -20; y < 20; y++ {
				terrain := lake
				switch {
				case x >= 5 && x <= 9:
					terrain = grass
				case y%2 == 0:
					terrain = cliff
				}
				if err := tx.SetTile(store.Tile{X: x, Y: y, RegionID: region, HP: 3, Terrain: terrain}); err != nil {
					return err
				}
			}
		}
		// A settlement on the shore: grass to the east of its totem only.
		home, err := tx.CreateSettlement("Shore", 200, 200, now)
		if err != nil {
			return err
		}
		st, _ := tx.SettlementByID(home)
		st.AllowNewUsers = true
		if err := tx.UpdateSettlement(st); err != nil {
			return err
		}
		for x := 198; x <= 202; x++ {
			for y := 198; y <= 202; y++ {
				terrain := lake
				if x > 200 {
					terrain = grass
				}
				if err := tx.SetTile(store.Tile{X: x, Y: y, RegionID: region, HP: 3, Terrain: terrain}); err != nil {
					return err
				}
			}
		}

		for i := range 150 {
			id, err := Signup(tx, d, rng, now, NewPlayer{Name: fmt.Sprintf("w%d", i), PasswordHash: "h"})
			if err != nil {
				return err
			}
			u, _ := tx.UserByID(id)
			if u.X < 5 || u.X > 9 || u.Y < -20 || u.Y > 19 {
				t.Fatalf("player %d starts at %d,%d", i, u.X, u.Y)
			}
		}
		// A tile that is not on the map is wilderness, which will do.
		for at, want := range map[[2]int]bool{{900, 900}: true, {6, 0}: true, {0, 1}: false, {0, 2}: false} {
			if ok, err := canStartAt(tx, d, at[0], at[1]); err != nil || ok != want {
				t.Errorf("canStartAt%v = %v, %v", at, ok, err)
			}
		}
		for i := range 50 {
			id, err := Signup(tx, d, rng, now, NewPlayer{Name: fmt.Sprintf("s%d", i), PasswordHash: "h", SettlementID: home})
			if err != nil {
				return err
			}
			u, _ := tx.UserByID(id)
			if u.X < 201 || u.X > 202 || u.Y < 198 || u.Y > 202 {
				t.Fatalf("settler %d starts at %d,%d", i, u.X, u.Y)
			}
		}

		// Where there is no such tile the player starts all the same.
		for x := 201; x <= 202; x++ {
			for y := 198; y <= 202; y++ {
				if err := tx.SetTile(store.Tile{X: x, Y: y, RegionID: region, HP: 3, Terrain: lake}); err != nil {
					return err
				}
			}
		}
		id, err := Signup(tx, d, rng, now, NewPlayer{Name: "wet", PasswordHash: "h", SettlementID: home})
		if err != nil {
			return err
		}
		if u, _ := tx.UserByID(id); u.X < 198 || u.X > 202 || u.Y < 198 || u.Y > 202 {
			t.Errorf("the last settler starts at %d,%d", u.X, u.Y)
		}
		return nil
	})
}

// On tiles any player can enter, the dice fall as they always did.
func TestSignupThrowsTheSameDice(t *testing.T) {
	s, d := newStore(t), loadData(t)
	update(t, s, func(tx *store.Tx) error {
		rng, same := NewRand(9, 9), NewRand(9, 9)
		for i := range 20 {
			id, err := Signup(tx, d, rng, now, NewPlayer{Name: fmt.Sprintf("p%d", i), PasswordHash: "h"})
			if err != nil {
				return err
			}
			u, _ := tx.UserByID(id)
			if x, y := same.IntN(40)-20, same.IntN(40)-20; u.X != x || u.Y != y {
				t.Fatalf("player %d starts at %d,%d, want %d,%d", i, u.X, u.Y, x, y)
			}
		}
		return nil
	})
}
