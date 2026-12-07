// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// chatThrough names the channel_connection a chat message came through: the
// row itself, or the provider of the workspace's own bot, whose binding names
// no row. The zero value is a message that came through no connection.
type chatThrough struct {
	connection ids.UUID
	bot        string
}

func throughConnectionOf(binding connector.ChatBinding) chatThrough {
	if !binding.Connection.IsZero() {
		return chatThrough{connection: binding.Connection}
	}
	// An extension unit keys its records under its own source and has no row.
	if binding.SourceSystem == "" && binding.Ownership == connector.ChatOwnedByWorkspace {
		return chatThrough{bot: binding.Provider}
	}
	return chatThrough{}
}

// chatEntityTx is the legal entity the connection speaks for, so the consent
// check finds the customer's message for the company that answers it. Zero for
// a message that came through no connection.
func chatEntityTx(ctx context.Context, tx pgx.Tx, through chatThrough) (ids.UUID, error) {
	if through.bot != "" {
		return storekit.WorkspaceBotEntity(ctx, tx, through.bot)
	}
	if through.connection.IsZero() {
		return ids.Nil, nil
	}
	var entity *ids.UUID
	if err := tx.QueryRow(ctx, `SELECT `+storekit.ChannelEntitySQL("c")+` FROM channel_connection c WHERE c.id = $1`,
		through.connection).Scan(&entity); err != nil {
		return ids.Nil, fmt.Errorf("capture: reading the legal entity a chat connection speaks for: %w", err)
	}
	if entity == nil {
		return ids.Nil, nil
	}
	return *entity, nil
}
