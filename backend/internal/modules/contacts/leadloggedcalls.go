// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// CountLoggedCallsTx reads a page of open leads against the calls a rep logged
// on them by hand. Each call counts as the subscribers would count a new one.
// It returns the leads it inspected and how many it changed.
func CountLoggedCallsTx(ctx context.Context, tx pgx.Tx, after ids.UUID, limit int, now time.Time) ([]ids.UUID, int, error) {
	if err := requireLeadRepair(ctx); err != nil {
		return nil, 0, err
	}
	rows, err := tx.Query(ctx, `SELECT id, status_set_by IS NOT DISTINCT FROM $4 FROM lead
		WHERE id > $1 AND archived_at IS NULL AND status = ANY($2) ORDER BY id LIMIT $3`, after, openLeadStatusNames(), limit,
		string(commonapi.LeadStatusSetByLeadStatusSetByHuman))
	if err != nil {
		return nil, 0, err
	}
	type openLead struct {
		ID            ids.UUID
		PlacedByHuman bool
	}
	page, err := pgx.CollectRows(rows, pgx.RowToStructByPos[openLead])
	if err != nil {
		return nil, 0, err
	}
	scanned := make([]ids.UUID, 0, len(page))
	changed := 0
	for _, lead := range page {
		scanned = append(scanned, lead.ID)
		moved, err := countLeadsLoggedCalls(ctx, tx, ids.From[ids.LeadKind](lead.ID), lead.PlacedByHuman, now)
		if err != nil {
			return nil, 0, err
		}
		if moved {
			changed++
		}
	}
	return scanned, changed, nil
}

func countLeadsLoggedCalls(ctx context.Context, tx pgx.Tx, lead ids.LeadID, placedByHuman bool, now time.Time) (bool, error) {
	touches, err := leadTouchesFor(ctx, tx, lead, now)
	if err != nil {
		return false, err
	}
	changed := false
	for _, t := range touches {
		if !humanLoggedCall(t) {
			continue
		}
		if isFirstResponseActivity(t) {
			set, err := recordFirstResponseTx(ctx, tx, lead, t.respondedAt)
			if err != nil {
				return false, err
			}
			changed = changed || set
		}
		// A step a seller chose after the call outranks what the call earns.
		if placedByHuman {
			continue
		}
		moved, err := advanceLeadStatusTx(ctx, tx, lead, LeadStatusContacted, t.occurredAt)
		if err != nil {
			return false, err
		}
		changed = changed || moved
	}
	return changed, nil
}
