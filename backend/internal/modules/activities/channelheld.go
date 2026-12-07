// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// A channel reply the engine refused is held the way a refused mail is. It is
// frozen into a held scheduled_send, so its review can offer Send anyway. The
// row keeps the rep's words and the conversation it answers. A resume, or a
// fire after a move to a later moment, sends it through the channel stager.
// The recipient is resolved from the conversation again then.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
)

// payloadVersionChannel marks a frozen channel reply. Its payload is a
// scheduledPayload with ChannelProvider set and no recipients or subject.
const payloadVersionChannel = 3

// errHeldChannelReply refuses a mail-only move of a held channel reply. Its
// review sends it, now or at a later moment, or the rep cancels it.
var errHeldChannelReply = &HeldChannelReplyError{}

// HeldChannelReplyError is errHeldChannelReply's type, so it maps to 422.
type HeldChannelReplyError struct{}

func (*HeldChannelReplyError) Error() string {
	return "a held channel reply is sent from its review with Send anyway, or cancelled"
}

// FieldFault names the held message the caller pointed a mail action at.
func (e *HeldChannelReplyError) FieldFault() (field, code, message string) {
	return "id", "held_channel_reply", e.Error()
}

func freezeChannelReply(m outboundChannelMessage) scheduledPayload {
	files := make([]string, 0, len(m.in.AttachmentIDs))
	for _, id := range m.in.AttachmentIDs {
		files = append(files, id.String())
	}
	frozen := scheduledPayload{
		// Empty rather than absent, so the scheduled list reads an empty list.
		Recipients:      []string{},
		Body:            m.in.Body,
		AttachmentIDs:   files,
		ConsentPurpose:  m.in.ConsentPurpose,
		ChannelProvider: m.provider,
	}
	frozen.Context = string(m.in.Context)
	frozen.MarketingPurpose = m.in.MarketingPurpose
	frozen.OperatorReason = m.in.OperatorReason
	frozen.Evidence = freezeEvidence(m.in.Evidence)
	return frozen
}

func (p scheduledPayload) thawChannel() (SendMessageInput, error) {
	files := make([]ids.UUID, 0, len(p.AttachmentIDs))
	for _, raw := range p.AttachmentIDs {
		id, err := ids.Parse(raw)
		if err != nil {
			return SendMessageInput{}, fmt.Errorf("held reply: attachment id %q: %w", raw, err)
		}
		files = append(files, id)
	}
	claims, err := p.sendClaims.thaw()
	if err != nil {
		return SendMessageInput{}, err
	}
	return SendMessageInput{
		Body:             p.Body,
		AttachmentIDs:    files,
		ConsentPurpose:   p.ConsentPurpose,
		Context:          claims.Context,
		MarketingPurpose: claims.MarketingPurpose,
		OperatorReason:   claims.OperatorReason,
		Evidence:         claims.Evidence,
	}, nil
}

// holdRefusedChannelReply holds a reply the consent engine refused, and
// nothing else, for holdRefusedSend's reason.
func (s *Store) holdRefusedChannelReply(ctx context.Context, m outboundChannelMessage, cause error) heldMessage {
	if !errors.Is(cause, apperrors.ErrConsentNotGranted) {
		return heldMessage{}
	}
	return keptHold(s.holdChannelReplyTx(ctx, m))
}

func (s *Store) holdChannelReplyTx(ctx context.Context, m outboundChannelMessage) (heldMessage, error) {
	actor, err := storekit.Actor(ctx)
	if err != nil {
		return heldMessage{}, err
	}
	if actor.UserID.IsZero() {
		return heldMessage{}, errNoSchedulingUser
	}
	payload, err := json.Marshal(freezeChannelReply(m))
	if err != nil {
		return heldMessage{}, fmt.Errorf("held reply: freezing the refused reply: %w", err)
	}
	origin := FromActivity(m.anchorID)
	prov := provenanceOf(actor)
	held := heldIdentity{
		reason:          HeldSendRefused,
		seat:            actor.UserID,
		principalKind:   principalKind(actor),
		originKind:      originKind(origin),
		agentActorID:    prov.ActorID,
		agentPassportID: prov.PassportID,
		anchor:          nullableAnchor(origin),
		payload:         payload,
		payloadVersion:  payloadVersionChannel,
	}
	recipient := m.conversation.recipient
	account := storekit.ChannelSuppressionAccount(recipient.AccountScope, recipient.ChannelUserID)
	return s.writeHold(ctx, held, prov, "", func(tx pgx.Tx) (bool, error) {
		keys := []storekit.ChannelIdentityKey{{Provider: recipient.Provider, ChannelUserID: account}}
		if err := storekit.LockSubjectKeys(ctx, tx, keys, nil); err != nil {
			return false, err
		}
		return storekit.ChannelIdentitySuppressed(ctx, tx, recipient.Provider, account)
	})
}

// prepareHeldChannel rebuilds the reply a held row froze against the
// conversation as it stands now, and names the row it releases. It answers
// the channel side of the caller's stager, which every send seam passes as
// the mail interface.
//
//nolint:ireturn // the stager is the ChannelDeliveryStager seam the caller already holds behind DeliveryStager
func (s *Store) prepareHeldChannel(
	ctx context.Context, id ids.UUID, held claimedSend, gate ConsentGate, stager DeliveryStager,
) (outboundChannelMessage, ChannelDeliveryStager, error) {
	channel, ok := stager.(ChannelDeliveryStager)
	if !ok {
		return outboundChannelMessage{}, nil, errNoDeliveryStager
	}
	if held.Anchor == nil {
		return outboundChannelMessage{}, nil, errors.New("held reply: a channel reply with no conversation")
	}
	var payload scheduledPayload
	if err := json.Unmarshal(held.Payload, &payload); err != nil {
		return outboundChannelMessage{}, nil, fmt.Errorf("held reply: reading the frozen reply: %w", err)
	}
	in, err := payload.thawChannel()
	if err != nil {
		return outboundChannelMessage{}, nil, err
	}
	message, err := s.prepareChannelReply(ctx, ids.ActivityID{UUID: *held.Anchor}, in, gate, channel)
	if err != nil {
		return outboundChannelMessage{}, nil, err
	}
	message.resuming = id
	return message, channel, nil
}

// resumeHeldChannel is ResumeHeldSend for a held channel reply: prepared with
// no transaction open, then claimed and staged in one.
func (s *Store) resumeHeldChannel(
	ctx context.Context, id ids.UUID, held claimedSend, gate ConsentGate, stager DeliveryStager,
) (crmcontracts.Activity, error) {
	if err := refuseAnotherSeatsHold(ctx, held); err != nil {
		return crmcontracts.Activity{}, err
	}
	message, channel, err := s.prepareHeldChannel(ctx, id, held, gate, stager)
	if err != nil {
		return crmcontracts.Activity{}, err
	}
	var sent crmcontracts.Activity
	err = s.txRetryingLockCycles(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		sent = crmcontracts.Activity{}
		claimed, found, err := s.claimHeldForResume(ctx, tx, id)
		if err != nil {
			return err
		}
		if !found {
			return apperrors.ErrNotFound
		}
		if claimed.RowVersion != held.RowVersion {
			return apperrors.ErrVersionSkew
		}
		if sent, err = s.stageChannelReplyTx(ctx, tx, message, channel); err != nil {
			return err
		}
		if err := s.releaseInTx(ctx, tx, id, ids.UUID(sent.Id), ScheduledStatusHeld); err != nil {
			return err
		}
		if err := s.resolveHeld(ctx, tx, id, HeldResolvedBySending); err != nil {
			return err
		}
		return s.closeReview(ctx, tx, id, ReviewOutcomeSent)
	})
	if err != nil {
		return crmcontracts.Activity{}, err
	}
	return sent, nil
}

// channelContextChanged asks a due channel reply what changedScheduledContext
// asks a due mail: whether the follow-up it answers was settled since. The
// reply-pause check matches on addresses, which a channel reply has none of.
func channelContextChanged(ctx context.Context, tx pgx.Tx, claimed claimedSend) (string, error) {
	var payload scheduledPayload
	if err := json.Unmarshal(claimed.Payload, &payload); err != nil {
		return "", fmt.Errorf("held reply: reading the frozen reply: %w", err)
	}
	in, err := payload.thawChannel()
	if err != nil {
		return "", err
	}
	if claimed.Anchor == nil {
		return "", errors.New("held reply: a channel reply with no conversation")
	}
	return changedScheduledContext(ctx, tx, SendEmailInput{Context: in.Context, Evidence: in.Evidence},
		*claimed.Anchor, claimed.CreatedAt, claimed.RepliesSince)
}

// fireChannelTx sends a channel reply that was moved to a later moment, in
// the fire's transaction.
func (s *Store) fireChannelTx(
	ctx context.Context, tx pgx.Tx, id ids.UUID, claimed claimedSend, gate ConsentGate, stager DeliveryStager,
) (crmcontracts.Activity, error) {
	message, channel, err := s.prepareHeldChannel(ctx, id, claimed, gate, stager)
	if err != nil {
		return crmcontracts.Activity{}, err
	}
	return s.stageChannelReplyTx(ctx, tx, message, channel)
}

// HeldSendAuthorization is the question resuming a held message would ask
// the engine, for a caller that previews it and sends nothing.
func (s *Store) HeldSendAuthorization(
	ctx context.Context, id ids.UUID, gate ConsentGate, stager DeliveryStager,
) (commsauthz.Request, error) {
	held, found, err := s.readHeldForResume(ctx, id)
	if err != nil {
		return commsauthz.Request{}, err
	}
	if !found {
		return commsauthz.Request{}, apperrors.ErrNotFound
	}
	if held.Version != payloadVersionChannel {
		prepared, err := s.PrepareHeldSend(ctx, id, gate, stager)
		return prepared.Authorization(), err
	}
	if err := refuseAnotherSeatsHold(ctx, held); err != nil {
		return commsauthz.Request{}, err
	}
	message, _, err := s.prepareHeldChannel(ctx, id, held, gate, stager)
	if err != nil {
		return commsauthz.Request{}, err
	}
	return message.delivery(ids.ActivityID{}).Authorization, nil
}
