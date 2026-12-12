// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package jobs

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
)

// IsRunningTx distinguishes a lost execution from a durable job waiting for its due time.
func IsRunningTx(ctx context.Context, tx pgx.Tx, job river.JobArgs) (bool, error) {
	return inStateTx(ctx, tx, job, "running")
}

// IsWaitingTx reports whether a job with these args is queued and has not
// started, so its reads are still ahead of it.
func IsWaitingTx(ctx context.Context, tx pgx.Tx, job river.JobArgs) (bool, error) {
	return inStateTx(ctx, tx, job, "available", "pending", "scheduled", "retryable")
}

func inStateTx(ctx context.Context, tx pgx.Tx, job river.JobArgs, states ...string) (bool, error) {
	encoded, err := json.Marshal(job)
	if err != nil {
		return false, err
	}
	var found bool
	err = tx.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM river_job WHERE kind=$1 AND args @> $2::jsonb AND state::text = ANY($3::text[]))`,
		job.Kind(), encoded, states).Scan(&found)
	return found, err
}
