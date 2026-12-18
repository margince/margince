// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ClosedAmongTx answers which of these deals are closed, with the status each
// closed on, within the caller's deal row scope. A task about a closed deal
// then says so, and nobody is sent to prepare work for a lost buyer.
func ClosedAmongTx(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID) (map[ids.UUID]string, error) {
	out := make(map[ids.UUID]string, len(dealIDs))
	if len(dealIDs) == 0 {
		return out, nil
	}
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return nil, err
	}
	args := []any{dealIDs}
	arg := func(v any) int { args = append(args, v); return len(args) }
	scope, err := auth.ScopeClauseFor(ctx, dealTable, "d", arg)
	if err != nil {
		return nil, err
	}
	if scope == "" {
		scope = predicateAlways
	}
	rows, err := tx.Query(ctx, `
		SELECT d.id, d.status FROM deal d
		 WHERE d.id = ANY($1) AND d.status <> 'open' AND d.archived_at IS NULL AND (`+scope+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("deals: reading which deals are closed: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var deal ids.UUID
		var status string
		if err := rows.Scan(&deal, &status); err != nil {
			return nil, fmt.Errorf("deals: reading which deals are closed: %w", err)
		}
		out[deal] = status
	}
	return out, rows.Err()
}
