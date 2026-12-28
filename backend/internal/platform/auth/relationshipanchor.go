// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package auth

// An edge has no owner. Changing it is changing its anchor, the record its
// kind annotates.

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// RelationshipAnchor names the table and column of the record an edge of kind
// annotates, whose write authority governs the edge.
func RelationshipAnchor(kind string) (table, column string) {
	switch kind {
	case "employment", "works_with":
		return tableContact, contactIDColumn
	case "deal_stakeholder":
		return tableDeal, dealIDColumn
	case "project_stakeholder", ProjectCompanyKind:
		return tableProject, projectIDColumn
	default: // partner_of, referred_by, co_sell_with, billing_contact
		return tableCompany, companyIDColumn
	}
}

// RelationshipWritableSubset answers which of the named edges the caller may
// change: visible through its endpoints, with a live anchor they may write.
// The object grant is the caller's to ask first.
func RelationshipWritableSubset(ctx context.Context, tx pgx.Tx, rowIDs []ids.UUID) (map[ids.UUID]bool, error) {
	visible, err := RelationshipVisibleSubset(ctx, tx, rowIDs)
	if err != nil || len(visible) == 0 {
		return visible, err
	}
	anchors, err := relationshipAnchorsOf(ctx, tx, slices.Collect(maps.Keys(visible)))
	if err != nil {
		return nil, err
	}
	out := make(map[ids.UUID]bool, len(visible))
	for table, edges := range anchors {
		writable, err := PassingSubset(ctx, tx, table, slices.Collect(maps.Values(edges)), RuleWritableLive)
		if err != nil {
			return nil, err
		}
		for edge, anchor := range edges {
			out[edge] = writable[anchor]
		}
	}
	return out, nil
}

// relationshipAnchorsOf reads each edge's anchor id, grouped by anchor table.
// An edge with no anchor id is left out, so it is refused.
func relationshipAnchorsOf(ctx context.Context, tx pgx.Tx, edgeIDs []ids.UUID) (map[string]map[ids.UUID]ids.UUID, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, kind, contact_id, company_id, deal_id, project_id
		  FROM relationship WHERE id = ANY($1)`, edgeIDs)
	if err != nil {
		return nil, fmt.Errorf("auth: reading the anchors of relationships: %w", err)
	}
	defer rows.Close()
	out := map[string]map[ids.UUID]ids.UUID{}
	for rows.Next() {
		var (
			edge                            ids.UUID
			kind                            string
			contact, company, deal, project *ids.UUID
		)
		if err := rows.Scan(&edge, &kind, &contact, &company, &deal, &project); err != nil {
			return nil, fmt.Errorf("auth: reading the anchors of relationships: %w", err)
		}
		table, column := RelationshipAnchor(kind)
		anchor := map[string]*ids.UUID{
			contactIDColumn: contact, companyIDColumn: company, dealIDColumn: deal, projectIDColumn: project,
		}[column]
		if anchor == nil {
			continue
		}
		if out[table] == nil {
			out[table] = map[ids.UUID]ids.UUID{}
		}
		out[table][edge] = *anchor
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("auth: reading the anchors of relationships: %w", err)
	}
	return out, nil
}
