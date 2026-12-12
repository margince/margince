// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package signals

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ContradictingKinds are the signal kinds that say a deal has stopped moving to a
// buy. These are a stall, a lost champion, a project gone quiet, an ended
// contract and a named risk. A later one is newer buyer evidence.
// A reader of readiness lets it outweigh the readiness found before it.
var ContradictingKinds = []string{"stalled_deal", "champion_left", "project_gone_quiet", "contract_ended", "risk"}

// ContradictionsByDealTx gives, for each deal, when the newest open
// contradicting signal the reader may read was detected. A dismissed, resolved
// or archived signal is not read, so clearing the card lifts the contradiction.
func ContradictionsByDealTx(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID) (map[ids.UUID]time.Time, error) {
	out := map[ids.UUID]time.Time{}
	if len(dealIDs) == 0 {
		return out, nil
	}
	if err := auth.Require(ctx, "signal", principal.ActionRead); err != nil {
		return nil, err
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	where := fmt.Sprintf(`s.entity_type = 'deal' AND s.entity_id = ANY($%d) AND s.kind = ANY($%d)
		AND s.status = 'open' AND s.archived_at IS NULL`, arg(dealIDs), arg(ContradictingKinds))
	scope, err := auth.SignalScopeClause(ctx, "s", arg)
	if err != nil {
		return nil, err
	}
	if scope != "" {
		where += " AND " + scope
	}
	rows, err := tx.Query(ctx, `SELECT s.entity_id, max(s.detected_at) FROM signal s WHERE `+where+` GROUP BY s.entity_id`, args...)
	if err != nil {
		return nil, fmt.Errorf("read the contradicting signals: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var deal ids.UUID
		var at time.Time
		if err := rows.Scan(&deal, &at); err != nil {
			return nil, err
		}
		out[deal] = at
	}
	return out, rows.Err()
}
