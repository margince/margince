// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

type businessChatSettler interface {
	SettleBusinessChat(context.Context, ids.UUID, ids.UUID) error
	SettleSentBusinessReply(context.Context, ids.ActivityID, time.Time) error
}

// WithBusinessChatWork binds the activity owner's reply task writer.
func (s *Sink) WithBusinessChatWork(settler businessChatSettler) *Sink {
	bound := *s
	bound.businessChatWork = settler
	return &bound
}

// SettleBusinessChat runs while ingestion still holds the authenticated connection.
func (s *Sink) SettleBusinessChat(ctx context.Context, link, message ids.UUID) error {
	if s.businessChatWork == nil {
		return nil
	}
	return s.businessChatWork.SettleBusinessChat(ctx, link, message)
}

// SettleSentBusinessReply settles the work a reply sent from Margince answered,
// as of the time the account's copy says it went.
func (s *Sink) SettleSentBusinessReply(ctx context.Context, reply ids.ActivityID, sentAt time.Time) error {
	if s.businessChatWork == nil {
		return nil
	}
	return s.businessChatWork.SettleSentBusinessReply(ctx, reply, sentAt)
}
