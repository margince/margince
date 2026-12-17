// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"
	"time"

	"github.com/margince/margince/backend/internal/compose/correspondence"
	"github.com/margince/margince/backend/internal/compose/sellerday"
	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/homereview"
)

func (b agentBrain) route() ai.Task {
	if b.task == "" {
		return ai.TaskAgentLoop
	}
	return b.task
}

// WithHomeReviewer keeps the personal review on its own model route.
func WithHomeReviewer(brain runner.Brain) RunnerOption {
	return func(s *RunnerService) { s.homeBrain = brain }
}

func homeReviewSpec() runner.AgentSpec {
	spec := runner.HomeReviewSpec()
	for _, site := range ai.AgentsFor(ai.TaskHomeReview) {
		if site.Name == spec.Name {
			spec.Tools = site.Tools
		}
	}
	return spec
}

func (s *RunnerService) reviewHome(ctx context.Context, now time.Time, input homereview.Input) (homereview.Result, error) {
	review, err := homereview.Prepare(input, now)
	if err != nil {
		return homereview.Result{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 150*time.Second)
	defer cancel()
	if err := review.Check(ctx); err != nil {
		return review.Empty(), err
	}
	if s.canReuseHome(ctx, now, input) {
		return *input.Prior, nil
	}
	if !review.NeedsModel() {
		return review.Accept([]byte(`{"first":"","decisions":[]}`))
	}
	if s.home == nil {
		return review.Empty(), errors.New("personal review is unavailable")
	}
	job := homeJob(review, input.Language)
	if s.homeBrain != nil {
		brain, ok := s.homeBrain.(agentBrain)
		if !ok {
			return review.Empty(), errors.New("missing review budget authority")
		}
		running, err := s.store.RunningReviews(ctx)
		if err != nil {
			return review.Empty(), err
		}
		room, err := brain.router.AdmitHomeReview(ctx, ai.NewRateStore(InstallationDB(s.pool)), running,
			runner.HomeBilledInput(job.Budget.MaxSteps), runner.HomeOutputFloor, job.Budget.MaxOutputTokens)
		if err != nil {
			return review.Empty(), err
		}
		job.Budget.MaxOutputTokens = room
	}
	res, err := s.home.Run(ctx, job)
	if err != nil {
		return review.Empty(), err
	}
	if res.Outcome != runner.OutcomeCompleted {
		return review.Empty(), errors.New("personal review could not finish")
	}
	if err := review.Check(ctx); err != nil {
		return review.Empty(), err
	}
	out, err := review.Accept(res.Final)
	out.UsedTools = len(res.Steps) > 0
	if len(review.Reads) == len(res.Steps) {
		out.Reads = review.Reads
	}
	return out, err
}

func (s *RunnerService) sellerDay() sellerday.Scheduler {
	db := InstallationDB(s.pool)
	waiting := newAttentionWaiting(db)
	return sellerday.Scheduler{
		DB: db, Store: s.store, Identity: s.identity, Seeded: &s.seeded,
		Forecast: chances.WinChances, Deals: waiting.Deals, Activities: waiting.Activities, SDRTeam: sdrTeamSeatSQL,
		Reusable: s.canReuseHome, Review: s.reviewHome, Mail: waiting.UnansweredMail,
		Sent:     correspondence.FollowUps{Activities: waiting.Activities}.ReviewFollowUps,
		NotRight: homeNotRight(s.pool),
	}
}

func (s *RunnerService) canReuseHome(ctx context.Context, now time.Time, input homereview.Input) bool {
	return input.Unchanged(now, func(reads []homereview.ReadProof) bool {
		// Discard aliases learned during verification if a new review is needed.
		review, err := homereview.Prepare(input, now)
		return err == nil && s.home != nil && s.home.VerifyHomeReads(ctx, homeJob(review, input.Language), reads)
	})
}
