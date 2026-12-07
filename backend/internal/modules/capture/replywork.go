// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// ReplyWorkCloser closes the open reply tasks of a business account whose
// connection stops being live in this transaction. Compose supplies it, because
// the tasks belong to the activities module. A nil closer closes nothing.
type ReplyWorkCloser func(ctx context.Context, tx pgx.Tx, account ids.UUID) error

func (c ReplyWorkCloser) closeTx(ctx context.Context, tx pgx.Tx, account ids.UUID) error {
	if c == nil {
		return nil
	}
	return c(ctx, tx, account)
}

// WithReplyWorkCloser returns a copy of the store that closes an account's
// reply tasks when it disconnects the account.
func (s *ChannelStore) WithReplyWorkCloser(closer ReplyWorkCloser) *ChannelStore {
	next := *s
	next.replyWork = closer
	return &next
}
