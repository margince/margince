// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"
	"github.com/margince/margince/backend/internal/compose/promptlang"
	"github.com/margince/margince/backend/internal/compose/sellerday"
	"time"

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
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	if err := review.Check(ctx); err != nil {
		return review.Empty(), err
	}
	if review.Unchanged() {
		return *input.Prior, nil
	}
	if len(input.Facts) == 0 {
		return review.Accept([]byte(`{"first":"","decisions":[]}`))
	}
	if s.home == nil {
		return review.Empty(), errors.New("personal review is unavailable")
	}
	if s.homeBrain != nil {
		brain, ok := s.homeBrain.(agentBrain)
		if !ok {
			return review.Empty(), errors.New("missing review budget authority")
		}
		running, err := s.store.RunningReviews(ctx)
		if err != nil {
			return review.Empty(), err
		}
		budget := runner.HomeReviewSpec().Budget
		if err := brain.router.AdmitHomeReview(ctx, ai.NewRateStore(InstallationDB(s.pool)), running, runner.HomeInputLimit*budget.MaxSteps, budget.MaxOutputTokens); err != nil {
			return review.Empty(), err
		}
	}
	res, err := s.home.Run(ctx, homeJob(review, input.Language))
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
	return out, err
}

func homeJob(review *homereview.Review, language string) runner.Job {
	spec := homeReviewSpec()
	return runner.Job{Goal: spec.Goal, Tools: spec.Tools, Budget: spec.Budget, Home: review,
		TriggerRef: spec.Name, LanguageRule: promptlang.Rule(language),
		Grounding: []runner.Grounding{retrievedSeed("portfolio", review.Evidence)}}
}

func (s *RunnerService) sellerDay() sellerday.Scheduler {
	db := InstallationDB(s.pool)
	waiting := newAttentionWaiting(db)
	return sellerday.Scheduler{
		DB: db, Store: s.store, Identity: s.identity, Seeded: &s.seeded, Grace: stuckRunGrace,
		Deals: waiting.deals, Activities: waiting.store, SDRTeam: sdrTeamSeatSQL,
		Review: s.reviewHome, Mail: waiting.unansweredMail,
	}
}
