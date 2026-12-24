// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"context"

	"github.com/margince/margince/backend/internal/compose/momentaction"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
)

// markRefusedMoves blocks each move this reader may not take. It runs on the
// page as served, cached or fresh, so a seat that lost its grant never gets a
// cached live verb.
func markRefusedMoves(ctx context.Context, page *briefapi.Worklist) {
	mark := func(items []briefapi.WorklistItem) {
		for i := range items {
			if move := items[i].Move; move != nil {
				move.BlockedReason = momentaction.MoveRefusal(ctx, moveRecord(items[i]), move.Action)
			}
		}
	}
	mark(page.Queue)
	if page.OptionalRelationships != nil {
		mark(*page.OptionalRelationships)
	}
	if page.Focus != nil {
		mark(page.Focus.Items)
	}
}

// moveRecord is the RBAC object a row is about. Every subject type names one.
func moveRecord(item briefapi.WorklistItem) string {
	if item.Subject == nil {
		return ""
	}
	return string(item.Subject.Type)
}
