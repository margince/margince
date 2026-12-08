// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"errors"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

const businessThread = "telegram:biz:880001:990001"

func TestABusinessReplyGoesOnlyWithinADayOfTheCustomersLastMessage(t *testing.T) {
	wrote := time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC)
	reply := businessReply{live: true, mayReply: true, reader: true, lastInbound: &wrote}
	rep := principal.Principal{Type: principal.PrincipalHuman}
	for _, tc := range []struct {
		at   time.Time
		want error
	}{
		{wrote.Add(23 * time.Hour), nil},
		{wrote.Add(businessReplyWindow), &connector.BusinessReplyRefusedError{Reason: connector.BusinessReplyWindowClosed}},
	} {
		err := connector.AllowChannelSend(connector.PurposeReply, "telegram", businessThread, reply.standing(rep, tc.at))
		if (err == nil) != (tc.want == nil) {
			t.Errorf("at %s the reply = %v, want %v", tc.at, err, tc.want)
		}
	}
	if closes := reply.windowClosesAt(); closes == nil || !closes.Equal(wrote.Add(businessReplyWindow)) {
		t.Errorf("window closes at %v, want a day after the customer wrote", closes)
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

func TestAnAgentsStandingIsNeverAPersons(t *testing.T) {
	wrote := time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC)
	reply := businessReply{live: true, mayReply: true, reader: true, lastInbound: &wrote}
	agent := principal.Principal{Type: principal.PrincipalAgent}
	if reply.standing(agent, wrote).SenderIsHuman {
		t.Fatal("an agent's reply stood as a human's")
	}
}

func TestAReplyIntoAHeldAccountsChatIsReadByItsReaderTeamAlone(t *testing.T) {
	team := ids.NewV7()
	held := &businessReply{held: true, readerTeam: team}
	if got := held.audience(); len(got) != 1 || got[0] != (AudienceMember{SubjectType: "team", SubjectID: team}) {
		t.Errorf("held account audience = %+v, want its reader team", got)
	}
	shared := &businessReply{readerTeam: team}
	var none *businessReply
	if shared.audience() != nil || none.audience() != nil {
		t.Error("a shared account's or a bot's reply named an audience of its own")
	}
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
		{"whatsapp business message", crmcontracts.Activity{Kind: crmcontracts.ActivityKindMessage, ChannelProvider: &whatsapp, ThreadKey: &whatsappThread}, ids.Nil},
		{"withheld message", crmcontracts.Activity{Kind: crmcontracts.ActivityKindMessage, ChannelProvider: &provider, ThreadKey: &thread, ContentState: &withheld}, ids.Nil},
	}
	for _, tc := range cases {
		_, anchor, offered := businessReplyAnchor(tc.row)
		if offered != !tc.anchor.IsZero() || anchor != tc.anchor {
			t.Errorf("%s: offered %v on %s, want %s", tc.name, offered, anchor, tc.anchor)
		}
	}
}
