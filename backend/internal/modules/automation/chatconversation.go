// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package automation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	automationsapi "github.com/margince/margince/backend/internal/contracts/automations"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// ChatConversationRecipe is the catalog key of a business messaging account's
// conversation plan. Its params are a ChatConversationPolicy.
const ChatConversationRecipe = "chat_conversation"

const (
	paramCoordinatorID = "coordinator_id"
	paramMode          = "mode"
	paramRouting       = "routing"
)

// ChatConversations hands out a business account's new conversations, and
// checks a plan before it is saved. Compose implements it with the reply task
// and contact owners.
type ChatConversations interface {
	// ReplyAccount is the account whose conversation a reply task answers, or
	// zero for any other activity. Waiting says the task is open and unheld.
	ReplyAccount(ctx context.Context, task ids.UUID) (account ids.UUID, waiting bool, err error)
	// HandOut gives the open reply task its holder and due date under policy.
	// A zero holder says nobody could take it, and Reason says why. Without
	// mayOwnCustomer an unowned customer stays unowned.
	HandOut(ctx context.Context, task ids.UUID, policy connectorsapi.ChatConversationPolicy, mayOwnCustomer bool) (ChatHandOut, error)
	// Readers are the live colleagues of the account's reader team who can
	// hold work. The plan reads as them.
	Readers(ctx context.Context, account ids.UUID) ([]ids.UUID, error)
	// Validate refuses a plan for an account the caller may not manage, or one
	// that names a colleague outside the account's reader team.
	Validate(ctx context.Context, policy connectorsapi.ChatConversationPolicy) error
}

// ChatHandOut is who took a conversation's reply task, and why.
type ChatHandOut struct {
	Holder ids.UUID
	Reason string
}

// ParseChatConversationPolicy reads a conversation plan's params strictly.
func ParseChatConversationPolicy(raw json.RawMessage) (connectorsapi.ChatConversationPolicy, error) {
	var policy connectorsapi.ChatConversationPolicy
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return policy, inquiryParamError("", "must match the chat conversation policy")
	}
	if routing, present := fields[paramRouting]; !present || bytes.Equal(bytes.TrimSpace(routing), []byte("null")) {
		return policy, inquiryParamError(paramRouting, "must declare how conversations are handed out")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&policy); err != nil {
		return policy, &ParamError{Field: keyParams, Reason: "must match the chat conversation policy"}
	}
	if ids.UUID(policy.ChatAccountId) == ids.Nil {
		return policy, inquiryParamError("chat_account_id", "must name a business messaging account")
	}
	return policy, checkHandlingPlan(handlingPlan{
		mode: policy.Mode, routing: policy.Routing, coordinator: ids.UUID(policy.CoordinatorId),
		dueInDays: policy.DueInDays, timezone: policy.Timezone,
	})
}

// ChatConversationDueAt is when a reply task handed out under policy falls
// due: the end of the plan's day, as for a website inquiry. It comes no later
// than provider still takes a reply, since a later answer goes only by app.
// Timed says the reply window set it, so the task shows its time of day.
func ChatConversationDueAt(policy connectorsapi.ChatConversationPolicy, received time.Time, provider string) (at time.Time, timed bool, err error) {
	raw, err := json.Marshal(policy)
	if err != nil {
		return time.Time{}, false, err
	}
	planEnd, err := taskDueAt(raw, received, 1)
	if window := connector.BusinessReplyWindow(provider); err == nil && window > 0 && received.Add(window).Before(planEnd) {
		return received.Add(window), true, nil
	}
	return planEnd, false, err
}

func chatConversationCatalogEntry() CatalogEntry {
	return CatalogEntry{
		Group: automationsapi.AutomationCatalogEntryGroupInquiries,
		Key:   ChatConversationRecipe, Name: "Hand out new chat conversations",
		Description: "Give each new conversation of a business messaging account to a reader of the account who can take it, with a due date. The customer's owner keeps it when they can take it; a conversation nobody can take waits unassigned until the customer writes again.",
		Trigger:     eventActivityCaptured, Action: string(ActionTypeAssignOwner),
		ParamsSchema: chatConversationSchema(), Validate: validateChatConversationParams,
	}
}

func validateChatConversationParams(params map[string]any) error {
	raw, err := json.Marshal(params)
	if err != nil {
		return err
	}
	_, err = ParseChatConversationPolicy(raw)
	return err
}

func chatConversationSchema() map[string]any {
	uuid := func() map[string]any {
		return map[string]any{schemaKeyType: schemaTypeString, schemaKeyFormat: schemaFormatUUID}
	}
	return map[string]any{
		schemaKeyType: schemaTypeObject, schemaKeyAdditionalProps: false,
		schemaKeyRequired: []string{"chat_account_id", paramMode, paramRouting, paramCoordinatorID, paramDueInDays, paramTaskTimezone},
		schemaKeyProperties: map[string]any{
			"chat_account_id": uuid(), paramCoordinatorID: uuid(),
			paramMode:         map[string]any{schemaKeyType: schemaTypeString, schemaKeyEnum: []string{string(commonapi.WebsiteInquiryModeOneColleague), string(commonapi.WebsiteInquiryModeRotate), string(commonapi.WebsiteInquiryModeCoordinator)}},
			paramRouting:      leadRoutingSchema(),
			paramDueInDays:    intParamProperty(1, 30, "Calendar days after the message before the reply task is due."),
			paramTaskTimezone: taskTimezoneSchema(),
		},
	}
}

// WithChatConversations lets conversation plans be checked against their
// account's reader team.
func (s *AutomationStore) WithChatConversations(chats ChatConversations) *AutomationStore {
	s.chats = chats
	return s
}

// WithChatConversations hands the plan check to the handlers' automation store.
func (h Handlers) WithChatConversations(chats ChatConversations) Handlers {
	h.automations = h.automations.WithChatConversations(chats)
	return h
}

func (s *AutomationStore) validateChatRefs(ctx context.Context, params map[string]any) error {
	if s.chats == nil {
		return &ParamError{Field: keyCatalogKey, Reason: "chat conversation plans are not available"}
	}
	raw, err := json.Marshal(params)
	if err != nil {
		return err
	}
	policy, err := ParseChatConversationPolicy(raw)
	if err != nil {
		return err
	}
	return s.chats.Validate(ctx, policy)
}

// chatKeepsItsAccount refuses an edit that moves a conversation plan to
// another account.
func chatKeepsItsAccount(before Automation, in UpdateAutomationInput) error {
	if before.Key != ChatConversationRecipe || in.Params == nil {
		return nil
	}
	next, err := json.Marshal(in.Params)
	if err != nil {
		return err
	}
	oldPolicy, err := ParseChatConversationPolicy(before.Params)
	if err != nil {
		return err
	}
	newPolicy, err := ParseChatConversationPolicy(next)
	if err != nil {
		return err
	}
	if oldPolicy.ChatAccountId != newPolicy.ChatAccountId {
		return inquiryParamError("chat_account_id", "a conversation plan stays with its account")
	}
	return nil
}

// canonicalChatAccount spells a conversation plan's account id the one way the
// one-plan lock, its duplicate check and the account's plan lookup compare as
// text.
func canonicalChatAccount(key string, params map[string]any) map[string]any {
	raw, ok := params["chat_account_id"].(string)
	if key != ChatConversationRecipe || !ok {
		return params
	}
	var account openapi_types.UUID
	if err := account.UnmarshalText([]byte(raw)); err != nil {
		return params
	}
	canonical := maps.Clone(params)
	canonical["chat_account_id"] = account.String()
	return canonical
}

// claimChatAccountTx refuses a second live plan for one account. The lock
// makes two first saves of one account wait for each other.
func claimChatAccountTx(ctx context.Context, tx pgx.Tx, key string, params map[string]any) error {
	if key != ChatConversationRecipe {
		return nil
	}
	account, ok := params["chat_account_id"].(string)
	if !ok {
		return inquiryParamError("chat_account_id", "must name a business messaging account")
	}
	if err := storekit.WaitThreadKeysTx(ctx, tx, []string{"chat-plan:" + account}); err != nil {
		return err
	}
	var taken bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM automation
		WHERE key = $1 AND archived_at IS NULL AND params->>'chat_account_id' = $2)`, key, account).Scan(&taken); err != nil {
		return fmt.Errorf("automation: reading an account's conversation plans: %w", err)
	}
	if taken {
		return apperrors.ErrConflict
	}
	return nil
}

// ChatConversationPlan is the live plan of a business account, oldest first
// when a race saved two. The account has none when found is false.
func (s *AutomationStore) ChatConversationPlan(ctx context.Context, account ids.UUID) (Automation, bool, error) {
	if err := auth.Require(ctx, "automation", principal.ActionRead); err != nil {
		return Automation{}, false, err
	}
	var id ids.AutomationID
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT id FROM automation
			WHERE key = $1 AND archived_at IS NULL AND params->>'chat_account_id' = $2::text
			ORDER BY created_at, id LIMIT 1`, ChatConversationRecipe, account).Scan(&id)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Automation{}, false, nil
	}
	if err != nil {
		return Automation{}, false, fmt.Errorf("automation: reading a chat account's conversation plan: %w", err)
	}
	plan, err := s.Get(ctx, id)
	if errors.Is(err, apperrors.ErrNotFound) {
		return Automation{}, false, nil
	}
	return plan, err == nil, err
}
