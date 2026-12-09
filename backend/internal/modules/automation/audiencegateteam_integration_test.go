// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package automation

import (
	"context"
	"fmt"
	"testing"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
	"github.com/margince/margince/backend/internal/shared/ports/workflow"
)

// teamConversations is a chat plan's account whose reader team is readers.
type teamConversations struct {
	ChatConversations
	readers []ids.UUID
}

func (c teamConversations) Readers(context.Context, ids.UUID) ([]ids.UUID, error) {
	return c.readers, nil
}

func chatPlanEvent(subject, owner, reader ids.UUID) workflow.Event {
	return workflow.Event{
		Entity:  datasource.EntityRef{Type: activityEntity, ID: subject},
		OwnerID: owner,
		Params: fmt.Appendf(nil, `{"chat_account_id":%q,"mode":"one_colleague","routing":{"owners":[%q]},"coordinator_id":%q,"due_in_days":1,"timezone":"UTC"}`,
			ids.NewV7(), reader, reader),
	}
}

func TestNoAutomationKindPassesTheAudienceGateOnAMessageNobodyMayRead(t *testing.T) {
	t.Parallel()
	fx := setupAutomationDB(t)
	db := database.BindTo(fx.pool, ids.From[ids.WorkspaceKind](fx.ws))
	held := fx.seedActivity(t, "participants")
	ev := chatPlanEvent(held, fx.rep1, fx.rep1)
	handlers := StarterWorkflows(Executors{Conversations: teamConversations{readers: []ids.UUID{fx.rep1}}})
	asTeam := 0
	for _, h := range handlers {
		if _, ok := h.(readsAsTeam); ok {
			asTeam++
		}
		decision, err := checkSubjectAudience(context.Background(), db, fullyPermittedOwner(), h, ev)
		if err != nil {
			t.Fatalf("%s: %v", h.Spec().Name, err)
		}
		if !decision.blocked {
			t.Errorf("%s passed the audience gate on a message neither its owner nor its team may read", h.Spec().Name)
		}
	}
	if asTeam == 0 {
		t.Fatal("no handler reads as a team, so the team path of the gate went untested")
	}
}

func TestAChatPlanReadsAsItsReaderTeamAndNotAsItsOwner(t *testing.T) {
	t.Parallel()
	fx := setupAutomationDB(t)
	db := database.BindTo(fx.pool, ids.From[ids.WorkspaceKind](fx.ws))
	// rep2 captured the held message, so rep2 may read it and rep1 may not.
	held := fx.seedActivity(t, "participants")
	plan := chatConversation{ex: Executors{Conversations: teamConversations{readers: []ids.UUID{fx.rep1, fx.rep2}}}}
	decision, err := checkSubjectAudience(context.Background(), db, fullyPermittedOwner(), plan, chatPlanEvent(held, fx.rep1, fx.rep2))
	if err != nil || decision.blocked {
		t.Fatalf("a plan whose reader team reads the message was refused: %+v, %v", decision, err)
	}
	plan = chatConversation{ex: Executors{Conversations: teamConversations{readers: nil}}}
	decision, err = checkSubjectAudience(context.Background(), db, fullyPermittedOwner(), plan, chatPlanEvent(held, fx.rep2, fx.rep2))
	if err != nil || !decision.blocked || decision.reason != reasonNoTeamReader {
		t.Fatalf("a plan whose account has no readers passed on its owner's reading: %+v, %v", decision, err)
	}
}
