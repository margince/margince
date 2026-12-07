// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// chatThrough names the channel_connection a chat message came through: the
// row itself, or the workspace bot whose own binding names no row, by its
// provider and bot id. The zero value is a message that came through no
// connection.
type chatThrough struct {
	connection ids.UUID
	provider   string
	bot        string
}

func throughConnectionOf(binding connector.ChatBinding) chatThrough {
	if !binding.Connection.IsZero() {
		return chatThrough{connection: binding.Connection}
	}
	// An extension unit keys its records under its own source and has no row.
	if binding.SourceSystem == "" && binding.Ownership == connector.ChatOwnedByWorkspace {
		return chatThrough{provider: binding.Provider, bot: binding.ThreadScope}
	}
	return chatThrough{}
}

// chatEntityTx is the legal entity the connection speaks for, so the consent
// check finds the customer's message for the company that answers it. A bot
// is the one that received the message, even if it was disconnected or
// replaced since. Zero for a message that came through no connection.
func chatEntityTx(ctx context.Context, tx pgx.Tx, through chatThrough) (ids.UUID, error) {
	var query string
	var args []any
	switch {
	case !through.connection.IsZero():
		query, args = `SELECT `+storekit.ChannelEntitySQL("c")+` FROM channel_connection c WHERE c.id = $1`, []any{through.connection}
	case through.bot != "":
		query, args = `SELECT `+storekit.ChannelEntitySQL("c")+` FROM channel_connection c
			WHERE c.provider = $1 AND c.channel_id = $2 AND c.account_id IS NULL AND c.parent_connection_id IS NULL
			ORDER BY c.archived_at IS NULL DESC, c.created_at DESC LIMIT 1`, []any{through.provider, through.bot}
	default:
		return ids.Nil, nil
	}
	var entity *ids.UUID
	err := tx.QueryRow(ctx, query, args...).Scan(&entity)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && entity == nil) {
		return ids.Nil, nil
	}
	if err != nil {
		return ids.Nil, fmt.Errorf("capture: reading the legal entity a chat connection speaks for: %w", err)
	}
	return *entity, nil
}
