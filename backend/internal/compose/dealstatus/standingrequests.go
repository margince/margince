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
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/requestkey"
)

// mergeSameRequest keeps one request for a thing the buyer asked twice.
// Two requests are the same when one buyer asked for the same action once by
// mail and once aloud in a call. Two asks of one channel stay two, and so do
// asks of different buyers. The newer source decides, the older folds into it.
func mergeSameRequest(list []obligation, open int, x standingExtras) ([]obligation, int) {
	dropped := map[int]bool{}
	for _, byChannel := range newestRequestByChannel(list, x) {
		mail, hasMail := byChannel[false]
		call, hasCall := byChannel[true]
		if !hasMail || !hasCall {
			continue
		}
		keep, fold := mail, call
		if newerRequest(list[call], list[mail]) {
			keep, fold = call, mail
		}
		list[keep].folded = append(append(list[keep].folded, list[fold].id), list[fold].folded...)
		dropped[fold] = true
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

// sameRequest names one buyer's ask of one action, whatever channel carried it.
type sameRequest struct {
	action requestkey.Action
	buyer  string
}

// newestRequestByChannel indexes the newest request of each ask, by whether it
// was spoken in a call or meeting (true) or written in mail (false).
func newestRequestByChannel(list []obligation, x standingExtras) map[sameRequest]map[bool]int {
	newest := map[sameRequest]map[bool]int{}
	for i, o := range list {
		source := x.sources[o.id]
		action := requestkey.Of(source.Words)
		if !o.request || action == requestkey.ActionNone || source.Correspondent == "" {
			continue
		}
		k, spoken := sameRequest{action, source.Correspondent}, source.Kind == string(crmcontracts.ActivityKindCall) || source.Kind == string(crmcontracts.ActivityKindMeeting)
		if newest[k] == nil {
			newest[k] = map[bool]int{}
		}
		if j, seen := newest[k][spoken]; !seen || newerRequest(o, list[j]) {
			newest[k][spoken] = i
		}
	}
	return newest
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
	newest := pieces[0].At
	for _, piece := range pieces {
		if piece.At.After(newest) {
			newest = piece.At
		}
	}
	return deadline.Passed(&newest, *x.contradictedAt)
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

// withoutFolded drops the requests folded into another one, so a merged
// request counts once among the ids a reader is shown.
func withoutFolded(requestIDs []ids.UUID, kept []obligation) []ids.UUID {
	folded := map[ids.UUID]bool{}
	for _, o := range kept {
		for _, id := range o.folded {
			folded[id] = true
		}
	}
	if len(folded) == 0 {
		return requestIDs
	}
	out := make([]ids.UUID, 0, len(requestIDs))
	for _, id := range requestIDs {
		if !folded[id] {
			out = append(out, id)
		}
	}
	return out
}
