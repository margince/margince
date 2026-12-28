// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/approvalsubject"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// A withheld email names the mailboxes that hold it, so the reader knows whom to
// ask. It says where the caller's own request to each stands. It never says why
// the mail is held, because that describes what the mail is about.

// HeldHolder is one mailbox holding a withheld email, read for one caller.
type HeldHolder struct {
	Holder
	// Name is the member's display name or a shared mailbox's address, nil for
	// a seat that was archived.
	Name *string
	Left bool
	// Anchor is the holder's oldest message of the conversation, which every
	// request about the conversation is filed under. Nil for a shared mailbox.
	Anchor ids.UUID
	// AskTo answers the request: the holder, or the stand-in of a member who
	// left. Nil when nobody can be asked.
	AskTo   ids.UUID
	StandIn bool
	// Request is the stage of the caller's own request, and AskedAt its date.
	Request  activitiesapi.EmailHolderRequest
	AskedAt  *time.Time
	Declined bool
}

// WithheldMail is an email the caller may discover, as a request to share it
// reads it.
type WithheldMail struct {
	// Withheld is false when the caller can read it, and then there is nothing
	// to ask.
	Withheld bool
	Holders  []HeldHolder
	// Filed is where the email is filed, which a request may name.
	Filed []commonapi.ActivityLink
}

// WithheldMailTx reads the holders of an email the caller may discover. A
// caller who may not discover the row gets not-found.
func WithheldMailTx(ctx context.Context, tx pgx.Tx, id ids.ActivityID) (WithheldMail, error) {
	activity, err := readActivity(ctx, tx, id, storekit.LiveOnly)
	if err != nil {
		return WithheldMail{}, err
	}
	if activity.Kind != commonapi.ActivityKindEmail {
		return WithheldMail{}, apperrors.ErrNotFound
	}
	if activity.ContentState == nil || *activity.ContentState != commonapi.ActivityContentStateWithheld {
		return WithheldMail{}, nil
	}
	mail := WithheldMail{Withheld: true}
	if activity.Links != nil {
		mail.Filed = *activity.Links
	}
	mail.Holders, err = readHeldHolders(ctx, tx, id.UUID)
	return mail, err
}

func readHeldHolders(ctx context.Context, tx pgx.Tx, message ids.UUID) ([]HeldHolder, error) {
	holders, err := HoldersTx(ctx, tx, []ids.UUID{message})
	if err != nil {
		return nil, err
	}
	caller := readerOrNobody(ctx)
	out := make([]HeldHolder, 0, len(holders))
	for _, held := range holders {
		view := HeldHolder{Holder: held, Request: activitiesapi.EmailHolderRequestNone}
		if held.Seat == nil {
			if view.Name, err = sharedMailboxAddress(ctx, tx, held.Mailbox); err != nil {
				return nil, err
			}
			out = append(out, view)
			continue
		}
		if err := nameMemberHolder(ctx, tx, message, &view); err != nil {
			return nil, err
		}
		if !view.AskTo.IsZero() {
			if err := readRequestState(ctx, tx, &view, caller); err != nil {
				return nil, err
			}
		}
		out = append(out, view)
	}
	return out, nil
}

func sharedMailboxAddress(ctx context.Context, tx pgx.Tx, connection *ids.UUID) (*string, error) {
	var label *string
	err := tx.QueryRow(ctx, `SELECT account_label FROM capture_connection WHERE id = $1`, connection).Scan(&label)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("activities: naming a shared mailbox that holds a message: %w", err)
	}
	return label, nil
}

// nameMemberHolder fills the member's name and who answers a request to them.
// A member who left is answered for by their stand-in, if the stand-in may open
// this conversation.
func nameMemberHolder(ctx context.Context, tx pgx.Tx, message ids.UUID, view *HeldHolder) error {
	var name, status string
	var archived bool
	err := tx.QueryRow(ctx, `SELECT display_name, status, archived_at IS NOT NULL OR removed_at IS NOT NULL
		  FROM app_user WHERE id = $1`, *view.Seat).Scan(&name, &status, &archived)
	if errors.Is(err, pgx.ErrNoRows) {
		view.Left = true
		return nil
	}
	if err != nil {
		return fmt.Errorf("activities: naming the member who holds a message: %w", err)
	}
	if !archived {
		view.Name = &name
	}
	anchor, found, err := ConversationAnchorTx(ctx, tx, message, *view.Seat)
	if err != nil || !found {
		return err
	}
	view.Anchor = anchor
	switch {
	case status == "active" && !archived:
		view.AskTo = *view.Seat
	case status == "deactivated" && !archived:
		view.Left = true
		var standIn *ids.UUID
		if err := tx.QueryRow(ctx, `SELECT public.standin_for($1, $2)`, anchor, *view.Seat).Scan(&standIn); err != nil {
			return fmt.Errorf("activities: finding who took over a departed member's mail: %w", err)
		}
		if standIn != nil {
			view.AskTo, view.StandIn = *standIn, true
		}
	default:
		view.Left = true
	}
	return nil
}

// readRequestState reads the open and the declined request for this holder and
// conversation. A decline stands for every colleague.
func readRequestState(ctx context.Context, tx pgx.Tx, view *HeldHolder, caller ids.UUID) error {
	rows, err := tx.Query(ctx, `SELECT status, proposed_change, expires_at > now() FROM approval
		 WHERE kind = $1 AND target_entity_type = 'activity' AND target_entity_id = $2
		   AND proposed_change->>'holder_id' = $3
		 ORDER BY created_at DESC`, approvalsubject.KindMailShare, view.Anchor, view.Seat.String())
	if err != nil {
		return fmt.Errorf("activities: reading the requests to share a conversation: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var status string
		var body json.RawMessage
		var live bool
		if err := rows.Scan(&status, &body, &live); err != nil {
			return fmt.Errorf("activities: reading a request to share a conversation: %w", err)
		}
		if status == "rejected" {
			view.Declined, view.Request = true, activitiesapi.EmailHolderRequestDeclined
			return nil
		}
		if status != "pending" || !live || view.AskedAt != nil {
			continue
		}
		var ask approvalsubject.MailShare
		if err := json.Unmarshal(body, &ask); err != nil {
			return fmt.Errorf("activities: decoding a request to share a conversation: %w", err)
		}
		if at, asked := ask.AskedAt(caller); asked {
			view.Request, view.AskedAt = activitiesapi.EmailHolderRequestAsked, &at
		}
	}
	return rows.Err()
}

// HolderViews is what the email read says of each holder to this caller.
func HolderViews(ctx context.Context, held []HeldHolder) []activitiesapi.EmailHolder {
	mayAsk := false
	if actor, ok := principal.Actor(ctx); ok && actor.Type == principal.PrincipalHuman {
		mayAsk = actor.SeatType.CanMutate() && mayUpdateActivities(ctx)
	}
	out := make([]activitiesapi.EmailHolder, 0, len(held))
	for _, h := range held {
		view := activitiesapi.EmailHolder{
			Kind: activitiesapi.EmailHolderKindMember, Name: h.Name, Left: h.Left,
			AskGoesTo: activitiesapi.EmailHolderAskGoesToNobody, Request: h.Request, AskedAt: h.AskedAt,
		}
		switch {
		case h.Seat == nil:
			view.Kind = activitiesapi.EmailHolderKindSharedMailbox
		case h.StandIn:
			view.AskGoesTo = activitiesapi.EmailHolderAskGoesToStandIn
		case !h.AskTo.IsZero():
			view.AskGoesTo = activitiesapi.EmailHolderAskGoesToHolder
		}
		view.CanAsk = mayAsk && !h.AskTo.IsZero() && h.Request == activitiesapi.EmailHolderRequestNone
		out = append(out, view)
	}
	return out
}

// LinkedToTx says the message is filed under the record. An ask names the
// record it was made from only when the message is on it.
func LinkedToTx(ctx context.Context, tx pgx.Tx, message ids.UUID, recordType string, record ids.UUID) (bool, error) {
	target, ok := linkTargetOf(recordType)
	if !ok {
		return false, nil
	}
	var linked bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM activity_link l WHERE l.activity_id = $1 AND `+
		target.linkedSQL("l", 2)+`)`, message, record).Scan(&linked)
	if err != nil {
		return false, fmt.Errorf("activities: reading whether a message is filed under a record: %w", err)
	}
	return linked, nil
}
