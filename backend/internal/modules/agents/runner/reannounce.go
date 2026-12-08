// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package runner

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// strandedRunsSQL selects settled runs whose projection row never took their
// terminal state. The row is still live, or the sweep closed it as abandoned
// while the run ended otherwise. $1 is the earliest finish, $2 the id to page after.
const strandedRunsSQL = `
  FROM agent_run run
  JOIN ai_task_run projected ON projected.source = '` + ActivitySource + `'
   AND projected.occurrence_key = run.agent_spec || ':' || run.trigger_ref
 WHERE run.status IN ('completed', 'degraded', 'failed')
   AND run.finished_at >= $1 AND run.id > $2
   AND (projected.state IN ('queued', 'running')
     OR (projected.state = 'failed' AND projected.degrade_reason = 'abandoned'
         AND (run.status <> 'failed' OR run.degrade_reason IS DISTINCT FROM 'abandoned')))`

// CountStrandedRuns estimates what ReannounceStrandedRunsTx has left, up to maximum.
func CountStrandedRuns(ctx context.Context, q datatask.Querier, since time.Time, maximum int64) (int64, bool, error) {
	var count int64
	err := q.QueryRow(ctx, `SELECT count(*) FROM (SELECT run.id `+strandedRunsSQL+` LIMIT $3) stranded`,
		since, ids.Nil, maximum+1).Scan(&count)
	return min(count, maximum), count > maximum, err
}

// ReannounceStrandedRunsTx announces again the terminal state of up to limit
// stranded runs after the cursor, and answers their ids. A row the sweep
// already settled gets the correction as the run's next attempt, as SaveOutcome
// does. The projection orders two terminal states of one occurrence by attempt.
func (s *Store) ReannounceStrandedRunsTx(ctx context.Context, tx pgx.Tx, since time.Time, after ids.UUID, limit int) ([]ids.UUID, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT run.id, projected.state NOT IN ('queued', 'running') `+strandedRunsSQL+`
		ORDER BY run.id LIMIT $3 FOR UPDATE OF run`, since, after, limit)
	if err != nil {
		return nil, fmt.Errorf("runner: reading stranded runs: %w", err)
	}
	type stranded struct {
		ID      ids.UUID
		Settled bool
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[stranded])
	if err != nil {
		return nil, fmt.Errorf("runner: reading stranded runs: %w", err)
	}
	out := make([]ids.UUID, 0, len(found))
	for _, run := range found {
		if err := reannounceRun(ctx, tx, run.ID, run.Settled); err != nil {
			return nil, err
		}
		out = append(out, run.ID)
	}
	return out, nil
}

func reannounceRun(ctx context.Context, tx pgx.Tx, id ids.UUID, nextAttempt bool) error {
	var o occurrence
	var status string
	var result []byte
	err := tx.QueryRow(ctx, `
		UPDATE agent_run SET attempt = attempt + CASE WHEN $2 THEN 1 ELSE 0 END
		 WHERE id = $1 AND status IN ('completed', 'degraded', 'failed')
		RETURNING agent_spec, trigger_ref, passport_id, created_at, finished_at, degrade_reason, result, attempt, status`,
		id, nextAttempt).
		Scan(&o.spec, &o.triggerRef, &o.passportID, &o.startedAt, &o.finishedAt, &o.degradeReason, &result, &o.attempt, &status)
	if err != nil {
		return fmt.Errorf("runner: reading stranded run %s: %w", id, err)
	}
	o.state = runProjectionState[status]
	o.summary = summaryOf(result)
	return announceActivity(ctx, tx, o)
}
