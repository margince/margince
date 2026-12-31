// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"context"
	"sync"
	"time"

	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

type reviewMeterKey struct{}

type reviewMeter struct {
	trial      *Comparison
	reserved   int64
	mu         sync.Mutex
	start      time.Time
	before     database.StatementCost
	dispatched bool
	db         *database.StatementMeter
	usage      TrialUsage
	seen       map[attemptKey]bool
}

type attemptKey struct {
	call   ids.UUID
	number int
}

// ReviewCost includes all attempts made for one review.
type ReviewCost struct {
	reserved                   int64
	Requests, ZeroRequestCases int
	RequestsPerHundredLines    float64
	MicrosPerSupportedAction   *float64
	Usage                      TrialUsage
	SQL                        database.StatementCost
	Duration                   time.Duration
}

func (c *Comparison) measure(ctx context.Context, reader ids.UUID) (context.Context, *reviewMeter) {
	if c == nil || c.plan.Reader != reader {
		return ctx, nil
	}
	now := c.now()
	c.mu.Lock()
	active := c.active(now)
	c.mu.Unlock()
	if !active {
		return ctx, nil
	}
	db, ok := database.StatementMeterOf(ctx)
	if !ok {
		ctx, db = database.WithStatementMeter(ctx)
	}
	m := &reviewMeter{trial: c, start: now, before: db.Cost(), db: db, seen: map[attemptKey]bool{}, usage: TrialUsage{Known: true}}
	return context.WithValue(ctx, reviewMeterKey{}, m), m
}

// LiveReviewDispatched distinguishes local reuse from a missing provider charge.
func LiveReviewDispatched(ctx context.Context) {
	if m, ok := ctx.Value(reviewMeterKey{}).(*reviewMeter); ok {
		m.mu.Lock()
		m.dispatched = true
		m.mu.Unlock()
	}
}

// TrialRecorder wraps the live router's recorder during an evaluation. Never retain
// prompts, responses or credentials in the comparison.
type TrialRecorder struct {
	ai.CallRecorder
	Rate func(ai.Call) (ai.ModelRate, bool)
}

// Record counts a retry once even if the recorder receives the same attempt twice.
func (r TrialRecorder) Record(ctx context.Context, attempts []ai.Call) error {
	if m, ok := ctx.Value(reviewMeterKey{}).(*reviewMeter); ok {
		m.record(attempts, r.Rate)
	}
	return r.CallRecorder.Record(ctx, attempts)
}

func (m *reviewMeter) record(attempts []ai.Call, rate func(ai.Call) (ai.ModelRate, bool)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, call := range attempts {
		if call.Undispatched && !call.CacheHit {
			continue
		}
		key := attemptKey{call.LogicalCallID, call.Attempt}
		if m.seen[key] {
			continue
		}
		m.seen[key] = true
		u := &m.usage
		u.add(TrialUsage{Known: true, Calls: 1, Provider: call.Provider, Model: call.ModelID})
		if call.Attempt > 1 {
			u.Retries++
		}
		if call.CacheHit {
			u.Hits++
			continue
		}
		if freeRefusal(call) {
			continue
		}
		if call.LogicalCallID.IsZero() || call.Attempt < 1 || call.TokensIn <= 0 || call.TokensOut < 0 || call.CachedTokens < 0 || call.CacheWriteTokens < 0 || rate == nil {
			u.Known = false
			continue
		}
		u.InputTokens += call.TokensIn
		u.OutputTokens += call.TokensOut
		u.CachedTokens += call.CachedTokens
		u.CacheWriteTokens += call.CacheWriteTokens
		price, ok := rate(call)
		if !ok || !matchesPrice(call, price) {
			u.PricingFailures++
			u.Known = false
			continue
		}
		u.Micros += ai.PriceCall(ai.Usage{TokensIn: call.TokensIn, TokensOut: call.TokensOut, CachedTokens: call.CachedTokens, CacheWriteTokens: call.CacheWriteTokens}, price)
	}
}

func (m *reviewMeter) cost(end time.Time) ReviewCost {
	m.mu.Lock()
	defer m.mu.Unlock()
	usage := m.usage
	if usage.Calls == 0 && m.dispatched && usage.PricingFailures == 0 && usage.BudgetRefusals == 0 {
		usage.Known = false
	}
	return ReviewCost{reserved: m.reserved, Usage: usage, SQL: m.db.Cost().Minus(m.before), Duration: end.Sub(m.start)}
}

// add leaves the reservation alone: only the window settles what was held.
func (r *ReviewCost) add(v ReviewCost) {
	if v.Usage.zeroRequest() {
		r.ZeroRequestCases++
	}
	r.Usage.add(v.Usage)
	r.Requests = r.Usage.Calls - r.Usage.Hits
	r.SQL = r.SQL.Plus(v.SQL)
	r.Duration += v.Duration
}

func (u *TrialUsage) add(v TrialUsage) {
	if u.Provider == "" {
		u.Provider, u.Model, u.Thinking = v.Provider, v.Model, v.Thinking
	} else if v.Provider != "" && (u.Provider != v.Provider || u.Model != v.Model || u.Thinking != v.Thinking) {
		const mixed = "mixed"
		u.Provider, u.Model, u.Thinking = mixed, mixed, mixed
	}
	u.BudgetRefusals += v.BudgetRefusals
	u.PricingFailures += v.PricingFailures
	u.Known = u.Known && v.Known
	u.Micros += v.Micros
	u.InputTokens += v.InputTokens
	u.OutputTokens += v.OutputTokens
	u.CachedTokens += v.CachedTokens
	u.CacheWriteTokens += v.CacheWriteTokens
	u.Hits += v.Hits
	u.Calls += v.Calls
	u.Retries += v.Retries
}

func matchesPrice(call ai.Call, rate ai.ModelRate) bool {
	return rate.ModelID == call.ModelID && rate.Provider == call.Provider &&
		(call.Provider == ai.ProviderFake || rate.InputPerMTokMicroUSD > 0 && rate.OutputPerMTokMicroUSD > 0)
}

// ReserveComparison runs only on the isolated baseline router. A missing meter
// means the call is outside the authorized reader or time window.
func (r TrialRecorder) ReserveComparison(ctx context.Context, provider, modelID string, req model.Request) error {
	m, ok := ctx.Value(reviewMeterKey{}).(*reviewMeter)
	if !ok || ctx.Err() != nil {
		return ai.ErrBudgetDeferred
	}
	call := ai.Call{Provider: provider, ModelID: modelID}
	var price ai.ModelRate
	ok = false
	if r.Rate != nil {
		price, ok = r.Rate(call)
	}
	if !ok || !matchesPrice(call, price) {
		m.mu.Lock()
		m.usage.PricingFailures++
		m.mu.Unlock()
		m.trial.Stop()
		return ai.ErrBudgetDeferred
	}
	limit := ai.HomeReservation(price, req)
	m.mu.Lock()
	defer m.mu.Unlock()
	c := m.trial
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.active(c.now()) || !m.usage.Known || limit <= 0 || limit > c.plan.MaxCallMicros || limit > c.available() {
		m.usage.BudgetRefusals++
		return ai.ErrBudgetDeferred
	}
	c.pending += limit
	m.reserved += limit
	return nil
}

func freeRefusal(call ai.Call) bool {
	return call.UnbilledRefusal && !call.LogicalCallID.IsZero() && call.Attempt > 0 && call.TokensIn == 0 && call.TokensOut == 0 && call.CachedTokens == 0 && call.CacheWriteTokens == 0
}

func (cost *ReviewCost) ratios(lines, supported int) {
	cost.Requests = cost.Usage.Calls - cost.Usage.Hits
	if lines > 0 {
		cost.RequestsPerHundredLines = 100 * float64(cost.Requests) / float64(lines)
	}
	if supported > 0 && cost.Usage.Known {
		rate := float64(cost.Usage.Micros) / float64(supported)
		cost.MicrosPerSupportedAction = &rate
	}
}

func (u TrialUsage) zeroRequest() bool {
	return u.Known && u.Calls == u.Hits && u.PricingFailures == 0 && u.BudgetRefusals == 0
}
