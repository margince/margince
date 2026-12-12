// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package generatedsummary

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// StandingScope names what a stored deal standing can rest on. A standing is
// cleared when it belongs to one of Deals, cites one of Activities, or names
// one of Contacts.
type StandingScope struct {
	Deals, Activities, Contacts []ids.UUID
}

// ForgetStandings clears the stored standing of every deal the scope reaches,
// and returns the ids of the deals that held one. It is the one statement that
// empties the standing columns of deal: the deals store calls it for a closed
// or ownerless deal, and an erasure calls it for the records it destroys.
//
// A standing quotes ids, and the next recompute writes it again from what the
// owner may still read, so clearing is always safe.
func ForgetStandings(ctx context.Context, tx pgx.Tx, scope StandingScope) ([]ids.UUID, error) {
	rows, err := tx.Query(ctx, `UPDATE deal SET standing = NULL, standing_state = NULL, standing_due_at = NULL,
			standing_due_has_time = NULL, standing_event_at = NULL, standing_version = NULL,
			standing_computed_at = NULL, standing_boundary_at = NULL
		WHERE standing IS NOT NULL
		  AND (id = ANY($1) OR jsonb_exists_any(standing->'evidence', $2::text[]) OR jsonb_exists_any(standing->'contact_ids', $3::text[]))
		RETURNING id`, scope.Deals, texts(scope.Activities), texts(scope.Contacts))
	if err != nil {
		return nil, fmt.Errorf("clear the stored deal standings: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
}

func texts(list []ids.UUID) []string {
	out := make([]string, len(list))
	for i, id := range list {
		out[i] = id.String()
	}
	return out
}
