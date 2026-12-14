// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/platform/jobs"
)

// startDealStanding starts the cg:deal-standing consumer. It queues a recompute
// of an open deal's stored standing when something the standing rests on
// changes. It also queues the backfill for deals that have none. No model is
// involved, so it runs on every installation. A failed backfill is logged, and
// the nightly sweep covers it.
func startDealStanding(
	ctx context.Context, pool *pgxpool.Pool, rdb *redis.Client,
	background *sync.WaitGroup, logger *slog.Logger, stdout io.Writer,
) {
	inserter, err := jobs.NewInserter(pool, logger)
	if err != nil {
		logger.Error("worker: the deal standing inserter", "err", err)
		return
	}
	if err := compose.EnqueueDealStandingBackfill(ctx, pool, inserter); err != nil {
		logger.Error("worker: queueing the deal standing backfill", "err", err)
	}
	trigger := compose.NewDealStandingTrigger(pool, inserter, logger)
	_, _ = fmt.Fprintln(stdout, "worker keeping each open deal's stored standing current (cg:deal-standing)")
	background.Go(func() { runSubscriber(ctx, rdb, "cg:deal-standing", trigger.HandleEvent, logger, 0) })
}
