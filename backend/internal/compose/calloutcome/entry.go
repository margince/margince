// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package calloutcome

import (
	"errors"
	"time"
)

// ErrInvalidTime means an entered time is missing or lies in the past.
var ErrInvalidTime = errors.New("calloutcome: the time is missing or already past")

// Entry is a time the seller entered, as the task stores it.
type Entry struct {
	At      time.Time
	HasTime bool
}

// AdmitEntry checks the time of a callback, a meeting or a promise. A time of
// day may not lie in the past. A day may not be before today, and is due at the
// end of that day in the seller's zone.
func AdmitEntry(now time.Time, loc *time.Location, at *time.Time, hasTime bool) (Entry, error) {
	if at == nil || at.IsZero() {
		return Entry{}, ErrInvalidTime
	}
	if hasTime {
		if at.Before(now.Add(-EntryGrace)) {
			return Entry{}, ErrInvalidTime
		}
		return Entry{At: at.UTC(), HasTime: true}, nil
	}
	if loc == nil {
		loc = time.UTC
	}
	day := at.In(loc)
	today := now.In(loc)
	dayEnd := time.Date(day.Year(), day.Month(), day.Day()+1, 0, 0, 0, 0, loc).Add(-time.Second)
	todayStart := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, loc)
	if dayEnd.Before(todayStart) {
		return Entry{}, ErrInvalidTime
	}
	return Entry{At: dayEnd.UTC()}, nil
}
