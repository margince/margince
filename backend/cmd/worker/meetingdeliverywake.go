// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"context"
	"log/slog"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/meetingwake"
	"github.com/margince/margince/backend/internal/platform/jobs"
)

// startMeetingDeliveryWake subscribes the consumer that sends a booking, move
// or cancel to the calendar as soon as it commits, while the page waits on it.
func startMeetingDeliveryWake(ctx context.Context, pool *pgxpool.Pool, rdb *redis.Client, background *sync.WaitGroup, logger *slog.Logger) error {
	runner, err := jobs.NewInserter(pool, logger)
	if err != nil {
		return err
	}
	wake := meetingwake.New(compose.EnqueueMeetingDeliveryWake(runner))
	background.Go(func() {
		runSubscriber(ctx, rdb, "cg:meeting-delivery-wake", wake.HandleEvent, logger, 0)
	})
	return nil
}
