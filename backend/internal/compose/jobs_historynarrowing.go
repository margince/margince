// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// CaptureHistoryNarrowingArgs narrows one batch of one mailbox's earlier mail.
type CaptureHistoryNarrowingArgs struct{}

// Kind is the stable job identifier River persists in river_job.
func (CaptureHistoryNarrowingArgs) Kind() string { return "capture_history_narrowing" }

// FleetWide marks this as answering for the whole installation: it owns no
// workspace, and walks them itself (jobs.FleetWide).
func (CaptureHistoryNarrowingArgs) FleetWide() {}

type captureHistoryNarrowingWorker struct {
	pool     *pgxpool.Pool
	registry *capture.Registry
}

// A running batch may have taken its snapshot before a new request. Each
// request needs a wake and the existing transaction lock serializes claims.
func enqueueHistoryNarrowing(ctx context.Context, tx pgx.Tx, delay time.Duration) error {
	runner, err := callerTxJobs()
	if err != nil {
		return err
	}
	opts := jobs.QueuedAs[CaptureHistoryNarrowingArgs](&river.InsertOpts{MaxAttempts: periodicPassMaxAttempts})
	if delay > 0 {
		opts.ScheduledAt = time.Now().Add(delay)
	}
	return runner.EnqueueWaitingTx(ctx, tx, CaptureHistoryNarrowingArgs{}, opts)
}

func (w *captureHistoryNarrowingWorker) Work(ctx context.Context, _ *river.Job[CaptureHistoryNarrowingArgs]) error {
	if w.registry == nil {
		return nil
	}
	return jobs.FaultContext(ctx, runInstallationPass(ctx, w.pool, func(ctx context.Context, _ ids.UUID) error {
		_, err := w.registry.NarrowPendingHistory(principal.SystemActing(ctx, "system:history_narrowing"))
		return err
	}))
}
