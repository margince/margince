// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/correspondence"
	"github.com/margince/margince/backend/internal/compose/sellerday"
	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/modules/search"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/model"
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
		ctx = ai.WithHomeAccount(ctx, rates, input.Reader)
		steps, room, err := brain.router.AdmitHomeReview(ctx, rates, running,
			runner.HomeBilledInput(1), job.Budget.MaxSteps, runner.HomeOutputFloor, job.Budget.MaxOutputTokens)
		if err != nil {
			return review.Empty(), err
		}
		job.Budget.MaxSteps, job.Budget.MaxOutputTokens = steps, room
	}
	job.HomeDraft = new(homereview.Draft)
	sellerday.LiveReviewDispatched(ctx)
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

func (s *RunnerService) runHomeReview(ctx context.Context, trigger string, now time.Time) error {
	report := processorReport{status: processorFailed}
	if sellerday.ReviewRetry(trigger) {
		report.retries = 1
	}
	start := time.Now()
	defer func() {
		recordProcessorAttempt(ctx, InstallationDB(s.pool), sellerday.ReviewProcessor, AgentSchedulerArgs{}.Kind(), report, 0, start)
	}()
	err := s.sellerDay().Run(ctx, trigger, now)
	if err == nil {
		report.status = processorCompleted
	} else if errors.Is(err, apperrors.ErrConflict) {
		report.status = reviewSuperseded
	}
	return err
}

func (s *RunnerService) sellerDay() sellerday.Scheduler {
	db := InstallationDB(s.pool)
	waiting := newAttentionWaiting(db)
	return sellerday.Scheduler{
		Comparison: s.comparison, DB: db, Identity: s.identity, Seeded: &s.seeded,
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

// WithHomeComparison is supplied only by the evaluation owner. Ordinary workers
// have no secondary model, queue or budget.
func WithHomeComparison(c *sellerday.Comparison) RunnerOption {
	return func(s *RunnerService) { s.comparison = c }
}

// NewHomeCandidateModel pins a separate router to one approved binding. It has
// no tools, fallback tier, shared result cache or access to live spend.
func NewHomeCandidateModel(cfg ai.RoutingConfig, tier ai.Tier, rate ai.ModelRate, restrictions model.SubjectRestrictions, fixture *ai.FakeClient) (sellerday.CandidateModel, error) {
	binding, ok := cfg.Tiers[tier]
	if !ok || tier == "" || restrictions == nil || binding.Provider != rate.Provider || binding.Model != rate.ModelID {
		return nil, errors.New("comparison needs a matched tier, rate and restrictions")
	}
	candidate, err := cfg.HomeCandidate(tier)
	if err != nil {
		return nil, err
	}
	options := []ai.LocalOption{ai.WithRestrictionCheck(restrictions), ai.WithoutResultCache()}
	if binding.Provider == ai.ProviderFake {
		if fixture == nil {
			return nil, errors.New("missing comparison fixture")
		}
		options = append(options, ai.WithFakeClient(fixture))
	} else if fixture != nil || rate.InputPerMTokMicroUSD <= 0 || rate.OutputPerMTokMicroUSD <= 0 {
		return nil, errors.New("missing comparison price")
	}
	path, err := NewLocalModelPath(candidate, options...)
	if err != nil {
		return nil, err
	}
	return candidateRouter(path.Router(), tier, rate, binding.ThinkingLevel), nil
}

func candidateRouter(router *ai.Router, tier ai.Tier, rate ai.ModelRate, thinking string) sellerday.CandidateModel {
	return func(ctx context.Context, p sellerday.TrialPrompt) (sellerday.TrialReply, error) {
		req := sellerday.CandidateRequest(p)
		limit := ai.HomeReservation(rate, req)
		usage := sellerday.TrialUsage{Known: true}
		if p.Subjects == nil || p.MaxMicros <= 0 || !ai.HomeReservationFits(limit, p.MaxMicros) || ctx.Err() != nil {
			usage.BudgetRefusals = 1
			return sellerday.TrialReply{Usage: usage}, ai.ErrBudgetDeferred
		}
		reply, route, err := router.Complete(ai.WithTierPin(ctx, string(tier)), ai.TaskHomeReview, req)
		if !route.HomeDispatched {
			if errors.Is(err, ai.ErrBudgetDeferred) {
				usage.BudgetRefusals = 1
			}
			return sellerday.TrialReply{Usage: usage}, err
		}
		usage.Calls = 1
		usage.Provider, usage.Model, usage.Thinking = rate.Provider, rate.ModelID, thinking
		wrongModel := reply.ServedModel != "" && !ai.SameServedModel(rate.ModelID, reply.ServedModel)
		unverified := err == nil && !verifiedCandidate(rate, route.Provider, route.ModelID, reply.ServedModel)
		if rate.Provider != ai.ProviderFake && (wrongModel || unverified) {
			usage.Known = false
			usage.PricingFailures = 1
			return sellerday.TrialReply{Usage: usage}, errors.New("cannot verify the model that answered the comparison")
		}
		used := ai.Usage{TokensIn: reply.InputTokens, TokensOut: reply.OutputTokens, CachedTokens: reply.CachedTokens, CacheWriteTokens: reply.CacheWriteTokens}
		usage.Known = (err == nil && reply.InputTokens > 0) || ai.UnbilledRefusal(reply, err)
		usage.Micros = ai.PriceCall(used, rate)
		usage.InputTokens, usage.OutputTokens = reply.InputTokens, reply.OutputTokens
		usage.CachedTokens, usage.CacheWriteTokens = reply.CachedTokens, reply.CacheWriteTokens
		return sellerday.TrialReply{Answer: reply.Text, Usage: usage}, err
	}
}

// HomeComparisonModels names the models of a local comparison run. Live and
// Candidate answer offline, and only when Routing binds the fake provider.
type HomeComparisonModels struct {
	Routing         ai.RoutingConfig
	Tier            ai.Tier
	Live, Candidate *ai.FakeClient
}

type modelKey struct{ provider, model string }

// NewHomeComparisonRun opens one plan and a runner service whose Home review it
// measures. Every other lane answers offline, so a pass pays for the two Home answers alone.
func NewHomeComparisonRun(ctx context.Context, pool *pgxpool.Pool, models HomeComparisonModels, plan sellerday.ComparisonPlan, now func() time.Time, log *slog.Logger) (*sellerday.Comparison, *RunnerService, error) {
	rates, err := homeReviewRates(ctx, pool, models.Routing, now())
	if err != nil {
		return nil, nil, err
	}
	//nolint:contextcheck // boot-time wiring: the model paths and the plan outlive the context that read the prices
	return assembleHomeComparison(pool, models, rates, plan, now, log)
}

// assembleHomeComparison takes no context, as NewLocalModelPath takes none.
func assembleHomeComparison(pool *pgxpool.Pool, models HomeComparisonModels, rates map[modelKey]ai.ModelRate, plan sellerday.ComparisonPlan, now func() time.Time, log *slog.Logger) (*sellerday.Comparison, *RunnerService, error) {
	binding := models.Routing.Tiers[models.Tier]
	rate, ok := rates[modelKey{binding.Provider, binding.Model}]
	if binding.Provider == ai.ProviderFake {
		rate, ok = ai.ModelRate{Provider: ai.ProviderFake, ModelID: binding.Model}, true
	}
	if !ok {
		return nil, nil, fmt.Errorf("tier %q is not in the home_review ladder of this routing", models.Tier)
	}
	restrictions := subjectRestrictions{pool: pool}
	candidate, err := NewHomeCandidateModel(models.Routing, models.Tier, rate, restrictions, models.Candidate)
	if err != nil {
		return nil, nil, err
	}
	meter := sellerday.TrialRecorder{CallRecorder: ai.NewCallMeter(InstallationDB(pool)), Rate: func(call ai.Call) (ai.ModelRate, bool) {
		if call.Provider == ai.ProviderFake {
			return ai.ModelRate{Provider: call.Provider, ModelID: call.ModelID}, true
		}
		rate, ok := rates[modelKey{call.Provider, call.ModelID}]
		return rate, ok
	}}
	options := []ai.LocalOption{ai.WithRestrictionCheck(restrictions), ai.WithoutResultCache(), ai.WithCallStore(meter)}
	if models.Live != nil {
		options = append(options, ai.WithFakeClient(models.Live))
	}
	live, err := NewLocalModelPath(models.Routing, options...)
	if err != nil {
		return nil, nil, err
	}
	offline, err := NewLocalModelPath(ai.FakeRoutingConfig())
	if err != nil {
		return nil, nil, err
	}
	// Last, because a plan takes its whole allowance when it opens.
	trial, err := sellerday.NewComparison(plan, now, candidate)
	if err != nil {
		return nil, nil, err
	}
	retriever := search.NewRetriever(search.NewStore(InstallationDB(pool)), offline.Embedder)
	service := NewRunnerService(pool, offline.AgentLoop, offline.DraftReply, retriever, log, SendPath{},
		WithHomeReviewer(live.HomeReview), WithHomeComparison(trial))
	return trial, service, nil
}

// homeReviewRates reads the price at the pass time of each tier the Home review may use, as
// its admission does. A missing price stops the run before any plan opens.
func homeReviewRates(ctx context.Context, pool *pgxpool.Pool, cfg ai.RoutingConfig, at time.Time) (map[modelKey]ai.ModelRate, error) {
	store := ai.NewRateStore(InstallationDB(pool))
	rates := map[modelKey]ai.ModelRate{}
	for tier, binding := range cfg.Tiers {
		if binding.Provider == ai.ProviderFake || !cfg.ServesTier(ai.TaskHomeReview, tier) {
			continue
		}
		rate, err := store.RateFor(ctx, binding.Provider, binding.Model, at)
		if err != nil {
			return nil, err
		}
		if rate == nil {
			return nil, fmt.Errorf("no price for %s %s in this database: add one in Settings, AI models, Prices", binding.Provider, binding.Model)
		}
		rates[modelKey{binding.Provider, binding.Model}] = *rate
	}
	return rates, nil
}

// HomeComparisonMember finds a live member by sign-in email.
func HomeComparisonMember(ctx context.Context, pool *pgxpool.Pool, email string) (ids.UUID, error) {
	var member identity.Identity
	err := InstallationDB(pool).Tx(ctx, func(tx pgx.Tx) error {
		var err error
		member, err = identity.LiveMemberBySignIn(ctx, tx, email)
		return err
	})
	if errors.Is(err, identity.ErrNoSeat) {
		return ids.Nil, fmt.Errorf("no active member signs in as %q", email)
	}
	return member.UserID.UUID, err
}

func verifiedCandidate(rate ai.ModelRate, provider, modelID, served string) bool {
	return provider == rate.Provider && modelID == rate.ModelID && served != ""
}
