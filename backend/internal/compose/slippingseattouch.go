// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/agents"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// markSeatTouch sets SeatTouch on each candidate in one read, so a quiet claim
// is dated from the same instant the quiet rule measured. The deal row the
// list returns carries only the deal's own clock. The ids come from that
// row-scoped list, so the read never opens the deal table.
func markSeatTouch(ctx context.Context, pool *pgxpool.Pool, candidates []agents.SlippingDeal, asOf time.Time) error {
	dealIDs := make([]ids.UUID, 0, len(candidates))
	for _, d := range candidates {
		dealIDs = append(dealIDs, d.DealID)
	}
	touched := map[ids.UUID]time.Time{}
	err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT d.id, `+deals.SeatTouchSQL("d", "$2::timestamptz")+`
			FROM unnest($1::uuid[]) AS d(id)`, dealIDs, asOf)
		if err != nil {
			return fmt.Errorf("compose: reading the at-risk deals' stakeholder touches: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var id ids.UUID
			var at *time.Time
			if err := rows.Scan(&id, &at); err != nil {
				return fmt.Errorf("compose: reading one deal's stakeholder touch: %w", err)
			}
			if at != nil {
				touched[id] = *at
			}
		}
		return rows.Err()
	})
	if err != nil {
		return err
	}
	for i := range candidates {
		if at, ok := touched[candidates[i].DealID]; ok {
			candidates[i].SeatTouch = &at
		}
	}
	return nil
}
