// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package calloutcome

import (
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

// ErrNoWorkingDay means the working hours name no day a call could fall on.
var ErrNoWorkingDay = workweek.ErrNoWorkingDay

// Hours is when the seller works, on the seller's own clock.
type Hours = workweek.Hours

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
	if inside.Before(now.Add(NextAttemptFloor)) || !hours.WorksOn(inside.In(hours.Location())) {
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
	if !hours.Valid() {
		return time.Time{}, ErrNoWorkingDay
	}
	return hours.NextWorkingStart(now)
}
