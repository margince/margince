// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// SendMessage runs the governed channel reply. Its checks run in SendEmail's
// order, so authorization refuses before anything else answers. Then the
// outbound activity and its delivery are written in one transaction. A reply
// the engine refuses is held, so its review offers Send anyway.
func (s *Store) SendMessage(ctx context.Context, anchorID ids.ActivityID, in SendMessageInput, gate ConsentGate, stager ChannelDeliveryStager) (crmcontracts.Activity, error) {
	message, err := s.prepareChannelReply(ctx, anchorID, in, gate, stager)
	if err != nil {
		return crmcontracts.Activity{}, err
	}
	var sent crmcontracts.Activity
	err = s.txRetryingLockCycles(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		var err error
		sent, err = s.stageChannelReplyTx(ctx, tx, message, stager)
		return err
	})
	if err != nil {
		return crmcontracts.Activity{}, s.answerChannelRefusal(ctx, message, stager, err)
	}
	return sent, nil
}

// prepareChannelReply runs every read and check before the write, with no
// transaction open, as PrepareSend does for mail.
func (s *Store) prepareChannelReply(
	ctx context.Context, anchorID ids.ActivityID, in SendMessageInput, gate ConsentGate, stager ChannelDeliveryStager,
) (outboundChannelMessage, error) {
	anchor, err := s.GetActivity(ctx, anchorID, storekit.LiveOnly)
	if err != nil {
		return outboundChannelMessage{}, err
	}
	if err := auth.Require(ctx, "activity", principal.ActionCreate); err != nil {
		return outboundChannelMessage{}, err
	}
	// The wiring guards come after authorization: a caller who may not send
	// learns nothing about how this installation is wired.
	if gate == nil {
		return outboundChannelMessage{}, fmt.Errorf("channel send path has no consent authority wired: %w", apperrors.ErrConsentNotGranted)
	}
	if stager == nil {
		return outboundChannelMessage{}, errNoDeliveryStager
	}
	if s.reachability == nil {
		return outboundChannelMessage{}, errNoChannelReachability
	}
	if strings.TrimSpace(in.Body) == "" {
		return outboundChannelMessage{}, errEmptyMessageBody
	}
	// The transport is read from the anchor, never derived from its kind.
	provider, err := s.channelProviderOf(ctx, anchorID)
	if err != nil {
		return outboundChannelMessage{}, err
	}
	if provider == "" {
		return outboundChannelMessage{}, &NotAChannelConversationError{Kind: string(anchor.Kind)}
	}
	conversation, err := s.resolveConversation(ctx, anchorID, provider)
	if err != nil {
		return outboundChannelMessage{}, err
	}
	entity, err := s.channelSendingEntity(ctx, provider, conversation)
	if err != nil {
		return outboundChannelMessage{}, err
	}
	// Files resolve to snapshots under the sender's own read gate. One that
	// cannot be resolved refuses the whole reply, so none goes with fewer files.
	files, err := s.PreviewSendAttachments(ctx, in.AttachmentIDs)
	if err != nil {
		return outboundChannelMessage{}, err
	}
	return outboundChannelMessage{
		in: in, provider: provider, conversation: conversation,
		links: inheritedLinks(anchor), files: files, anchorID: anchorID, entity: entity,
	}, nil
}

// stageChannelReplyTx writes the outbound activity and stages its delivery in
// the caller's transaction.
func (s *Store) stageChannelReplyTx(
	ctx context.Context, tx pgx.Tx, message outboundChannelMessage, stager ChannelDeliveryStager,
) (crmcontracts.Activity, error) {
	// Queues before any thread row, as SendPreparedTx does: staging holds the
	// thread's lock to the commit and never waits for it.
	if err := storekit.WaitActivityThreadTx(ctx, tx, message.anchorID.UUID); err != nil {
		return crmcontracts.Activity{}, err
	}
	// The staged delivery names the anchor's conversation and its contact, so
	// this transaction reads records and carries the row-scope gate itself.
	if err := auth.EnsureActivityContentVisible(ctx, tx, message.anchorID.UUID); err != nil {
		return crmcontracts.Activity{}, err
	}
	if err := FromActivity(message.anchorID).holdReplyAnchor(ctx, tx); err != nil {
		return crmcontracts.Activity{}, err
	}
	business := message.conversation.business
	if err := business.lockLinkTx(ctx, tx); err != nil {
		return crmcontracts.Activity{}, err
	}
	record := message.activity()
	record.answers = &message.anchorID.UUID
	sent, _, err := logActivityInTx(ctx, tx, record)
	if err != nil {
		return crmcontracts.Activity{}, err
	}
	id := ids.From[ids.ActivityKind](ids.UUID(sent.Id))
	if err := stager.StageChannelTx(ctx, tx, message.delivery(id)); err != nil {
		return crmcontracts.Activity{}, err
	}
	if err := fileSentUploadsTx(ctx, tx, id, message.files, categoryMessageAttachment); err != nil {
		return crmcontracts.Activity{}, err
	}
	// The reply is read again once a file or the account's readers changed it,
	// so the answer shows what was committed.
	if business != nil {
		if err := followAccountReadersTx(ctx, tx, id); err != nil {
			return crmcontracts.Activity{}, err
		}
	} else if len(message.files) == 0 {
		return sent, nil
	}
	return readActivityAt(ctx, tx, id, storekit.LiveOnly, s.now())
}

// followAccountReadersTx gives a reply sent as a business account the readers
// of the account's own messages. Staging recorded the reply as the account's
// import, so the audience derives as theirs does and follows the reader team.
// A reply with no import row would be read by everyone, so it is refused.
func followAccountReadersTx(ctx context.Context, tx pgx.Tx, reply ids.ActivityID) error {
	imported, err := activityWasImported(ctx, tx, reply)
	if err != nil {
		return err
	}
	if !imported {
		return errBusinessReplyNotImported
	}
	return RecomputeAudienceTx(ctx, tx, reply)
}

// errBusinessReplyNotImported is a staging seam that did not record a business
// reply as the account's import: a composition defect, answered as a 500.
var errBusinessReplyNotImported = errors.New("activities: the business reply was staged without the account's import row")

// answerChannelRefusal is answerRefusal for a channel reply. A consent refusal
// is held first, because the review's foreign key names the held row.
func (s *Store) answerChannelRefusal(ctx context.Context, message outboundChannelMessage, stager ChannelDeliveryStager, err error) error {
	held := s.holdRefusedChannelReply(ctx, message, err)
	if held.erased {
		return err
	}
	refusal := recordChannelRefusal(ctx, stager, err, held.id)
	if held.reused {
		refusal = &repeatedSendError{refusal: refusal}
	}
	return refusal
}

// channelSendingEntity is the legal entity a channel reply speaks for. A business reply goes
// out through the account's own link, which the conversation already proved
// live. Any other reply needs the workspace bot, or it would park unseen.
func (s *Store) channelSendingEntity(ctx context.Context, provider string, conversation channelConversation) (ids.UUID, error) {
	if conversation.business != nil {
		return conversation.business.entity, nil
	}
	capable, err := s.canSend(ctx, provider)
	if err != nil {
		return ids.Nil, err
	}
	if !capable {
		return ids.Nil, &ChannelNotSendCapableError{Provider: provider}
	}
	var entity ids.UUID
	err = s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		entity, err = storekit.WorkspaceBotEntity(ctx, tx, provider)
		return err
	})
	return entity, err
}
