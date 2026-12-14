// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package briefs

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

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

// WorkNextList is the newest run's unanswered deals and when that run was made.
type WorkNextList struct {
	GeneratedAt time.Time
	Candidates  []WorkNextCandidate
}

// WorkNextCandidatesTx lists the deals of the user's newest brief run that the
// user has not acted on, dismissed or snoozed, in the brief's own order. Home
// keeps the ones that need nobody's answer when no buyer signal is left.
func WorkNextCandidatesTx(ctx context.Context, tx pgx.Tx, userID ids.UUID) (WorkNextList, error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return WorkNextList{}, err
	}
	args := []any{userID}
	arg := func(v any) int { args = append(args, v); return len(args) }
	scope, err := auth.ScopeClauseFor(ctx, "deal", "d", arg)
	if err != nil {
		return WorkNextList{}, err
	}
	query := `
		SELECT bi.deal_id, bi.feature_vector, br.generated_at
		FROM brief_item bi
		JOIN brief_run br ON br.id = bi.brief_run_id
		JOIN deal d ON d.id = bi.deal_id
		WHERE bi.brief_run_id = (SELECT id FROM brief_run WHERE user_id = $1
		                          ORDER BY generated_at DESC, id DESC LIMIT 1)
		  AND bi.state = 'new'`
	if scope != "" {
		query += " AND " + scope
	}
	rows, err := tx.Query(ctx, query+" ORDER BY bi.rank", args...)
	if err != nil {
		return WorkNextList{}, err
	}
	defer rows.Close()
	var out WorkNextList
	for rows.Next() {
		var c WorkNextCandidate
		var raw []byte
		if err := rows.Scan(&c.DealID, &raw, &out.GeneratedAt); err != nil {
			return WorkNextList{}, err
		}
		if err := json.Unmarshal(raw, &c.Features); err != nil {
			return WorkNextList{}, fmt.Errorf("brief: a candidate carries an unreadable feature vector: %w", err)
		}
		out.Candidates = append(out.Candidates, c)
	}
	return out, rows.Err()
}
