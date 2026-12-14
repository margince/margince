// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatlinks

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// FollowedRootsTx says which of roots an active link bound to that one thread
// follows, on the caller's transaction. A link to the whole channel follows no
// root by this answer. The channel is matched without regard to case, because
// Teams spells a team id in either.
func FollowedRootsTx(ctx context.Context, tx pgx.Tx, connection ids.UUID, channel string, roots []string) (map[string]bool, error) {
	rows, err := tx.Query(ctx, `SELECT DISTINCT root_id FROM chat_link
		WHERE connection_id=@connection AND lower(channel_slug)=@channel AND archived_at IS NULL AND status='active' AND root_id = ANY(@roots)`,
		pgx.StrictNamedArgs{connectionKey: connection, channelKey: strings.ToLower(channel), "roots": roots})
	if err != nil {
		return nil, err
	}
	followed, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(followed))
	for _, root := range followed {
		out[root] = true
	}
	return out, nil
}
