// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package inquiries

import (
	"context"
	"encoding/json"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/automation"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// ChatSettings reads and saves a business account's conversation plan: one
// automation per account, saved and audited through the automation store.
type ChatSettings struct {
	routing  ChatRouting
	policies *automation.AutomationStore
}

var _ capture.ChatConversationSettings = ChatSettings{}

// NewChatSettings checks every saved plan through routing.
func NewChatSettings(db *database.DB, routing ChatRouting) ChatSettings {
	return ChatSettings{routing: routing, policies: automation.NewAutomationStore(db).WithChatConversations(routing)}
}

// Get answers the account's plan. Asking who reads the account first refuses
// a caller who may not manage it, and an account that takes no plan.
func (s ChatSettings) Get(ctx context.Context, account ids.UUID) (crmcontracts.ChatConversationHandling, error) {
	if _, err := s.routing.channels.BusinessChatReaders(ctx, account, nil); err != nil {
		return crmcontracts.ChatConversationHandling{}, err
	}
	plan, found, err := s.policies.ChatConversationPlan(ctx, account)
	if err != nil || !found {
		return crmcontracts.ChatConversationHandling{}, err
	}
	return wireChatHandling(plan)
}

// Save creates the account's plan, or edits the one the caller reviewed, and
// turns it on or off.
func (s ChatSettings) Save(ctx context.Context, account ids.UUID, in crmcontracts.ChatConversationHandlingRequest) (crmcontracts.ChatConversationHandling, error) {
	raw, err := json.Marshal(in.Policy)
	if err != nil {
		return crmcontracts.ChatConversationHandling{}, err
	}
	var params map[string]any
	if err := json.Unmarshal(raw, &params); err != nil {
		return crmcontracts.ChatConversationHandling{}, err
	}
	saved, err := s.savePlan(ctx, account, in, params)
	if err != nil {
		return crmcontracts.ChatConversationHandling{}, err
	}
	return wireChatHandling(saved)
}

func (s ChatSettings) savePlan(ctx context.Context, account ids.UUID, in crmcontracts.ChatConversationHandlingRequest, params map[string]any) (automation.Automation, error) {
	current, found, err := s.policies.ChatConversationPlan(ctx, account)
	if err != nil {
		return automation.Automation{}, err
	}
	if in.AutomationId == nil {
		if found {
			return automation.Automation{}, apperrors.ErrConflict
		}
		// A new plan is created paused, so it runs only once it is turned on.
		created, err := s.policies.Create(ctx, automation.CreateAutomationInput{Key: automation.ChatConversationRecipe, Name: in.Name, Params: params})
		if err != nil || !in.Enabled {
			return created, err
		}
		return s.policies.Update(ctx, created.ID, automation.UpdateAutomationInput{Enabled: &in.Enabled, IfVersion: &created.Version})
	}
	if !found || current.ID.UUID != ids.UUID(*in.AutomationId) {
		return automation.Automation{}, apperrors.ErrConflict
	}
	if in.AutomationVersion == nil {
		return automation.Automation{}, httperr.Validation("automation_version", "required", "the reviewed plan needs its version")
	}
	version := int64(*in.AutomationVersion)
	return s.policies.Update(ctx, current.ID, automation.UpdateAutomationInput{Name: &in.Name, Params: params, Enabled: &in.Enabled, IfVersion: &version})
}

func wireChatHandling(plan automation.Automation) (crmcontracts.ChatConversationHandling, error) {
	wire, err := automation.WireAutomation(plan)
	if err != nil {
		return crmcontracts.ChatConversationHandling{}, err
	}
	return crmcontracts.ChatConversationHandling{Automation: &wire}, nil
}
