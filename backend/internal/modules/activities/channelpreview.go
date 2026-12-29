// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// DecodeSendMessageRequest keeps preview consent claims subject to the send path's parser.
func DecodeSendMessageRequest(req activitiesapi.SendMessageRequest) (SendMessageInput, error) {
	claimed, err := sendContextFrom((*string)(req.CommunicationContext), req.MarketingPurpose, req.OperatorReason, req.Evidence)
	if err != nil {
		return SendMessageInput{}, err
	}
	// No key claims nothing: the engine takes the category from the record, and an empty key authorizes nothing.
	return SendMessageInput{
		Body: req.Body, AttachmentIDs: attachmentIDsFrom(req.AttachmentIds), ConsentPurpose: optional.OrEmpty(req.ConsentPurpose),
		Context: claimed.category, MarketingPurpose: claimed.marketing, OperatorReason: claimed.reason, Evidence: claimed.evidence,
	}, nil
}

// ChannelReplyPreview binds the reply destination to the readable anchor, not caller-supplied routing.
type ChannelReplyPreview struct {
	Provider  string
	Recipient connector.ChannelIdentity
	Links     []ActivityLinkInput
}

// PreviewChannelReply checks the destination and authority without sending a message.
func (s *Store) PreviewChannelReply(ctx context.Context, anchorID ids.ActivityID) (ChannelReplyPreview, error) {
	anchor, err := s.GetActivity(ctx, anchorID, storekit.LiveOnly)
	if err != nil {
		return ChannelReplyPreview{}, err
	}
	if err := auth.Require(ctx, "activity", principal.ActionCreate); err != nil {
		return ChannelReplyPreview{}, err
	}
	if s.reachability == nil {
		return ChannelReplyPreview{}, errNoChannelReachability
	}
	provider, err := s.channelProviderOf(ctx, anchorID)
	if err != nil {
		return ChannelReplyPreview{}, err
	}
	if provider == "" {
		return ChannelReplyPreview{}, &NotAChannelConversationError{Kind: string(anchor.Kind)}
	}
	conversation, err := s.resolveConversation(ctx, anchorID, provider)
	if err != nil {
		return ChannelReplyPreview{}, err
	}
	return ChannelReplyPreview{Provider: provider, Recipient: conversation.recipient, Links: inheritedLinks(anchor)}, nil
}

// PreviewChannelSend asks about the destination the real sender resolves.
func (s *Store) PreviewChannelSend(ctx context.Context, anchorID ids.ActivityID, in SendMessageInput) (commsauthz.Request, error) {
	reply, err := s.PreviewChannelReply(ctx, anchorID)
	if err != nil {
		return commsauthz.Request{}, err
	}
	if _, err := s.PreviewSendAttachments(ctx, in.AttachmentIDs); err != nil {
		return commsauthz.Request{}, err
	}
	message := outboundChannelMessage{
		in: in, provider: reply.Provider,
		conversation: channelConversation{recipient: reply.Recipient}, links: reply.Links, anchorID: anchorID,
	}
	return message.delivery(ids.ActivityID{}).Authorization, nil
}
