// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// FirstMailHidden reports whether the mail a claimed question was raised about
// has been hidden since the claim. A claim excludes mail hidden before it, so
// this closes the window between claiming and the model call.
func (s *ThreadVerdictStore) FirstMailHidden(ctx context.Context, t PendingThread) (bool, error) {
	var hidden bool
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM activity
		  WHERE id = $1 AND hidden_at IS NOT NULL)`, t.ActivityID).Scan(&hidden)
	})
	if err != nil {
		return false, fmt.Errorf("capture: checking a thread's first mail is still shown: %w", err)
	}
	return hidden, nil
}
