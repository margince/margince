// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"context"
	"errors"
	"math"

	"github.com/margince/margince/backend/internal/shared/ports/decision"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// ErrMailNotAttempted is safe to retry because the router never called a provider.
var ErrMailNotAttempted = errors.New("ai: mail dispatch refused before inference")

func beforeDispatchError(task Task, err error) error {
	if task != TaskMailAssessment {
		return err
	}
	return errors.Join(ErrMailNotAttempted, err)
}

// Mail routing requires the decision and review models to implement different contracts.
const (
	MailDecisionModel = geminiDecisionTwo
	MailReviewModel   = geminiHydrogen
)

// MailVerdict accepts a group atomically. The classifier uses the individual
// scores to choose the next question, including low-confidence answers.
func MailVerdict(q decision.Request, resp decision.Response) DecisionVerdict {
	// Gemini can omit the model. Use the same configured identity as the trace.
	served, _ := servedIdentity(providerGeminiDecision, q.Model, resp.ServedModel)
	if len(q.Questions) == 0 || resp.InputTokens <= 0 || q.Model != MailDecisionModel || served != MailDecisionModel {
		return DecisionOffEnum
	}
	for name := range q.Questions {
		if _, verdict := MailVote(q, resp, name, math.SmallestNonzeroFloat64); verdict != DecisionAccepted {
			return verdict
		}
	}
	return DecisionAccepted
}

func (b *binding) mailReviewLadder(ladder []Tier) []Tier {
	for _, t := range servableLadder(b, ladder) {
		m := b.routeMeta[t]
		if b.clients[t] != nil && MailStageSupported(m.provider, m.model, "strong") {
			return []Tier{t}
		}
	}
	return nil
}

// DecideMail has no implicit chat fallback. Only the owner policy can request
// a review, and each such call goes through the normal router again.
func (r *Router) DecideMail(ctx context.Context, task Task, site string, q decision.Request, subjects *model.Subjects) (decision.Response, error) {
	if task != TaskMailAssessment || q.Model != MailDecisionModel || len(q.Questions) == 0 {
		return decision.Response{}, beforeDispatchError(task, errors.New("ai: invalid mail decision"))
	}
	if err := r.admitSubjects(ctx, task, model.Request{Subjects: subjects}); err != nil {
		return decision.Response{}, beforeDispatchError(task, err)
	}
	b := r.bindingFor(task)
	if b.mailErr != nil {
		return decision.Response{}, beforeDispatchError(task, b.mailErr)
	}
	order, _ := b.ladder(task)
	review := b.mailReviewLadder(order)
	if b.decisions == nil || b.decisions.meta.provider != providerGeminiDecision || b.decisions.meta.model != MailDecisionModel || len(review) == 0 {
		return decision.Response{}, beforeDispatchError(task, errors.New("ai: bind both mail models before assessment"))
	}
	// Once a decision goes out the worker cannot spend again on this revision.
	if down := blockedProvider(b, review, r.now()); down != nil {
		return decision.Response{}, beforeDispatchError(task, down)
	}
	result, err := r.probeDecision(ctx, task, site, q, nil, b)
	if !result.Asked {
		return decision.Response{}, beforeDispatchError(task, err)
	}
	if err != nil {
		return decision.Response{}, err
	}
	if !result.Decided {
		return decision.Response{}, errors.New("ai: no usable mail decision")
	}
	return result.Response, nil
}
