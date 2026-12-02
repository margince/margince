// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
)

// LabeledCaptureCountSince counts the activity rows the classify pass settled
// since the given instant: labeled, or stamped as declined or unsure.
// A declined message still cost model calls but carries no label stamp.
// Counting labels alone would charge all the spend to the few labeled ones.
// A row counts once however many calls it took. The count has its own
// workspace predicate, so it observes the same tenant as the spend above it.
func (s *Store) LabeledCaptureCountSince(ctx context.Context, since time.Time) (int64, error) {
	var count int64
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx,
			`SELECT count(*) FROM activity
			 WHERE (capture_labeled_at >= $1 OR capture_label_declined_at >= $1)
			   AND `+auth.ActivityExternalEvidenceClause("activity"), since,
		).Scan(&count)
	})
	if err != nil {
		return 0, fmt.Errorf("activities: labeled capture count: %w", err)
	}
	return count, nil
}
