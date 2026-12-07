// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

// filedChatEntitySQL is the legal entity of the connection that filed the
// chat message aliased a. That is the business account its row names, or the
// bot whose own thread key it carries ("<provider>:<bot id>:<chat>").
var filedChatEntitySQL = `coalesce(
	(SELECT ` + storekit.ChannelEntitySQL("link") + ` FROM channel_connection link WHERE link.id = a.business_chat_link_id),
	(SELECT ` + storekit.ChannelEntitySQL("bot") + ` FROM channel_connection bot
	  WHERE bot.provider = a.channel_provider AND bot.account_id IS NULL AND bot.parent_connection_id IS NULL
	    AND starts_with(a.thread_key, bot.provider || ':' || bot.channel_id || ':')
	  ORDER BY bot.archived_at IS NULL DESC, bot.created_at DESC LIMIT 1))`

// unstampedChatsSQL selects messages a chat connection filed before capture
// stamped its legal entity on them. A row under a retention hold refuses
// every write, so it is left as it is.
var unstampedChatsSQL = `FROM activity a WHERE a.legal_entity_id IS NULL AND a.restricted_at IS NULL AND a.kind = '` + KindMessage + `'
	AND a.source_system = a.channel_provider AND ` + filedChatEntitySQL + ` IS NOT NULL`

// ChatEntitiesDataTask stamps older chat messages with the legal entity of
// their connection. The consent check then reads a customer's message to the
// bot as written to that company.
func ChatEntitiesDataTask() datatask.Task {
	return datatask.Task{
		ID: "core/1796602690_chat_sending_companies", Version: 1,
		Title:    systemtext.Literal("datatask.title.core.1796602690_chat_sending_companies"),
		Requires: []string{"core/1796640500"},
		Steps: []datatask.Step{{
			Name: "stamp_chat_entities", Limit: 200, MinLimit: 1,
			Audit:         datatask.AuditPolicy{Reason: "capture's sink stamps the same entity on a new chat message from its connection, without an audit"},
			EmptyWhenDone: true,
			Estimate:      countUnstampedChats, Batch: stampChatEntities,
		}},
	}
}

func stampChatEntities(ctx context.Context, tx pgx.Tx, in datatask.BatchIn) (datatask.BatchOut, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return datatask.BatchOut{}, err
	}
	after, err := datatask.UUIDCursor(in.Cursor)
	if err != nil {
		return datatask.BatchOut{}, err
	}
	rows, err := tx.Query(ctx, `UPDATE activity a SET legal_entity_id = `+filedChatEntitySQL+`
		FROM (SELECT a.id `+unstampedChatsSQL+` AND a.id > $1 ORDER BY a.id LIMIT $2) page
		WHERE a.id = page.id AND a.legal_entity_id IS NULL RETURNING a.id`, after, in.Limit)
	if err != nil {
		return datatask.BatchOut{}, fmt.Errorf("activities: giving chat messages their connection's legal entity: %w", err)
	}
	stamped, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return datatask.BatchOut{}, fmt.Errorf("activities: giving chat messages their connection's legal entity: %w", err)
	}
	return datatask.AdvanceUUID(in, stamped, len(stamped))
}

func countUnstampedChats(ctx context.Context, q datatask.Querier, maximum int64) (int64, bool, error) {
	if err := auth.Require(ctx, "data_task", principal.ActionRead); err != nil {
		return 0, false, err
	}
	var count int64
	if err := q.QueryRow(ctx, `SELECT count(*) FROM (SELECT 1 `+unstampedChatsSQL+` LIMIT $1) unstamped`, maximum+1).Scan(&count); err != nil {
		return 0, false, fmt.Errorf("activities: counting chat messages without a legal entity: %w", err)
	}
	return min(count, maximum), count > maximum, nil
}
