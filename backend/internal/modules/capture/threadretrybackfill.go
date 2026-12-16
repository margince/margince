// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

// threadRetrySpreadSeconds is the window over which reopened threads fall due,
// so the model calls of a long backlog do not land in one pass.
const threadRetrySpreadSeconds = 7 * 24 * 3600

// exhaustedUnderOldBoundSQL selects the threads retired when two tries were
// all a thread got. A thread retired by the current bound has spent all its
// tries and is left alone. So is one the owner decided about, whose status is
// no longer `unsure`. A message that is gone or restricted has nothing to check.
var exhaustedUnderOldBoundSQL = `
	FROM capture_thread_verdict v
	WHERE v.status = '` + VerdictUnsure + `'
	  AND v.disposition_reason = $1
	  AND v.attempts < ` + strconv.Itoa(ThreadVerdictMaxAttempts) + `
	  AND EXISTS (SELECT 1 FROM activity a
	               WHERE a.id = v.first_activity_id AND a.restricted_at IS NULL)`

// ReopenOldExhaustedThreadsTx puts one page of threads that ran out under the
// two-try bound back to `pending`, due somewhere in the next seven days. They
// keep their two spent tries, so each gets the three later ones. It pages over
// the ledger row id and reports every row it inspected.
func ReopenOldExhaustedThreadsTx(ctx context.Context, tx pgx.Tx, after ids.UUID, limit int) (scanned []ids.UUID, reopened int, err error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return nil, 0, err
	}
	rows, err := tx.Query(ctx, `
		WITH page AS (
		  SELECT v.id `+exhaustedUnderOldBoundSQL+` AND v.id > $2 ORDER BY v.id LIMIT $3 FOR UPDATE OF v),
		reopened AS (
		  UPDATE capture_thread_verdict t
		     SET status = '`+VerdictPending+`', disposition_reason = NULL, resolved_at = NULL,
		         next_attempt_at = now() + make_interval(secs => `+fmt.Sprint(threadRetrySpreadSeconds)+`
		                                  * ((hashtext(t.id::text) & 2147483647)::float8 / 2147483647)),
		         claimed_until = NULL, claimed_by = NULL, updated_at = now()
		    FROM page WHERE t.id = page.id
		  RETURNING t.id)
		SELECT id FROM page ORDER BY id`, ReasonThreadAttemptsExhausted, after, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("capture: reopening threads that ran out of tries: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id ids.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, 0, err
		}
		scanned = append(scanned, id)
	}
	return scanned, len(scanned), rows.Err()
}

// CountOldExhaustedThreads bounds the estimate of the data task.
func CountOldExhaustedThreads(ctx context.Context, q datatask.Querier, maximum int64) (int64, error) {
	if err := auth.Require(ctx, "data_task", principal.ActionRead); err != nil {
		return 0, err
	}
	var count int64
	if err := q.QueryRow(ctx, `SELECT count(*) FROM (SELECT 1 `+exhaustedUnderOldBoundSQL+` LIMIT $2) old`,
		ReasonThreadAttemptsExhausted, maximum+1).Scan(&count); err != nil {
		return 0, fmt.Errorf("capture: counting threads that ran out of tries: %w", err)
	}
	return count, nil
}

// ThreadRetriesDataTask gives the threads that ran out of tries under the old
// two-try bound the three later tries, once.
func ThreadRetriesDataTask() datatask.Task {
	return datatask.Task{
		ID: "core/1797356923_old_thread_checks_tried_again", Version: 1,
		Title:    systemtext.Literal("datatask.title.core.1797356923_old_thread_checks_tried_again"),
		Requires: []string{"core/1797356923"},
		Steps: []datatask.Step{{
			Name: "reopen_exhausted_threads", Limit: 100, MinLimit: 5,
			Audit: datatask.AuditPolicy{Reason: "reopens the ledger row as reopenAtSiblingTx does, which writes a retry schedule and no record decision"},
			Estimate: func(ctx context.Context, q datatask.Querier, maximum int64) (int64, bool, error) {
				count, err := CountOldExhaustedThreads(ctx, q, maximum)
				return min(count, maximum), count > maximum, err
			},
			Batch: func(ctx context.Context, tx pgx.Tx, in datatask.BatchIn) (datatask.BatchOut, error) {
				after, err := datatask.UUIDCursor(in.Cursor)
				if err != nil {
					return datatask.BatchOut{}, err
				}
				scanned, reopened, err := ReopenOldExhaustedThreadsTx(ctx, tx, after, in.Limit)
				if err != nil {
					return datatask.BatchOut{}, err
				}
				return datatask.AdvanceUUID(in, scanned, reopened)
			},
		}},
	}
}
