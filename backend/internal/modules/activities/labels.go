// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// Subject lines for a SET of activities, in one query.
//
// The attention feed names every subject on the page. Read one at a time that
// is a round trip per card; read together it is one query over the page.
//
// A subject line is content, so a row whose words the caller may not read
// answers no label, the same as a row that is gone.

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ActivityLabels answers each named activity's subject line, under the
// caller's own grants. A message with no subject, and one whose content is
// withheld from this caller, are both absent.
func (s *Store) ActivityLabels(ctx context.Context, want []ids.UUID) (map[ids.UUID]string, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, err
	}
	labels := map[ids.UUID]string{}
	if len(want) == 0 {
		return labels, nil
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		readable, err := auth.ActivityContentSubset(ctx, tx, want, true)
		if err != nil || len(readable) == 0 {
			return err
		}
		labels, err = storekit.LabelsByID(ctx, tx, `SELECT a.id, coalesce(a.subject, '') FROM activity a
			 WHERE a.id = ANY($1) AND a.archived_at IS NULL AND `+auth.ActivityAvailableClause("a"), slices.Collect(maps.Keys(readable)))
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("activities: reading activity subjects: %w", err)
	}
	return labels, nil
}

// ActivityMoment is when an activity happened, and how much of that is known.
type ActivityMoment struct {
	At        time.Time
	Precision string
}

// ActivityOccurredAt answers when each named activity happened, under the
// caller's own grants. An activity whose content is withheld from this caller
// is absent, as its subject line is from ActivityLabels.
func (s *Store) ActivityOccurredAt(ctx context.Context, want []ids.UUID) (map[ids.UUID]ActivityMoment, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, err
	}
	found := map[ids.UUID]ActivityMoment{}
	if len(want) == 0 {
		return found, nil
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		readable, err := auth.ActivityContentSubset(ctx, tx, want, true)
		if err != nil || len(readable) == 0 {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT a.id, a.occurred_at, a.occurred_precision FROM activity a
			 WHERE a.id = ANY($1) AND a.archived_at IS NULL AND `+auth.ActivityAvailableClause("a"), slices.Collect(maps.Keys(readable)))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id ids.UUID
			var moment ActivityMoment
			if err := rows.Scan(&id, &moment.At, &moment.Precision); err != nil {
				return err
			}
			found[id] = moment
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("activities: reading when activities happened: %w", err)
	}
	return found, nil
}
