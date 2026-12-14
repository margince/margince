// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/storedobjects"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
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

// queueFinishedHistoryFileTx declares a finished run's data file and its index
// for removal, on the transaction that ends the run. While the run was live the
// owner protected both keys, so the reaper retired their ledger rows and nothing
// else would delete them. The reaper still keeps them while another run reads the file.
func queueFinishedHistoryFileTx(ctx context.Context, tx pgx.Tx, backfillID ids.UUID) error {
	var file *string
	if err := tx.QueryRow(ctx, `SELECT source->>'file' FROM capture_backfill WHERE id = $1`, backfillID).Scan(&file); err != nil {
		return err
	}
	if file == nil || !strings.HasSuffix(*file, ".pst") {
		return nil
	}
	for _, key := range []string{*file, strings.TrimSuffix(*file, ".pst") + ".json"} {
		if err := storedobjects.RecordDeletionTx(ctx, tx, storedobjects.KindHistoryFile, key); err != nil {
			return err
		}
	}
	return nil
}
