// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"strconv"
	"time"

	"github.com/playbymail/shintolin/internal/data"
)

const (
	hourSecs = 3600
	daySecs  = 24 * hourSecs
)

// SeasonLength is how long a season lasts.
const SeasonLength = 3 * daySecs * time.Second

// Season returns the season at the given time. A season lasts three days,
// counted from the Unix epoch, so the year is twelve days long.
//
// Ruby: season. PORTING.md section 7 asks for the arithmetic to be kept.
func Season(now time.Time) data.Season {
	switch now.Unix() / (3 * daySecs) % 4 {
	case 0:
		return data.Winter
	case 1:
		return data.Spring
	case 2:
		return data.Summer
	default:
		return data.Autumn
	}
}

// Month returns the name of the day within its season, such as
// "Early Spring".
//
// Ruby: month.
func Month(now time.Time) string {
	prefix := "Late "
	switch now.Unix() / daySecs % 3 {
	case 0:
		prefix = "Early "
	case 1:
		prefix = "Mid "
	}
	return prefix + string(Season(now))
}

// MinutesToHour returns the minutes left until the hourly tick, rounded up
// and never less than one.
//
// Ruby: minutes_to_hour.
func MinutesToHour(now time.Time) int {
	past := now.Unix() % hourSecs
	return int((hourSecs-past)/60) + 1
}

// Duration describes a length of time in its largest whole unit. The unit
// is always plural, as in the original: "1 minutes".
//
// Ruby: Float#to_t.
func Duration(d time.Duration) string {
	secs := int64(d.Abs() / time.Second)
	switch {
	case secs < 60:
		return strconv.FormatInt(secs, 10) + " seconds"
	case secs < hourSecs:
		return strconv.FormatInt(secs/60, 10) + " minutes"
	case secs < daySecs:
		return strconv.FormatInt(secs/hourSecs, 10) + " hours"
	default:
		return strconv.FormatInt(secs/daySecs, 10) + " days"
	}
}

// Ago describes how long before now something happened: "5 minutes ago".
//
// Ruby: Time#ago. That took an hour off to correct for the old host's time
// zone; every time is UTC here, so it does not.
func Ago(then, now time.Time) string {
	return Duration(now.Sub(then)) + " ago"
}
