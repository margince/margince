// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// A Telegram Business link whose business_connection update this side never
// read. Telegram sends that update once, when the owner links the bot, and keeps
// it about a day. Then every message the link carries names an id no row has.
// The poller asks Telegram for such a link and records the answer here. The
// link then waits for approval, as one announced the ordinary way does.

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/capture/telegram"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// UnknownTelegramBusinessLinks answers which of the link ids named has no live
// row on this bot, in the order given.
func UnknownTelegramBusinessLinks(ctx context.Context, pool *pgxpool.Pool, bot ids.UUID, named []string) ([]string, error) {
	if len(named) == 0 {
		return nil, nil
	}
	var known []string
	err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT channel_id FROM channel_connection
			 WHERE parent_connection_id = $1 AND channel_id = ANY($2) AND archived_at IS NULL AND `+businessConnectionRow,
			bot, named)
		if err != nil {
			return err
		}
		known, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("capture: reading which business links a bot knows: %w", err)
	}
	return slices.DeleteFunc(slices.Clone(named), func(id string) bool { return slices.Contains(known, id) }), nil
}

// RecordTelegramBusinessConnectionsTx applies the links Telegram reported when
// asked, as their business_connection updates would have. It runs before the
// batch, as those updates come before the messages they carry. An enabled link
// waits for approval, and nothing of the message that named it is stored.
func RecordTelegramBusinessConnectionsTx(ctx context.Context, tx pgx.Tx, botConnection ids.UUID, links []telegram.BusinessConnection, replyWork ReplyWorkCloser) error {
	for _, bc := range links {
		if err := recordTelegramBusinessConnection(ctx, tx, botConnection, bc, replyWork); err != nil {
			return err
		}
	}
	return nil
}
