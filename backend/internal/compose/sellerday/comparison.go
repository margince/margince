// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/authz"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

const managerRole = "manager"

// ComparisonPlan covers one consenting reader. Restarting the process disarms it.
type ComparisonPlan struct {
	Directory string `json:"-"`
	Role      string

	ID, Reader, Reviewer        ids.UUID
	Start, End                  time.Time
	BudgetMicros, MaxCallMicros int64
	Limit, Minimum              int
}

// TrialPrompt carries only the evidence and authority for a single comparison call.
type TrialPrompt struct {
	Subjects            *model.Subjects
	Evaluation, Attempt ids.UUID
	MaxMicros           int64
	Language, Evidence  string
	HasLeads            bool
}

// TrialUsage distinguishes a known zero from a missing price.
type TrialUsage struct {
	Provider, Model, Thinking                            string
	BudgetRefusals, PricingFailures                      int
	Known                                                bool
	Micros                                               int64
	InputTokens, OutputTokens                            int
	CachedTokens, CacheWriteTokens, Calls, Retries, Hits int
}

// TrialReply keeps the cost even when an answer cannot be used.
type TrialReply struct {
	Answer string
	Usage  TrialUsage
}

// CandidateModel cannot publish a result or access the live transaction.
type CandidateModel func(context.Context, TrialPrompt) (TrialReply, error)

// Comparison owns a single evaluation window and its private answers.
type Comparison struct {
	mu, writing               sync.Mutex
	storageErr                error
	unknown, lines            int
	baseline                  ReviewCost
	plan                      ComparisonPlan
	now                       func() time.Time
	generate                  CandidateModel
	saved                     map[string]savedDecision
	ctx                       context.Context
	cancel                    context.CancelFunc
	running                   sync.WaitGroup
	busy, stopped             bool
	spent, pending            int64
	cases                     map[ids.UUID]*comparisonCaseRecord
	seen                      map[comparisonKey]bool
	excluded, mismatches      int
	freshExcluded             int
	firstLive, firstCandidate time.Duration
}

type comparisonKey struct{ day, revision string }

type comparisonCaseRecord struct {
	id                        ids.UUID
	baseline                  ReviewCost
	sql                       database.StatementCost
	widgets                   *trialWidgets
	lines, lineFailures       int
	check                     func(context.Context) error
	started                   time.Time
	duration                  time.Duration
	usage                     TrialUsage
	evidence, requestEvidence string
	facts                     map[string]string
	reference                 []ReferenceAction
	first                     [2]string
	live, candidate           []homereview.Decision
	reversed                  bool
	failed                    bool
	fresh                     bool
	scores                    [][2]Judgment
}

func (p ComparisonPlan) valid() bool {
	return (p.Role == "rep" || p.Role == managerRole) && !p.ID.IsZero() && !p.Reader.IsZero() && !p.Reviewer.IsZero() && p.Reviewer != p.Reader &&
		!p.Start.IsZero() && p.End.After(p.Start) && p.End.Sub(p.Start) <= 72*time.Hour &&
		p.MaxCallMicros > 0 && p.BudgetMicros >= p.MaxCallMicros &&
		p.Minimum > 0 && p.Minimum <= p.Limit && p.Limit <= 256
}

// NewComparison claims the spending allowance once before any calls can start.
func NewComparison(plan ComparisonPlan, now func() time.Time, generate CandidateModel) (*Comparison, error) {
	if !plan.valid() || now == nil || generate == nil {
		return nil, errors.New("invalid comparison window, reader, model or spending limit")
	}
	if err := plan.claim(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Comparison{saved: map[string]savedDecision{}, baseline: ReviewCost{Usage: TrialUsage{Known: true}}, plan: plan, now: now, generate: generate, ctx: ctx, cancel: cancel, cases: make(map[ids.UUID]*comparisonCaseRecord), seen: make(map[comparisonKey]bool)}, nil
}

// Stop cancels outstanding work without disturbing the published answer.
func (c *Comparison) Stop() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stopped = true
	c.cancel()
}

// Wait drains candidate calls after the scheduler finishes submitting work.
func (c *Comparison) Wait() { c.running.Wait() }

// Observed counts the live reviews the plan has seen, kept or left out.
func (c *Comparison) Observed() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.cases) + c.excluded
}

func (c *Comparison) available() int64 {
	left := c.plan.BudgetMicros - c.spent - c.pending
	if c.busy {
		left -= c.plan.MaxCallMicros
	}
	return left
}

func (c *Comparison) active(now time.Time) bool {
	return !c.stopped && !now.Before(c.plan.Start) && now.Before(c.plan.End)
}

// Count failed attempts too. Only published replies qualify for comparison.
// fresh says the live review ran without an earlier answer to build on.
func (c *Comparison) observe(input homereview.Input, fresh bool, live homereview.Result, local time.Time, baseline ReviewCost, widgets *trialWidgets, check func(context.Context) error) (submitted ids.UUID) {
	if c == nil || input.Reader != c.plan.Reader.String() {
		return ids.Nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	active := c.active(now) && c.active(local)
	if !active && baseline.reserved == 0 && baseline.Usage.PricingFailures == 0 && baseline.Usage.BudgetRefusals == 0 {
		return ids.Nil
	}
	defer func() {
		if submitted.IsZero() {
			c.running.Go(c.saveProgress)
		}
	}()
	key := comparisonKey{input.Day, input.Revision}
	if !c.seen[key] {
		c.lines += len(input.Facts)
	}
	if !c.chargeLive(baseline, fresh) {
		return ids.Nil
	}
	if !active {
		c.exclude(fresh)
		return ids.Nil
	}
	if c.seen[key] {
		return ids.Nil
	}
	if live.Revision != "" && live.Revision != input.Revision {
		c.mismatches++
	}
	if !c.hasCapacity() || check == nil ||
		!samePortfolio(input, live) {
		c.exclude(fresh)
		return ids.Nil
	}
	input.Prior = nil
	input.Check = nil
	item := &comparisonCaseRecord{lines: len(input.Facts), widgets: widgets, id: ids.NewV7(), baseline: baseline, started: now, check: check, first: [2]string{live.First, ""}, live: slices.Clone(live.Decisions), fresh: fresh}
	var order [1]byte
	rand.Read(order[:])
	item.reversed = order[0]&1 != 0
	c.cases[item.id] = item
	c.seen[key] = true
	c.busy = true
	c.running.Add(1)
	go c.runCandidate(c.ctx, item, input, local)
	return item.id
}

func samePortfolio(input homereview.Input, live homereview.Result) bool {
	return len(input.Facts) > 0 && !input.Partial && !live.Partial && !live.Inherited && !live.UsedTools &&
		live.Reader == input.Reader && live.Revision == input.Revision && live.Day == input.Day
}

func (c *Comparison) runCandidate(window context.Context, item *comparisonCaseRecord, input homereview.Input, local time.Time) {
	defer c.running.Done()
	defer c.saveProgress()
	c.saveProgress()
	var result homereview.Result
	var evidence string
	usage := TrialUsage{Known: true}
	metered, db := database.WithStatementMeter(window)
	defer func() {
		crashed := recover() != nil
		c.finishCandidate(item, usage, db.Cost(), result, evidence, crashed)
	}()
	ctx, cancel := context.WithTimeout(metered, min(c.plan.End.Sub(item.started), 2*time.Minute))
	defer cancel()
	review, err := homereview.Prepare(input, local)
	if err != nil || !review.NeedsModel() || len(review.Evidence) > 128<<10 || !c.canReview(ctx, item) {
		return
	}
	// The reviewer scores each line against its fact, so a case whose evidence
	// leaves a fact out cannot be scored.
	if len(review.Empty().Labels.Facts) != len(input.Facts) {
		return
	}
	ctx = principal.WithCorrelationID(ctx, item.id)
	if item.widgets != nil {
		item.widgets.saved = c.saved
		if err := item.widgets.prepare(ctx, c.plan, input, local); err != nil || !c.canReview(ctx, item) {
			return
		}
	}
	result = c.candidateBatch(ctx, item, input, local, review, &usage)
	if c.canReview(ctx, item) {
		evidence = review.Evidence
	} else {
		result = homereview.Result{}
	}
}

func candidateAccepted(ctx context.Context, input homereview.Input, proposed homereview.Result) bool {
	return len(proposed.Decisions) == len(input.Facts) && !proposed.Partial && input.CanPublish(proposed) && ctx.Err() == nil
}

func (c *Comparison) widgetAnswers(ctx context.Context, item *comparisonCaseRecord, proposed homereview.Result) homereview.Result {
	if item.widgets == nil {
		return proposed
	}
	visible := make([]homereview.Decision, 0, len(proposed.Decisions))
	for _, d := range proposed.Decisions {
		if ctx.Err() != nil || !c.now().Before(c.plan.End) {
			return homereview.Result{}
		}
		if _, ok := item.widgets.reused[d.ID]; ok {
			visible = append(visible, d)
			continue
		}
		answer, err := item.widgets.readBack(ctx, d, c.now())
		if err != nil {
			item.lineFailures++
			if d.ID == proposed.First {
				proposed.First = ""
			}
			continue
		}
		visible = append(visible, answer)
	}
	proposed.Decisions = visible
	return proposed
}

func (c *Comparison) canReview(ctx context.Context, item *comparisonCaseRecord) bool {
	return ctx.Err() == nil && item.check(ctx) == nil && ctx.Err() == nil && c.now().Before(c.plan.End)
}

func (c *Comparison) finishCandidate(item *comparisonCaseRecord, usage TrialUsage, sql database.StatementCost, result homereview.Result, evidence string, crashed bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.busy = false
	ended := c.now()
	item.duration = ended.Sub(item.started)
	if len(c.cases) == 1 {
		c.firstCandidate = item.duration
	}
	item.usage = usage
	item.sql = sql
	if !usage.Known || usage.Micros < 0 || usage.InputTokens < 0 || usage.OutputTokens < 0 {
		c.spent += c.plan.MaxCallMicros
		c.stopped = true
		c.cancel()
		return
	}
	c.spent += usage.Micros
	if usage.Micros > c.plan.MaxCallMicros {
		c.stopped = true
		c.cancel()
		return
	}
	if !crashed && c.active(ended) && evidence != "" {
		item.failed = len(result.Decisions) == 0 || item.lineFailures > 0
		item.evidence = evidence
		item.facts = result.Labels.Facts
		item.first = [2]string{result.Labels.Facts[item.first[0]], result.Labels.Facts[result.First]}
		item.live = blindDecisions(item.live, result.Labels.Facts)
		item.candidate = blindDecisions(result.Decisions, result.Labels.Facts)
		if len(result.Decisions) == 0 {
			item.candidate = []homereview.Decision{}
		}
	}
}

// The candidate prompt asks only leads for evidence and never suggests a deal,
// so either field would name the live answer.
func blindDecisions(original []homereview.Decision, aliases map[string]string) []homereview.Decision {
	out := slices.Clone(original)
	for i, d := range out {
		out[i].ID = aliases[d.ID]
		out[i].JudgedDay = ""
		out[i].PriorityOnly = false
		out[i].SuggestDeal = false
		if !strings.HasPrefix(d.ID, leadKind+":") {
			out[i].Evidence = ""
		}
	}
	return out
}

func (s Scheduler) comparePublished(ctx context.Context, stamp reviewStamp, input homereview.Input, fresh bool, result homereview.Result, local time.Time, meter *reviewMeter) {
	actor, ok := principal.Actor(ctx)
	if !ok || actor.UserID != stamp.reader || stamp.reader.IsZero() {
		return
	}
	db, trial := s.DB, s.Comparison
	proof := displayProof(input, stamp.passport, result)
	check := func(call context.Context) error {
		current := principal.WithActor(call, actor)
		return s.checkComparison(current, stamp, proof, local)
	}
	cost := meter.cost(trial.now())
	trial.observe(input, fresh, result, local, cost, &trialWidgets{actor: actor, db: db}, check)
}

func (c *Comparison) chargeLive(cost ReviewCost, fresh bool) bool {
	c.pending -= cost.reserved
	if c.baseline.Usage.Calls == 0 {
		c.firstLive = cost.Duration
	}
	c.baseline.add(cost)
	if !cost.Usage.Known || cost.Usage.Micros < 0 {
		c.unknown++
		c.spent += cost.reserved
	} else {
		c.spent += cost.Usage.Micros
		if c.available() >= 0 && (cost.reserved == 0 || cost.Usage.Micros <= cost.reserved) {
			return true
		}
	}
	c.exclude(fresh)
	c.stopped = true
	c.cancel()
	return false
}

func (c *Comparison) exclude(fresh bool) {
	c.excluded++
	if fresh {
		c.freshExcluded++
	}
}

func (c *Comparison) hasCapacity() bool {
	return !c.busy && len(c.cases) < c.plan.Limit && c.plan.MaxCallMicros <= c.available()
}

// A different seller can move the cursor. Rebuild at the original instant
// before releasing the saved example, and require every earlier fact to match.
func (s Scheduler) checkComparison(ctx context.Context, stamp reviewStamp, proof *continuity, local time.Time) error {
	trial := s.Comparison
	if (attention.RequireLeadTier(ctx) == nil) != (trial.plan.Role == managerRole) {
		return apperrors.ErrPermissionDenied
	}
	var live reviewStamp
	err := s.DB.Tx(ctx, func(tx pgx.Tx) error {
		rights, seat, err := s.Identity.EffectiveAuthorityTx(ctx, tx, trial.plan.Reviewer)
		if err != nil {
			return err
		}
		reviewer := principal.WithActor(ctx, authz.HumanPrincipal(trial.plan.Reviewer, rights, seat))
		visible, err := proof.allVisible(reviewer, tx, stamp.reader, reviewerEvidence)
		if err != nil {
			return err
		}
		if !visible || len(proof.Portfolio) == 0 || len(rights.Permissions.FieldMasks) > 0 {
			return apperrors.ErrPermissionDenied
		}
		live, _, err = readReviewStamp(ctx, tx, trial.now(), false)
		return err
	})
	if err != nil {
		return err
	}
	if live.reader != stamp.reader || live.passport != stamp.passport || live.access != stamp.access {
		return apperrors.ErrPermissionDenied
	}
	if live.cursor == stamp.cursor {
		return nil
	}
	return s.checkPortfolio(ctx, proof, live, local)
}

func (s Scheduler) checkPortfolio(ctx context.Context, proof *continuity, live reviewStamp, local time.Time) error {
	fresh, err := s.evidence(ctx, live, nil, local)
	if err != nil {
		return err
	}
	if !proof.covers(fresh, live.passport) {
		return apperrors.ErrPermissionDenied
	}
	return fresh.Check(ctx)
}
