// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// The deal clocks a filing change can move without writing a deal link.
// meeting_about_deal reads the activity's project links and audit rows. No link
// trigger refreshes a deal when those change.

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// lockMeetingDeals locks the deals the meetings among activityIDs are linked
// to, and answers them. A deal relink takes these locks before the activity
// row, so a relink calls this first too.
func lockMeetingDeals(ctx context.Context, tx pgx.Tx, activityIDs ...ids.UUID) ([]ids.UUID, error) {
	rows, err := tx.Query(ctx, `SELECT DISTINCT l.deal_id FROM activity_link l JOIN activity a ON a.id = l.activity_id
		 WHERE a.id = ANY($1) AND a.kind = 'meeting' AND a.restricted_at IS NULL AND l.deal_id IS NOT NULL ORDER BY l.deal_id`, activityIDs)
	if err != nil {
		return nil, fmt.Errorf("activities: reading the deals of a meeting: %w", err)
	}
	deals, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return nil, fmt.Errorf("activities: reading the deals of a meeting: %w", err)
	}
	return deals, storekit.LockLastActivityTargets(ctx, tx, storekit.LastActivityTargets{Deals: deals})
}

// refreshMeetingDealClocks recomputes the clock of each deal a meeting is
// linked to. Call it after the filing change and its audit row are written.
func refreshMeetingDealClocks(ctx context.Context, tx pgx.Tx, id ids.ActivityID) error {
	deals, err := lockMeetingDeals(ctx, tx, id.UUID)
	if err != nil || len(deals) == 0 {
		return err
	}
	if _, err := tx.Exec(ctx, `SELECT move_last_activity('deal'::regclass, named)
		  FROM unnest($1::uuid[]) named ORDER BY named`, deals); err != nil {
		return fmt.Errorf("activities: refreshing the deal clocks of a meeting: %w", err)
	}
	return nil
}
