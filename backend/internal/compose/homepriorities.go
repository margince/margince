// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"cmp"
	"slices"

	"github.com/margince/margince/backend/internal/compose/attention"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/homereview"
)

type homePriorities struct {
	review   crmcontracts.HomeReview
	position map[string]int
}

func personalPriorities(result homereview.Result, found bool) homePriorities {
	p := homePriorities{review: crmcontracts.HomeReview{Coverage: crmcontracts.HomeReviewCoverageUnavailable, Decisions: []crmcontracts.HomeDecision{}}}
	if !found {
		return p
	}
	p.review.Revision = &result.Revision
	p.review.AsOf = &result.At
	if !result.Next.IsZero() {
		p.review.NextReview = &result.Next
	}
	p.review.Coverage = crmcontracts.HomeReviewCoverageComplete
	if result.Partial || len(result.Unassessed) > 0 {
		p.review.Coverage = crmcontracts.HomeReviewCoveragePartial
	}
	p.position = make(map[string]int, len(result.Decisions))
	for _, d := range result.Decisions {
		action := crmcontracts.HomeDecisionAction(d.Action)
		if !action.Valid() {
			p.review.Coverage = crmcontracts.HomeReviewCoveragePartial
			continue
		}
		p.review.Decisions = append(p.review.Decisions, crmcontracts.HomeDecision{Obligation: d.ID, Action: action, Why: d.Why})
		p.position[d.ID] = len(p.review.Decisions)
		if d.ID == result.First && (action == crmcontracts.HomeDecisionActionAct || action == crmcontracts.HomeDecisionActionCheck) {
			p.review.First = &result.First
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

func (p homePriorities) order(rows []crmcontracts.HomeDealRow) {
	ranks := attention.ReviewedRanks(&p.review)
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

// Advice is display text. Only the record's own permitted task can supply a task button.
func (p homePriorities) describe(row *crmcontracts.HomeDealRow) {
	if row.NotRight != nil || row.PauseEndsAt != nil || row.Source.DeliveryIssue != nil {
		return
	}
	at := p.position[reviewKey(*row)]
	if at == 0 {
		return
	}
	d := p.review.Decisions[at-1]
	if d.Action == crmcontracts.HomeDecisionActionUnknown {
		return
	}
	task := row.Action != nil && row.Action.Kind == crmcontracts.HomeDealActionKindOpenTask
	owed := task || row.State == crmcontracts.HomeDealRowStateActNow || row.Source.Kind == crmcontracts.HomeDealSourceKindRequest ||
		row.Source.Kind == crmcontracts.HomeDealSourceKindTask || row.Due != nil && row.Due.Owner == crmcontracts.HomeDealDueOwnerSeller
	if owed && d.Action != crmcontracts.HomeDecisionActionAct && d.Action != crmcontracts.HomeDecisionActionRoutine {
		return
	}
	if !task && (d.Action == crmcontracts.HomeDecisionActionWait || d.Action == crmcontracts.HomeDecisionActionSkip) {
		row.State = crmcontracts.HomeDealRowStateWaiting
		row.Action = nil
		row.CountsForToday = false
	}
	if !task && d.Action == crmcontracts.HomeDecisionActionCheck {
		row.Contact = nil
		row.Action = nil
		row.CountsForToday = false
	}
	if d.Why != "" {
		row.Sentence = crmcontracts.HomeDealSentence{Text: d.Why, MadeBy: crmcontracts.HomeDealSentenceMadeByModel, MadeAt: *p.review.AsOf}
		row.AssessmentPending = nil
	}
}
