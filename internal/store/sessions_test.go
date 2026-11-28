// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"errors"
	"testing"
	"time"
)

func TestSessions(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		id := addUser(t, tx, "Ug")
		want := Session{TokenHash: "abc", UserID: id, CSRF: "csrf", Created: now, Expires: now.Add(30 * time.Minute)}
		if err := tx.CreateSession(want); err != nil {
			return err
		}
		if err := tx.CreateSession(want); err == nil {
			t.Error("a second session with the same token was stored")
		}
		if err := tx.CreateSession(Session{TokenHash: "x", UserID: id + 1, CSRF: "c", Created: now, Expires: now}); err == nil {
			t.Error("a session for a user who does not exist was stored")
		}

		got, err := tx.SessionByTokenHash("abc", now)
		if err != nil {
			return err
		}
		if *got != want {
			t.Errorf("session = %+v\nwant      %+v", *got, want)
		}
		if _, err := tx.SessionByTokenHash("ABC", now); !errors.Is(err, ErrNotFound) {
			t.Errorf("token hashes matched without regard to case: %v", err)
		}

		// At the moment of expiry the session is gone.
		if _, err := tx.SessionByTokenHash("abc", want.Expires); !errors.Is(err, ErrNotFound) {
			t.Errorf("expired session = %v, want ErrNotFound", err)
		}
		later := want.Expires.Add(time.Hour)
		if err := tx.ExtendSession("abc", later); err != nil {
			return err
		}
		if got, err := tx.SessionByTokenHash("abc", want.Expires); err != nil || !got.Expires.Equal(later) {
			t.Errorf("after ExtendSession = %+v, %v", got, err)
		}

		if err := tx.CreateSession(Session{TokenHash: "old", UserID: id, CSRF: "c", Created: now, Expires: now}); err != nil {
			return err
		}
		if err := tx.DeleteExpiredSessions(now); err != nil {
			return err
		}
		if n, _, _ := tx.queryInt("SELECT COUNT(*) FROM sessions"); n != 1 {
			t.Errorf("%d sessions after DeleteExpiredSessions, want 1", n)
		}

		if err := tx.DeleteSession("abc"); err != nil {
			return err
		}
		if _, err := tx.SessionByTokenHash("abc", now); !errors.Is(err, ErrNotFound) {
			t.Errorf("deleted session = %v, want ErrNotFound", err)
		}
		if err := tx.DeleteSession("abc"); err != nil {
			t.Errorf("DeleteSession twice: %v", err)
		}
		return nil
	})
}

func TestCountsAndFlags(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		a := addUser(t, tx, "A")
		b := addUser(t, tx, "B")
		if err := tx.SetActive(b, false); err != nil {
			return err
		}
		if n, err := tx.CountActiveUsers(); err != nil || n != 1 {
			t.Errorf("CountActiveUsers = %d, %v; want 1", n, err)
		}
		if err := tx.SetActive(b, true); err != nil {
			return err
		}
		if n, err := tx.CountActiveUsers(); err != nil || n != 2 {
			t.Errorf("CountActiveUsers = %d, %v; want 2", n, err)
		}

		if err := tx.SetPassword(a, "new"); err != nil {
			return err
		}
		if u, _ := tx.UserByID(a); u.Password != "new" {
			t.Errorf("password = %q", u.Password)
		}
		if err := tx.SetPassword(b+1, "x"); !errors.Is(err, ErrNotFound) {
			t.Errorf("SetPassword(missing) = %v, want ErrNotFound", err)
		}

		if err := tx.SetDonated(a, true); err != nil {
			return err
		}
		if u, _ := tx.UserByID(a); !u.Donated {
			t.Error("SetDonated did not set the flag")
		}
		if err := tx.SetDonated(b+1, true); !errors.Is(err, ErrNotFound) {
			t.Errorf("SetDonated(missing) = %v, want ErrNotFound", err)
		}

		open, err := tx.CreateSettlement("Open", 0, 0, now)
		if err != nil {
			return err
		}
		if _, err := tx.CreateSettlement("Closed", 5, 5, now); err != nil {
			return err
		}
		st, _ := tx.SettlementByID(open)
		st.AllowNewUsers = true
		if err := tx.UpdateSettlement(st); err != nil {
			return err
		}
		if n, err := tx.CountSettlements(); err != nil || n != 2 {
			t.Errorf("CountSettlements = %d, %v; want 2", n, err)
		}
		list, err := tx.SettlementsOpenToNewUsers()
		if err != nil || len(list) != 1 || list[0].ID != open {
			t.Errorf("SettlementsOpenToNewUsers = %+v, %v", list, err)
		}

		for x := range 3 {
			if err := tx.SetTile(Tile{X: x, RegionID: 1, HP: 3, Terrain: 1}); err != nil {
				return err
			}
		}
		if n, err := tx.CountTiles(); err != nil || n != 3 {
			t.Errorf("CountTiles = %d, %v; want 3", n, err)
		}
		return nil
	})
}
