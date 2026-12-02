// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

import (
	"slices"
	"strings"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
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
		Text: body, BuyerAuthor: "Daniel Terwersche",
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
		!strings.Contains(wired.Intent.Sentence.Text, "Daniel Terwersche") {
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
	said := in.words()
	for _, question := range wired.Questions {
		if question.Ask == said.Say(questionWords.Intent) || question.Ask == said.Say(questionWords.Funding) {
			t.Errorf("the plan states the request and still asks %q", question.Ask)
		}
	}
	if len(wired.Questions) == 0 || wired.Questions[0].Ask != said.Say(intentWords.AskFirst) {
		t.Errorf("questions = %+v, want the first piece of work asked first", wired.Questions)
	}
	if len(wired.Questions) > questionCap {
		t.Errorf("questions = %d, want at most %d", len(wired.Questions), questionCap)
	}
	if wired.Objective == nil || !strings.Contains(wired.Objective.Sentence.Text, "Daniel Terwersche") {
		t.Errorf("objective = %+v, want it aimed at Daniel's request", wired.Objective)
	}
	if wired.Readiness != crmcontracts.MeetingPlanReadinessMeetingPlanReadinessPrepared {
		t.Errorf("readiness = %q, want prepared", wired.Readiness)
	}
}

// Only a room contact's own recent words state the request. Our message, a
// sender outside the room, calendar traffic, an old message or a one-line
// acknowledgement never becomes it.
func TestOnlyTheBuyersOwnWordsStateTheRequest(t *testing.T) {
	cases := map[string]func(*ExcerptIn){
		"our own message":           func(m *ExcerptIn) { m.Direction = "outbound"; m.BuyerAuthor = "" },
		"a sender outside the room": func(m *ExcerptIn) { m.BuyerAuthor = "" },
		"an invitation reply":       func(m *ExcerptIn) { m.CalendarMethod = "REPLY" },
		"an invitation":             func(m *ExcerptIn) { m.CalendarMethod = "REQUEST" },
		"an acknowledgement":        func(m *ExcerptIn) { m.Text = "Thanks, see you then." },
		"a message from months ago": func(m *ExcerptIn) { m.At = at(12).Add(-intentWindow - time.Hour) },
		"a request under a quote":   func(m *ExcerptIn) { m.Text = "Sounds good.\n\nOn Mon, Daniel wrote:\n> " + capacity },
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

// An old priority is not why a new meeting was booked.
func TestAnOldPriorityIsNotTheRequest(t *testing.T) {
	in := bookingInput(buyerMessage("Thanks, see you then."))
	in.Commitments = []ClaimIn{{
		ContactName: "Daniel Terwersche", Kind: kindPriority, Status: statusOpen, SourceID: activityID,
		Body:       "Grow the delivery team by four engineers before the second quarter starts",
		OccurredAt: &Occurred{At: at(12).Add(-intentWindow - time.Hour)},
	}}
	if plan := DeterministicPlan(in, rankClaims(in)); plan.Intent != nil {
		t.Errorf("a priority older than the window became the request: %q", plan.Intent.Sentence.Text)
	}
}

// The author is the contact record whose id wrote the message. A sending
// system or a message with no author names nobody, however it is labelled.
func TestTheAuthorIsTheContactRecordThatWroteIt(t *testing.T) {
	daniel := ids.NewV7()
	voice := func(kind crmcontracts.ActivityAuthorKind) *crmcontracts.ActivityVoice {
		contact := openapi_types.UUID(daniel)
		return &crmcontracts.ActivityVoice{Author: &crmcontracts.ActivityAuthor{
			Kind: kind, ContactId: &contact, DisplayName: new("Daniel Terwersche"),
		}}
	}
	if id, name, ok := authorContact(voice(crmcontracts.ActivityAuthorKindContactRecord)); !ok || id != daniel || name != "Daniel Terwersche" {
		t.Errorf("a contact's message is authored by %v %q %v, want Daniel", id, name, ok)
	}
	if _, _, ok := authorContact(voice(crmcontracts.ActivityAuthorKindMachine)); ok {
		t.Error("a sending system was taken as an author")
	}
	if _, _, ok := authorContact(nil); ok {
		t.Error("a message with no author was taken as authored")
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
		Text: "We can offer two senior engineers from March.",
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

// A model that finds a request the floor missed drops the floor's question
// about why they booked. The plan never asks what it states.
func TestAModelIntentDropsTheIntentQuestion(t *testing.T) {
	message := buyerMessage("Can we talk about the platform?")
	in := bookingInput(message)
	floor := floorFor(in)
	if floor.Intent != nil || !slices.ContainsFunc(floor.Questions, asksIntent) {
		t.Fatalf("the fixture must leave the floor without a request; intent = %+v", floor.Intent)
	}
	got, _ := writtenPlan(t, `{"intent":{"text":"Daniel wants to talk about the platform.","evidence":[{"entity_type":"activity","entity_id":"`+messageID+`"}]}}`, in)
	if got.Intent == nil || slices.ContainsFunc(got.Questions, asksIntent) {
		t.Errorf("intent = %+v, questions = %+v; want the request and no intent question", got.Intent, got.Questions)
	}
}

func asksIntent(question Question) bool { return question.asksIntent }

func citedIDs(evidence []crmcontracts.CompanyBriefEvidence) []string {
	out := make([]string, 0, len(evidence))
	for _, cited := range evidence {
		out = append(out, cited.EntityId.String())
	}
	return out
}

// The quoted thread under a reply is cut by characters, not bytes. Umlauts
// before it must not move the cut.
func TestTheQuoteUnderAReplyIsCutByCharacters(t *testing.T) {
	own := "Wir brauchen Entwicklerkapazität für unser Spec-Driven-Team, ohne feste Stellen. Könnt ihr helfen?"
	message := buyerMessage(own + "\n\nAm Montag schrieb Lars:\n> Gern, wann passt es?")
	message.Kind = "email"
	in := bookingInput(message)
	plan := DeterministicPlan(in, rankClaims(in))
	if plan.Intent == nil || !strings.Contains(plan.Intent.Sentence.Text, "Könnt ihr helfen?") {
		t.Fatalf("intent = %+v, want the buyer's own two sentences whole", plan.Intent)
	}
	if strings.Contains(plan.Intent.Sentence.Text, "Montag") || strings.Contains(plan.Intent.Sentence.Text, "Gern") {
		t.Errorf("intent %q kept the quoted thread", plan.Intent.Sentence.Text)
	}
	if prompt := promptMessageOf(message, HistoryIn{}, false); strings.Contains(prompt.Text, "Gern, wann") {
		t.Errorf("the model is shown the quoted thread: %q", prompt.Text)
	}
}

// The plan prompt hands the model the buyer's mail once. The stated intent
// quotes it only when the moments do not already carry that message.
func TestThePlanPromptQuotesTheRequestOnce(t *testing.T) {
	in := bookingInput(buyerMessage(capacity))
	floor := floorFor(in)
	if floor.Intent == nil {
		t.Fatal("the fixture must state a request")
	}
	prompt := encodePlanPrompt(planPromptOf(in, floor))
	if got := strings.Count(prompt, "engineering capacity"); got != 1 {
		t.Errorf("the prompt holds the request %d times, want once: %s", got, prompt)
	}
	if !strings.Contains(prompt, `"stated_intent":{"activity_id":"`+messageID+`"}`) {
		t.Errorf("the stated intent should name the message it was read from, got %s", prompt)
	}
	floor.Arc = nil
	if unshown := planPromptOf(in, floor); unshown.StatedIntent == nil || unshown.StatedIntent.Text != floor.Intent.Sentence.Text {
		t.Errorf("with the message out of the moments, the stated intent = %+v, want the quote", unshown.StatedIntent)
	}
}

// The prompt marks the messages an intent may rest on, by the parser's own
// rule. The model is never asked for an intent the parser would drop.
func TestThePromptMarksTheMessagesAnIntentMayRestOn(t *testing.T) {
	in := bookingInput(buyerMessage(capacity))
	outsider := buyerMessage(capacity)
	outsider.ActivityID, outsider.BuyerAuthor = activityID, ""
	in.Excerpts = append(in.Excerpts, outsider)
	in.History = append(in.History, HistoryIn{ID: activityID, Kind: "message", Direction: "inbound", At: at(9)})
	marked := map[string]bool{}
	for _, moment := range planPromptOf(in, floorFor(in)).Moments {
		for _, message := range moment.Messages {
			marked[message.ActivityID] = message.FromTheirSide
		}
	}
	if !marked[messageID] || marked[activityID] {
		t.Errorf("marked = %v, want only the room contact's message marked", marked)
	}
}
