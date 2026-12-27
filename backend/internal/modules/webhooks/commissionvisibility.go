// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webhooks

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/fieldmask"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// commissionVisibleTo asks commission.read, then that the entry's deal is visible
// to the subscriber and worked by them, as commissions.VisibleClause does. An
// absent entry reads as not visible.
func (s *Store) commissionVisibleTo(ctx context.Context, entryID ids.UUID) (bool, error) {
	readable, err := objectReadable(ctx, "commission")
	if err != nil || !readable {
		return false, err
	}
	var dealID ids.UUID
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx,
			`SELECT deal_id FROM commission_entry WHERE id = $1`, entryID).Scan(&dealID)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return s.rowScopedVisible(ctx, "deal", func(c context.Context, tx pgx.Tx) error {
		if err := auth.EnsureVisible(c, tx, "deal", dealID); err != nil {
			return err
		}
		if err := commissionUnmasked(c, tx, entryID, dealID); err != nil {
			return err
		}
		return dealWorkedBy(c, tx, dealID)
	})
}

// commissionUnmasked refuses a subscriber whose masks take the entry out of the
// ledger read. That is a mask on the entry, or one on the deal amount it restates.
func commissionUnmasked(ctx context.Context, tx pgx.Tx, entryID, dealID ids.UUID) error {
	var entryArgs []any
	clauses, err := auth.MaskExclusionClauses(ctx, tx, "commission", "", func(v any) int {
		entryArgs = append(entryArgs, v)
		return len(entryArgs)
	})
	if err != nil {
		return err
	}
	if len(clauses) > 0 {
		entryArgs = append(entryArgs, entryID)
		if err := requireRow(ctx, tx, fmt.Sprintf(`SELECT EXISTS (SELECT 1 FROM commission_entry WHERE id = $%d AND %s)`,
			len(entryArgs), strings.Join(clauses, " AND ")), entryArgs); err != nil {
			return err
		}
	}
	args := []any{dealID}
	clause, masked, err := auth.MaskExcludedClause(ctx, tx, "deal", fieldmask.DealAmountMinor, "d", func(v any) int {
		args = append(args, v)
		return len(args)
	})
	if err != nil || !masked {
		return err
	}
	return requireRow(ctx, tx, `SELECT EXISTS (SELECT 1 FROM deal d WHERE d.id = $1 AND `+clause+`)`, args)
}
