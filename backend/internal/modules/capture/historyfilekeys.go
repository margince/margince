// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
)

// UnreferencedHistoryFileKeys answers which stored history-file keys no live run
// reads. A run that ended on an error and kept its page still counts, because a
// start again continues it. The index object sits beside the file, so it is
// judged by the file it describes.
func (s *Sink) UnreferencedHistoryFileKeys(ctx context.Context, keys []string) ([]string, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return nil, err
	}
	if len(keys) == 0 {
		return nil, nil
	}
	var out []string
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT k FROM unnest(@keys::text[]) AS k
 WHERE NOT EXISTS (SELECT 1 FROM capture_backfill b
  WHERE b.source->>'file' = regexp_replace(k, '\.json$', '.pst')
    AND (b.status IN ('queued', 'running') OR (b.status = 'error' AND b.cursor IS NOT NULL)))`,
			pgx.NamedArgs{sqlArgKeys: keys})
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	return out, err
}
