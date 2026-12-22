// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package privacy

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// EdgeInvalidator re-folds the relationship aggregates an activity fed, inside
// the caller's transaction.
//
// It is a seam because the fold lives in the search module, and a module never
// imports a sibling. Compose injects the real one. A second copy of the fold
// here would drift: one such copy deleted the pairs that lost all evidence. It
// left every surviving pair counting the removed interaction.
type EdgeInvalidator func(ctx context.Context, tx pgx.Tx, activityIDs []ids.UUID) error

// WithEdgeInvalidator returns a service that keeps the relationship graph true
// as retention removes the interactions under it, in the same transaction.
//
// The consumer of `retention.applied` recomputes too, and a recompute is
// idempotent. That consumer is the backstop: a bus can fall behind, and the
// correction is a deletion obligation, so this call is the guarantee.
func (s *RetentionService) WithEdgeInvalidator(fn EdgeInvalidator) *RetentionService {
	out := *s
	out.eraser = out.eraser.WithEdgeInvalidator(fn)
	return &out
}

// WithEdgeWithdrawal wires the narrow fold on the service's eraser.
func (s *RetentionService) WithEdgeWithdrawal(fn EdgeInvalidator) *RetentionService {
	out := *s
	out.eraser = out.eraser.WithEdgeWithdrawal(fn)
	return &out
}

// WithEdgeInvalidator keeps activity certificates and their graph corrections atomic.
func (e *Eraser) WithEdgeInvalidator(fn EdgeInvalidator) *Eraser {
	clone := *e
	clone.invalidateEdges = fn
	return &clone
}

// WithEdgeWithdrawal wires the fold of only the pairs on a withdrawn activity.
// Without it the eraser refolds every pair of everyone on that activity.
func (e *Eraser) WithEdgeWithdrawal(fn EdgeInvalidator) *Eraser {
	clone := *e
	clone.withdrawEdges = fn
	return &clone
}

// withdrawFromGraph corrects the aggregates that counted one activity, before
// its erasure certificate cancels its unpublished events. A pending update can
// hold the only notice that the activity left a contact, so it takes the wide
// fold. A role that wired no invalidator leaves both to the consumer.
func (e *Eraser) withdrawFromGraph(ctx context.Context, tx pgx.Tx, id ids.UUID) error {
	if e.invalidateEdges == nil {
		return nil
	}
	fold := e.withdrawEdges
	if fold != nil {
		var pending bool
		if err := tx.QueryRow(ctx, `SELECT `+pendingActivityUpdateSQL("$1::uuid"), id).Scan(&pending); err != nil {
			return fmt.Errorf("privacy: reading an activity's unpublished updates: %w", err)
		}
		if pending {
			fold = nil
		}
	}
	if fold == nil {
		fold = e.invalidateEdges
	}
	return fold(ctx, tx, []ids.UUID{id})
}
