// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package jobs

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// A job a worker has not claimed yet. A running job is left alone: its own
// attempt decides what it does next.
const queuedJobSQL = `SELECT id FROM river_job
 WHERE kind = $1 AND args->>$2 = $3 AND state IN ('available','scheduled','retryable')
 ORDER BY id DESC LIMIT 1 FOR UPDATE`

func (r *Runner) queuedJobTx(ctx context.Context, tx pgx.Tx, kind, field string, carrier ids.UUID) (int64, bool, error) {
	var id int64
	err := tx.QueryRow(ctx, queuedJobSQL, kind, field, carrier.String()).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("jobs: finding the queued %s job: %w", kind, err)
	}
	return id, true, nil
}

// RunQueuedNowTx moves the queued job of a carrier to run at once and reports
// whether one was queued. It inserts nothing, so one request leaves one job.
func (r *Runner) RunQueuedNowTx(ctx context.Context, tx pgx.Tx, kind, field string, carrier ids.UUID) (bool, error) {
	id, queued, err := r.queuedJobTx(ctx, tx, kind, field, carrier)
	if err != nil || !queued {
		return false, err
	}
	if _, err := r.client.JobRetryTx(ctx, tx, id); err != nil {
		return false, fmt.Errorf("jobs: running the queued %s job now: %w", kind, err)
	}
	return true, nil
}

// CancelQueuedTx cancels the queued job of a carrier, in the caller's
// transaction, and reports whether one was queued.
func (r *Runner) CancelQueuedTx(ctx context.Context, tx pgx.Tx, kind, field string, carrier ids.UUID) (bool, error) {
	id, queued, err := r.queuedJobTx(ctx, tx, kind, field, carrier)
	if err != nil || !queued {
		return false, err
	}
	if _, err := r.client.JobCancelTx(ctx, tx, id); err != nil {
		return false, fmt.Errorf("jobs: cancelling the queued %s job: %w", kind, err)
	}
	return true, nil
}
