// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package briefs

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// NewestGeneratedAtTx is when the user's newest brief run was generated, nil
// when the user never had one. Home marks a deal as new when its newest event
// is later than this, which is the time the seller's "Prepared at" line shows.
// The data cutoff briefLastView reads (as_of) is earlier, and answers a different
// question: which records the night had read.
func NewestGeneratedAtTx(ctx context.Context, tx pgx.Tx, userID ids.UUID) (*time.Time, error) {
	newest, _, err := LastTwoGeneratedAtTx(ctx, tx, userID)
	return newest, err
}

// LastTwoGeneratedAtTx is when the user's newest brief run and the one before
// it were generated. Each is nil when there is no such run. Home marks advice
// as unchanged when its passage is older than the earlier of the two. The
// reader has then met it in a brief before today's. One statement answers
// both, so the Home read keeps its statement count.
func LastTwoGeneratedAtTx(ctx context.Context, tx pgx.Tx, userID ids.UUID) (newest, previous *time.Time, err error) {
	rows, err := tx.Query(ctx, `
		SELECT generated_at FROM brief_run
		WHERE user_id = $1
		ORDER BY generated_at DESC, id DESC
		LIMIT 2`, userID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var found []time.Time
	for rows.Next() {
		var at time.Time
		if err := rows.Scan(&at); err != nil {
			return nil, nil, err
		}
		found = append(found, at)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	if len(found) > 0 {
		newest = &found[0]
	}
	if len(found) > 1 {
		previous = &found[1]
	}
	return newest, previous, nil
}
