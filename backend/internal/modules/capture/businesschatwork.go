// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

type businessChatSettler interface {
	SettleBusinessChat(context.Context, ids.UUID, ids.UUID) error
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
