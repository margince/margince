// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// What a mailbox owner is told when a conversation's confidentiality check ran
// out of tries. Leaving mail unshared is a valid outcome that needs no work.
// So it is one notice per owner and day, never a Worklist item per conversation.

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

const noticeKindThreadsUnchecked = "capture_threads_unchecked"

// tellExhaustedOwners writes the notice for each owner, on the transaction that
// retired their threads. A key per owner and day makes a second retirement on
// the same day add nothing.
func (e *ConfidentialityVerdictEngine) tellExhaustedOwners(
	ctx context.Context, tx pgx.Tx, owners []capture.ExhaustedOwner,
) error {
	lang := identity.BaseLanguageForRecord(ctx, tx)
	day := e.now().UTC().Format("2006-01-02")
	store := notices.NewStore(nil)
	for _, owner := range owners {
		recipient, err := exhaustedNoticeRecipientTx(ctx, tx, owner.User)
		if err != nil {
			return err
		}
		if recipient == ids.Nil {
			continue
		}
		subject := systemtext.Copy("notice.NoticeThreadsUncheckedSubject", lang)
		body := fmt.Sprintf(systemtext.Copy("notice.NoticeThreadsUncheckedBody", lang), owner.Threads)
		if _, err := store.CreateTx(ctx, tx, notices.NewNotice{
			Recipient: ids.From[ids.UserKind](recipient),
			Kind:      noticeKindThreadsUnchecked,
			SystemText: &systemtext.Message{
				Subject: systemtext.Sentence("notice.NoticeThreadsUncheckedSubject"),
				Body:    systemtext.Sentence("notice.NoticeThreadsUncheckedBody", systemtext.Count(owner.Threads)),
			},
			Subject:   subject,
			Body:      body,
			DedupeKey: fmt.Sprintf("%s:%s:%s", noticeKindThreadsUnchecked, owner.User, day),
		}); err != nil {
			return fmt.Errorf("compose: telling a mailbox owner their conversations could not be checked: %w", err)
		}
	}
	return nil
}

// exhaustedNoticeRecipientTx answers who hears about this owner's threads.
// That is the owner while they are an active member. Once they have left, it
// is the colleague who took over their mail. Without one, nobody is told.
func exhaustedNoticeRecipientTx(ctx context.Context, tx pgx.Tx, owner ids.UUID) (ids.UUID, error) {
	var recipient *ids.UUID
	err := tx.QueryRow(ctx, `
		SELECT CASE
		         WHEN u.status = 'active' AND u.removed_at IS NULL THEN u.id
		         WHEN u.status = 'deactivated' AND u.removed_at IS NULL
		              AND s.status = 'active' AND s.removed_at IS NULL THEN s.id
		       END
		  FROM app_user u
		  LEFT JOIN app_user s ON s.id = u.mail_standin_user_id
		 WHERE u.id = $1`, owner).Scan(&recipient)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && recipient == nil) {
		return ids.Nil, nil
	}
	if err != nil {
		return ids.Nil, fmt.Errorf("compose: finding who is told about a mailbox's unchecked conversations: %w", err)
	}
	return *recipient, nil
}
