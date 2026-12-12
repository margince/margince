// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// Which open deals an event can move the standing of. The consumer that queues
// recomputes asks these, one per kind of record an event names. Each is the
// system's read: it returns ids only and applies no row scope.

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const liveDeal = "d.status = 'open' AND d.archived_at IS NULL"

func (s *Store) standingDeals(ctx context.Context, tx pgx.Tx, query string, arg ids.UUID) ([]ids.UUID, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, query, arg)
	if err != nil {
		return nil, fmt.Errorf("find the deals an event moves: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
}

// OpenDealsOfActivityTx lists the open deals an activity is filed on.
func (s *Store) OpenDealsOfActivityTx(ctx context.Context, tx pgx.Tx, activity ids.UUID) ([]ids.UUID, error) {
	return s.standingDeals(ctx, tx, `SELECT DISTINCT d.id FROM activity_link l JOIN deal d ON d.id = l.deal_id
		WHERE l.activity_id = $1 AND `+liveDeal, activity)
}

// OpenDealsOfContractTx lists the open deal a contract belongs to.
func (s *Store) OpenDealsOfContractTx(ctx context.Context, tx pgx.Tx, contract ids.UUID) ([]ids.UUID, error) {
	return s.standingDeals(ctx, tx, `SELECT d.id FROM contract c JOIN deal d ON d.id = c.deal_id
		WHERE c.id = $1 AND `+liveDeal, contract)
}

// OpenDealsOfSignalTx lists the open deals a signal is about: the deal it names,
// or every open deal of the company it names.
func (s *Store) OpenDealsOfSignalTx(ctx context.Context, tx pgx.Tx, signal ids.UUID) ([]ids.UUID, error) {
	return s.standingDeals(ctx, tx, `SELECT DISTINCT d.id FROM signal g
		JOIN deal d ON d.id = g.entity_deal_id OR d.company_id = g.entity_company_id
		WHERE g.id = $1 AND `+liveDeal, signal)
}

// OpenDealsOfCompanyTx lists every open deal of a company.
func (s *Store) OpenDealsOfCompanyTx(ctx context.Context, tx pgx.Tx, company ids.UUID) ([]ids.UUID, error) {
	return s.standingDeals(ctx, tx, `SELECT d.id FROM deal d WHERE d.company_id = $1 AND `+liveDeal, company)
}
