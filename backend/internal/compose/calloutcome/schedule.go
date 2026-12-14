// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package calloutcome

import (
	"errors"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/workweek"
)

// The retry rules of an unreached call. Each value is one decision.
const (
	// SecondAttemptAfter is how many working hours pass after the first unreached call.
	SecondAttemptAfter = 4 * time.Hour
	// WindowEndLead is how long before the end of the buyer's window the next attempt falls.
	WindowEndLead = 20 * time.Minute
	// NextAttemptFloor is the shortest time from now to a next attempt that follows a window.
	NextAttemptFloor = 15 * time.Minute
	// EmailAtAttempt is the unreached attempt from which an email is proposed.
	EmailAtAttempt = 3
	// EntryGrace is how far in the past an entered time of day may lie.
	EntryGrace = time.Minute
)

const (
	minutesPerDay = 24 * 60
	daysSearched  = 14
)

// ErrNoWorkingDay means the working hours name no day a call could fall on.
var ErrNoWorkingDay = errors.New("calloutcome: the working hours name no working day")

// Hours is when the seller works, on the seller's own clock.
type Hours struct {
	// StartMinute and EndMinute are minutes past local midnight. EndMinute is exclusive.
	StartMinute, EndMinute int
	// Days are ISO weekdays, 1 for Monday.
	Days []int
	Loc  *time.Location
}

func (h Hours) location() *time.Location {
	if h.Loc == nil {
		return time.UTC
	}
	return h.Loc
}

func (h Hours) works(t time.Time) bool { return workweek.Works(h.Days, t) }

func (h Hours) valid() bool {
	return len(h.Days) > 0 && h.StartMinute >= 0 && h.StartMinute < h.EndMinute && h.EndMinute <= minutesPerDay
}

func dayStart(t time.Time, minute int) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, minute, 0, 0, t.Location())
}

// nextWorkingStart is the start of the first working day after the day t falls on.
func (h Hours) nextWorkingStart(t time.Time) (time.Time, error) {
	next, ok := workweek.NextStart(h.Days, t.In(h.location()), h.StartMinute)
	if !ok {
		return time.Time{}, ErrNoWorkingDay
	}
	return next, nil
}

// AddWorking moves from forward by d, counting only working time. A moment
// outside working time first moves to the next start of work.
func (h Hours) AddWorking(from time.Time, d time.Duration) (time.Time, error) {
	if !h.valid() {
		return time.Time{}, ErrNoWorkingDay
	}
	at := from.In(h.location())
	remaining := d
	for range daysSearched {
		minute := at.Hour()*60 + at.Minute()
		switch {
		case !h.works(at) || minute >= h.EndMinute:
			next, err := h.nextWorkingStart(at)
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

// Next is when the seller tries again.
type Next struct {
	At time.Time
	// ProposeEmail is true from the third unreached attempt.
	ProposeEmail bool
	// WindowCannotBeMet is true when the buyer's window ends too soon for any attempt.
	// At then holds the ordinary time, for the seller to change.
	WindowCannotBeMet bool
}

// NextAttempt is the time of the next try after an unreached call. unreached
// counts this call. windowEnd is when the buyer's window ends, or nil.
func NextAttempt(now time.Time, unreached int, hours Hours, windowEnd *time.Time) (Next, error) {
	base, err := ordinaryAttempt(now, unreached, hours)
	if err != nil {
		return Next{}, err
	}
	out := Next{At: base, ProposeEmail: unreached >= EmailAtAttempt}
	if windowEnd == nil || !base.After(*windowEnd) {
		return out, nil
	}
	inside := windowEnd.Add(-WindowEndLead)
	// The buyer's window and its end are the buyer's own and stay as they are.
	// An attempt inside it on a day the seller does not work is not made.
	if inside.Before(now.Add(NextAttemptFloor)) || !hours.works(inside.In(hours.location())) {
		out.WindowCannotBeMet = true
		return out, nil
	}
	out.At = inside
	return out, nil
}

func ordinaryAttempt(now time.Time, unreached int, hours Hours) (time.Time, error) {
	if unreached <= 1 {
		return hours.AddWorking(now, SecondAttemptAfter)
	}
	if !hours.valid() {
		return time.Time{}, ErrNoWorkingDay
	}
	return hours.nextWorkingStart(now)
}
