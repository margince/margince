// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package search

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// edgeTargets is everything one projection pass has to touch, gathered before
// anything is written so that apply can take the two tables' row locks in ONE
// order: graph_contact_edge, then graph_interaction_edge, each in key order.
//
// Two writers that take the tables in opposite orders deadlock however
// carefully each orders its own rows, and the bus delivers contact and
// activity events to replicas of one consumer group at the same time. Every
// writer of either table, and RebuildEdges' table lock, follows this order.
type edgeTargets struct {
	contactPairs []contactPair
	pairs        []pair
	history      graphHistoryTargets
	// Drops outlast every fold so a removed contact cannot be recreated by this batch.
	dropped []ids.UUID
}

// addActivities includes prior pairs when a change could have displaced evidence.
// Captures name current participants, without unrelated colleague edges.
func (t *edgeTargets) addActivities(ctx context.Context, tx pgx.Tx, activityIDs []ids.UUID, includePrior bool) error {
	if !includePrior {
		// Nothing was displaced, so an activity that does not count adds no
		// evidence. Opening it to the workspace later is folded as an update.
		counting, err := countingActivities(ctx, tx, activityIDs)
		if err != nil {
			return err
		}
		activityIDs = counting
	}
	return t.addPairsOf(ctx, tx, activityIDs, includePrior)
}

// addWithdrawn names only the pairs on the activities themselves. Archiving or
// erasing one keeps its participant rows, so no other pair lost evidence.
func (t *edgeTargets) addWithdrawn(ctx context.Context, tx pgx.Tx, activityIDs []ids.UUID) error {
	return t.addPairsOf(ctx, tx, activityIDs, false)
}

func (t *edgeTargets) addPairsOf(ctx context.Context, tx pgx.Tx, activityIDs []ids.UUID, includePrior bool) error {
	if len(activityIDs) == 0 {
		return nil
	}
	contactPairs, err := affectedContactPairs(ctx, tx, activityIDs, includePrior)
	if err != nil {
		return err
	}
	pairs, err := affectedPairs(ctx, tx, activityIDs, includePrior)
	if err != nil {
		return err
	}
	t.contactPairs = append(t.contactPairs, contactPairs...)
	t.pairs = append(t.pairs, pairs...)
	return nil
}

// countingActivities keeps the activities that count towards an edge now, by
// the join every fold makes to activity.
func countingActivities(ctx context.Context, tx pgx.Tx, activityIDs []ids.UUID) ([]ids.UUID, error) {
	if len(activityIDs) == 0 {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `SELECT a.id FROM activity a WHERE a.id = ANY($1) AND a.archived_at IS NULL`+audienceWorkspaceOnly+`
		   AND `+graphCountedActivity, activityIDs)
	if err != nil {
		return nil, fmt.Errorf("search: reading which arrivals count towards an edge: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
}

// addContact names every edge touching one contact. Reads only.
func (t *edgeTargets) addContact(ctx context.Context, tx pgx.Tx, contactID ids.UUID) error {
	rows, err := tx.Query(ctx, `
		SELECT DISTINCT u.user_id
		  FROM activity_participant p
		  JOIN activity_participant u ON u.activity_id = p.activity_id
		 WHERE p.contact_id = $1 AND u.user_id IS NOT NULL
		 UNION
		SELECT user_id FROM graph_interaction_edge WHERE contact_id = $1`, contactID)
	if err != nil {
		return fmt.Errorf("search: resolving the colleagues who know a contact: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var u ids.UUID
		if err := rows.Scan(&u); err != nil {
			return err
		}
		t.pairs = append(t.pairs, pair{user: u, contact: contactID})
	}
	if err := rows.Err(); err != nil {
		return err
	}
	contactPairs, err := contactPairsForContact(ctx, tx, contactID)
	if err != nil {
		return err
	}
	t.contactPairs = append(t.contactPairs, contactPairs...)
	return nil
}

// apply writes the gathered targets: contact table first, interaction second.
func (t *edgeTargets) apply(ctx context.Context, tx pgx.Tx) error {
	if err := lockGraphWrites(ctx, tx); err != nil {
		return err
	}
	missingContacts, err := t.lockContactPairs(ctx, tx)
	if err != nil {
		return err
	}
	if err := recomputeContactPairs(ctx, tx, t.contactPairs, missingContacts, false); err != nil {
		return err
	}

	if err := t.history.markContacts(ctx, tx); err != nil {
		return err
	}
	if err := t.history.prepareContacts(ctx, tx, missingContacts); err != nil {
		return err
	}
	if len(t.dropped) > 0 {
		if _, err := tx.Exec(ctx, `DELETE FROM graph_contact_edge WHERE contact_a = ANY($1) OR contact_b = ANY($1)`, t.dropped); err != nil {
			return fmt.Errorf("search: dropping a contact's observed peer edges: %w", err)
		}
	}
	missingInteractions, err := t.lockInteractionPairs(ctx, tx)
	if err != nil {
		return err
	}
	if err := recomputePairs(ctx, tx, t.pairs, missingInteractions, false); err != nil {
		return err
	}

	if err := t.history.markInteractions(ctx, tx); err != nil {
		return err
	}
	if err := t.history.prepareInteractions(ctx, tx, missingInteractions); err != nil {
		return err
	}
	if len(t.dropped) > 0 {
		if _, err := tx.Exec(ctx, `DELETE FROM graph_interaction_edge WHERE contact_id = ANY($1)`, t.dropped); err != nil {
			return fmt.Errorf("search: dropping a contact's interaction edges: %w", err)
		}
	}
	return nil
}

// liveContactSQL is true while the contact in column is not archived. Every
// edge fold asks it, so an archived contact has no edges and its archive event
// can drop them without reading its history.
func liveContactSQL(column string) string {
	return `NOT EXISTS (SELECT 1 FROM contact lc WHERE lc.id = ` + column + ` AND lc.archived_at IS NOT NULL)`
}
