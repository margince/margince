// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// stampBusinessReply offers a reply on each readable message of a business
// conversation Margince answers as the account, and on its open reply task.
// The offer carries the reason the send would refuse it, from the same rule.
func stampBusinessReply(ctx context.Context, tx pgx.Tx, page []crmcontracts.Activity, asOf time.Time) error {
	sender, ok := principal.Actor(ctx)
	if !ok {
		return nil
	}
	offers := make(map[string]*crmcontracts.ActivityBusinessReply)
	for i := range page {
		conversation, anchor, offered := businessReplyAnchor(page[i])
		if !offered {
			continue
		}
		offer, seen := offers[conversation]
		if !seen {
			made, takesReply, err := businessReplyOfferTx(ctx, tx, sender, anchor, asOf)
			if err != nil {
				return err
			}
			if takesReply {
				offer = &made
			}
			offers[conversation] = offer
		}
		page[i].BusinessReply = offer
	}
	return nil
}

// businessReplyAnchor names the conversation a row offers a reply into, and
// the message that reply answers. A reply task names its message only.
func businessReplyAnchor(row crmcontracts.Activity) (conversation string, anchor ids.UUID, offered bool) {
	if row.ContentState != nil && *row.ContentState != crmcontracts.ActivityContentStateAvailable {
		return "", ids.Nil, false
	}
	if row.Kind == crmcontracts.ActivityKindTask {
		open := row.IsDone == nil || !*row.IsDone
		if !open || row.SourceActivityId == nil || row.SourceSystem == nil || *row.SourceSystem != provenance.BusinessReplyTaskSource {
			return "", ids.Nil, false
		}
		return "task:" + row.SourceActivityId.String(), ids.UUID(*row.SourceActivityId), true
	}
	if row.Kind != crmcontracts.ActivityKindMessage || row.ChannelProvider == nil || row.ThreadKey == nil ||
		!connector.RepliesIntoBusinessChat(string(*row.ChannelProvider), *row.ThreadKey) {
		return "", ids.Nil, false
	}
	return *row.ThreadKey, ids.UUID(row.Id), true
}

// businessReplyOfferTx is the reply sender may send from anchor at asOf: the
// anchor, and why the send would refuse it. takesReply is false when the
// anchor's conversation takes no reply from Margince at all.
func businessReplyOfferTx(ctx context.Context, tx pgx.Tx, sender principal.Principal, anchor ids.UUID, asOf time.Time) (offer crmcontracts.ActivityBusinessReply, takesReply bool, err error) {
	reply, err := readBusinessReplyTx(ctx, tx, anchor, sender.UserID)
	if err != nil || !connector.RepliesIntoBusinessChat(reply.provider, reply.threadKey) {
		return offer, false, err
	}
	offer = crmcontracts.ActivityBusinessReply{AnchorId: openapi_types.UUID(anchor), WindowClosesAt: reply.windowClosesAt()}
	refused := connector.AllowChannelSend(connector.PurposeReply, reply.provider, reply.threadKey, reply.standing(sender, asOf))
	if refused == nil {
		return offer, true, nil
	}
	if _, readOnly := errors.AsType[*connector.CaptureOnlyConversationError](refused); readOnly {
		return offer, false, nil
	}
	// On a conversation that takes replies, every refusal of the rule names its reason.
	why, ok := errors.AsType[*connector.BusinessReplyRefusedError](refused)
	if !ok {
		return offer, false, refused
	}
	offer.Refusal = new(crmcontracts.ActivityBusinessReplyRefusal(why.Reason))
	return offer, true, nil
}
