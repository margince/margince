// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

import (
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy/langcopytest"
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
		Body: "Grow the delivery team by four engineers before the second quarter starts", StatedBy: "Daniel Terwersche",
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

// A relationship meeting keeps its own objective and opening. Turning the
// buyer's request into scoped work is the wrong move for a coffee.
func TestARelationshipMeetingDoesNotScopeTheRequest(t *testing.T) {
	in := bookingInput(buyerMessage(capacity))
	in.Subject = "Coffee with Daniel"
	plan := DeterministicPlan(in, rankClaims(in))
	if plan.Type.Value != crmcontracts.MeetingPlanTypeValueMeetingPlanTypeRelationship || plan.Intent == nil {
		t.Fatalf("type = %q, intent = %+v; want a relationship meeting with the request stated", plan.Type.Value, plan.Intent)
	}
	said := in.words()
	if plan.Objective == nil || plan.Objective.Sentence.Text != said.Say(objectiveWords.Relationship) {
		t.Errorf("objective = %+v, want the relationship objective", plan.Objective)
	}
	if plan.Opening == nil || strings.Contains(plan.Opening.Text, "first piece of work") {
		t.Errorf("opening = %+v, want one that does not scope the request", plan.Opening)
	}
	for _, question := range plan.Questions {
		if question.Ask == said.Say(intentWords.AskFirst) || question.Ask == said.Say(intentWords.AskOwner) {
			t.Errorf("question %q scopes the request in a relationship meeting", question.Ask)
		}
	}
}

// A relationship meeting asks no scoping question about the request, so the
// priority it was read from is asked about as an ordinary claim.
func TestARelationshipMeetingAsksAboutThePriorityTheRequestQuotes(t *testing.T) {
	in := bookingInput(buyerMessage("Thanks, see you then."))
	in.Subject = "Coffee with Daniel"
	in.Commitments = []ClaimIn{{
		ContactName: "Daniel Terwersche", Kind: kindPriority, Status: statusOpen, SourceID: activityID,
		Body: "Grow the delivery team by four engineers before the second quarter starts",
	}}
	in.History = append(in.History, HistoryIn{ID: activityID, Kind: "email", Direction: "inbound", At: at(8)})
	plan := DeterministicPlan(in, rankClaims(in))
	if plan.Type.Value != crmcontracts.MeetingPlanTypeValueMeetingPlanTypeRelationship || plan.Intent == nil {
		t.Fatalf("type = %q, intent = %+v; want a relationship meeting with the priority as its request", plan.Type.Value, plan.Intent)
	}
	if !slices.ContainsFunc(plan.Questions, func(q Question) bool { return strings.Contains(q.Ask, "four engineers") }) {
		t.Errorf("questions = %+v, want the priority asked about", plan.Questions)
	}
}

// A request filed under another deal was made for that deal, not for this
// meeting's.
func TestARequestOnAnotherDealIsNotThisMeetingsRequest(t *testing.T) {
	in := bookingInput(buyerMessage(capacity))
	in.Deal = &DealIn{ID: dealID, Name: "newgen staffing"}
	in.History[0].OtherDeal = &FiledDeal{ID: activityID, Name: "newgen pilot", State: "lost"}
	if plan := DeterministicPlan(in, rankClaims(in)); plan.Intent != nil {
		t.Errorf("a request on another deal became this meeting's: %q", plan.Intent.Sentence.Text)
	}
	in.History[0].OtherDeal = nil
	if plan := DeterministicPlan(in, rankClaims(in)); plan.Intent == nil {
		t.Error("a request on no other deal was dropped")
	}
}

// A priority read from a message filed under another deal was named for that
// deal, so it is not this meeting's request either.
func TestAPriorityOnAnotherDealIsNotThisMeetingsRequest(t *testing.T) {
	in := bookingInput(buyerMessage("Thanks, see you then."))
	in.Deal = &DealIn{ID: dealID, Name: "newgen staffing"}
	in.Commitments = []ClaimIn{{
		ContactName: "Daniel Terwersche", Kind: kindPriority, Status: statusOpen, SourceID: activityID,
		Body: "Grow the delivery team by four engineers before the second quarter starts",
	}}
	filed := HistoryIn{ID: activityID, Kind: "email", Direction: "inbound", At: at(8)}
	filed.OtherDeal = &FiledDeal{ID: activityID, Name: "newgen pilot", State: "lost"}
	in.History = append(in.History, filed)
	if plan := DeterministicPlan(in, rankClaims(in)); plan.Intent != nil {
		t.Errorf("a priority on another deal became this meeting's request: %q", plan.Intent.Sentence.Text)
	}
	in.History[1].OtherDeal = nil
	if plan := DeterministicPlan(in, rankClaims(in)); plan.Intent == nil {
		t.Error("a priority on no other deal was dropped")
	}
}

// What was written after a past meeting started is not why it was booked.
func TestAMessageAfterAPastMeetingIsNotItsRequest(t *testing.T) {
	message := buyerMessage(capacity)
	message.At = at(13)
	in := bookingInput(message)
	in.Now = at(14)
	if plan := DeterministicPlan(in, rankClaims(in)); plan.Intent != nil {
		t.Errorf("a message sent after the meeting became its request: %q", plan.Intent.Sentence.Text)
	}
	in.Excerpts[0].At, in.History[0].At = at(9), at(9)
	if plan := DeterministicPlan(in, rankClaims(in)); plan.Intent == nil {
		t.Error("a message sent before the past meeting was dropped")
	}
}

// When the intent quotes one priority, a second priority from the same message
// is still asked about.
func TestASecondPriorityInTheSameMessageIsStillAsked(t *testing.T) {
	in := bookingInput(buyerMessage("Thanks, see you then."))
	in.Commitments = []ClaimIn{{
		ContactName: "Daniel Terwersche", Kind: kindPriority, Status: statusOpen, SourceID: activityID,
		Body: "Grow the delivery team by four engineers before the second quarter starts",
	}, {
		ContactName: "Daniel Terwersche", Kind: kindPriority, Status: statusOpen, SourceID: activityID,
		Body: "Cut the onboarding time for new engineers to two weeks",
	}}
	in.History = append(in.History, HistoryIn{ID: activityID, Kind: "email", Direction: "inbound", At: at(8)})
	plan := DeterministicPlan(in, rankClaims(in))
	if plan.Intent == nil {
		t.Fatal("no intent read from the priorities")
	}
	other := in.Commitments[1].Body
	if plan.Intent.claimBody == other {
		other = in.Commitments[0].Body
	}
	if !slices.ContainsFunc(plan.Questions, func(q Question) bool { return strings.Contains(q.Ask, other) }) {
		t.Errorf("questions = %+v, want the priority the intent does not quote asked about", plan.Questions)
	}
}

// A short wrapped request line ending in a comma is part of the request; only
// a salutation and a name is a greeting.
func TestAWrappedRequestLineIsNotAGreeting(t *testing.T) {
	quote := intentQuote("We need pricing for three seats,\nand a start date in March for the whole team.")
	if !strings.Contains(quote, "pricing for three seats") {
		t.Errorf("quote = %q, want the first line kept", quote)
	}
	if quote := intentQuote("Hi Lars,\n" + capacity); strings.Contains(quote, "Hi Lars") {
		t.Errorf("quote = %q kept the greeting", quote)
	}
}

// A first line that carries a request after its greeting is kept whole.
func TestAGreetingLineThatGoesOnIntoTheRequestIsKept(t *testing.T) {
	for first, words := range map[string]string{"Hi Bob, about the Q3 renewal,": "Q3 renewal", "Hi Bob, about pricing,": "about pricing"} {
		quote := intentQuote(first + "\nwe need pricing for three more seats from March.")
		if !strings.Contains(quote, words) {
			t.Errorf("quote = %q, want the first line's request words %q kept", quote, words)
		}
	}
}

// The period after a title abbreviates it and does not end a sentence.
func TestATitleDoesNotEndTheQuotedSentence(t *testing.T) {
	quote := intentQuote("Dr. Weber asked me to write to you. We need two engineers from March for the platform. Thanks.")
	if !strings.Contains(quote, "two engineers from March") || strings.Contains(quote, "Thanks") {
		t.Errorf("quote = %q, want both sentences after the title and nothing more", quote)
	}
}

// A formal salutation is a greeting however many words it takes.
func TestALongFormalSalutationIsDroppedFromTheQuote(t *testing.T) {
	for _, greeting := range []string{"Sehr geehrte Damen und Herren,", "Kính gửi anh chị Lan,"} {
		quote := intentQuote(greeting + "\nwir brauchen zwei Entwickler ab März für die neue Plattform.")
		if !strings.HasPrefix(quote, "wir brauchen") {
			t.Errorf("quote = %q, want the salutation %q dropped", quote, greeting)
		}
	}
}

// An address form such as "Team" ends its sentence; only a title abbreviates.
func TestAnAddressFormBeforeAPeriodEndsTheSentence(t *testing.T) {
	quote := intentQuote("Hi Team. We need two engineers for the platform from March. Thanks. More text.")
	if !strings.Contains(quote, "two engineers") || strings.Contains(quote, "Thanks") {
		t.Errorf("quote = %q, want the greeting and the request and nothing more", quote)
	}
}

// A name typed in lower case keeps its case at the start of a line.
func TestAnAskersNameKeepsItsCase(t *testing.T) {
	in := bookingInput(buyerMessage(capacity))
	intent := statedIntentFor(in, rankClaims(in))
	intent.Author = "van Dijk"
	if why := in.words().intentQuestions(intent)[0].Why; !strings.HasPrefix(why, "van Dijk ") {
		t.Errorf("why = %q, want the name as typed", why)
	}
}

// A request whose sender matched nobody still reads as a sentence in every
// line built on it.
func TestAnUnnamedAskerReadsInEveryLanguage(t *testing.T) {
	for _, language := range []string{"en", "de", "vi"} {
		in := bookingInput(buyerMessage(capacity))
		in.Language = language
		intent := statedIntentFor(in, rankClaims(in))
		intent.Author = ""
		typ := classifyMeeting(in, intent)
		lines := []string{
			objectiveFor(in, typ, intent, rankClaims(in)).Sentence.Text,
			openingFor(in, typ, intent).Text,
		}
		for _, question := range in.words().intentQuestions(intent) {
			lines = append(lines, question.Why)
		}
		for _, line := range lines {
			first, _ := utf8.DecodeRuneInString(line)
			if strings.Contains(line, "them's") || strings.Contains(line, "von der") || !unicode.IsUpper(first) {
				t.Errorf("%s: %q does not read with no asker named", language, line)
			}
		}
	}
}

// A priority is the contact's own request only when a buyer-side contact wrote
// the conversation it was read from. One a colleague recorded is their note,
// and no plan line may cite it as the buyer's words.
func TestAPriorityAColleagueRecordedIsTheirNote(t *testing.T) {
	recorded := func(statedBy string) Input {
		in := bookingInput(buyerMessage("Thanks, see you then."))
		in.Commitments = []ClaimIn{{
			ContactName: "Daniel Terwersche", Kind: kindPriority, Status: statusOpen, SourceID: activityID,
			Body: "Grow the delivery team by four engineers before the second quarter starts", StatedBy: statedBy,
		}}
		in.History = append(in.History, HistoryIn{ID: activityID, Kind: "note", At: at(8)})
		return in
	}
	in := recorded("")
	plan := DeterministicPlan(in, rankClaims(in))
	want := "Your colleague noted: “Grow the delivery team by four engineers before the second quarter starts”"
	if plan.Intent == nil || plan.Intent.Sentence.Text != want || plan.Intent.Author != "" {
		t.Fatalf("intent = %+v, want %q with no buyer named", plan.Intent, want)
	}
	if buyerStated(in, plan.Intent, plan.Intent.Sentence.Evidence) {
		t.Error("a colleague's note was accepted as the buyer's own words")
	}
	said := in.words()
	for _, line := range []string{plan.Objective.Sentence.Text, plan.Opening.Text} {
		if strings.Contains(line, said.Say(moveWords.Buyer)) || strings.Contains(line, "first piece of work") {
			t.Errorf("plan line %q builds on the note as the buyer's request", line)
		}
	}
	for _, question := range plan.Questions {
		if question.Ask == said.Say(intentWords.AskFirst) || question.Ask == said.Say(intentWords.AskOwner) {
			t.Errorf("question %q scopes a colleague's note as the buyer's request", question.Ask)
		}
	}

	in = recorded("Daniel Terwersche")
	plan = DeterministicPlan(in, rankClaims(in))
	if plan.Intent == nil || !strings.HasPrefix(plan.Intent.Sentence.Text, "Daniel Terwersche named this as a priority") ||
		plan.Intent.Author != "Daniel Terwersche" {
		t.Errorf("intent = %+v, want the priority Daniel wrote attributed to him", plan.Intent)
	}
}

// The colleague's note reads in every language.
func TestAColleaguesNoteReadsInEveryLanguage(t *testing.T) {
	for _, language := range []string{"en", "de", "vi"} {
		in := bookingInput(buyerMessage("Thanks, see you then."))
		in.Language = language
		in.Commitments = []ClaimIn{{
			ContactName: "Daniel Terwersche", Kind: kindPriority, Status: statusOpen, SourceID: activityID,
			Body: "Grow the delivery team by four engineers before the second quarter starts",
		}}
		plan := DeterministicPlan(in, rankClaims(in))
		if plan.Intent == nil || strings.Contains(plan.Intent.Sentence.Text, "Daniel") ||
			!strings.Contains(plan.Intent.Sentence.Text, "four engineers") {
			t.Errorf("%s: intent = %+v, want the colleague's note naming nobody on the buyer's side", language, plan.Intent)
		}
	}
}

// A priority a colleague recorded is filed under a buyer contact, and that
// contact did not say it. No question or talking point names them as its
// speaker, in any language; one the contact wrote names who wrote it.
func TestNoLineNamesTheContactAColleaguesNoteIsFiledUnder(t *testing.T) {
	const body = "Grow the delivery team by four engineers before the second quarter starts"
	for _, language := range []string{"en", "de", "vi"} {
		for _, statedBy := range []string{"", "Nabil Kurt"} {
			in := bookingInput(buyerMessage("Thanks, see you then."))
			in.Language = language
			in.Commitments = []ClaimIn{
				{ContactName: "Daniel Terwersche", Kind: kindPriority, Status: statusOpen, SourceID: activityID, Body: body, StatedBy: statedBy},
				{ContactName: "Daniel Terwersche", Kind: kindSuccessCriterion, Status: statusOpen, SourceID: activityID, Body: body, StatedBy: statedBy},
			}
			plan := DeterministicPlan(in, rankClaims(in))
			said := in.words()
			var lines []string
			asked := false
			for _, question := range plan.Questions {
				lines = append(lines, question.Ask, question.Why)
				asked = asked || strings.Contains(question.Ask, "four engineers")
			}
			// A priority the buyer wrote is the request, and its intent questions ask it.
			if statedBy == "" && !asked {
				t.Fatalf("%s: no question asks about the colleague's note: %+v", language, plan.Questions)
			}
			for _, claim := range in.Commitments {
				lines = append(lines, said.talkingPointLine(claim))
			}
			for _, line := range lines {
				if strings.Contains(line, "Daniel") {
					t.Errorf("%s, stated by %q: %q names the contact the claim is filed under", language, statedBy, line)
				}
				if statedBy != "" && strings.Contains(line, "four engineers") && !strings.Contains(line, statedBy) {
					t.Errorf("%s: %q leaves out %s, who wrote it", language, line, statedBy)
				}
			}
		}
	}
}

// The copy for a claim with no buyer-side author speaks for the record, never as
// we or chúng tôi. The census checks it without the rep's own voice.
func TestTheNotedCopySpeaksForTheRecord(t *testing.T) {
	langcopytest.Census(t, map[string]langcopy.Phrase{
		"ChangedNoted":  questionWords.ChangedNoted,
		"NamedNoted":    questionWords.NamedNoted,
		"PriorityNoted": sectionWords.PriorityNoted,
		"SuccessNoted":  sectionWords.SuccessNoted,
	})
}

// A meeting with no deal has no deal of its own. A request filed under any
// deal, a won one included, is that deal's request and not this meeting's.
func TestARequestUnderAWonDealIsNotTheRequestOfAMeetingWithNoDeal(t *testing.T) {
	in := bookingInput(buyerMessage(capacity))
	in.History[0].Filed = []FiledDeal{{ID: dealID, Name: "newgen pilot", State: "won"}}
	fileUnderDeal(&in)
	if plan := DeterministicPlan(in, rankClaims(in)); plan.Intent != nil {
		t.Errorf("a request under a won deal became the request of a meeting with no deal: %q", plan.Intent.Sentence.Text)
	}

	in = bookingInput(buyerMessage("Thanks, see you then."))
	in.Commitments = []ClaimIn{{
		ContactName: "Daniel Terwersche", Kind: kindPriority, Status: statusOpen, SourceID: activityID,
		Body: "Grow the delivery team by four engineers before the second quarter starts", StatedBy: "Daniel Terwersche",
	}}
	in.History = append(in.History, HistoryIn{
		ID: activityID, Kind: "email", Direction: "inbound", At: at(8),
		Filed: []FiledDeal{{ID: dealID, Name: "newgen pilot", State: "won"}},
	})
	fileUnderDeal(&in)
	if plan := DeterministicPlan(in, rankClaims(in)); plan.Intent != nil {
		t.Errorf("a priority under a won deal became the request of a meeting with no deal: %q", plan.Intent.Sentence.Text)
	}
}

// A relationship meeting keeps its own objective when the buyer named a
// priority. Nothing in it turns the request into a first piece of work.
func TestARelationshipMeetingWithANamedPriorityKeepsItsObjective(t *testing.T) {
	in := bookingInput(buyerMessage("Thanks, see you then."))
	in.Subject = "Coffee with Daniel"
	in.Commitments = []ClaimIn{{
		ContactName: "Daniel Terwersche", Kind: kindPriority, Status: statusOpen, SourceID: activityID,
		Body: "Grow the delivery team by four engineers before the second quarter starts", StatedBy: "Daniel Terwersche",
	}}
	in.History = append(in.History, HistoryIn{ID: activityID, Kind: "email", Direction: "inbound", At: at(8)})
	plan := DeterministicPlan(in, rankClaims(in))
	said := in.words()
	if plan.Intent == nil || plan.Objective == nil || plan.Objective.Sentence.Text != said.Say(objectiveWords.Relationship) {
		t.Fatalf("intent = %+v, objective = %+v; want the request stated and the relationship objective", plan.Intent, plan.Objective)
	}
	if plan.Opening == nil || strings.Contains(plan.Opening.Text, "first piece of work") {
		t.Errorf("opening = %+v, want one that does not scope the request", plan.Opening)
	}
}
