// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// Reading back mail a sync left unread. The span a sync skipped is the
// connection's unread period, and the sync queues a history import over that
// span alone: a recovery. The same worker pages it through the same capture
// path as the owner's import. A window reaches back from now; a recovery reads
// from the period's start to its end and nothing on either side.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// chosenWindowRun is true of a run the owner asked for, and false of a
// recovery. The owner's import status, its widest window and the run a new
// start continues are all about the window the owner chose.
const chosenWindowRun = "recovers_to IS NULL"

// runReadsFromSQL is where a run on capture_backfill starts reading: a
// recovery's span start, or a window's after_date. The pager reads from it and
// the settle trims the unread period by it.
const runReadsFromSQL = `COALESCE(recovers_from, after_date::timestamp AT TIME ZONE 'UTC')`

// liveRecoverySQL is a queued or running recovery, on a query naming it `b`.
const liveRecoverySQL = `NOT (b.` + chosenWindowRun + `) AND b.status IN ('queued', 'running')`

// RecoveringSQL is true while a queued or running recovery reaches the end of
// the unread period of the connection conn names. A recovery of an older part
// of a period that grew since does not count. conn is a compile-time alias.
func RecoveringSQL(conn string) string {
	return `EXISTS (SELECT 1 FROM capture_backfill b WHERE b.connection_id = ` + conn + `.id AND ` + liveRecoverySQL +
		` AND b.recovers_to >= ` + conn + `.unread_to)`
}

// gapRecoveryStep answers the step a sync's commit takes to queue a recovery.
// It is nil when the connector cannot read a closed span or the installation
// offers no import window. ctx is the sync's run context, whose acting
// principal the recovery's audit row names.
//
// A recovery reaches back as far as the widest window offered, so it reads
// nothing an import the owner could start would not.
func (r *Registry) gapRecoveryStep(ctx context.Context, c connector.Connector) func(pgx.Tx, ids.UUID, int) error {
	if _, ok := c.(connector.GapBackfiller); !ok {
		return nil
	}
	offered := r.OfferedBackfillWindows()
	if len(offered) == 0 {
		return nil
	}
	floor := r.now().AddDate(0, -offered[len(offered)-1], 0)
	return func(tx pgx.Tx, connID ids.UUID, generation int) error {
		return queueGapRecoveryTx(ctx, tx, connID, generation, floor)
	}
}

// cancelLiveRecoveryTx stops a recovery so the owner's own import can start.
// The owner's choice wins: their window, once it reaches back, settles the
// period, and the stopped recovery keeps the sync from asking again.
func cancelLiveRecoveryTx(ctx context.Context, tx pgx.Tx, connID ids.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE capture_backfill b SET status = 'cancelled', completed_at = now()`+
		clearBackfillAdmission+resetInflightProgress+`
		 WHERE b.connection_id = $1 AND `+liveRecoverySQL, connID)
	if err != nil {
		return fmt.Errorf("capture: stopping the recovery for the owner's import: %w", err)
	}
	return nil
}

// queueGapRecoveryTx queues a recovery over the connection's unread period.
//
// One recovery per period: when one ends without covering it, the period waits
// for the owner's own import. A period that has grown since is a new one. No
// run starts while another is live.
//
// floor is where the widest offered import window starts. It moves with the
// clock, not the period, so a capped span stays the same period while its end
// holds. generation is the one the sync read under; after a disconnect or
// reconnect there is nothing left to read with.
func queueGapRecoveryTx(ctx context.Context, tx pgx.Tx, connID ids.UUID, generation int, floor time.Time) error {
	if err := lockConnectionTx(ctx, tx, connID); err != nil {
		return err
	}
	createdAt, err := nextBackfillAccountTimeTx(ctx, tx, connID)
	if err != nil {
		return err
	}
	var run ids.UUID
	var from, to time.Time
	// after_date only meets its NOT NULL: a recovery reads from recovers_from.
	err = tx.QueryRow(ctx, `
		INSERT INTO capture_backfill (connection_id, after_date, recovers_from, recovers_to, status, created_at)
		SELECT c.id, (span.start AT TIME ZONE 'UTC')::date, span.start, c.unread_to, 'queued', $2
		  FROM capture_connection c, LATERAL (SELECT GREATEST(c.unread_from, $3::timestamptz) AS start) span
		 WHERE c.id = $1 AND c.generation = $4 AND c.status = 'connected'
		   AND c.unread_from IS NOT NULL AND span.start < c.unread_to
		   AND NOT EXISTS (SELECT 1 FROM capture_backfill b
		                    WHERE b.connection_id = c.id AND b.status IN ('queued', 'running'))
		   AND NOT EXISTS (SELECT 1 FROM capture_backfill b
		                    WHERE b.connection_id = c.id AND `+backfillMatchesAccount+`
		                      AND b.recovers_to >= c.unread_to
		                      AND (b.recovers_from <= span.start OR span.start > c.unread_from))
		RETURNING id, recovers_from, recovers_to`, connID, createdAt, floor, generation).Scan(&run, &from, &to)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("capture: queueing the recovery of the unread period: %w", err)
	}
	var shared bool
	if err := tx.QueryRow(ctx, `SELECT user_id IS NULL FROM capture_connection WHERE id = $1`, connID).Scan(&shared); err != nil {
		return fmt.Errorf("capture: reading whose mailbox a recovery reads: %w", err)
	}
	return auditBackfillTx(ctx, tx, shared, connID, map[string]any{auditRecovery: nil},
		map[string]any{auditRecovery: map[string]any{"backfill_id": run.String(), "from": from, "to": to}})
}

// auditRecovery names the recovery a sync queued on the connection's trail.
const auditRecovery = "unread_period_recovery"

// backfillReader is how one run reads a page: across its window, or within a
// recovery's span when the run has an end.
type backfillReader func(ctx context.Context, auth connector.Auth, after time.Time, token string, sink connector.Sink) (connector.BackfillPageResult, error)

// readerFor answers false for a connector that cannot read what the run asks.
func readerFor(c connector.Connector, until *time.Time) (backfillReader, bool) {
	if until == nil {
		bf, ok := supportsBackfill(c)
		if !ok {
			return nil, false
		}
		return bf.BackfillPage, true
	}
	gap, ok := c.(connector.GapBackfiller)
	if !ok {
		return nil, false
	}
	return func(ctx context.Context, auth connector.Auth, after time.Time, token string, sink connector.Sink) (connector.BackfillPageResult, error) {
		return gap.BackfillGapPage(ctx, auth, after, *until, token, sink)
	}, true
}

// lockBackfillConnectionTx locks the connection a run reads, as lockConnectionTx does.
func lockBackfillConnectionTx(ctx context.Context, tx pgx.Tx, backfillID ids.UUID) error {
	var locked int
	err := tx.QueryRow(ctx, `SELECT 1 FROM capture_connection
		 WHERE id = (SELECT connection_id FROM capture_backfill WHERE id = $1) FOR UPDATE`, backfillID).Scan(&locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("capture: locking the connection a history import reads: %w", err)
	}
	return nil
}
