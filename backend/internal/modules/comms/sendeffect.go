// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package comms

import (
	"context"
	"log/slog"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// SentEffect is a domain change that waits on a message being handed to the
// mail provider. It is told the message id this system minted for the delivery.
// It runs only after the delivery's close has committed. So it must be derivable
// from that delivery alone, and a periodic pass must be able to repeat it.
type SentEffect func(ctx context.Context, messageID string) error

// WithSentEffect adds an effect that runs once the provider took a message,
// also when its receipt was lost.
func WithSentEffect(effect SentEffect) StoreOption {
	return func(s *Store) { s.sentEffect = effect }
}

// settleAccepted runs what waits on a message the provider took, after the
// delivery's close committed. Each step logs its own failure.
func (s *Store) settleAccepted(ctx context.Context, sent sentReceipt) {
	s.admitSentParties(ctx, sent.activity)
	s.applySentEffect(ctx, sent.staged)
	s.settleSentReply(ctx, sent)
}

// applySentEffect runs the effect after the close committed, so a failing
// effect can never undo it and mail the recipient a second time. A
// failure is logged; the owner's periodic pass applies the effect again.
func (s *Store) applySentEffect(ctx context.Context, messageID string) {
	if s.sentEffect == nil || messageID == "" {
		return
	}
	ctx, cancel := detachedWrite(ctx)
	defer cancel()
	if err := s.sentEffect(ctx, messageID); err != nil {
		slog.ErrorContext(ctx, "a change waiting on a sent message did not apply; its periodic pass retries it",
			"message_id", messageID, "cause", err)
	}
}

// WithSentReplySettlement adds what a reply sent as a business account settles
// once the network took it: the conversation's reply task.
func WithSentReplySettlement(settle func(context.Context, ids.ActivityID, time.Time) error) StoreOption {
	return func(s *Store) { s.sentReply = settle }
}

// sentAsAccountSQL is whether a delivery row is a channel reply sent as a
// business account's seat.
const sentAsAccountSQL = `channel_user_id IS NOT NULL AND connection_id IS NOT NULL`

// settleSentReply runs only for a reply the provider took, so a refused reply
// keeps its task open. A failure leaves the task open too, and
// the account's copy of the reply settles it when it arrives.
func (s *Store) settleSentReply(ctx context.Context, sent sentReceipt) {
	if s.sentReply == nil || !sent.asAccount {
		return
	}
	ctx, cancel := detachedWrite(ctx)
	defer cancel()
	if err := s.sentReply(ctx, sent.activity, sent.sentAt); err != nil {
		slog.ErrorContext(ctx, "a sent business reply left its reply task open", "activity_id", sent.activity, "cause", err)
	}
}
