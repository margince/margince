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
	"github.com/margince/margince/backend/internal/compose/dealseats"
	"github.com/margince/margince/backend/internal/modules/contacts"
)

// startDealSeats starts the cg:deal-seats consumer, which seats on a deal the
// contacts and colleagues its records name. It matches names with no model, so
// it runs on every installation.
func startDealSeats(ctx context.Context, pool *pgxpool.Pool, rdb *redis.Client, background *sync.WaitGroup, logger *slog.Logger, stdout io.Writer) {
	trigger := dealseats.New(pool, contacts.NewStore(compose.InstallationDB(pool)), logger)
	_, _ = fmt.Fprintln(stdout, "worker seating whom a deal's records name (cg:deal-seats)")
	background.Go(func() { runSubscriber(ctx, rdb, "cg:deal-seats", trigger.HandleEvent, logger, 0) })
}
