// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package automation

import (
	"context"
	"errors"
	"strings"
	"testing"

	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// readerTeamOfEveryone accepts every plan's colleagues, so the test reaches
// the store's own one-plan rule.
type readerTeamOfEveryone struct{ ChatConversations }

func (readerTeamOfEveryone) Validate(context.Context, connectorsapi.ChatConversationPolicy) error {
	return nil
}

func TestAnAccountKeepsOnePlanWhateverSpellingItsIdArrivesIn(t *testing.T) {
	t.Parallel()
	fx := setupAutomationDB(t)
	db := database.BindTo(fx.pool, ids.From[ids.WorkspaceKind](fx.ws))
	ctx := fx.humanCtx(fx.rep1, principal.RowScopeAll)
	actor, ok := principal.Actor(ctx)
	if !ok {
		t.Fatal("fixture has no actor")
	}
	actor.Permissions.Objects["activity"] = principal.ObjectGrant{Read: true, Update: true}
	ctx = principal.WithActor(ctx, actor)
	store := NewAutomationStore(db).WithChatConversations(readerTeamOfEveryone{})
	account := ids.NewV7()
	plan := func(spelling string) CreateAutomationInput {
		return CreateAutomationInput{Key: ChatConversationRecipe, Name: "Zalo conversations", Params: map[string]any{
			"chat_account_id": spelling, paramMode: "one_colleague", paramCoordinatorID: fx.rep1.String(),
			paramRouting: map[string]any{"owners": []string{fx.rep2.String()}}, paramDueInDays: 2, paramTaskTimezone: "Asia/Ho_Chi_Minh",
		}}
	}

	created, err := store.Create(ctx, plan(strings.ToUpper(account.String())))
	if err != nil {
		t.Fatalf("save the plan with an uppercase account id: %v", err)
	}
	if _, err := store.Create(ctx, plan(account.String())); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("a second plan for the account in lowercase: %v, want a conflict", err)
	}
	found, ok, err := store.ChatConversationPlan(ctx, account)
	if err != nil || !ok || found.ID != created.ID {
		t.Fatalf("the account's plan = %v (found %t, %v), want the plan saved in uppercase", found.ID, ok, err)
	}
}
