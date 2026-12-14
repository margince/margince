// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"encoding/json"
	"fmt"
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
	if file == nil {
		return nil
	}
	for _, key := range historyFileKeys(*file) {
		if err := storedobjects.RecordDeletionTx(ctx, tx, storedobjects.KindHistoryFile, key); err != nil {
			return err
		}
	}
	return nil
}

// adoptHistoryFileTx runs in a run's start transaction. Recording the keys
// locks their ledger rows against the reaper's claim, and refuses a file the
// reaper already condemned, so a started run never loses its source.
func adoptHistoryFileTx(ctx context.Context, tx pgx.Tx, source json.RawMessage) error {
	keys, err := historySourceKeys(source)
	if err != nil {
		return err
	}
	for _, key := range keys {
		if err := storedobjects.RecordTx(ctx, tx, storedobjects.KindHistoryFile, key); err != nil {
			return err
		}
	}
	return nil
}

// historySourceKeys names the stored keys a run's source reads.
func historySourceKeys(source json.RawMessage) ([]string, error) {
	var src struct {
		File string `json:"file"`
	}
	if err := json.Unmarshal(source, &src); err != nil {
		return nil, fmt.Errorf("capture: unreadable file source: %w", err)
	}
	return historyFileKeys(src.File), nil
}

// historyFileKeys is a stored file's key and its index, which sits beside it.
func historyFileKeys(file string) []string {
	if !strings.HasSuffix(file, ".pst") {
		return nil
	}
	return []string{file, strings.TrimSuffix(file, ".pst") + ".json"}
}
