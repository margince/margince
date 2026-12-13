// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// CountCallsOfTask counts the live calls that name the task as their source and
// ended with one of the outcomes. It is one COUNT, with no page limit, so a task
// called a hundred times counts a hundred.
func (s *Store) CountCallsOfTask(ctx context.Context, task ids.ActivityID, outcomes []string) (int, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return 0, err
	}
	var n int
	err := s.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT count(*) FROM activity
			 WHERE kind = 'call' AND source_activity_id = $1 AND call_outcome = ANY($2) AND archived_at IS NULL`,
			task, outcomes).Scan(&n)
	})
	if err != nil {
		return 0, fmt.Errorf("activities: counting the calls of a task: %w", err)
	}
	return n, nil
}

// SourceActivityOf is the activity the given one names as its source, or nil.
// An archived activity still answers, because the undo of a call reads one it
// already took back. A held activity answers not found.
func (s *Store) SourceActivityOf(ctx context.Context, id ids.ActivityID) (*ids.UUID, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, err
	}
	var source *ids.UUID
	err := s.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT source_activity_id FROM activity WHERE id = $1 AND restricted_at IS NULL`, id).Scan(&source)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperrors.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("activities: reading the source of an activity: %w", err)
	}
	return source, nil
}
