// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/dealseat"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// SeatBounds is the statement that finds a deal's current seats. From names the
// tables. Where holds every live seat the caller is not barred from. Visible is
// the narrower bound of what the caller may see of them. The list of seats and
// the test "this deal rests on one contact" both read it, so they cannot
// describe different people.
type SeatBounds struct {
	From, Where, Visible string
}

// StakeholderSeatBounds builds SeatBounds for the deals dealBinding names, over
// the relationship alias r and the contact alias p.
//
// It takes the gates itself, so a caller cannot count a seat it is refused
// elsewhere. An agent is never told of a contact under a restriction of
// processing: that contact is in neither bound.
func StakeholderSeatBounds(ctx context.Context, dealBinding string, arg func(any) int) (SeatBounds, error) {
	if err := auth.Require(ctx, "contact", principal.ActionRead); err != nil {
		return SeatBounds{}, err
	}
	bound, err := edgeBound(ctx, "r", arg)
	if err != nil {
		return SeatBounds{}, err
	}
	scope, err := auth.RowScopeClauseFor(ctx, "contact", "p", arg)
	if err != nil {
		return SeatBounds{}, err
	}
	exclusion, err := auth.ExclusionClauseFor(ctx, "contact", "p")
	if err != nil {
		return SeatBounds{}, err
	}
	return SeatBounds{
		From:    "relationship r JOIN contact p ON p.id = r.contact_id AND p.archived_at IS NULL",
		Where:   storekit.BoundedBy(dealBinding, dealseat.CurrentSQL("r"), exclusion),
		Visible: storekit.BoundedBy(bound, scope),
	}, nil
}

// StakeholderSeats reads the current seats and their roles, without deriving an
// engagement score. A seat whose End day has arrived is off the committee.
func StakeholderSeats(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID) (map[ids.UUID][]DealStakeholder, error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return nil, err
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	seats, err := StakeholderSeatBounds(ctx, fmt.Sprintf("r.deal_id = ANY($%d)", arg(dealIDs)), arg)
	if err != nil {
		return nil, err
	}
	dealScope, err := auth.ScopeClauseFor(ctx, dealTable, "d", arg)
	if err != nil {
		return nil, err
	}
	query := `SELECT r.deal_id, r.contact_id, coalesce(r.role, '')
		FROM ` + seats.From + ` JOIN deal d ON d.id = r.deal_id AND d.archived_at IS NULL
		WHERE ` + seats.Where + ` AND (` + seats.Visible + `)`
	if dealScope != "" {
		query += " AND (" + dealScope + ")"
	}
	query += " ORDER BY r.deal_id, r.contact_id"
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[ids.UUID][]DealStakeholder{}
	for rows.Next() {
		var dealID ids.UUID
		var seat DealStakeholder
		if err := rows.Scan(&dealID, &seat.ContactID, &seat.Role); err != nil {
			return nil, err
		}
		out[dealID] = append(out[dealID], seat)
	}
	return out, rows.Err()
}
