// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package storekit

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// ColumnPresent reports whether table still has column. It serves a writer
// whose column a migration drops only after a data task, so the column comes
// and goes at a time the code cannot know. Ask it after the transaction locks
// a row of table: the drop then waits for the commit.
func ColumnPresent(ctx context.Context, tx pgx.Tx, table, column string) (bool, error) {
	var present bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_attribute
		WHERE attrelid = $1::text::regclass AND attname = $2 AND NOT attisdropped)`,
		table, column).Scan(&present); err != nil {
		return false, fmt.Errorf("store: checking whether %s.%s exists: %w", table, column, err)
	}
	return present, nil
}
