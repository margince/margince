// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"errors"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

const businessThread = "telegram:biz:880001:990001"

func TestABusinessReplyGoesOnlyWithinTheNetworksWindowAfterTheCustomersLastMessage(t *testing.T) {
	wrote := time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC)
	rep := principal.Principal{Type: principal.PrincipalHuman}
	for _, network := range []struct {
		provider, thread string
		window           time.Duration
	}{
		{"telegram", businessThread, 24 * time.Hour},
		{"whatsapp", "whatsapp:biz:106540352242922:84906520611", 24 * time.Hour},
		{"zalo_oa", "zalo_oa:biz:4318826411:7012345678", 48 * time.Hour},
	} {
		reply := businessReply{provider: network.provider, live: true, mayReply: true, reader: true, lastInbound: &wrote}
		for _, at := range []time.Time{wrote.Add(network.window - time.Minute), wrote.Add(network.window)} {
			err := connector.AllowChannelSend(connector.PurposeReply, network.provider, network.thread, reply.standing(rep, at))
			var refused *connector.BusinessReplyRefusedError
			closed := errors.As(err, &refused) && refused.Reason == connector.BusinessReplyWindowClosed
			if want := !at.Before(wrote.Add(network.window)); closed != want || (err != nil && !closed) {
				t.Errorf("%s at %s: the reply = %v, want closed %v", network.provider, at, err, want)
			}
		}
		if closes := reply.windowClosesAt(); closes == nil || !closes.Equal(wrote.Add(network.window)) {
			t.Errorf("%s window closes at %v, want %s after the customer wrote", network.provider, closes, network.window)
		}
	}
}

func TestAConversationTheCustomerNeverWroteIntoTakesNoReply(t *testing.T) {
	reply := businessReply{live: true, mayReply: true, reader: true}
	err := connector.AllowChannelSend(connector.PurposeReply, "telegram", businessThread,
		reply.standing(principal.Principal{Type: principal.PrincipalHuman}, time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC)))
	var refused *connector.BusinessReplyRefusedError
	if !errors.As(err, &refused) || refused.Reason != connector.BusinessReplyWindowClosed || reply.windowClosesAt() != nil {
		t.Fatalf("a reply nobody asked for = %v, want the window closed", err)
	}
}

func TestAReplyGoesToTheCustomerUnderTheScopeCaptureStoredThemWith(t *testing.T) {
	for _, network := range []struct {
		provider, thread, scope, customer string
	}{
		{"zalo_oa", "zalo_oa:biz:4318826411:7012345678", "4318826411", "7012345678"},
		{"whatsapp", "whatsapp:biz:106540352242922:84906520611", "", "84906520611"},
		{"whatsapp", "whatsapp:biz:106540352242922:VN.13491208655302741918", "102290129340398", "VN.13491208655302741918"},
	} {
		stored := storekit.BusinessChatCustomerKey(network.provider, network.scope, network.customer)
		reply := businessReply{provider: network.provider, accountScopes: []string{"4318826411", "102290129340398"}, customerKeys: []string{stored}}
		want := connector.ChannelIdentity{Provider: network.provider, AccountScope: network.scope, ChannelUserID: network.customer}
		if got := reply.customer(network.thread); got != want {
			t.Errorf("%s customer = %+v, want %+v", network.provider, got, want)
		}
	}
}

func TestAnAgentsStandingIsNeverAHumans(t *testing.T) {
	wrote := time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC)
	reply := businessReply{live: true, mayReply: true, reader: true, lastInbound: &wrote}
	agent := principal.Principal{Type: principal.PrincipalAgent}
	if reply.standing(agent, wrote).SenderIsHuman {
		t.Fatal("an agent's reply stood as a human's")
	}
}

func TestABotReplyNamesNoBusinessAccount(t *testing.T) {
	var none *businessReply
	if none.linkID() != nil || none.keys() != nil || !none.seatID().IsZero() {
		t.Error("a bot reply named a business link")
	}
}

func TestOnlyABusinessMessageOrItsOpenReplyTaskOffersAReply(t *testing.T) {
	message := ids.NewV7()
	provider := crmcontracts.ProviderRef("telegram")
	reply := provenance.BusinessReplyTaskSource
	other := "website_inquiry"
	withheld := crmcontracts.ActivityContentStateWithheld
	thread := businessThread
	botThread := "telegram:42:990001"
	whatsapp := crmcontracts.ProviderRef("whatsapp")
	whatsappThread := "whatsapp:biz:880001:990001"
	retainedThread := "biz:880001:990001:42"
	source := openapi_types.UUID(message)
	cases := []struct {
		name   string
		row    crmcontracts.Activity
		anchor ids.UUID
	}{
		{"business message", crmcontracts.Activity{Id: source, Kind: crmcontracts.ActivityKindMessage, ChannelProvider: &provider, ThreadKey: &thread}, message},
		{"open reply task", crmcontracts.Activity{Kind: crmcontracts.ActivityKindTask, SourceSystem: &reply, SourceActivityId: &source}, message},
		{"done reply task", crmcontracts.Activity{Kind: crmcontracts.ActivityKindTask, SourceSystem: &reply, SourceActivityId: &source, IsDone: new(true)}, ids.Nil},
		{"other task", crmcontracts.Activity{Kind: crmcontracts.ActivityKindTask, SourceSystem: &other, SourceActivityId: &source}, ids.Nil},
		{"bot message", crmcontracts.Activity{Kind: crmcontracts.ActivityKindMessage, ChannelProvider: &provider, ThreadKey: &botThread}, ids.Nil},
		{"whatsapp business message", crmcontracts.Activity{Id: source, Kind: crmcontracts.ActivityKindMessage, ChannelProvider: &whatsapp, ThreadKey: &whatsappThread}, message},
		{"retained whatsapp forward", crmcontracts.Activity{Kind: crmcontracts.ActivityKindMessage, ChannelProvider: &whatsapp, ThreadKey: &retainedThread}, ids.Nil},
		{"withheld message", crmcontracts.Activity{Kind: crmcontracts.ActivityKindMessage, ChannelProvider: &provider, ThreadKey: &thread, ContentState: &withheld}, ids.Nil},
	}
	for _, tc := range cases {
		_, anchor, offered := businessReplyAnchor(tc.row)
		if offered != !tc.anchor.IsZero() || anchor != tc.anchor {
			t.Errorf("%s: offered %v on %s, want %s", tc.name, offered, anchor, tc.anchor)
		}
	}
}
