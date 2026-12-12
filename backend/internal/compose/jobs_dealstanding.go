// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The stored standing of an open deal. The cg:deal-standing consumer queues one
// recompute per deal when something the standing rests on changes. A daily
// sweep follows the clock, and a backfill fills rows that have none.

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/margince/margince/backend/internal/compose/dealstanding"
	"github.com/margince/margince/backend/internal/compose/dealstatus"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const (
	dealStandingActor = "system:deal-standing"
)

// queuedStandingStates are the states in which a queued recompute still has its
// reads ahead of it. A run in flight is left out, so an event that lands after
// its reads queues another.
var queuedStandingStates = []rivertype.JobState{
	rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateScheduled, rivertype.JobStateRetryable,
}

// DealStandingRecomputeArgs is one recompute of an open deal's stored standing.
type DealStandingRecomputeArgs struct {
	DealID ids.UUID `json:"deal_id" river:"unique"`
}

// Kind is the string River persists for this job.
func (DealStandingRecomputeArgs) Kind() string { return "deal_standing_recompute" }

func dealStandingRecomputeInsertOpts() *river.InsertOpts {
	return jobs.QueuedAs[DealStandingRecomputeArgs](&river.InsertOpts{
		MaxAttempts: 3,
		UniqueOpts:  river.UniqueOpts{ByArgs: true, ByState: queuedStandingStates},
	})
}

// DealStandingSweepArgs is the daily recompute of every open deal.
type DealStandingSweepArgs struct{}

// Kind is the string River persists for this job.
func (DealStandingSweepArgs) Kind() string { return "deal_standing_sweep" }

// InsertOpts carries the attempt cap the declaration publishes.
func (DealStandingSweepArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 3, UniqueOpts: river.UniqueOpts{ByState: activeSweepStates}}
}

// DealStandingBackfillArgs recomputes the open deals with no current standing.
type DealStandingBackfillArgs struct{}

// Kind is the string River persists for this job.
func (DealStandingBackfillArgs) Kind() string { return "deal_standing_backfill" }

func dealStandingBackfillInsertOpts() *river.InsertOpts {
	return jobs.QueuedAs[DealStandingBackfillArgs](&river.InsertOpts{
		MaxAttempts: 3,
		UniqueOpts:  river.UniqueOpts{ByArgs: true, ByState: activeSweepStates},
	})
}

// DealStandingEnqueuer queues a job in a transaction the caller holds.
type DealStandingEnqueuer interface {
	EnqueueTx(ctx context.Context, tx pgx.Tx, args river.JobArgs, opts *river.InsertOpts) error
}

// NewDealStandingTrigger builds the cg:deal-standing consumer.
func NewDealStandingTrigger(pool *pgxpool.Pool, queue DealStandingEnqueuer, log *slog.Logger) *dealstanding.Trigger {
	enqueue := func(ctx context.Context, tx pgx.Tx, deal ids.UUID) error {
		return queue.EnqueueTx(ctx, tx, DealStandingRecomputeArgs{DealID: deal}, dealStandingRecomputeInsertOpts())
	}
	return dealstanding.New(pool, deals.NewStore(InstallationDB(pool), DealsInstallation()), enqueue, log)
}

// EnqueueDealStandingBackfill queues the backfill once. A second call while one
// is queued or running adds nothing.
func EnqueueDealStandingBackfill(ctx context.Context, pool *pgxpool.Pool, queue DealStandingEnqueuer) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		return queue.EnqueueTx(ctx, tx, DealStandingBackfillArgs{}, dealStandingBackfillInsertOpts())
	})
}

func newDealStandingPasses(pool *pgxpool.Pool, log *slog.Logger) *dealstanding.Passes {
	store := deals.NewStore(InstallationDB(pool), DealsInstallation())
	stored := dealstatus.NewStoredStandings(newDealStatusService(pool, time.Now), store, dealstanding.OwnerSeat(IdentityService(pool)))
	return dealstanding.NewPasses(pool, stored, store, log)
}

type dealStandingRecomputeWorker struct{ passes *dealstanding.Passes }

func (w dealStandingRecomputeWorker) Work(ctx context.Context, job *river.Job[DealStandingRecomputeArgs]) error {
	_, err := w.passes.Recompute(principal.SystemActing(ctx, dealStandingActor), []ids.UUID{job.Args.DealID})
	return jobs.FaultContext(ctx, err)
}

type dealStandingSweepWorker struct{ passes *dealstanding.Passes }

func (w dealStandingSweepWorker) Work(ctx context.Context, _ *river.Job[DealStandingSweepArgs]) error {
	return jobs.FaultContext(ctx, w.passes.Sweep(principal.SystemActing(ctx, dealStandingActor), false))
}

type dealStandingBackfillWorker struct{ passes *dealstanding.Passes }

func (w dealStandingBackfillWorker) Work(ctx context.Context, _ *river.Job[DealStandingBackfillArgs]) error {
	return jobs.FaultContext(ctx, w.passes.Sweep(principal.SystemActing(ctx, dealStandingActor), true))
}

func addDealStandingJobs(reg *jobRegistry, pool *pgxpool.Pool, log *slog.Logger) {
	passes := newDealStandingPasses(pool, log)
	addDeclaredWorker[DealStandingRecomputeArgs](reg, dealStandingRecomputeWorker{passes})
	addDeclaredWorker[DealStandingSweepArgs](reg, dealStandingSweepWorker{passes})
	addDeclaredWorker[DealStandingBackfillArgs](reg, dealStandingBackfillWorker{passes})
}
