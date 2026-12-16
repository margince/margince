// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"cmp"
	"slices"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/homereview"
)

// HomePriorities keeps the review and the deal rows in the same order.
type HomePriorities struct {
	Review   crmcontracts.HomeReview
	position map[string]int
}

// PersonalPriorities leaves unassessed work visible when a review is missing or partial.
func PersonalPriorities(result homereview.Result, found bool) HomePriorities {
	p := HomePriorities{Review: crmcontracts.HomeReview{Coverage: crmcontracts.HomeReviewCoverageUnavailable, Decisions: []crmcontracts.HomeDecision{}}}
	if !found {
		return p
	}
	p.Review.Revision = &result.Revision
	p.Review.AsOf = &result.At
	if !result.Next.IsZero() {
		p.Review.NextReview = &result.Next
	}
	p.Review.Coverage = crmcontracts.HomeReviewCoverageComplete
	if result.Partial || len(result.Unassessed) > 0 {
		p.Review.Coverage = crmcontracts.HomeReviewCoveragePartial
	}
	p.position = make(map[string]int, len(result.Decisions))
	for _, d := range result.Decisions {
		action := crmcontracts.HomeDecisionAction(d.Action)
		if !action.Valid() {
			p.Review.Coverage = crmcontracts.HomeReviewCoveragePartial
			continue
		}
		if action == crmcontracts.HomeDecisionActionSkip {
			d.Why = ""
		}
		p.Review.Decisions = append(p.Review.Decisions, crmcontracts.HomeDecision{Obligation: d.ID, Action: action, Why: d.Why})
		p.position[d.ID] = len(p.Review.Decisions)
		if d.ID == result.First && (action == crmcontracts.HomeDecisionActionAct || action == crmcontracts.HomeDecisionActionCheck) {
			p.Review.First = &result.First
		}
	}
	return p
}

func reviewKey(row crmcontracts.HomeDealRow) string {
	if row.Action != nil && row.Action.TaskId != nil {
		return "activity:" + row.Action.TaskId.String()
	}
	return "deal:" + row.Id.String()
}

// Order reserves the first rows for actionable decisions and preserves ties.
func (p HomePriorities) Order(rows []crmcontracts.HomeDealRow) {
	ranks := ReviewedRanks(&p.Review)
	if len(ranks) == 0 {
		return
	}
	slices.SortStableFunc(rows, func(a, b crmcontracts.HomeDealRow) int {
		return cmp.Compare(ranks[reviewKey(b)], ranks[reviewKey(a)])
	})
	for i := range rows {
		rows[i].Rank = i
	}
}

func sellerOwesAction(row *crmcontracts.HomeDealRow) bool {
	task := row.Action != nil && row.Action.Kind == crmcontracts.HomeDealActionKindOpenTask
	return task || row.State == crmcontracts.HomeDealRowStateActNow || row.Source.Kind == crmcontracts.HomeDealSourceKindRequest ||
		row.Source.Kind == crmcontracts.HomeDealSourceKindTask || row.Due != nil && row.Due.Owner == crmcontracts.HomeDealDueOwnerSeller
}

// Describe may explain a task, but cannot replace or dismiss a recorded obligation.
func (p HomePriorities) Describe(row *crmcontracts.HomeDealRow, received time.Time) {
	if row.NotRight != nil || row.PauseEndsAt != nil || row.Source.DeliveryIssue != nil {
		return
	}
	at := p.position[reviewKey(*row)]
	if at == 0 {
		return
	}
	d := p.Review.Decisions[at-1]
	// Mail can arrive after the review even when the sender wrote it before.
	pending := p.Review.Coverage == crmcontracts.HomeReviewCoveragePending
	newer := pending && (received.After(*p.Review.AsOf) || row.Source.At != nil && row.Source.At.After(*p.Review.AsOf))
	if newer && row.Sentence.Text != "" {
		p.Review.Decisions[at-1].Action = crmcontracts.HomeDecisionActionUnknown
		p.Review.Decisions[at-1].Why = ""
		return
	}
	if !canDescribe(row, d.Action) {
		return
	}
	if !pending || !newer && row.Source.At != nil {
		applyReviewAction(row, d.Action)
	}
	if d.Why != "" {
		row.Sentence = crmcontracts.HomeDealSentence{Text: d.Why, MadeBy: crmcontracts.HomeDealSentenceMadeByModel, MadeAt: *p.Review.AsOf}
		row.AssessmentPending = nil
	}
}

func canDescribe(row *crmcontracts.HomeDealRow, action crmcontracts.HomeDecisionAction) bool {
	if action == crmcontracts.HomeDecisionActionUnknown {
		return false
	}
	return !sellerOwesAction(row) || action == crmcontracts.HomeDecisionActionAct || action == crmcontracts.HomeDecisionActionRoutine
}

func applyReviewAction(row *crmcontracts.HomeDealRow, action crmcontracts.HomeDecisionAction) {
	switch action {
	case crmcontracts.HomeDecisionActionRoutine:
		if !sellerOwesAction(row) && row.Due == nil {
			row.CountsForToday = false
		}
	case crmcontracts.HomeDecisionActionWait, crmcontracts.HomeDecisionActionSkip:
		if action == crmcontracts.HomeDecisionActionSkip {
			row.Sentence.Text = ""
			row.AssessmentPending = nil
		}
		row.State = crmcontracts.HomeDealRowStateWaiting
		row.Action = nil
		row.CountsForToday = false
	case crmcontracts.HomeDecisionActionCheck:
		row.Contact = nil
		row.Action = nil
		row.CountsForToday = false
	}
}
