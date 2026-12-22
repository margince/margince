// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Keep the highest ranked live row and give it the brief's response controls.
// The contact and assignment filters must run before choosing that row.
func foldBriefIntoRisk(rows []ranked) []ranked {
	first := map[ids.UUID]int{}
	var briefs []ranked
	kept := rows[:0]
	for _, row := range rows {
		if subject := row.item.Subject; subject != nil && subject.Type == subjectDeal {
			if row.item.Source == crmcontracts.WorklistItemSourceBriefItem {
				briefs = append(briefs, row)
				continue
			}
			id := ids.UUID(subject.Id)
			if _, found := first[id]; !found {
				first[id] = len(kept)
			}
		}
		kept = append(kept, row)
	}
	for _, brief := range briefs {
		if at, found := first[ids.UUID(brief.item.Subject.Id)]; found {
			carryBriefOnto(&kept[at], brief)
		} else {
			kept = append(kept, brief)
		}
	}
	return kept
}

func carryBriefOnto(survivor *ranked, brief ranked) {
	id, err := ids.Parse(brief.item.Id)
	if err != nil {
		// A brief row whose own id will not parse is a row whose verbs could not
		// be addressed anyway. The duplicate is still folded away; what is lost
		// is the routing, which was already lost.
		return
	}
	named := openapi_types.UUID(id)
	offered := make([]crmcontracts.WorklistItemBriefActions, 0, 2)
	for _, verb := range brief.item.Actions {
		if declining := crmcontracts.WorklistItemBriefActions(verb); declining.Valid() {
			offered = append(offered, declining)
		}
	}
	survivor.item.BriefItemId = &named
	survivor.item.BriefActions = &offered
	survivor.opportunity = brief.opportunity
}

func stampOpportunity(rows []ranked, scores map[ids.UUID]float64) []ranked {
	if len(scores) == 0 {
		return rows
	}
	for at := range rows {
		item := rows[at].item
		if item.Subject == nil || item.Subject.Type != subjectDeal {
			continue
		}
		if score, ranked := scores[ids.UUID(item.Subject.Id)]; ranked {
			rows[at].opportunity = score
		}
	}
	return rows
}

// Measure the material event against the data cutoff. Generation and
// sorting can both use later timestamps unrelated to the change.
func markChangedSinceBrief(rows []ranked, cutoff time.Time) []ranked {
	if cutoff.IsZero() {
		return rows
	}
	for at := range rows {
		occurred := rows[at].item.OccurredAt
		if occurred == nil {
			// A row with no material moment cannot answer this question. Absent
			// rather than false: false would claim the night saw something the
			// row cannot date.
			continue
		}
		changed := occurred.After(cutoff)
		rows[at].item.ChangedSinceBrief = &changed
	}
	return rows
}
