// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package briefs

// The morning brief's one attempt at reaching a rep by mail.
//
// The SAME shape the weekly retrospective takes (compose/weekly/weeklymail.go),
// deliberately: claim the attempt before dialling the relay, never release it,
// record why it failed. There is no delivery ledger and no receipt behind
// either, so a claim that could be cleared is a retry loop, and a retry loop on
// a synchronous SMTP call is how one morning becomes three messages.
//
// What differs is the stakes. A brief run is per rep per LOCAL DAY, so this
// lane runs five times a week where the weekly runs once, and a duplicate here
// is not one awkward Monday — it is a contact learning the product mails them
// twice every morning.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
)

// maxMailErrorRunes bounds the stored cause, matching the column's CHECK.
//
// A driver's error text is unbounded, and a row the product cannot render helps
// nobody — the point of storing the cause is that somebody asking "where is my
// brief" gets an answer from the row.
const maxMailErrorRunes = 500

// MailAttempt is one claimed send: the run to render and who to send it to.
type MailAttempt struct {
	Run BriefRun
	// Email is empty when the seat is no longer live. The claim is spent
	// either way, and the row then records that no address was found — the
	// honest account of a mail not sent, rather than one sent to a leaver.
	Email string
}

// ClaimMailAttempt takes this run's ONE attempt, or reports that it is spent.
//
// The claim is a conditional UPDATE exactly one transaction can win. Everything
// the caller does after it is allowed to fail and lose the message; nothing
// after it is allowed to produce a second one.
//
// The row scope and the claim are ONE statement. A brief is strictly personal,
// so the user predicate is what stops a run id alone from burning somebody
// else's attempt.
func (e *BriefEngine) ClaimMailAttempt(ctx context.Context, runID ids.UUID, now time.Time) (MailAttempt, bool, error) {
	var attempt MailAttempt
	var claimed bool
	err := database.WithTx(ctx, e.pool, func(tx pgx.Tx) error {
		var err error
		attempt, claimed, err = e.ClaimMailAttemptTx(ctx, tx, runID, now)
		return err
	})
	return attempt, claimed, err
}

// ClaimMailAttemptTx lets a combined edition claim its existing rows atomically.
func (e *BriefEngine) ClaimMailAttemptTx(ctx context.Context, tx pgx.Tx, runID ids.UUID, now time.Time) (MailAttempt, bool, error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return MailAttempt{}, false, err
	}
	userID, err := briefUser(ctx)
	if err != nil {
		return MailAttempt{}, false, err
	}

	var attempt MailAttempt
	var claimed bool
	claim := func() error {
		row := tx.QueryRow(ctx, `
			UPDATE brief_run
			   SET mail_attempted_at = $3
			 WHERE id = $1 AND user_id = $2 AND mail_attempted_at IS NULL
			 RETURNING id`, runID, userID, now.UTC())
		var got ids.UUID
		switch err := row.Scan(&got); {
		case errors.Is(err, pgx.ErrNoRows):
			// Either the run is not this rep's, or the attempt is already
			// spent. Both mean the same thing to a caller: do not send.
			return nil
		case err != nil:
			return err
		}
		if _, err := storekit.Audit(ctx, tx, "update", "brief_run", runID,
			map[string]any{"mail_attempted_at": nil},
			map[string]any{"mail_attempted_at": now.UTC()}); err != nil {
			return err
		}
		// By ID and by USER both: the claim above already proved the run is
		// this rep's, and the read repeats the predicate rather than trusting
		// that proof across two statements.
		attempt.Run, err = scanRun(tx.QueryRow(ctx, runSelect+`
			WHERE id = $1 AND user_id = $2`, runID, userID))
		if err != nil {
			return err
		}
		attempt.Run.Items, err = readRunItems(ctx, tx, runID, now)
		if err != nil {
			return err
		}
		// LIVE MEMBERSHIP, both halves. Deactivating a seat leaves archived_at
		// NULL, so archived_at alone would go on mailing a departed colleague
		// their morning every day.
		switch err := tx.QueryRow(ctx,
			`SELECT email FROM app_user WHERE id = $1 AND `+identity.LiveMemberSQL(""),
			userID).Scan(&attempt.Email); {
		case errors.Is(err, pgx.ErrNoRows):
			attempt.Email = ""
		case err != nil:
			return fmt.Errorf("brief: reading the recipient: %w", err)
		}
		claimed = true
		return nil
	}
	if err := claim(); err != nil {
		return MailAttempt{}, false, err
	}
	return attempt, claimed, nil
}

// MailFailed records why the claimed attempt produced no message.
//
// It does NOT release the claim, and that is the point: the attempt is spent
// either way, and a caller that could clear the stamp would have rebuilt the
// retry loop this design refuses.
func (e *BriefEngine) MailFailed(ctx context.Context, runID ids.UUID, cause string) error {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return err
	}
	userID, err := briefUser(ctx)
	if err != nil {
		return err
	}
	cause = textcut.Runes(cause, maxMailErrorRunes)
	return database.WithTx(ctx, e.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE brief_run SET mail_error = $3
			 WHERE id = $1 AND user_id = $2 AND mail_attempted_at IS NOT NULL`,
			runID, userID, cause)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return apperrors.ErrNotFound
		}
		_, err = storekit.Audit(ctx, tx, "update", "brief_run", runID,
			map[string]any{"mail_error": nil}, map[string]any{"mail_error": cause})
		return err
	})
}

// LastMailedBefore is when the reader's latest morning edition before now
// was claimed for the relay, or nil when none was. A recorded failure does not
// count. The claim is the last mark of a send the row keeps.
func (e *BriefEngine) LastMailedBefore(ctx context.Context, now time.Time) (*time.Time, error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return nil, err
	}
	userID, err := briefUser(ctx)
	if err != nil {
		return nil, err
	}
	var at *time.Time
	err = database.WithTx(ctx, e.pool, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT max(mail_attempted_at) FROM brief_run
			 WHERE user_id = $1 AND mail_error IS NULL AND mail_attempted_at < $2`,
			userID, now.UTC()).Scan(&at)
	})
	if err != nil {
		return nil, fmt.Errorf("brief: reading the last morning mail: %w", err)
	}
	return at, nil
}

// MailSubmitted records that the relay accepted the claimed attempt's message,
// with a fingerprint of the advice it carried for each deal it named. Only a
// stamped run counts as the last email.
func (e *BriefEngine) MailSubmitted(ctx context.Context, runID ids.UUID, at time.Time, decisions map[string]string) error {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return err
	}
	userID, err := briefUser(ctx)
	if err != nil {
		return err
	}
	if decisions == nil {
		decisions = map[string]string{}
	}
	return database.WithTx(ctx, e.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE brief_run SET mail_submitted_at = $3, mail_decisions = $4
			 WHERE id = $1 AND user_id = $2 AND mail_attempted_at IS NOT NULL AND mail_submitted_at IS NULL`,
			runID, userID, at.UTC(), decisions)
		if err != nil {
			return fmt.Errorf("brief: recording a submitted morning mail: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return apperrors.ErrNotFound
		}
		_, err = storekit.Audit(ctx, tx, "update", "brief_run", runID,
			map[string]any{"mail_submitted_at": nil}, map[string]any{"mail_submitted_at": at.UTC()})
		return err
	})
}

// SubmittedMail is the reader's last morning email the relay accepted.
type SubmittedMail struct {
	At time.Time
	// Decisions fingerprints the advice named for each deal, by deal id.
	Decisions map[string]string
}

// LastSubmittedBefore is the reader's latest morning email before now that the
// relay accepted. The flag is false when none was. A claimed attempt that never reached
// the relay is not an email the reader has seen.
func (e *BriefEngine) LastSubmittedBefore(ctx context.Context, now time.Time) (*SubmittedMail, bool, error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return nil, false, err
	}
	userID, err := briefUser(ctx)
	if err != nil {
		return nil, false, err
	}
	var out SubmittedMail
	var found bool
	err = database.WithTx(ctx, e.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			SELECT mail_submitted_at, coalesce(mail_decisions, '{}'::jsonb) FROM brief_run
			 WHERE user_id = $1 AND mail_submitted_at IS NOT NULL AND mail_submitted_at < $2
			 ORDER BY mail_submitted_at DESC LIMIT 1`, userID, now.UTC()).Scan(&out.At, &out.Decisions)
		found = err == nil
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	})
	if err != nil {
		return nil, false, fmt.Errorf("brief: reading the last submitted morning mail: %w", err)
	}
	if !found {
		return nil, false, nil
	}
	return &out, true, nil
}

// RunsAwaitingMail lists this local day's runs that have not spent their mail
// attempt, oldest rep first so one morning reads the same way twice.
//
// It exists because a run is assembled ONCE and may be mailed LATER. The
// overnight pass writes a rep's run at the installation's briefing hour, but
// `delivery_hour_local` can hold the message back for hours after that — and
// the pass's own candidate query lists only reps who hold NO run for the day,
// so by the time the chosen hour comes round that rep is no longer in it. Read
// this way instead, the message is picked up by whichever hourly tick first
// finds the hour arrived.
//
// A tx and not the engine's own pool: the caller is enumerating an
// installation-level fact across every rep, the way the candidate query beside
// it does, and it runs inside that pass's transaction rather than opening a
// second one that could see a different set of runs.
func RunsAwaitingMail(ctx context.Context, tx pgx.Tx, now time.Time) ([]BriefRun, error) {
	rows, err := tx.Query(ctx, runSelect+`
		WHERE local_day = `+occurredday.DaySQL(occurredday.Personal, "$1", "user_id")+` AND mail_attempted_at IS NULL
		ORDER BY user_id`, now)
	if err != nil {
		return nil, fmt.Errorf("brief: listing the runs still owed a message: %w", err)
	}
	defer rows.Close()
	runs := []BriefRun{}
	for rows.Next() {
		run, scanErr := scanRun(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		runs = append(runs, run)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// THE ITEMS TOO, because the caller decides whether to send from them: a
	// morning with nothing waiting is only mailed to a rep who asked to hear
	// about quiet days. Read after the rows are closed rather than inside the
	// loop, since a second query on the same transaction cannot run while the
	// first one's rows are open.
	for i := range runs {
		runs[i].Items, err = readRunItems(ctx, tx, runs[i].ID, now)
		if err != nil {
			return nil, err
		}
	}
	return runs, nil
}
