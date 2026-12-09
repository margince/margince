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
)

// startDealPeople starts the cg:deal-people consumer, which seats on a deal the
// people its records name. It reads and matches names with no model, so it
// runs on every installation.
func startDealPeople(ctx context.Context, pool *pgxpool.Pool, rdb *redis.Client, background *sync.WaitGroup, logger *slog.Logger, stdout io.Writer) {
	trigger := compose.NewDealPeopleTrigger(pool, logger)
	_, _ = fmt.Fprintln(stdout, "worker seating the people a deal names (cg:deal-people)")
	background.Go(func() { runSubscriber(ctx, rdb, "cg:deal-people", trigger.HandleEvent, logger, 0) })
}
