// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"
	"time"

	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/compose/maileval"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/decision"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// routeCalls counts the two halves of the chain as production dispatches them.
type routeCalls struct {
	client             aitasks.MailClient
	decisions, reviews int
}

func (r *routeCalls) Complete(ctx context.Context, req model.Request) (model.Response, error) {
	r.reviews++
	return r.client.Complete(ctx, req)
}

func (r *routeCalls) DecideMail(ctx context.Context, site string, q decision.Request, subjects *model.Subjects) (decision.Response, error) {
	r.decisions++
	return r.client.DecideMail(ctx, site, q, subjects)
}

// RunRoute grades what the reader is shown: the assessment the chain stores,
// and for the privacy site the protection answer the chain reached. A decision
// or answer the chain cannot use leaves the mail open, so the run abstained.
// A decision call that failed in transport voids the run. The worker answers
// from the mail alone before it asks any model, and so does the route, under
// the reader's own guidance as the worker loads it.
func (c *ownerMailCase) RunRoute(ctx context.Context, client aitasks.MailClient) (aitasks.RouteRun, error) {
	now := c.snapshot.Evidence.At.Add(time.Hour)
	guidance := c.pass.input.guidance
	local, err := readerMail(c.snapshot, now, func() (*ai.Guidance, error) { return guidance, nil })
	if err != nil {
		return aitasks.RouteRun{}, err
	}
	if local.Stop != mailDisabled {
		return aitasks.RouteRun{Local: true, Outcome: c.compare(c.servedLocal(local))}, nil
	}
	calls := &routeCalls{client: client}
	pass, rank, err := rankOwnerMail(ctx, calls, c.snapshot, ids.UUID{}, now, func() error { return nil }, guidance)
	run := aitasks.RouteRun{DecisionCalls: calls.decisions, ReviewCalls: calls.reviews, Reviewed: calls.reviews > 0}
	switch {
	case errors.Is(err, ai.ErrMailUndecided), errors.Is(err, errMailAnswer):
		run.Undecided = !run.Reviewed
		run.Outcome = c.compare(ownerAbstain)
	case errors.Is(err, errUnsafeMail):
		run.Outcome = c.compare(ownerAbstain)
	case err != nil:
		return run, err
	default:
		run.Outcome = c.compare(c.served(rank, pass.assessment(c.snapshot, rank, now).Assessment))
	}
	return run, nil
}

// servedLocal reads what the worker stores when it stops before any model. Only
// a local answer is stored, and it holds no privacy answer, since no model judged one.
func (c *ownerMailCase) servedLocal(local mailResult) string {
	if local.Stop != mailLocal || c.site == ownerPrivacy {
		return ownerAbstain
	}
	return c.served(maileval.Ranking{ActionCandidate: mailActionNo}, local.Assessment)
}

// served reads the site's answer from what production stores: work, any other
// category, or open, and an act only when it carries a clause.
func (c *ownerMailCase) served(rank maileval.Ranking, a activities.MailAssessment) string {
	switch c.site {
	case ownerPrivacy:
		return rank.Protection
	case ownerAction, ownerPassage:
		switch s := a.Suggestions; {
		case s.Requests+s.Promises > 0:
			return mailActionYes
		case s.Unresolved == 0 && rank.ActionCandidate == mailActionNo:
			return mailActionNo
		}
	default:
		switch a.Work {
		case ownerWorkLabel:
			return mailActionYes
		case mailUnresolved, "":
		default:
			return mailActionNo
		}
	}
	return ownerAbstain
}
