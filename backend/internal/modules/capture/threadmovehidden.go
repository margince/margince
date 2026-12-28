// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// A question waits while its mail is hidden. Once the thread also holds visible
// mail, waiting would keep that mail held with nobody left to judge it.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// movableQuestionSQL pairs each unclaimed question about a hidden mail with the
// seat's oldest visible mail that still needs an answer. Mail with an answer is
// never picked, or one thread could be asked about it on every pass.
var movableQuestionSQL = `
	  FROM capture_thread_verdict
	 CROSS JOIN LATERAL (
	       SELECT a.id AS mail_id, i.imported_at` +
	undecidedMailSQL("capture_thread_verdict.thread_key", "capture_thread_verdict.user_id", "@undecided") + `
	          AND a.kind = 'email' AND a.hidden_at IS NULL
	          AND NOT ` + auth.ActivityRestrictedSQL("a.id") + `
	        ORDER BY a.occurred_at, a.id
	        LIMIT 1) visible
	 WHERE ` + threadOwedAnswerSQL + `
	   AND (claimed_until IS NULL OR claimed_until <= @at)
	   AND EXISTS (SELECT 1 FROM activity hid
	                WHERE hid.id = first_activity_id AND hid.kind = 'email' AND hid.hidden_at IS NOT NULL)`

// moveHiddenQuestions points up to limit questions about hidden mail at visible
// mail of the same thread and seat. A move that fails is logged and waits for
// the next pass. Only an ended context is returned.
func (s *ThreadVerdictStore) moveHiddenQuestions(ctx context.Context, at time.Time, limit int) error {
	type waiting struct {
		ID        ids.UUID
		ThreadKey string
	}
	var questions []waiting
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, thread_key`+movableQuestionSQL+`
		 ORDER BY next_attempt_at, id LIMIT @limit`,
			pgx.StrictNamedArgs{"at": at, "undecided": siblingStatusesTaken(VerdictCleared), "limit": limit})
		if err != nil {
			return err
		}
		questions, err = pgx.CollectRows(rows, pgx.RowToStructByPos[waiting])
		return err
	})
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("capture: listing the questions about hidden mail: %w", err)
		}
		slog.WarnContext(ctx, "capture: listing the questions about hidden mail failed", "err", err)
		return nil
	}
	for _, q := range questions {
		if err := storekit.RetryLockCycles(ctx, func() error {
			return s.db.Tx(ctx, func(tx pgx.Tx) error {
				// The thread's lock comes before the ledger row, as in bindTriggerTx.
				if err := storekit.WaitThreadKeysTx(ctx, tx, []string{q.ThreadKey}); err != nil {
					return err
				}
				return moveHiddenQuestionTx(ctx, tx, q.ID, q.ThreadKey, at)
			})
		}); err != nil {
			if ctx.Err() != nil {
				return fmt.Errorf("capture: moving a question off hidden mail: %w", err)
			}
			slog.WarnContext(ctx, "capture: moving a question off hidden mail failed", "thread", q.ID.String(), "err", err)
		}
	}
	return nil
}

// moveHiddenQuestionTx moves one question, unless it stopped needing it since
// the listing.
//
// Mail imported after the question last changed was never asked about, so it
// gets the full schedule. Other mail keeps the count and the wait: hiding and
// restoring two mails in turn would otherwise buy tries without end.
func moveHiddenQuestionTx(ctx context.Context, tx pgx.Tx, question ids.UUID, threadKey string, at time.Time) error {
	var mail ids.UUID
	var neverAsked bool
	err := tx.QueryRow(ctx, `SELECT mail_id, imported_at >= updated_at`+movableQuestionSQL+`
		   AND capture_thread_verdict.id = @question AND thread_key = @thread
		   FOR UPDATE OF capture_thread_verdict`,
		pgx.StrictNamedArgs{
			"at": at, "undecided": siblingStatusesTaken(VerdictCleared), "question": question, "thread": threadKey,
		}).Scan(&mail, &neverAsked)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	// Clearing the claim is what refuses a late answer about the hidden mail.
	set, args := `claimed_until = NULL, claimed_by = NULL`, pgx.StrictNamedArgs{"question": question, "mail": mail}
	if neverAsked {
		set, args["at"] = threadReopenSQL("@at"), at
	}
	_, err = tx.Exec(ctx, `UPDATE capture_thread_verdict SET `+set+`,
		       first_activity_id = @mail, updated_at = now()
		 WHERE id = @question`, args)
	return err
}
