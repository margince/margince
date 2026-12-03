// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contactbrief

// What the two writers guarantee, and what the grounding filter refuses.
//
// The fixture is one relationship a reader could act on: an unanswered
// objection, a promise we owe, an open deal and a message whose words are not
// this reader's. Every case below is one thing a reader would be misled by if
// it stopped holding.

import (
	"context"
	"strings"
	"testing"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
	"github.com/margince/margince/backend/internal/shared/ports/model"
	"github.com/margince/margince/backend/internal/shared/schema"
)

// The records every fixture here is about.
const (
	briefContactID = "11111111-1111-4111-8111-111111111111"
	briefDealID    = "22222222-2222-4222-8222-222222222222"
	objectionID    = "33333333-3333-4333-8333-333333333333"
	schedulingID   = "44444444-4444-4444-8444-444444444444"
	strangerID     = "55555555-5555-4555-8555-555555555555"
)

func inputFixture() Input {
	return Input{
		ID: briefContactID, Name: "Anna Weber", Title: "Head of Operations", Employer: "Acme Logistik GmbH",
		BuyingRole: "economic_buyer", Strength: 64,
		LastInbound:  "2026-08-29T08:10:00Z",
		LastOutbound: "2026-08-20T16:00:00Z",
		OpenDeal: &DealIn{
			ID: briefDealID, Name: "Acme renewal 2027", Stage: "negotiation",
			AmountMinor: 18_000_000, Currency: "EUR", CloseDate: "2026-11-30",
		},
		Changes: []ChangeIn{{Kind: "replied_after_gap", At: "2026-08-29T08:10:00Z", Days: 34}},
		Claims: []ClaimIn{{
			Kind: "objection", Body: "One listed sub-processor blocks legal sign-off.",
			Status: "open", Quote: "we cannot go ahead while the analytics vendor is on it",
			SourceID: objectionID, StatedBy: "Anna Weber",
		}},
		Recent: []ActIn{
			{
				ID: schedulingID, Kind: "email", Subject: "Re: renewal call",
				Preview: "Thursday at ten works for me.", Speaker: &Speaker{Kind: "them"}, At: "2026-08-29T08:10:00Z",
			},
			{
				ID: objectionID, Kind: "email", Subject: "Sub-processor list before we sign",
				Preview: "We cannot go ahead while the analytics vendor is on it.",
				Move:    "needs_reply", Speaker: &Speaker{Kind: "them"}, At: "2026-08-24T09:00:00Z",
			},
		},
	}
}

// scriptedLane answers as a model shown inputFixture's request: each record id
// in reply spelled as the ref that request showed.
type scriptedLane struct{ reply string }

func (l *scriptedLane) Complete(context.Context, model.Request) (model.Response, error) {
	return model.Response{Text: cited(inputFixture(), l.reply)}, nil
}

type nonsenseLane struct{}

func (nonsenseLane) Complete(context.Context, model.Request) (model.Response, error) {
	return model.Response{Text: "I'm afraid I can't do that."}, nil
}

// A brief nobody can check is worse than no brief: the reader sees an assertion
// about a contact with nothing to check it against.
func TestParseBriefDropsSentencesCitingRecordsTheInputNeverHeld(t *testing.T) {
	t.Parallel()
	kept, err := parseCitedBrief(`{"sentences":[
		{"text":"They are waiting on the sub-processor list.","evidence":[
			{"entity_type":"activity","entity_id":"`+objectionID+`"}]},
		{"text":"They spoke to your CFO last week.","evidence":[
			{"entity_type":"activity","entity_id":"`+strangerID+`"}]}
	]}`, briefContactID, inputFixture())
	if err != nil {
		t.Fatalf("ParseBrief: %v", err)
	}
	if len(kept) != 1 {
		t.Fatalf("kept %d sentence(s), want only the grounded one: %+v", len(kept), kept)
	}
	if !strings.Contains(kept[0].Text, "sub-processor") {
		t.Errorf("kept %q, want the sentence citing a record this input carried", kept[0].Text)
	}
}

// The pair is the reference, not the id: a real deal id cited as a contact
// passes an id-only check and then routes the reader to the wrong screen.
func TestParseBriefDropsARealIDCitedAsTheWrongKind(t *testing.T) {
	t.Parallel()
	kept, err := parseCitedBrief(`{"sentences":[
		{"text":"They own the renewal.","evidence":[
			{"entity_type":"contact","entity_id":"`+briefDealID+`"}]}
	]}`, briefContactID, inputFixture())
	if err != nil {
		t.Fatalf("ParseBrief: %v", err)
	}
	if len(kept) != 0 {
		t.Errorf("kept %+v, want the deal-cited-as-a-contact sentence dropped", kept)
	}
}

// The brief is about ONE contact. Accepting any contact citation would let a
// reply hand back an id this reader never saw, rendered as a link they could
// click into a record their scope may hide.
func TestParseBriefRefusesAContactCitationThatIsNotThisContact(t *testing.T) {
	t.Parallel()
	kept, err := parseCitedBrief(`{"sentences":[
		{"text":"They are the economic buyer.","evidence":[
			{"entity_type":"contact","entity_id":"`+strangerID+`"}]}
	]}`, briefContactID, inputFixture())
	if err != nil {
		t.Fatalf("ParseBrief: %v", err)
	}
	if len(kept) != 0 {
		t.Errorf("kept %+v, want a sentence about another contact dropped", kept)
	}
}

// An unlabelled claim is read as a fact, which is the strictest reading: it
// must be grounded and it may not judge. A nature nobody defined is read the
// same way rather than passed through to a card that would render it.
func TestAnUnknownNatureIsReadAsAFact(t *testing.T) {
	t.Parallel()
	kept, err := parseCitedBrief(`{"sentences":[
		{"text":"They are waiting on us.","nature":"prophecy","evidence":[
			{"entity_type":"contact","entity_id":"`+briefContactID+`"}]}
	]}`, briefContactID, inputFixture())
	if err != nil {
		t.Fatalf("ParseBrief: %v", err)
	}
	if len(kept) != 1 || kept[0].Nature != natureFact {
		t.Errorf("kept %+v, want the unknown nature read as a fact", kept)
	}
}

// The card is four or five sentences beside a page already full of actions. A
// brief offering three moves has handed back the triage it existed to do.
func TestOnlyTheFirstRecommendationSurvives(t *testing.T) {
	t.Parallel()
	kept, err := parseCitedBrief(`{"sentences":[
		{"text":"Send the sub-processor list today.","nature":"recommendation","evidence":[
			{"entity_type":"activity","entity_id":"`+objectionID+`"}]},
		{"text":"Also call their legal team.","nature":"recommendation","evidence":[
			{"entity_type":"activity","entity_id":"`+objectionID+`"}]}
	]}`, briefContactID, inputFixture())
	if err != nil {
		t.Fatalf("ParseBrief: %v", err)
	}
	if len(kept) != maxRecommendations {
		t.Fatalf("kept %d recommendation(s), want %d: %+v", len(kept), maxRecommendations, kept)
	}
	if !strings.Contains(kept[0].Text, "sub-processor list") {
		t.Errorf("kept %q, want the first move rather than a later one", kept[0].Text)
	}
}

// An ungrounded recommendation must not spend the budget: counting it first
// would let one malformed claim suppress the valid advice behind it, and the
// reader would lose the advice and be told nothing about why.
func TestTheAdviceBudgetIsSpentOnlyByAdviceTheReaderSees(t *testing.T) {
	t.Parallel()
	kept, err := parseCitedBrief(`{"sentences":[
		{"text":"Call the CFO.","nature":"recommendation","evidence":[
			{"entity_type":"activity","entity_id":"`+strangerID+`"}]},
		{"text":"Send the sub-processor list today.","nature":"recommendation","evidence":[
			{"entity_type":"activity","entity_id":"`+objectionID+`"}]}
	]}`, briefContactID, inputFixture())
	if err != nil {
		t.Fatalf("ParseBrief: %v", err)
	}
	if len(kept) != 1 || !strings.Contains(kept[0].Text, "sub-processor list") {
		t.Fatalf("kept %+v, want the grounded move the ungrounded one preceded", kept)
	}
}

// A model that wraps its JSON in a ```json fence is answering correctly.
// Trimming whitespace alone would drop the whole lane to the floor on those
// providers, invisibly — the reader would only see a plainer brief.
func TestParseBriefReadsAFencedReply(t *testing.T) {
	t.Parallel()
	kept, err := parseCitedBrief("```json\n"+`{"sentences":[
		{"text":"They are waiting on the list.","evidence":[
			{"entity_type":"activity","entity_id":"`+objectionID+`"}]}
	]}`+"\n```", briefContactID, inputFixture())
	if err != nil {
		t.Fatalf("ParseBrief: %v", err)
	}
	if len(kept) != 1 {
		t.Errorf("kept %d sentence(s) from a fenced reply, want 1", len(kept))
	}
}

// Write degrades rather than failing, and says which writer the reader has.
func TestWriteFallsBackRatherThanFailing(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		lane Completer
	}{
		{"no lane configured", nil},
		{"a reply that is not JSON", nonsenseLane{}},
		// Parseable, and every sentence cites a record this input never held —
		// so nothing survives grounding, and a brief of nothing is not an
		// answer.
		{"a reply that cites nothing of this contact", &scriptedLane{reply: `{"sentences":[
			{"text":"They spoke to your CFO.","evidence":[
				{"entity_type":"activity","entity_id":"` + strangerID + `"}]}]}`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			written, by, laneFailed := Write(t.Context(), tc.lane, briefContactID, inputFixture(),
				string(textlang.English))
			if laneFailed != (tc.lane != nil) {
				t.Errorf("laneFailed = %v; only a configured lane that failed may keep its floor out of the cache", laneFailed)
			}
			if by != crmcontracts.WrittenByDeterministic {
				t.Errorf("generated_by = %q, want the floor named honestly", by)
			}
			if len(written) == 0 {
				t.Error("the floor wrote nothing, so the card would render blank")
			}
		})
	}
}

// The model path reports itself as the model path, and keeps only what grounds.
func TestWriteKeepsWhatItGroundsAndNamesTheModel(t *testing.T) {
	t.Parallel()
	lane := &scriptedLane{reply: `{"sentences":[
		{"text":"They are waiting on the sub-processor list before legal signs.","evidence":[
			{"entity_type":"activity","entity_id":"` + objectionID + `"}]},
		{"text":"This renewal cannot close until that is answered.","nature":"assessment","evidence":[
			{"entity_type":"deal","entity_id":"` + briefDealID + `"}]},
		{"text":"They spoke to your CFO.","evidence":[
			{"entity_type":"activity","entity_id":"` + strangerID + `"}]}
	]}`}
	written, by, laneFailed := Write(t.Context(), lane, briefContactID, inputFixture(), string(textlang.English))
	if laneFailed {
		t.Fatal("a lane that answered was reported as failed")
	}
	if by != crmcontracts.WrittenByModel {
		t.Fatalf("generated_by = %q, want the model path", by)
	}
	if len(written) != 2 {
		t.Fatalf("kept %d sentence(s), want the two grounded ones: %+v", len(written), written)
	}
	if written[1].Nature != natureAssessment {
		t.Errorf("nature = %q, want the judgment labelled as one", written[1].Nature)
	}
}

func TestAMoveWrittenAsAPromiseIsRefusedWithoutSpendingTheAdviceBudget(t *testing.T) {
	t.Parallel()
	move := func(text string) string {
		return `{"text":"` + text + `","nature":"recommendation","evidence":[{"entity_type":"activity","entity_id":"` + objectionID + `"}]}`
	}
	var moves []string
	for range maxRecommendations {
		moves = append(moves, move("I'll send the sub-processor list once legal completes its review."))
	}
	moves = append(moves, move("Send them the sub-processor list once legal finishes its review."))
	kept, err := parseCitedBrief(`{"sentences":[`+strings.Join(moves, ",")+`]}`, briefContactID, inputFixture())
	if err != nil {
		t.Fatalf("ParseBrief: %v", err)
	}
	if len(kept) != 1 || kept[0].Text != "Send them the sub-processor list once legal finishes its review." {
		t.Fatalf("kept %+v, want only the move addressed to the reader", kept)
	}
}

// A move is read off its own message. A newer message the reader may not read
// can have answered it, so the model is never told an older one waits.
func TestNoMoveIsShownBehindAMessageTheReaderMayNotRead(t *testing.T) {
	t.Parallel()
	open := inputFixture()
	if !strings.Contains(BriefRequest(open, "en").Messages[0].Content, `"move":"needs_reply"`) {
		t.Fatal("with no withheld message, the request must still carry the server's move")
	}

	held := inputFixture()
	held.Recent = append([]ActIn{{ID: strangerID, Kind: "email", Withheld: true, At: "2026-09-02T08:00:00Z"}}, held.Recent...)
	if content := BriefRequest(held, "en").Messages[0].Content; strings.Contains(content, `"move"`) {
		t.Errorf("a move behind a withheld message reached the prompt: %s", content)
	}
	if held.Recent[2].Move != "needs_reply" {
		t.Error("building the request rewrote the caller's input")
	}
}

// The request sends the shape ParseBrief reads, and that shape admits a reply ParseBrief keeps.
func TestTheBriefRequestSendsTheShapeItsParserReads(t *testing.T) {
	in := inputFixture()
	req := BriefRequest(in, string(textlang.English))
	if len(req.ResponseSchema) == 0 {
		t.Fatal("the brief request carries no response schema, so a decoder may write any shape")
	}
	good := `{"sentences":[{"text":"Anna runs operations.","nature":"fact","evidence":[{"entity_type":"contact","entity_id":"c1"}]}]}`
	if kept, err := ParseBrief(good, briefContactID, in); err != nil || len(kept) != 1 {
		t.Fatalf("the parser kept %d sentences of the well-formed reply (%v), want 1", len(kept), err)
	}
	if err := schema.ValidateJSON(req.ResponseSchema, good); err != nil {
		t.Errorf("the schema refuses a reply the parser keeps: %v", err)
	}
	invented := strings.Replace(good, `"nature":"fact"`, `"nature":"rumour"`, 1)
	if err := schema.ValidateJSON(req.ResponseSchema, invented); err == nil {
		t.Error("the schema admits a nature the brief does not label claims with")
	}
}
