// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/playbymail/shintolin/internal/store"
)

// testClock is a clock a test moves, safe to read from the scheduler's
// goroutine.
type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *testClock) set(hhmmss string, day int) {
	tm, err := time.Parse(time.TimeOnly, hhmmss)
	if err != nil {
		panic(err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = time.Date(2026, 11, day, tm.Hour(), tm.Minute(), tm.Second(), 0, time.UTC)
}

// schedWorld is a database with one player in it, whose AP and hunger show
// which ticks have run: the hourly group adds 3 AP, the hunger group takes
// one hunger, and the daily group resets the hits of an address.
type schedWorld struct {
	t     *testing.T
	store *store.Store
	clock *testClock
	ugID  int
}

func newSchedWorld(t *testing.T) *schedWorld {
	w := &schedWorld{t: t, store: newStore(t), clock: &testClock{}}
	w.clock.set("10:30:00", 28)
	update(t, w.store, func(tx *store.Tx) error {
		id, err := tx.CreateUser(store.NewUser{Name: "Ug", Password: "h", X: 5, Y: 9, Now: w.clock.Now()})
		if err != nil {
			return err
		}
		w.ugID = id
		if _, err := tx.ChangeAP(id, -500); err != nil {
			return err
		}
		_, err = tx.IPHit("192.0.2.1", id)
		return err
	})
	return w
}

// scheduler returns a new scheduler over the world's database, as a server
// that has just started would have.
func (w *schedWorld) scheduler() *Scheduler {
	return &Scheduler{
		Store: w.store, Data: loadData(w.t), Now: w.clock.Now, Rand: NewRand(1, 2),
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
}

// state returns the player's AP in tenths and hunger, and the hits of the
// address after one more.
func (w *schedWorld) state() (ap, hunger, hits int) {
	w.t.Helper()
	update(w.t, w.store, func(tx *store.Tx) error {
		u, err := tx.UserByID(w.ugID)
		if err != nil {
			return err
		}
		ap, hunger = u.APTenths, u.Hunger
		hits, err = tx.IPHit("192.0.2.1", w.ugID)
		return err
	})
	return ap, hunger, hits
}

func (w *schedWorld) lastRun(g TickGroup) (last time.Time, ok bool) {
	w.t.Helper()
	update(w.t, w.store, func(tx *store.Tx) (err error) {
		last, ok, err = tx.TickLastRun(string(g))
		return err
	})
	return last, ok
}

func TestSchedulerRunDue(t *testing.T) {
	w := newSchedWorld(t)
	ctx := t.Context()
	s := w.scheduler()
	expect := func(when string, got []TickGroup, want ...TickGroup) {
		t.Helper()
		if !slices.Equal(got, want) {
			t.Errorf("%s: ran %v, want %v", when, got, want)
		}
	}

	// A new database has no record: nothing is owed, and the present
	// boundaries are written down.
	if _, ok := w.lastRun(TickAP); ok {
		t.Fatal("a new database has a record of the ap ticks")
	}
	expect("first start", s.RunDue(ctx))
	for g, want := range map[TickGroup]int{TickAP: 10, TickHunger: 8, TickDay: 0} {
		last, ok := w.lastRun(g)
		if !ok || !last.Equal(time.Date(2026, 11, 28, want, 0, 0, 0, time.UTC)) {
			t.Errorf("%s last ran %v, %v; want hour %d", g, last, ok, want)
		}
	}

	w.clock.set("10:59:59", 28)
	expect("before the hour", s.RunDue(ctx))
	w.clock.set("11:00:00", 28)
	expect("on the hour", s.RunDue(ctx), TickAP)
	w.clock.set("11:00:30", 28)
	expect("again in the same hour", s.RunDue(ctx))
	if ap, hunger, hits := w.state(); ap != 530 || hunger != 9 || hits != 2 {
		t.Errorf("after one hour: ap %d, hunger %d, hits %d", ap, hunger, hits)
	}

	// The server stops at 11:50 and starts again at 13:10. Two hours went
	// by; the group runs once and not twice, and not again after that.
	s = w.scheduler()
	w.clock.set("13:10:00", 28)
	expect("restart across two boundaries", s.RunDue(ctx), TickAP)
	expect("after the restart", s.RunDue(ctx))
	if ap, _, _ := w.state(); ap != 560 {
		t.Errorf("after the restart: ap %d, want 560", ap)
	}
	if last, _ := w.lastRun(TickAP); !last.Equal(time.Date(2026, 11, 28, 13, 0, 0, 0, time.UTC)) {
		t.Errorf("ap last ran %v", last)
	}

	// A restart inside the hour repeats nothing.
	s = w.scheduler()
	w.clock.set("13:40:00", 28)
	expect("restart inside the hour", s.RunDue(ctx))

	// A group that cannot run stays due.
	w.clock.set("16:00:05", 28)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	expect("with no database to be had", s.RunDue(cancelled))
	if ap, hunger, _ := w.state(); ap != 560 || hunger != 9 {
		t.Errorf("a failed run changed something: ap %d, hunger %d", ap, hunger)
	}
	expect("16:00", s.RunDue(ctx), TickAP, TickHunger)
	if ap, hunger, hits := w.state(); ap != 590 || hunger != 8 || hits != 5 {
		t.Errorf("after 16:00: ap %d, hunger %d, hits %d", ap, hunger, hits)
	}

	// Down over midnight: all three are owed, once each.
	s = w.scheduler()
	w.clock.set("09:15:00", 30)
	expect("restart two days later", s.RunDue(ctx), TickAP, TickHunger, TickDay)
	if ap, hunger, hits := w.state(); ap != 620 || hunger != 7 || hits != 1 {
		t.Errorf("two days later: ap %d, hunger %d, hits %d", ap, hunger, hits)
	}
	expect("and then", s.RunDue(ctx))
}

func TestSchedulerRunGroup(t *testing.T) {
	w := newSchedWorld(t)
	ctx := t.Context()
	s := w.scheduler()
	s.RunDue(ctx)

	// By hand at 12:20: it runs though it is not due, and counts as the
	// run for 12:00, which the server would otherwise make up.
	w.clock.set("12:20:00", 28)
	if err := s.RunGroup(ctx, TickAP); err != nil {
		t.Fatal(err)
	}
	if ap, hunger, _ := w.state(); ap != 530 || hunger != 9 {
		t.Errorf("after a run by hand: ap %d, hunger %d", ap, hunger)
	}
	if ran := s.RunDue(ctx); len(ran) != 0 {
		t.Errorf("after a run by hand, RunDue ran %v", ran)
	}
	w.clock.set("13:00:00", 28)
	if ran := s.RunDue(ctx); !slices.Equal(ran, []TickGroup{TickAP}) {
		t.Errorf("at 13:00, RunDue ran %v", ran)
	}

	if err := s.RunGroup(ctx, "week"); err == nil {
		t.Error("RunGroup(week) succeeded")
	}
	if _, ok := w.lastRun("week"); ok {
		t.Error("a group that does not exist was recorded")
	}
}

func TestSchedulerRun(t *testing.T) {
	w := newSchedWorld(t)
	s := w.scheduler()
	// The scheduler asks to sleep; the test sees for how long, moves the
	// clock and wakes it.
	waits, wake := make(chan time.Duration), make(chan time.Time)
	s.After = func(d time.Duration) <-chan time.Time {
		waits <- d
		return wake
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		s.Run(ctx)
		close(done)
	}()
	sleeps := func(want time.Duration) {
		t.Helper()
		select {
		case got := <-waits:
			if got != want {
				t.Errorf("slept for %v, want %v", got, want)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("the scheduler did not sleep")
		}
	}

	sleeps(30 * time.Minute)
	if ap, _, _ := w.state(); ap != 500 {
		t.Errorf("ap at 10:30 = %d", ap)
	}
	w.clock.set("11:00:00", 28)
	wake <- w.clock.Now()
	sleeps(time.Hour)
	if ap, _, _ := w.state(); ap != 530 {
		t.Errorf("ap after 11:00 = %d", ap)
	}
	// Woken early, it runs nothing and sleeps out the hour.
	w.clock.set("11:59:59", 28)
	wake <- w.clock.Now()
	sleeps(time.Second)
	if ap, _, _ := w.state(); ap != 530 {
		t.Errorf("ap at 11:59:59 = %d", ap)
	}

	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the scheduler did not stop")
	}
}
