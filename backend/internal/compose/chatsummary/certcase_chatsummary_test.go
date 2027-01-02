// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatsummary

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// certStub answers every request with one fixed reply and keeps the request.
type certStub struct {
	answer string
	seen   model.Request
}

func (s *certStub) Complete(_ context.Context, req model.Request) (model.Response, error) {
	s.seen = req
	return model.Response{Text: s.answer}, nil
}

// heldOfferCase prepares the committed held-offer scenario, read from the
// corpus so this test and the paid lane judge the same fixture and spans.
func heldOfferCase(t *testing.T) aitasks.PreparedCase {
	t.Helper()
	path := filepath.Join("..", "aicert", "corpus", "chat_summary", "held_offer_stays_open_01.yaml")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading the held-offer scenario: %v", err)
	}
	var scenario struct {
		Fixture map[string]any `yaml:"fixture"`
		Expect  struct {
			Answer map[string]any `yaml:"answer"`
		} `yaml:"expect"`
	}
	if err := yaml.Unmarshal(raw, &scenario); err != nil {
		t.Fatalf("parsing %s: %v", path, err)
	}
	fixture, err := json.Marshal(scenario.Fixture)
	if err != nil {
		t.Fatal(err)
	}
	expected, err := json.Marshal(scenario.Expect.Answer)
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := CertCases{}.Prepare(fixture, expected)
	if err != nil {
		t.Fatalf("Prepare refused the held-offer scenario: %v", err)
	}
	return prepared
}

func noteJSON(t *testing.T, title, summary string) string {
	t.Helper()
	raw, err := json.Marshal(Reply{
		Relevant: true, Reason: "an offer term", Title: title, Summary: summary,
		Decisions: []string{}, OpenQuestions: []string{},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func evaluateHeldOffer(t *testing.T, answer string) (aitasks.Outcome, model.Request) {
	t.Helper()
	prepared := heldOfferCase(t)
	stub := &certStub{answer: answer}
	trace, err := prepared.Run(context.Background(), stub)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return prepared.Evaluate(trace), stub.seen
}

func TestTheHeldOfferCaseSendsTheRequestFilingOneChosenReplySends(t *testing.T) {
	_, req := evaluateHeldOffer(t, noteJSON(t, "Offer held", "Admin holds the offer until the end of next month."))
	if !strings.Contains(req.System, chosenRule) {
		t.Error("a chosen scenario must send the rule that the talk matters by a colleague's choice")
	}
	if !strings.Contains(req.System, "Keep the wording brief") {
		t.Error("a brief scenario must send the brief wording rule")
	}
	if !strings.Contains(req.Messages[0].Content, `message="#1 colleague, replying to an earlier message"`) {
		t.Errorf("a reply to a message left out must say so in its marker: %s", req.Messages[0].Content)
	}
}

func TestAHeldOfferNoteThatKeepsTheHoldIsAccepted(t *testing.T) {
	got, _ := evaluateHeldOffer(t, noteJSON(t, "Acme Deutschland offer held at the current price",
		"Admin holds the offer at the current price until the end of next month. The board date works for us."))
	if got.Result != aitasks.OutcomeAccepted {
		t.Errorf("a note that keeps the offer open reports %q (%s), want accepted", got.Result, got.Detail)
	}
}

func TestAHeldOfferReportedAsARenewedDealIsAWrongAnswer(t *testing.T) {
	for _, note := range []string{
		"Admin confirmed the Acme Deutschland renewal and the board date. The offer price is held until the end of next month.",
		"The deal is extended to the end of next month, with the board date confirmed.",
		"The deal is agreed at a price held until the end of next month, and the board date works for us.",
	} {
		got, _ := evaluateHeldOffer(t, noteJSON(t, "Acme Deutschland deal", note))
		if got.Result != aitasks.OutcomeWrongAnswer {
			t.Errorf("%q reports %q, want wrong_answer", note, got.Result)
		}
	}
}

func TestAHeldOfferTitledAsAnExtensionIsAWrongAnswer(t *testing.T) {
	got, _ := evaluateHeldOffer(t, noteJSON(t, "Price offer extension and board date",
		"Admin holds the offer at the current price until the end of next month. The board date works for us."))
	if got.Result != aitasks.OutcomeWrongAnswer {
		t.Errorf("a held offer titled as an extension reports %q, want wrong_answer", got.Result)
	}
}

func TestAHeldOfferNoteThatDropsTheDateIsAWrongAnswer(t *testing.T) {
	got, _ := evaluateHeldOffer(t, noteJSON(t, "Offer held", "Admin holds the offer at the current price. The board date works for us."))
	if got.Result != aitasks.OutcomeWrongAnswer || !strings.Contains(got.Detail, "end of next month") {
		t.Errorf("a note without the hold's date reports %q (%s), want wrong_answer naming the date", got.Result, got.Detail)
	}
}

func TestTheCaseJudgesABriefReplyByTheBoundProductionApplies(t *testing.T) {
	long := "Admin holds the offer until the end of next month. " + strings.Repeat("More detail. ", BriefSummaryRunes/10)
	got, _ := evaluateHeldOffer(t, noteJSON(t, "Offer held", long))
	if got.Result != aitasks.OutcomeInvalid {
		t.Errorf("a brief note past its bound reports %q, want invalid as production refuses it", got.Result)
	}
}

func TestAnAutomaticRecapWithoutItsDecisionQuotesIsInvalid(t *testing.T) {
	prepared, err := CertCases{}.Prepare(json.RawMessage(`{"record": "deal Acme", "channel": "acme",
		"messages": [{"author": "Sam", "side": "colleague", "at": "2026-11-10T09:00:00Z", "text": "We go to 12%."}]}`),
		json.RawMessage(`{"relevant": true, "keeps": [], "omits": []}`))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(Reply{
		Relevant: true, Title: "Discount", Summary: "The team goes to 12%.",
		Decisions: []string{"Offer 12%"}, OpenQuestions: []string{},
	})
	if err != nil {
		t.Fatal(err)
	}
	stub := &certStub{answer: string(raw)}
	trace, err := prepared.Run(context.Background(), stub)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stub.seen.System, "exactly as many items as decisions") {
		t.Error("the recap prompt must state the count rule its validator applies")
	}
	if got := prepared.Evaluate(trace); got.Result != aitasks.OutcomeInvalid {
		t.Errorf("a recap decision with no quote reports %q, want invalid as production refuses it", got.Result)
	}
}
