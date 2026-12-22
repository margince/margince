// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package mailshare

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/recordowner"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/platform/approvalsubject"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/workforce"
)

// ThreadSharer shares the conversation with the company as the seat's own
// decision. It is the thread audience decision Share with the company makes, so
// there is one way to share. seat is ids.Nil for the caller's own mailbox and
// otherwise the member who left, whom the caller stands in for.
type ThreadSharer interface {
	// ShareInTx decides inside tx, so the share commits with the approval. It
	// answers whether no mailbox holds the conversation any longer.
	ShareInTx(ctx context.Context, tx pgx.Tx, threadKey string, seat ids.UUID) (opened bool, err error)
	// Release runs after the commit of a share that opened the conversation.
	Release(ctx context.Context, threadKey string)
}

// errDeciderChanged refuses an approval once the colleague it was put to is no
// longer the one who answers for the holder.
var errDeciderChanged = &contacts.OwnerAskRefusal{
	Code:    "decider_changed",
	Message: "Someone else answers for this mailbox now, so this request cannot be approved from here. Decline it.",
}

// acceptEffect shares the conversation as the holder, or as the stand-in of a
// holder who left, and tells everyone who asked how it ended. The approval, the
// thread decision and the notices commit together or not at all.
func acceptEffect(svc *approvals.Service, share ThreadSharer) approvals.ApprovedEffect {
	return func(ctx context.Context, approvalID ids.ApprovalID, proposedChange json.RawMessage, diffHash string) error {
		ask, err := decode(proposedChange)
		if err != nil {
			return err
		}
		decider, ok := principal.Actor(ctx)
		if !ok || decider.UserID.IsZero() || decider.UserID != ask.OwnerID {
			return fmt.Errorf("a mail share is approved by the colleague it is put to: %w", apperrors.ErrPermissionDenied)
		}
		opened := false
		err = svc.RedeemAndApply(ctx, approvalID, Kind, diffHash, func(tx pgx.Tx) error {
			opened = false
			current, err := conversationHeldTx(ctx, tx, ask)
			if err != nil {
				return err
			}
			if !current {
				return tellStillClosed(ctx, tx, approvalID, ask)
			}
			seat := ids.Nil
			if decider.UserID != ask.HolderID {
				seat = ask.HolderID
			}
			if opened, err = share.ShareInTx(ctx, tx, ask.ThreadKey, seat); err != nil {
				return err
			}
			return tellAfterShare(ctx, tx, approvalID, ask)
		})
		if err == nil && opened {
			share.Release(ctx, ask.ThreadKey)
		}
		return err
	}
}

// conversationKeyTx reads the conversation of a message from its row.
func conversationKeyTx(ctx context.Context, tx pgx.Tx, message ids.UUID) (string, error) {
	var key string
	err := tx.QueryRow(ctx, `SELECT coalesce(thread_key, '') FROM activity WHERE id = $1 AND archived_at IS NULL`, message).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperrors.ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("mailshare: reading a conversation: %w", err)
	}
	return key, nil
}

// conversationHeldTx says what the approval was filed on still stands. The
// holder must still hold the message, and the conversation must be the one read
// at filing. Each message a colleague asked from must still be closed to them
// and filed under the record they asked from. Otherwise approving shares nothing.
func conversationHeldTx(ctx context.Context, tx pgx.Tx, ask approvalsubject.MailShare) (bool, error) {
	key, err := storekit.LockActivityThreadTx(ctx, tx, ask.ActivityID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil || key == "" || key != ask.ThreadKey {
		return false, err
	}
	holders, err := activities.HoldersTx(ctx, tx, []ids.UUID{ask.ActivityID})
	if err != nil {
		return false, err
	}
	if !slices.ContainsFunc(holders, func(h activities.Holder) bool { return h.Seat != nil && *h.Seat == ask.HolderID }) {
		return false, nil
	}
	for _, requester := range ask.Requesters {
		stands, err := requesterStandsTx(ctx, tx, ask, requester)
		if err != nil || !stands {
			return false, err
		}
	}
	return true, nil
}

func requesterStandsTx(ctx context.Context, tx pgx.Tx, ask approvalsubject.MailShare, requester approvalsubject.MailShareAsk) (bool, error) {
	key, err := conversationKeyTx(ctx, tx, requester.ActivityID)
	if errors.Is(err, apperrors.ErrNotFound) || (err == nil && key != ask.ThreadKey) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	opens, err := opensFor(ctx, tx, requester)
	if err != nil || opens {
		return false, err
	}
	if ask.FromRecordType == "" {
		return true, nil
	}
	return activities.LinkedToTx(ctx, tx, requester.ActivityID, ask.FromRecordType, ask.FromRecordID)
}

// tellStillClosed ends a request whose evidence moved. Nothing was shared, so
// each colleague whose email is still closed hears that, and one who can read
// it by now hears nothing.
func tellStillClosed(ctx context.Context, tx pgx.Tx, approvalID ids.ApprovalID, ask approvalsubject.MailShare) error {
	for _, requester := range ask.Requesters {
		opens, err := opensFor(ctx, tx, requester)
		if err != nil {
			return err
		}
		if opens {
			continue
		}
		if err := tellRequester(ctx, tx, approvalID, ask, requester, closed); err != nil {
			return err
		}
	}
	return nil
}

// precheck refuses an approval before it is decided, so the card stays pending
// and can still be declined.
func precheck(db *database.DB) approvals.ReleasePrecheck {
	return func(ctx context.Context, staged, _ json.RawMessage) error {
		ask, err := decode(staged)
		if err != nil {
			return err
		}
		return db.Tx(ctx, func(tx pgx.Tx) error {
			var answers bool
			err := tx.QueryRow(ctx, `SELECT coalesce((u.id = $3 AND `+workforce.LiveMemberSQL("u")+`)
				  OR public.standin_for($1, u.id) = $3, false)
				  FROM app_user u WHERE u.id = $2`, ask.ActivityID, ask.HolderID, ask.OwnerID).Scan(&answers)
			if err != nil || !answers {
				return errDeciderChanged
			}
			return nil
		})
	}
}

// outcome is how a request ended, told to each colleague who asked.
type outcome struct{ kind, subject, body string }

var (
	shared   = outcome{"mail_share_shared", "mailShare.Shared", "mailShare.SharedBody"}
	closed   = outcome{"mail_share_closed", "mailShare.StillClosed", "mailShare.StillClosedBody"}
	declined = outcome{"mail_share_declined", "mailShare.Declined", "mailShare.DeclinedBody"}
	expired  = outcome{"mail_share_expired", "mailShare.Expired", "mailShare.ExpiredBody"}
)

// tellAfterShare tells each colleague who asked whether the email opened for
// them. Another hold can keep it closed after this holder lifted theirs, and
// then the notice says so and never says shared. When no mailbox is left
// holding it and it is still closed, a rule outside the mailboxes holds it, and
// the holder is told.
func tellAfterShare(ctx context.Context, tx pgx.Tx, approvalID ids.ApprovalID, ask approvalsubject.MailShare) error {
	stillHeld := false
	for _, requester := range ask.Requesters {
		opens, err := opensFor(ctx, tx, requester)
		if err != nil {
			return err
		}
		end := shared
		if !opens {
			end = closed
			stillHeld = true
		}
		if err := tellRequester(ctx, tx, approvalID, ask, requester, end); err != nil {
			return err
		}
	}
	if !stillHeld {
		return nil
	}
	remaining, err := activities.HoldersTx(ctx, tx, []ids.UUID{ask.Requesters[0].ActivityID})
	if err != nil || len(remaining) > 0 {
		return err
	}
	lang := identity.BaseLanguageForRecord(ctx, tx)
	_, err = notices.NewStore(nil).CreateTx(ctx, tx, notices.NewNotice{
		Recipient: ids.From[ids.UserKind](ask.OwnerID),
		Kind:      "mail_share_still_held",
		Target:    notices.Target{Type: activityType, ID: ask.ActivityID},
		DedupeKey: fmt.Sprintf("%s:%s:still_held", Kind, approvalID),
		SystemText: &systemtext.Message{
			Version: 1,
			Subject: systemtext.Sentence("mailShare.StillHeld"),
			Body:    systemtext.Sentence("mailShare.StillHeldBody"),
		},
		Subject: systemtext.Copy("mailShare.StillHeld", lang),
		Body:    systemtext.Copy("mailShare.StillHeldBody", lang),
	})
	return err
}

// opensFor says the email the colleague asked from reads for them now, under
// their own seat and the content gate every read takes.
func opensFor(ctx context.Context, tx pgx.Tx, requester approvalsubject.MailShareAsk) (bool, error) {
	members, err := identity.MemberPrincipalsTx(ctx, tx, identity.RbacObjects{}, []ids.UUID{requester.UserID})
	if err != nil {
		return false, err
	}
	reader, live := members[requester.UserID]
	if !live {
		return false, nil
	}
	err = auth.EnsureActivityContentVisible(principal.WithActor(ctx, reader), tx, requester.ActivityID)
	if errors.Is(err, apperrors.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// tell is the effect that tells every colleague who asked how it ended.
func tell(end outcome) func(context.Context, pgx.Tx, ids.ApprovalID, json.RawMessage) error {
	return func(ctx context.Context, tx pgx.Tx, approvalID ids.ApprovalID, proposedChange json.RawMessage) error {
		ask, err := decode(proposedChange)
		if err != nil {
			return err
		}
		for _, requester := range ask.Requesters {
			if err := tellRequester(ctx, tx, approvalID, ask, requester, end); err != nil {
				return err
			}
		}
		return nil
	}
}

// tellRequester gives one colleague one line naming the holder, once per request
// and outcome. It links the email they asked from and carries no word of it.
func tellRequester(ctx context.Context, tx pgx.Tx, approvalID ids.ApprovalID, ask approvalsubject.MailShare, requester approvalsubject.MailShareAsk, end outcome) error {
	holder, err := recordowner.ColleagueNameTx(ctx, tx, ask.HolderID)
	if err != nil {
		return err
	}
	lang := identity.BaseLanguageForRecord(ctx, tx)
	_, err = notices.NewStore(nil).CreateTx(ctx, tx, notices.NewNotice{
		Recipient: ids.From[ids.UserKind](requester.UserID),
		Kind:      end.kind,
		Target:    notices.Target{Type: activityType, ID: requester.ActivityID},
		DedupeKey: fmt.Sprintf("%s:%s:%s", Kind, approvalID, end.kind),
		SystemText: &systemtext.Message{
			Version: 1,
			Subject: systemtext.Sentence(end.subject, systemtext.Label(holder)),
			Body:    systemtext.Sentence(end.body),
		},
		Subject: fmt.Sprintf(systemtext.Copy(end.subject, lang), holder),
		Body:    systemtext.Copy(end.body, lang),
	})
	return err
}

func decode(raw json.RawMessage) (approvalsubject.MailShare, error) {
	var ask approvalsubject.MailShare
	if err := json.Unmarshal(raw, &ask); err != nil {
		return approvalsubject.MailShare{}, fmt.Errorf("mailshare: decoding a request: %w", err)
	}
	if len(ask.Requesters) == 0 {
		return approvalsubject.MailShare{}, fmt.Errorf("this share request names nobody who asked, so there is nobody to tell: %w", apperrors.ErrInvalidArgument)
	}
	return ask, nil
}
