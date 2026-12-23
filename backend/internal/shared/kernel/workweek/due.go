// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package workweek

import "time"

// DefaultHours is 9:00 to 17:00, Monday to Friday, for a seller who has chosen
// nothing.
func DefaultHours(loc *time.Location) Hours {
	return Hours{StartMinute: 9 * 60, EndMinute: 17 * 60, Days: DefaultDays, Loc: loc}
}

// DueAt is when working time of d is used up, counted from the moment from. A
// span that ends with the working day is due at its end, not the next morning.
func (h Hours) DueAt(from time.Time, d time.Duration) (time.Time, error) {
	return h.walk(from, d, 1)
}

// StartedBy is DueAt read backwards: whatever started before it was due before
// now. So a query over many starts compares each with one moment.
func (h Hours) StartedBy(now time.Time, d time.Duration) (time.Time, error) {
	return h.walk(now, d, -1)
}

// tick is the finest step a stored start has.
const tick = time.Microsecond

// working says at lies in a working day, its end included and its start not.
func (h Hours) working(at time.Time) bool {
	at = at.Add(-time.Nanosecond).In(h.Location())
	return h.WorksOn(at) && !at.Before(dayStart(at, h.StartMinute)) && at.Before(dayStart(at, h.EndMinute))
}

// walk uses up d working day by working day, forwards or backwards from at.
func (h Hours) walk(at time.Time, d time.Duration, step int) (time.Time, error) {
	if !h.Valid() || d < 0 {
		return time.Time{}, ErrNoWorkingDay
	}
	day := at.In(h.Location())
	// Outside working time, a span that ended with the last working day is over,
	// so the start that ends it there counts too.
	over := step < 0 && !h.working(at)
	for range h.daysFor(d) {
		if h.WorksOn(day) {
			from, to := h.dayLeft(day, at, step)
			left := to.Sub(from)
			if end, ok := usedUp(from, to, d, step, over); ok {
				return end.In(h.Location()), nil
			}
			d -= max(left, 0)
		}
		day = time.Date(day.Year(), day.Month(), day.Day()+step, 12, 0, 0, 0, day.Location())
	}
	return time.Time{}, ErrNoWorkingDay
}

// dayLeft is the working part of day that lies after at, or before it when the
// walk goes backwards. It is empty or negative when at is past all of it.
func (h Hours) dayLeft(day, at time.Time, step int) (from, to time.Time) {
	from, to = dayStart(day, h.StartMinute), dayStart(day, h.EndMinute)
	if step > 0 && at.After(from) {
		from = at
	}
	if step < 0 && at.Before(to) {
		to = at
	}
	return from, to
}

// usedUp is where in from to to the span d ends, when it ends there at all.
func usedUp(from, to time.Time, d time.Duration, step int, over bool) (time.Time, bool) {
	left := to.Sub(from)
	switch {
	case step > 0:
		return from.Add(d), left > 0 && d <= left
	case over:
		return to.Add(tick - d), left > 0 && d <= left
	default:
		return to.Add(-d), d < left
	}
}

// daysFor bounds the walk: the weeks d fills, and two more for a part of a week
// at either end.
func (h Hours) daysFor(d time.Duration) int {
	week := time.Duration(h.EndMinute-h.StartMinute) * time.Minute * time.Duration(len(h.Days))
	return 7 * (int(d/week) + 3)
}
