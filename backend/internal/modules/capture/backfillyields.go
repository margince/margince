// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// BackfillYields is a completed backfill run's real volume ratios for the
// previewing connection — how many messages one scan captured and how many
// contacts/companies it created. The cost estimator turns these into
// expected units for a wider window.
type BackfillYields struct {
	Scanned          int64
	Captured         int64
	ContactsCreated  int64
	CompaniesCreated int64
}

// BackfillYields returns the previewing connection's REPRESENTATIVE completed
// backfill run — the widest, most-recent one (window_months DESC, created_at
// DESC). It is connection-scoped on purpose: a workspace-wide sum would
// double-count widen re-scans (ON CONFLICT DO NOTHING) and blend one provider's
// yields into another's preview.
//
// A connection with no completed run returns the zero value and NO error —
// absence is not a failure; it routes the estimate to the work-shape floor.
//
// The capture_backfill read carries no workspace predicate of its own and
// needs none: it addresses one connection_id, and that id came from
// connectionForUser under the calling human's own user_id in the same
// transaction. The scope is inherited from the resolve, not applied by the
// database — core 0217 retired the policies that used to apply one.
func (r *Registry) BackfillYields(ctx context.Context, mailbox Mailbox, userID ids.UserID) (BackfillYields, error) {
	return r.yieldsOf(ctx, func(tx pgx.Tx) (ids.UUID, error) {
		return r.connectionForUser(ctx, tx, mailbox, userID)
	})
}

// SharedBackfillYields is BackfillYields for a shared mailbox. Only a shared
// mailbox admin may read it, as only one may preview or start its import.
func (r *Registry) SharedBackfillYields(ctx context.Context, id ids.UUID) (BackfillYields, error) {
	if _, err := RequireSharedMailboxAdmin(ctx); err != nil {
		return BackfillYields{}, err
	}
	return r.yieldsOf(ctx, func(tx pgx.Tx) (ids.UUID, error) {
		return liveSharedConnectionTx(ctx, tx, id)
	})
}

func (r *Registry) yieldsOf(ctx context.Context, resolve func(pgx.Tx) (ids.UUID, error)) (BackfillYields, error) {
	var y BackfillYields
	err := r.db.Tx(ctx, func(tx pgx.Tx) error {
		connID, err := resolve(tx)
		if err != nil {
			return err
		}
		err = tx.QueryRow(
			ctx, `
			SELECT scanned, captured, contacts_created, companies_created
			FROM capture_backfill
			WHERE connection_id = $1 AND status = 'done'
			ORDER BY window_months DESC, created_at DESC
			LIMIT 1`, connID,
		).Scan(&y.Scanned, &y.Captured, &y.ContactsCreated, &y.CompaniesCreated)
		if errors.Is(err, pgx.ErrNoRows) {
			// No completed run yet — the zero value routes to the floor.
			y = BackfillYields{}
			return nil
		}
		return err
	})
	if err != nil {
		return BackfillYields{}, fmt.Errorf("capture: backfill yields: %w", err)
	}
	return y, nil
}
