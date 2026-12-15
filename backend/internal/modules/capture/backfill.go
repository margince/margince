// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The bounded connect-time backfill (ADR-0063, CAP-DDL-4), as the user drives
// it: pick a window, preview the scope, and an explicit start creates ONE
// resumable run per connection; status is a single indexed row and cancel
// retains everything captured. The run pages backward on its own provider
// token — never sync_cursor, so backfill and incremental interleave without
// conflict — and backfillpager.go is what walks it.

package capture

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/settings"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// BackfillWindowMonths returns the supported history windows in reach order.
// The closed set bounds how much mail a user consents to read and pay for.
// The contract enums and database constraint are checked against this set by
// TestTheBackfillWindowSetIsOneSet; transport names derive from these months.
func BackfillWindowMonths() []int { return slices.Clone(backfillWindowMonths) }

var backfillWindowMonths = []int{3, 6, 12, 24, 36, 60, 84, 120}

var backfillWindows = windowSet(backfillWindowMonths)

func windowSet(months []int) map[int]bool {
	out := make(map[int]bool, len(months))
	for _, m := range months {
		out[m] = true
	}
	return out
}

// ErrWindowInvalid marks a window outside the offered set (422).
var ErrWindowInvalid = errors.New("capture: the backfill window is not in the offered set")

// ErrBackfillRunning marks a start while a run is live (409 backfill_running).
var ErrBackfillRunning = errors.New("capture: a backfill is already running for this connection")

// ErrWindowNarrowing marks a re-invoke with a smaller window than a prior
// run (widen-only; 409 window_narrowing).
var ErrWindowNarrowing = errors.New("capture: the backfill window can only widen")

// ErrBackfillUnsupported marks a provider whose connector cannot enumerate
// backward from a date (not a Backfiller).
var ErrBackfillUnsupported = errors.New("capture: this provider does not support backfill")

// supportsBackfill reports whether a connector can import older mail. The
// connection list offers an import on it and the backfill paths refuse on it.
//
//nolint:ireturn // Backfiller is the connector port's own seam; each provider is a different struct behind it.
func supportsBackfill(c connector.Connector) (connector.Backfiller, bool) {
	bf, ok := c.(connector.Backfiller)
	return bf, ok
}

// canBackfill answers false for a connector this role did not compile in: it
// cannot page anything here either.
func (r *Registry) canBackfill(provider string) bool {
	c, err := r.connector(provider)
	if err != nil {
		return false
	}
	_, ok := supportsBackfill(c)
	return ok
}

// BackfillRun is the CAP-DDL-4 row — the single-row activation read.
type BackfillRun struct {
	ID           ids.UUID
	ConnectionID ids.UUID
	WindowMonths int
	AfterDate    time.Time
	Status       string
	Cursor       []byte
	Estimate     *int
	// EstimateIsFloor says Estimate is a LOWER BOUND rather than a total —
	// the provider stopped counting at its cap. Persisted with the run
	// because the progress denominator is read back long after the preview
	// that produced it, and a bar dividing by a floor overruns silently.
	EstimateIsFloor bool
	Scanned         int
	Captured        int
	Skipped         int
	// Failed counts messages the run could not capture and walked past.
	Failed      int
	Contacts    int
	Companies   int
	StartedAt   *time.Time
	CompletedAt *time.Time
	UpdatedAt   time.Time
	ErrorClass  *string
	// Resumable says a new start continues this run from where it stopped
	// rather than reading the window again from the top: it ended on an error
	// and still holds the page it stopped at.
	Resumable bool
	// WindowRestarts counts walks begun again after the provider refused the
	// saved page token; the message counts start from zero each time.
	WindowRestarts int
	// RetryAttempts is the run's consecutive failed pages, zero once one lands.
	RetryAttempts int
	// FileName is the stored file a file import reads, nil for a provider window.
	FileName *string
	// FileRef and FolderIDs say which stored file and folders a file import reads,
	// so a failed one can start again without a new upload.
	FileRef   *string
	FolderIDs []string
}

// connectionForUser resolves the calling user's live connection mailbox names.
func (r *Registry) connectionForUser(ctx context.Context, tx pgx.Tx, mailbox Mailbox, userID ids.UserID) (ids.UUID, error) {
	rows, err := tx.Query(ctx, `
		SELECT id FROM capture_connection
		WHERE provider = $1 AND user_id = $2 AND status IN ('connected','error')
		  AND ($3::uuid IS NULL OR id = $3)`,
		mailbox.Provider, userID, mailboxIDArg(mailbox))
	if err != nil {
		return ids.Nil, err
	}
	live, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	switch {
	case err != nil:
		return ids.Nil, err
	case len(live) == 0:
		return ids.Nil, apperrors.ErrNotFound
	case len(live) > 1:
		return ids.Nil, ErrMailboxAmbiguous
	}
	return live[0], nil
}

// BackfillPreview binds the provider's count to the date it actually queried.
type BackfillPreview struct {
	connector.BackfillEstimate
	AfterDate    time.Time
	InternalMail *InternalMailHistoryPreview
}

// EstimateBackfill previews a window's scope: the provider-side message count
// newer than the window boundary. The consent number (preview before spend,
// ADR-0020). Pricing the projected spend is the estimator's job now (ADR-0068),
// so this returns the raw message count only.
func (r *Registry) EstimateBackfill(ctx context.Context, mailbox Mailbox, userID ids.UserID, windowMonths int) (BackfillPreview, error) {
	if !r.admitsWindow(windowMonths) {
		return BackfillPreview{}, fmt.Errorf("%w: %d months (this installation offers %v)",
			ErrWindowInvalid, windowMonths, r.OfferedBackfillWindows())
	}
	// Before the credential is unsealed or the provider asked: a member who
	// may not capture is shown no count of a mailbox they cannot import.
	if err := r.requireCapturingMember(ctx, userID); err != nil {
		return BackfillPreview{}, err
	}
	var connID ids.UUID
	err := r.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		connID, err = r.connectionForUser(ctx, tx, mailbox, userID)
		return err
	})
	if err != nil {
		return BackfillPreview{}, err
	}
	preview, err := r.estimateConnection(ctx, connID, windowMonths)
	if err != nil {
		return BackfillPreview{}, err
	}
	preview.InternalMail, err = r.internalMailHistoryPreview(ctx, connID, userID, windowMonths, preview.AfterDate)
	return preview, err
}

// estimateConnection asks the connection's provider how many messages the
// window holds. It serves a member's mailbox and a shared one alike, and counts
// a shared mailbox through the reader its import pages with.
func (r *Registry) estimateConnection(ctx context.Context, connID ids.UUID, windowMonths int) (BackfillPreview, error) {
	var name string
	var shared bool
	var credentialRef *string
	var authBytes []byte
	err := r.db.Tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT provider, user_id IS NULL, credential_ref, auth FROM capture_connection WHERE id = $1`, connID).
			Scan(&name, &shared, &credentialRef, &authBytes)
	})
	if err != nil {
		return BackfillPreview{}, err
	}
	c, err := r.connector(name)
	if err != nil {
		return BackfillPreview{}, err
	}
	auth, err := r.resolveCredential(ctx, credentialRef, authBytes)
	if err != nil {
		return BackfillPreview{}, err
	}
	if reader, ok := c.(connector.SharedMailboxReader); ok && shared {
		if c, auth, err = reader.OpenShared(auth); err != nil {
			return BackfillPreview{}, err
		}
	}
	bf, ok := supportsBackfill(c)
	if !ok {
		return BackfillPreview{}, ErrBackfillUnsupported
	}
	after := r.now().AddDate(0, -windowMonths, 0)
	estimate, err := bf.EstimateBackfill(ctx, auth, after)
	if err != nil {
		return BackfillPreview{}, err
	}
	return BackfillPreview{BackfillEstimate: estimate, AfterDate: after}, nil
}

// EnqueueBackfill schedules the worker job that will page a run. It runs
// INSIDE the run's own transaction, which is the whole point: the row and the
// job that claims it commit together, so a queue that refuses the insert leaves
// nothing behind.
//
// It takes the run's id rather than closing over it because the id is minted by
// the INSERT the enqueue joins. The job's args type belongs to the composition
// layer — this module cannot see River — so the caller supplies the closure and
// this module owns only when it runs.
type EnqueueBackfill func(ctx context.Context, tx pgx.Tx, backfillID ids.UUID) error

// StartBackfill creates the run (widen-only versus any prior) and schedules it
// in the same transaction. The unique live-run index is the race guard — two
// concurrent starts resolve to one row and one ErrBackfillRunning.
//
// enqueue is required. A run with no job is not a run: uq_capture_backfill_live
// keeps the queued row forever, nothing pages it, and every later start for that
// connection answers 409 backfill_running.
//
// A start whose window an earlier run that ended on an error already covers
// CONTINUES that run (resumeFailedBackfillTx) instead of reading the mailbox
// again from the newest message. StartBackfillOver is the explicit fresh start.
func (r *Registry) StartBackfill(ctx context.Context, mailbox Mailbox, userID ids.UserID, windowMonths int, estimate connector.BackfillEstimate, enqueue EnqueueBackfill) (BackfillRun, error) {
	return r.openBackfill(ctx, mailbox, userID, windowMonths, estimate, enqueue, backfillStart{resume: true})
}

// StartBackfillOver starts a new run from the top of the window even where a
// failed run could be continued — the human's "start over".
func (r *Registry) StartBackfillOver(ctx context.Context, mailbox Mailbox, userID ids.UserID, windowMonths int, estimate connector.BackfillEstimate, enqueue EnqueueBackfill) (BackfillRun, error) {
	return r.openBackfill(ctx, mailbox, userID, windowMonths, estimate, enqueue, backfillStart{})
}

func (r *Registry) openBackfill(ctx context.Context, mailbox Mailbox, userID ids.UserID, windowMonths int, estimate connector.BackfillEstimate, enqueue EnqueueBackfill, options backfillStart) (BackfillRun, error) {
	if err := r.admitsBackfillStart(windowMonths, enqueue); err != nil {
		return BackfillRun{}, err
	}
	if err := r.requireCapturingMember(ctx, userID); err != nil {
		return BackfillRun{}, err
	}
	var run BackfillRun
	err := r.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		run, err = r.openBackfillTx(ctx, tx, mailbox, userID, windowMonths, estimate, enqueue, options)
		return err
	})
	return run, err
}

// admitsBackfillStart is what every start asks before it touches a row. The
// estimate asks the window too, but a client may skip the estimate.
func (r *Registry) admitsBackfillStart(windowMonths int, enqueue EnqueueBackfill) error {
	if !r.admitsWindow(windowMonths) {
		return fmt.Errorf("%w: %d months (this installation offers %v)",
			ErrWindowInvalid, windowMonths, r.OfferedBackfillWindows())
	}
	if enqueue == nil {
		return errors.New("capture: starting a backfill needs a scheduler — an unpaged run blocks its connection permanently")
	}
	return nil
}

func (r *Registry) openBackfillTx(ctx context.Context, tx pgx.Tx, mailbox Mailbox, userID ids.UserID, windowMonths int, estimate connector.BackfillEstimate, enqueue EnqueueBackfill, options backfillStart) (BackfillRun, error) {
	if options.internalMailToken != "" {
		if err := settings.ShareLockForDecision(ctx, tx, internalMailPolicyKey); err != nil {
			return BackfillRun{}, err
		}
	}
	connID, err := r.connectionForUser(ctx, tx, mailbox, userID)
	if err != nil {
		return BackfillRun{}, err
	}
	return r.openConnectionBackfillTx(ctx, tx, connID, userID, windowMonths, estimate, enqueue, options)
}

// openConnectionBackfillTx opens a run on one connection. userID is the seat an
// internal-mail history import is authorized for; a shared mailbox has none.
func (r *Registry) openConnectionBackfillTx(ctx context.Context, tx pgx.Tx, connID ids.UUID, userID ids.UserID, windowMonths int, estimate connector.BackfillEstimate, enqueue EnqueueBackfill, options backfillStart) (BackfillRun, error) {
	var run BackfillRun
	// New runs and sync-triggered continuations serialize on the connection.
	// Both paths must preserve one live run per connection.
	if err := lockConnectionTx(ctx, tx, connID); err != nil {
		return run, err
	}
	if err := cancelLiveRecoveryTx(ctx, tx, connID); err != nil {
		return run, err
	}
	// Only the current account binding's history bounds this import.
	widest, err := widestWindowTx(ctx, tx, connID)
	if err != nil {
		return run, err
	}
	resumed, err := resumeOrNil(ctx, tx, options, connID, windowMonths, widest, enqueue)
	if err != nil {
		return run, err
	}
	if resumed != nil {
		run = *resumed
		return run, nil
	}
	after := r.now().AddDate(0, -windowMonths, 0)
	var history *internalMailHistoryAuthorization
	if options.internalMailToken != "" {
		history, err = authorizeInternalMailHistoryTx(ctx, tx, connID, userID, windowMonths, options.internalMailToken, after)
		if err != nil {
			return run, err
		}
	}
	run.ConnectionID, run.WindowMonths, run.AfterDate, run.Status = connID, windowMonths, after, "queued"
	err = insertBackfillRunTx(ctx, tx, &run, estimate, history)
	if err != nil {
		return run, err
	}
	if err := enqueue(ctx, tx, run.ID); err != nil {
		return run, fmt.Errorf("capture: scheduling the backfill: %w", err)
	}
	// The connection audit keeps the previous and next reach after individual runs expire.
	// A failed schedule must leave neither a run nor an import audit.
	if err := auditOpenedBackfillTx(ctx, tx, run, history, widest, options.shared); err != nil {
		return run, err
	}

	if estimate.Messages > 0 {
		messages := estimate.Messages
		run.Estimate = &messages
		run.EstimateIsFloor = estimate.Floor
	}
	return run, nil
}

// BackfillStatus reads the latest run for the user's connection — the
// activation view's single-row read. No run at all is (nil, nil): the
// contract's state "none".
func (r *Registry) BackfillStatus(ctx context.Context, mailbox Mailbox, userID ids.UserID) (*BackfillRun, error) {
	var run *BackfillRun
	err := r.db.Tx(ctx, func(tx pgx.Tx) error {
		connID, err := r.connectionForUser(ctx, tx, mailbox, userID)
		if err != nil {
			return err
		}
		run, err = latestBackfill(ctx, tx, connID)
		return err
	})
	return run, err
}

// latestBackfill reads one connection's newest backfill run within the
// caller's transaction; no run at all is (nil, nil) — the contract's state
// "none". The connection-list read shares this with BackfillStatus so the
// two surfaces cannot drift.
//
// The MESSAGE counters it returns are the committed columns plus the running
// page's live tally (backfillprogress.go), which is what makes progress visible
// during a page rather than only between pages; the two can never double-count,
// because a page's inflight_* columns are cleared by the same statement that
// folds its work into the committed ones. The counterparty counters need no
// such sum: each creation is counted straight into its committed column.
func latestBackfill(ctx context.Context, tx pgx.Tx, connID ids.UUID) (*BackfillRun, error) {
	row := tx.QueryRow(ctx, `
		SELECT b.id, b.connection_id, COALESCE(b.window_months, 0), b.after_date, b.status, b.cursor, b.total_estimate, b.total_estimate_is_floor,
		       b.scanned + b.inflight_scanned, b.captured + b.inflight_captured, b.skipped + b.inflight_skipped,
		       b.failed, b.contacts_created, b.companies_created,
		       b.started_at, b.completed_at, b.updated_at, b.last_error_class,
		       `+resumableRunPredicate+`, b.window_restarts, b.consecutive_failures, b.source->>'name',
		       regexp_replace(b.source->>'file', '^.*/|\.pst$', '', 'g'),
		       ARRAY(SELECT jsonb_array_elements_text(b.source->'folders'))
		FROM capture_backfill b JOIN capture_connection c ON c.id = b.connection_id
		WHERE b.connection_id = $1 AND b.`+chosenWindowRun+`
		ORDER BY b.created_at DESC LIMIT 1`, connID)
	var b BackfillRun
	err := row.Scan(&b.ID, &b.ConnectionID, &b.WindowMonths, &b.AfterDate, &b.Status, &b.Cursor, &b.Estimate, &b.EstimateIsFloor,
		&b.Scanned, &b.Captured, &b.Skipped, &b.Failed, &b.Contacts, &b.Companies,
		&b.StartedAt, &b.CompletedAt, &b.UpdatedAt, &b.ErrorClass, &b.Resumable,
		&b.WindowRestarts, &b.RetryAttempts, &b.FileName, &b.FileRef, &b.FolderIDs)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // absence IS the answer: the contract's state "none", not an error
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}

// CancelBackfill stops a live run; captured rows are retained (real
// history). No live run → apperrors.ErrConflict (409 not_running).
func (r *Registry) CancelBackfill(ctx context.Context, mailbox Mailbox, userID ids.UserID) (*BackfillRun, error) {
	err := r.db.Tx(ctx, func(tx pgx.Tx) error {
		connID, err := r.connectionForUser(ctx, tx, mailbox, userID)
		if err != nil {
			return err
		}
		return cancelLiveBackfillsTx(ctx, tx, connID)
	})
	if err != nil {
		return nil, err
	}
	return r.BackfillStatus(ctx, mailbox, userID)
}

// cancelLiveBackfillsTx cancels the connection's live runs and queues each one's file.
func cancelLiveBackfillsTx(ctx context.Context, tx pgx.Tx, connID ids.UUID) error {
	// The start path takes this lock before it declares the file key; keep that order.
	if err := lockConnectionTx(ctx, tx, connID); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `
		UPDATE capture_backfill SET status = 'cancelled', completed_at = now()`+clearBackfillAdmission+resetInflightProgress+`
		WHERE connection_id = $1 AND status IN ('queued','running') AND `+chosenWindowRun+` RETURNING id`, connID)
	if err != nil {
		return err
	}
	cancelled, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return err
	}
	if len(cancelled) == 0 {
		return fmt.Errorf("there is no running history import to cancel: %w", apperrors.ErrConflict)
	}
	for _, id := range cancelled {
		if err := queueFinishedHistoryFileTx(ctx, tx, id); err != nil {
			return err
		}
	}
	return nil
}

// LiveBackfills answers the runs this workspace still owes work on: every row
// the live-run index counts, which is queued or running.
//
// It exists for the nightly reconcile (ADR-0063), and the shape of the problem
// is why. A backfill's paging job is inserted with ONE attempt — the row owns
// the outcome, so a River retry would re-page a run the engine already ended —
// and the run is protected by a unique index over (connection_id) WHERE status
// IN ('queued', 'running'). Those two together are the trap: if that single
// attempt is lost to something the engine never sees — a worker killed
// mid-page, a rescue, a queue that dropped it — the row stays live with no job
// behind it, and the index then refuses every future StartBackfill for that
// connection. The import stops, and the only symptom is a contact who cannot
// start one.
//
// A run's own give-up cap is NOT consulted here. A stranded run has recorded no
// failure — nothing failed, something disappeared — so the cap has nothing to
// say about it; what decides whether a re-enqueued run keeps going is the
// engine, on the next page it actually runs.
func (r *Registry) LiveBackfills(ctx context.Context) ([]ids.UUID, error) {
	var ids0 []ids.UUID
	err := r.db.Tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id FROM capture_backfill
			 WHERE status IN ('queued', 'running')
			 ORDER BY created_at`)
		if err != nil {
			return fmt.Errorf("capture: reading the live backfills: %w", err)
		}
		defer rows.Close()
		ids0, err = pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
		return err
	})
	return ids0, err
}

// widestWindowTx answers the widest window any run on this connection imported
// for the account it holds now, or nil when none has.
//
// The runs it consults stop at the connection's last account rebind: a mailbox
// connected today has imported nothing, and holding it to the previous
// account's window leaves its human no way to import it at all short of a year
// of a mailbox they just connected. A connection that never changed account
// (account_bound_at IS NULL) consults every run.
func widestWindowTx(ctx context.Context, tx pgx.Tx, connID ids.UUID) (*int, error) {
	var widest *int
	err := tx.QueryRow(ctx, `
		SELECT max(b.window_months)
		FROM capture_backfill b JOIN capture_connection c ON c.id = b.connection_id
		WHERE b.connection_id = $1
		  AND `+backfillMatchesAccount, connID).Scan(&widest)
	return widest, err
}
