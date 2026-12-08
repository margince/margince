// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// PollNow queues one bot's poll in the caller's transaction. A bot that connects
// or takes a new token is then read before the next poll sweep.
type PollNow func(ctx context.Context, tx pgx.Tx, connection ids.UUID) error

// WithPollNow returns a copy that queues a Telegram bot's poll as it connects
// or takes a new token. Without one, the next sweep polls it.
func (s *ChannelStore) WithPollNow(poll PollNow) *ChannelStore {
	next := *s
	next.pollNow = poll
	return &next
}

// WithPollNow returns a copy whose store queues a Telegram bot's poll as it
// connects. A transport that was never composed stays uncomposed.
func (h ChannelHandlers) WithPollNow(poll PollNow) ChannelHandlers {
	if h.store == nil {
		return h
	}
	h.store = h.store.WithPollNow(poll)
	return h
}

// pollNowTx queues the poll only for a provider Margince polls; the others
// push their events.
func (s *ChannelStore) pollNowTx(ctx context.Context, tx pgx.Tx, provider string, connection ids.UUID) error {
	if s.pollNow == nil || provider != ProviderTelegram {
		return nil
	}
	return s.pollNow(ctx, tx, connection)
}
