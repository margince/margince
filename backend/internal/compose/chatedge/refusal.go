// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatedge

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/database"
)

// refusalBudget bounds how long counting one refusal may hold a pool connection.
// Refusals naming one account queue on its state row, and anyone can send them.
const refusalBudget = time.Second

// RecordRefusals counts one refused delivery on each live account of provider
// that the delivery names, in one statement however many it names.
func RecordRefusals(ctx context.Context, db *database.DB, provider string, named []capture.ChatAccountKey) error {
	if len(named) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, refusalBudget)
	defer cancel()
	return db.Tx(ctx, func(tx pgx.Tx) error {
		return capture.RecordChatRefusalsTx(ctx, tx, provider, named)
	})
}
