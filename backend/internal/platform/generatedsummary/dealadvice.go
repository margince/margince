// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package generatedsummary

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Keep the shared rate limit while older workers can still write deal_advice.
// The language upgrade and contact erasure also require this table.
const dealAdviceTurn = "deal_advice"

func LastModelCallTx(ctx context.Context, tx pgx.Tx, deal ids.UUID) (time.Time, bool, error) {
	var last *time.Time
	if err := tx.QueryRow(ctx, `
		SELECT max(called) FROM (
			SELECT written_at AS called FROM deal_advice WHERE deal_id = $1
			UNION ALL
			SELECT generated_at FROM generated_summary WHERE deal_id = $1 AND generated_by = 'model') calls`,
		deal).Scan(&last); err != nil {
		return time.Time{}, false, fmt.Errorf("read when a model last wrote for a deal: %w", err)
	}
	if last == nil {
		return time.Time{}, false, nil
	}
	return *last, true, nil
}

// forgetDealAdviceTx deletes the sentences of these deals. It also deletes every sentence
// that cites an activity filed on one of the contacts or one already gone,
// since it may quote them.
func forgetDealAdviceTx(ctx context.Context, tx pgx.Tx, deals, contacts []ids.UUID) error {
	if _, err := tx.Exec(ctx, shareTurn, dealAdviceTurn); err != nil {
		return fmt.Errorf("take the turn to purge Home sentences: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM deal_advice
		 WHERE deal_id = ANY($1)
		    OR seen && ARRAY(SELECT activity_id FROM activity_link WHERE contact_id = ANY($2))
		    OR EXISTS (SELECT 1 FROM unnest(seen) cited
		                WHERE NOT EXISTS (SELECT 1 FROM activity WHERE activity.id = cited))`,
		deals, contacts); err != nil {
		return fmt.Errorf("delete the Home sentences that may quote a contact: %w", err)
	}
	return nil
}
