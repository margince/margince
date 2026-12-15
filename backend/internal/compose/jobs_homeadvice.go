// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The model's sentence under a deal on Home.
//
// The cg:home-advice consumer queues one rewrite per changed deal. The job
// recomputes the deal's standing. It writes one sentence for each person who has
// the deal on Home. It asks the model in at most one pass in five
// minutes, and only when the evidence changed. The nightly pass queues the
// same job for deals whose sentence is out of date. It asks no model itself.
// Home never waits for any of it and shows the rule sentence meanwhile.

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/compose/dealstanding"
	"github.com/margince/margince/backend/internal/compose/homeadvice"
	"github.com/margince/margince/backend/internal/compose/standingline"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/generatedsummary"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// homeAdviceActor names the rewrite as the principal of its reads and writes.
const homeAdviceActor = "system:home-advice"

const (
	// homeAdviceCatchupPage is how many stale deals one read of the nightly pass lists.
	homeAdviceCatchupPage = 100
	// homeAdviceCatchupLimit is how many rewrites the nightly pass queues.
	// The rest wait for the next night, so the queue cannot grow without bound.
	homeAdviceCatchupLimit = 500
)

// HomeAdviceRewriteArgs is the rewrite of one deal's Home sentence. Unique on
// the deal while one waits or runs, so a burst of mail on one deal is one job.
type HomeAdviceRewriteArgs struct {
	DealID ids.UUID `json:"deal_id" river:"unique"`
}

// Kind is the string River persists for this job.
func (HomeAdviceRewriteArgs) Kind() string { return "home_advice_rewrite" }

func homeAdviceRewriteInsertOpts() *river.InsertOpts {
	return jobs.QueuedAs[HomeAdviceRewriteArgs](&river.InsertOpts{
		MaxAttempts: oneOffJobMaxAttempts,
		UniqueOpts:  river.UniqueOpts{ByArgs: true, ByState: activeSweepStates},
	})
}

// HomeAdviceCatchupArgs is the nightly pass that queues a rewrite for each deal
// whose sentence is out of date.
type HomeAdviceCatchupArgs struct{}

// Kind is the string River persists for this job.
func (HomeAdviceCatchupArgs) Kind() string { return "home_advice_catchup" }

// InsertOpts carries the attempt cap the declaration publishes.
func (HomeAdviceCatchupArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 3, UniqueOpts: river.UniqueOpts{ByState: activeSweepStates}}
}

// HomeAdviceEnqueuer queues a job in a transaction the caller holds.
type HomeAdviceEnqueuer interface {
	EnqueueTx(ctx context.Context, tx pgx.Tx, args river.JobArgs, opts *river.InsertOpts) error
}

func enqueueHomeAdviceRewrite(ctx context.Context, tx pgx.Tx, queue HomeAdviceEnqueuer, deal ids.UUID) error {
	return queue.EnqueueTx(ctx, tx, HomeAdviceRewriteArgs{DealID: deal}, homeAdviceRewriteInsertOpts())
}

// NewHomeAdviceTrigger builds the cg:home-advice consumer.
func NewHomeAdviceTrigger(pool *pgxpool.Pool, queue HomeAdviceEnqueuer, log *slog.Logger) *homeadvice.Trigger {
	enqueue := func(ctx context.Context, tx pgx.Tx, deal ids.UUID) error {
		return enqueueHomeAdviceRewrite(ctx, tx, queue, deal)
	}
	resolver := dealstanding.New(pool, deals.NewStore(InstallationDB(pool), DealsInstallation()), nil, log)
	return homeadvice.NewTrigger(pool, resolver, enqueue, log)
}

type homeAdviceRewriteWorker struct{ rewriter *homeadvice.Rewriter }

func (w homeAdviceRewriteWorker) Work(ctx context.Context, job *river.Job[HomeAdviceRewriteArgs]) error {
	out, err := w.rewriter.Rewrite(principal.SystemActing(ctx, homeAdviceActor), job.Args.DealID)
	if err == nil && !out.RunAgainAt.IsZero() {
		return river.JobSnooze(max(time.Second, time.Until(out.RunAgainAt)))
	}
	return jobs.FaultContext(ctx, err)
}

type homeAdviceCatchupWorker struct {
	pool    *pgxpool.Pool
	queue   HomeAdviceEnqueuer
	routing func() string
	log     *slog.Logger
}

// Work queues a rewrite for each stale deal, and no more than the limit. Deals
// whose reader had nothing to open come after them, so they never take the room
// of a stale one. It asks no model: the rewrite job does, under the call floor.
func (w homeAdviceCatchupWorker) Work(ctx context.Context, _ *river.Job[HomeAdviceCatchupArgs]) error {
	ctx = principal.SystemActing(ctx, homeAdviceActor)
	routingKey, base := standingline.RoutingKey(w.routing()), identity.BaseLanguageForPrompt(ctx, w.pool)
	stale, err := w.queueEach(ctx, homeAdviceCatchupLimit, func(tx pgx.Tx, after ids.UUID) ([]ids.UUID, error) {
		return generatedsummary.StaleDealAdviceTx(ctx, tx, after, homeAdviceCatchupPage, routingKey, base)
	})
	if err != nil {
		return jobs.FaultContext(ctx, err)
	}
	unread, err := w.queueEach(ctx, homeAdviceCatchupLimit-stale, func(tx pgx.Tx, after ids.UUID) ([]ids.UUID, error) {
		return generatedsummary.UnreadDealAdviceTx(ctx, tx, after, homeAdviceCatchupPage)
	})
	if err != nil {
		return jobs.FaultContext(ctx, err)
	}
	w.log.InfoContext(ctx, "the Home sentences that were out of date were queued", "deals", stale, "tried_again", unread)
	return nil
}

// queueEach queues a rewrite for each deal the pages list, until the limit is
// reached, and says how many it queued.
func (w homeAdviceCatchupWorker) queueEach(
	ctx context.Context, limit int, list func(tx pgx.Tx, after ids.UUID) ([]ids.UUID, error),
) (int, error) {
	after, queued := ids.Nil, 0
	for queued < limit {
		var page []ids.UUID
		if err := database.WithTx(ctx, w.pool, func(tx pgx.Tx) (err error) {
			if page, err = list(tx, after); err != nil {
				return err
			}
			for _, deal := range page {
				if err := enqueueHomeAdviceRewrite(ctx, tx, w.queue, deal); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return queued, err
		}
		queued += len(page)
		if len(page) < homeAdviceCatchupPage {
			break
		}
		after = page[len(page)-1]
	}
	return queued, nil
}

func newHomeAdviceRewriter(pool *pgxpool.Pool, cfg JobRunnerConfig, log *slog.Logger) *homeadvice.Rewriter {
	passes := newDealStandingPasses(pool, log)
	return homeadvice.NewRewriter(pool, passes, DealStandingSeat(pool),
		activities.NewStore(InstallationDB(pool)), cfg.StandingLineBrain, routingVersionOf(cfg), time.Now)
}

func addHomeAdviceJobs(reg *jobRegistry, pool *pgxpool.Pool, cfg JobRunnerConfig, log *slog.Logger) {
	addDeclaredWorker[HomeAdviceRewriteArgs](reg, homeAdviceRewriteWorker{newHomeAdviceRewriter(pool, cfg, log)})
	queue, err := callerTxJobs()
	if err != nil {
		log.Error("the Home sentence catch-up has no way to queue its rewrites", "error", err)
		return
	}
	addDeclaredWorker[HomeAdviceCatchupArgs](reg, homeAdviceCatchupWorker{pool: pool, queue: queue, routing: routingVersionOf(cfg), log: log})
}

// addHomeAdviceCatchupJob places the nightly catch-up on its schedule. Its
// worker exists only with a model lane, so the schedule does too.
func addHomeAdviceCatchupJob(cfg JobRunnerConfig) []*river.PeriodicJob {
	if cfg.StandingLineBrain == nil {
		return nil
	}
	return periodicFor(cfg, HomeAdviceCatchupArgs{})
}

// routingVersionOf is the routing version the status line is keyed to. Without
// one the key is empty.
func routingVersionOf(cfg JobRunnerConfig) func() string {
	if cfg.StandingLineRoutingVersion == nil {
		return func() string { return "" }
	}
	return cfg.StandingLineRoutingVersion
}
