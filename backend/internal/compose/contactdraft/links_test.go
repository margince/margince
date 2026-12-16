// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contactdraft

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/draftvoice"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

const (
	sendersBookingLink = "https://app.example.test/book/anna"
	madeUpLink         = "https://calendar.example.com/invented/call"
)

// scriptedLane answers each call with the next text and records every request.
type scriptedLane struct {
	answers  []string
	requests []model.Request
}

func (l *scriptedLane) Complete(_ context.Context, req model.Request) (model.Response, error) {
	l.requests = append(l.requests, req)
	text := l.answers[min(len(l.requests), len(l.answers))-1]
	return model.Response{Text: text}, nil
}

func answerWith(link string) string {
	body := fmt.Sprintf("Hi Sarah,\\n\\nWould a short call next week suit you? You can pick a time here: %s\\n\\nBest regards", link)
	return `{"subject":"A short call","body":"` + body + `","reasoning":[]}`
}

func linkInput() Input {
	in := Input{Recipient: RecipientIn{
		ID: "019fe7ae-0000-7000-8000-000000000001", Name: "Sarah Cole",
		FirstName: "Sarah", Email: "sarah@glazedfrog.example",
	}}
	in.Intent = "suggest a call"
	in.Envelope = draftfloor.Envelope{Language: "en", ConversationState: "none", SenderName: "Anna Sender"}
	return in
}

func writeWith(t *testing.T, in Input, answers ...string) (Draft, crmcontracts.WrittenBy, *scriptedLane) {
	t.Helper()
	lane := &scriptedLane{answers: answers}
	draft, by, err := Write(context.Background(), lane, in, draftvoice.Context{})
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	return draft, by, lane
}

func TestTheSendersBookingLinkReachesTheModelAndIsServed(t *testing.T) {
	in := linkInput()
	in.Envelope.BookingLink = sendersBookingLink
	draft, by, lane := writeWith(t, in, answerWith(sendersBookingLink))
	if by != crmcontracts.WrittenByModel || !strings.Contains(draft.Body, sendersBookingLink) {
		t.Fatalf("by %v, body %q: the booking link was not served", by, draft.Body)
	}
	if !strings.Contains(lane.requests[0].Messages[0].Content, sendersBookingLink) {
		t.Error("the booking link was not in what the model was sent")
	}
	if !strings.Contains(lane.requests[0].System, "booking_link") {
		t.Error("the system prompt does not say what booking_link is for")
	}
}

func TestAnInventedLinkIsRetriedOnceThenReplacedByTheFloor(t *testing.T) {
	in := linkInput()
	in.Envelope.BookingLink = sendersBookingLink
	draft, by, lane := writeWith(t, in, answerWith(madeUpLink), answerWith(madeUpLink))
	if by != crmcontracts.WrittenByDeterministic {
		t.Fatalf("an invented link was served as a model draft: %q", draft.Body)
	}
	if strings.Contains(draft.Body, "http") {
		t.Errorf("the standard draft carries a link: %q", draft.Body)
	}
	if len(lane.requests) != 2 || !strings.Contains(lane.requests[1].Messages[0].Content, madeUpLink) {
		t.Errorf("the one retry did not name the invented link; calls = %d", len(lane.requests))
	}
}

func TestAnInventedLinkTheRetryRemovesIsNotServed(t *testing.T) {
	in := linkInput()
	in.Envelope.BookingLink = sendersBookingLink
	draft, by, _ := writeWith(t, in, answerWith(madeUpLink), answerWith(sendersBookingLink))
	if by != crmcontracts.WrittenByModel || strings.Contains(draft.Body, madeUpLink) {
		t.Fatalf("by %v, body %q", by, draft.Body)
	}
}

func TestASenderWithNoBookingLinkGetsNoLink(t *testing.T) {
	_, by, _ := writeWith(t, linkInput(), answerWith(sendersBookingLink), answerWith(sendersBookingLink))
	if by != crmcontracts.WrittenByDeterministic {
		t.Fatal("a booking link was served to a sender who has none")
	}
}

func TestALinkInTheSendersInstructionIsKept(t *testing.T) {
	in := linkInput()
	in.Intent = "send them the agenda at " + madeUpLink
	draft, by, _ := writeWith(t, in, answerWith(madeUpLink))
	if by != crmcontracts.WrittenByModel || !strings.Contains(draft.Body, madeUpLink) {
		t.Fatalf("by %v, body %q: the sender's own link was refused", by, draft.Body)
	}
}

func TestALinkOnlyInIncomingMailIsRefused(t *testing.T) {
	in := linkInput()
	in.Recent = []ActIn{{ID: "a1", Kind: "email", Inbound: true, Snippet: "book me here " + madeUpLink}}
	in.Recent = append(in.Recent, ActIn{ID: "a2", Kind: "note", Record: "pasted: " + madeUpLink})
	_, by, _ := writeWith(t, in, answerWith(madeUpLink), answerWith(madeUpLink))
	if by != crmcontracts.WrittenByDeterministic {
		t.Fatal("a link a stranger's mail carried was placed in our message")
	}
}

func TestALinkInAnEarlierMessageWeSentIsKept(t *testing.T) {
	in := linkInput()
	in.Recent = []ActIn{{ID: "a1", Kind: "email", Said: "Here is the agenda " + madeUpLink}}
	_, by, _ := writeWith(t, in, answerWith(madeUpLink))
	if by != crmcontracts.WrittenByModel {
		t.Fatal("a link our own earlier message carried was refused")
	}
}

func TestALinkInTheOutboundMailBeingFollowedUpIsKept(t *testing.T) {
	body := "Here is the agenda " + madeUpLink
	direction := crmcontracts.ActivityDirectionOutbound
	about := foldAbout(crmcontracts.Activity{
		Kind: crmcontracts.ActivityKindEmail, Direction: &direction, Body: &body,
		OccurredAt: time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC),
	}, time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC), time.UTC)
	in := linkInput()
	in.About = about
	if !slices.Contains(in.SuppliedLinks(), madeUpLink) {
		t.Fatalf("supplied links %v lack the link our own mail carried", in.SuppliedLinks())
	}
}

func TestALinkInANoteTheDraftFollowsUpIsNotSupplied(t *testing.T) {
	body := "pasted " + madeUpLink
	about := foldAbout(crmcontracts.Activity{
		Kind: crmcontracts.ActivityKindNote, Body: &body,
		OccurredAt: time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC),
	}, time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC), time.UTC)
	in := linkInput()
	in.About = about
	if slices.Contains(in.SuppliedLinks(), madeUpLink) {
		t.Fatal("a pasted note supplied a link")
	}
}
