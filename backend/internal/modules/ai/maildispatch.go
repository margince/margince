// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"

	"github.com/margince/margince/backend/internal/shared/ports/decision"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// ErrMailNotAttempted is safe to retry because the router never called a provider.
var ErrMailNotAttempted = errors.New("ai: mail dispatch refused before inference")

// ErrMailUndecided is a decision call that was answered but gave no usable
// answer; the mail stays open rather than reaching the review model.
var ErrMailUndecided = errors.New("ai: no usable mail decision")

// ErrMailDecisionFailed is a decision call that never answered: the provider,
// not the model, failed, so no grade may read it as an abstention.
var ErrMailDecisionFailed = errors.New("ai: mail decision call failed")

func beforeDispatchError(task Task, err error) error {
	if task != TaskMailAssessment {
		return err
	}
	return errors.Join(ErrMailNotAttempted, err)
}

// MailKindQuestion names the question that matches a mail to the reader's kinds.
const MailKindQuestion = "matched_kind"

// OptionalMailQuestion reports whether name asks about a reader's own rule. The
// mail is decided without it, so losing its answer costs only the rule.
func OptionalMailQuestion(name string) bool {
	return name == MailKindQuestion || name == LayerMember || name == LayerWorkspace
}

// MailVerdict accepts the required answers atomically; an optional answer can
// neither refuse the group nor stand in for a required one. The classifier uses the individual
// scores to choose the next question, including low-confidence answers. The
// router has already held the answer to the bound model (mailDecisionVerdict).
func MailVerdict(q decision.Request, resp decision.Response) DecisionVerdict {
	if len(q.Questions) == 0 || resp.InputTokens <= 0 {
		return DecisionOffEnum
	}
	required := make(map[string]decision.Question, len(q.Questions))
	answers := maps.Clone(resp.Answers)
	for name, question := range q.Questions {
		if OptionalMailQuestion(name) {
			delete(answers, name)
			continue
		}
		required[name] = question
	}
	if len(required) == 0 {
		return DecisionOffEnum
	}
	q.Questions, resp.Answers = required, answers
	for name := range q.Questions {
		if _, verdict := MailVote(q, resp, name, math.SmallestNonzeroFloat64); verdict != DecisionAccepted {
			return verdict
		}
	}
	return DecisionAccepted
}

// mailDecisionVerdict is MailVerdict for an answer the bound model gave. A
// provider may omit the model; the trace then names the binding, and so does
// this check. A dated version of the bound model is the same model.
func mailDecisionVerdict(provider string, q decision.Request, resp decision.Response) DecisionVerdict {
	served, _ := servedIdentity(provider, q.Model, resp.ServedModel)
	if q.Model == "" || !SameServedModel(q.Model, served) {
		return DecisionOffEnum
	}
	return MailVerdict(q, resp)
}

// mailReviewRefusal is why a mail review may not be sent under b, or nil. An
// adapter serves whatever model a request names, so a request naming another
// model than the bound review would send the private message to it.
func (b binding) mailReviewRefusal(task Task, req model.Request) error {
	if task != TaskMailAssessment {
		return nil
	}
	if b.mail == nil {
		return beforeDispatchError(task, errors.Join(errors.New("ai: private mail needs a review tier on its decision model's host"), b.mailErr))
	}
	if bound := b.routeMeta[b.mail.reviewTier].model; req.Model != "" && req.Model != bound {
		return beforeDispatchError(task, fmt.Errorf("ai: private mail is reviewed only by its bound model %q, not %q", bound, req.Model))
	}
	return nil
}

// servedRoute is what serveAttempt returns for an answer tier served, held
// to the bound model when it is a private mail review.
func (b binding) servedRoute(task Task, tier Tier, out model.Response, info RouteInfo) (model.Response, RouteInfo, error) {
	m := b.routeMeta[tier]
	if task == TaskMailAssessment && out.ServedModel != "" && !SameServedModel(m.model, out.ServedModel) {
		return model.Response{}, RouteInfo{}, errMailReviewSwitched
	}
	info.Tier, info.Provider, info.ModelID = tier, m.provider, m.model
	return out, info, nil
}

// errMailReviewSwitched refuses a review another model wrote: the pair is one
// choice, so a provider's substitute answers for neither half.
var errMailReviewSwitched = errors.New("ai: the mail review was answered by another model than the bound one")

func (b *binding) mailReviewLadder(ladder []Tier) []Tier {
	for _, t := range ladder {
		if b.clients[t] != nil {
			return []Tier{t}
		}
	}
	return nil
}

// DecideMail has no implicit chat fallback. Only the owner policy can request
// a review, and each such call goes through the normal router again.
func (r *Router) DecideMail(ctx context.Context, task Task, site string, q decision.Request, subjects *model.Subjects) (decision.Response, error) {
	if task != TaskMailAssessment || len(q.Questions) == 0 {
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
	if b.decisions == nil || len(review) == 0 {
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
	switch {
	case result.Reason == attemptReasonDecisionError:
		return decision.Response{}, ErrMailDecisionFailed
	case !result.Decided:
		return decision.Response{}, ErrMailUndecided
	}
	return result.Response, nil
}
