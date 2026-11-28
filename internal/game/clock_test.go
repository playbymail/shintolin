// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"testing"
	"time"

	"github.com/playbymail/shintolin/internal/data"
)

func TestSeasonAndMonth(t *testing.T) {
	const day = 24 * time.Hour
	epoch := time.Unix(0, 0).UTC()
	for _, tc := range []struct {
		at     time.Time
		season data.Season
		month  string
	}{
		{epoch, data.Winter, "Early Winter"},
		{epoch.Add(day), data.Winter, "Mid Winter"},
		{epoch.Add(3*day - time.Second), data.Winter, "Late Winter"},
		{epoch.Add(3 * day), data.Spring, "Early Spring"},
		{epoch.Add(7 * day), data.Summer, "Mid Summer"},
		{epoch.Add(11 * day), data.Autumn, "Late Autumn"},
		{epoch.Add(12 * day), data.Winter, "Early Winter"},
		{now, data.Winter, "Mid Winter"},
	} {
		if got := Season(tc.at); got != tc.season {
			t.Errorf("Season(%v) = %s, want %s", tc.at, got, tc.season)
		}
		if got := Month(tc.at); got != tc.month {
			t.Errorf("Month(%v) = %q, want %q", tc.at, got, tc.month)
		}
	}
}

func TestMinutesToHour(t *testing.T) {
	hour := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		past time.Duration
		want int
	}{
		// On the hour the Ruby says 61, not 60 or 1.
		{0, 61},
		{time.Second, 60},
		{30 * time.Minute, 31},
		{59*time.Minute + 59*time.Second, 1},
	} {
		if got := MinutesToHour(hour.Add(tc.past)); got != tc.want {
			t.Errorf("MinutesToHour(+%v) = %d, want %d", tc.past, got, tc.want)
		}
	}
}

func TestAgo(t *testing.T) {
	for _, tc := range []struct {
		d    time.Duration
		want string
	}{
		{0, "0 seconds ago"},
		{59 * time.Second, "59 seconds ago"},
		{time.Minute, "1 minutes ago"},
		{59*time.Minute + 59*time.Second, "59 minutes ago"},
		{time.Hour, "1 hours ago"},
		{47 * time.Hour, "1 days ago"},
		{72 * time.Hour, "3 days ago"},
		// A time in the future reads the same as one in the past.
		{-5 * time.Minute, "5 minutes ago"},
	} {
		if got := Ago(now.Add(-tc.d), now); got != tc.want {
			t.Errorf("Ago(%v) = %q, want %q", tc.d, got, tc.want)
		}
	}
}
