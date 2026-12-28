// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// A question waits while its mail is barred from a check. Once the thread also
// holds other mail, waiting would keep that mail held with nobody left to judge it.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const (
	limitArg     = "limit"
	questionArg  = "question"
	threadArg    = "thread"
	undecidedArg = "undecided"
	readerArg    = "reader"
)

// barredQuestionSQL selects the unclaimed questions whose mail is barred now.
func barredQuestionSQL() string {
	return threadOwedAnswerSQL + `
	   AND (claimed_until IS NULL OR claimed_until <= @at)
	   AND EXISTS (SELECT 1 FROM activity asked
	                WHERE asked.id = first_activity_id AND asked.kind = 'email'
	                  AND asked.restricted_at IS NULL AND ` + barredMailSQL("asked") + `)`
}

// askableMailSQL is the seat's other mail in the thread that a question can move
// to. Mail with an answer is left out, or every pass could ask about it again.
func askableMailSQL() string {
	return undecidedMailSQL("capture_thread_verdict.thread_key", "capture_thread_verdict.user_id", "@undecided") + `
	          AND a.kind = 'email' AND NOT ` + barredMailSQL("a")
}

// movableQuestionSQL pairs each question about barred mail with the oldest mail
// it can move to.
func movableQuestionSQL() string {
	return `
	  FROM capture_thread_verdict
	 CROSS JOIN LATERAL (
	       SELECT a.id AS mail_id, i.imported_at` + askableMailSQL() + `
	        ORDER BY a.occurred_at, a.id
	        LIMIT 1) askable
	 WHERE ` + barredQuestionSQL()
}

type barredQuestion struct {
	ID        ids.UUID
	ThreadKey string
}

// moveBarredQuestions points up to limit questions about barred mail at other
// mail of the same thread and seat.
func (s *ThreadVerdictStore) moveBarredQuestions(ctx context.Context, at time.Time, limit int) error {
	return s.eachBarredQuestion(ctx, "moving a question off barred mail", movableQuestionSQL(), at, limit, moveBarredQuestionTx)
}

// eachBarredQuestion runs change on up to limit matching questions. A failure is
// logged and retried at the next claim, so only an ended context is returned.
func (s *ThreadVerdictStore) eachBarredQuestion(
	ctx context.Context, doing, matching string, at time.Time, limit int,
	change func(context.Context, pgx.Tx, barredQuestion, time.Time) error,
) error {
	var questions []barredQuestion
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, thread_key`+matching+`
		 ORDER BY next_attempt_at, id LIMIT @limit`,
			pgx.StrictNamedArgs{"at": at, undecidedArg: siblingStatusesTaken(VerdictCleared), limitArg: limit})
		if err != nil {
			return err
		}
		questions, err = pgx.CollectRows(rows, pgx.RowToStructByPos[barredQuestion])
		return err
	})
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("capture: %s: listing: %w", doing, err)
		}
		slog.WarnContext(ctx, "capture: listing the questions about barred mail failed", "doing", doing, "err", err)
		return nil
	}
	for _, q := range questions {
		if err := storekit.RetryLockCycles(ctx, func() error {
			return s.db.Tx(ctx, func(tx pgx.Tx) error {
				// The thread's lock comes before the ledger row, as in bindTriggerTx.
				if err := storekit.WaitThreadKeysTx(ctx, tx, []string{q.ThreadKey}); err != nil {
					return err
				}
				return change(ctx, tx, q, at)
			})
		}); err != nil {
			if ctx.Err() != nil {
				return fmt.Errorf("capture: %s: %w", doing, err)
			}
			slog.WarnContext(ctx, "capture: changing a question about barred mail failed", "doing", doing, "thread", q.ID.String(), "err", err)
		}
	}
	return nil
}

// moveBarredQuestionTx moves one question, unless it stopped needing it since
// the listing.
//
// Mail imported after the question last changed was never asked about, so it
// gets the full schedule. Other mail keeps the count and the wait: hiding and
// restoring two mails in turn would otherwise buy tries without end.
func moveBarredQuestionTx(ctx context.Context, tx pgx.Tx, question barredQuestion, at time.Time) error {
	var mail ids.UUID
	var neverAsked bool
	err := tx.QueryRow(ctx, `SELECT mail_id, imported_at >= updated_at`+movableQuestionSQL()+`
		   AND capture_thread_verdict.id = @question AND thread_key = @thread
		   FOR UPDATE OF capture_thread_verdict`,
		pgx.StrictNamedArgs{
			"at": at, undecidedArg: siblingStatusesTaken(VerdictCleared), questionArg: question.ID, threadArg: question.ThreadKey,
		}).Scan(&mail, &neverAsked)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	// Clearing the claim is what refuses a late answer about the barred mail.
	set, args := `claimed_until = NULL, claimed_by = NULL`, pgx.StrictNamedArgs{questionArg: question.ID, "mail": mail}
	if neverAsked {
		set, args["at"] = threadReopenSQL("@at"), at
	}
	tag, err := tx.Exec(ctx, `UPDATE capture_thread_verdict SET `+set+`,
		       first_activity_id = @mail, updated_at = now()
		 WHERE id = @question AND status = 'pending'`, args)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errors.New("the question changed under its own row lock")
	}
	return nil
}
