// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"slices"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const (
	// workNextLimit is how many deals Home proposes at most.
	workNextLimit = 3
	// workNextQuiet is how long a deal must have been without an exchange to be
	// proposed. A fresher one waits for the buyer, and nagging is not work.
	workNextQuiet = 7 * 24 * time.Hour
	// workNextPlanned is how soon a dated item makes a deal already planned.
	workNextPlanned = 48 * time.Hour
)

func needsReaderNow(row crmcontracts.HomeDealRow) bool {
	if row.PauseEndsAt != nil || !row.CountsForToday {
		return false
	}
	if row.PrivateCheck != nil && *row.PrivateCheck {
		return true
	}
	switch row.State {
	case crmcontracts.HomeDealRowStateActNow, crmcontracts.HomeDealRowStateSuggested, crmcontracts.HomeDealRowStateReview:
		return true
	}
	return false
}

// workNextEligible says a row may be proposed. It is the reader's own deal,
// held by no state of its own, with no exchange for a week and not planned.
func workNextEligible(row crmcontracts.HomeDealRow, lastExchange time.Time, now time.Time) bool {
	if row.State != crmcontracts.HomeDealRowStateScheduled && row.State != crmcontracts.HomeDealRowStateWaiting {
		return false
	}
	if row.Source.DeliveryIssue != nil || row.PauseEndsAt != nil || row.AssessmentPending != nil && *row.AssessmentPending || row.NotRight != nil || row.Colleague != nil && row.Colleague.Answering != nil {
		return false
	}
	if row.ReaderRole != crmcontracts.HomeDealRowReaderRoleDealOwner && row.ReaderRole != crmcontracts.HomeDealRowReaderRoleBoth {
		return false
	}
	if !lastExchange.IsZero() && now.Sub(lastExchange) < workNextQuiet {
		return false
	}
	return row.Due == nil || row.Due.At.Sub(now) > workNextPlanned
}

// WorkNext offers routine work only when no buyer needs an answer today.
func (p HomePriorities) WorkNext(rows []crmcontracts.HomeDealRow, lastExchange map[ids.UUID]time.Time, now time.Time) []crmcontracts.HomeWorkNext {
	if len(p.position) == 0 || lastExchange == nil || slices.ContainsFunc(rows, needsReaderNow) {
		return nil
	}
	var out []crmcontracts.HomeWorkNext
	for _, row := range rows {
		at := p.position[reviewKey(row)]
		if at == 0 || !workNextEligible(row, lastExchange[ids.UUID(row.Id)], now) {
			continue
		}
		d := p.Review.Decisions[at-1]
		if d.Action != crmcontracts.HomeDecisionActionRoutine || d.Why == "" {
			continue
		}
		next := crmcontracts.HomeWorkNext{Id: row.Id, Name: row.Name, Reason: d.Why}
		if row.Company != nil {
			next.Company = &row.Company.Name
		}
		out = append(out, next)
		if len(out) == workNextLimit {
			break
		}
	}
	return out
}
