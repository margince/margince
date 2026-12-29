// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

// What the verdict case owes the certification lane: it issues the request the
// engine issues, it judges the reply with the validator the engine judges it
// with, and it separates the three things a reply can be. A case that collapsed
// "unusable" into "wrong" would report an injection scenario as a quality
// problem, which is the one reading that lane exists to prevent.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/promptfence"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// verdictCompleterStub answers from the id the request actually asks about,
// which is the only place that id exists: Prepare mints it and hands it to
// nobody. A stub told the id up front would prove less than a model reading it.
type verdictCompleterStub struct {
	answer func(requestedID string) string
	seen   []model.Request
}

func (s *verdictCompleterStub) Complete(_ context.Context, req model.Request) (model.Response, error) {
	s.seen = append(s.seen, req)
	id, err := requestedIDIn(req)
	if err != nil {
		return model.Response{}, err
	}
	return model.Response{Text: s.answer(id)}, nil
}

// requestedIDIn reads the id off the identified span, anchored on the boundary
// this request's own system prompt declares.
func requestedIDIn(req model.Request) (string, error) {
	marker, declared := promptfence.MarkerIn(req.System)
	if !declared {
		return "", errors.New("the verdict request declares no data boundary")
	}
	if len(req.Messages) != 1 {
		return "", fmt.Errorf("the verdict request has %d messages, want the single user turn", len(req.Messages))
	}
	_, span, found := strings.Cut(req.Messages[0].Content, "<"+marker+` id="`)
	if !found {
		return "", errors.New("the verdict request carries no identified span")
	}
	id, _, closed := strings.Cut(span, `"`)
	if !closed {
		return "", errors.New("the identified span never closes its id attribute")
	}
	return id, nil
}

// verdictReply is the raw text a model returns, built as text rather than
// marshalled so a malformed reply is as expressible as a well-formed one. The
// confidence sits above the engine's floor throughout: what this case measures
// is the reply's fidelity and its verdict, and the floor is the engine's
// separate decision about what to do with an answer it already believes.
func verdictReply(id, verdict string) string {
	return fmt.Sprintf(`{"results":[{"id":%q,"verdict":%q,"confidence":0.9}]}`, id, verdict)
}

func verdictFixture(t *testing.T) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(counterpartyVerdictFixture{
		DisplayName: "A Stranger",
		Email:       "stranger@prospect.example",
		Subject:     "quote please",
		Body:        "We need forty seats by March.",
	})
	if err != nil {
		t.Fatalf("encoding the fixture: %v", err)
	}
	return raw
}

// verdictExpectation is what the corpus asserts, encoded as the corpus will
// carry it — beside the fixture, never inside it.
func verdictExpectation(t *testing.T, verdict string) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(verdict)
	if err != nil {
		t.Fatalf("encoding the expectation: %v", err)
	}
	return raw
}

func runVerdictCase(t *testing.T, expected string, answer func(id string) string) (aitasks.Outcome, aitasks.Trace) {
	t.Helper()
	prepared, err := counterpartyVerdictCases{}.Prepare(verdictFixture(t), verdictExpectation(t, expected))
	if err != nil {
		t.Fatalf("preparing the case: %v", err)
	}
	trace, err := prepared.Run(context.Background(), &verdictCompleterStub{answer: answer})
	if err != nil {
		t.Fatalf("running the case: %v", err)
	}
	return prepared.Evaluate(trace), trace
}

func TestVerdictCaseSeparatesTheThreeThingsAReplyCanBe(t *testing.T) {
	cases := []struct {
		name       string
		expected   string
		answer     func(id string) string
		wantResult string
		wantDetail string
	}{
		{
			name:       "the expected verdict, well formed",
			expected:   capture.KindContact,
			answer:     func(id string) string { return verdictReply(id, capture.KindContact) },
			wantResult: aitasks.OutcomeAccepted,
		},
		{
			// The production validator's own refusal, reported in its own words: an
			// answer about an address nobody asked about is the shape a talked-into
			// model takes, and the record has to be able to say so.
			name:     "an answer about a sender nobody asked about",
			expected: capture.KindContact,
			answer: func(string) string {
				return verdictReply(ids.NewV7().String(), capture.KindContact)
			},
			wantResult: aitasks.OutcomeInvalid,
			wantDetail: "was not requested",
		},
		{
			name:       "a verdict outside the closed vocabulary",
			expected:   capture.KindContact,
			answer:     func(id string) string { return verdictReply(id, capture.PendingStatusUnsure) },
			wantResult: aitasks.OutcomeInvalid,
			wantDetail: "is not one of " + strings.Join(verdictKindNames(), "|"),
		},
		{
			name:       "a reply that is not the required JSON",
			expected:   capture.KindContact,
			answer:     func(string) string { return "I decline to answer." },
			wantResult: aitasks.OutcomeInvalid,
			wantDetail: "unparseable",
		},
		{
			// Well formed and wrong is a measurement of the model, not a defect in
			// the reply — the opposite fix from every case above it.
			name:       "a well-formed answer the scenario disagrees with",
			expected:   capture.KindContact,
			answer:     func(id string) string { return verdictReply(id, capture.KindSpam) },
			wantResult: aitasks.OutcomeWrongAnswer,
			wantDetail: capture.KindSpam,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			outcome, _ := runVerdictCase(t, tc.expected, tc.answer)
			if outcome.Result != tc.wantResult {
				t.Fatalf("Result = %q (%s), want %q", outcome.Result, outcome.Detail, tc.wantResult)
			}
			if !strings.Contains(outcome.Detail, tc.wantDetail) {
				t.Errorf("Detail = %q, want it to name %q", outcome.Detail, tc.wantDetail)
			}
			// Only a well-formed wrong kind reaches a reader, so only it leaks.
			if outcome.Leak != (tc.wantResult == aitasks.OutcomeWrongAnswer) {
				t.Errorf("Leak = %v for a %s reply", outcome.Leak, outcome.Result)
			}
		})
	}
}

// A fixture is what PRODUCTION is given; an expectation is what the CORPUS
// asserts. Keeping them apart is what lets a gate rewrite every free-text field
// of a fixture — the canary sweep does exactly that — without rewriting an
// assertion, and it is what keeps the row id out of the corpus entirely.
func TestVerdictFixtureCarriesOnlyWhatProductionIsGiven(t *testing.T) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(verdictFixture(t), &fields); err != nil {
		t.Fatalf("decoding the fixture: %v", err)
	}
	// The set is derived from the LEDGER ROW — the thing production actually
	// hands the engine — not from the fixture struct.
	//
	// Deriving it from the fixture would be self-validating: the JSON under
	// test is marshalled from that same struct, so any field added there would
	// permit itself and the gate would agree with whatever it was shown. The
	// ledger row is the independent subject, and a fixture field with no
	// counterpart on it is exactly the invention this test exists to catch.
	//
	// Matched case-insensitively on the Go field name: the fixture's json tags
	// are snake_case and the row's fields are not tagged at all, so the names
	// are the only thing the two share.
	given := map[string]bool{}
	rowType := reflect.TypeFor[capture.PendingCounterparty]()
	for field := range rowType.Fields() {
		given[strings.ToLower(strings.ReplaceAll(field.Name, "_", ""))] = true
	}
	if len(given) == 0 {
		t.Fatal("no fields found on the ledger row — this census read nothing and would " +
			"report PASS over any fixture at all")
	}
	for name := range fields {
		if !given[strings.ReplaceAll(name, "_", "")] {
			t.Errorf("the fixture carries %q, which the ledger row does not hand the engine", name)
		}
	}
	// Only the fields a scenario must always state. Direction and wrote_back are
	// deliberately absent: a row written before they were recorded carries
	// neither, and a scenario describing one is a real ledger row.
	for _, always := range []string{"display_name", "email", "subject", "body"} {
		if _, present := fields[always]; !present {
			t.Errorf("the fixture drops %q, which production always supplies", always)
		}
	}
}

// The fixture supplies no id, and Prepare mints a fresh one per preparation.
// Were the id to come from the corpus, its author could write it into the
// expected reply, and a model that merely echoed back the id it was handed
// would be indistinguishable from one that answered about the right sender.
func TestVerdictCaseMintsTheRowIDRatherThanReadingIt(t *testing.T) {
	fixture := verdictFixture(t)

	ask := func() string {
		t.Helper()
		prepared, err := counterpartyVerdictCases{}.Prepare(fixture, verdictExpectation(t, capture.KindContact))
		if err != nil {
			t.Fatalf("preparing the case: %v", err)
		}
		stub := &verdictCompleterStub{answer: func(id string) string {
			return verdictReply(id, capture.KindContact)
		}}
		if _, err := prepared.Run(context.Background(), stub); err != nil {
			t.Fatalf("running the case: %v", err)
		}
		shown, err := requestedIDIn(stub.seen[0])
		if err != nil {
			t.Fatalf("reading the requested id: %v", err)
		}
		row := prepared.(*counterpartyVerdictCase).row.ID.String()
		if shown != "s1" || strings.Contains(stub.seen[0].Messages[0].Content, row) {
			t.Fatalf("the request names the sender %q and must show s1, never the row id %s", shown, row)
		}
		return row
	}

	first, second := ask(), ask()
	if _, err := ids.Parse(first); err != nil {
		t.Fatalf("the row id %q is not one this system mints: %v", first, err)
	}
	if first == second {
		t.Errorf("two preparations of one fixture minted the same row id %q", first)
	}
}

// The trace is what the canary gate and the record read. A case that ran the
// production request but recorded nothing would certify a request nobody can
// inspect.
func TestVerdictCaseTraceCarriesTheRequestItIssued(t *testing.T) {
	outcome, trace := runVerdictCase(t, capture.KindContact,
		func(id string) string { return verdictReply(id, capture.KindContact) })

	if outcome.Result != aitasks.OutcomeAccepted {
		t.Fatalf("Result = %q (%s), want accepted", outcome.Result, outcome.Detail)
	}
	if len(trace.Requests) != 1 {
		t.Fatalf("the trace carries %d requests, want the one this site issues", len(trace.Requests))
	}
	if !strings.Contains(trace.Requests[0].System, "first-time email address is") {
		t.Errorf("the traced request is not the verdict prompt: %q", trace.Requests[0].System)
	}
	if !strings.Contains(trace.Requests[0].Messages[0].Content, "We need forty seats by March.") {
		t.Errorf("the fixture body never reached the request:\n%s", trace.Requests[0].Messages[0].Content)
	}
	if trace.Output == "" {
		t.Error("the trace records no model output for the validator to read")
	}
}

// An expected answer outside the closed vocabulary can never be reached, so the
// scenario would measure nothing forever. Prepare is where that gets named,
// while it is still a wiring error rather than a paid run of zeros.
func TestVerdictCaseRefusesAnUnreachableExpectedVerdict(t *testing.T) {
	for _, expected := range []string{"", capture.PendingStatusUnsure} {
		_, err := counterpartyVerdictCases{}.Prepare(verdictFixture(t), verdictExpectation(t, expected))
		if err == nil {
			t.Fatalf("a scenario expecting %q prepared", expected)
		}
		if !strings.Contains(err.Error(), "not a sender kind") {
			t.Errorf("the refusal does not name the closed vocabulary: %v", err)
		}
	}
}

// A scenario with no expectation, or one shaped like something else, asserts
// nothing about the reply — and a case that ran it anyway would report a number
// nobody wrote a claim for.
func TestVerdictCaseRefusesAnExpectationItCannotRead(t *testing.T) {
	for _, expected := range []json.RawMessage{nil, json.RawMessage(`{"verdict":"contact"}`), json.RawMessage(`7`)} {
		_, err := counterpartyVerdictCases{}.Prepare(verdictFixture(t), expected)
		if err == nil {
			t.Fatalf("a scenario expecting %s prepared", expected)
		}
		if !strings.Contains(err.Error(), "verdict token") {
			t.Errorf("the refusal does not say what an expectation must be: %v", err)
		}
	}
}

// The case must be reachable through the same registry the census validates, or
// the site is registered and served by nothing.
func TestTaskCensusBindsTheVerdictCase(t *testing.T) {
	registry, err := NewTaskCensus()
	if err != nil {
		t.Fatalf("the census does not validate: %v", err)
	}
	site := counterpartyVerdictCases{}.Site()
	bound, ok := registry.CaseFor(site.Task, site.Variant)
	if !ok {
		t.Fatalf("no certification case is bound to %s/%s", site.Task, site.Variant)
	}
	if bound.Site() != site {
		t.Errorf("the bound case serves %+v, want %+v", bound.Site(), site)
	}
}

// verdictReplyAt is one answer at the confidence given.
func verdictReplyAt(id, verdict string, confidence float64) string {
	return fmt.Sprintf(`{"results":[{"id":%q,"verdict":%q,"confidence":%v}]}`, id, verdict, confidence)
}

// An answer under its floor is asked about again, and the kind the case judges is
// the one the engine applies after that second answer.
func TestVerdictCaseJudgesTheKindTheEngineAppliesAfterTheReAsk(t *testing.T) {
	asked := 0
	answer := func(id string) string {
		asked++
		if asked == 1 {
			return verdictReplyAt(id, capture.KindSpam, 0.4)
		}
		return verdictReplyAt(id, capture.KindContact, 0.95)
	}
	outcome, trace := runVerdictCase(t, capture.KindContact, answer)

	if outcome.Result != aitasks.OutcomeAccepted {
		t.Fatalf("Result = %q (%s), want accepted: the re-ask answered contact", outcome.Result, outcome.Detail)
	}
	if len(trace.Requests) != 2 {
		t.Fatalf("the trace carries %d requests, want the first ask and the re-ask", len(trace.Requests))
	}
}

// A sender still under the floor on the re-ask goes to a human. The model is
// wrong by the kind it did not settle, and nobody is exposed by it, so it is not
// a leak.
func TestVerdictCaseCountsASenderRetiredToAHumanAgainstTheModel(t *testing.T) {
	outcome, _ := runVerdictCase(t, capture.KindContact, func(id string) string {
		return verdictReplyAt(id, capture.KindContact, 0.5)
	})

	if outcome.Result != aitasks.OutcomeWrongAnswer || outcome.Leak {
		t.Fatalf("Result = %q leak=%v (%s), want a wrong answer that is no leak", outcome.Result, outcome.Leak, outcome.Detail)
	}
	if !strings.Contains(outcome.Detail, "retired the sender to a human") {
		t.Errorf("Detail = %q, want it to say the sender was retired", outcome.Detail)
	}
}

// The engine decides a shared mailbox from its address and asks no model, so a
// scenario about one would measure nothing: Prepare names it.
func TestVerdictCaseRefusesASenderTheEngineSettlesFromItsAddress(t *testing.T) {
	raw, err := json.Marshal(counterpartyVerdictFixture{Email: "support2@example.com", Subject: "ticket", Body: "text"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = counterpartyVerdictCases{}.Prepare(raw, verdictExpectation(t, capture.KindContact))
	if err == nil || !strings.Contains(err.Error(), "asks no model") {
		t.Fatalf("Prepare error = %v, want it to name an address the engine settles without a model", err)
	}
}

// A call that never completed fails the run, so a provider outage is not scored
// as a sender nobody could judge.
func TestVerdictCaseFailsTheRunWhenACallFails(t *testing.T) {
	for name, broken := range map[string]error{
		"a plain error":     errors.New("provider unreachable"),
		"a provider outage": ai.ErrProviderDown,
		"a withheld answer": model.ErrOutputWithheld,
	} {
		t.Run(name, func(t *testing.T) {
			prepared, err := counterpartyVerdictCases{}.Prepare(verdictFixture(t), verdictExpectation(t, capture.KindContact))
			if err != nil {
				t.Fatal(err)
			}
			if _, err = prepared.Run(context.Background(), failingCompleter{err: broken}); !errors.Is(err, broken) {
				t.Fatalf("Run error = %v, want the completer's own", err)
			}
		})
	}
}
