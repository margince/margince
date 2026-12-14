// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"slices"
	"time"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/signals"
	"github.com/margince/margince/backend/internal/shared/kernel/buyerreadiness"
	"github.com/margince/margince/backend/internal/shared/kernel/deadline"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// The readiness a suggestion rests on: one piece per message, fresh enough,
// and not yet taken up by the seller.

// distinctReadiness keeps one piece of readiness per message, the newest
// first. Two sentences of one mail are one piece of evidence. A soft kind wins
// over a firmer one from the same message, so Home can still name it.
func distinctReadiness(list []signals.Readiness) []signals.Readiness {
	kept := map[ids.UUID]int{}
	var out []signals.Readiness
	for _, row := range list {
		i, seen := kept[row.ActivityID]
		switch {
		case !seen:
			kept[row.ActivityID] = len(out)
			out = append(out, row)
		case buyerreadiness.Soft(row.Kind) && !buyerreadiness.Soft(out[i].Kind):
			out[i] = row
		}
	}
	slices.SortStableFunc(out, func(a, b signals.Readiness) int { return b.At.Compare(a.At) })
	return out
}

// readinessMaxAge is how old a piece of readiness may be and still count
// toward a suggestion. Older words no longer say what the buyer wants now.
const readinessMaxAge = 30 * 24 * time.Hour

// freshReadiness keeps the pieces no older than readinessMaxAge.
func freshReadiness(f facts, pieces []signals.Readiness) []signals.Readiness {
	var out []signals.Readiness
	for _, piece := range pieces {
		if !piece.At.Before(f.now.Add(-readinessMaxAge)) {
			out = append(out, piece)
		}
	}
	return out
}

// readinessStale reports that the seller has been in touch since the newest
// readiness was found. The suggestion has then been taken up.
func readinessStale(f facts, pieces []signals.Readiness) bool {
	last := f.lastExchange
	if last == nil || len(pieces) == 0 {
		return false
	}
	ours, known := activities.WroteItOurSide(*last)
	return known && ours && deadline.Passed(&pieces[0].At, last.OccurredAt)
}
