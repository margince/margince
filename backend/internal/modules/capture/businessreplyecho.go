// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// ErrBusinessReplyInFlight defers the account's copy of a message while a
// reply to the same conversation is being sent. The copy may be that reply's.
// Filed now, it would land as a second message.
var ErrBusinessReplyInFlight = errors.New("capture: a reply to this business conversation is still being sent")

// ErrBusinessReplyCopyRaced is a copy that lost its reply to another copy of the
// same message. Its filing rolls back and is tried again; nothing is failing.
var ErrBusinessReplyCopyRaced = errors.New("capture: another copy of the account's message took this reply")

// BusinessReplyEcho files the reply that the account's copy of a sent message
// copies under the copy's natural key, in the capture transaction. body and
// copiedAt are the copy's text and the provider's time for it. It answers the
// reply, or whether a send to the conversation is still in flight. compose
// joins comms' deliveries to activities' filing.
type BusinessReplyEcho func(
	ctx context.Context, tx pgx.Tx, seat ids.UUID, network, conversation, providerMessageID, body string, copiedAt time.Time,
	key connector.NaturalKey,
) (reply ids.ActivityID, inFlight bool, err error)

// WithBusinessReplyEcho returns a copy that folds a business account's copy
// of a reply sent from Margince onto that reply.
func (s *Sink) WithBusinessReplyEcho(echo BusinessReplyEcho) *Sink {
	out := *s
	out.businessReplyEcho = echo
	return &out
}

// businessEcho is an outbound message a business account's link reported.
// adopted is the reply it was found to copy, set during the capture.
type businessEcho struct {
	network, conversation, messageID, body string
	copiedAt                               time.Time
	adopted                                ids.ActivityID
}

type businessEchoKey struct{}

// withBusinessEcho marks a capture as an outbound business message, which may
// be the copy of a reply Margince sent.
func withBusinessEcho(ctx context.Context, binding connector.ChatBinding, msg connector.ChatMessage, threadKey string) context.Context {
	_, conversation, ok := connector.BusinessConversation(binding.Provider, threadKey)
	if !ok || msg.Direction != connector.DirectionOutbound || msg.IdempotencyKey == "" {
		return ctx
	}
	return context.WithValue(ctx, businessEchoKey{}, &businessEcho{
		network: binding.Provider, conversation: conversation, messageID: msg.IdempotencyKey, body: msg.Body,
		copiedAt: msg.OccurredAt,
	})
}

// adoptedBusinessReply is the reply this capture's message was found to copy.
func adoptedBusinessReply(ctx context.Context) ids.ActivityID {
	if echo, ok := ctx.Value(businessEchoKey{}).(*businessEcho); ok {
		return echo.adopted
	}
	return ids.ActivityID{}
}

// adoptBusinessReplyEchoTx runs before the capture's merge lock, so the copy
// is then written under a key the reply already holds and replays onto it.
func (s *Sink) adoptBusinessReplyEchoTx(ctx context.Context, tx pgx.Tx, rec connector.NormalizedRecord) error {
	echo, ok := ctx.Value(businessEchoKey{}).(*businessEcho)
	seat, onSeat := chatSeatOf(ctx)
	if !ok || !onSeat || s.businessReplyEcho == nil {
		return nil
	}
	reply, inFlight, err := s.businessReplyEcho(ctx, tx, seat, echo.network, echo.conversation, echo.messageID, echo.body, echo.copiedAt, rec.NaturalKey)
	if err != nil {
		return err
	}
	if reply.IsZero() && inFlight {
		return ErrBusinessReplyInFlight
	}
	echo.adopted = reply
	return nil
}
