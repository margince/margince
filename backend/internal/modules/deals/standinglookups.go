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
	"github.com/margince/margince/backend/internal/shared/kernel/openfiling"
)

var liveDeal = openfiling.OpenDealSQL("d")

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
	return s.standingDeals(ctx, tx, `SELECT DISTINCT f.id FROM (`+openfiling.DealsOfActivitySQL("$1")+`) f`, activity)
}

// OpenDealsSharingActivityTx lists the other open deals that share an activity
// with any of the given deals. When one deal opens, closes or merges, the
// buyer words on those activities count differently for them.
func (s *Store) OpenDealsSharingActivityTx(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID) ([]ids.UUID, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT DISTINCT o.id FROM activity_link mine
		JOIN activity_link other ON other.activity_id = mine.activity_id AND other.deal_id <> mine.deal_id
		JOIN deal o ON o.id = other.deal_id
		WHERE mine.deal_id = ANY($1) AND `+openfiling.OpenDealSQL("o"), dealIDs)
	if err != nil {
		return nil, fmt.Errorf("find the deals sharing an activity: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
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

// OpenDealsOfOwnerTx lists every open deal a member owns.
func (s *Store) OpenDealsOfOwnerTx(ctx context.Context, tx pgx.Tx, owner ids.UUID) ([]ids.UUID, error) {
	return s.standingDeals(ctx, tx, `SELECT d.id FROM deal d WHERE d.owner_id = $1 AND `+liveDeal, owner)
}

// OpenDealsOfContactTx lists the open deals a contact can move the standing of.
// They are the deals whose stored standing names the contact.
// They are also the deals holding an activity the contact is filed on.
func (s *Store) OpenDealsOfContactTx(ctx context.Context, tx pgx.Tx, contact ids.UUID) ([]ids.UUID, error) {
	return s.standingDeals(ctx, tx, `SELECT d.id FROM deal d
		WHERE `+liveDeal+` AND (jsonb_exists(d.standing->'contact_ids', $1::uuid::text) OR EXISTS (
			SELECT 1 FROM activity_link on_deal JOIN activity_link on_contact ON on_contact.activity_id = on_deal.activity_id
			WHERE on_deal.deal_id = d.id AND on_contact.contact_id = $1::uuid))`, contact)
}

// OpenDealsRelinkedAwayTx lists the open deals a relink took an activity off.
// The relink's audit row holds them as the links it removed.
// The event carries the audit row's id, so the old side is found from there.
func (s *Store) OpenDealsRelinkedAwayTx(ctx context.Context, tx pgx.Tx, audit ids.UUID) ([]ids.UUID, error) {
	return s.standingDeals(ctx, tx, `SELECT DISTINCT d.id FROM audit_log a
		CROSS JOIN LATERAL jsonb_array_elements_text(a.before->'entity_ids') removed(id)
		JOIN deal d ON d.id = removed.id::uuid
		WHERE a.id = $1 AND a.action = 'activity_relink' AND a.before->>'entity_type' = 'deal' AND `+liveDeal, audit)
}
