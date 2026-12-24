// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package automation

import (
	"context"
	"encoding/json"
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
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

func (r *recordedHandOut) HandOut(_ context.Context, _ ids.UUID, _ connectorsapi.ChatConversationPolicy, mayOwnCustomer bool) (ChatHandOut, error) {
	r.mayOwnCustomer = append(r.mayOwnCustomer, mayOwnCustomer)
	return ChatHandOut{Holder: ids.NewV7(), Reason: "plan_colleague"}, nil
}

func chatPlanFiring(t *testing.T) workflow.Event {
	t.Helper()
	colleague := openapi_types.UUID(ids.NewV7())
	params, err := json.Marshal(connectorsapi.ChatConversationPolicy{
		ChatAccountId: openapi_types.UUID(ids.NewV7()), Mode: commonapi.WebsiteInquiryModeOneColleague,
		CoordinatorId: openapi_types.UUID(ids.NewV7()), Routing: commonapi.LeadRoutingConfig{Owners: &[]openapi_types.UUID{colleague}},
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

// replyAccountOf answers every task with one account and whether it waits.
type replyAccountOf struct {
	ChatConversations
	account ids.UUID
	waiting bool
}

func (r replyAccountOf) ReplyAccount(context.Context, ids.UUID) (ids.UUID, bool, error) {
	return r.account, r.waiting, nil
}

func TestAChatPlanOffersAReplyTaskWhenItOpensAndWhileItWaitsForAHolder(t *testing.T) {
	t.Parallel()
	opened, err := json.Marshal(eventsapi.PublicEventActivityCaptured{Kind: "task", SourceSystem: new(provenance.BusinessReplyTaskSource)})
	if err != nil {
		t.Fatal(err)
	}
	moved, err := json.Marshal(eventsapi.PublicEventActivityUpdated{ChangedFields: eventsapi.PublicEventActivityChangedFields{SourceActivityId: new(openapi_types.UUID(ids.NewV7()))}})
	if err != nil {
		t.Fatal(err)
	}
	renamed, err := json.Marshal(eventsapi.PublicEventActivityUpdated{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name      string
		eventType string
		payload   json.RawMessage
		waiting   bool
		want      bool
	}{
		{"a new reply task", eventActivityCaptured, opened, true, true},
		{"a later message on an unheld task", eventActivityUpdated, moved, true, true},
		{"a later message on a held task", eventActivityUpdated, moved, false, false},
		{"another change to an unheld task", eventActivityUpdated, renamed, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ev := chatPlanFiring(t)
			var policy connectorsapi.ChatConversationPolicy
			if err := json.Unmarshal(ev.Params, &policy); err != nil {
				t.Fatal(err)
			}
			ev.ID, ev.Type, ev.Payload = ids.NewV7(), tc.eventType, tc.payload
			plan := chatConversation{ex: Executors{Conversations: replyAccountOf{account: ids.UUID(policy.ChatAccountId), waiting: tc.waiting}}}
			if got, err := plan.Match(context.Background(), ev); err != nil || got != tc.want {
				t.Fatalf("Match = %t, %v; want %t", got, err, tc.want)
			}
		})
	}
}

func TestEachLaterMessageOffersTheTaskUnderItsOwnRun(t *testing.T) {
	t.Parallel()
	ev := chatPlanFiring(t)
	ev.Type = eventActivityCaptured
	opened := chatConversation{}.IdempotencyKey(ev)
	ev.Type, ev.ID = eventActivityUpdated, ids.NewV7()
	first := chatConversation{}.IdempotencyKey(ev)
	ev.ID = ids.NewV7()
	second := chatConversation{}.IdempotencyKey(ev)
	if opened == first || first == second {
		t.Fatalf("run keys %q, %q, %q share a claim", opened, first, second)
	}
}
