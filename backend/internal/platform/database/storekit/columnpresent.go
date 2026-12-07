// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package storekit

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// ColumnPresent reports whether table still has column. A migration that waits
// for a data task drops such a column at a time the code cannot know. Ask it
// after the transaction locks a row of table: the drop then waits for the commit.
func ColumnPresent(ctx context.Context, tx pgx.Tx, table, column string) (bool, error) {
	var present bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_attribute
		WHERE attrelid = $1::text::regclass AND attname = $2 AND NOT attisdropped)`,
		table, column).Scan(&present); err != nil {
		return false, fmt.Errorf("store: checking whether %s.%s exists: %w", table, column, err)
	}
	return present, nil
}

// KeyedUUIDListSQL selects a row's uuid list from keyed in position order. While
// the array it replaces is still there, the array answers: its writers keep it
// equal to the keyed rows, and the data task that copies older lists may not
// have reached this row. The statement must name table without an alias. Every
// argument is a compile-time identifier.
func KeyedUUIDListSQL(table, array, keyed, key, item string) string {
	return `(SELECT CASE WHEN legacy.r ? '` + array + `'
		THEN ARRAY(SELECT listed.id::uuid FROM jsonb_array_elements_text(legacy.r -> '` + array + `')
			WITH ORDINALITY AS listed(id, n) ORDER BY listed.n)
		ELSE ARRAY(SELECT k.` + item + ` FROM ` + keyed + ` k WHERE k.` + key + ` = ` + table + `.id ORDER BY k.position) END
	FROM (SELECT to_jsonb(` + table + `) AS r) legacy)`
}
