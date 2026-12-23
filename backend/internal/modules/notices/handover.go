// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package notices

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// KindTaskWork tells a record's owner a handed-over task lets its assignee change it.
const KindTaskWork = "task_work"

// HandOverTx moves one announcement to a new recipient. Every other copy is
// taken back. The recipient's line is written, or, when an earlier hand-over
// took it back, opened again unread with the words in. Its mail attempt is
// kept, so handing a request back and forth sends each member one email at most.
func (s *Store) HandOverTx(ctx context.Context, tx pgx.Tx, in NewNotice) (ids.UUID, error) {
	if in.DedupeKey == "" {
		return ids.Nil, errors.New("notices: a hand-over names the announcement it moves")
	}
	if _, err := tx.Exec(ctx, `
		UPDATE notice SET retracted_at = now()
		 WHERE dedupe_key = $1 AND recipient_user_id <> $2 AND retracted_at IS NULL`,
		in.DedupeKey, in.Recipient); err != nil {
		return ids.Nil, fmt.Errorf("notices: taking back an announcement from its former recipients: %w", err)
	}
	metadata, subject, body := fittedWords(ctx, in)
	var reopened ids.UUID
	err := tx.QueryRow(ctx, `
		UPDATE notice SET retracted_at = NULL, read_at = NULL, subject = $3, body = $4, system_text = $5, subject_parts = $6
		 WHERE recipient_user_id = $1 AND dedupe_key = $2 AND retracted_at IS NOT NULL
		RETURNING id`, in.Recipient, in.DedupeKey, subject, body, metadata, in.SubjectParts).Scan(&reopened)
	if errors.Is(err, pgx.ErrNoRows) {
		return s.CreateTx(ctx, tx, in)
	}
	if err != nil {
		return ids.Nil, fmt.Errorf("notices: opening a taken-back announcement again: %w", err)
	}
	if _, err := storekit.Audit(ctx, tx, "update", "notice", reopened,
		map[string]any{"retracted": true}, map[string]any{"retracted": false}); err != nil {
		return ids.Nil, err
	}
	return reopened, nil
}

// RewordLiveTx writes new words into the recipient's live line of one
// announcement, fitted as a new line's are. A line taken back, or never
// written, is left alone. Whether it was read is kept.
func (s *Store) RewordLiveTx(ctx context.Context, tx pgx.Tx, in NewNotice) error {
	_, err := s.rewriteTx(ctx, tx, in, "read_at = n.read_at", "retracted_at IS NULL")
	return err
}

// SettleTx is RewordLiveTx for a line that asks nothing of its reader any more,
// so it counts as read. A line that already says so is left alone.
func (s *Store) SettleTx(ctx context.Context, tx pgx.Tx, in NewNotice) (bool, error) {
	id, err := s.rewriteTx(ctx, tx, in, "read_at = COALESCE(n.read_at, now())", "retracted_at IS NULL AND subject <> $3")
	return !id.IsZero(), err
}

// AnswerTx is SettleTx for a line its reader has answered themselves. It counts
// as read even when its words stay the same.
func (s *Store) AnswerTx(ctx context.Context, tx pgx.Tx, in NewNotice) (bool, error) {
	id, err := s.rewriteTx(ctx, tx, in, "read_at = COALESCE(n.read_at, now())", "retracted_at IS NULL AND (subject <> $3 OR read_at IS NULL)")
	return !id.IsZero(), err
}

// ReopenTx puts one announcement in front of its recipient again, unread, or
// writes it if they never had it. since is when it became true again, so a line
// read before then opens too. A line that already says this stays as it is, and
// false comes back. Its mail attempt is kept, as HandOverTx keeps it.
func (s *Store) ReopenTx(ctx context.Context, tx pgx.Tx, in NewNotice, since time.Time) (ids.UUID, bool, error) {
	return s.putBackTx(ctx, tx, in, "", "(retracted_at IS NOT NULL OR subject <> $3 OR read_at < $9)", since)
}

// TellAgainTx is ReopenTx for a new event at since that is mailed too. A mail
// sent before then no longer counts as this one's. So each event is told and
// mailed once, however often it is delivered.
func (s *Store) TellAgainTx(ctx context.Context, tx pgx.Tx, in NewNotice, since time.Time) (ids.UUID, bool, error) {
	return s.putBackTx(ctx, tx, in, `,
		email_error = CASE WHEN n.email_attempted_at < $9 THEN NULL ELSE n.email_error END,
		email_attempted_at = CASE WHEN n.email_attempted_at < $9 THEN NULL ELSE n.email_attempted_at END`,
		"(retracted_at IS NOT NULL OR subject <> $3 OR read_at < $9 OR email_attempted_at < $9)", since)
}

func (s *Store) putBackTx(ctx context.Context, tx pgx.Tx, in NewNotice, state, which string, args ...any) (ids.UUID, bool, error) {
	id, err := s.rewriteTx(ctx, tx, in, "read_at = NULL, retracted_at = NULL"+state, which, args...)
	if err != nil || !id.IsZero() {
		return id, err == nil, err
	}
	return s.CreateTxNew(ctx, tx, in)
}

// rewriteTx writes an announcement's words into the recipient's line that
// matches which, with the state change beside them. Both are fixed SQL, whose
// own arguments start at $9. The line names the target it is given, because its
// record may have been merged since. Nil comes back when no line matches.
func (s *Store) rewriteTx(ctx context.Context, tx pgx.Tx, in NewNotice, state, which string, args ...any) (ids.UUID, error) {
	if in.DedupeKey == "" {
		return ids.Nil, errors.New("notices: a reword names the announcement it changes")
	}
	metadata, subject, body := fittedWords(ctx, in)
	var targetType, targetID any
	if in.Target.Named() {
		targetType, targetID = in.Target.Type, in.Target.ID
	}
	var id ids.UUID
	var was string
	err := tx.QueryRow(ctx, `
		UPDATE notice AS n SET subject = $3, body = $4, system_text = $5, subject_parts = $6,
		       target_type = COALESCE($7, n.target_type), target_id = COALESCE($8, n.target_id), `+state+`
		  FROM (SELECT id, subject FROM notice WHERE recipient_user_id = $1 AND dedupe_key = $2 AND `+which+` FOR UPDATE) AS old
		 WHERE n.id = old.id
		RETURNING n.id, old.subject`, append([]any{in.Recipient, in.DedupeKey, subject, body, metadata, in.SubjectParts, targetType, targetID}, args...)...).Scan(&id, &was)
	if errors.Is(err, pgx.ErrNoRows) {
		return ids.Nil, nil
	}
	if err != nil {
		return ids.Nil, fmt.Errorf("notices: rewording an announcement: %w", err)
	}
	_, err = storekit.Audit(ctx, tx, "update", "notice", id, map[string]any{"subject": was}, map[string]any{"subject": subject})
	return id, err
}
