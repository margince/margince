// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package workweek answers which days a seller works. Margince moves a date it
// sets onto a working day. No holiday calendar exists, so only the weekday
// counts.
package workweek

import (
	"slices"
	"time"
)

// DefaultDays is Monday to Friday, for a seller who has chosen no days.
var DefaultDays = []int{1, 2, 3, 4, 5}

// daysSearched is how far ahead a working day is looked for. A week is enough
// for any non-empty set of days. Two weeks leave room for none to be found.
const daysSearched = 14

// Works reports whether the day t falls on, in t's own zone, is a working day.
// Days are ISO weekdays with 1 for Monday. No days means Monday to Friday.
func Works(days []int, t time.Time) bool {
	if len(days) == 0 {
		days = DefaultDays
	}
	weekday := int(t.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	return slices.Contains(days, weekday)
}

// NextStart is the start of work on the first working day after the day t falls
// on, in t's own zone. startMinute counts minutes past local midnight. It is
// false when the days name no working day.
func NextStart(days []int, t time.Time, startMinute int) (time.Time, bool) {
	for range daysSearched {
		t = time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, t.Location())
		if Works(days, t) {
			return time.Date(t.Year(), t.Month(), t.Day(), 0, startMinute, 0, 0, t.Location()), true
		}
	}
	return time.Time{}, false
}

// OnWorkingDay is t itself when its day is a working day, else the start of
// work on the next one. It is false when the days name no working day.
func OnWorkingDay(days []int, t time.Time, startMinute int) (time.Time, bool) {
	if Works(days, t) {
		return t, true
	}
	return NextStart(days, t, startMinute)
}
