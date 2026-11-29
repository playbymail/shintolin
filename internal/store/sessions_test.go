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
		want := Session{TokenHash: "abc", UserID: id, Created: now, Expires: now.Add(30 * time.Minute)}
		if err := tx.CreateSession(want); err != nil {
			return err
		}
		if err := tx.CreateSession(want); err == nil {
			t.Error("a second session with the same token was stored")
		}
		if err := tx.CreateSession(Session{TokenHash: "x", UserID: id + 1, Created: now, Expires: now}); err == nil {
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

		if err := tx.CreateSession(Session{TokenHash: "old", UserID: id, Created: now, Expires: now}); err != nil {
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

func TestOnlineUsers(t *testing.T) {
	s := newStore(t)
	update(t, s, func(tx *Tx) error {
		ug, og, ag := addUser(t, tx, "Ug"), addUser(t, tx, "Og"), addUser(t, tx, "Ag")
		for _, sess := range []Session{
			// Ug is logged in from two browsers, and counts once.
			{TokenHash: "u1", UserID: ug, Created: now, Expires: now.Add(30 * time.Minute)},
			{TokenHash: "u2", UserID: ug, Created: now, Expires: now.Add(10 * time.Minute)},
			{TokenHash: "o1", UserID: og, Created: now, Expires: now.Add(20 * time.Minute)},
			// Ag's session has run out.
			{TokenHash: "a1", UserID: ag, Created: now, Expires: now},
		} {
			if err := tx.CreateSession(sess); err != nil {
				return err
			}
		}

		for _, tc := range []struct {
			at   time.Duration
			want int
		}{{0, 2}, {20 * time.Minute, 1}, {30 * time.Minute, 0}} {
			if n, err := tx.CountOnlineUsers(now.Add(tc.at)); err != nil || n != tc.want {
				t.Errorf("CountOnlineUsers(+%v) = %d, %v; want %d", tc.at, n, err, tc.want)
			}
		}
		for _, tc := range []struct {
			id   int
			at   time.Duration
			want bool
		}{{ug, 0, true}, {og, 0, true}, {ag, 0, false}, {og, 20 * time.Minute, false}, {ug, 20 * time.Minute, true}} {
			if on, err := tx.UserIsOnline(tc.id, now.Add(tc.at)); err != nil || on != tc.want {
				t.Errorf("UserIsOnline(%d, +%v) = %t, %v; want %t", tc.id, tc.at, on, err, tc.want)
			}
		}
		return nil
	})
}
