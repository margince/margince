// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// HomeContact is a contact as a Home row names it: the name and whether a
// phone number and an address are on file.
type HomeContact struct {
	ID       ids.UUID
	Name     string
	HasPhone bool
	HasEmail bool
}

// HomeContactsTx reads the name and the means of reaching each contact the
// reader may open, in one statement. A contact the reader may not open, or that
// is archived, is absent.
func HomeContactsTx(ctx context.Context, tx pgx.Tx, contactIDs []ids.UUID) (map[ids.UUID]HomeContact, error) {
	out := map[ids.UUID]HomeContact{}
	if len(contactIDs) == 0 {
		return out, nil
	}
	if err := auth.Require(ctx, contactEntity, principal.ActionRead); err != nil {
		return nil, err
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	idsArg := arg(contactIDs)
	scope, err := auth.ScopeClauseFor(ctx, contactEntity, "r", arg)
	if err != nil {
		return nil, err
	}
	where := fmt.Sprintf("r.id = ANY($%d) AND r.archived_at IS NULL", idsArg)
	if scope != "" {
		where += " AND (" + scope + ")"
	}
	rows, err := tx.Query(ctx, `SELECT r.id, coalesce(r.full_name, ''),
			EXISTS (SELECT 1 FROM contact_phone p WHERE p.contact_id = r.id AND p.archived_at IS NULL),
			EXISTS (SELECT 1 FROM contact_email e WHERE e.contact_id = r.id AND e.archived_at IS NULL)
		FROM contact r WHERE `+where, args...)
	if err != nil {
		return nil, fmt.Errorf("read the contacts a Home row names: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var c HomeContact
		if err := rows.Scan(&c.ID, &c.Name, &c.HasPhone, &c.HasEmail); err != nil {
			return nil, err
		}
		out[c.ID] = c
	}
	return out, rows.Err()
}
