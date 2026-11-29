// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"zombiezen.com/go/sqlite/sqlitex"
)

// Tests for what the pages of phase 7 added to the store.

func TestInitSchemaAddsIsAdmin(t *testing.T) {
	// A database from before users.is_admin: the table as it was.
	s, err := Open(filepath.Join(t.TempDir(), "old.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	old := strings.Replace(schemaSQL,
		"    donated    INTEGER NOT NULL DEFAULT 0 CHECK (donated IN (0, 1)),\n"+
			"    is_admin   INTEGER NOT NULL DEFAULT 0 CHECK (is_admin IN (0, 1))\n",
		"    donated    INTEGER NOT NULL DEFAULT 0 CHECK (donated IN (0, 1))\n", 1)
	if old == schemaSQL {
		t.Fatal("the schema no longer declares is_admin as this test expects")
	}
	update(t, s, func(tx *Tx) error {
		if err := sqlitex.ExecuteScript(tx.conn, old, nil); err != nil {
			return err
		}
		return tx.exec(`INSERT INTO users (name, password, lastaction) VALUES ('Ug', 'h', 1)`)
	})

	for range 2 { // the second time there is nothing to add
		if err := s.InitSchema(t.Context()); err != nil {
			t.Fatalf("InitSchema: %v", err)
		}
	}
	update(t, s, func(tx *Tx) error {
		u, err := tx.UserByName("Ug")
		if err != nil {
			return err
		}
		if u.IsAdmin {
			t.Error("a player from before the column is an administrator")
		}
		if err := tx.SetAdmin(u.ID, true); err != nil {
			return err
		}
		if u, _ = tx.UserByID(u.ID); !u.IsAdmin {
			t.Error("SetAdmin did not take")
		}
		return nil
	})
}

func TestAdminDonorAndAP(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		ug, og := addUser(t, tx, "Ug"), addUser(t, tx, "Og")
		names := func(users []*User, err error) string {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
			var out []string
			for _, u := range users {
				out = append(out, u.Name)
			}
			return strings.Join(out, " ")
		}
		if got := names(tx.Admins()) + "|" + names(tx.Donors()); got != "|" {
			t.Errorf("admins|donors = %q in a new world", got)
		}
		if err := tx.SetAdmin(og, true); err != nil {
			return err
		}
		if err := tx.SetDonated(ug, true); err != nil {
			return err
		}
		if err := tx.SetDonated(og, true); err != nil {
			return err
		}
		if got := names(tx.Admins()) + "|" + names(tx.Donors()); got != "Og|Ug Og" {
			t.Errorf("admins|donors = %q, want Og|Ug Og", got)
		}
		if err := tx.SetAdmin(og, false); err != nil {
			return err
		}
		if got := names(tx.Admins()); got != "" {
			t.Errorf("admins = %q after SetAdmin(false)", got)
		}

		if err := tx.SetAP(ug, 9990); err != nil {
			return err
		}
		if u, _ := tx.UserByID(ug); u.APTenths != 9990 {
			t.Errorf("ap = %d tenths, want 9990", u.APTenths)
		}
		for name, err := range map[string]error{
			"SetAdmin": tx.SetAdmin(99, true),
			"SetAP":    tx.SetAP(99, 10),
		} {
			if !errors.Is(err, ErrNotFound) {
				t.Errorf("%s(missing) = %v, want ErrNotFound", name, err)
			}
		}
		return nil
	})
}

func TestProfileEdits(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		ug := addUser(t, tx, "Ug")
		if err := tx.SetDescription(ug, "Tall.\nDark."); err != nil {
			return err
		}
		if err := tx.SetImage(ug, "example.com/ug.png"); err != nil {
			return err
		}
		acct, err := tx.AccountByID(ug)
		if err != nil {
			return err
		}
		if acct.Description != "Tall.\nDark." || acct.Image != "example.com/ug.png" {
			t.Errorf("account = %+v", acct)
		}
		if err := tx.SetDescription(99, "x"); !errors.Is(err, ErrNotFound) {
			t.Errorf("SetDescription(missing) = %v, want ErrNotFound", err)
		}
		if err := tx.SetImage(99, "x"); !errors.Is(err, ErrNotFound) {
			t.Errorf("SetImage(missing) = %v, want ErrNotFound", err)
		}
		return nil
	})
}

func TestRankedUsers(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		// Each joins a day after the one before.
		var ids []int
		for i, name := range []string{"Ug", "Og", "Zed", "Mo"} {
			id, err := tx.CreateUser(NewUser{Name: name, Password: "h", Now: now.Add(time.Duration(i) * 24 * time.Hour)})
			if err != nil {
				return err
			}
			ids = append(ids, id)
		}
		ug, og, zed, mo := ids[0], ids[1], ids[2], ids[3]
		if _, err := tx.ChangeAccountStat(og, AccountFrags, 4); err != nil { // 5 frags
			return err
		}
		if _, err := tx.ChangeAccountStat(zed, AccountKills, 2); err != nil {
			return err
		}
		if err := tx.SetHP(zed, 0); err != nil {
			return err
		}
		if err := tx.SetActive(mo, false); err != nil {
			return err
		}

		ranked := func(column string, ascending, standing bool, limit int) string {
			t.Helper()
			got, err := tx.RankedUsers(column, ascending, standing, limit)
			if err != nil {
				t.Fatal(err)
			}
			var out []string
			for _, r := range got {
				out = append(out, r.User.Name)
			}
			return strings.Join(out, " ")
		}
		// Mo is inactive and is in no ranking. Those who are level are in
		// id order.
		for _, tc := range []struct {
			name                string
			column              string
			ascending, standing bool
			limit               int
			want                string
		}{
			{"frags", RankFrags, false, false, 100, "Og Ug Zed"},
			{"kills", RankKills, false, false, 100, "Zed Ug Og"},
			{"newest", RankJoined, false, false, 100, "Zed Og Ug"},
			{"oldest", RankJoined, true, false, 100, "Ug Og Zed"},
			{"survivors", RankLastRevive, true, true, 100, "Ug Og"},
			{"limit", RankFrags, false, false, 1, "Og"},
		} {
			if got := ranked(tc.column, tc.ascending, tc.standing, tc.limit); got != tc.want {
				t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
			}
		}

		got, err := tx.RankedUsers(RankFrags, false, false, 1)
		if err != nil {
			return err
		}
		if got[0].Value != 5 || got[0].User.ID != og {
			t.Errorf("top by frags = %+v with %d", got[0].User, got[0].Value)
		}
		got, err = tx.RankedUsers(RankJoined, true, false, 1)
		if err != nil {
			return err
		}
		if got[0].Value != now.Unix() || got[0].User.ID != ug {
			t.Errorf("oldest joined at %d, want %d", got[0].Value, now.Unix())
		}
		if _, err := tx.RankedUsers("password", false, false, 1); !errors.Is(err, ErrBadColumn) {
			t.Errorf("RankedUsers(password) = %v, want ErrBadColumn", err)
		}
		return nil
	})
}

func TestChatTextBy(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		for i, m := range []Message{
			{Type: MsgChat, Text: "first", SpeakerID: 1},
			{Type: MsgChat, Text: "theirs", SpeakerID: 2},
			{Type: MsgTalk, Text: "not chat", SpeakerID: 1},
			{Type: MsgChat, Text: "second", SpeakerID: 1},
		} {
			m.Time = now.Add(time.Duration(i) * time.Minute)
			if _, err := tx.InsertMessage(m); err != nil {
				return err
			}
		}
		for _, tc := range []struct {
			speaker, limit int
			want           []string
		}{
			{1, 10, []string{"second", "first"}},
			{1, 1, []string{"second"}},
			{2, 10, []string{"theirs"}},
			{3, 10, nil},
		} {
			got, err := tx.ChatTextBy(tc.speaker, tc.limit)
			if err != nil {
				return err
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("ChatTextBy(%d, %d) = %q, want %q", tc.speaker, tc.limit, got, tc.want)
			}
		}
		return nil
	})
}

func TestUnmapped(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		got, err := tx.Tile(7, -3)
		if err != nil {
			return err
		}
		if want := Unmapped(7, -3); got != want || got.Exists || got.Terrain != 3 || got.RegionID != 3 || got.HP != 3 {
			t.Errorf("Tile = %+v, Unmapped = %+v", got, want)
		}
		return nil
	})
}

func TestOpenMemory(t *testing.T) {
	s, err := Open(Memory)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.InitSchema(t.Context()); err != nil {
		t.Fatal(err)
	}
	// What one transaction writes the next reads: there is one database,
	// not one for each connection.
	update(t, s, func(tx *Tx) error {
		addUser(t, tx, "Ug")
		return nil
	})
	for range 3 {
		err := s.View(t.Context(), func(tx *Tx) error {
			_, err := tx.UserByName("Ug")
			return err
		})
		if err != nil {
			t.Fatalf("View: %v", err)
		}
	}
	// Readers and writers from many goroutines take their turn.
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			err := s.Update(t.Context(), func(tx *Tx) error {
				_, err := tx.ChangeAP(1, -1)
				return err
			})
			if err == nil && i%2 == 0 {
				err = s.View(t.Context(), func(tx *Tx) error {
					_, err := tx.UserByID(1)
					return err
				})
			}
			if err != nil {
				t.Errorf("goroutine %d: %v", i, err)
			}
		})
	}
	wg.Wait()
	update(t, s, func(tx *Tx) error {
		u, err := tx.UserByID(1)
		if err == nil && u.APTenths != 1000-20 {
			t.Errorf("ap = %d tenths, want 980", u.APTenths)
		}
		return err
	})
	// A rolled-back transaction leaves nothing behind.
	failed := errors.New("no")
	if err := s.Update(t.Context(), func(tx *Tx) error { addUser(t, tx, "Og"); return failed }); !errors.Is(err, failed) {
		t.Fatalf("Update = %v", err)
	}
	update(t, s, func(tx *Tx) error {
		if _, err := tx.UserByName("Og"); !errors.Is(err, ErrNotFound) {
			t.Errorf("Og is there after a rollback: %v", err)
		}
		return nil
	})
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	// Each store in memory is its own world.
	other, err := Open(Memory)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if err := other.InitSchema(t.Context()); err != nil {
		t.Fatal(err)
	}
	update(t, other, func(tx *Tx) error {
		if _, err := tx.UserByName("Ug"); !errors.Is(err, ErrNotFound) {
			t.Errorf("a new store in memory has Ug: %v", err)
		}
		return nil
	})
}
