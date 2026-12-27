// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"context"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/dealstatus"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/winprobability"
)

// HomePriorities keeps the review and the deal rows in the same order.
type HomePriorities struct {
	workVersions  map[string]string
	deferred      map[string]string
	Review        briefapi.HomeReview
	position      map[string]int
	evidence      map[string]ids.UUID
	chances       map[string]winprobability.Chance
	probabilities map[string]int
	live          map[ids.UUID]winprobability.Chance
}

// PersonalPriorities leaves unassessed work visible when a review is missing or partial.
func PersonalPriorities(result homereview.Result, found bool) HomePriorities {
	p := HomePriorities{Review: briefapi.HomeReview{Coverage: briefapi.HomeReviewCoverageUnavailable, Decisions: []briefapi.HomeDecision{}}}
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
	p.Review.Coverage = briefapi.HomeReviewCoverageComplete
	// Partial already counts every unassessed fact but a mail that asks for nothing.
	if result.Partial {
		p.Review.Coverage = briefapi.HomeReviewCoveragePartial
	}
	p.position = make(map[string]int, len(result.Decisions))
	p.deferred = make(map[string]string)
	p.evidence = make(map[string]ids.UUID)
	for _, d := range result.Decisions {
		action := briefapi.HomeDecisionAction(d.Action)
		if !action.Valid() {
			p.Review.Coverage = briefapi.HomeReviewCoveragePartial
			continue
		}
		switch {
		case d.PriorityOnly:
			d = homereview.Decision{ID: d.ID, Action: d.Action, Why: d.Why, PriorityOnly: true}
		case strings.HasPrefix(d.ID, "lead:"):
			d.Why = leadAdviceText(d)
		case action == briefapi.HomeDecisionActionSkip:
			d.Why = ""
		}
		if strings.HasPrefix(d.ID, "deal:") && d.Evidence != "" {
			if source, err := ids.Parse(d.Evidence); err == nil {
				p.evidence[d.ID] = source
			}
		}
		if d.Review != "" && (action == briefapi.HomeDecisionActionWait || action == briefapi.HomeDecisionActionRoutine) {
			p.deferred[d.ID] = d.Review
		}
		decision := briefapi.HomeDecision{Obligation: d.ID, Action: action, Why: d.Why}
		if d.PriorityOnly {
			decision.PriorityOnly = new(true)
		}
		decision.LeadIntent, decision.SuggestDeal = LeadAdvice(d)
		decision.LeadEngagement = leadEngagement(d)
		if actionable(decision) {
			if !d.PriorityOnly {
				decision.Headline = priorityHeadline(d.Why)
			}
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
		if source, ok := p.evidence[decision.Obligation]; ok && actionable(decision) {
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
func (p *HomePriorities) ReconcileChecks(sources map[ids.UUID]activities.HomeSource, now time.Time) {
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
			case source.PastDealSuggestion:
				p.retire(d, "deal_closed")
			case version != "" && activities.ReviewVersion(source.FollowUpMove) != version:
				p.retire(d, "task_evidence_changed")
			}
		}
		if id, ok := p.evidence[d.Obligation]; ok && actionable(*d) {
			source := sources[id]
			switch {
			case source.AnsweredBy(now):
				p.retire(d, "reply_settled")
			case source.PastDealSuggestion:
				p.retire(d, "deal_closed")
			case source.TaskDone:
				p.retire(d, "linked_task_completed")
			}
		}
	}
}

// retire keeps Review.First on a retired obligation. The client can then tell a
// first that dropped out from a day without one, and promote the next action.
func (p *HomePriorities) retire(d *briefapi.HomeDecision, reason string) {
	if p.Review.Revision != nil && actionable(*d) {
		slog.Debug("Home priority withheld", "revision", *p.Review.Revision, "position", p.position[d.Obligation], "reason", reason)
	}
	d.Action, d.Why, d.Headline = briefapi.HomeDecisionActionUnknown, "", nil
}

func reviewKey(row commonapi.HomeDealRow) string {
	if row.Action != nil && row.Action.TaskId != nil {
		return "activity:" + row.Action.TaskId.String()
	}
	return "deal:" + row.Id.String()
}

func singleBuyerRequest(row *commonapi.HomeDealRow) bool {
	return row.Source.Kind == commonapi.HomeDealSourceKindRequest && row.Source.Ref != nil &&
		row.Action != nil && row.Action.Kind == commonapi.HomeDealActionKindCreateTask && row.Action.TaskId == nil &&
		row.Due != nil && row.Due.Owner == commonapi.HomeDealDueOwnerBuyer && row.MoreRequests == 0 && !row.MoreRequestsAtLeast &&
		row.NotRight == nil && row.Source.DeliveryIssue == nil && row.PauseEndsAt == nil
}

// A buyer asking us to wait can also look like a fresh request. Only defer
// that exact message when both decisions agree and no other work is due.
func (p HomePriorities) deferRequest(row *commonapi.HomeDealRow, today string) bool {
	if !singleBuyerRequest(row) {
		return false
	}
	key := reviewKey(*row)
	until := p.deferred[key]
	if until <= today || until != p.deferred["mail:"+row.Source.Ref.Id.String()] {
		return false
	}
	d := p.Review.Decisions[p.position[key]-1]
	if d.Action != briefapi.HomeDecisionActionWait || !hasReviewReason(d) {
		return false
	}
	applyReviewAction(row, d.Action)
	row.Due = nil
	row.Sentence = commonapi.HomeDealSentence{Text: d.Why, MadeBy: commonapi.HomeDealSentenceMadeByModel, MadeAt: *p.Review.AsOf}
	return true
}

// Order ranks the surviving advice after Describe has checked every deal.
func (p HomePriorities) Order(entries []dealstatus.HomeEntry, now time.Time, loc *time.Location) []commonapi.HomeDealRow {
	if p.Review.Coverage == briefapi.HomeReviewCoverageComplete && len(p.deferred) != 0 {
		today := now.In(loc).Format(time.DateOnly)
		for i := range entries {
			if p.deferRequest(entries[i].Row, today) {
				entries[i].Shown.State, entries[i].Shown.DueAt = dealstatus.StateWaiting, nil
			}
		}
	}
	if ranks := ReviewedRanks(&p.Review); len(ranks) != 0 {
		for i := range entries {
			entries[i].ReviewRank = ranks[reviewKey(*entries[i].Row)]
		}
	}
	dealstatus.OrderHome(entries, now, loc)
	rows := make([]commonapi.HomeDealRow, len(entries))
	for i, e := range entries {
		rows[i] = *e.Row
		rows[i].Rank = i
	}
	p.omitRepeatedContext(rows)
	return rows
}

// A repeated sentence with only the deal name changed adds nothing to a quiet
// row at the same company. Keep the underlying decisions for coverage and later review.
func (p HomePriorities) omitRepeatedContext(rows []commonapi.HomeDealRow) {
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

func (p HomePriorities) quietColleagueNote(row *commonapi.HomeDealRow) bool {
	if row.Company == nil || !colleagueContext(row) || row.Due != nil || row.CountsForToday || sellerOwesAction(row) {
		return false
	}
	if row.Source.At != nil || row.Source.Ref != nil || row.Sentence.MadeBy != commonapi.HomeDealSentenceMadeByModel || row.Sentence.Text == "" {
		return false
	}
	at, contextOnly := p.decisionPosition(row)
	_, cited := p.evidence[reviewKey(*row)]
	return !cited && at > 0 && !contextOnly && p.Review.Decisions[at-1].Action == briefapi.HomeDecisionActionRoutine
}

func sellerOwesAction(row *commonapi.HomeDealRow) bool {
	task := row.Action != nil && row.Action.Kind == commonapi.HomeDealActionKindOpenTask
	return task || row.State == commonapi.HomeDealRowStateActNow || row.Source.Kind == commonapi.HomeDealSourceKindRequest ||
		row.Source.Kind == commonapi.HomeDealSourceKindTask || row.Due != nil && row.Due.Owner == commonapi.HomeDealDueOwnerSeller
}

// Describe may explain a task, but cannot replace or dismiss a recorded obligation.
func (p *HomePriorities) Describe(row *commonapi.HomeDealRow, received time.Time) (usedDealAdvice bool) {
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

// ReadLiveChances reads, in one call, the win chance the Deals screens show now
// for each deal the review holds none for. The caller has admitted the deals.
func (p *HomePriorities) ReadLiveChances(ctx context.Context, tx pgx.Tx, now time.Time, open []deals.HomeDeal, read deals.WinChanceReader) error {
	var unreviewed []ids.UUID
	for _, deal := range open {
		key := deal.ID.String()
		_, explained := p.chances[key]
		_, bare := p.probabilities[key]
		if !explained && !bare {
			unreviewed = append(unreviewed, deal.ID)
		}
	}
	if len(unreviewed) == 0 {
		return nil
	}
	live, err := read(ctx, tx, now, unreviewed)
	if err != nil {
		return err
	}
	p.live = live
	return nil
}

func (p HomePriorities) describeChance(row *commonapi.HomeDealRow) {
	chance, ok := p.chances[row.Id.String()]
	if !ok {
		if percent, reviewed := p.probabilities[row.Id.String()]; reviewed {
			row.WinProbability = &percent
			return
		}
		if chance, ok = p.live[ids.UUID(row.Id)]; !ok {
			return
		}
	}
	row.WinProbability = &chance.Percent
	source := commonapi.HomeDealRowWinProbabilitySource(chance.Source)
	if source.Valid() {
		row.WinProbabilitySource = &source
		row.WinChance = deals.WireWinChance(chance)
	}
}

// A task keeps its action. If the review only covered the deal, its
// context may explain the next step without dismissing that task.
func (p HomePriorities) decisionPosition(row *commonapi.HomeDealRow) (at int, contextOnly bool) {
	at = p.position[reviewKey(*row)]
	contextOnly = at == 0 && row.Action != nil && row.Action.TaskId != nil && row.Sentence.Text == ""
	if contextOnly {
		at = p.position["deal:"+row.Id.String()]
	}
	return at, contextOnly
}

// Mail can arrive after the review even when the sender wrote it before.
func (p HomePriorities) arrivedAfterReview(row *commonapi.HomeDealRow, received time.Time) bool {
	return received.After(*p.Review.AsOf) || row.Source.At != nil && row.Source.At.After(*p.Review.AsOf)
}

func (p *HomePriorities) describeDecision(row *commonapi.HomeDealRow, received time.Time) (usedDealAdvice bool) {
	at, contextOnly := p.decisionPosition(row)
	if at == 0 {
		return
	}
	d := p.Review.Decisions[at-1]
	pending := p.Review.Coverage == briefapi.HomeReviewCoveragePending
	if pending && p.arrivedAfterReview(row, received) {
		p.retire(&p.Review.Decisions[at-1], "new_deal_activity")
		return
	}
	if !canDescribe(row, d.Action) {
		return
	}
	// A saved position for this exact task carries no new instruction to check the deal.
	if !contextOnly && d.PriorityOnly != nil && *d.PriorityOnly && row.Action != nil &&
		row.Action.Kind == commonapi.HomeDealActionKindOpenTask && row.Action.TaskId != nil {
		return
	}
	safeRoutine := d.Action == briefapi.HomeDecisionActionRoutine && colleagueContext(row)
	if !contextOnly && (!pending || safeRoutine || row.Source.At != nil) {
		applyReviewAction(row, d.Action)
	}
	if hasReviewReason(d) {
		row.Sentence = commonapi.HomeDealSentence{Text: d.Why, MadeBy: commonapi.HomeDealSentenceMadeByModel, MadeAt: *p.Review.AsOf}
		row.AssessmentPending = nil
		return !contextOnly && strings.HasPrefix(d.Obligation, "deal:")
	}
	return false
}

func hasReviewReason(d briefapi.HomeDecision) bool {
	return d.Why != "" && (d.PriorityOnly == nil || !*d.PriorityOnly)
}

// canDescribe lets a check explain owed work: applyReviewAction keeps that work
// on the row, so the advice sits next to it instead of replacing it.
func canDescribe(row *commonapi.HomeDealRow, action briefapi.HomeDecisionAction) bool {
	switch action {
	case briefapi.HomeDecisionActionUnknown:
		return false
	case briefapi.HomeDecisionActionAct, briefapi.HomeDecisionActionRoutine, briefapi.HomeDecisionActionCheck:
		return true
	default:
		return !sellerOwesAction(row)
	}
}

func colleagueContext(row *commonapi.HomeDealRow) bool {
	return row.ReaderRole == commonapi.HomeDealRowReaderRoleAccountOwner || row.ReaderRole == commonapi.HomeDealRowReaderRoleViewer
}

func applyReviewAction(row *commonapi.HomeDealRow, action briefapi.HomeDecisionAction) {
	switch action {
	case briefapi.HomeDecisionActionRoutine:
		if !sellerOwesAction(row) && row.Due == nil {
			row.CountsForToday = false
			if row.Action != nil && (row.Action.Kind == commonapi.HomeDealActionKindEmail || row.Action.Kind == commonapi.HomeDealActionKindCall) && colleagueContext(row) {
				row.Contact, row.Action = nil, nil
			}
		}
	case briefapi.HomeDecisionActionWait, briefapi.HomeDecisionActionSkip:
		if action == briefapi.HomeDecisionActionSkip {
			row.Sentence.Text, row.Sentence.StatesAbsence = "", nil
			row.AssessmentPending = nil
		}
		row.State = commonapi.HomeDealRowStateWaiting
		row.Action = nil
		row.CountsForToday = false
	case briefapi.HomeDecisionActionCheck:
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
func LeadAdvice(d homereview.Decision) (*commonapi.LeadIntent, *bool) {
	intent := commonapi.LeadIntent(d.LeadIntent)
	if !intent.Valid() || !strings.HasPrefix(d.ID, "lead:") {
		return nil, nil
	}
	if intent == commonapi.LeadIntentBuyer && d.SuggestDeal {
		return &intent, new(true)
	}
	return &intent, nil
}
