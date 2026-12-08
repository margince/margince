// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package automation

import (
	"context"
	"encoding/json"
	"errors"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
	"github.com/margince/margince/backend/internal/shared/ports/workflow"
)

// chatConversation hands a business account's new reply task to a reader of
// the account, under the account's plan. The task is the one capture opened
// for the conversation; the plan fills its holder and due date.
type chatConversation struct{ ex Executors }

func (chatConversation) Spec() workflow.Spec {
	return workflow.Spec{
		Name:    ChatConversationRecipe,
		Trigger: workflow.Trigger{EventType: eventActivityCaptured},
		Tier:    mcp.TierAutoExecute,
		// A repeat finds the task already held and declines, so it never takes
		// a task off the reader who has it.
		RedrivableWithoutDuplicating: true,
	}
}

func (c chatConversation) Match(ctx context.Context, ev workflow.Event) (bool, error) {
	policy, err := ParseChatConversationPolicy(ev.Params)
	if err != nil {
		return false, err
	}
	var payload crmcontracts.PublicEventActivityCaptured
	if err := json.Unmarshal(ev.Payload, &payload); err != nil {
		return false, err
	}
	if payload.Kind != string(crmcontracts.ActivityKindTask) || payload.SourceSystem == nil || *payload.SourceSystem != provenance.BusinessReplyTaskSource {
		return false, nil
	}
	if c.ex.Conversations == nil {
		return false, errors.New("automation: chat conversation plans are not configured")
	}
	account, err := c.ex.Conversations.ReplyAccount(ctx, ev.Entity.ID)
	return account == ids.UUID(policy.ChatAccountId), err
}

// Plan declares the hand-out. The holder is chosen inside Apply, under the
// account's lock, so two conversations never count the same held work.
func (chatConversation) Plan(_ context.Context, ev workflow.Event) (workflow.Effect, error) {
	return workflow.Effect{Actions: []workflow.Action{{
		Kind: workflow.ActionAssignOwner, Target: ev.Entity, Args: ev.Params,
	}}}, nil
}

func (c chatConversation) Apply(ctx context.Context, ev workflow.Event, effect workflow.Effect, _ *workflow.ApprovalToken) (workflow.RunResult, error) {
	policy, err := ParseChatConversationPolicy(ev.Params)
	if err != nil {
		return workflow.RunResult{}, err
	}
	if c.ex.Conversations == nil {
		return workflow.RunResult{}, errors.New("automation: chat conversation plans are not configured")
	}
	out, err := c.ex.Conversations.HandOut(ctx, ev.Entity.ID, policy)
	if err != nil {
		return workflow.RunResult{}, err
	}
	if out.Holder.IsZero() {
		return workflow.RunResult{}, workflow.Declined(chatHandOutDecline(out.Reason))
	}
	return workflow.RunResult{Applied: effect.Actions}, nil
}

// IdempotencyKey is the task: a redelivered event hands it out once.
func (chatConversation) IdempotencyKey(ev workflow.Event) string {
	return ChatConversationRecipe + ":" + ev.Entity.ID.String()
}

// ChatHandOutUnavailable and ChatHandOutNoReader are the reasons HandOut gives
// for a task it gave nobody.
const (
	ChatHandOutUnavailable = "task_unavailable"
	ChatHandOutNoReader    = "no_reader"
)

func chatHandOutDecline(reason string) string {
	if reason == ChatHandOutUnavailable {
		return "the conversation's reply task is already held, done or gone"
	}
	return "no colleague of the plan reads this account, so the reply task stays with its readers"
}
