// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package momentaction

import (
	"context"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

// worklistVerbWrites answers, for every Worklist move, whether it writes an
// activity. The deal card's moves are a subset of this vocabulary.
// gates/momentactionvocabulary_test.go holds the keys equal to the enum.
var worklistVerbWrites = map[commonapi.WorklistMoveAction]bool{
	commonapi.WorklistMoveActionDraftReply:       true,
	commonapi.WorklistMoveActionDraftEmail:       true,
	commonapi.WorklistMoveActionCreateTask:       true,
	commonapi.WorklistMoveActionOpenTask:         false,
	commonapi.WorklistMoveActionOpenMeetingBrief: false,
	commonapi.WorklistMoveActionReconnect:        false,
	commonapi.WorklistMoveActionBringInManager:   false,
	commonapi.WorklistMoveActionNone:             false,
}

// suggestionVerbWrites is the same answer for the company brief's actions.
var suggestionVerbWrites = map[companiesapi.Company360SuggestionActionKind]bool{
	companiesapi.Company360SuggestionActionKindDraftReply: true,
	companiesapi.Company360SuggestionActionKindAddTask:    true,
	companiesapi.Company360SuggestionActionKindOpenDeal:   false,
}

// MoveRefusal says why this reader may not take a Worklist or deal-card verb,
// or nil when they may. `record` is the RBAC object the row is about; empty
// means the row is about no record.
func MoveRefusal(ctx context.Context, record string, action commonapi.WorklistMoveAction) *string {
	// Asking the manager changes the deal, not an activity, so it asks the deal grant.
	if action == commonapi.WorklistMoveActionBringInManager {
		const dealGrant = "deal"
		if auth.AllowsWrite(ctx, dealGrant, principal.ActionUpdate) {
			return nil
		}
		reason := writeRefusal(ctx, langcopy.For(string(systemtext.Locale(ctx))), dealGrant, blockedWords.ActionRefused)
		return &reason
	}
	return refusal(ctx, record, worklistVerbWrites, action)
}

// MarkRefusedSuggestions blocks each action and withholds each prepared task this
// reader may not take. Every one of them files onto the company.
func MarkRefusedSuggestions(ctx context.Context, suggestions []companiesapi.Company360Suggestion) {
	noTask := refusal(ctx, "company", suggestionVerbWrites, companiesapi.Company360SuggestionActionKindAddTask) != nil
	for i := range suggestions {
		if noTask {
			suggestions[i].Task = nil
		}
		if action := suggestions[i].Action; action != nil {
			action.BlockedReason = refusal(ctx, "company", suggestionVerbWrites, action.Kind)
		}
	}
}

// refusal fails closed. A verb missing from the map is refused like a write,
// so a new verb is not offered live before someone classifies it.
func refusal[K comparable](ctx context.Context, record string, verbs map[K]bool, verb K) *string {
	if writes, known := verbs[verb]; known && !writes {
		return nil
	}
	if auth.AllowsWrite(ctx, "activity", principal.ActionCreate) {
		return nil
	}
	reason := writeRefusal(ctx, langcopy.For(string(systemtext.Locale(ctx))), record, blockedWords.ActionRefused)
	return &reason
}
