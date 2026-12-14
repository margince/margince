// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homeadvice

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/shared/kernel/events"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// backlogWindow skips replayed history: a new consumer group starts at the
// stream's beginning, and the nightly pass covers old rows.
const backlogWindow = 7 * 24 * time.Hour

// Enqueue queues one rewrite of the deal's sentence, in the transaction it is given.
type Enqueue func(ctx context.Context, tx pgx.Tx, deal ids.UUID) error

// DealsOf names the open deals an event moves. The deal standing consumer
// implements it, so both consumers read one event the same way.
type DealsOf interface {
	DealsOf(ctx context.Context, tx pgx.Tx, env events.Envelope) ([]ids.UUID, error)
}

// Trigger is the cg:home-advice consumer: one rewrite for each deal a counted
// event changed.
type Trigger struct {
	pool    *pgxpool.Pool
	deals   DealsOf
	enqueue Enqueue
	log     *slog.Logger
	now     func() time.Time
}

// NewTrigger builds the consumer.
func NewTrigger(pool *pgxpool.Pool, deals DealsOf, enqueue Enqueue, log *slog.Logger) *Trigger {
	return &Trigger{pool: pool, deals: deals, enqueue: enqueue, log: log, now: time.Now}
}

// WithClock sets the clock the backlog window is read against.
func (t *Trigger) WithClock(now func() time.Time) *Trigger {
	withClock := *t
	withClock.now = now
	return &withClock
}

// HandleEvent queues one rewrite for each deal the event changed, when the
// table says the type counts. An imported event is left to the nightly pass.
func (t *Trigger) HandleEvent(ctx context.Context, env events.Envelope) error {
	if decision, ok := DecisionOf(env.Type); !ok || !decision.Rewrite || t.now().Sub(env.OccurredAt) > backlogWindow {
		return nil
	}
	return pgx.BeginFunc(ctx, t.pool, func(tx pgx.Tx) error {
		dealIDs, err := t.deals.DealsOf(ctx, tx, env)
		if err != nil {
			return err
		}
		for _, deal := range dealIDs {
			if err := t.enqueue(ctx, tx, deal); err != nil {
				return err
			}
		}
		return nil
	})
}
