// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

// Requests that state one thing twice, and readiness that newer buyer
// evidence contradicts. Both read stored data only.

import (
	"bytes"
	"slices"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/signals"
	"github.com/margince/margince/backend/internal/shared/kernel/deadline"
	"github.com/margince/margince/backend/internal/shared/kernel/requestkey"
)

// mergeSameRequest keeps one request for each thing the buyer asked for.
// The key is the deal plus the action the words name (requestkey.Of).
// Only a call ask has an action, so a quote and a contract stay two.
// When one key holds several requests, the newest source decides.
// It gives the window and the source. The older ones fold into it.
func mergeSameRequest(list []obligation, open int, x standingExtras) ([]obligation, int) {
	newest := map[requestkey.Action]int{}
	dropped := map[int]bool{}
	for i, o := range list {
		if !o.request {
			continue
		}
		action := requestkey.Of(x.sources[o.id].Words)
		if action == requestkey.ActionNone {
			continue
		}
		j, seen := newest[action]
		switch {
		case !seen:
			newest[action] = i
		case newerRequest(o, list[j]):
			list[i].folded = append(append(list[i].folded, list[j].id), list[j].folded...)
			dropped[j], newest[action] = true, i
		default:
			list[j].folded = append(list[j].folded, o.id)
			dropped[i] = true
		}
	}
	if len(dropped) == 0 {
		return list, open
	}
	var kept []obligation
	for i, o := range list {
		if !dropped[i] {
			kept = append(kept, o)
		}
	}
	return kept, open - len(dropped)
}

// newerRequest says a was made after b. A request with no known time is the older one.
func newerRequest(a, b obligation) bool {
	switch {
	case a.at == nil:
		return false
	case b.at == nil:
		return true
	default:
		return a.at.After(*b.at)
	}
}

// readinessContradicted reports that a signal against a buy was detected after
// the newest piece of readiness. The buyer's newer evidence then decides, and
// the readiness found before it no longer suggests a call.
func readinessContradicted(x standingExtras, pieces []signals.Readiness) bool {
	if x.contradictedAt == nil || len(pieces) == 0 {
		return false
	}
	return deadline.Passed(&pieces[0].At, *x.contradictedAt)
}

// Sort puts standings in the order Home lists them: state first, then Compare's
// due time or event time. Standings that tie keep the order of their deal ids,
// so the list is the same on every read. The softer signals of #14868 refine
// ties later; no amount enters.
func Sort(list []Standing) {
	slices.SortStableFunc(list, func(a, b Standing) int {
		if c := Compare(a, b); c != 0 {
			return c
		}
		return bytes.Compare(a.DealID[:], b.DealID[:])
	})
}

// reminderHeldByAnother reports a request whose reminder exists but is not in
// the deal owner's tasks: it is a colleague's to answer.
func reminderHeldByAnother(request crmcontracts.Activity) bool {
	return request.EmailSummary != nil && request.EmailSummary.RequestHasReminder != nil && *request.EmailSummary.RequestHasReminder
}

// taskDue is a task's due moment. A task dated by day is due at the end of it.
func taskDue(task activities.OpenTask, loc *time.Location) (*time.Time, bool) {
	if task.DueAt == nil {
		return nil, false
	}
	if task.SourceSystem == activities.EmailRequestTaskSource && !task.DueHasTime {
		// A request's reminder stores the end of the day in the seat's own zone.
		due := *task.DueAt
		return &due, false
	}
	if task.DueHasTime {
		due := *task.DueAt
		return &due, true
	}
	day := *task.DueAt
	if task.DueIntent != nil && len(task.DueIntent.WallClock) >= len(time.DateOnly) {
		if parsed, err := time.ParseInLocation(time.DateOnly, task.DueIntent.WallClock[:len(time.DateOnly)], loc); err == nil {
			day = parsed
		}
	}
	end := dayEnd(day, loc).Add(-time.Second)
	return &end, false
}
