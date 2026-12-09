// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package automation

import (
	"context"
	"encoding/json"
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/authz"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
	"github.com/margince/margince/backend/internal/shared/ports/workflow"
)

// recordedHandOut answers every hand-out with one holder and keeps what the
// handler allowed it to do with the customer.
type recordedHandOut struct {
	ChatConversations
	mayOwnCustomer []bool
}

func (r *recordedHandOut) HandOut(_ context.Context, _ ids.UUID, _ crmcontracts.ChatConversationPolicy, mayOwnCustomer bool) (ChatHandOut, error) {
	r.mayOwnCustomer = append(r.mayOwnCustomer, mayOwnCustomer)
	return ChatHandOut{Holder: ids.NewV7(), Reason: "plan_colleague"}, nil
}

func chatPlanFiring(t *testing.T) workflow.Event {
	t.Helper()
	colleague := openapi_types.UUID(ids.NewV7())
	params, err := json.Marshal(crmcontracts.ChatConversationPolicy{
		ChatAccountId: openapi_types.UUID(ids.NewV7()), Mode: crmcontracts.WebsiteInquiryModeOneColleague,
		CoordinatorId: openapi_types.UUID(ids.NewV7()), Routing: crmcontracts.LeadRoutingConfig{Owners: &[]openapi_types.UUID{colleague}},
		DueInDays: 2, Timezone: "Asia/Ho_Chi_Minh",
	})
	if err != nil {
		t.Fatal(err)
	}
	return workflow.Event{OwnerID: ids.NewV7(), Params: params, Entity: datasource.EntityRef{Type: datasource.EntityActivity, ID: ids.NewV7()}}
}

func TestAChatPlanGivesACustomerAnOwnerOnlyWhileItsOwnerMayChangeContacts(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		contact principal.ObjectGrant
		want    bool
	}{
		{"owner may change contacts", principal.ObjectGrant{Read: true, Update: true}, true},
		{"owner lost contact update", principal.ObjectGrant{Read: true}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			resolver := &fakeAuthzResolver{seat: principal.SeatFull, rbac: authz.RBAC{Permissions: principal.Permissions{
				Objects: map[string]principal.ObjectGrant{"activity": {Read: true, Update: true}, "contact": tc.contact},
			}}}
			handOuts := &recordedHandOut{}
			plan := chatConversation{ex: Executors{Conversations: handOuts, Authority: resolver}}
			if _, err := plan.Apply(context.Background(), chatPlanFiring(t), workflow.Effect{}, nil); err != nil {
				t.Fatalf("Apply: %v", err)
			}
			if len(handOuts.mayOwnCustomer) != 1 || handOuts.mayOwnCustomer[0] != tc.want {
				t.Fatalf("hand-out allowed to own the customer = %v, want [%t]", handOuts.mayOwnCustomer, tc.want)
			}
		})
	}
}
