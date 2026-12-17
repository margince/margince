// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

var invalidReplySQL = "((" + relstrength.InboundMessageSQL("a") + " AND NOT " + relstrength.InboundReplySQL("a") + ") OR (a.restricted_at IS NULL AND " + relstrength.GuestInvitationSQL("a") + "))"

// An older point in the series must never trigger another correction.
var staleReplyFactorSQL = `SELECT COALESCE((
 SELECT EXISTS(SELECT 1 FROM activity_link l JOIN activity a ON a.id=l.activity_id
 WHERE l.lead_id=h.lead_id AND ` + invalidReplySQL + `
 AND EXISTS (SELECT 1 FROM jsonb_array_elements(h.factors) score_factor
 WHERE score_factor->'source_activity_ids' @> jsonb_build_array(a.id)
 AND CASE WHEN a.kind='meeting' THEN score_factor->>'factor' IN ('meeting_held','meeting_booked')
 ELSE score_factor->>'factor'='reply' END))
 FROM lead_score_history h WHERE h.lead_id=@lead ORDER BY computed_at DESC,id DESC LIMIT 1
),true)`

// RepairLeadRepliesTx pages over open leads. Only a lead with a misclassified
// message needs its status and score checked under the normal write lock.
func RepairLeadRepliesTx(ctx context.Context, tx pgx.Tx, after ids.UUID, limit int, now time.Time) ([]ids.UUID, int, error) {
	if err := requireLeadRepair(ctx); err != nil {
		return nil, 0, err
	}
	rows, err := tx.Query(ctx, `SELECT id,version,EXISTS(
 SELECT 1 FROM activity_link l JOIN activity a ON a.id=l.activity_id
 WHERE l.lead_id=lead.id AND `+invalidReplySQL+`)
 FROM lead WHERE id>@after AND archived_at IS NULL AND status=ANY(@open)
 ORDER BY id LIMIT @page_size`, pgx.NamedArgs{afterCursorArg: after, "open": openLeadStatusNames(), "page_size": limit})
	if err != nil {
		return nil, 0, err
	}
	type candidate struct {
		ID      ids.UUID
		Version int64
		Notice  bool
	}
	page, err := pgx.CollectRows(rows, pgx.RowToStructByPos[candidate])
	if err != nil {
		return nil, 0, err
	}
	var scanned []ids.UUID
	changed := 0
	for _, row := range page {
		scanned = append(scanned, row.ID)
		if !row.Notice {
			continue
		}
		if err := repairLeadTouchesTx(ctx, tx, ids.From[ids.LeadKind](row.ID), now, true); err != nil {
			return nil, 0, err
		}
		var moved bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM lead WHERE id=@id AND version<>@seen_version)`, pgx.NamedArgs{"id": row.ID, "seen_version": row.Version}).Scan(&moved); err != nil {
			return nil, 0, err
		}
		if moved {
			changed++
		}
	}
	return scanned, changed, nil
}

func repairReplyScoreTx(ctx context.Context, tx pgx.Tx, leadID ids.LeadID, now time.Time, noticesOnly bool) error {
	var stale bool
	if err := tx.QueryRow(ctx, staleReplyFactorSQL, pgx.NamedArgs{leadEntity: leadID}).Scan(&stale); err != nil {
		return err
	}
	// Replaying the notice scan must not decay unrelated buyer replies.
	if noticesOnly && !stale {
		return nil
	}
	return writeLeadScoreTx(ctx, tx, leadID, now, stale)
}
