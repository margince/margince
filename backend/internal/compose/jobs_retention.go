// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// River wiring for the idempotency-retention pass: a dispatcher over EVERY
// workspace and a worker that purges one. It sits beside the other per-concern
// job files (jobs_capture.go, jobs_deals.go) rather than in jobs.go, which owns
// the runner's assembly.

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/platform/jobs"
)

// IdempotencyRetentionArgs schedules one purge of replay claims past the
// window. Always-on: the claim bodies are record snapshots, so retaining them
// past the retry they protect is subject data kept for no purpose.
type IdempotencyRetentionArgs struct{}

// Kind is the stable job identifier River persists in river_job.
func (IdempotencyRetentionArgs) Kind() string { return "idempotency_retention" }

// FleetWide marks this as answering for the whole installation: it owns no
// workspace, and walks them itself (jobs.FleetWide, ADR-0103).
func (IdempotencyRetentionArgs) FleetWide() {}

// idempotencyRetentionWorker sweeps the installation once, an archived
// predecessor's claim snapshots included: no table carries a workspace id.
type idempotencyRetentionWorker struct {
	pool    *pgxpool.Pool
	sweeper *IdempotencyRetentionSweeper
}

func (w *idempotencyRetentionWorker) Work(ctx context.Context, _ *river.Job[IdempotencyRetentionArgs]) error {
	return jobs.FaultContext(ctx, runCleanupPass(ctx, w.pool, w.sweeper.SweepWorkspace))
}
