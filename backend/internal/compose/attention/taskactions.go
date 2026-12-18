// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import crmcontracts "github.com/margince/margince/backend/internal/contracts"

// taskActions offers the changes permitted for this task. Claiming its unowned
// lead can make an inquiry task writable in the same transaction. Anyone who
// sees a task nobody holds may take it, so take waits on the take rule and not on write access.
func taskActions(task Task) []crmcontracts.AttentionItemActions {
	actions := []crmcontracts.AttentionItemActions{}
	if !task.ReadOnly {
		if task.FollowUpMove != nil && task.FollowUpMove.ActivityId != nil {
			actions = append(actions, crmcontracts.AttentionItemActionsReply)
		}
		if !task.HolderReview {
			actions = append(actions, "complete")
		}
		if task.BusinessReply == nil {
			actions = append(actions, "snooze")
		}
	}
	for _, answer := range task.HeldAnswers {
		actions = append(actions, crmcontracts.AttentionItemActions(answer))
	}
	if task.WebsiteInquiry {
		if task.Inquiry != nil && task.Inquiry.CanTake != nil && *task.Inquiry.CanTake {
			actions = append(actions, "take")
		}
	} else if task.Takeable {
		actions = append(actions, "take")
	}
	return actions
}
