// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

// The clock boundary of a stored standing.

import (
	"time"

	"github.com/margince/margince/backend/internal/modules/activities"
)

// boundaryOf is the earliest later instant at which a clock rule changes this standing, or nil.
// StateAt shows the state of the stored times.
// The move, the pending item and the suggested time were chosen at f.now.
// So each of these instants asks for a new recompute:
//   - a booked meeting starts, or its day ends, and so is no longer next;
//   - a meeting comes within meetingHorizon and so starts to count;
//   - a counted request ages past the waiting horizon;
//   - a suggested time passes, and the next working moment takes its place;
//   - a suggestion's readiness ages out, leaving too few fresh pieces;
//   - the day an item is due begins, or a timed seller task reaches its time, and the item turns Act now.
func boundaryOf(f facts, x standingExtras, standing Standing, doc Stored, horizonDays int) *time.Time {
	var next *time.Time
	consider := func(at time.Time) {
		if at.After(f.now) && (next == nil || at.Before(*next)) {
			next = &at
		}
	}
	if m := f.nextMeeting; m != nil {
		if m.Precision == activities.PrecisionDay {
			consider(dayEnd(meetingDay(*m, f.loc), f.loc))
		} else {
			consider(m.StartsAt)
		}
		consider(m.StartsAt.Add(-meetingHorizon))
	}
	if standing.State == StateSuggested && standing.DueAt != nil {
		consider(*standing.DueAt)
	}
	if fresh := freshReadiness(f, standing.Readiness); standing.State == StateSuggested && len(fresh) >= suggestionMinReadiness {
		// The column keeps microseconds, and a piece readinessMaxAge old still counts.
		consider(fresh[suggestionMinReadiness-1].At.Add(readinessMaxAge + time.Microsecond))
	}
	for _, request := range x.requests {
		consider(request.OccurredAt.AddDate(0, 0, horizonDays))
	}
	if standing.State == StateScheduled && standing.DueAt != nil {
		consider(actsAt(*standing.DueAt, standing.DueHasTime, standing.Owner, standing.Source.Kind, f.loc))
	}
	if p := doc.Pending; p != nil && p.DueAt != nil {
		consider(actsAt(*p.DueAt, p.DueHasTime, p.Owner, p.Source.Kind, f.loc))
	}
	return utc(next)
}

// actsAt is the instant an obligation turns Act now: its own time for a timed
// seller task, else the start of its day.
func actsAt(due time.Time, hasTime bool, owner Owner, kind SourceKind, loc *time.Location) time.Time {
	if timedSellerTask(hasTime, owner, kind) {
		return due
	}
	return dayStart(due, loc)
}

// dayStart is the first instant of the day t falls on in loc.
func dayStart(t time.Time, loc *time.Location) time.Time {
	return dayEnd(t, loc).AddDate(0, 0, -1)
}
