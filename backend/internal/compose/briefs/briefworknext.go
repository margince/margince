// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package briefs

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// WorkNextCandidate is a deal in the user's newest brief that nobody has
// answered yet, with the factors that ranked it.
type WorkNextCandidate struct {
	DealID   ids.UUID
	Features BriefFeatureVector
}

// WorkNextCandidatesTx lists the deals of the user's newest brief run that the
// user has not acted on, dismissed or snoozed, in the brief's own order. Home
// keeps the ones that need nobody's answer when no buyer signal is left.
func WorkNextCandidatesTx(ctx context.Context, tx pgx.Tx, userID ids.UUID) ([]WorkNextCandidate, error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return nil, err
	}
	args := []any{userID}
	arg := func(v any) int { args = append(args, v); return len(args) }
	scope, err := auth.ScopeClauseFor(ctx, "deal", "d", arg)
	if err != nil {
		return nil, err
	}
	query := `
		SELECT bi.deal_id, bi.feature_vector
		FROM brief_item bi
		JOIN deal d ON d.id = bi.deal_id
		WHERE bi.brief_run_id = (SELECT id FROM brief_run WHERE user_id = $1
		                          ORDER BY generated_at DESC, id DESC LIMIT 1)
		  AND bi.state = 'new'`
	if scope != "" {
		query += " AND " + scope
	}
	rows, err := tx.Query(ctx, query+" ORDER BY bi.rank", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WorkNextCandidate
	for rows.Next() {
		var c WorkNextCandidate
		var raw []byte
		if err := rows.Scan(&c.DealID, &raw); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &c.Features); err != nil {
			return nil, fmt.Errorf("brief: a candidate carries an unreadable feature vector: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
