// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The per-connection scheduling state machine (ADR-0063, CAP-DDL-5): a
// transient failure never kills a connection. Rate limits honor Retry-After,
// other transient errors back off exponentially, persistent failure degrades
// the connection to a daily probe — and one success heals everything. Error
// DETAIL goes to system_log; the sidecar row carries only the class.

package capture

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/backoff"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

const (
	// backoffBase..backoffCap bound the transient-failure retry ladder:
	// 2min·2^n capped at 4h, jittered ±20% so a fleet that failed together
	// does not retry together.
	backoffBase = 2 * time.Minute
	backoffCap  = 4 * time.Hour

	// backfillMaxConsecutiveFailures ends a run that cannot get a single page
	// through. On the ladder above, ten consecutive failures span roughly half a
	// day of retrying: a provider still refusing after that is not weather, and a
	// run making no progress for half a day is better ended visibly — the user
	// sees an error class and can restart — than left retrying where nobody looks.
	backfillMaxConsecutiveFailures = 10

	// degradeAfterFailures flips a connection to status 'error' — which means
	// "degraded, probed daily", never a tombstone: the due-scan keeps
	// selecting it at errProbeInterval and one success flips it back.
	degradeAfterFailures = 20
	errProbeInterval     = 24 * time.Hour
)

// errorClass is the CAP-DDL-5 vocabulary. The class is schedulable
// information; the underlying detail is system_log's.
type errorClass string

const (
	classRateLimited errorClass = "rate_limited"
	classUnreachable errorClass = "unreachable"
	classAuth        errorClass = "auth"
	classHistoryGone errorClass = "history_gone"
	classInternal    errorClass = "internal"
	// classForbidden is a member whose role or seat no longer lets capture
	// write. Their admin, not the provider, has to fix it.
	classForbidden errorClass = "forbidden"
)

// weatherClasses are the provider-side failures that a finished import's pages
// make worth retrying at once: the provider answered those pages.
var weatherClasses = []string{string(classRateLimited), string(classUnreachable)}

// retryWeatheredSyncTx makes the run's own connection due now when its last
// sync failed on weather. The sync's next result keeps or clears the class.
func retryWeatheredSyncTx(ctx context.Context, tx pgx.Tx, backfillID ids.UUID) error {
	_, err := makeDueNowTx(ctx, tx,
		`c.id = (SELECT connection_id FROM capture_backfill WHERE id = @run) AND s.last_error_class = ANY(@weather)`,
		pgx.NamedArgs{"run": backfillID, "weather": weatherClasses})
	return err
}

// classifySyncError maps a connector failure onto the shared vocabulary. Any
// error outside it is internal: our bug, not the provider's weather.
func classifySyncError(err error) errorClass {
	switch {
	case errors.Is(err, connector.ErrRateLimited):
		return classRateLimited
	case errors.Is(err, connector.ErrAuthRejected):
		return classAuth
	case errors.Is(err, connector.ErrUnreachable):
		return classUnreachable
	case errors.Is(err, connector.ErrCursorGone):
		return classHistoryGone
	case errors.Is(err, apperrors.ErrPermissionDenied), errors.Is(err, whatsapp.ErrPermission):
		return classForbidden
	default:
		return classInternal
	}
}

// backoffDelay is this connector's transient-failure ladder. The shape — double
// per failure, cap, jitter — is shared; the two bounds are this connector's own.
func backoffDelay(consecutiveFailures int) time.Duration {
	return backoff.Jittered(consecutiveFailures, backoffBase, backoffCap)
}

// A successful pull and its health share the snapshot-fenced transaction.
func (r *Registry) recordSyncSuccessTx(ctx context.Context, tx pgx.Tx, connectionID ids.UUID, receivedAt *time.Time) error {
	now := r.now()
	interval, err := config.StoredApplyTx(ctx, tx, config.Bound(ctx), MailSyncIntervalSeconds)
	if err != nil {
		return err
	}
	// Scheduling follows database time; the success stamp follows the observer's clock.
	if _, err := tx.Exec(ctx, `
		INSERT INTO capture_sync_state (connection_id, next_sync_at,
		                                consecutive_failures, last_synced_at, last_success_at,
		                                last_error_class, failing_since, last_delivery_at)
		VALUES (@id, now() + make_interval(secs => @interval), 0, @observed, @observed, NULL, NULL, @received::timestamptz)
		ON CONFLICT (connection_id) DO UPDATE SET
		  next_sync_at = now() + make_interval(secs => @interval),
		  consecutive_failures = 0,
		  last_synced_at = EXCLUDED.last_synced_at,
		  last_success_at = EXCLUDED.last_success_at,
		  last_delivery_at = GREATEST(capture_sync_state.last_delivery_at, EXCLUDED.last_delivery_at),
		  last_error_class = NULL,
		  -- One success ends the streak, so the next failure starts a new
		  -- one from its own instant rather than continuing this one.
		  failing_since = NULL`,
		pgx.NamedArgs{"id": connectionID, "interval": interval, "observed": now, "received": receivedAt}); err != nil {
		return err
	}
	revived, err := tx.Exec(ctx, `
		UPDATE capture_connection SET status = 'connected'
		WHERE id = @id AND status = 'error'`, pgx.NamedArgs{"id": connectionID})
	if err != nil {
		return err
	}
	if err := storekit.CaptureFactsChangedBy(ctx, tx, revived); err != nil {
		return err
	}
	return reviveTruncatedBackfillTx(ctx, tx, connectionID)
}

// reviveTruncatedBackfillTx puts a truncated import back in the queue when the
// connection it belongs to is working again.
//
// A run that ends on a terminal fault keeps its cursor, so the mailbox never has
// to be re-read from the top — but nothing used that cursor, and the run sat at
// `error` for good. The commonest cause is a credential the operator then fixes:
// rotating the connector's client app invalidates the grant mid-import, the human
// reconnects, mail flows again, and the history import stays dead with nothing
// saying so. A successful sync is the proof that the cause is gone, which is why
// the revival hangs off this write rather than a clock.
//
// It only moves the row. The reconcile pass already puts a paging job behind
// every live run and decides nothing about which — so a revived run is a live
// run, and that pass is what pages it. Nothing here reaches for a scheduler.
//
// Three guards, each of which is a way this could otherwise go wrong:
//
//   - Only a run a human fix ended: `auth` (they reconnect) or `forbidden`
//     (an admin restores their role). A sync succeeding on this connection is
//     the proof of either — the same evidence, arriving on the same write, that
//     flips the connection back to connected. That makes the revival
//     self-limiting: while the cause stands no sync succeeds, so nothing
//     revives. Every other class is left alone, because no reconnection answers it and retrying
//     it on a two-minute sync interval would be a loop. The transient ladder is
//     deliberately NOT spent here: a run ended by a revoked grant needs its
//     human, not a retry, and that ladder measures something else.
//   - A run with no cursor is left alone. Reviving it would re-page the window
//     from the top and count the same messages twice, which backfillPageCursor
//     refuses for that reason. Starting a mailbox over has a cost, so it stays
//     the operator's decision.
//   - Exactly one run, and only when no other is live. uq_capture_backfill_live
//     admits one live run per connection, and this write runs inside the sync's
//     own transaction — so a second live run would not merely fail the revival,
//     it would fail the sync that triggered it and take a working mailbox down.
//
// The last guard is a predicate, and a predicate alone does not hold it. A
// human pressing Import while this sync commits passes its own NOT EXISTS at
// the same instant, and the loser of that race takes the unique violation —
// which StartBackfill answers with ErrBackfillRunning and this path cannot
// answer at all, because the statement that fails is inside somebody's
// successful sync. So both paths take the connection row first, in that order,
// and the race becomes a wait.
func reviveTruncatedBackfillTx(ctx context.Context, tx pgx.Tx, connectionID ids.UUID) error {
	if err := lockConnectionTx(ctx, tx, connectionID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		UPDATE capture_backfill SET status = 'queued', completed_at = NULL`+clearBackfillAdmission+resetInflightProgress+`
		 WHERE id = (
		         SELECT b.id FROM capture_backfill b JOIN capture_connection c ON c.id=b.connection_id
		          WHERE b.connection_id = $1
		            AND b.status = 'error'
		            AND b.last_error_class = ANY($2)
		            AND b.cursor IS NOT NULL AND `+backfillMatchesAccount+`
		          ORDER BY b.started_at DESC
		          LIMIT 1)
		   AND NOT EXISTS (
		         SELECT 1 FROM capture_backfill
		          WHERE connection_id = $1 AND status IN ('queued','running'))`,
		connectionID, []string{string(classAuth), string(classForbidden)})
	if err != nil {
		return fmt.Errorf("capture: reviving a truncated backfill: %w", err)
	}
	return nil
}

// lockConnectionTx takes the connection row for the rest of the transaction, so
// that two paths deciding whether this connection may have a live backfill
// decide one at a time.
//
// The connection rather than the runs: there is no row to lock for a run that
// does not exist yet, which is exactly the case the insert and the revival can
// collide on. Both take it BEFORE reading capture_backfill, so the order is the
// same on both paths and neither can wait on the other.
//
// A connection that is gone locks nothing and the caller proceeds: the writes
// behind this are all keyed on the connection id, so they simply match no rows.
func lockConnectionTx(ctx context.Context, tx pgx.Tx, connectionID ids.UUID) error {
	var locked int
	err := tx.QueryRow(ctx,
		`SELECT 1 FROM capture_connection WHERE id = $1 FOR UPDATE`, connectionID).Scan(&locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("capture: locking the connection: %w", err)
	}
	return nil
}

// An older pull may not replace a newer snapshot's health.
func (r *Registry) recordSyncFailure(ctx context.Context, snapshot syncSnapshot, credentialRef *string, syncErr error) error {
	class := classifySyncError(syncErr)
	connectionID := snapshot.id
	return r.db.Tx(ctx, func(tx pgx.Tx) error {
		args := snapshot.args()
		args["credential"] = credentialRef
		var live int
		// An old credential's failure cannot park a replacement, including same-account reauth.
		if err := tx.QueryRow(ctx, `SELECT 1 FROM capture_connection WHERE `+syncSnapshotMatch+`
			AND credential_ref IS NOT DISTINCT FROM @credential FOR UPDATE`, args).Scan(&live); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		now := r.now()

		priorClass, err := priorErrorClassTx(ctx, tx, connectionID)
		if err != nil {
			return err
		}
		var failures int
		if err := tx.QueryRow(ctx, `
			INSERT INTO capture_sync_state (connection_id, next_sync_at,
			                                consecutive_failures, last_synced_at,
			                                last_error_class, failing_since)
			VALUES ($1, now() + make_interval(secs => $2), 1, $3, $4, $3)
			ON CONFLICT (connection_id) DO UPDATE SET
			  consecutive_failures = capture_sync_state.consecutive_failures + 1,
			  last_synced_at = EXCLUDED.last_synced_at,
			  last_error_class = EXCLUDED.last_error_class,
			  -- SET ONCE PER STREAK, and this COALESCE is the whole point of the
			  -- column. last_synced_at beside it moves on every tick, so it dates
			  -- the newest attempt; a duration read off it would say "failing for
			  -- two minutes" through an outage of any length. The streak's own
			  -- start does not move until a success clears it.
			  failing_since = COALESCE(capture_sync_state.failing_since, EXCLUDED.failing_since)
			RETURNING consecutive_failures`,
			connectionID, backoffDelay(0).Seconds(), now, string(class)).Scan(&failures); err != nil {
			return err
		}

		// A DELAY from here on, never a deadline: the write below hands it to
		// the database, which adds it to the clock the due-scan reads.
		delay := backoffDelay(failures)
		switch class {
		case classAuth:
			// The connection needs its human, not a retry: park it. The
			// due-scan only selects connected/error, so no next_sync_at
			// gymnastics are needed.
			if err := parkForReauthTx(ctx, tx, connectionID); err != nil {
				return err
			}
		case classRateLimited:
			var rl *connector.RateLimitedError
			if errors.As(syncErr, &rl) && rl.RetryAfter > delay {
				delay = rl.RetryAfter
			}
		case classForbidden:
			// No retry can fix a role, so the screen shows the error at once.
			// The check repeats at the normal mail interval rather than on the
			// backoff ladder, so a restored role resumes on the next tick.
			var parkErr error
			if delay, parkErr = parkForbiddenTx(ctx, tx, connectionID); parkErr != nil {
				return parkErr
			}
		default:
		}

		if failures >= degradeAfterFailures && class != classForbidden {
			// Degraded, probed daily — never a tombstone. One success in the
			// daily probe flips the status back (recordSyncSuccess).
			delay = errProbeInterval
			if err := degradeConnectionTx(ctx, tx, connectionID); err != nil {
				return err
			}
		}

		if _, err := tx.Exec(ctx, `
			UPDATE capture_sync_state SET next_sync_at = now() + make_interval(secs => $2)
			WHERE connection_id = $1`,
			connectionID, delay.Seconds()); err != nil {
			return err
		}

		return logSyncFailureTx(ctx, tx, connectionID, class, priorClass, failures, syncErr)
	})
}

// priorErrorClassTx is the class the connection's last failure left; empty
// before any failure.
func priorErrorClassTx(ctx context.Context, tx pgx.Tx, connectionID ids.UUID) (errorClass, error) {
	var prior *string
	err := tx.QueryRow(ctx, `SELECT last_error_class FROM capture_sync_state WHERE connection_id = $1`,
		connectionID).Scan(&prior)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if prior == nil {
		return "", nil
	}
	return errorClass(*prior), nil
}

// logSyncFailureTx writes the failure's detail to the operational ledger; the
// row carries only the class (0078's rationale, kept). A forbidden mailbox
// fails on every tick until an admin acts, so it logs once per streak.
func logSyncFailureTx(ctx context.Context, tx pgx.Tx, connectionID ids.UUID, class, prior errorClass, failures int, syncErr error) error {
	if class == classForbidden && prior == classForbidden {
		return nil
	}
	_, err := storekit.LogSystem(ctx, tx, "capture_sync_error", map[string]any{
		detailConnectionID: connectionID.String(),
		"class":            string(class),
		"failures":         failures,
		"detail":           syncErr.Error(),
	})
	return err
}

// parkForReauthTx parks a connection whose credential the provider refused
// until its human connects it again.
func parkForReauthTx(ctx context.Context, tx pgx.Tx, connectionID ids.UUID) error {
	parked, err := tx.Exec(ctx, `
		UPDATE capture_connection SET status = 'reauth_required'
		WHERE id = $1 AND status IN ('connected','error')`, connectionID)
	if err != nil {
		return err
	}
	return storekit.CaptureFactsChangedBy(ctx, tx, parked)
}

// degradeConnectionTx marks a connection that keeps failing as errored.
func degradeConnectionTx(ctx context.Context, tx pgx.Tx, connectionID ids.UUID) error {
	degraded, err := tx.Exec(ctx, `
		UPDATE capture_connection SET status = 'error'
		WHERE id = $1 AND status = 'connected'`, connectionID)
	if err != nil {
		return err
	}
	return storekit.CaptureFactsChangedBy(ctx, tx, degraded)
}

// parkForbiddenTx marks a connection whose member may no longer capture as
// failed and answers the delay until the next check: the mail interval.
func parkForbiddenTx(ctx context.Context, tx pgx.Tx, connectionID ids.UUID) (time.Duration, error) {
	parked, err := tx.Exec(ctx, `
		UPDATE capture_connection SET status = 'error'
		WHERE id = $1 AND status = 'connected'`, connectionID)
	if err != nil {
		return 0, err
	}
	if err := storekit.CaptureFactsChangedBy(ctx, tx, parked); err != nil {
		return 0, err
	}
	interval, err := config.StoredApplyTx(ctx, tx, config.Bound(ctx), MailSyncIntervalSeconds)
	if err != nil {
		return 0, err
	}
	return time.Duration(interval) * time.Second, nil
}

// The cursor and successful health verdict commit under the same snapshot fence.
// recoverGap, when the connector can read a closed span, queues the recovery of
// an unread period in a transaction of its own. A failure there leaves the pull
// recorded and the period marked, so the next sync asks again.
func (r *Registry) commitSyncCursor(
	ctx context.Context, snapshot syncSnapshot, next connector.Cursor, receivedAt *time.Time,
	recoverGap func(pgx.Tx, ids.UUID, int) error,
) (superseded bool, err error) {
	var unread bool
	err = r.db.Tx(ctx, func(tx pgx.Tx) error {
		args := snapshot.args()
		cur := cursorJSON(next)
		args["next"] = cur
		err := tx.QueryRow(ctx, `UPDATE capture_connection SET sync_cursor=@next, sync_revision=sync_revision+1
			WHERE `+syncSnapshotMatch+` RETURNING unread_from IS NOT NULL`, args).Scan(&unread)
		if errors.Is(err, pgx.ErrNoRows) {
			superseded = true
			return nil
		}
		if err != nil {
			return err
		}
		// In the same transaction as the watermark. A cursor stored with the
		// anchor still held leaves a stale lower bound, which a later
		// re-anchor would read as a point somebody chose.
		if len(cur) > 0 {
			if err := releaseSyncAnchor(ctx, tx, snapshot.id, snapshot.generation); err != nil {
				return err
			}
		}
		return r.recordSyncSuccessTx(ctx, tx, snapshot.id, receivedAt)
	})
	if err != nil || superseded || !unread || recoverGap == nil {
		return superseded, err
	}
	return false, r.db.Tx(ctx, func(tx pgx.Tx) error { return recoverGap(tx, snapshot.id, snapshot.generation) })
}
