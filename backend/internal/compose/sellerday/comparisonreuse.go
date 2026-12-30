// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const (
	trialCheck = "check"
	trialTask  = "task"
)

// A lead has fields beyond the saved summary. Release them only with the exact
// revision that supplied the summary, under the current reader's permissions.
type savedDecision struct {
	revision ids.UUID
	decision homereview.Decision
}

func (w *trialWidgets) reuse(ctx context.Context, tx pgx.Tx, fact homereview.Fact, p AdviceProposal) error {
	id := fact.ID
	saved, ok := w.saved[id]
	if !ok || p.Expected == 0 {
		return nil
	}
	at := AdviceRead{Facts: p.Facts, Rules: p.Rules, Now: p.Judged, Zone: p.ReaderZone}
	at.When.DueOn = saved.decision.Review
	v, err := CurrentAdvice(ctx, tx, p.Line, at)
	if err != nil {
		return err
	}
	if v.ID != saved.revision || v.Revision != p.Expected {
		return nil
	}
	if saved.decision.NeedsJudgment(fact, v.Judged, p.Judged) {
		return nil
	}
	switch v.Validity.Reason {
	case homereview.AdviceCurrent:
		if saved.decision.DatedWording(p.Judged.Format(time.DateOnly)) {
			w.expired[id] = true
			return nil
		}
		if !v.Validity.AllowAction {
			return nil
		}
		d := saved.decision
		d.Action, d.Why, d.Review = v.Summary.Action, v.Summary.Reason, v.Summary.When.DueOn
		w.reused[id] = d
	case homereview.AdviceAged, homereview.AdviceDeadline:
		w.expired[id] = true
	}
	return nil
}

// Keep the reference form on the complete portfolio. Only questions needing
// judgment belong in the model request, which has its own temporary aliases.
func (w *trialWidgets) questions(in homereview.Input) (homereview.Input, []homereview.Decision) {
	pending := in
	pending.Facts = make([]homereview.Fact, 0, len(in.Facts))
	var ready []homereview.Decision
	for _, fact := range in.Facts {
		if w.expired[fact.ID] {
			continue
		}
		if d, ok := w.reused[fact.ID]; ok {
			ready = append(ready, d)
			continue
		}
		title := strings.TrimSpace(in.TaskTitles[fact.ID])
		if title != "" && standaloneTask(in, fact) {
			action := "routine"
			if fact.Due != "" && fact.Due <= in.Day {
				action = trialCheck
			}
			ready = append(ready, homereview.Decision{ID: fact.ID, Action: action, Why: title, JudgedDay: in.Day})
			continue
		}
		pending.Facts = append(pending.Facts, fact)
	}
	return pending, ready
}

func standaloneTask(in homereview.Input, f homereview.Fact) bool {
	if f.Kind != trialTask || f.Owner != "me" || !f.Obligation || f.SourceActivity != "" || f.Record != "" || f.Thread != "" || f.WaitingUntil != "" || len(f.Entries)+len(f.Documents)+len(in.Dependencies[f.ID]) > 0 {
		return false
	}
	if f.Due != "" {
		if _, err := time.Parse(time.DateOnly, f.Due); err != nil {
			return false
		}
	}
	return true
}

func (c *Comparison) candidateBatch(ctx context.Context, item *comparisonCaseRecord, in homereview.Input, local time.Time, full *homereview.Review, usage *TrialUsage) homereview.Result {
	pending := in
	var ready []homereview.Decision
	if item.widgets != nil {
		pending, ready = item.widgets.questions(in)
		item.lineFailures += len(item.widgets.expired)
	}
	result := full.Empty()
	if len(pending.Facts) > 0 {
		proposed, ok := c.askPending(ctx, item, pending, local, usage)
		if ok {
			result.Decisions, result.First = proposed.Decisions, proposed.First
		} else {
			item.lineFailures += len(pending.Facts)
		}
	}
	if !c.canReview(ctx, item) {
		return full.Empty()
	}
	result.Decisions = slices.Concat(ready, result.Decisions)
	if result.First == "" {
		for _, d := range ready {
			if d.Action == "act" || d.Action == trialCheck {
				result.First = d.ID
				break
			}
		}
	}
	return c.widgetAnswers(ctx, item, result)
}

func (c *Comparison) askPending(ctx context.Context, item *comparisonCaseRecord, pending homereview.Input, local time.Time, usage *TrialUsage) (homereview.Result, bool) {
	review, err := homereview.Prepare(pending, local)
	if err != nil || !c.canReview(ctx, item) {
		return homereview.Result{}, false
	}
	prompt := TrialPrompt{Subjects: review.Subjects(), Evaluation: c.plan.ID, Attempt: item.id, MaxMicros: c.plan.MaxCallMicros, Language: pending.Language, Evidence: review.Evidence, HasLeads: review.HasLeads()}
	usage.Known = false
	reply, err := c.generate(ctx, prompt)
	*usage = reply.Usage
	if usage.Calls > usage.Hits {
		item.requestEvidence = review.Evidence
	}
	if err != nil || len(reply.Answer) > 64<<10 {
		return homereview.Result{}, false
	}
	proposed, err := review.Accept(CandidateAnswer(reply.Answer))
	if err != nil || !candidateAccepted(ctx, pending, proposed) {
		return homereview.Result{}, false
	}
	return proposed, true
}
