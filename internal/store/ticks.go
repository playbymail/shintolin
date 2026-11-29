// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import "time"

// TickLastRun returns the boundary that a group of ticks last ran for. ok
// is false for a group that has never run.
//
// The Ruby had nothing like it: cron ran the ticks and kept no record.
func (tx *Tx) TickLastRun(name string) (last time.Time, ok bool, err error) {
	n, ok, err := tx.queryInt("SELECT last_run FROM ticks WHERE name = ?", name)
	return time.Unix(int64(n), 0).UTC(), ok, err
}

// SetTickLastRun records the boundary that a group of ticks ran for.
func (tx *Tx) SetTickLastRun(name string, last time.Time) error {
	return tx.exec(`INSERT INTO ticks (name, last_run) VALUES (?, ?)
		ON CONFLICT (name) DO UPDATE SET last_run = excluded.last_run`, name, last.Unix())
}
