// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/deliverystop"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// DeliveryRefusal is a refusal to stop or retry a fired message's delivery. It
// answers 409 with a sentence the sender can act on.
type DeliveryRefusal struct{ code, message string }

func (e *DeliveryRefusal) Error() string { return e.message }

// MessageFault names the condition and says what the sender can do about it.
func (e *DeliveryRefusal) MessageFault() (code, message string) { return e.code, e.message }

// Unwrap gives the refusal its 409 status.
func (e *DeliveryRefusal) Unwrap() error { return apperrors.ErrConflict }

var (
	// ErrSendOnItsWay refuses to stop a delivery an attempt holds or has begun
	// handing to the provider.
	ErrSendOnItsWay = &DeliveryRefusal{"send_on_its_way", "This message is on its way and can no longer be stopped."}
	// ErrSendNotWaiting refuses an action on a message whose delivery is not
	// waiting for another attempt: it is sent, parked or already stopped.
	ErrSendNotWaiting = &DeliveryRefusal{"send_not_waiting", "This message is no longer waiting to be delivered."}
	// ErrAttemptRunning refuses to run a delivery now while an attempt is
	// running: the attempt is the retry, and a second one is not queued.
	ErrAttemptRunning = &DeliveryRefusal{"attempt_running", "An attempt is running right now. Check this message again in a moment."}
	// ErrDraftPlaceTaken refuses to stop a message when the sender already
	// holds a draft in the place it was written from. One draft fits there.
	ErrDraftPlaceTaken = &DeliveryRefusal{
		"draft_place_taken",
		"You already have a draft where this message was written. Send or discard that draft, then stop this message.",
	}
	// ErrNoDraftPlace refuses to stop a message that names no place to return to.
	ErrNoDraftPlace = &DeliveryRefusal{
		"no_draft_place",
		"This message was not written from a place that keeps drafts, so it cannot be stopped.",
	}
)

// unsentCopyReason is the archive's recorded reason for the saved copy of a
// message its sender stopped.
const unsentCopyReason = "sender_stopped_delivery"

// DeliveryStop stops the queued delivery of a message in the caller's
// transaction. It belongs to comms and the job runner, which this module may
// not import, so compose supplies it.
type DeliveryStop func(ctx context.Context, tx pgx.Tx, delivery ids.UUID) error

// WithdrawnDraft is the draft a withdrawn message comes back as. It is resolved
// before the withdrawal's transaction opens, because resolving its files reads
// through the pool and would hold a second connection beside the transaction.
type WithdrawnDraft struct {
	send    ids.UUID
	anchor  MailDraftAnchor
	content MailDraftContent
}

// PrepareWithdrawal resolves the draft a fired message would come back as,
// refusing first what WithdrawUndeliveredTx would refuse for this row.
func (s *Store) PrepareWithdrawal(ctx context.Context, row ScheduledSend) (WithdrawnDraft, error) {
	if err := requireHumanSender(ctx); err != nil {
		return WithdrawnDraft{}, err
	}
	if err := stopRefusal(row); err != nil {
		return WithdrawnDraft{}, err
	}
	anchor, ok := draftPlaceOf(row)
	if !ok {
		return WithdrawnDraft{}, ErrNoDraftPlace
	}
	frozen, err := frozenDraftContent(row)
	if err != nil {
		return WithdrawnDraft{}, err
	}
	content, _, err := s.prepareDraft(ctx, anchor, frozen)
	if err != nil {
		return WithdrawnDraft{}, err
	}
	return WithdrawnDraft{send: row.ID, anchor: anchor, content: content}, nil
}

// WithdrawUndeliveredTx takes a fired message back before it reached the
// provider. It stops the delivery through stop and ends the scheduled row as
// cancelled. It archives the email written at release and files draft as its
// sender's draft. Only the human sender reaches it.
//
// A message whose handover has started is refused, because the provider may
// already have it (stopRefusal).
func (s *Store) WithdrawUndeliveredTx(ctx context.Context, tx pgx.Tx, draft WithdrawnDraft, stop DeliveryStop) error {
	if err := requireHumanSender(ctx); err != nil {
		return err
	}
	row, delivery, err := lockWaitingDeliveryTx(ctx, tx, draft.send, stopRefusal)
	if err != nil {
		return err
	}
	// The mail before its delivery, the order a thread merge takes them in.
	if _, err := storekit.LockRow(ctx, tx, "activity", row.ActivityID, storekit.IncludeArchived); err != nil {
		return err
	}
	if err := stop(ctx, tx, delivery); err != nil {
		return err
	}
	return s.closeWithdrawnTx(ctx, tx, row, draft)
}

// requireHumanSender admits the signed-in human who may change activities. The
// row's own sender rule is the read in lockWaitingDeliveryTx.
func requireHumanSender(ctx context.Context) error {
	actor, ok := principal.Actor(ctx)
	if !ok || actor.Type != principal.PrincipalHuman || actor.UserID.IsZero() {
		return apperrors.ErrPermissionDenied
	}
	return auth.Require(ctx, "activity", principal.ActionUpdate)
}

// WaitingDeliveryTx names the delivery of a fired message that waits for
// another attempt, for the sender who asks to run it now. It admits a message
// whose handover has started. That attempt first asks the provider whether the
// message already arrived, or parks where the provider cannot tell.
func (s *Store) WaitingDeliveryTx(ctx context.Context, tx pgx.Tx, id ids.UUID) (ids.UUID, error) {
	if err := requireHumanSender(ctx); err != nil {
		return ids.UUID{}, err
	}
	_, delivery, err := lockWaitingDeliveryTx(ctx, tx, id, waitingRefusal)
	return delivery, err
}

// waitingRefusal says why a message's delivery cannot be hurried, or nil when
// it waits for another attempt.
func waitingRefusal(row ScheduledSend) error {
	if row.Status != ScheduledStatusReleased || row.DeliveryStatus != "in_progress" || row.frozen.ChannelProvider != "" {
		return ErrSendNotWaiting
	}
	// A message an agent wrote stays the agent's; its seat may not take it back.
	if row.PrincipalKind != string(principal.PrincipalHuman) {
		return ErrSendNotWaiting
	}
	return nil
}

// stopRefusal says why a message's delivery cannot be stopped, or nil when it
// waits for another attempt and no attempt began the handover.
func stopRefusal(row ScheduledSend) error {
	if err := waitingRefusal(row); err != nil {
		return err
	}
	if !deliverystop.Allowed(deliverystop.State{Waiting: true, Handover: row.DeliveryHandoverStarted}) {
		return ErrSendOnItsWay
	}
	return nil
}

// lockWaitingDeliveryTx locks a fired message the caller sent and returns it
// with its current delivery, unless refuse turns the locked row away. A message
// that is not the caller's answers 404.
func lockWaitingDeliveryTx(ctx context.Context, tx pgx.Tx, id ids.UUID, refuse func(ScheduledSend) error) (ScheduledSend, ids.UUID, error) {
	if _, err := readScheduledSendTx(ctx, tx, id); err != nil {
		return ScheduledSend{}, ids.UUID{}, err
	}
	if _, err := tx.Exec(ctx, `SELECT 1 FROM scheduled_send WHERE id = $1 FOR UPDATE`, id); err != nil {
		return ScheduledSend{}, ids.UUID{}, fmt.Errorf("scheduled send: locking before stopping its delivery: %w", err)
	}
	row, err := readScheduledSendTx(ctx, tx, id)
	if err != nil {
		return ScheduledSend{}, ids.UUID{}, err
	}
	if err := refuse(row); err != nil {
		return ScheduledSend{}, ids.UUID{}, err
	}
	var delivery ids.UUID
	if err := tx.QueryRow(ctx, `SELECT `+currentDeliverySQL+` FROM scheduled_send WHERE id = $1`, id).Scan(&delivery); err != nil {
		return ScheduledSend{}, ids.UUID{}, fmt.Errorf("scheduled send: reading its current delivery: %w", err)
	}
	return row, delivery, nil
}

// closeWithdrawnTx writes the activities side of a withdrawal: the row, the
// email the release saved, and the sender's draft.
func (s *Store) closeWithdrawnTx(ctx context.Context, tx pgx.Tx, row ScheduledSend, draft WithdrawnDraft) error {
	tag, err := tx.Exec(ctx, `
		UPDATE scheduled_send SET status = 'cancelled', version = version + 1, updated_at = now()
		 WHERE id = $1 AND status = 'released'`, row.ID)
	if err != nil {
		return fmt.Errorf("scheduled send: ending a withdrawn message: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return apperrors.ErrVersionSkew
	}
	if _, err := storekit.Audit(ctx, tx, "cancel", "scheduled_send", row.ID,
		map[string]any{fieldStatus: ScheduledStatusReleased},
		map[string]any{fieldStatus: ScheduledStatusCancelled}); err != nil {
		return err
	}
	if _, err := archiveActivityInTx(ctx, tx, ids.ActivityID{UUID: row.ActivityID}, nil, collectArchiveOptions([]ArchiveOption{archiveUnsentCopy()}), s.now()); err != nil {
		return err
	}
	return returnToDraftsTx(ctx, tx, draft)
}

// returnToDraftsTx files the frozen message as its sender's draft for the place
// it was written from, so nothing they typed is lost.
func returnToDraftsTx(ctx context.Context, tx pgx.Tx, draft WithdrawnDraft) error {
	author, err := draftAuthor(ctx)
	if err != nil {
		return err
	}
	if err := ensureDraftAnchorVisible(ctx, tx, draft.anchor); err != nil {
		return err
	}
	if _, err := insertMailDraft(ctx, tx, author, draft.anchor, draft.content); err != nil {
		if errors.Is(err, apperrors.ErrVersionSkew) {
			return ErrDraftPlaceTaken
		}
		return err
	}
	return nil
}

// draftPlaceOf is the place a draft of this message belongs: the message a reply
// answers, or the first record an account-started message was filed under.
func draftPlaceOf(row ScheduledSend) (MailDraftAnchor, bool) {
	if row.OriginKind == originKindReply {
		return MailDraftAnchor{Type: activitiesapi.MailDraftAnchorTypeActivity, ID: row.Anchor.UUID}, !row.Anchor.IsZero()
	}
	for _, link := range row.Links {
		anchor := MailDraftAnchor{Type: activitiesapi.MailDraftAnchorType(link.EntityType), ID: link.EntityID}
		if checkDraftAnchor(anchor) == nil {
			return anchor, true
		}
	}
	return MailDraftAnchor{}, false
}

// frozenDraftContent is the composer state a frozen message comes back as.
// prepareDraft then drops a mailbox the sender may no longer send from.
func frozenDraftContent(row ScheduledSend) (MailDraftContent, error) {
	attachments := make([]ids.UUID, 0, len(row.frozen.AttachmentIDs))
	for _, raw := range row.frozen.AttachmentIDs {
		id, err := ids.Parse(raw)
		if err != nil {
			return MailDraftContent{}, fmt.Errorf("scheduled send: attachment id %q of a frozen message: %w", raw, err)
		}
		attachments = append(attachments, id)
	}
	from, err := frozenID("sending mailbox", row.frozen.FromConnection)
	if err != nil {
		return MailDraftContent{}, err
	}
	return MailDraftContent{
		FromConnection:     from,
		To:                 ToRecipients(row.Recipients, row.Cc, row.Bcc),
		Cc:                 row.Cc,
		Bcc:                row.Bcc,
		Subject:            row.Subject,
		Body:               row.Body,
		HTMLBody:           row.frozen.HTMLBody,
		AttachmentIDs:      attachments,
		Context:            row.Context,
		RecipientCountries: row.Evidence.RecipientCountries,
	}, nil
}
