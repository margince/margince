// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/contactbrief"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
)

const (
	messageID = "0198f000-0000-7000-8000-000000000006"
	capacity  = "We are building a spec-driven team and need more engineering capacity without permanent hires. Stefan said you can help with that."
)

// bookingInput is a generic 30-minute booking with no deal, whose only
// readable conversation is one message.
func bookingInput(message ExcerptIn) Input {
	return Input{
		ActivityID:      meetingID,
		Subject:         "Call with Lars Jankowfsky",
		StartsAt:        at(12),
		DurationSeconds: new(int32(1800)),
		Now:             at(10),
		Zone:            time.UTC,
		Company:         "newgen AG",
		Attendees:       []AttendeeIn{{ContactID: contactID, FullName: "Daniel Terwersche", FirstTime: true}},
		History:         []HistoryIn{{ID: message.ActivityID, Kind: message.Kind, Direction: message.Direction, At: message.At}},
		Excerpts:        []ExcerptIn{message},
	}
}

func buyerMessage(body string) ExcerptIn {
	return ExcerptIn{
		ActivityID: messageID, Kind: "message", Direction: "inbound", At: at(9),
		Text:    body,
		Speaker: &contactbrief.Speaker{Kind: contactbrief.SpeakerContact, Name: "Daniel Terwersche"},
	}
}

// The case the plan was rebuilt for: a buyer asks for something specific in a
// meeting with a generic title and no deal. The plan leads with the ask, cites
// the message, and builds the questions and branches on it.
func TestABuyerRequestLeadsAMeetingWithAGenericTitle(t *testing.T) {
	in := bookingInput(buyerMessage("Hi Lars,\n" + capacity + " Can we talk on Wednesday?"))
	plan := DeterministicPlan(in, rankClaims(in))
	wired := wirePlan(plan, in)

	if wired.Intent == nil || !strings.Contains(wired.Intent.Sentence.Text, "engineering capacity") ||
		!strings.Contains(wired.Intent.Sentence.Text, "Daniel Terwersche") || wired.Intent.SenderUnmatched {
		t.Fatalf("intent = %+v, want Daniel's own request, attributed to him", wired.Intent)
	}
	if strings.Contains(wired.Intent.Sentence.Text, "Hi Lars") || strings.Contains(wired.Intent.Sentence.Text, "Wednesday") {
		t.Errorf("intent %q kept the greeting or ran past two sentences", wired.Intent.Sentence.Text)
	}
	if ids := citedIDs(wired.Intent.Sentence.Evidence); !slices.Equal(ids, []string{messageID}) {
		t.Errorf("intent cites %v, want the message", ids)
	}
	if wired.MeetingType.Value != crmcontracts.MeetingPlanTypeValueMeetingPlanTypeFirstDiscovery {
		t.Errorf("type = %q, want first_discovery for a first call the buyer asked for", wired.MeetingType.Value)
	}
	for _, unknown := range wired.Unknowns {
		if unknown.Kind == crmcontracts.MeetingPlanUnknownKindMeetingPlanUnknownIntentNotCaptured ||
			unknown.Kind == crmcontracts.MeetingPlanUnknownKindMeetingPlanUnknownNoOpenDeal {
			t.Errorf("the plan states the request and still reports %q", unknown.Kind)
		}
	}
	said := in.words()
	if len(wired.Questions) == 0 || wired.Questions[0].Ask != said.Say(intentWords.AskFirst) {
		t.Errorf("questions = %+v, want the first piece of work asked first", wired.Questions)
	}
	if len(wired.Questions) > questionCap {
		t.Errorf("questions = %d, want at most %d", len(wired.Questions), questionCap)
	}
	for _, scenario := range wired.Scenarios {
		if scenario.Label == said.Say(advanceWords.Social) || scenario.Label == said.Say(advanceWords.NoProblem) {
			t.Errorf("scenario %q does not fit a buyer who named what they want", scenario.Label)
		}
		if ids := citedIDs(scenario.Evidence); !slices.Equal(ids, []string{messageID}) {
			t.Errorf("scenario %q cites %v, want the buyer's message", scenario.Label, ids)
		}
	}
	if wired.Objective == nil || !strings.Contains(wired.Objective.Sentence.Text, "Daniel Terwersche") {
		t.Errorf("objective = %+v, want it aimed at Daniel's request", wired.Objective)
	}
	if wired.Readiness != crmcontracts.MeetingPlanReadinessMeetingPlanReadinessPrepared {
		t.Errorf("readiness = %q, want prepared", wired.Readiness)
	}
}

// Only the other side can say what they want. A message from our side, a
// colleague, calendar traffic, a contact outside the room or a one-line
// acknowledgement never becomes the request.
func TestOnlyTheBuyersOwnWordsStateTheRequest(t *testing.T) {
	cases := map[string]func(*ExcerptIn){
		"our own message": func(m *ExcerptIn) {
			m.Direction = "outbound"
			m.Speaker = &contactbrief.Speaker{Kind: contactbrief.SpeakerYou}
		},
		"an invitation reply": func(m *ExcerptIn) { m.CalendarMethod = "REPLY" },
		"an invitation":       func(m *ExcerptIn) { m.CalendarMethod = "REQUEST" },
		"a contact outside the room": func(m *ExcerptIn) {
			m.Speaker = &contactbrief.Speaker{Kind: contactbrief.SpeakerContact, Name: "Stefan Weber"}
		},
		"an acknowledgement": func(m *ExcerptIn) { m.Text = "Thanks, see you then." },
		"no author":          func(m *ExcerptIn) { m.Speaker = nil },
	}
	for name, change := range cases {
		message := buyerMessage(capacity)
		change(&message)
		in := bookingInput(message)
		plan := DeterministicPlan(in, rankClaims(in))
		if plan.Intent != nil {
			t.Errorf("%s: became the buyer's request: %q", name, plan.Intent.Sentence.Text)
		}
		if plan.Type.Value != crmcontracts.MeetingPlanTypeValueMeetingPlanTypeUnknown {
			t.Errorf("%s: type = %q, want unknown with no request stated", name, plan.Type.Value)
		}
	}
}

// A sender matched to nobody may still carry the request, and the plan says
// who asked is uncertain rather than naming someone.
func TestAnUnmatchedSenderIsShownAsUnmatched(t *testing.T) {
	message := buyerMessage(capacity)
	message.Speaker = &contactbrief.Speaker{Kind: contactbrief.SpeakerUnresolved, Name: "office@example.com"}
	in := bookingInput(message)
	wired := wirePlan(DeterministicPlan(in, rankClaims(in)), in)
	if wired.Intent == nil || !wired.Intent.SenderUnmatched {
		t.Fatalf("intent = %+v, want the request flagged as from an unmatched sender", wired.Intent)
	}
	if strings.Contains(wired.Intent.Sentence.Text, "Daniel") || strings.Contains(wired.Intent.Sentence.Text, "office@") {
		t.Errorf("intent %q names a sender the records do not match", wired.Intent.Sentence.Text)
	}
	message.Direction = "outbound"
	if plan := DeterministicPlan(bookingInput(message), rankClaims(bookingInput(message))); plan.Intent != nil {
		t.Errorf("an outbound message from an unmatched sender became the request: %q", plan.Intent.Sentence.Text)
	}
}

// A priority the buyer named outranks a message, and is not asked about a
// second time as "what changed".
func TestANamedPriorityIsTheRequestAndIsNotAskedTwice(t *testing.T) {
	in := bookingInput(buyerMessage(capacity))
	in.Commitments = []ClaimIn{{
		ContactName: "Daniel Terwersche", Kind: kindPriority, Status: statusOpen, SourceID: activityID,
		Body: "Grow the delivery team by four engineers before the second quarter starts",
	}}
	in.History = append(in.History, HistoryIn{ID: activityID, Kind: "email", Direction: "inbound", At: at(8)})
	wired := wirePlan(DeterministicPlan(in, rankClaims(in)), in)
	if wired.Intent == nil || !strings.Contains(wired.Intent.Sentence.Text, "four engineers") {
		t.Fatalf("intent = %+v, want the named priority", wired.Intent)
	}
	for _, question := range wired.Questions {
		if strings.Contains(question.Ask, "four engineers") {
			t.Errorf("question %q asks again about the request the plan leads with", question.Ask)
		}
	}
}

// The model may write the request in its own words, citing only what the
// buyer wrote. One citing our own message is refused and the floor stays.
func TestTheModelsIntentMustCiteTheBuyer(t *testing.T) {
	ours := ExcerptIn{
		ActivityID: activityID, Kind: "email", Direction: "outbound", At: at(8),
		Text: "We can offer two senior engineers from March.", Speaker: &contactbrief.Speaker{Kind: contactbrief.SpeakerYou},
	}
	in := bookingInput(buyerMessage(capacity))
	in.Excerpts = append([]ExcerptIn{ours}, in.Excerpts...)
	in.History = append(in.History, HistoryIn{ID: activityID, Kind: "email", Direction: "outbound", At: at(8)})
	floor := floorFor(in)
	reply := func(id string) string {
		return `{"intent":{"text":"Daniel wants engineering capacity for a spec-driven team.","evidence":[{"entity_type":"activity","entity_id":"` + id + `"}]}}`
	}

	got, _ := writtenPlan(t, reply(messageID), in)
	if got.Intent == nil || got.Intent.Sentence.Text != "Daniel wants engineering capacity for a spec-driven team." {
		t.Errorf("intent = %+v, want the model's wording citing the buyer", got.Intent)
	}
	got, _ = writtenPlan(t, reply(activityID), in)
	if got.Intent == nil || got.Intent.Sentence.Text != floor.Intent.Sentence.Text {
		t.Errorf("intent = %+v, want the floor's once the model cited our own message", got.Intent)
	}
}

// A model that finds a request the floor missed removes the "nobody said what
// this is for" gap, so the plan never states both.
func TestAModelIntentRemovesTheIntentGap(t *testing.T) {
	message := buyerMessage("Can we talk about the platform?")
	in := bookingInput(message)
	floor := floorFor(in)
	if floor.Intent != nil || !slices.ContainsFunc(floor.Unknowns, isIntentGap) {
		t.Fatalf("the fixture must leave the floor without a request; intent = %+v", floor.Intent)
	}
	got, _ := writtenPlan(t, `{"intent":{"text":"Daniel wants to talk about the platform.","evidence":[{"entity_type":"activity","entity_id":"`+messageID+`"}]}}`, in)
	if got.Intent == nil || slices.ContainsFunc(got.Unknowns, isIntentGap) {
		t.Errorf("intent = %+v, unknowns = %+v; want the request and no intent gap", got.Intent, got.Unknowns)
	}
}

func isIntentGap(unknown Unknown) bool {
	return unknown.Kind == crmcontracts.MeetingPlanUnknownKindMeetingPlanUnknownIntentNotCaptured
}

func citedIDs(evidence []crmcontracts.CompanyBriefEvidence) []string {
	out := make([]string, 0, len(evidence))
	for _, cited := range evidence {
		out = append(out, cited.EntityId.String())
	}
	return out
}
