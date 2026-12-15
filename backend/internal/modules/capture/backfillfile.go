// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// A history import that reads a stored file instead of a provider window. It
// is a normal run on the connection: the same live-run index, pager, cursor,
// progress, cancel and resume. It differs in two ways. It has no window, so it
// never widens or narrows the window the owner chose. It never settles the
// connection's unread period, because a file says nothing about what a sync
// skipped.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// FilePager reads one page of a file run. after is the oldest mail the run may
// keep. source is the run's stored source. token is the page token the pager
// itself returned last.
type FilePager func(ctx context.Context, auth connector.Auth, source json.RawMessage, after time.Time, token string, sink connector.Sink) (connector.BackfillPageResult, error)

// WithFilePager wires the reader of file imports. Without it a file run ends
// on ErrBackfillUnsupported.
func (r *Registry) WithFilePager(p FilePager) *Registry {
	r.filePager = p
	return r
}

// readerOf is how a run reads a page: a file run through the file pager, any
// other through readerFor.
func (r *Registry) readerOf(c connector.Connector, until *time.Time, source []byte) (backfillReader, bool) {
	if source == nil {
		return readerFor(c, until)
	}
	if r.filePager == nil {
		return nil, false
	}
	return func(ctx context.Context, auth connector.Auth, after time.Time, token string, sink connector.Sink) (connector.BackfillPageResult, error) {
		return r.filePager(ctx, auth, source, after, token, sink)
	}, true
}

// auditHistoryFile names a file import on the connection's trail.
const auditHistoryFile = "history_file_import"

// StartFileBackfill opens a run over a stored file and schedules it in the
// same transaction. A run of the same source that ended on an error and kept
// its page is continued instead. That is what a start again means for a file
// of thousands of messages.
//
// stored runs under the member's file lock. It says whether the file is still
// there, because a replace that won the lock first has removed it.
func (r *Registry) StartFileBackfill(ctx context.Context, mailbox Mailbox, userID ids.UserID, source json.RawMessage, estimate connector.BackfillEstimate, stored func(context.Context) error, enqueue EnqueueBackfill) (BackfillRun, error) {
	if err := r.requireCapturingMember(ctx, userID); err != nil {
		return BackfillRun{}, err
	}
	return r.startFile(ctx, userID, false, func(tx pgx.Tx) (ids.UUID, error) {
		return r.connectionForUser(ctx, tx, mailbox, userID)
	}, source, estimate, stored, enqueue)
}

// StartSharedFileBackfill opens a file run on a shared mailbox, which has no
// seat behind it. Only an admin may.
func (r *Registry) StartSharedFileBackfill(ctx context.Context, id ids.UUID, admin ids.UserID, source json.RawMessage, estimate connector.BackfillEstimate, stored func(context.Context) error, enqueue EnqueueBackfill) (BackfillRun, error) {
	if _, err := RequireSharedMailboxAdmin(ctx); err != nil {
		return BackfillRun{}, err
	}
	return r.startFile(ctx, admin, true, func(tx pgx.Tx) (ids.UUID, error) {
		return liveSharedConnectionTx(ctx, tx, id)
	}, source, estimate, stored, enqueue)
}

func (r *Registry) startFile(ctx context.Context, owner ids.UserID, shared bool, resolve func(pgx.Tx) (ids.UUID, error), source json.RawMessage, estimate connector.BackfillEstimate, stored func(context.Context) error, enqueue EnqueueBackfill) (BackfillRun, error) {
	if enqueue == nil {
		return BackfillRun{}, errors.New("capture: starting a file import needs a scheduler — an unpaged run blocks its connection permanently")
	}
	// A file reaches back no further than the widest window this installation
	// offers. A cap on history holds for a file as for a provider.
	offered := r.OfferedBackfillWindows()
	if len(offered) == 0 {
		return BackfillRun{}, fmt.Errorf("%w: this installation offers no history window", ErrWindowInvalid)
	}
	reach := r.now().AddDate(0, -offered[len(offered)-1], 0)
	var run BackfillRun
	err := r.db.Tx(ctx, func(tx pgx.Tx) error {
		if err := lockMemberFileTx(ctx, tx, owner); err != nil {
			return err
		}
		if err := stored(ctx); err != nil {
			return err
		}
		connID, err := resolve(tx)
		if err != nil {
			return err
		}
		if err := lockConnectionTx(ctx, tx, connID); err != nil {
			return err
		}
		// After the connection lock, the order the final page commit takes.
		if err := adoptHistoryFileTx(ctx, tx, source); err != nil {
			return err
		}
		if err := cancelLiveRecoveryTx(ctx, tx, connID); err != nil {
			return err
		}
		run, err = r.openFileRunTx(ctx, tx, connID, source, estimate, reach)
		if err != nil {
			return err
		}
		setFileSource(&run, source)
		if err := enqueue(ctx, tx, run.ID); err != nil {
			return fmt.Errorf("capture: scheduling the file import: %w", err)
		}
		return auditBackfillTx(ctx, tx, shared, connID, map[string]any{auditHistoryFile: nil},
			map[string]any{auditHistoryFile: map[string]any{"backfill_id": run.ID.String()}})
	})
	return run, err
}

func (r *Registry) openFileRunTx(ctx context.Context, tx pgx.Tx, connID ids.UUID, source json.RawMessage, estimate connector.BackfillEstimate, reach time.Time) (BackfillRun, error) {
	var run BackfillRun
	err := tx.QueryRow(ctx, `
		UPDATE capture_backfill
		   SET status = 'queued', completed_at = NULL, consecutive_failures = 0,
		       last_error_class = NULL`+clearBackfillAdmission+resetInflightProgress+`
		 WHERE id = (
		         SELECT b.id FROM capture_backfill b
		           JOIN capture_connection c ON c.id = b.connection_id
		          WHERE b.id = (SELECT id FROM capture_backfill WHERE connection_id = $1 AND `+chosenWindowRun+`
		                         ORDER BY created_at DESC, id DESC LIMIT 1)
		            AND b.source = $2::jsonb
		            AND `+resumableRunPredicate+`)
		RETURNING id, connection_id, after_date, status, cursor, total_estimate, total_estimate_is_floor,
		          scanned, captured, skipped, failed, contacts_created, companies_created, started_at, updated_at`,
		connID, []byte(source)).Scan(&run.ID, &run.ConnectionID, &run.AfterDate, &run.Status, &run.Cursor,
		&run.Estimate, &run.EstimateIsFloor, &run.Scanned, &run.Captured, &run.Skipped, &run.Failed,
		&run.Contacts, &run.Companies, &run.StartedAt, &run.UpdatedAt)
	switch {
	case err == nil:
		return run, nil
	case storekit.IsUniqueViolation(err):
		return run, ErrBackfillRunning
	case !errors.Is(err, pgx.ErrNoRows):
		return run, fmt.Errorf("capture: resuming the file import: %w", err)
	}
	return r.insertFileRunTx(ctx, tx, connID, source, estimate, reach)
}

func (r *Registry) insertFileRunTx(ctx context.Context, tx pgx.Tx, connID ids.UUID, source json.RawMessage, estimate connector.BackfillEstimate, reach time.Time) (BackfillRun, error) {
	run := BackfillRun{ConnectionID: connID, AfterDate: reach, Status: "queued"}
	if err := lockConnectionTx(ctx, tx, connID); err != nil {
		return run, err
	}
	createdAt, err := nextBackfillAccountTimeTx(ctx, tx, connID)
	if err != nil {
		return run, err
	}
	var total *int
	if estimate.Messages > 0 {
		total = &estimate.Messages
		run.Estimate = total
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO capture_backfill (connection_id, after_date, status, source, total_estimate, created_at, started_at)
		VALUES ($1, $2, 'queued', $3, $4, $5, now()) RETURNING id`,
		connID, run.AfterDate, []byte(source), total, createdAt).Scan(&run.ID)
	if storekit.IsUniqueViolation(err) {
		return run, ErrBackfillRunning
	}
	return run, err
}

// setFileSource copies what a file run's source carries onto the run.
// The start then answers with the same file name, reference and folders.
// A later status read returns them from the same place.
func setFileSource(run *BackfillRun, source json.RawMessage) {
	var s struct {
		File    string   `json:"file"`
		Name    string   `json:"name"`
		Folders []uint64 `json:"folders"`
	}
	if json.Unmarshal(source, &s) != nil {
		return
	}
	if s.Name != "" {
		run.FileName = &s.Name
	}
	ref := strings.TrimSuffix(path.Base(s.File), ".pst")
	if s.File != "" {
		run.FileRef = &ref
	}
	run.FolderIDs = make([]string, len(s.Folders))
	for i, f := range s.Folders {
		run.FolderIDs[i] = strconv.FormatUint(f, 10)
	}
}

// FileSeat is what a member needs to store a file for their import: the
// workspace its key lives under.
type FileSeat struct{ Workspace ids.UUID }

// lockMemberFileTx serializes a start on the member's file with a replace of
// it. A run is then either visible to the replace or finds the file gone.
func lockMemberFileTx(ctx context.Context, tx pgx.Tx, userID ids.UserID) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "capture:history-file:"+userID.String()); err != nil {
		return fmt.Errorf("capture: locking the member's data file: %w", err)
	}
	return nil
}

// SeatForFileImport answers whether the member may import a file into the
// mailbox now, before anything is stored. It asks what a start asks, so a
// refusal comes ahead of a long upload. It refuses while a run is live,
// because that run may be reading the file an upload would replace. The file is
// the member's, not the mailbox's, so a file run on any of their mailboxes
// refuses it too. A shared mailbox's file run has no owner, so it refuses all.
func (r *Registry) SeatForFileImport(ctx context.Context, mailbox Mailbox, userID ids.UserID) (FileSeat, error) {
	return r.fileSeat(ctx, mailbox, userID, nil)
}

// ReplaceSharedFile is ReplaceFile for an admin's file on a shared mailbox.
func (r *Registry) ReplaceSharedFile(ctx context.Context, id ids.UUID, admin ids.UserID, wipe func(context.Context) error) error {
	if _, err := RequireSharedMailboxAdmin(ctx); err != nil {
		return err
	}
	_, err := r.seatFor(ctx, admin, func(tx pgx.Tx) (ids.UUID, error) {
		return liveSharedConnectionTx(ctx, tx, id)
	}, wipe)
	return err
}

// ReplaceFile runs wipe, which removes the member's stored file, only while
// no run is live, and holds the member's file lock for that long. A start
// waits for the lock and then finds the file gone, so no run can accept a
// file that is being replaced.
func (r *Registry) ReplaceFile(ctx context.Context, mailbox Mailbox, userID ids.UserID, wipe func(context.Context) error) error {
	_, err := r.fileSeat(ctx, mailbox, userID, wipe)
	return err
}

// fileSeat refuses while a run is live, because that run may be reading the
// file an upload would replace. The file is the member's, not the mailbox's, so
// a file run on any of their mailboxes refuses it too. With wipe it also
// holds the member's file lock and runs wipe before it lets go.
func (r *Registry) fileSeat(ctx context.Context, mailbox Mailbox, userID ids.UserID, wipe func(context.Context) error) (FileSeat, error) {
	if err := r.requireCapturingMember(ctx, userID); err != nil {
		return FileSeat{}, err
	}
	return r.seatFor(ctx, userID, func(tx pgx.Tx) (ids.UUID, error) {
		return r.connectionForUser(ctx, tx, mailbox, userID)
	}, wipe)
}

// SeatForSharedFileImport is the seat of an admin importing a file into a
// shared mailbox. The stored file is the admin's, as a member's is.
func (r *Registry) SeatForSharedFileImport(ctx context.Context, id ids.UUID, admin ids.UserID) (FileSeat, error) {
	if _, err := RequireSharedMailboxAdmin(ctx); err != nil {
		return FileSeat{}, err
	}
	return r.seatFor(ctx, admin, func(tx pgx.Tx) (ids.UUID, error) {
		return liveSharedConnectionTx(ctx, tx, id)
	}, nil)
}

// seatFor refuses while a run is live. With wipe it also holds the member's
// file lock and runs wipe before it lets go.
func (r *Registry) seatFor(ctx context.Context, userID ids.UserID, resolve func(pgx.Tx) (ids.UUID, error), wipe func(context.Context) error) (FileSeat, error) {
	var seat FileSeat
	err := r.db.Tx(ctx, func(tx pgx.Tx) error {
		if wipe != nil {
			if err := lockMemberFileTx(ctx, tx, userID); err != nil {
				return err
			}
		}
		connID, err := resolve(tx)
		if err != nil {
			return err
		}
		var live bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM capture_backfill b
			JOIN capture_connection c ON c.id = b.connection_id
			WHERE b.status IN ('queued','running')
			  AND (b.connection_id = $1 OR ((c.user_id = $2 OR c.user_id IS NULL) AND b.source IS NOT NULL)))`, connID, userID).Scan(&live); err != nil {
			return err
		}
		if live {
			return ErrBackfillRunning
		}
		if wipe != nil {
			return wipe(ctx)
		}
		seat.Workspace, err = storekit.StoredKeyWorkspaceOn(ctx, r.db)
		return err
	})
	return seat, err
}
