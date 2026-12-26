// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// CountLoggedCallsTx reads a page of open leads against the calls a rep logged
// on them by hand. Each call counts as the subscribers would count a new one.
// It returns the leads it inspected and how many it changed.
func CountLoggedCallsTx(ctx context.Context, tx pgx.Tx, after ids.UUID, limit int, now time.Time) ([]ids.UUID, int, error) {
	if err := requireLeadRepair(ctx); err != nil {
		return nil, 0, err
	}
	rows, err := tx.Query(ctx, `SELECT id FROM lead
		WHERE id > $1 AND archived_at IS NULL AND status = ANY($2) ORDER BY id LIMIT $3`, after, openLeadStatusNames(), limit)
	if err != nil {
		return nil, 0, err
	}
	scanned, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return nil, 0, err
	}
	changed := 0
	for _, lead := range scanned {
		moved, err := countLeadsLoggedCalls(ctx, tx, ids.From[ids.LeadKind](lead), now)
		if err != nil {
			return nil, 0, err
		}
		if moved {
			changed++
		}
	}
	return scanned, changed, nil
}

// countLeadsLoggedCalls reads who placed the lead under its lock. A colleague
// may have moved or closed the lead since its page was read.
func countLeadsLoggedCalls(ctx context.Context, tx pgx.Tx, lead ids.LeadID, now time.Time) (bool, error) {
	if _, err := storekit.LockRow(ctx, tx, "lead", lead.UUID, storekit.LiveOnly); errors.Is(err, apperrors.ErrNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	var placedByHuman bool
	if err := tx.QueryRow(ctx, `SELECT status_set_by IS NOT DISTINCT FROM $2 FROM lead WHERE id = $1`,
		lead, string(commonapi.LeadStatusSetByLeadStatusSetByHuman)).Scan(&placedByHuman); err != nil {
		return false, err
	}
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
