// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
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
	// Stored is how many of the connection's messages inside the previewed
	// window are already stored, counted message by message, not from a run.
	Stored int64
}

// BackfillYields returns the widest, most recent completed backfill run of the
// previewing connection. A workspace-wide sum would double-count widen re-scans.
// No completed run returns the ratios as zero and no error, which routes the estimate
// to the work-shape floor. The connection id comes from connectionForUser under the
// caller's own user_id, so the read inherits that scope. Stored is counted for
// windowMonths whatever run the ratios came from.
func (r *Registry) BackfillYields(ctx context.Context, mailbox Mailbox, userID ids.UserID, windowMonths int) (BackfillYields, error) {
	return r.yieldsOf(ctx, windowMonths, func(tx pgx.Tx) (ids.UUID, error) {
		return r.connectionForUser(ctx, tx, mailbox, userID)
	})
}

// SharedBackfillYields is BackfillYields for a shared mailbox. Only a shared
// mailbox admin may read it, as only one may preview or start its import.
func (r *Registry) SharedBackfillYields(ctx context.Context, id ids.UUID, windowMonths int) (BackfillYields, error) {
	if _, err := RequireSharedMailboxAdmin(ctx); err != nil {
		return BackfillYields{}, err
	}
	return r.yieldsOf(ctx, windowMonths, func(tx pgx.Tx) (ids.UUID, error) {
		return liveSharedConnectionTx(ctx, tx, id)
	})
}

func (r *Registry) yieldsOf(ctx context.Context, windowMonths int, resolve func(pgx.Tx) (ids.UUID, error)) (BackfillYields, error) {
	var y BackfillYields
	err := r.db.Tx(ctx, func(tx pgx.Tx) error {
		connID, err := resolve(tx)
		if err != nil {
			return err
		}
		// Only a window the owner chose: a recovery reads a gap, not a window.
		err = tx.QueryRow(
			ctx, `
			SELECT scanned, captured, contacts_created, companies_created
			FROM capture_backfill
			WHERE connection_id = $1 AND status = 'done' AND source IS NULL AND `+chosenWindowRun+`
			ORDER BY window_months DESC, created_at DESC
			LIMIT 1`, connID,
		).Scan(&y.Scanned, &y.Captured, &y.ContactsCreated, &y.CompaniesCreated)
		if errors.Is(err, pgx.ErrNoRows) {
			// No completed run yet: zero ratios route to the floor.
			y = BackfillYields{}
		} else if err != nil {
			return err
		}
		y.Stored, err = r.storedInWindowTx(ctx, tx, connID, windowMonths)
		return err
	})
	if err != nil {
		return BackfillYields{}, fmt.Errorf("capture: backfill yields: %w", err)
	}
	return y, nil
}

// storedInWindowTx counts the provider messages of the connection that are
// already stored and arrived inside the window, one per stored message id. The
// window start is the one estimateConnection asks the provider about. A message
// with no provider arrival time cannot be placed, so it stays priced.
func (r *Registry) storedInWindowTx(ctx context.Context, tx pgx.Tx, connID ids.UUID, windowMonths int) (int64, error) {
	var n int64
	err := tx.QueryRow(ctx, `
		SELECT count(*)
		FROM capture_connection c
		JOIN capture_import i ON i.user_id = c.user_id OR i.connection_id = c.id
		CROSS JOIN LATERAL unnest(i.provider_message_ids) AS k(mark)
		WHERE c.id = $1 AND i.provider_received_at >= $2
		  AND split_part(k.mark, ':', 1) = `+storekit.MailboxSQL("c"),
		connID, r.now().AddDate(0, -windowMonths, 0)).Scan(&n)
	return n, err
}
