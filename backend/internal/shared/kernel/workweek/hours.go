// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package workweek

import (
	"cmp"
	"errors"
	"time"
)

const minutesPerDay = 24 * 60

// ErrNoWorkingDay means the working hours name no day work could fall on.
var ErrNoWorkingDay = errors.New("workweek: the working hours name no working day")

// Hours is when a seller works, on the seller's own clock. It is the one
// working-week rule: the next call attempt and the suggested call time both
// read it.
type Hours struct {
	// StartMinute and EndMinute are minutes past local midnight. EndMinute is exclusive.
	StartMinute, EndMinute int
	// Days are ISO weekdays, 1 for Monday. No days means Monday to Friday where
	// a moment is looked for (NextOpening), and no day where work is counted (AddWorking).
	Days []int
	Loc  *time.Location
}

// Location is the seller's zone, UTC when none is set.
func (h Hours) Location() *time.Location { return cmp.Or(h.Loc, time.UTC) }

// WorksOn reports whether the day t falls on is a working day.
func (h Hours) WorksOn(t time.Time) bool { return Works(h.Days, t) }

// Valid reports whether the hours name at least one day and a non-empty span.
func (h Hours) Valid() bool {
	return len(h.Days) > 0 && h.StartMinute >= 0 && h.StartMinute < h.EndMinute && h.EndMinute <= minutesPerDay
}

func dayStart(t time.Time, minute int) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, minute, 0, 0, t.Location())
}

// NextWorkingStart is the start of the first working day after the day t falls on.
func (h Hours) NextWorkingStart(t time.Time) (time.Time, error) {
	next, ok := NextStart(h.Days, t.In(h.Location()), h.StartMinute)
	if !ok {
		return time.Time{}, ErrNoWorkingDay
	}
	return next, nil
}

// AddWorking moves from forward by d, counting only working time. A moment
// outside working time first moves to the next start of work.
func (h Hours) AddWorking(from time.Time, d time.Duration) (time.Time, error) {
	if !h.Valid() {
		return time.Time{}, ErrNoWorkingDay
	}
	at := from.In(h.Location())
	remaining := d
	for range daysSearched {
		minute := at.Hour()*60 + at.Minute()
		switch {
		case !h.WorksOn(at) || minute >= h.EndMinute:
			next, err := h.NextWorkingStart(at)
			if err != nil {
				return time.Time{}, err
			}
			at = next
			continue
		case minute < h.StartMinute:
			at = dayStart(at, h.StartMinute)
			continue
		}
		left := time.Duration(h.EndMinute-minute) * time.Minute
		if remaining < left {
			return at.Add(remaining), nil
		}
		remaining -= left
		at = dayStart(at, h.EndMinute)
	}
	return time.Time{}, ErrNoWorkingDay
}

// NextOpening is the first moment on the grid of step, at or after now, that
// falls inside the working hours. A zero end means 17:00 and no days means
// Monday to Friday.
func (h Hours) NextOpening(now time.Time, step time.Duration) time.Time {
	loc := h.Location()
	end := cmp.Or(h.EndMinute, 17*60)
	at := now.In(loc).Truncate(step)
	if at.Before(now) {
		at = at.Add(step)
	}
	for range daysSearched {
		minute := at.Hour()*60 + at.Minute()
		works := h.WorksOn(at)
		switch {
		case works && minute >= h.StartMinute && minute < end:
			return at
		case works && minute < h.StartMinute:
			return dayStart(at, h.StartMinute)
		}
		at = dayStart(at.AddDate(0, 0, 1), h.StartMinute)
	}
	return at
}
