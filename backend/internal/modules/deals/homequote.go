// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// HomeQuoteRef fixes which revision the reader saw.
type HomeQuoteRef struct {
	ID       ids.UUID
	Revision int
}

// HomeQuote preserves the offer currency and amount in minor units.
type HomeQuote struct {
	ID, Deal         ids.UUID
	Revision         int
	Version, Minor   int64
	Currency, Status string
}

// HomeQuotesTx reads the named offer because the pipeline amount can differ.
func (s *Store) HomeQuotesTx(ctx context.Context, tx pgx.Tx, refs map[ids.UUID]HomeQuoteRef) (map[ids.UUID]HomeQuote, error) {
	if len(refs) == 0 {
		return map[ids.UUID]HomeQuote{}, nil
	}
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return nil, err
	}
	if err := auth.Require(ctx, "offer", principal.ActionRead); err != nil {
		return nil, err
	}
	today, err := s.installationToday(ctx, tx)
	if err != nil {
		return nil, err
	}
	keys := make([]ids.UUID, 0, len(refs))
	for _, ref := range refs {
		keys = append(keys, ref.ID)
	}
	var args []any
	arg := func(value any) int { args = append(args, value); return len(args) }
	scope, err := auth.ScopeClauseFor(ctx, dealTable, "d", arg)
	if err != nil {
		return nil, err
	}
	if scope == "" {
		scope = sqlTrue
	}
	price, err := auth.MaskedExpressionSQL(ctx, tx, maskObject, "amount_minor", "d", "o.gross_minor", arg)
	if err != nil {
		return nil, err
	}
	currency, err := auth.MaskedExpressionSQL(ctx, tx, maskObject, "currency", "d", "o.currency", arg)
	if err != nil {
		return nil, err
	}
	query := storekit.SQLf(`SELECT o.id,o.deal_id,o.revision,o.version,o.gross_minor,o.currency,o.status
 FROM offer o JOIN deal d ON d.id=o.deal_id
 WHERE o.id=ANY($%d) AND o.archived_at IS NULL AND d.archived_at IS NULL AND d.merged_into_id IS NULL AND d.status='open'
 AND (o.valid_until IS NULL OR o.valid_until >= $%d::date)
 AND (SELECT bool_and(l.proposal_state='accepted') FROM offer_line_item l WHERE l.offer_id=o.id)
 AND o.status IN ('draft','sent','accepted') AND (%s) AND (%s) IS NOT NULL AND (%s) IS NOT NULL`, arg(keys), arg(today), scope, price, currency)
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	out := make(map[ids.UUID]HomeQuote)
	var q HomeQuote
	_, err = pgx.ForEachRow(rows, []any{&q.ID, &q.Deal, &q.Revision, &q.Version, &q.Minor, &q.Currency, &q.Status}, func() error {
		if ref, ok := refs[q.Deal]; ok && ref.ID == q.ID && ref.Revision == q.Revision {
			out[q.Deal] = q
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
