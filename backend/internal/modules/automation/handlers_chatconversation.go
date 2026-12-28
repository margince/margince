// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package automation

import (
	"context"
	"encoding/json"
	"errors"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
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
		Name: ChatConversationRecipe,
		// A later customer message moves the task's evidence, which offers a
		// task the plan could give nobody to the plan once more.
		Trigger: workflow.Trigger{EventType: eventActivityCaptured, AdditionalEventTypes: []string{eventActivityUpdated}},
		Tier:    mcp.TierAutoExecute,
		// A repeat finds the task already held and declines, so it never takes
		// a task off the reader who has it.
		RedrivableWithoutDuplicating: true,
		// Every capture reaches every account's plan; only its reply tasks
		// belong in the plan's run history.
		IgnoreUnmatchedEvents: true,
	}
}

func (c chatConversation) Match(ctx context.Context, ev workflow.Event) (bool, error) {
	policy, err := ParseChatConversationPolicy(ev.Params)
	if err != nil {
		return false, err
	}
	if ok, err := replyTaskEvent(ev); !ok || err != nil {
		return false, err
	}
	if c.ex.Conversations == nil {
		return false, errors.New("automation: chat conversation plans are not configured")
	}
	account, waiting, err := c.ex.Conversations.ReplyAccount(ctx, ev.Entity.ID)
	return account == ids.UUID(policy.ChatAccountId) && waiting, err
}

// replyTaskEvent reports whether ev opened a reply task, or moved an open
// one's evidence to a later customer message.
func replyTaskEvent(ev workflow.Event) (bool, error) {
	if ev.Type == eventActivityUpdated {
		var payload eventsapi.PublicEventActivityUpdated
		if err := json.Unmarshal(ev.Payload, &payload); err != nil {
			return false, err
		}
		return payload.ChangedFields.SourceActivityId != nil, nil
	}
	var payload eventsapi.PublicEventActivityCaptured
	if err := json.Unmarshal(ev.Payload, &payload); err != nil {
		return false, err
	}
	return payload.Kind == string(commonapi.ActivityKindTask) && payload.SourceSystem != nil && *payload.SourceSystem == provenance.BusinessReplyTaskSource, nil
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
	mayOwnCustomer, err := c.ownerMayOwnCustomers(ctx, ev.OwnerID)
	if err != nil {
		return workflow.RunResult{}, err
	}
	out, err := c.ex.Conversations.HandOut(ctx, ev.Entity.ID, policy, mayOwnCustomer)
	if err != nil {
		return workflow.RunResult{}, err
	}
	if out.Holder.IsZero() {
		return workflow.RunResult{}, workflow.Declined(chatHandOutDecline(out.Reason))
	}
	return workflow.RunResult{Applied: effect.Actions}, nil
}

// ownerMayOwnCustomers asks the plan owner's live grants whether the hand-out
// may give a customer an owner. The engine's gate checks only the reply task,
// and the hand-out writes the contact as the system.
func (c chatConversation) ownerMayOwnCustomers(ctx context.Context, owner ids.UUID) (bool, error) {
	if owner == ids.Nil {
		return true, nil
	}
	admit, err := ownerContext(ctx, c.ex.Authority, owner)
	if err != nil {
		return false, err
	}
	return auth.AllowsWrite(admit, "contact", principal.ActionUpdate), nil
}

// TeamReaders is the reader team of the plan's account. The audience gate asks
// them, not the admin who saved the plan, whether the task may be handed out.
func (c chatConversation) TeamReaders(ctx context.Context, ev workflow.Event) ([]ids.UUID, error) {
	policy, err := ParseChatConversationPolicy(ev.Params)
	if err != nil {
		return nil, err
	}
	if c.ex.Conversations == nil {
		return nil, errors.New("automation: chat conversation plans are not configured")
	}
	return c.ex.Conversations.Readers(ctx, ids.UUID(policy.ChatAccountId))
}

// IdempotencyKey is the task, and for a later message also the event. A
// redelivered event hands the task out once; each later message offers it.
func (chatConversation) IdempotencyKey(ev workflow.Event) string {
	if ev.Type == eventActivityUpdated {
		return ChatConversationRecipe + ":" + ev.Entity.ID.String() + ":" + ev.ID.String()
	}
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
