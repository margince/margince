// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"cmp"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/winprobability"
)

// HomePriorities keeps the review and the deal rows in the same order.
type HomePriorities struct {
	workVersions  map[string]string
	Review        crmcontracts.HomeReview
	position      map[string]int
	evidence      map[string]ids.UUID
	chances       map[string]winprobability.Chance
	probabilities map[string]int
}

// PersonalPriorities leaves unassessed work visible when a review is missing or partial.
func PersonalPriorities(result homereview.Result, found bool) HomePriorities {
	p := HomePriorities{Review: crmcontracts.HomeReview{Coverage: crmcontracts.HomeReviewCoverageUnavailable, Decisions: []crmcontracts.HomeDecision{}}}
	if !found {
		return p
	}
	p.workVersions = result.WorkVersions
	p.chances = result.WinChance
	p.probabilities = result.WinProbability
	p.Review.Revision = &result.Revision
	p.Review.AsOf = &result.At
	if !result.Next.IsZero() {
		p.Review.NextReview = &result.Next
	}
	p.Review.Coverage = crmcontracts.HomeReviewCoverageComplete
	// Partial already counts every unassessed fact but a mail that asks for nothing.
	if result.Partial {
		p.Review.Coverage = crmcontracts.HomeReviewCoveragePartial
	}
	p.position = make(map[string]int, len(result.Decisions))
	p.evidence = make(map[string]ids.UUID)
	for _, d := range result.Decisions {
		action := crmcontracts.HomeDecisionAction(d.Action)
		if !action.Valid() {
			p.Review.Coverage = crmcontracts.HomeReviewCoveragePartial
			continue
		}
		if strings.HasPrefix(d.ID, "lead:") {
			d.Why = d.LeadReason()
		} else if action == crmcontracts.HomeDecisionActionSkip {
			d.Why = ""
		}
		if strings.HasPrefix(d.ID, "deal:") && d.Evidence != "" {
			if source, err := ids.Parse(d.Evidence); err == nil {
				p.evidence[d.ID] = source
			}
		}
		decision := crmcontracts.HomeDecision{Obligation: d.ID, Action: action, Why: d.Why}
		decision.LeadIntent, decision.SuggestDeal = LeadAdvice(d)
		decision.LeadEngagement = leadEngagement(d)
		if actionable(decision) {
			decision.Headline = priorityHeadline(d.Why)
			if step := strings.TrimSpace(d.NextStep); step != "" && utf8.RuneCountInString(step) <= 72 {
				decision.Headline = &step
			}
			if d.ID == result.First {
				p.Review.First = &result.First
			}
		}
		p.Review.Decisions = append(p.Review.Decisions, decision)
		p.position[d.ID] = len(p.Review.Decisions)
	}
	return p
}

// The action is already in the reason. Older reviews may have no separate opening line.
func priorityHeadline(why string) *string {
	line, _, ok := strings.Cut(strings.TrimSpace(why), "\n")
	line = strings.TrimSpace(line)
	if !ok || line == "" || utf8.RuneCountInString(line) > 72 {
		return nil
	}
	return &line
}

// Citation identifies the activity supporting the deal recommendation.
func (p HomePriorities) Citation(deal ids.UUID) (ids.UUID, bool) {
	source, ok := p.evidence["deal:"+deal.String()]
	return source, ok
}

// CheckSources names the sources to recheck while a review is pending.
func (p HomePriorities) CheckSources() []ids.UUID {
	var out []ids.UUID
	for _, decision := range p.Review.Decisions {
		if p.workVersions[decision.Obligation] != "" || actionable(decision) && strings.HasPrefix(decision.Obligation, "activity:") {
			if id, err := ids.Parse(strings.TrimPrefix(decision.Obligation, "activity:")); err == nil {
				out = append(out, id)
			}
		}
		if source, ok := p.evidence[decision.Obligation]; ok && decision.Action == crmcontracts.HomeDecisionActionCheck {
			out = append(out, source)
		}
	}
	return out
}

// ReconcileDeals takes a complete portfolio or all the reviewed deals. A
// paused deal can still have a separate personal task.
func (p *HomePriorities) ReconcileDeals(open []deals.HomeDeal, now time.Time) {
	active := make(map[string]bool, len(open))
	for _, deal := range open {
		if deal.PauseEndsAt == nil || !deal.PauseEndsAt.After(now) {
			active["deal:"+deal.ID.String()] = true
		}
	}
	for i := range p.Review.Decisions {
		d := &p.Review.Decisions[i]
		if actionable(*d) && strings.HasPrefix(d.Obligation, "deal:") && !active[d.Obligation] {
			p.retire(d, "deal_inactive")
		}
	}
}

// ReviewedDeals identifies the deals to check before showing a ranked action.
func (p HomePriorities) ReviewedDeals() []ids.UUID {
	var out []ids.UUID
	for _, d := range p.Review.Decisions {
		if raw, ok := strings.CutPrefix(d.Obligation, "deal:"); ok && actionable(d) {
			if id, err := ids.Parse(raw); err == nil {
				out = append(out, id)
			}
		}
	}
	return out
}

// ReconcileChecks retires tasks finished between reviews, including manual tasks without a version.
func (p *HomePriorities) ReconcileChecks(sources map[ids.UUID]activities.HomeSource) {
	for i := range p.Review.Decisions {
		d := &p.Review.Decisions[i]
		if raw, task := strings.CutPrefix(d.Obligation, "activity:"); task {
			version := p.workVersions[d.Obligation]
			id, err := ids.Parse(raw)
			source, present := sources[id]
			switch {
			case err != nil || actionable(*d) && !present:
				p.retire(d, "task_unavailable")
			case source.TaskDone:
				p.retire(d, "task_completed")
			case version != "" && activities.ReviewVersion(source.FollowUpMove) != version:
				p.retire(d, "task_evidence_changed")
			}
		}
		if id, ok := p.evidence[d.Obligation]; ok && d.Action == crmcontracts.HomeDecisionActionCheck && sources[id].TaskDone {
			p.retire(d, "linked_task_completed")
		}
	}
}

// retire keeps Review.First on a retired obligation. The client can then tell a
// first that dropped out from a day without one, and promote the next action.
func (p *HomePriorities) retire(d *crmcontracts.HomeDecision, reason string) {
	if p.Review.Revision != nil && actionable(*d) {
		slog.Debug("Home priority withheld", "revision", *p.Review.Revision, "position", p.position[d.Obligation], "reason", reason)
	}
	d.Action, d.Why, d.Headline = crmcontracts.HomeDecisionActionUnknown, "", nil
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
	if len(ranks) != 0 {
		slices.SortStableFunc(rows, func(a, b crmcontracts.HomeDealRow) int {
			return cmp.Compare(ranks[reviewKey(b)], ranks[reviewKey(a)])
		})
		for i := range rows {
			rows[i].Rank = i
		}
	}
	p.omitRepeatedContext(rows)
}

// A repeated sentence with only the deal name changed adds nothing to a quiet
// row at the same company. Keep the underlying decisions for coverage and later review.
func (p HomePriorities) omitRepeatedContext(rows []crmcontracts.HomeDealRow) {
	seen := make(map[string]bool)
	for i := range rows {
		row := &rows[i]
		if !p.quietColleagueNote(row) {
			continue
		}
		text := row.Sentence.Text
		if row.Name != "" {
			text = strings.TrimPrefix(text, row.Name+": ")
		}
		key := row.Company.Id.String() + ":" + text
		if seen[key] {
			row.Sentence.Text = ""
		}
		seen[key] = true
	}
}

func (p HomePriorities) quietColleagueNote(row *crmcontracts.HomeDealRow) bool {
	if row.Company == nil || !colleagueContext(row) || row.Due != nil || row.CountsForToday || sellerOwesAction(row) {
		return false
	}
	if row.Source.At != nil || row.Source.Ref != nil || row.Sentence.MadeBy != crmcontracts.HomeDealSentenceMadeByModel || row.Sentence.Text == "" {
		return false
	}
	at, contextOnly := p.decisionPosition(row)
	_, cited := p.evidence[reviewKey(*row)]
	return !cited && at > 0 && !contextOnly && p.Review.Decisions[at-1].Action == crmcontracts.HomeDecisionActionRoutine
}

func sellerOwesAction(row *crmcontracts.HomeDealRow) bool {
	task := row.Action != nil && row.Action.Kind == crmcontracts.HomeDealActionKindOpenTask
	return task || row.State == crmcontracts.HomeDealRowStateActNow || row.Source.Kind == crmcontracts.HomeDealSourceKindRequest ||
		row.Source.Kind == crmcontracts.HomeDealSourceKindTask || row.Due != nil && row.Due.Owner == crmcontracts.HomeDealDueOwnerSeller
}

// Describe may explain a task, but cannot replace or dismiss a recorded obligation.
func (p *HomePriorities) Describe(row *crmcontracts.HomeDealRow, received time.Time) (usedDealAdvice bool) {
	p.describeChance(row)
	if row.PauseEndsAt != nil {
		// A separate task stays available in the worklist during a deal pause.
		row.PrivateCheck, row.CountsForToday = nil, false
		if at := p.position["deal:"+row.Id.String()]; at > 0 {
			p.retire(&p.Review.Decisions[at-1], "deal_paused")
		}
		return
	}
	if row.NotRight != nil || row.Source.DeliveryIssue != nil {
		return
	}
	return p.describeDecision(row, received)
}

func (p HomePriorities) describeChance(row *crmcontracts.HomeDealRow) {
	if chance, ok := p.chances[row.Id.String()]; ok {
		row.WinProbability = &chance.Percent
		source := crmcontracts.HomeDealRowWinProbabilitySource(chance.Source)
		if source.Valid() {
			row.WinProbabilitySource = &source
			row.WinChance = deals.WireWinChance(chance)
		}
	} else if percent, ok := p.probabilities[row.Id.String()]; ok {
		row.WinProbability = &percent
	}
}

// A task keeps its action. If the review only covered the deal, its
// context may explain the next step without dismissing that task.
func (p HomePriorities) decisionPosition(row *crmcontracts.HomeDealRow) (at int, contextOnly bool) {
	at = p.position[reviewKey(*row)]
	contextOnly = at == 0 && row.Action != nil && row.Action.TaskId != nil && row.Sentence.Text == ""
	if contextOnly {
		at = p.position["deal:"+row.Id.String()]
	}
	return at, contextOnly
}

// Mail can arrive after the review even when the sender wrote it before.
func (p HomePriorities) arrivedAfterReview(row *crmcontracts.HomeDealRow, received time.Time) bool {
	return received.After(*p.Review.AsOf) || row.Source.At != nil && row.Source.At.After(*p.Review.AsOf)
}

func (p *HomePriorities) describeDecision(row *crmcontracts.HomeDealRow, received time.Time) (usedDealAdvice bool) {
	at, contextOnly := p.decisionPosition(row)
	if at == 0 {
		return
	}
	d := p.Review.Decisions[at-1]
	pending := p.Review.Coverage == crmcontracts.HomeReviewCoveragePending
	if pending && p.arrivedAfterReview(row, received) {
		p.retire(&p.Review.Decisions[at-1], "new_deal_activity")
		return
	}
	if !canDescribe(row, d.Action) {
		return
	}
	safeRoutine := d.Action == crmcontracts.HomeDecisionActionRoutine && colleagueContext(row)
	if !contextOnly && (!pending || safeRoutine || row.Source.At != nil) {
		applyReviewAction(row, d.Action)
	}
	if d.Why != "" {
		row.Sentence = crmcontracts.HomeDealSentence{Text: d.Why, MadeBy: crmcontracts.HomeDealSentenceMadeByModel, MadeAt: *p.Review.AsOf}
		row.AssessmentPending = nil
		return !contextOnly && strings.HasPrefix(d.Obligation, "deal:")
	}
	return false
}

// canDescribe lets a check explain owed work: applyReviewAction keeps that work
// on the row, so the advice sits next to it instead of replacing it.
func canDescribe(row *crmcontracts.HomeDealRow, action crmcontracts.HomeDecisionAction) bool {
	switch action {
	case crmcontracts.HomeDecisionActionUnknown:
		return false
	case crmcontracts.HomeDecisionActionAct, crmcontracts.HomeDecisionActionRoutine, crmcontracts.HomeDecisionActionCheck:
		return true
	default:
		return !sellerOwesAction(row)
	}
}

func colleagueContext(row *crmcontracts.HomeDealRow) bool {
	return row.ReaderRole == crmcontracts.HomeDealRowReaderRoleAccountOwner || row.ReaderRole == crmcontracts.HomeDealRowReaderRoleViewer
}

func applyReviewAction(row *crmcontracts.HomeDealRow, action crmcontracts.HomeDecisionAction) {
	switch action {
	case crmcontracts.HomeDecisionActionRoutine:
		if !sellerOwesAction(row) && row.Due == nil {
			row.CountsForToday = false
			if row.Action != nil && (row.Action.Kind == crmcontracts.HomeDealActionKindEmail || row.Action.Kind == crmcontracts.HomeDealActionKindCall) && colleagueContext(row) {
				row.Contact, row.Action = nil, nil
			}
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
		row.PrivateCheck = new(true)
		row.CountsForToday = true
		if sellerOwesAction(row) {
			return
		}
		row.Contact = nil
		row.Action = nil
	}
}

// LeadAdvice projects the same validated decision on Home and the lead.
func LeadAdvice(d homereview.Decision) (*crmcontracts.LeadIntent, *bool) {
	intent := crmcontracts.LeadIntent(d.LeadIntent)
	if !intent.Valid() || !strings.HasPrefix(d.ID, "lead:") {
		return nil, nil
	}
	if intent == crmcontracts.LeadIntentBuyer && d.SuggestDeal {
		return &intent, new(true)
	}
	return &intent, nil
}
