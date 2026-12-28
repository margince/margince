// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// Mail that waits for an answer holds back the refresh of the reader's other mail.
// If that mail is then barred or gone, no answer comes, so the claim pass refreshes.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// settleBarredQuestions moves each question about barred mail to mail that can be
// asked about, or refreshes the reader's mail where none is left.
func (s *ThreadVerdictStore) settleBarredQuestions(ctx context.Context, at time.Time, limit int) error {
	if err := s.moveBarredQuestions(ctx, at, limit); err != nil {
		return err
	}
	return s.wakeBarredThreads(ctx, at, limit)
}

// wakeableThreadSQL selects each thread with answered mail, no refresh since its
// last answer, and waiting mail that is barred or has left without an answer.
func wakeableThreadSQL() string {
	return `reader_refreshed_at IS NULL
	   AND EXISTS (SELECT 1 FROM activity answered
	                 JOIN capture_import own ON own.activity_id = answered.id AND own.user_id = capture_thread_verdict.user_id
	                WHERE answered.thread_key = capture_thread_verdict.thread_key AND answered.kind = 'email'
	                  AND answered.archived_at IS NULL AND answered.restricted_at IS NULL AND answered.hidden_at IS NULL
	                  AND own.verdict_status <> '` + VerdictPending + `')
	   AND ((` + barredQuestionSQL() + `
	         AND NOT EXISTS (SELECT 1` + askableMailSQL() + `))
	        OR (` + abandonedQuestionSQL() + `))`
}

// abandonedQuestionSQL selects the retired questions whose mail was erased, held or
// archived. Undecided mail excludes a thread, because its own stamp refreshes it.
func abandonedQuestionSQL() string {
	// A scalar subquery is a key lookup; NOT EXISTS can be planned as a scan of all activity.
	return `status = '` + VerdictUnsure + `'
	   AND coalesce((SELECT asked.restricted_at IS NOT NULL OR asked.archived_at IS NOT NULL
	                   FROM activity asked WHERE asked.id = first_activity_id), true)
	   AND NOT EXISTS (SELECT 1` +
		undecidedMailSQL("capture_thread_verdict.thread_key", "capture_thread_verdict.user_id", "@undecided") + `)`
}

// wakeBarredThreads refreshes the reader's mail in up to limit threads that no
// answer will refresh. A paused queue leaves them for a later pass.
func (s *ThreadVerdictStore) wakeBarredThreads(ctx context.Context, at time.Time, limit int) error {
	if !MailQueueEnabled(ctx) {
		return nil
	}
	return s.eachBarredQuestion(ctx, "refreshing a thread that no answer will refresh",
		` FROM capture_thread_verdict WHERE `+wakeableThreadSQL(), at, limit, wakeBarredThreadTx)
}

// wakeBarredThreadTx keeps updated_at: moveBarredQuestionTx compares it with the
// import time of a mail to tell whether that mail was ever asked about.
func wakeBarredThreadTx(ctx context.Context, tx pgx.Tx, question barredQuestion, at time.Time) error {
	var reader ids.UUID
	err := tx.QueryRow(ctx, `UPDATE capture_thread_verdict SET reader_refreshed_at = now()
		 WHERE id = @question AND thread_key = @thread AND `+wakeableThreadSQL()+` RETURNING user_id`,
		pgx.StrictNamedArgs{
			"at": at, undecidedArg: siblingStatusesTaken(VerdictCleared), questionArg: question.ID, threadArg: question.ThreadKey,
		}).Scan(&reader)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return refreshOwnerMailTx(ctx, tx, question.ThreadKey, reader)
}

// settleReaderRefreshTx refreshes the reader's mail after an answer, or records
// that the answer still waits for it.
func settleReaderRefreshTx(
	ctx context.Context, tx pgx.Tx, threadKey string, reader ids.UUID, outcome ThreadOutcome, status string,
) error {
	if threadKey == "" || reader == ids.Nil {
		return nil
	}
	refresh := MailQueueEnabled(ctx) && outcome.refreshesReader(status)
	if refresh {
		if err := refreshOwnerMailTx(ctx, tx, threadKey, reader); err != nil {
			return err
		}
	} else if len(outcome.Stamped) == 0 {
		return nil
	}
	_, err := tx.Exec(ctx, `UPDATE capture_thread_verdict SET reader_refreshed_at = CASE WHEN @refreshed THEN now() END
		 WHERE thread_key = @thread AND user_id = @reader`,
		pgx.StrictNamedArgs{"refreshed": refresh, threadArg: threadKey, readerArg: reader})
	if err != nil {
		return fmt.Errorf("capture: recording the refresh of a reader's thread: %w", err)
	}
	return nil
}
