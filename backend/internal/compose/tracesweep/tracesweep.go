// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package tracesweep runs one workspace's capture retention tick: it deletes
// the trace rows past their window and destroys the held forwards past theirs,
// with the answers members got about them.
package tracesweep

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// Destroyer is the one purge executor, which compose's capture purger owns. A
// nil purger is a role with no object store, and its method does nothing.
type Destroyer interface {
	DestroyExpiredForwards(ctx context.Context, subject capture.PurgeSubject) error
}

// ExpireForwards deletes the old answers to members and hands the held forwards past
// their window to the executor, which is what every selected purge goes through.
func ExpireForwards(ctx context.Context, pool *pgxpool.Pool, purge Destroyer) error {
	var subject capture.PurgeSubject
	if err := database.WithTx(ctx, pool, func(tx pgx.Tx) (err error) {
		if err := capture.DeleteOldChatNoticesTx(ctx, tx); err != nil {
			return err
		}
		subject, err = capture.SelectExpiredForwardsTx(ctx, tx)
		return err
	}); err != nil {
		return err
	}
	return purge.DestroyExpiredForwards(ctx, subject)
}

// actorID names the sweep in whatever it touches.
const actorID = "system:capture-trace-sweep"

// Installation sweeps the installation. The system principal is bound here and assigned,
// because a queue carries no principal. No member decides whether an expired
// diagnostic trace goes. The handle needs no live workspace, because the sweep
// must still delete the traces an earlier company left.
func Installation(ctx context.Context, pool *pgxpool.Pool, window time.Duration, purge Destroyer) error {
	wsCtx := principal.SystemActing(ctx, actorID)
	db := database.NewAcrossWorkspaces(pool)
	if _, err := capture.NewTraceStore(db).SweepOlderThan(wsCtx, window); err != nil {
		return err
	}
	return ExpireForwards(wsCtx, pool, purge)
}
