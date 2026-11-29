// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"errors"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/playbymail/shintolin/internal/data"
	"zombiezen.com/go/sqlite"
)

// now is the fixed clock for these tests.
var now = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

// newStore returns a store on a new database in a temporary directory.
func newStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	if err := s.InitSchema(t.Context()); err != nil {
		t.Fatalf("InitSchema: %v", err)
	}
	return s
}

// update runs fn in a write transaction and fails the test on error.
func update(t *testing.T, s *Store, fn func(tx *Tx) error) {
	t.Helper()
	if err := s.Update(t.Context(), fn); err != nil {
		t.Fatalf("Update: %v", err)
	}
}

// addUser creates a user with the given name and returns the id.
func addUser(t *testing.T, tx *Tx, name string) int {
	t.Helper()
	id, err := tx.CreateUser(NewUser{Name: name, Password: "hash", Now: now})
	if err != nil {
		t.Fatalf("CreateUser(%s): %v", name, err)
	}
	return id
}

func TestInitSchema(t *testing.T) {
	s := newStore(t)
	// Applying the schema again must change nothing and not fail.
	update(t, s, func(tx *Tx) error {
		addUser(t, tx, "Ug")
		return nil
	})
	if err := s.InitSchema(t.Context()); err != nil {
		t.Fatalf("second InitSchema: %v", err)
	}

	want := []string{"accounts", "animals", "grid", "inventories", "ips", "messages",
		"sessions", "settlements", "skills", "stockpiles", "ticks", "users", "writings"}
	var got []string
	err := s.View(t.Context(), func(tx *Tx) error {
		if _, err := tx.UserByName("Ug"); err != nil {
			t.Errorf("user did not survive a second InitSchema: %v", err)
		}
		return tx.query(`SELECT name FROM sqlite_schema
			WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name`,
			func(stmt *sqlite.Stmt) error {
				got = append(got, stmt.ColumnText(0))
				return nil
			})
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, want) {
		t.Errorf("tables = %v\nwant     %v", got, want)
	}
}

func TestBackup(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		addUser(t, tx, "Ug")
		return nil
	})

	path := filepath.Join(t.TempDir(), "backup.db")
	if err := s.Backup(t.Context(), path); err != nil {
		t.Fatalf("Backup: %v", err)
	}

	// The copy is a database of its own, with the rows of the original.
	b, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	err = b.View(t.Context(), func(tx *Tx) error {
		_, err := tx.UserByName("Ug")
		return err
	})
	if err != nil {
		t.Errorf("UserByName in the backup: %v", err)
	}

	// A second backup to the same file is refused, and leaves it whole.
	if err := s.Backup(t.Context(), path); err == nil {
		t.Error("Backup over an existing backup succeeded")
	}
	if err := s.Backup(t.Context(), filepath.Join(t.TempDir(), "missing", "b.db")); err == nil {
		t.Error("Backup into a directory that does not exist succeeded")
	}
}

func TestUpdateRollsBack(t *testing.T) {
	s := newStore(t)
	boom := errors.New("boom")

	err := s.Update(t.Context(), func(tx *Tx) error {
		addUser(t, tx, "Ug")
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("Update error = %v, want boom", err)
	}

	func() {
		defer func() {
			if recover() == nil {
				t.Error("panic did not propagate")
			}
		}()
		_ = s.Update(t.Context(), func(tx *Tx) error {
			addUser(t, tx, "Og")
			panic("boom")
		})
	}()

	// Neither user was kept, and the store still works after the panic.
	update(t, s, func(tx *Tx) error {
		for _, name := range []string{"Ug", "Og"} {
			if _, err := tx.UserByName(name); !errors.Is(err, ErrNotFound) {
				t.Errorf("UserByName(%s) = %v, want ErrNotFound", name, err)
			}
		}
		return nil
	})
}

// Writers queue; none is lost and none sees another's half-done work.
func TestUpdateSerialises(t *testing.T) {
	s := newStore(t)
	const writers = 20
	var wg sync.WaitGroup
	for range writers {
		wg.Go(func() {
			err := s.Update(t.Context(), func(tx *Tx) error {
				_, err := tx.IPHit("192.0.2.1", 0)
				return err
			})
			if err != nil {
				t.Errorf("Update: %v", err)
			}
		})
	}
	wg.Wait()
	update(t, s, func(tx *Tx) error {
		hits, err := tx.IPHit("192.0.2.1", 0)
		if err != nil {
			return err
		}
		if hits != writers+1 {
			t.Errorf("hits = %d, want %d", hits, writers+1)
		}
		return nil
	})
}

func TestCreateUser(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		id, err := tx.CreateUser(NewUser{
			Name: "Ug", Password: "hash", Email: "ug@example.com",
			X: 4, Y: -7, SettlementID: 22, Now: now,
		})
		if err != nil {
			return err
		}

		got, err := tx.UserByID(id)
		if err != nil {
			return err
		}
		want := User{
			ID: id, Name: "Ug", Password: "hash", Active: true, X: 4, Y: -7,
			HP: 50, MaxHP: 50, APTenths: 1000, Hunger: 9, LastAction: now,
		}
		if *got != want {
			t.Errorf("user = %+v\nwant   %+v", *got, want)
		}

		acct, err := tx.AccountByID(id)
		if err != nil {
			return err
		}
		wantAcct := Account{
			ID: id, Email: "ug@example.com", Joined: now, LastRevive: now,
			Frags: 1, SettlementID: 22,
		}
		if *acct != wantAcct {
			t.Errorf("account = %+v\nwant      %+v", *acct, wantAcct)
		}

		// Names are unique without regard to case, as in MySQL.
		if _, err := tx.CreateUser(NewUser{Name: "UG", Password: "x", Now: now}); !errors.Is(err, ErrNameTaken) {
			t.Errorf("CreateUser(UG) = %v, want ErrNameTaken", err)
		}
		if byName, err := tx.UserByName("ug"); err != nil || byName.ID != id {
			t.Errorf("UserByName(ug) = %v, %v", byName, err)
		}

		if _, err := tx.UserByID(id + 1); !errors.Is(err, ErrNotFound) {
			t.Errorf("UserByID(missing) = %v, want ErrNotFound", err)
		}
		if _, err := tx.AccountByID(id + 1); !errors.Is(err, ErrNotFound) {
			t.Errorf("AccountByID(missing) = %v, want ErrNotFound", err)
		}
		return nil
	})
}

func TestUsersAt(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		a := addUser(t, tx, "A") // at 0,0,0
		b := addUser(t, tx, "B")
		c := addUser(t, tx, "C")
		d := addUser(t, tx, "D")
		for _, q := range []struct {
			sql string
			id  int
		}{
			{"UPDATE users SET z = 1 WHERE id = ?", c},      // indoors
			{"UPDATE users SET active = 0 WHERE id = ?", d}, // asleep
		} {
			if err := tx.exec(q.sql, q.id); err != nil {
				return err
			}
		}
		users, err := tx.UsersAt(0, 0, 0)
		if err != nil {
			return err
		}
		var ids []int
		for _, u := range users {
			ids = append(ids, u.ID)
		}
		if !slices.Equal(ids, []int{a, b}) {
			t.Errorf("UsersAt = %v, want %v", ids, []int{a, b})
		}
		return nil
	})
}

func TestChangeAP(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		id := addUser(t, tx, "Ug") // starts with 100.0 AP
		for _, step := range []struct {
			name         string
			change       int
			wantChange   int
			wantAPTenths int
		}{
			{"say costs 0.2", -2, -2, 998},
			{"nothing", 0, 0, 998},
			{"recovery stops at the maximum", 30, 2, 1000},
			{"a big action", -1500, -1500, -500},
			{"debt stops at minus the maximum", -700, -500, -1000},
			{"recovery from debt", 35, 35, -965},
		} {
			got, err := tx.ChangeAP(id, step.change)
			if err != nil {
				return err
			}
			u, err := tx.UserByID(id)
			if err != nil {
				return err
			}
			if got != step.wantChange || u.APTenths != step.wantAPTenths {
				t.Errorf("%s: ChangeAP(%d) = %d leaving %d; want %d leaving %d",
					step.name, step.change, got, u.APTenths, step.wantChange, step.wantAPTenths)
			}
		}

		// admin.cgi set AP to 999. The next recovery pulls it back to the
		// maximum, as mysql_bounded_update did.
		if err := tx.exec("UPDATE users SET ap_tenths = 9990 WHERE id = ?", id); err != nil {
			return err
		}
		if got, err := tx.ChangeAP(id, 30); err != nil || got != -8990 {
			t.Errorf("ChangeAP above the maximum = %d, %v; want -8990", got, err)
		}

		if _, err := tx.ChangeAP(id+1, -10); !errors.Is(err, ErrNotFound) {
			t.Errorf("ChangeAP(missing) = %v, want ErrNotFound", err)
		}
		return nil
	})
}

func TestXP(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		id := addUser(t, tx, "Ug")
		check := func(name string, got int, err error, want int) {
			t.Helper()
			if err != nil || got != want {
				t.Errorf("%s = %d, %v; want %d", name, got, err, want)
			}
		}
		got, err := tx.GiveXP(id, data.XPWander, 990)
		check("GiveXP(990)", got, err, 990)
		got, err = tx.GiveXP(id, data.XPWander, 25)
		check("GiveXP(25) near the cap", got, err, 10)
		got, err = tx.GiveXP(id, data.XPCraft, -7) // the sign is ignored
		check("GiveXP(-7)", got, err, 7)
		got, err = tx.SpendXP(id, data.XPCraft, 5)
		check("SpendXP(5)", got, err, 5)
		got, err = tx.SpendXP(id, data.XPCraft, 5)
		check("SpendXP(5) with 2 left", got, err, 2)
		got, err = tx.GiveXP(id, data.XPHerbal, 3)
		check("GiveXP(herbal)", got, err, 3)
		got, err = tx.GiveXP(id, data.XPWarrior, 4)
		check("GiveXP(warrior)", got, err, 4)

		u, err := tx.UserByID(id)
		if err != nil {
			return err
		}
		if u.WanderXP != 1000 || u.CraftXP != 0 || u.HerbalXP != 3 || u.WarriorXP != 4 {
			t.Errorf("xp = wander %d, craft %d, herbal %d, warrior %d",
				u.WanderXP, u.CraftXP, u.HerbalXP, u.WarriorXP)
		}

		if _, err := tx.GiveXP(id, "combat", 1); !errors.Is(err, ErrBadColumn) {
			t.Errorf("GiveXP(combat) = %v, want ErrBadColumn", err)
		}
		if _, err := tx.SpendXP(id, "", 1); !errors.Is(err, ErrBadColumn) {
			t.Errorf("SpendXP(\"\") = %v, want ErrBadColumn", err)
		}
		return nil
	})
}

func TestChangeStats(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		id := addUser(t, tx, "Ug") // 50 hp, 50 maxhp, hunger 9, 1 frag
		for _, step := range []struct {
			name string
			do   func() (int, error)
			want int
		}{
			{"hunger damage", func() (int, error) { return tx.ChangeUserStat(id, UserHP, -3, 0) }, -3},
			{"heal to maxhp", func() (int, error) { return tx.ChangeUserStat(id, UserHP, 10, 50) }, 3},
			{"starving lowers maxhp", func() (int, error) { return tx.ChangeUserStat(id, UserMaxHP, -40, 25) }, -25},
			{"eat", func() (int, error) { return tx.ChangeUserStat(id, UserHunger, 1, data.MaxHunger) }, 1},
			{"kill", func() (int, error) { return tx.ChangeAccountStat(id, AccountKills, 1) }, 1},
			{"gain frags", func() (int, error) { return tx.ChangeAccountStat(id, AccountFrags, 4) }, 4},
			{"lose more frags than held", func() (int, error) { return tx.ChangeAccountStat(id, AccountFrags, -9) }, -5},
		} {
			if got, err := step.do(); err != nil || got != step.want {
				t.Errorf("%s = %d, %v; want %d", step.name, got, err, step.want)
			}
		}
		u, err := tx.UserByID(id)
		if err != nil {
			return err
		}
		a, err := tx.AccountByID(id)
		if err != nil {
			return err
		}
		if u.HP != 50 || u.MaxHP != 25 || u.Hunger != 10 || a.Kills != 1 || a.Frags != 0 {
			t.Errorf("hp %d, maxhp %d, hunger %d, kills %d, frags %d",
				u.HP, u.MaxHP, u.Hunger, a.Kills, a.Frags)
		}

		// A column name can never come from outside the allowed set.
		if _, err := tx.ChangeUserStat(id, "password", 1, 9); !errors.Is(err, ErrBadColumn) {
			t.Errorf("ChangeUserStat(password) = %v, want ErrBadColumn", err)
		}
		if _, err := tx.ChangeAccountStat(id, "vote", 1); !errors.Is(err, ErrBadColumn) {
			t.Errorf("ChangeAccountStat(vote) = %v, want ErrBadColumn", err)
		}
		return nil
	})
}

func TestSkills(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		id := addUser(t, tx, "Ug")
		other := addUser(t, tx, "Og")
		for _, skill := range []int{17, 3, 17} { // buying twice is harmless
			if err := tx.AddSkill(id, skill); err != nil {
				return err
			}
		}
		ids, err := tx.SkillIDs(id)
		if err != nil {
			return err
		}
		if !slices.Equal(ids, []int{3, 17}) {
			t.Errorf("SkillIDs = %v", ids)
		}
		if has, err := tx.HasSkill(id, 17); err != nil || !has {
			t.Errorf("HasSkill(17) = %v, %v", has, err)
		}
		if has, err := tx.HasSkill(other, 17); err != nil || has {
			t.Errorf("HasSkill for another user = %v, %v", has, err)
		}
		if err := tx.RemoveSkill(id, 17); err != nil {
			return err
		}
		if has, err := tx.HasSkill(id, 17); err != nil || has {
			t.Errorf("HasSkill after RemoveSkill = %v, %v", has, err)
		}
		return nil
	})
}

func TestTiles(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		// An unknown tile reads as wilderness.
		got, err := tx.Tile(5, -5)
		if err != nil {
			return err
		}
		if want := (Tile{X: 5, Y: -5, RegionID: 3, HP: 3, Terrain: 3}); got != want {
			t.Errorf("unknown tile = %+v, want %+v", got, want)
		}

		// Updating it does nothing; it does not create the row.
		got.Terrain = 1
		if err := tx.UpdateTile(got); !errors.Is(err, ErrNotFound) {
			t.Errorf("UpdateTile(unknown) = %v, want ErrNotFound", err)
		}
		if _, err := tx.ChangeTileStat(5, -5, TileHP, -1, 0); !errors.Is(err, ErrNotFound) {
			t.Errorf("ChangeTileStat(unknown) = %v, want ErrNotFound", err)
		}
		if again, _ := tx.Tile(5, -5); again.Exists {
			t.Error("an update created the tile")
		}

		forest := Tile{X: 5, Y: -5, RegionID: 2, HP: 3, Terrain: 2, Exists: true}
		if err := tx.SetTile(forest); err != nil {
			return err
		}
		if got, _ := tx.Tile(5, -5); got != forest {
			t.Errorf("after SetTile = %+v, want %+v", got, forest)
		}

		// SetTile on an existing tile replaces it.
		forest.BuildingID, forest.BuildingHP = 1, 30
		if err := tx.SetTile(forest); err != nil {
			return err
		}
		forest.Terrain = 6
		if err := tx.UpdateTile(forest); err != nil {
			return err
		}
		if got, _ := tx.Tile(5, -5); got != forest {
			t.Errorf("after UpdateTile = %+v, want %+v", got, forest)
		}

		for _, step := range []struct {
			column              string
			change, bound, want int
		}{
			{TileHP, -1, 0, -1},
			{TileHP, -5, 0, -2},
			{TileHP, 1, 3, 1},
			{TileBuildingHP, 10, 30, 0},
			{TileBuildingHP, -12, 0, -12},
		} {
			got, err := tx.ChangeTileStat(5, -5, step.column, step.change, step.bound)
			if err != nil || got != step.want {
				t.Errorf("ChangeTileStat(%s, %d, %d) = %d, %v; want %d",
					step.column, step.change, step.bound, got, err, step.want)
			}
		}
		if got, _ := tx.Tile(5, -5); got.HP != 1 || got.BuildingHP != 18 {
			t.Errorf("hp %d, building hp %d; want 1, 18", got.HP, got.BuildingHP)
		}
		if _, err := tx.ChangeTileStat(5, -5, "terrain", 1, 9); !errors.Is(err, ErrBadColumn) {
			t.Errorf("ChangeTileStat(terrain) = %v, want ErrBadColumn", err)
		}
		return nil
	})
}

func TestTilesInRect(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		for _, p := range [][2]int{{-1, -1}, {0, 0}, {1, 0}, {2, 2}, {0, 3}} {
			if err := tx.SetTile(Tile{X: p[0], Y: p[1], RegionID: 1, HP: 3, Terrain: 1}); err != nil {
				return err
			}
		}
		coords := func(tiles []Tile) (out [][2]int) {
			for _, tile := range tiles {
				out = append(out, [2]int{tile.X, tile.Y})
			}
			return out
		}
		tiles, err := tx.TilesInRect(0, 0, 2, 2)
		if err != nil {
			return err
		}
		if got, want := coords(tiles), [][2]int{{0, 0}, {1, 0}, {2, 2}}; !slices.Equal(got, want) {
			t.Errorf("TilesInRect = %v, want %v", got, want)
		}
		all, err := tx.AllTiles()
		if err != nil {
			return err
		}
		if got, want := coords(all), [][2]int{{-1, -1}, {0, 0}, {1, 0}, {2, 2}, {0, 3}}; !slices.Equal(got, want) {
			t.Errorf("AllTiles = %v, want %v", got, want)
		}
		return nil
	})
}

func TestWritings(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		if got, err := tx.Writing(1, 2, 0); err != nil || got != "" {
			t.Errorf("Writing on a blank wall = %q, %v", got, err)
		}
		for _, w := range []struct {
			z    int
			text string
		}{{0, "keep out"}, {1, "home"}, {0, "welcome"}} {
			if err := tx.SetWriting(1, 2, w.z, w.text); err != nil {
				return err
			}
		}
		if got, _ := tx.Writing(1, 2, 0); got != "welcome" {
			t.Errorf("outside = %q, want welcome", got)
		}
		if got, _ := tx.Writing(1, 2, 1); got != "home" {
			t.Errorf("inside = %q, want home", got)
		}
		if err := tx.DeleteWritings(1, 2); err != nil {
			return err
		}
		for z := range 2 {
			if got, _ := tx.Writing(1, 2, z); got != "" {
				t.Errorf("floor %d after DeleteWritings = %q", z, got)
			}
		}
		return nil
	})
}

// The steps are the cases of mysql_change_inv, run against a user's
// inventory and against a stockpile, which share the logic.
func TestChangeItems(t *testing.T) {
	const stick, stone = 1, 2
	steps := []struct {
		name         string
		item, change int
		want, total  int
	}{
		{"take from nothing", stick, -3, 0, 0},
		{"first gain", stick, 5, 5, 5},
		{"gain more", stick, 4, 4, 9},
		{"no change", stick, 0, 0, 9},
		{"take some", stick, -2, -2, 7},
		{"take more than held", stick, -10, -7, 0},
		{"gain after reaching zero", stick, 3, 3, 3},
		{"gain up to the limit", stick, data.MaxItems, data.MaxItems - 3, data.MaxItems},
		{"first gain over the limit", stone, data.MaxItems + 50, data.MaxItems, data.MaxItems},
	}

	t.Run("inventory", func(t *testing.T) {
		s := newStore(t)
		update(t, s, func(tx *Tx) error {
			id := addUser(t, tx, "Ug")
			for _, step := range steps {
				got, err := tx.ChangeInventory(id, step.item, step.change)
				if err != nil {
					return err
				}
				total, err := tx.InventoryAmount(id, step.item)
				if err != nil {
					return err
				}
				if got != step.want || total != step.total {
					t.Errorf("%s: change %d gave %d leaving %d; want %d leaving %d",
						step.name, step.change, got, total, step.want, step.total)
				}
			}
			return nil
		})
	})

	t.Run("stockpile", func(t *testing.T) {
		s := newStore(t)
		update(t, s, func(tx *Tx) error {
			for _, step := range steps {
				got, err := tx.ChangeStockpile(3, 4, step.item, step.change)
				if err != nil {
					return err
				}
				total, err := tx.StockpileAmount(3, 4, step.item)
				if err != nil {
					return err
				}
				if got != step.want || total != step.total {
					t.Errorf("%s: change %d gave %d leaving %d; want %d leaving %d",
						step.name, step.change, got, total, step.want, step.total)
				}
			}
			return nil
		})
	})
}

func TestInventoryListing(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		id := addUser(t, tx, "Ug")
		other := addUser(t, tx, "Og")
		for _, c := range []struct{ user, item, change int }{
			{id, 15, 2}, {id, 1, 7}, {id, 6, 3}, {id, 6, -3}, {other, 2, 9},
		} {
			if _, err := tx.ChangeInventory(c.user, c.item, c.change); err != nil {
				return err
			}
		}
		// Item 6 dropped to zero: its row stays but is not listed.
		inv, err := tx.Inventory(id)
		if err != nil {
			return err
		}
		if want := []ItemAmount{{1, 7}, {15, 2}}; !slices.Equal(inv, want) {
			t.Errorf("Inventory = %v, want %v", inv, want)
		}

		for _, c := range []struct{ x, y, item, change int }{
			{0, 0, 23, 4}, {0, 0, 2, 1}, {0, 0, 9, 1}, {0, 0, 9, -1}, {0, 1, 2, 5},
		} {
			if _, err := tx.ChangeStockpile(c.x, c.y, c.item, c.change); err != nil {
				return err
			}
		}
		pile, err := tx.Stockpile(0, 0)
		if err != nil {
			return err
		}
		if want := []ItemAmount{{2, 1}, {23, 4}}; !slices.Equal(pile, want) {
			t.Errorf("Stockpile = %v, want %v", pile, want)
		}
		return nil
	})
}

// The schema refuses a negative amount, so a clamp that is ever missed
// fails loudly instead of storing bad data.
func TestNegativeAmountRejected(t *testing.T) {
	s := newStore(t)
	err := s.Update(t.Context(), func(tx *Tx) error {
		return tx.exec("INSERT INTO inventories (user_id, item_id, amount) VALUES (1, 1, -1)")
	})
	if err == nil {
		t.Error("a negative amount was stored")
	}
}

func TestAnimals(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		deer, err := tx.InsertAnimal(Animal{TypeID: 1, X: 3, Y: 4, HP: 30})
		if err != nil {
			return err
		}
		wolf, err := tx.InsertAnimal(Animal{TypeID: 3, X: 3, Y: 4, HP: 50})
		if err != nil {
			return err
		}
		if _, err := tx.InsertAnimal(Animal{TypeID: 2, X: 9, Y: 9, HP: 20}); err != nil {
			return err
		}

		here, err := tx.AnimalsAt(3, 4)
		if err != nil {
			return err
		}
		want := []Animal{{ID: deer, TypeID: 1, X: 3, Y: 4, HP: 30}, {ID: wolf, TypeID: 3, X: 3, Y: 4, HP: 50}}
		if !slices.Equal(here, want) {
			t.Errorf("AnimalsAt = %+v\nwant       %+v", here, want)
		}
		if all, err := tx.AllAnimals(); err != nil || len(all) != 3 {
			t.Errorf("AllAnimals = %d animals, %v; want 3", len(all), err)
		}

		moved := want[0]
		moved.X, moved.HP = 4, 22
		if err := tx.UpdateAnimal(moved); err != nil {
			return err
		}
		if got, err := tx.AnimalByID(deer); err != nil || got != moved {
			t.Errorf("AnimalByID = %+v, %v; want %+v", got, err, moved)
		}

		if err := tx.DeleteAnimal(wolf); err != nil {
			return err
		}
		if _, err := tx.AnimalByID(wolf); !errors.Is(err, ErrNotFound) {
			t.Errorf("AnimalByID(deleted) = %v, want ErrNotFound", err)
		}
		if err := tx.UpdateAnimal(Animal{ID: wolf}); !errors.Is(err, ErrNotFound) {
			t.Errorf("UpdateAnimal(deleted) = %v, want ErrNotFound", err)
		}
		if err := tx.DeleteAnimal(wolf); err != nil {
			t.Errorf("DeleteAnimal twice: %v", err)
		}

		// Delete the newest animal: its id must not be given out again.
		last, err := tx.InsertAnimal(Animal{TypeID: 4, HP: 10})
		if err != nil {
			return err
		}
		if err := tx.DeleteAnimal(last); err != nil {
			return err
		}
		next, err := tx.InsertAnimal(Animal{TypeID: 4, HP: 10})
		if err != nil {
			return err
		}
		if next <= last {
			t.Errorf("animal id %d was reused or went backwards (next %d)", last, next)
		}
		return nil
	})
}

func TestPutMessage(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		ug, err := tx.CreateUser(NewUser{Name: "Ug", Password: "h", X: 7, Y: -2, Now: now})
		if err != nil {
			return err
		}
		if err := tx.exec("UPDATE users SET z = 1 WHERE id = ?", ug); err != nil {
			return err
		}

		// A message goes where its speaker stands.
		if _, err := tx.PutMessage(MsgTalk, "hello", ug, 0, now); err != nil {
			return err
		}
		// With no speaker, or one who does not exist, it goes to the origin.
		if _, err := tx.PutMessage(MsgAction, "you starve", 0, ug, now); err != nil {
			return err
		}
		if _, err := tx.PutMessage(MsgAction, "ghost", 999, ug, now); err != nil {
			return err
		}

		got, err := tx.messages("SELECT " + messageColumns + " FROM messages ORDER BY id")
		if err != nil {
			return err
		}
		want := []Message{
			{ID: 1, Type: MsgTalk, Text: "hello", SpeakerID: ug, X: 7, Y: -2, Z: 1, Time: now},
			{ID: 2, Type: MsgAction, Text: "you starve", TargetID: ug, Time: now},
			{ID: 3, Type: MsgAction, Text: "ghost", TargetID: ug, Time: now},
		}
		if !slices.Equal(got, want) {
			t.Errorf("messages = %+v\nwant       %+v", got, want)
		}

		if _, err := tx.InsertMessage(Message{Type: "telepathy", Text: "x", Time: now}); err == nil {
			t.Error("an unknown message type was stored")
		}
		return nil
	})
}

func TestMessagesFor(t *testing.T) {
	s := newStore(t)
	const viewer, other = 1, 2
	// The viewer is at (0, 0) on floor 0 and last acted at now.
	type msg struct {
		Message
		seen bool
	}
	at := func(typ, text string, x, y, z int, age time.Duration, seen bool) msg {
		return msg{Message{Type: typ, Text: text, SpeakerID: other, X: x, Y: y, Z: z, Time: now.Add(-age)}, seen}
	}
	msgs := []msg{
		at(MsgTalk, "talk here", 0, 0, 0, 0, true),
		at(MsgWhisper, "whisper here", 0, 0, 0, 30*time.Second, true),
		at(MsgSlashMe, "emote here", 0, 0, 0, 59*time.Second, true),
		at(MsgGame, "game here", 0, 0, 0, 0, true),
		at(MsgTalk, "talk a minute old", 0, 0, 0, time.Minute, false),
		at(MsgTalk, "talk later", 0, 0, 0, -time.Hour, true),
		at(MsgTalk, "talk indoors", 0, 0, 1, 0, false),
		at(MsgTalk, "talk next door", 1, 0, 0, 0, false),
		at(MsgShout, "shout indoors", 0, 0, 1, 0, true),
		at(MsgDistant, "distant shout", 0, 0, 0, 0, true),
		at(MsgShout, "shout next door", 1, 0, 0, 0, false),
		at(MsgShout, "old shout", 0, 0, 0, 2*time.Minute, false),
		at(MsgPersistent, "built a hut", 0, 0, 0, 23*time.Hour, true),
		at(MsgPersistent, "built a hut long ago", 0, 0, 0, 24*time.Hour, false),
		at(MsgPersistent, "built indoors", 0, 0, 1, time.Hour, false),
		at(MsgChat, "chat", 0, 0, 0, 0, false),
		at(MsgReply, "reply", 0, 0, 0, 0, false),
		at(MsgAction, "action at nobody", 0, 0, 0, 0, false),
	}
	// Actions are seen by their target, wherever they happened.
	hit := at(MsgAction, "hit the viewer from afar", 9, 9, 1, 0, true)
	hit.TargetID = viewer
	oldHit := at(MsgAction, "hit the viewer long ago", 0, 0, 0, time.Hour, false)
	oldHit.TargetID = viewer
	missed := at(MsgAction, "hit someone else", 0, 0, 0, 0, false)
	missed.TargetID = other
	msgs = append(msgs, hit, oldHit, missed)

	update(t, s, func(tx *Tx) error {
		want := make(map[string]bool)
		for _, m := range msgs {
			if _, err := tx.InsertMessage(m.Message); err != nil {
				return err
			}
			if m.seen {
				want[m.Text] = true
			}
		}
		got, err := tx.MessagesFor(0, 0, 0, viewer, now)
		if err != nil {
			return err
		}
		for _, m := range got {
			if !want[m.Text] {
				t.Errorf("shown but should not be: %q", m.Text)
			}
			delete(want, m.Text)
		}
		for text := range want {
			t.Errorf("not shown but should be: %q", text)
		}
		if !slices.IsSortedFunc(got, func(a, b Message) int { return a.Time.Compare(b.Time) }) {
			t.Error("messages are not oldest first")
		}
		return nil
	})
}

func TestChatMessages(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		for i, m := range []Message{
			{Type: MsgChat, Text: "first", SpeakerID: 1},
			{Type: MsgChat, Text: "second", SpeakerID: 2},
			{Type: MsgTalk, Text: "not chat", SpeakerID: 1},
			{Type: MsgChat, Text: "no speaker"},
			{Type: MsgChat, Text: "third", SpeakerID: 1},
		} {
			m.Time = now.Add(time.Duration(i) * time.Minute)
			if _, err := tx.InsertMessage(m); err != nil {
				return err
			}
		}
		got, err := tx.ChatMessages(2)
		if err != nil {
			return err
		}
		if len(got) != 2 || got[0].Text != "third" || got[1].Text != "second" {
			t.Errorf("ChatMessages(2) = %+v", got)
		}
		return nil
	})
}

func TestSettlements(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		id, err := tx.CreateSettlement("Dunmoor", 10, 20, now)
		if err != nil {
			return err
		}
		got, err := tx.SettlementByID(id)
		if err != nil {
			return err
		}
		want := Settlement{ID: id, Name: "Dunmoor", X: 10, Y: 20, Founded: now, Type: "village", Title: "Leader"}
		if *got != want {
			t.Errorf("settlement = %+v\nwant         %+v", *got, want)
		}

		if _, err := tx.CreateSettlement("DUNMOOR", 0, 0, now); !errors.Is(err, ErrNameTaken) {
			t.Errorf("CreateSettlement(DUNMOOR) = %v, want ErrNameTaken", err)
		}
		if byName, err := tx.SettlementByName("dunmoor"); err != nil || byName.ID != id {
			t.Errorf("SettlementByName = %v, %v", byName, err)
		}
		if _, err := tx.SettlementByID(id + 1); !errors.Is(err, ErrNotFound) {
			t.Errorf("SettlementByID(missing) = %v, want ErrNotFound", err)
		}

		got.Motto, got.LeaderID, got.AllowNewUsers, got.Title = "Onward", 7, true, "Chief"
		if err := tx.UpdateSettlement(got); err != nil {
			return err
		}
		if again, _ := tx.SettlementByID(id); *again != *got {
			t.Errorf("after UpdateSettlement = %+v\nwant                    %+v", *again, *got)
		}
		if err := tx.UpdateSettlement(&Settlement{ID: id + 1, Name: "x", Type: "village"}); !errors.Is(err, ErrNotFound) {
			t.Errorf("UpdateSettlement(missing) = %v, want ErrNotFound", err)
		}

		far, err := tx.CreateSettlement("Farholm", 50, 50, now)
		if err != nil {
			return err
		}
		near, err := tx.SettlementsInRect(8, 18, 12, 22)
		if err != nil {
			return err
		}
		if len(near) != 1 || near[0].ID != id {
			t.Errorf("SettlementsInRect = %+v", near)
		}
		if all, err := tx.AllSettlements(); err != nil || len(all) != 2 || all[1].ID != far {
			t.Errorf("AllSettlements = %+v, %v", all, err)
		}
		return nil
	})
}

func TestInhabitantsAndDeleteSettlement(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		id, err := tx.CreateSettlement("Dunmoor", 0, 0, now)
		if err != nil {
			return err
		}
		member := func(name string, settlement int) int {
			uid, err := tx.CreateUser(NewUser{Name: name, Password: "h", SettlementID: settlement, Now: now})
			if err != nil {
				t.Fatalf("CreateUser: %v", err)
			}
			return uid
		}
		a := member("A", id)
		b := member("B", id)
		asleep := member("C", id)
		outsider := member("D", 0)
		if err := tx.exec("UPDATE users SET active = 0 WHERE id = ?", asleep); err != nil {
			return err
		}

		ids, err := tx.InhabitantIDs(id)
		if err != nil {
			return err
		}
		if !slices.Equal(ids, []int{a, b}) {
			t.Errorf("InhabitantIDs = %v, want %v", ids, []int{a, b})
		}

		if err := tx.DeleteSettlement(id); err != nil {
			return err
		}
		if _, err := tx.SettlementByID(id); !errors.Is(err, ErrNotFound) {
			t.Errorf("settlement survived: %v", err)
		}
		for _, uid := range []int{a, b, asleep, outsider} {
			acct, err := tx.AccountByID(uid)
			if err != nil {
				return err
			}
			if acct.SettlementID != 0 {
				t.Errorf("user %d still belongs to settlement %d", uid, acct.SettlementID)
			}
		}
		return nil
	})
}

func TestIPHits(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		const v6 = "2001:db8:85a3:8d3:1319:8a2e:370:7348" // longer than varchar(14)
		for i, ip := range []string{v6, v6, "192.0.2.1", v6} {
			want := []int{1, 2, 1, 3}[i]
			if got, err := tx.IPHit(ip, 5); err != nil || got != want {
				t.Errorf("IPHit(%s) #%d = %d, %v; want %d", ip, i, got, err, want)
			}
		}
		if err := tx.ResetIPHits(); err != nil {
			return err
		}
		if got, err := tx.IPHit(v6, 5); err != nil || got != 1 {
			t.Errorf("IPHit after reset = %d, %v; want 1", got, err)
		}
		return nil
	})
}

// A View sees a consistent snapshot and none of an Update's unfinished
// work.
func TestViewIsolation(t *testing.T) {
	s := newStore(t)
	entered, release := make(chan struct{}), make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		_ = s.Update(t.Context(), func(tx *Tx) error {
			addUser(t, tx, "Ug")
			close(entered)
			<-release
			return nil
		})
	})
	<-entered
	err := s.View(t.Context(), func(tx *Tx) error {
		if _, err := tx.UserByName("Ug"); !errors.Is(err, ErrNotFound) {
			t.Errorf("View saw uncommitted work: %v", err)
		}
		return nil
	})
	close(release)
	wg.Wait()
	if err != nil {
		t.Fatal(err)
	}
	err = s.View(t.Context(), func(tx *Tx) error {
		_, err := tx.UserByName("Ug")
		return err
	})
	if err != nil {
		t.Errorf("View after commit: %v", err)
	}
}

func TestSetPosition(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		id := addUser(t, tx, "Ug")
		if err := tx.SetPosition(id, 7, -3, 1); err != nil {
			return err
		}
		u, err := tx.UserByID(id)
		if err != nil {
			return err
		}
		if u.X != 7 || u.Y != -3 || u.Z != 1 {
			t.Errorf("position = %d,%d,%d; want 7,-3,1", u.X, u.Y, u.Z)
		}
		if err := tx.SetPosition(id+1, 0, 0, 0); !errors.Is(err, ErrNotFound) {
			t.Errorf("moving nobody = %v, want ErrNotFound", err)
		}
		return nil
	})
}

func TestSetLastAction(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		id := addUser(t, tx, "Ug")
		later := now.Add(90 * time.Minute)
		if err := tx.SetLastAction(id, later); err != nil {
			return err
		}
		u, err := tx.UserByID(id)
		if err != nil {
			return err
		}
		if !u.LastAction.Equal(later) {
			t.Errorf("last action = %v, want %v", u.LastAction, later)
		}
		return nil
	})
}

func TestSetHPLastReviveAndMoveUsersOutside(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		ug, og := addUser(t, tx, "Ug"), addUser(t, tx, "Og")
		if err := tx.SetHP(ug, 7); err != nil {
			return err
		}
		if err := tx.SetHP(99, 7); !errors.Is(err, ErrNotFound) {
			t.Errorf("SetHP of nobody: %v", err)
		}
		later := now.Add(48 * time.Hour)
		if err := tx.SetLastRevive(ug, later); err != nil {
			return err
		}
		if err := tx.SetPosition(ug, 3, 4, 1); err != nil {
			return err
		}
		if err := tx.SetPosition(og, 3, 5, 1); err != nil {
			return err
		}
		if err := tx.MoveUsersOutside(3, 4); err != nil {
			return err
		}
		u, err := tx.UserByID(ug)
		if err != nil {
			return err
		}
		a, err := tx.AccountByID(ug)
		if err != nil {
			return err
		}
		o, err := tx.UserByID(og)
		if err != nil {
			return err
		}
		if u.HP != 7 || u.Z != 0 || !a.LastRevive.Equal(later) || o.Z != 1 {
			t.Errorf("ug hp %d z %d revived %v; og z %d", u.HP, u.Z, a.LastRevive, o.Z)
		}
		return nil
	})
}

func TestSetSettlementAndVote(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		id, err := tx.CreateSettlement("Dunmoor", 0, 0, now)
		if err != nil {
			return err
		}
		a, err := tx.CreateUser(NewUser{Name: "A", Password: "h", Now: now})
		if err != nil {
			return err
		}
		b, err := tx.CreateUser(NewUser{Name: "B", Password: "h", Now: now})
		if err != nil {
			return err
		}
		if err := tx.SetSettlement(a, id); err != nil {
			return err
		}
		if err := tx.SetVote(a, b); err != nil {
			return err
		}
		acct, err := tx.AccountByID(a)
		if err != nil {
			return err
		}
		if acct.SettlementID != id || acct.Vote != b {
			t.Errorf("A: settlement %d, vote %d; want %d and %d", acct.SettlementID, acct.Vote, id, b)
		}
		if other, err := tx.AccountByID(b); err != nil || other.SettlementID != 0 || other.Vote != 0 {
			t.Errorf("B: %+v, %v", other, err)
		}
		// Leaving keeps the vote.
		if err := tx.SetSettlement(a, 0); err != nil {
			return err
		}
		if acct, err = tx.AccountByID(a); err != nil || acct.SettlementID != 0 || acct.Vote != b {
			t.Errorf("A after leaving: %+v, %v", acct, err)
		}
		if err := tx.SetSettlement(999, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("SetSettlement of nobody: %v", err)
		}
		if err := tx.SetVote(999, a); !errors.Is(err, ErrNotFound) {
			t.Errorf("SetVote of nobody: %v", err)
		}
		return nil
	})
}

func TestTileQueries(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		for _, tile := range []Tile{
			{X: 0, Y: 0, RegionID: 2, HP: 3, Terrain: 1},
			{X: 1, Y: 0, RegionID: 2, HP: 3, Terrain: 91, BuildingHP: 40},
			{X: 0, Y: 1, RegionID: 4, HP: 3, Terrain: 1, BuildingID: 5, BuildingHP: 9},
			{X: 1, Y: 1, RegionID: 4, HP: 3, Terrain: 2, BuildingID: 5, BuildingHP: 1},
		} {
			if err := tx.SetTile(tile); err != nil {
				return err
			}
		}
		at := func(tiles []Tile, err error) [][2]int {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
			var got [][2]int
			for _, tile := range tiles {
				if !tile.Exists {
					t.Errorf("tile %d,%d does not exist", tile.X, tile.Y)
				}
				got = append(got, [2]int{tile.X, tile.Y})
			}
			return got
		}
		for name, tc := range map[string]struct{ got, want [][2]int }{
			"building 5": {at(tx.TilesWithBuilding(5)), [][2]int{{0, 1}, {1, 1}}},
			"building 6": {at(tx.TilesWithBuilding(6)), nil},
			"terrain 1":  {at(tx.TilesWithTerrain(1)), [][2]int{{0, 0}, {0, 1}}},
			"terrain 91": {at(tx.TilesWithTerrain(91)), [][2]int{{1, 0}}},
			"region 4":   {at(tx.TilesInRegion(4)), [][2]int{{0, 1}, {1, 1}}},
			"region 3":   {at(tx.TilesInRegion(3)), nil},
		} {
			if !slices.Equal(tc.got, tc.want) {
				t.Errorf("%s: %v, want %v", name, tc.got, tc.want)
			}
		}
		return nil
	})
}

func TestUsersForTicks(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		names := func(users []*User, err error) []string {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, u := range users {
				got = append(got, u.Name)
			}
			return got
		}
		day := 24 * time.Hour
		fresh := addUser(t, tx, "Fresh")
		rested := addUser(t, tx, "Rested") // full AP, last seen two days ago
		tired := addUser(t, tx, "Tired")   // as long ago, but short of AP
		over := addUser(t, tx, "Over")     // more AP than the maximum
		gone := addUser(t, tx, "Gone")
		old := addUser(t, tx, "Old")
		for id, ago := range map[int]time.Duration{rested: 2 * day, tired: 2 * day, over: 2 * day, old: 6 * day} {
			if err := tx.SetLastAction(id, now.Add(-ago)); err != nil {
				return err
			}
		}
		if _, err := tx.ChangeAP(tired, -1); err != nil {
			return err
		}
		if err := tx.exec("UPDATE users SET ap_tenths = 1500 WHERE id = ?", over); err != nil {
			return err
		}
		if err := tx.SetActive(gone, false); err != nil {
			return err
		}
		_ = fresh

		if got, want := names(tx.ActiveUsers()), []string{"Fresh", "Rested", "Tired", "Over", "Old"}; !slices.Equal(got, want) {
			t.Errorf("ActiveUsers = %v, want %v", got, want)
		}
		got := names(tx.UsersInPlay(data.MaxAP*10, now.Add(-day)))
		if want := []string{"Fresh", "Tired", "Over"}; !slices.Equal(got, want) {
			t.Errorf("UsersInPlay = %v, want %v", got, want)
		}

		if err := tx.DeactivateIdle(now.Add(-5 * day)); err != nil {
			return err
		}
		if got, want := names(tx.ActiveUsers()), []string{"Fresh", "Rested", "Tired", "Over"}; !slices.Equal(got, want) {
			t.Errorf("ActiveUsers after DeactivateIdle = %v, want %v", got, want)
		}
		return nil
	})
}

func TestAllInventoriesAndStockpiles(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		ug, og := addUser(t, tx, "Ug"), addUser(t, tx, "Og")
		for _, c := range []struct{ user, item, n int }{{og, 18, 2}, {ug, 21, 5}, {ug, 1, 3}, {ug, 15, 4}, {ug, 15, -4}} {
			if _, err := tx.ChangeInventory(c.user, c.item, c.n); err != nil {
				return err
			}
		}
		for _, c := range []struct{ x, y, item, n int }{{5, 9, 21, 7}, {4, 9, 1, 1}, {5, 8, 18, 6}, {5, 8, 1, 2}, {5, 8, 1, -2}} {
			if _, err := tx.ChangeStockpile(c.x, c.y, c.item, c.n); err != nil {
				return err
			}
		}
		invs, err := tx.AllInventories()
		if err != nil {
			return err
		}
		// Rows that have come down to nothing are left out.
		wantInvs := []Holding{
			{ug, ItemAmount{1, 3}}, {ug, ItemAmount{21, 5}}, {og, ItemAmount{18, 2}},
		}
		if !slices.Equal(invs, wantInvs) {
			t.Errorf("AllInventories = %v, want %v", invs, wantInvs)
		}
		piles, err := tx.AllStockpiles()
		if err != nil {
			return err
		}
		wantPiles := []Pile{
			{5, 8, ItemAmount{18, 6}}, {4, 9, ItemAmount{1, 1}}, {5, 9, ItemAmount{21, 7}},
		}
		if !slices.Equal(piles, wantPiles) {
			t.Errorf("AllStockpiles = %v, want %v", piles, wantPiles)
		}
		return nil
	})
}

func TestCountSupporters(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		home, err := tx.CreateSettlement("Dunmoor", 0, 0, now)
		if err != nil {
			return err
		}
		ids := map[string]int{}
		for _, name := range []string{"Ug", "Og", "Ig", "Dazed", "Gone", "Stranger"} {
			ids[name] = addUser(t, tx, name)
			at := home
			if name == "Stranger" {
				at = home + 1
			}
			if err := tx.SetSettlement(ids[name], at); err != nil {
				return err
			}
			if err := tx.SetVote(ids[name], ids["Ug"]); err != nil {
				return err
			}
		}
		if err := tx.SetVote(ids["Ig"], ids["Og"]); err != nil {
			return err
		}
		if err := tx.SetHP(ids["Dazed"], 0); err != nil {
			return err
		}
		if err := tx.SetActive(ids["Gone"], false); err != nil {
			return err
		}
		// Ug and Og support Ug; Dazed, Gone and the stranger do not count.
		for name, want := range map[string]int{"Ug": 2, "Og": 1, "Ig": 0} {
			if got, err := tx.CountSupporters(home, ids[name]); err != nil || got != want {
				t.Errorf("CountSupporters(%s) = %d, %v; want %d", name, got, err, want)
			}
		}
		if got, err := tx.CountSupporters(home+1, ids["Ug"]); err != nil || got != 1 {
			t.Errorf("CountSupporters in the other settlement = %d, %v; want 1", got, err)
		}
		return nil
	})
}

func TestTickLastRun(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		if _, ok, err := tx.TickLastRun("ap"); err != nil || ok {
			t.Errorf("TickLastRun in a new database: ok %v, err %v", ok, err)
		}
		// The epoch is a boundary like any other, and is not "never".
		for _, when := range []time.Time{time.Unix(0, 0), now, now.Add(time.Hour)} {
			if err := tx.SetTickLastRun("ap", when); err != nil {
				return err
			}
			if got, ok, err := tx.TickLastRun("ap"); err != nil || !ok || !got.Equal(when) {
				t.Errorf("TickLastRun = %v, %v, %v; want %v", got, ok, err, when)
			}
		}
		if _, ok, err := tx.TickLastRun("day"); err != nil || ok {
			t.Errorf("TickLastRun(day): ok %v, err %v", ok, err)
		}
		return nil
	})
}

// A database made before the CSRF token was removed has a csrf column in
// sessions, NOT NULL, which InitSchema drops; its sessions survive.
func TestInitSchemaDropsCSRF(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		id := addUser(t, tx, "Ug")
		if err := tx.exec("DROP TABLE sessions"); err != nil {
			return err
		}
		if err := tx.exec(`CREATE TABLE sessions (
			token_hash TEXT    PRIMARY KEY,
			user_id    INTEGER NOT NULL REFERENCES users (id),
			csrf       TEXT    NOT NULL,
			created    INTEGER NOT NULL,
			expires    INTEGER NOT NULL
		) STRICT, WITHOUT ROWID`); err != nil {
			return err
		}
		return tx.exec("INSERT INTO sessions VALUES ('old', ?, 'c', ?, ?)", id, unix(now), unix(now.Add(time.Hour)))
	})

	if err := s.InitSchema(t.Context()); err != nil {
		t.Fatalf("InitSchema over the old sessions: %v", err)
	}
	update(t, s, func(tx *Tx) error {
		n, _, err := tx.queryInt("SELECT count(*) FROM pragma_table_info('sessions') WHERE name = 'csrf'")
		if err != nil || n != 0 {
			t.Errorf("csrf column still there: %d, %v", n, err)
		}
		if _, err := tx.SessionByTokenHash("old", now); err != nil {
			t.Errorf("the old session was lost: %v", err)
		}
		user, err := tx.UserByName("Ug")
		if err != nil {
			return err
		}
		return tx.CreateSession(Session{TokenHash: "new", UserID: user.ID, Created: now, Expires: now.Add(time.Hour)})
	})
}
