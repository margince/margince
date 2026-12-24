// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"context"

	"github.com/margince/margince/backend/internal/compose/momentaction"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
)

// withRefusedMove blocks the move this reader may not take. The card is filed
// for every reader of the deal, so the refusal goes on a copy as it is served.
func withRefusedMove(ctx context.Context, card dealsapi.DealStatusCard) dealsapi.DealStatusCard {
	if card.Next == nil {
		return card
	}
	next := *card.Next
	next.BlockedReason = momentaction.MoveRefusal(ctx, "deal", commonapi.WorklistMoveAction(next.Action))
	if next.BlockedReason != nil && next.FollowUpMove != nil {
		next.FollowUpMove = &commonapi.WorklistMove{Action: commonapi.WorklistMoveActionNone, TaskId: next.FollowUpMove.TaskId, BlockedReason: next.BlockedReason}
	}
	card.Next = &next
	return card
}
