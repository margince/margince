// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package assurance

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// RetireTaskFunc takes an answered decision's task off the list, inside the answer.
type RetireTaskFunc func(ctx context.Context, tx pgx.Tx, deal, task ids.UUID) error

// WithRetireTask binds the task's owner without importing a sibling module.
func (s *Store) WithRetireTask(retire RetireTaskFunc) *Store {
	wired := *s
	wired.retireTask = retire
	return &wired
}

// retireDecisionTasks retires what asked for an answer a decision just got. A
// review date files a fresh task when it passes.
func (s *Store) retireDecisionTasks(ctx context.Context, tx pgx.Tx, exception ids.UUID) error {
	if s.retireTask == nil {
		return nil
	}
	rows, err := tx.Query(ctx, `
		SELECT DISTINCT i.subject_id, i.task_activity_id
		  FROM assurance_task_item i JOIN assurance_exception e ON e.id = i.exception_id
		 WHERE e.id = $1 AND e.type = $2`, exception, TypeDealUndecided)
	if err != nil {
		return fmt.Errorf("assurance: reading the decision's tasks: %w", err)
	}
	type filed struct{ Deal, Task ids.UUID }
	tasks, err := pgx.CollectRows(rows, pgx.RowToStructByPos[filed])
	if err != nil {
		return fmt.Errorf("assurance: reading the decision's tasks: %w", err)
	}
	for _, f := range tasks {
		if err := s.retireTask(ctx, tx, f.Deal, f.Task); err != nil {
			return err
		}
	}
	return nil
}

// withoutAnswered drops the decisions somebody answered and whose answer still
// holds, so readiness and counts do not ask again.
func (s *Store) withoutAnswered(ctx context.Context, tx pgx.Tx, pass walked) (walked, error) {
	if err := auth.Require(ctx, "forecast", principal.ActionRead); err != nil {
		return walked{}, err
	}
	kept := make([]raised, 0, len(pass.raised))
	for _, r := range pass.raised {
		if r.finding.Type == TypeDealUndecided {
			var answered bool
			if err := tx.QueryRow(ctx, `
				SELECT EXISTS (SELECT 1 FROM assurance_exception
				 WHERE logical_key = $1 AND status = 'resolved' AND NOT `+reopensDecisionSQL("$2")+`)`,
				LogicalKey(r.finding), r.finding.ProgressAt).Scan(&answered); err != nil {
				return walked{}, fmt.Errorf("assurance: reading whether a decision was answered: %w", err)
			}
			if answered {
				continue
			}
		}
		kept = append(kept, r)
	}
	pass.raised = kept
	return pass, nil
}
