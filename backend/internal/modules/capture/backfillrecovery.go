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

// RecoveringSQL is true while a recovery of the connection conn names is queued
// or running.
func RecoveringSQL(conn string) string {
	return `EXISTS (SELECT 1 FROM capture_backfill recovery
	 WHERE recovery.connection_id = ` + conn + `.id AND recovery.recovers_to IS NOT NULL
	   AND recovery.status IN ('queued', 'running'))`
}

// gapRecovery answers the step a sync's commit takes to queue a recovery, or
// nil when the connector cannot read a closed span.
func gapRecovery(ctx context.Context, c connector.Connector) func(pgx.Tx, ids.UUID) error {
	if _, ok := c.(connector.GapBackfiller); !ok {
		return nil
	}
	return func(tx pgx.Tx, connID ids.UUID) error { return queueGapRecoveryTx(ctx, tx, connID) }
}

// queueGapRecoveryTx queues a recovery over the connection's unread period.
//
// One recovery per period. When a recovery ends without covering it, the period
// waits for the owner's own import rather than a new attempt on every sync. A
// period that has grown since is a new one. No run starts while another is
// live, and the next sync asks again.
func queueGapRecoveryTx(ctx context.Context, tx pgx.Tx, connID ids.UUID) error {
	if err := lockConnectionTx(ctx, tx, connID); err != nil {
		return err
	}
	createdAt, err := nextBackfillAccountTimeTx(ctx, tx, connID)
	if err != nil {
		return err
	}
	var run ids.UUID
	var from, to time.Time
	err = tx.QueryRow(ctx, `
		INSERT INTO capture_backfill (connection_id, after_date, recovers_from, recovers_to, status, created_at)
		SELECT c.id, (c.unread_from AT TIME ZONE 'UTC')::date, c.unread_from, c.unread_to, 'queued', $2
		  FROM capture_connection c
		 WHERE c.id = $1 AND c.unread_from IS NOT NULL
		   AND NOT EXISTS (SELECT 1 FROM capture_backfill b
		                    WHERE b.connection_id = c.id AND b.status IN ('queued', 'running'))
		   AND NOT EXISTS (SELECT 1 FROM capture_backfill b
		                    WHERE b.connection_id = c.id AND `+backfillMatchesAccount+`
		                      AND b.recovers_from <= c.unread_from AND b.recovers_to >= c.unread_to)
		RETURNING id, recovers_from, recovers_to`, connID, createdAt).Scan(&run, &from, &to)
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
