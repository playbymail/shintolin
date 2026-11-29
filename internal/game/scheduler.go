// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"context"
	"log/slog"
	"time"

	"github.com/playbymail/shintolin/internal/data"
	"github.com/playbymail/shintolin/internal/store"
)

// Scheduler runs the ticks on the wall clock, inside the server. It
// replaces the system cron of the original (cronjobs); PORTING.md section
// 5.6.
//
// Each group of ticks runs in one transaction, which also records the
// boundary the group ran for in the ticks table. A group is due when the
// latest boundary is later than the one recorded. However many boundaries
// went by while the server was down, a group runs once when it comes back;
// a group that fails changes nothing and is tried again at the next hour.
// In a database that has no record of a group, the group is taken to be up
// to date: the present boundary is recorded and nothing runs.
type Scheduler struct {
	// Store is the database. Required.
	Store *store.Store
	// Data is the static game data. Required.
	Data *data.Data
	// Now is the clock; time.Now if nil.
	Now func() time.Time
	// Rand is the random source; unpredictably seeded if nil.
	Rand *Rand
	// After waits, as time.After does; time.After if nil. A test replaces
	// it to stand in for the passing of time.
	After func(time.Duration) <-chan time.Time
	// Logger records each run; slog.Default if nil.
	Logger *slog.Logger
}

func (s *Scheduler) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *Scheduler) logger() *slog.Logger {
	if s.Logger != nil {
		return s.Logger
	}
	return slog.Default()
}

// turn returns the turn of a tick: one with no viewer.
func (s *Scheduler) turn(tx *store.Tx, now time.Time) *Turn {
	if s.Rand == nil {
		s.Rand = NewRandomRand()
	}
	return &Turn{Tx: tx, Data: s.Data, Now: now, Rand: s.Rand}
}

// RunGroup runs one group of ticks now, due or not, and records it as run
// for the latest boundary. It is the tick subcommand.
func (s *Scheduler) RunGroup(ctx context.Context, g TickGroup) error {
	now := s.now()
	return s.Store.Update(ctx, func(tx *store.Tx) error {
		if err := s.turn(tx, now).Tick(g); err != nil {
			return err
		}
		return tx.SetTickLastRun(string(g), g.Boundary(now))
	})
}

// RunDue runs each group of ticks that is due, in the order of TickGroups,
// and returns the groups it ran. A group that fails is logged and left due;
// the others still run.
func (s *Scheduler) RunDue(ctx context.Context) []TickGroup {
	var ran []TickGroup
	for _, g := range TickGroups {
		now := s.now()
		boundary, due := g.Boundary(now), false
		err := s.Store.Update(ctx, func(tx *store.Tx) error {
			last, known, err := tx.TickLastRun(string(g))
			if err != nil {
				return err
			}
			if due = known && last.Before(boundary); due {
				if err := s.turn(tx, now).Tick(g); err != nil {
					return err
				}
			}
			return tx.SetTickLastRun(string(g), boundary)
		})
		switch {
		case err != nil:
			s.logger().ErrorContext(ctx, "tick failed", "group", string(g), "due", boundary, "err", err)
		case due:
			s.logger().InfoContext(ctx, "tick", "group", string(g), "due", boundary, "took", s.now().Sub(now))
			ran = append(ran, g)
		}
	}
	return ran
}

// Run runs the ticks that are due, then sleeps until the next hour and
// does it again, until ctx is cancelled. Every group's boundaries fall on
// the hour.
func (s *Scheduler) Run(ctx context.Context) {
	after := s.After
	if after == nil {
		after = time.After
	}
	for ctx.Err() == nil {
		s.RunDue(ctx)
		now := s.now()
		next := TickAP.Boundary(now).Add(TickAP.Period())
		select {
		case <-ctx.Done():
		case <-after(next.Sub(now)):
		}
	}
}
