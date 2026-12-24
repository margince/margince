// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package collections

// A membership event is a filter's verdict on a record, computed for nobody in
// particular. A live read answers a field this reader is refused with FALSE, so
// a list that has ever filtered on one tells them nothing through its events.

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/recordkinds"
)

// withheldFilterFields names the filter fields of one record type this reader
// is refused. It reads the custom-field catalog on a connection of its own, so
// it is asked before a transaction opens.
func (s *Store) withheldFilterFields(ctx context.Context, entityType string) ([]string, error) {
	// An extension kind declares no field masks.
	if recordkinds.IsExtensionName(entityType) {
		return nil, nil
	}
	engine, ok, err := s.SegmentEngine(ctx, entityType)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("no dynamic segment engine for entity_type %q", entityType)
	}
	var withheld []string
	for name, field := range engine.Fields {
		if field.Withheld {
			withheld = append(withheld, name)
		}
	}
	return withheld, nil
}

// listsFilteringOn is which of these lists name one of fields in the filter
// they have now or in any earlier version of it: a change of filter records
// the difference between two, so the older one still shows.
func listsFilteringOn(ctx context.Context, tx pgx.Tx, listIDs []ids.ListID, fields []string) (map[ids.ListID]bool, error) {
	out := map[ids.ListID]bool{}
	if len(fields) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT r.list_id, r.definition FROM list_revision r WHERE r.list_id = ANY(@list_ids) AND r.definition IS NOT NULL
		UNION
		SELECT l.id, l.definition FROM list l WHERE l.id = ANY(@list_ids) AND l.definition IS NOT NULL`,
		pgx.StrictNamedArgs{"list_ids": listIDs})
	if err != nil {
		return nil, fmt.Errorf("read the filters a list has had: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id ids.ListID
		var definition map[string]any
		if err := rows.Scan(&id, &definition); err != nil {
			return nil, err
		}
		pred, err := predicateFromDefinition(definition)
		if err != nil {
			// A tree nobody can read names fields nobody can rule out.
			out[id] = true
			continue
		}
		if slices.ContainsFunc(storekit.FieldsNamed(pred), func(f string) bool { return slices.Contains(fields, f) }) {
			out[id] = true
		}
	}
	return out, rows.Err()
}

// listEventClause is observedVisibleClause for one list's events, FALSE when
// its filters name a field in withheld.
func listEventClause(ctx context.Context, tx pgx.Tx, l listRow, withheld []string, arg func(any) int) (string, error) {
	hidden, err := listsFilteringOn(ctx, tx, []ids.ListID{l.ID}, withheld)
	if err != nil || hidden[l.ID] {
		return sqlFalse, err
	}
	return observedVisibleClause(ctx, l.EntityType, arg)
}
