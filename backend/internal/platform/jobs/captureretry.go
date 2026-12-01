// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package jobs

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// RetryCaptureJobsTx retries retained jobs through River inside the caller's audit transaction.
func (r *Runner) RetryCaptureJobsTx(ctx context.Context, tx pgx.Tx, connection ids.UUID, kinds []string,
	retained func(ids.UUID, string) (bool, error),
) (int, error) {
	if _, err := database.WorkspaceTx(ctx, tx); err != nil {
		return 0, err
	}
	count, after := 0, int64(0)
	for count < 100 {
		candidates, err := captureRetryCandidates(ctx, tx, connection, kinds, after)
		if err != nil {
			return 0, err
		}
		if len(candidates) == 0 {
			break
		}
		for _, item := range candidates {
			after = item.job
			keep, err := retained(item.raw, item.link)
			if err != nil {
				return 0, err
			}
			if !keep {
				continue
			}
			retried, err := r.retryCaptureJobTx(ctx, tx, item.job)
			if err != nil {
				return 0, err
			}
			if !retried {
				continue
			}
			count++
			if count == 100 {
				break
			}
		}
	}
	return count, nil
}

type captureRetryCandidate struct {
	job  int64
	raw  ids.UUID
	link string
}

func captureRetryCandidates(ctx context.Context, tx pgx.Tx, connection ids.UUID, kinds []string, after int64) ([]captureRetryCandidate, error) {
	rows, err := tx.Query(ctx, `SELECT id, (args->>'raw_capture_id')::uuid, coalesce(args->>'business_link_id', '') FROM river_job
 WHERE kind=ANY(@kinds) AND args->>'connection_id'=@connection
 AND state='discarded' AND id>@after ORDER BY id LIMIT 100 FOR UPDATE`, pgx.NamedArgs{"kinds": kinds, "connection": connection.String(), "after": after})
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (captureRetryCandidate, error) {
		var item captureRetryCandidate
		err := row.Scan(&item.job, &item.raw, &item.link)
		return item, err
	})
}

func (r *Runner) retryCaptureJobTx(ctx context.Context, tx pgx.Tx, id int64) (bool, error) {
	savepoint, err := tx.Begin(ctx)
	if err != nil {
		return false, err
	}
	_, retryErr := r.client.JobRetryTx(ctx, savepoint, id)
	if retryErr == nil {
		return true, savepoint.Commit(ctx)
	}
	if err := savepoint.Rollback(ctx); err != nil {
		return false, errors.Join(retryErr, err)
	}
	constraint, unique := storekit.UniqueViolation(retryErr)
	if !unique || constraint != "river_job_unique_idx" {
		return false, retryErr
	}
	// A redelivery already owns the same unique work; only its obsolete job goes.
	_, err = r.client.JobDeleteTx(ctx, tx, id)
	return false, err
}
