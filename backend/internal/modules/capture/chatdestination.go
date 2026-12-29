// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/capture/telegram"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/modules/capture/zalo"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
)

// ChatDestination is a company account a member can send their code to, by its
// public label.
type ChatDestination struct{ Provider, Label string }

// ChatDestinations lists the company accounts whose messages are read now,
// oldest first. Any signed-in human may read it, with no channel_connection
// grant, because it serves only what customers see.
//
// A Telegram Business account is left out: its label is a colleague's name. The
// bot it rides on takes the same code. A bot that is not `connected` is not
// polled, while a webhook account still receives when its token is refused.
func ChatDestinations(ctx context.Context, db *database.DB) ([]ChatDestination, error) {
	if err := auth.RequireHuman(ctx); err != nil {
		return nil, err
	}
	var out []ChatDestination
	err := db.Tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT provider, channel_label
			  FROM channel_connection
			 WHERE archived_at IS NULL AND btrim(channel_label) <> ''
			   AND ((provider = @provider AND status = @status AND `+botConnectionRow+`)
			     OR (provider = ANY(@accounts) AND `+connectedChatAccount+` AND capture_enabled))
			 ORDER BY created_at, id`, pgx.StrictNamedArgs{
			sqlArgProvider: telegram.Provider, columnStatus: channelStatusConnected,
			"accounts": []string{whatsapp.Provider, zalo.Provider},
		})
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowToStructByPos[ChatDestination])
		for i, d := range out {
			if d.Provider == telegram.Provider {
				out[i].Label = "@" + d.Label
			}
		}
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("capture: listing the accounts a member's code can be sent to: %w", err)
	}
	return out, nil
}
