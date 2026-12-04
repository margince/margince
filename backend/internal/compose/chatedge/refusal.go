// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatedge

import (
	"bytes"
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// RecordRefusals counts one refused delivery on each connection it names. The
// rows are locked in id order, so two refusals naming the same numbers cannot
// deadlock.
func RecordRefusals(ctx context.Context, db *database.DB, named []ids.UUID) error {
	if len(named) == 0 {
		return nil
	}
	connections := slices.Clone(named)
	slices.SortFunc(connections, func(a, b ids.UUID) int { return bytes.Compare(a[:], b[:]) })
	connections = slices.Compact(connections)
	return db.Tx(ctx, func(tx pgx.Tx) error {
		for _, connection := range connections {
			if err := capture.RecordChatRefusalTx(ctx, tx, connection); err != nil {
				return err
			}
		}
		return nil
	})
}
