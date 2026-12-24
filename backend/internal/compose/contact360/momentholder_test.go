// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contact360

import (
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// A task is held by its assignee and a claim by the colleague who took it over.
// A claim whose task is past the next_steps cap is held by that task's
// assignee. The card tells the reader's promises from a colleague's by it.
func TestEachPromiseOnTheContactPageNamesWhoHoldsIt(t *testing.T) {
	assignee, taker, pastCap := ids.NewV7(), ids.NewV7(), ids.NewV7()
	page := &contactsapi.Contact360{
		NextSteps: &struct {
			Data []commonapi.Activity `json:"data"`
			Page commonapi.PageInfo   `json:"page"`
		}{Data: []commonapi.Activity{{
			Id: openapi_types.UUID(ids.NewV7()), AssigneeId: new(openapi_types.UUID(assignee)),
		}}},
		Claims: &[]contactsapi.ConversationClaim{
			{
				Id: openapi_types.UUID(ids.NewV7()), Kind: contactsapi.ConversationClaimKindCommitmentOurs,
				Status: contactsapi.ConversationClaimStatusOpen, TakenByUserId: new(openapi_types.UUID(taker)),
			},
			{
				Id: openapi_types.UUID(ids.NewV7()), Kind: contactsapi.ConversationClaimKindCommitmentOurs,
				Status: contactsapi.ConversationClaimStatusOpen,
			},
			{
				Id: openapi_types.UUID(ids.NewV7()), Kind: contactsapi.ConversationClaimKindCommitmentOurs,
				Status: contactsapi.ConversationClaimStatusOpen, TaskActivityId: new(openapi_types.UUID(ids.NewV7())),
				TaskOpen: new(true), TaskAssigneeId: new(openapi_types.UUID(pastCap)),
			},
		},
	}

	items := owedPromises(page, nil)
	if len(items) != 4 {
		t.Fatalf("owed promises = %d, want the task and all three claims", len(items))
	}
	for i, want := range []ids.UUID{assignee, taker, {}, pastCap} {
		if items[i].Holder != want {
			t.Errorf("promise %d is held by %s, want %s", i, items[i].Holder, want)
		}
	}
}
