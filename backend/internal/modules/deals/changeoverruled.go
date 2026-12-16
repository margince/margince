// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// reportedFieldsSQL is the columns a correction's note speaks of: those it
// moved, and the other half of a money figure. A verdict on the amount moves
// only amount_minor, yet its note says "45,000 EUR", so a later currency write
// overrules it too. Stage, probability and close date report only columns they
// move.
const reportedFieldsSQL = `c.fields || CASE WHEN c.fields && ARRAY['amount_minor', 'currency']
 THEN ARRAY['amount_minor', 'currency'] ELSE ARRAY[]::text[] END`

// NotesOfChangesNoLongerStanding answers which of these History notes report a
// Margince change that was undone or that a later write overruled, by anyone.
// One gone change among several is enough.
//
// It has no gate of its own: callers pass only note IDs a content-gated read
// admitted. It reads no deal, so a reader who may not edit the deal gets the
// owner's answer. An accepted change that was not overwritten still stands.
func NotesOfChangesNoLongerStanding(ctx context.Context, tx pgx.Tx, notes []ids.UUID) (map[ids.UUID]bool, error) {
	out := make(map[ids.UUID]bool)
	if len(notes) == 0 {
		return out, nil
	}
	args := []any{notes, stageCorrectionKinds}
	query := storekit.SQLf(`SELECT DISTINCT c.note_activity_id
 FROM deal_correction c
 JOIN audit_log a ON a.id = c.audit_log_id AND a.entity_type = 'deal' AND a.entity_id = c.deal_id
 WHERE c.note_activity_id = ANY($1::uuid[])
   AND (c.reversed_at IS NOT NULL OR NOT (%s AND %s))`,
		correctionStageStillNewestSQL(2), "NOT EXISTS ("+laterWriteOnSQL("c", "a", reportedFieldsSQL)+")")
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("deals: reading which notes report a change that no longer holds: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var note ids.UUID
		if err := rows.Scan(&note); err != nil {
			return nil, fmt.Errorf("deals: reading which notes report a change that no longer holds: %w", err)
		}
		out[note] = true
	}
	return out, rows.Err()
}
