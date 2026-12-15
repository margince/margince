// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package signals

import (
	"context"
	"encoding/json"
	"fmt"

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

// Contradiction is one open signal against a buy and the words it cites.
type Contradiction struct {
	DealID     ids.UUID
	ActivityID ids.UUID
	Passage    string
}

// ContradictionsByDealTx lists, for each deal, the activities the open
// contradicting signals the reader may read cite. The reader decides the
// time from the cited activity, not from when the signal was detected. A
// dismissed, resolved or archived signal is not read, so clearing the card
// lifts the contradiction.
func ContradictionsByDealTx(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID) (map[ids.UUID][]Contradiction, error) {
	out := map[ids.UUID][]Contradiction{}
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
	rows, err := tx.Query(ctx, `SELECT s.entity_id, s.evidence FROM signal s WHERE `+where, args...)
	if err != nil {
		return nil, fmt.Errorf("read the contradicting signals: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var deal ids.UUID
		var evidence []byte
		if err := rows.Scan(&deal, &evidence); err != nil {
			return nil, err
		}
		var cites []readinessCite
		if json.Unmarshal(evidence, &cites) != nil {
			continue
		}
		for _, cite := range cites {
			if activity, err := ids.Parse(cite.SourceID); err == nil {
				out[deal] = append(out[deal], Contradiction{DealID: deal, ActivityID: activity, Passage: cite.Snippet})
			}
		}
	}
	return out, rows.Err()
}
