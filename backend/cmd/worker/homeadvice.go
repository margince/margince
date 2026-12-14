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

// startHomeAdvice starts the cg:home-advice consumer, which queues one rewrite
// of a deal's Home sentence for each deal a mail, call or meeting changed. Only
// with a summarize lane: the rewrite job registers nothing without one, and
// River discards a job no worker claims. Home keeps the rule sentence then.
func startHomeAdvice(
	ctx context.Context, pool *pgxpool.Pool, rdb *redis.Client, readable bool,
	background *sync.WaitGroup, logger *slog.Logger, stdout io.Writer,
) error {
	if !readable {
		return nil
	}
	inserter, err := jobs.NewInserter(pool, logger)
	if err != nil {
		return fmt.Errorf("worker: the Home sentence inserter: %w", err)
	}
	trigger := compose.NewHomeAdviceTrigger(pool, inserter, logger)
	_, _ = fmt.Fprintln(stdout, "worker rewriting a deal's Home sentence when its evidence changes (cg:home-advice)")
	background.Go(func() { runSubscriber(ctx, rdb, "cg:home-advice", trigger.HandleEvent, logger, 0) })
	return nil
}
