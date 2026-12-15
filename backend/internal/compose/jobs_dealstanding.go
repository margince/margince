// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The stored standing of an open deal.
// The cg:deal-standing consumer queues one recompute per deal when something
// the standing rests on changes.
// A five-minute sweep follows the stored clock boundaries.
// A daily sweep is the safety net behind it.
// A backfill fills rows that have none.

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/compose/dealstanding"
	"github.com/margince/margince/backend/internal/compose/dealstatus"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const (
	dealStandingActor = "system:deal-standing"
)

// DealStandingRecomputeArgs is one recompute of an open deal's stored standing.
type DealStandingRecomputeArgs struct {
	DealID ids.UUID `json:"deal_id" river:"unique"`
}

// Kind is the string River persists for this job.
func (DealStandingRecomputeArgs) Kind() string { return "deal_standing_recompute" }

func dealStandingRecomputeInsertOpts() *river.InsertOpts {
	return jobs.QueuedAs[DealStandingRecomputeArgs](&river.InsertOpts{MaxAttempts: 3})
}

// enqueueDealStanding queues one recompute unless one for the deal is waiting
// to start. A recompute already running is not enough: its reads may predate
// the change, so the change queues another. River's unique jobs cannot say
// this, because they always count a running job.
func enqueueDealStanding(ctx context.Context, tx pgx.Tx, queue DealStandingEnqueuer, deal ids.UUID) error {
	args := DealStandingRecomputeArgs{DealID: deal}
	waiting, err := jobs.IsWaitingTx(ctx, tx, args)
	if err != nil || waiting {
		return err
	}
	return queue.EnqueueTx(ctx, tx, args, dealStandingRecomputeInsertOpts())
}

// DealStandingSweepArgs is the daily recompute of every open deal.
type DealStandingSweepArgs struct{}

// Kind is the string River persists for this job.
func (DealStandingSweepArgs) Kind() string { return "deal_standing_sweep" }

// InsertOpts carries the attempt cap the declaration publishes.
func (DealStandingSweepArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 3, UniqueOpts: river.UniqueOpts{ByState: activeSweepStates}}
}

// DealStandingDueSweepArgs is the frequent recompute of the open deals whose
// stored clock boundary has come.
type DealStandingDueSweepArgs struct{}

// Kind is the string River persists for this job.
func (DealStandingDueSweepArgs) Kind() string { return "deal_standing_due_sweep" }

// InsertOpts carries the attempt cap the declaration publishes.
func (DealStandingDueSweepArgs) InsertOpts() river.InsertOpts {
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

// queueDealStanding queues the recompute of one deal in the caller's
// transaction, so the work commits with the change that asks for it.
func queueDealStanding(ctx context.Context, tx pgx.Tx, deal ids.UUID) error {
	queue, err := callerTxJobs()
	if err != nil {
		return err
	}
	return enqueueDealStanding(ctx, tx, queue, deal)
}

// queueOwnersDealStandings queues the recompute of every open deal a member
// owns. A saved set of working hours moves the suggested times of those deals.
func queueOwnersDealStandings(ctx context.Context, tx pgx.Tx, owner ids.UUID) error {
	system := principal.SystemActing(ctx, dealStandingActor)
	owned, err := deals.NewStore(nil, DealsInstallation()).OpenDealsOfOwnerTx(system, tx, owner)
	if err != nil {
		return err
	}
	for _, deal := range owned {
		if err := queueDealStanding(ctx, tx, deal); err != nil {
			return err
		}
	}
	return nil
}

// NewDealStandingTrigger builds the cg:deal-standing consumer.
func NewDealStandingTrigger(pool *pgxpool.Pool, queue DealStandingEnqueuer, log *slog.Logger) *dealstanding.Trigger {
	enqueue := func(ctx context.Context, tx pgx.Tx, deal ids.UUID) error {
		return enqueueDealStanding(ctx, tx, queue, deal)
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

// DealStandingSeat is the seat of one person, whatever their status. A deal's
// stored standing is computed as its owner's, and each Home sentence as its
// reader's.
func DealStandingSeat(pool *pgxpool.Pool) dealstatus.SeatContext {
	return dealstanding.OwnerReadingSeat(IdentityService(pool))
}

func newDealStandingPasses(pool *pgxpool.Pool, log *slog.Logger) *dealstanding.Passes {
	store := deals.NewStore(InstallationDB(pool), DealsInstallation())
	stored := dealstatus.NewStoredStandings(newDealStatusService(pool, time.Now), store, DealStandingSeat(pool))
	stored = stored.WithMoves(dealstanding.NewBuyerNotices(notices.NewStore(nil), log).OnMove)
	reviews := dealstanding.NewHolderReviews(dealstanding.OwnerSeat(IdentityService(pool)), store, store, activities.NewStore(InstallationDB(pool)))
	return dealstanding.NewPasses(pool, stored, store, log).WithHolderReviews(reviews)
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

type dealStandingDueSweepWorker struct{ passes *dealstanding.Passes }

func (w dealStandingDueSweepWorker) Work(ctx context.Context, _ *river.Job[DealStandingDueSweepArgs]) error {
	_, err := w.passes.SweepDue(principal.SystemActing(ctx, dealStandingActor))
	return jobs.FaultContext(ctx, err)
}

type dealStandingBackfillWorker struct{ passes *dealstanding.Passes }

func (w dealStandingBackfillWorker) Work(ctx context.Context, _ *river.Job[DealStandingBackfillArgs]) error {
	return jobs.FaultContext(ctx, w.passes.Sweep(principal.SystemActing(ctx, dealStandingActor), true))
}

func addDealStandingJobs(reg *jobRegistry, pool *pgxpool.Pool, log *slog.Logger) {
	passes := newDealStandingPasses(pool, log)
	addDeclaredWorker[DealStandingRecomputeArgs](reg, dealStandingRecomputeWorker{passes})
	addDeclaredWorker[DealStandingSweepArgs](reg, dealStandingSweepWorker{passes})
	addDeclaredWorker[DealStandingDueSweepArgs](reg, dealStandingDueSweepWorker{passes})
	addDeclaredWorker[DealStandingBackfillArgs](reg, dealStandingBackfillWorker{passes})
}
