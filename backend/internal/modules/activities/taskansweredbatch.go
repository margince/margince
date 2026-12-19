// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

var openContactTaskSQL = `FROM activity task WHERE task.kind='task' AND NOT task.is_done AND task.archived_at IS NULL AND task.assignee_id IS NOT NULL
 AND (EXISTS (SELECT 1 FROM activity_link target WHERE target.activity_id=task.id AND target.contact_id IS NOT NULL)
 OR (` + overnightReviewSQL("task") + ` AND task.source_activity_id IS NOT NULL AND task.version=1))`

// CompleteAnsweredTasksTx applies the answered-task rule to mail stored before
// the rule ran. Each open contact task closes on the newest mail that answers
// it, with the evidence and Undo a live completion writes.
func (s *Store) CompleteAnsweredTasksTx(ctx context.Context, tx pgx.Tx, after ids.UUID, limit int) ([]ids.UUID, int, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return nil, 0, err
	}
	args := schedulingArgs{}
	rows, err := tx.Query(ctx, `SELECT task.id,task.assignee_id::text `+openContactTaskSQL+` AND task.id>`+args.add(after)+` ORDER BY task.id LIMIT `+args.add(limit), args...)
	if err != nil {
		return nil, 0, err
	}
	type openTask struct {
		id       ids.UUID
		assignee string
	}
	page, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (openTask, error) {
		var one openTask
		err := row.Scan(&one.id, &one.assignee)
		return one, err
	})
	if err != nil {
		return nil, 0, err
	}
	scanned := make([]ids.UUID, 0, len(page))
	completed := 0
	for _, task := range page {
		scanned = append(scanned, task.id)
		email, found, err := newestAnswerTx(ctx, tx, task.id, task.assignee, nil)
		if err != nil {
			return nil, 0, err
		}
		if !found {
			continue
		}
		n, err := s.completeAnswerTx(ctx, tx, email, task.id, UpdateActivityInput{})
		if err != nil {
			return nil, 0, err
		}
		completed += n
	}
	return scanned, completed, nil
}

// A newer mail about a different obligation cannot displace the last answer to this one.
func newestAnswerTx(ctx context.Context, tx pgx.Tx, task ids.UUID, assignee string, recheck *ids.UUID) (ids.ActivityID, bool, error) {
	args := schedulingArgs{}
	human := args.add(assignee)
	rows, err := tx.Query(ctx, `SELECT sent.id FROM activity task JOIN activity sent ON `+answeringMailSQL("sent")+`
 WHERE task.id=`+args.add(task)+` AND `+mailAnswersTaskSQL("task", "sent", human)+`
 AND `+answeringSenderSQL("sent")+`=`+human+`
 ORDER BY sent.occurred_at DESC,sent.id DESC`, args...)
	if err != nil {
		return ids.ActivityID{}, false, err
	}
	emails, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return ids.ActivityID{}, false, err
	}
	for _, email := range emails {
		id := ids.From[ids.ActivityKind](email)
		winner, err := mailAnswerTx(ctx, tx, id, assignee, recheck)
		if err != nil || winner == task {
			return id, winner == task, err
		}
	}
	return ids.ActivityID{}, false, nil
}

// CountAnsweredTaskCandidates caps the estimate at the open contact tasks the
// batch would inspect.
func CountAnsweredTaskCandidates(ctx context.Context, q datatask.Querier, maximum int64) (int64, bool, error) {
	var count int64
	args := schedulingArgs{}
	err := q.QueryRow(ctx, `SELECT count(*) FROM (SELECT task.id `+openContactTaskSQL+` LIMIT `+args.add(maximum+1)+`) candidates`, args...).Scan(&count)
	return min(count, maximum), count > maximum, err
}
