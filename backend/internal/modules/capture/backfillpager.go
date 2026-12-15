// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The pager half of the bounded backfill (ADR-0063, CAP-DDL-4): one provider
// page per step, its outcome committed with the cursor that resumes it, and
// the decision every failed page forces — wait the provider out, or end the
// run. The run's control surface (start, status, cancel) is backfill.go's;
// this file is what the worker calls until one of them says stop.

package capture

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/capture/capturemetrics"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/backoff"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// executeBackfillPage keeps provider I/O outside the database transaction.
// Checkpointed work survives faults; only the remaining tally enters final commit.
func (r *Registry) executeBackfillPage(ctx context.Context, backfillID ids.UUID) (done, completed bool, retryAfter time.Duration, err error) {
	var (
		connID         ids.UUID
		name           string
		grantedBy      *ids.UserID
		credentialRef  *string
		authBytes      []byte
		after          time.Time
		until          *time.Time
		cursor, source []byte
		status         string
		generation     int
		sameAccount    bool
		folders        []byte
	)
	err = r.db.Tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT b.connection_id, `+runReadsFromSQL+`, b.recovers_to,
			       b.cursor, b.source, b.status, c.provider, c.user_id, c.credential_ref, c.auth, c.generation, `+backfillMatchesAccount+`, b.folders
			FROM capture_backfill b JOIN capture_connection c ON c.id = b.connection_id
			WHERE b.id = $1 AND (c.user_id IS NOT NULL OR `+sharedMailboxLiveSQL+`)`, backfillID).
			Scan(&connID, &after, &until, &cursor, &source, &status, &name, &grantedBy, &credentialRef, &authBytes, &generation, &sameAccount, &folders)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return true, false, 0, fmt.Errorf("this history import no longer exists: %w", apperrors.ErrNotFound)
	}
	if err != nil {
		return false, false, 0, err
	}
	if backfillFinished(status) {
		return true, false, 0, nil
	}
	if !sameAccount {
		err := r.db.Tx(ctx, func(tx pgx.Tx) error { return cancelReboundBackfillTx(ctx, tx, backfillID) })
		return true, false, 0, err
	}

	c, err := r.connector(name)
	if err != nil {
		// Terminally fail the run like every sibling execution-phase error —
		// returning bare would strand it queued/running, blocking every future
		// StartBackfill for the connection and never surfacing as failed.
		return true, false, 0, errors.Join(err, r.failBackfill(ctx, backfillID, err))
	}
	if _, ok := r.readerOf(c, until, source); !ok {
		return true, false, 0, errors.Join(ErrBackfillUnsupported, r.failBackfill(ctx, backfillID, ErrBackfillUnsupported))
	}
	runCtx, err := r.runContext(ctx, name, grantedBy, connID)
	if err != nil {
		return true, false, 0, errors.Join(err, r.failBackfill(ctx, backfillID, err))
	}
	runCtx = withMailboxConnection(runCtx, connID, generation)
	c, auth, err := r.runCredential(runCtx, c, grantedBy, credentialRef, authBytes)
	if err != nil {
		return true, false, 0, errors.Join(err, r.failBackfill(ctx, backfillID, err))
	}
	readPage, ok := r.readerOf(c, until, source)
	if !ok {
		return true, false, 0, errors.Join(ErrBackfillUnsupported, r.failBackfill(ctx, backfillID, ErrBackfillUnsupported))
	}

	runCtx, pageToken, err := pageStart(runCtx, cursor, folders)
	if err != nil {
		return true, false, 0, errors.Join(err, r.failBackfill(ctx, backfillID, err))
	}

	// The page's live message tally, mirrored into the run's inflight_* columns
	// as the page walks so the activation view moves per message. The
	// counterparties the Sink mints are NOT part of this: each one is counted
	// onto the run as it is created, so no page-end write can lose or repeat a
	// batch of them.
	// The own-domain set is registered before this page is pulled, exactly as
	// SyncOnce does it. A backfill is the OTHER path into the writer, and it
	// carries the largest batch the system ever ingests — a months-deep history
	// pulled before the set exists would store every colleague thread in it,
	// permanently, since the gate never re-runs over stored rows.
	if err := r.seedOwnDomainFromAccount(runCtx, c, auth); err != nil {
		return true, false, 0, errors.Join(err, r.failBackfill(ctx, backfillID, err))
	}

	pageCtx, progress := withPageProgress(capturemetrics.ForProvider(runCtx, name), r, backfillID, generation)
	if ids := backfillStalled(cursor); len(ids) > 0 {
		pageCtx = connector.WithBackfillSkip(pageCtx, ids...)
	}
	res, pageErr := readPage(pageCtx, auth, after, pageToken, r.sink)
	capturemetrics.ObservePage(pageCtx, pageErr)
	if pageErr != nil {
		if pageToken != "" && classifySyncError(pageErr) == classHistoryGone {
			return r.restartWindowWalk(ctx, backfillID, pageErr)
		}
		return r.recordPageFault(ctx, backfillID, pageErr)
	}
	done, completed, err = r.commitBackfillPage(ctx, backfillID, generation, progress.uncommitted(res))
	return done, completed, 0, err
}

// recordPageFault decides what a failed page means for the run. A rate limit,
// an unreachable provider or an internal fault is retried: the run keeps its
// committed token, counts the failure, and the caller comes back after the
// ladder's delay — a mailbox import that spans hours must survive the outages
// that span minutes. An internal fault is retried too because the connector
// already walks past a message the capture refuses (BackfillPageResult.Failed);
// what still fails a whole page is a run of them, and that is usually the
// database coming back. Every other class is a fault no delay repairs (a
// rejected credential needs its human, a vanished history needs a fresh
// window), so the run ends and the class says why.
//
// The cap is the honest end of the ladder: a provider still refusing after
// backfillMaxConsecutiveFailures consecutive pages is not going to relent
// because we asked once more.
//
// done answers the run's fate on its own, independent of err: every arm that
// ends the run reports done=true, and only the arm that leaves the run LIVE for
// a later retry reports done=false with the delay to wait. A caller consulting
// done without err must never page a run that has already ended.
func (r *Registry) recordPageFault(ctx context.Context, backfillID ids.UUID, cause error) (done, completed bool, retryAfter time.Duration, err error) {
	class := classifySyncError(cause)
	if !retriesPage(class) || errors.Is(cause, connector.ErrSourceRefused) {
		return true, false, 0, errors.Join(cause, r.failBackfill(ctx, backfillID, cause))
	}
	failures, live, countErr := r.countBackfillFailure(ctx, backfillID, class, cause)
	if countErr != nil {
		if errors.Is(countErr, apperrors.ErrConflict) {
			return true, false, 0, errors.Join(cause, countErr)
		}
		// A rolled-back successor leaves this execution retryable; admission recovery also repairs it.
		return false, false, backfillRetryDelay(max(1, failures), cause), errors.Join(cause, countErr)
	}

	if !live {
		// The run reached a terminal state under us (a cancel, most likely).
		// There is nothing left to retry and nothing left to fail.
		return true, false, 0, cause
	}
	if failures >= backfillMaxConsecutiveFailures {
		return true, false, 0, errors.Join(cause, r.failBackfill(ctx, backfillID, cause))
	}
	return false, false, backfillRetryDelay(failures, cause), cause
}

// retriesPage says which fault classes leave a run live for another try.
func retriesPage(class errorClass) bool {
	return class == classRateLimited || class == classUnreachable || class == classInternal
}

// restartWindowWalk answers a page token the provider no longer accepts by
// walking the window again from its first page. Captured messages dedupe, so
// nothing is stored twice. The message counts start again with the walk —
// they measure progress through the window, and the second walk passes the
// same messages again — while the contacts and companies the run created stay
// counted, because they exist.
//
// It counts as a failure on the ladder, and a run without a token never comes
// here, so a provider refusing the first page too ends the run normally. It
// happens once per run (window_restarts): a provider that rejects the token
// again after a fresh walk is not answered by walking forever, and the run
// ends on history_gone for its human to decide.
func (r *Registry) restartWindowWalk(ctx context.Context, backfillID ids.UUID, cause error) (done, completed bool, retryAfter time.Duration, err error) {
	writeCtx, cancel := detachedWrite(ctx)
	defer cancel()
	var restarted bool
	err = r.db.Tx(writeCtx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(writeCtx, `
			UPDATE capture_backfill
			   SET cursor = NULL, scanned = 0, captured = 0, skipped = 0, failed = 0,
			       consecutive_failures = consecutive_failures + 1, last_error_class = $2,
			       window_restarts = window_restarts + 1`+resetInflightProgress+`
			 WHERE id = $1 AND status = 'running' AND window_restarts < $3`,
			backfillID, string(classHistoryGone), maxWindowRestarts)
		restarted = tag.RowsAffected() > 0
		if err != nil {
			return err
		}
		if restarted {
			return rescheduleBackfillTx(writeCtx, tx, backfillID, time.Second)
		}
		return nil
	})
	if err != nil || !restarted {
		// Either the write failed, or this run already walked its window again
		// once (or ended under us — failBackfill then matches nothing).
		return true, false, 0, errors.Join(cause, err, r.failBackfill(ctx, backfillID, cause))
	}
	markBackfillScheduled(ctx)
	return false, false, time.Second, cause
}

// Failure accounting preserves the latest checkpoint. The detached context can
// still schedule a retry after the provider's own context has ended.
func (r *Registry) countBackfillFailure(ctx context.Context, backfillID ids.UUID, class errorClass, cause error) (failures int, live bool, err error) {
	countCtx, cancel := detachedWrite(ctx)
	defer cancel()
	err = r.db.Tx(countCtx, func(tx pgx.Tx) error {
		scanErr := tx.QueryRow(countCtx, `
			UPDATE capture_backfill
			SET consecutive_failures = consecutive_failures + 1, last_error_class = $2, backoff_is_mailbox_scoped = $3,
			    cursor = `+stallCursorSQL+resetInflightProgress+`
			WHERE id = $1 AND status = 'running'
			RETURNING consecutive_failures`, backfillID, string(class), mailboxScopedBackoff(cause), faultedMessage(cause)).Scan(&failures)
		if errors.Is(scanErr, pgx.ErrNoRows) {
			return nil
		}
		if scanErr != nil {
			return scanErr
		}
		live = true
		if failures < backfillMaxConsecutiveFailures {
			return rescheduleBackfillTx(countCtx, tx, backfillID, backfillRetryDelay(failures, cause))
		}
		return nil
	})
	if err == nil && live && failures < backfillMaxConsecutiveFailures {
		markBackfillScheduled(ctx)
	}
	return failures, live, err
}

// backfillMessageStrikes is how many consecutive attempts may fail on the same
// message before the next attempt walks past it.
const backfillMessageStrikes = 3

// stallCursorSQL keeps every message the page failed on, with its strike
// count, in the cursor beside the page token. It survives retries and a
// resume, and the commit's new cursor drops it. $4 is the message id the
// failed page named, or "": a failure naming none leaves the counts as they are.
const stallCursorSQL = `CASE WHEN $4::text = '' THEN cursor
	ELSE COALESCE(cursor, '{}'::jsonb) || jsonb_build_object('stalls',
	  COALESCE(cursor->'stalls', '{}'::jsonb) || jsonb_build_object($4::text,
	    COALESCE((cursor->'stalls'->>$4::text)::int, 0) + 1)) END`

// faultedMessage is the message id a page failure names, or "".
func faultedMessage(cause error) string {
	if mf, ok := errors.AsType[*connector.MessageFaultError](cause); ok {
		return mf.ID
	}
	return ""
}

// backfillStalled reads the messages that failed enough attempts of this page
// to be walked past, in a stable order. An unreadable cursor reads as none.
// backfillPageCursor fails the run on it already.
func backfillStalled(cursor []byte) []string {
	var c struct {
		Stalls map[string]int `json:"stalls"`
	}
	if json.Unmarshal(cursor, &c) != nil {
		return nil
	}
	var ids []string
	for id, n := range c.Stalls {
		if n >= backfillMessageStrikes {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

// backfillRetryDelay is the transient ladder, with the provider's own
// Retry-After honoured whenever it asks for longer: coming back earlier than a
// rate limiter told us to only spends the next refusal.
//
// A rate limit climbs a SHORT ladder of its own. It is the provider pacing a
// mailbox for seconds or minutes, and the long ladder's minutes-to-hours steps
// turned a long import that kept meeting it into one that mostly waited. The
// provider's own wait still wins when it names a longer one.
func backfillRetryDelay(failures int, cause error) time.Duration {
	delay := backoffDelay(failures)
	if errors.Is(cause, connector.ErrRateLimited) {
		delay = backoff.Jittered(failures, backfillRateBackoffBase, backfillRateBackoffCap)
	}
	var limited *connector.RateLimitedError
	if errors.As(cause, &limited) && limited.RetryAfter > delay {
		return limited.RetryAfter
	}
	return delay
}

// maxWindowRestarts is how often one run may walk its window again after the
// provider rejected its page token.
const maxWindowRestarts = 1

// backfillRateBackoffBase..backfillRateBackoffCap bound the rate-limit ladder:
// ten consecutive limited pages, the give-up cap, span about an hour and a half.
const (
	backfillRateBackoffBase = 10 * time.Second
	backfillRateBackoffCap  = 30 * time.Minute
)

// WithBackfillPageDelay sets the wait between a committed page and the next
// one. The admission slot already keeps an import from crowding out another,
// so the default is none: a page that finished starts the next at once. A
// longer wait trades import speed for load on the database and the worker.
func (r *Registry) WithBackfillPageDelay(d time.Duration) *Registry {
	r.backfillPageDelay = max(0, d)
	return r
}

// commitBackfillPage advances the cursor and remaining counters together.
// Creation credits already belong to their domain transactions.
func (r *Registry) commitBackfillPage(ctx context.Context, backfillID ids.UUID, generation int, res connector.BackfillPageResult) (done, completed bool, err error) {
	finishing := res.NextToken == ""
	var rowsAffected int64
	err = r.db.Tx(ctx, func(tx pgx.Tx) error {
		var cur []byte
		statusExpr := columnStatus
		terminal := ", backoff_is_mailbox_scoped = false"
		if finishing {
			statusExpr = "'done'"
			terminal = ", completed_at = now()" + clearBackfillAdmission
		} else {
			cur = []byte(fmt.Sprintf(`{"page_token":%q}`, res.NextToken))
		}
		// The settle below writes the connection. An owner's start locks it before
		// stopping a recovery, so the last page takes the same order.
		if finishing {
			if err := lockBackfillConnectionTx(ctx, tx, backfillID); err != nil {
				return err
			}
		}
		// A committed page clears the transient ladder, which is what makes the
		// cap measure CONSECUTIVE failure: an import that limps through a flaky
		// morning must not be ended by faults it already recovered from.
		tag, err := tx.Exec(ctx, `
			UPDATE capture_backfill
			SET cursor = $2, scanned = scanned + $3, captured = captured + $4, skipped = skipped + $5,
			    failed = failed + $7, consecutive_failures = 0`+resetInflightProgress+`,
			    status = `+statusExpr+terminal+`
			WHERE id = $1 AND status = 'running'
			  AND EXISTS (SELECT 1 FROM capture_connection c
			              WHERE c.id = capture_backfill.connection_id AND c.generation = $6)`,
			backfillID, cur, res.Scanned, res.Captured, res.Skipped, generation, res.Failed)
		if err != nil {
			return err
		}
		rowsAffected = tag.RowsAffected()
		if rowsAffected > 0 {
			if finishing {
				if err := settleUnreadPeriodTx(ctx, tx, backfillID); err != nil {
					return err
				}
				if err := reconcileBackfillCreationsTx(ctx, tx, backfillID); err != nil {
					return err
				}
				if err := queueFinishedHistoryFileTx(ctx, tx, backfillID); err != nil {
					return err
				}
				return retryWeatheredSyncTx(ctx, tx, backfillID)
			}
			return rescheduleBackfillTx(ctx, tx, backfillID, r.backfillPageDelay)
		}
		return cancelReboundBackfillTx(ctx, tx, backfillID)
	})
	if err != nil {
		return false, false, err
	}
	if !finishing && rowsAffected > 0 {
		markBackfillScheduled(ctx)
	}
	return finishing || rowsAffected == 0, finishing && rowsAffected == 1, nil
}

// terminalWriteTimeout bounds a detached write. Detached from the caller's
// cancellation, it needs a deadline of its own or a stalled database would hang
// the worker that is already shutting down.
const terminalWriteTimeout = 5 * time.Second

// detachedWrite carries a write that decides a run's fate past the death of the
// job that triggered it. The commonest reason a page fails is the job context
// dying — a River timeout or a worker shutdown — and on that context every
// write fails too, leaving the run stuck queued/running forever behind
// uq_capture_backfill_live: no worker pages it, and every future StartBackfill
// for the connection answers 409 with no way for the user to clear it.
func detachedWrite(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), terminalWriteTimeout)
}

// failBackfill records a terminal failure class on the run (detail goes to
// the job log); captured rows are retained. Ending the run is the one write
// that must outlive the job, so it is detached.
func (r *Registry) failBackfill(ctx context.Context, backfillID ids.UUID, cause error) error {
	class := classifySyncError(cause)
	failCtx, cancel := detachedWrite(ctx)
	defer cancel()
	return r.db.Tx(failCtx, func(tx pgx.Tx) error {
		if err := lockBackfillConnectionTx(failCtx, tx, backfillID); err != nil {
			return err
		}
		var noPage bool
		err := tx.QueryRow(failCtx, `
			UPDATE capture_backfill SET status = 'error', last_error_class = $2, completed_at = now()`+clearBackfillAdmission+resetInflightProgress+`
			WHERE id = $1 AND status = 'running' RETURNING cursor IS NULL`, backfillID, string(class)).Scan(&noPage)
		if errors.Is(err, pgx.ErrNoRows) || err == nil && !noPage {
			// Ended under us, or a page was kept: a start again continues it, so the file stays.
			return nil
		}
		if err != nil {
			return err
		}
		return queueFinishedHistoryFileTx(failCtx, tx, backfillID)
	})
}

// backfillPageCursor extracts the provider token from the stored cursor.
// An absent cursor is the window's first page; a NON-empty but unreadable
// one is an error, not a silent restart — re-paging from the top would
// inflate the run's counters, so the caller fails the run instead.
func backfillPageCursor(cursor []byte) (string, error) {
	if len(cursor) == 0 {
		return "", nil
	}
	var c struct {
		PageToken string `json:"page_token"`
	}
	if err := json.Unmarshal(cursor, &c); err != nil {
		return "", fmt.Errorf("capture: unreadable backfill cursor %q: %w", cursor, err)
	}
	return c.PageToken, nil
}

func cancelReboundBackfillTx(ctx context.Context, tx pgx.Tx, id ids.UUID) error {
	if err := lockBackfillConnectionTx(ctx, tx, id); err != nil {
		return err
	}
	args := []any{id}
	// A run already ended needs no second cancellation.
	tag, err := tx.Exec(ctx, `UPDATE capture_backfill SET status='cancelled', completed_at=now()`+clearBackfillAdmission+resetInflightProgress+` WHERE id=`+storekit.Placeholders(args)+` AND status IN ('queued','running')`, args...)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	return queueFinishedHistoryFileTx(ctx, tx, id)
}

// backfillFinished says whether a run's status leaves no page to pull.
func backfillFinished(status string) bool {
	return status == "cancelled" || status == "done" || status == "error"
}
