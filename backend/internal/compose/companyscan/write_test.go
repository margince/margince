// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package companyscan

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/company360"
	"github.com/margince/margince/backend/internal/compose/companybrief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// The grounding is the whole promise: a finding the reader sees rests on a
// message they were given and quotes words that message contains. Everything
// else the model says is dropped, and what survives carries the receipt the
// page draws.

var scanAt = time.Date(2026, 8, 19, 8, 45, 0, 0, time.UTC)

func scanInput() (Input, MessageIn) {
	nudge := MessageIn{
		ID: ids.NewV7(), Kind: "email", Direction: "inbound", At: scanAt,
		Subject: "Re: Telematics — next steps",
		Text:    "Morning — did the sample reports get held up somewhere? The team is meeting on Thursday.",
	}
	return Input{
		Account:  companybrief.Input{Name: "Nordlicht Logistik AG"},
		Messages: []MessageIn{nudge},
	}, nudge
}

func reply(findings ...map[string]any) string {
	encoded, err := json.Marshal(map[string]any{"findings": findings})
	if err != nil {
		panic(err)
	}
	return string(encoded)
}

func finding(message MessageIn, quote string) map[string]any {
	return map[string]any{
		"kind": "question_unanswered", "title": "Answer where the reports are",
		"reason":     "Jonas asked where the sample reports are and nobody has written back.",
		"message_id": message.ID.String(), "quote": quote, "action": "draft_reply",
	}
}

func TestAGroundedFindingCarriesTheMessageAsItsReceipt(t *testing.T) {
	in, nudge := scanInput()
	companyID := ids.New[ids.CompanyKind]()

	kept, refused, err := parseIDs(reply(finding(nudge, "did the sample reports get held up somewhere?")), companyID, in)
	if err != nil || len(refused) != 0 || len(kept) != 1 {
		t.Fatalf("kept %d, refused %v, err %v — want the one grounded finding", len(kept), refused, err)
	}
	got := kept[0]
	if got.Kind != companiesapi.Company360SuggestionKindQuestionUnanswered {
		t.Errorf("kind = %q", got.Kind)
	}
	if got.WrittenBy == nil || *got.WrittenBy != commonapi.WrittenByModel {
		t.Errorf("written_by = %v, want the model named as the writer", got.WrittenBy)
	}
	cited := got.Evidence[0]
	if cited.EntityType != commonapi.CompanyBriefEvidenceEntityTypeActivity || cited.EntityId.String() != nudge.ID.String() {
		t.Errorf("evidence = %+v, want the cited message", cited)
	}
	if cited.Quote == nil || *cited.Quote != "did the sample reports get held up somewhere?" {
		t.Errorf("quote = %v, want the verbatim words", cited.Quote)
	}
	if cited.Name == nil || *cited.Name != nudge.Subject || cited.At == nil || !cited.At.Equal(scanAt) {
		t.Errorf("name = %v, at = %v; want the subject and the date the message carries", cited.Name, cited.At)
	}
	if cited.Origin == nil || *cited.Origin != "Email they sent" {
		t.Errorf("origin = %v", cited.Origin)
	}
	if got.Action == nil || got.Action.Kind != companiesapi.Company360SuggestionActionKindDraftReply ||
		got.Action.ActivityId == nil || got.Action.ActivityId.String() != nudge.ID.String() {
		t.Errorf("action = %+v, want a draft anchored on the message", got.Action)
	}
	if got.Fingerprint == "" || got.DueAt == nil || !got.DueAt.Equal(scanAt) {
		t.Errorf("fingerprint %q, due %v — a finding is identified and dated by its evidence", got.Fingerprint, got.DueAt)
	}
}

// A quote that is not in the message is the fabrication this filter exists
// to refuse. The finding goes whole; it is not shown with the quote removed.
func TestAFindingWhoseQuoteIsNotInItsMessageIsRefused(t *testing.T) {
	in, nudge := scanInput()

	kept, refused, err := parseIDs(reply(finding(nudge, "we need this by Monday or the deal is off")), ids.CompanyID{}, in)
	if err != nil {
		t.Fatal(err)
	}
	if len(kept) != 0 || len(refused) != 1 || !strings.Contains(refused[0], "verbatim") {
		t.Errorf("kept %d, refused %v — want the finding refused for its quote", len(kept), refused)
	}
}

// Whitespace is the one thing a quote may fold: a body arrives with its line
// breaks, and a model that reads across one writes a sentence.
func TestAQuoteMayFoldTheMessagesLineBreaks(t *testing.T) {
	in, nudge := scanInput()
	in.Messages[0].Text = "did the sample reports\nget held   up somewhere?"
	nudge.Text = in.Messages[0].Text

	kept, refused, err := parseIDs(reply(finding(nudge, "did the sample reports get held up somewhere?")), ids.CompanyID{}, in)
	if err != nil || len(refused) != 0 || len(kept) != 1 {
		t.Fatalf("kept %d, refused %v, err %v", len(kept), refused, err)
	}
}

func TestAFindingCitingAMessageTheModelWasNotGivenIsRefused(t *testing.T) {
	in, _ := scanInput()
	stranger := MessageIn{ID: ids.NewV7(), Text: "anything"}

	kept, refused, _ := parseIDs(reply(finding(stranger, "anything")), ids.CompanyID{}, in)
	if len(kept) != 0 || len(refused) != 1 {
		t.Errorf("kept %d, refused %v — a citation outside the input must not ground", len(kept), refused)
	}
}

func TestOnlyTheReadKindsMayBeRaised(t *testing.T) {
	in, nudge := scanInput()
	raw := finding(nudge, "did the sample reports get held up somewhere?")
	raw["kind"] = "no_reply"

	kept, refused, _ := parseIDs(reply(raw), ids.CompanyID{}, in)
	if len(kept) != 0 || len(refused) != 1 {
		t.Errorf("a rule kind raised by the model was kept: %v / %v", kept, refused)
	}
}

func TestAnIdInTheProseIsRefused(t *testing.T) {
	in, nudge := scanInput()
	raw := finding(nudge, "did the sample reports get held up somewhere?")
	raw["reason"] = "See " + nudge.ID.String() + " for the ask."

	kept, refused, _ := parseIDs(reply(raw), ids.CompanyID{}, in)
	if len(kept) != 0 || len(refused) != 1 {
		t.Errorf("an id in the reason was shown to a reader: %v / %v", kept, refused)
	}
}

func TestAReplyWithNoFindingsKeyDidNotAnswer(t *testing.T) {
	in, _ := scanInput()
	if _, _, err := parseIDs(`{"answer": []}`, ids.CompanyID{}, in); err == nil {
		t.Error("a reply without a findings key was read as an empty answer")
	}
	kept, refused, err := parseIDs(`{"findings": []}`, ids.CompanyID{}, in)
	if err != nil || len(kept) != 0 || len(refused) != 0 {
		t.Errorf("an empty answer is a good answer: kept %d, refused %v, err %v", len(kept), refused, err)
	}
}

// The same message raised twice under one kind is one finding: the
// fingerprint is over what it rests on, which is what the dismissal keys on.
func TestTheSameSituationRaisedTwiceIsOneFinding(t *testing.T) {
	in, nudge := scanInput()
	quote := "did the sample reports get held up somewhere?"

	kept, _, _ := parseIDs(reply(finding(nudge, quote), finding(nudge, quote)), ids.CompanyID{}, in)
	if len(kept) != 1 {
		t.Errorf("kept %d findings for one situation", len(kept))
	}
}

// The request's reply schema is built from THIS input: a fabricated id fails
// the provider's own validation before the parser sees it.
func TestTheReplySchemaOffersOnlyTheMessagesGiven(t *testing.T) {
	in, nudge := scanInput()
	req := ScanRequest(in, "en")
	schema := string(req.ResponseSchema)
	if ref, _ := refsOf(in).messages.RefOf(nudge.ID.String()); !strings.Contains(schema, `"`+ref+`"`) {
		t.Error("the message id is not in the citation enum")
	}
	if !strings.Contains(schema, "question_unanswered") || strings.Contains(schema, "no_reply") {
		t.Error("the kind enum is not the four read kinds")
	}
	if !strings.Contains(req.System, "account records") || len(req.Messages) != 1 {
		t.Error("the request is not the fenced one-shot the site sends")
	}
}

// The fingerprint moves with what the model was given and with nothing else:
// two readers with different grants get two, and one reader gets the same
// one until the account moves.
func TestTheFingerprintFollowsTheInput(t *testing.T) {
	in, _ := scanInput()
	a, err := Fingerprint(in, "routing-1", "en")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Fingerprint(in, "routing-1", "en")
	if a != b {
		t.Error("the fingerprint is not stable over identical inputs")
	}
	translated, err := Fingerprint(in, "routing-1", "de")
	if err != nil {
		t.Fatal(err)
	}
	if translated == a {
		t.Fatal("language did not change the fingerprint")
	}
	narrowed := in
	narrowed.Messages = nil
	c, _ := Fingerprint(narrowed, "routing-1", "en")
	if c == a {
		t.Error("a reader who may read fewer messages got the other reader's fingerprint")
	}
	d, _ := Fingerprint(in, "routing-2", "en")
	if d == a {
		t.Error("re-pointing the lane did not move the fingerprint")
	}
}

func TestTheScanCannotAssignAColleaguesPromiseToItsReader(t *testing.T) {
	for _, outcome := range []string{"", "promiser_not_assignable", "watched", "task_written", "proposed", "historical_without_current_deadline"} {
		t.Run(outcome, func(t *testing.T) {
			in, message := scanInput()
			message.Direction, message.Text = "outbound", "Robin will run the demo next Thursday for the customer."
			if outcome != "" {
				message.Commitments = []commonapi.CommitmentAdmission{{Outcome: outcome, Summary: "Robin will run the demo"}}
			}
			in.Messages = []MessageIn{message}
			raw := finding(message, message.Text)
			raw["kind"], raw["action"] = "commitment_unmet", "add_task"
			kept, refused, err := parseIDs(reply(raw), ids.New[ids.CompanyKind](), in)
			if err != nil || len(kept) != 0 || len(refused) != 1 {
				t.Fatalf("kept %+v, refused %v, err %v", kept, refused, err)
			}
		})
	}
}

func TestAChaseFindingCannotAssignThePromisersWork(t *testing.T) {
	in, message := scanInput()
	raw := finding(message, nudgeQuote)
	raw["action"] = "add_task"
	kept, refused, err := parseIDs(reply(raw), ids.New[ids.CompanyKind](), in)
	if err != nil || len(kept) != 1 || len(refused) != 0 {
		t.Fatalf("kept %v, refused %v, err %v", kept, refused, err)
	}
	if kept[0].Action != nil {
		t.Fatal("a chase about another colleague’s work creates a task for the reader")
	}
	by := commonapi.WrittenByModel
	stored := []companiesapi.Company360Suggestion{{WrittenBy: &by, Action: company360.NewSuggestionAction(companiesapi.Company360SuggestionActionKindAddTask)}, {Action: company360.NewSuggestionAction(companiesapi.Company360SuggestionActionKindAddTask)}}
	stripModelTaskActions(stored)
	if stored[0].Action != nil || stored[1].Action == nil {
		t.Fatal("stored model tasks survive or canonical advice lost its action")
	}
}
