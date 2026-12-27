// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/margince/margince/backend/internal/compose/correspondence"
	"github.com/margince/margince/backend/internal/compose/sellerday"
	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/apperrors"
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

// Keep private record text in steps and validation errors out of the scheduler.
type incompleteHomeReview struct{ reason string }

func (e *incompleteHomeReview) Error() string { return e.reason }

func (s *RunnerService) reviewHome(ctx context.Context, now time.Time, input homereview.Input) (homereview.Result, error) {
	// Replay against the full portfolio before reused leads leave the prompt.
	if input.Check != nil && input.Unchanged(now, s.homeReadCheck(ctx, now, input)) {
		if err := input.Check(ctx); err != nil {
			return homereview.Result{}, err
		}
		return *input.Prior, nil
	}
	input = input.VerifyLeadReads(ctx, now, s.homeReadCheck)
	review, err := homereview.Prepare(input, now)
	if err != nil {
		return homereview.Result{}, err
	}
	if err := review.Check(ctx); err != nil {
		return review.Empty(), err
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
		rates := ai.NewRateStore(InstallationDB(s.pool))
		ctx = ai.WithHomeAccount(ctx, rates, input.Reader, review.HistoryOnly())
		steps, room, err := brain.router.AdmitHomeReview(ctx, rates, running,
			runner.HomeBilledInput(1), runner.HomeInputBytes, job.Budget.MaxSteps, runner.HomeOutputFloor, job.Budget.MaxOutputTokens)
		if err != nil {
			return review.Empty(), err
		}
		job.Budget.MaxSteps, job.Budget.MaxOutputTokens = steps, room
	}
	job.HomeDraft = new(homereview.Draft)
	res, err := s.home.Run(sellerday.WithoutLeadAdvice(ctx), job)
	if err != nil && (!errors.Is(err, runner.ErrHomeCorrectionUnavailable) || errors.Is(err, apperrors.ErrConflict)) {
		return review.Empty(), err
	}
	if (err != nil || res.Outcome == runner.OutcomeDegraded) && job.HomeDraft.Pending() {
		if check := review.Check(ctx); check != nil {
			return review.Empty(), check
		}
		if kept, ok := job.HomeDraft.Retain(review); ok {
			reason := res.DegradeReason
			if err != nil {
				reason = runner.ErrHomeCorrectionUnavailable.Error()
			}
			slog.WarnContext(ctx, "Home kept verified decisions after an incomplete correction", "unresolved", job.HomeDraft.Count(), "reason", reason)
			return kept, nil
		}
	}
	if err != nil {
		return review.Empty(), err
	}
	if res.Outcome == runner.OutcomeDegraded {
		return review.Empty(), &incompleteHomeReview{reason: res.DegradeReason}
	}
	if res.Outcome != runner.OutcomeCompleted {
		return review.Empty(), errors.New("personal review could not finish")
	}
	return review.Accept(res.Final)
}

func (s *RunnerService) sellerDay() sellerday.Scheduler {
	db := InstallationDB(s.pool)
	waiting := newAttentionWaiting(db)
	return sellerday.Scheduler{
		DB: db, Identity: s.identity, Seeded: &s.seeded,
		Forecast: chances.WinChances, Deals: waiting.Deals, Activities: waiting.Activities, SDRTeam: sdrTeamSeatSQL,
		ReadCheck: s.homeReadCheck, Review: s.reviewHome, Mail: waiting.UnansweredMail,
		Sent:     correspondence.FollowUps{Activities: waiting.Activities}.ReviewFollowUps,
		NotRight: homeNotRight(s.pool),
	}
}

func (s *RunnerService) homeReadCheck(ctx context.Context, now time.Time, input homereview.Input) func([]homereview.ReadProof) bool {
	return func(reads []homereview.ReadProof) bool {
		// Discard aliases learned during verification if a new review is needed.
		review, err := homereview.Prepare(input, now)
		return err == nil && s.home != nil && s.home.VerifyHomeReads(sellerday.WithoutLeadAdvice(ctx), homeJob(review, input.Language), reads)
	}
}

func homeReviewOutcome(err error) (runner.Result, string, error) {
	result := runner.Result{Outcome: runner.OutcomeCompleted, Steps: []runner.Step{}}
	if err == nil {
		return result, "", nil
	}
	if errors.Is(err, apperrors.ErrConflict) {
		result.Outcome, result.DegradeReason = runner.OutcomeDegraded, runner.ReasonReviewSuperseded
		return result, "", nil
	}
	// A stopped run did not publish. A done job would suppress recovery.
	if stopped, ok := errors.AsType[*incompleteHomeReview](err); ok {
		result.Outcome, result.DegradeReason = runner.OutcomeDegraded, stopped.reason
		return result, string(runner.FailureRunFaulted), nil
	}
	return result, string(runner.FailureRunFaulted), err
}
