// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func keepWritableHandSent(ctx context.Context, tx pgx.Tx, states map[ids.UUID]EmailRowState) error {
	var candidates []ids.UUID
	for id, state := range states {
		if state.Delivery.CanRetryDelivery {
			candidates = append(candidates, id)
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	writable, err := auth.ActivityWritableSubset(ctx, tx, candidates)
	if err != nil {
		return err
	}
	for _, id := range candidates {
		state := states[id]
		state.Delivery.CanRetryDelivery = writable[id]
		states[id] = state
	}
	return nil
}
