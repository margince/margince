// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package briefs

import (
	"context"
	"errors"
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
	var at time.Time
	err := tx.QueryRow(ctx, `
		SELECT generated_at FROM brief_run
		WHERE user_id = $1
		ORDER BY generated_at DESC, id DESC
		LIMIT 1`, userID).Scan(&at)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // no brief yet is an answer, not an error
	}
	if err != nil {
		return nil, err
	}
	return &at, nil
}
