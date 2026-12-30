// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"context"
	"encoding/json"
	"errors"
	"os"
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
	reserved int64
	Usage    TrialUsage
	SQL      database.StatementCost
	Duration time.Duration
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
		key := attemptKey{call.LogicalCallID, call.Attempt}
		if m.seen[key] {
			continue
		}
		m.seen[key] = true
		u := &m.usage
		u.Calls++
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
	if usage.Calls == 0 && m.dispatched {
		usage.Known = false
	}
	return ReviewCost{reserved: m.reserved, Usage: usage, SQL: m.db.Cost().Minus(m.before), Duration: end.Sub(m.start)}
}

func (u *TrialUsage) add(v TrialUsage) {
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

// Reserve the whole allowance on the evaluation host. A crash or a second
// worker must not be able to spend it again by reopening the same window.
func (p ComparisonPlan) claim() error {
	root, err := os.OpenRoot(p.Directory)
	if err != nil {
		return err
	}
	file, err := root.OpenFile(p.ID.String()+".json", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return errors.Join(err, root.Close())
	}
	write := json.NewEncoder(file).Encode(p)
	return errors.Join(write, file.Sync(), file.Close(), root.Close())
}

func matchesPrice(call ai.Call, rate ai.ModelRate) bool {
	return rate.ModelID == call.ModelID && rate.Provider == call.Provider &&
		(call.Provider == ai.ProviderFake || rate.InputPerMTokMicroUSD > 0 && rate.OutputPerMTokMicroUSD > 0)
}

// ReserveComparison runs only on the isolated baseline router. A missing meter
// means the call is outside the authorized reader or time window.
func (r TrialRecorder) ReserveComparison(ctx context.Context, provider, modelID string, req model.Request) error {
	m, ok := ctx.Value(reviewMeterKey{}).(*reviewMeter)
	if !ok || r.Rate == nil || ctx.Err() != nil {
		return ai.ErrBudgetDeferred
	}
	call := ai.Call{Provider: provider, ModelID: modelID}
	price, ok := r.Rate(call)
	if !ok || !matchesPrice(call, price) {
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
		return ai.ErrBudgetDeferred
	}
	c.pending += limit
	m.reserved += limit
	return nil
}

func freeRefusal(call ai.Call) bool {
	return call.UnbilledRefusal && !call.LogicalCallID.IsZero() && call.Attempt > 0 && call.TokensIn == 0 && call.TokensOut == 0 && call.CachedTokens == 0 && call.CacheWriteTokens == 0
}
