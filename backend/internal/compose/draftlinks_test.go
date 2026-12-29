// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/accountdraft"
	"github.com/margince/margince/backend/internal/compose/contactdraft"
	"github.com/margince/margince/backend/internal/compose/draftcore"
	"github.com/margince/margince/backend/internal/compose/draftvoice"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/promptfence"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

const (
	senderBookingLink = "https://app.example.test/book/anna"
	madeUpBookingLink = "https://calendar.example.com/invented/call"
)

func replyAnswerWith(link string) model.Response {
	return model.Response{Text: fmt.Sprintf(
		`{"subject":"Re: call","body":"Hi Anna,\n\nWould a short call suit you? Pick a time here: %s\n\nBest regards"}`, link)}
}

func TestAReplyWithAnInventedLinkTwiceIsRefusedSoTheStandardDraftIsServed(t *testing.T) {
	t.Parallel()
	brain := &sequencedBrainStub{responses: []model.Response{replyAnswerWith(madeUpBookingLink)}}
	drafter := replyDrafter{brain: brain}
	data := replyActivityData{
		Subject: "call", Thread: "inbound_mail", Recipient: "Anna",
		Links: draftcore.SuppliedLinks(draftfloor.Envelope{BookingLink: senderBookingLink}),
	}
	if _, _, _, err := drafter.completeVoiced(context.Background(), ids.NewV7(), data, draftvoice.Context{}); err == nil {
		t.Fatal("a reply carrying an invented link was served")
	}
	if len(brain.requests) != 2 || !strings.Contains(brain.requests[1].Messages[0].Content, madeUpBookingLink) {
		t.Errorf("the one retry did not name the invented link; calls = %d", len(brain.requests))
	}
}

func TestAReplyMayCarryTheSendersBookingLinkAndALinkTheySentInTheirInstruction(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ link, intent string }{
		"booking link": {senderBookingLink, "suggest a call"},
		"instruction":  {madeUpBookingLink, "suggest a call at " + madeUpBookingLink},
	} {
		brain := &sequencedBrainStub{responses: []model.Response{replyAnswerWith(c.link)}}
		envelope := draftfloor.Envelope{BookingLink: senderBookingLink}
		data := replyActivityData{
			Envelope: envelope, Subject: "call", Thread: "inbound_mail", Recipient: "Anna", Intent: c.intent,
			Links: suppliedReplyLinks(envelope, draftfloor.Steering{Intent: c.intent}, replyThread{}),
		}
		draft, _, _, err := replyDrafter{brain: brain}.completeVoiced(context.Background(), ids.NewV7(), data, draftvoice.Context{})
		if err != nil || !strings.Contains(draft.Body, c.link) {
			t.Errorf("%s: err %v, body %q", name, err, draft.Body)
		}
	}
}

func TestOnlyOurOwnTurnsSupplyLinksToAReply(t *testing.T) {
	t.Parallel()
	thread := replyThread{
		anchor: []draftcore.Turn{{SideKnown: true, Text: "pick a time at https://theirs.example.test/book"}},
		evidence: []draftcore.Turn{
			{SideKnown: true, Ours: true, Text: "agenda: https://ours.example.test/agenda"},
			{SideKnown: true, Ours: true, Logged: true, Text: "pasted note https://pasted.example.test/x"},
		},
	}
	got := suppliedReplyLinks(draftfloor.Envelope{}, draftfloor.Steering{}, thread)
	if len(got) != 1 || got[0] != "https://ours.example.test/agenda" {
		t.Fatalf("supplied links = %v, want only the link in our own message", got)
	}
}

// refusesInventedLink says whether a surface, asked twice for a draft with a
// link nobody supplied, ends without serving it.
type refusesInventedLink func(t *testing.T) bool

func inventedAnswer() model.Response {
	return model.Response{Text: fmt.Sprintf(
		`{"subject":"A short call","body":"Hi Sarah,\n\nPick a time here: %s\n\nBest regards","reasoning":[]}`, madeUpBookingLink)}
}

// inventedLinkRefusals has one row per drafting surface, keyed like
// draftingSurfaces. TestEveryDraftingSurfaceRefusesAnInventedLink fails a
// surface that composes the shared rules and has no row, or whose row serves
// the invented link.
var inventedLinkRefusals = map[string]refusesInventedLink{
	"replydraftmodel.go": func(t *testing.T) bool {
		drafter := replyDrafter{brain: &sequencedBrainStub{responses: []model.Response{replyAnswerWith(madeUpBookingLink)}}}
		_, _, _, err := drafter.completeVoiced(context.Background(), ids.NewV7(),
			replyActivityData{Subject: "call", Thread: "inbound_mail", Recipient: "Anna"}, draftvoice.Context{})
		return err != nil
	},
	"contactdraft/write.go": func(t *testing.T) bool {
		in := contactdraft.Input{Recipient: contactdraft.RecipientIn{ID: "c1", Name: "Sarah Cole", FirstName: "Sarah"}}
		draft, by, err := contactdraft.Write(context.Background(),
			&sequencedBrainStub{responses: []model.Response{inventedAnswer()}}, in, draftvoice.Context{})
		return err == nil && by != commonapi.WrittenByModel && !strings.Contains(draft.Body, madeUpBookingLink)
	},
	"accountdraft/write.go": func(t *testing.T) bool {
		in := accountdraft.Input{Recipient: accountdraft.RecipientIn{ID: "c1", Name: "Sarah Cole", FirstName: "Sarah"}}
		draft, by, err := accountdraft.Write(context.Background(),
			&sequencedBrainStub{responses: []model.Response{inventedAnswer()}}, in, draftvoice.Context{})
		return err == nil && by != commonapi.WrittenByModel && !strings.Contains(draft.Body, madeUpBookingLink)
	},
}

func TestEveryDraftingSurfaceRefusesAnInventedLink(t *testing.T) {
	t.Parallel()
	for where := range draftingSurfaces(promptfence.New()) {
		refuses, ok := inventedLinkRefusals[where]
		if !ok {
			t.Errorf("%s composes the shared rules but nothing checks that it refuses an invented link. "+
				"Add a row to inventedLinkRefusals that drives its writer", where)
			continue
		}
		if !refuses(t) {
			t.Errorf("%s served a draft carrying a link nobody supplied", where)
		}
	}
	for where := range inventedLinkRefusals {
		if _, ok := draftingSurfaces(promptfence.New())[where]; !ok {
			t.Errorf("inventedLinkRefusals names %s, which is not a drafting surface any more", where)
		}
	}
}

// A calendar with no registry reads every booking page as paused, so a draft
// built without a configured calendar would never carry the sender's link.
func TestADraftWithoutAConfiguredCalendarReadsTheStoredGrant(t *testing.T) {
	t.Parallel()
	calendar, ok := draftCalendar(nil, nil).(bookingGrantCalendar)
	if !ok {
		t.Fatalf("the fallback calendar is %T, want the grant reader", draftCalendar(nil, nil))
	}
	if calendar.registry == nil {
		t.Fatal("the fallback calendar has no registry, so every booking page reads as paused")
	}
}
