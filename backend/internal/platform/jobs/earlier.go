// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package jobs

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
)

// EarlierUnfinishedTx says whether a job of job's kind, enqueued before it with
// the same value for arg, may still do its work. Only earlier jobs count, so two
// jobs that ask this can never wait for each other.
func EarlierUnfinishedTx[T river.JobArgs](ctx context.Context, tx pgx.Tx, job *river.Job[T], arg, value string) (bool, error) {
	var unfinished bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM river_job
		 WHERE kind = @kind AND id < @id AND args->>@arg::text = @value
		   AND state IN ('available', 'pending', 'retryable', 'running', 'scheduled'))`, pgx.StrictNamedArgs{
		"kind": job.Args.Kind(), "id": job.ID, "arg": arg, "value": value,
	}).Scan(&unfinished); err != nil {
		return false, fmt.Errorf("jobs: reading whether an earlier %s still runs: %w", job.Args.Kind(), err)
	}
	return unfinished, nil
}
