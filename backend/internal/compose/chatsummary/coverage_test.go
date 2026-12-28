// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatsummary

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestBriefAndFullReadTheLongMessagesFinalConditionsAndEarlierCommitment(t *testing.T) {
	tail := "Berlin only. Security requests 12 June, but Jules has not accepted it. Backup deletion has no due date."
	earlier := "Jules accepted 14 June, conditional on the approved policy."
	for _, brief := range []bool{false, true} {
		in := Input{Brief: brief, Record: "company Pilot", Earlier: strings.Repeat("Earlier discussion. ", 100) + earlier, Messages: []Message{{Author: "Alex", Side: SideColleague, Text: strings.Repeat("Implementation background. ", 150) + tail}}}
		request, err := Request(in, nil)
		if err != nil {
			t.Fatal(err)
		}
		prompt := request.Messages[0].Content
		if !strings.Contains(prompt, tail) || !strings.Contains(prompt, earlier) {
			t.Fatal("a long source lost its tail or its earlier accepted commitment")
		}
		for _, rule := range []string{"Distinguish a requested date from an accepted commitment", "Record an unaccepted change in the summary as a request that is still open", "Never infer a deadline for an unanswered question"} {
			if !strings.Contains(request.System, rule) {
				t.Fatalf("missing summary rule: %s", rule)
			}
		}
	}
}

func TestAnOversizedSourceIsRefusedInsteadOfBeingSummarisedInPart(t *testing.T) {
	for _, in := range []Input{
		{Messages: make([]Message, maxMessages+1)},
		{Messages: []Message{{Text: strings.Repeat("x", maxInputRunes+1)}}},
		{Earlier: strings.Repeat("x", maxInputRunes+1), Messages: []Message{{Text: "A later request"}}},
		{Messages: []Message{{Text: "A source", Side: Side(-1)}}},
	} {
		request, err := Request(in, nil)
		if !errors.Is(err, ErrIncompleteInput) || len(request.Messages) != 0 {
			t.Fatalf("incomplete source produced a model request: %v", err)
		}
	}
}

func TestBriefDetailLimitsTheWordingWithoutShorteningTheModelInput(t *testing.T) {
	reply := Reply{Relevant: true, Title: "Policy review", Summary: strings.Repeat("x", BriefSummaryRunes+1)}
	if err := CheckForInput(reply, Input{FromCRM: true, Brief: true}); err == nil {
		t.Fatal("brief response ignored its display bound")
	}
	if err := CheckForInput(reply, Input{FromCRM: true}); err != nil {
		t.Fatalf("full response inherited the brief bound: %v", err)
	}
	if err := CheckForInput(reply, Input{}); err == nil {
		t.Fatal("automatic recap ignored its display bound")
	}
}

func TestAMaterialEmailOutcomeKeepsToItsOwnLimit(t *testing.T) {
	in := Input{FromCRM: true, Material: true, Brief: true}
	over := Reply{Relevant: true, Title: "Deadline moved", Summary: strings.Repeat("x", MaterialSummaryRunes+1)}
	if err := CheckForInput(over, in); err == nil {
		t.Error("a material outcome over its limit was accepted")
	}
	at := Reply{Relevant: true, Title: "Deadline moved", Summary: strings.Repeat("x", MaterialSummaryRunes)}
	if err := CheckForInput(at, in); err != nil {
		t.Errorf("a material outcome at its limit was refused: %v", err)
	}
	request, err := Request(Input{FromCRM: true, Material: true, Brief: true, Messages: []Message{{Text: "The deadline moves."}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(request.System, fmt.Sprintf("Summary: at most %d characters.", MaterialSummaryRunes)) || strings.Contains(request.System, fmt.Sprint(BriefSummaryRunes)) {
		t.Errorf("a material request must state its own limit alone: %q", request.System)
	}
}

func TestAnOverlongDecisionKeepsItsConditionAndIsRejectedRatherThanCut(t *testing.T) {
	decision := strings.Repeat("approved with conditions; ", 20) + "only after the customer signs"
	raw, err := json.Marshal(Reply{Relevant: true, Title: "Conditional approval", Summary: "The approval still requires a signature.", Decisions: []string{decision}})
	if err != nil {
		t.Fatal(err)
	}
	reply, err := Parse(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	if len(reply.Decisions) != 1 || reply.Decisions[0] != decision {
		t.Fatal("parsing removed the final condition")
	}
	if err := Check(reply); err == nil {
		t.Fatal("overlong decision was accepted without rewording")
	}
}

func TestTheSummaryNeverAsksTheRecordOwnerToReconfirm(t *testing.T) {
	request, err := Request(Input{Record: "deal Pilot", Messages: []Message{{Author: "Alex", Side: SideColleague, Text: "The day rate can be EUR 800/day."}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"system prompt": request.System, "output schema": string(Schema())} {
		if strings.Contains(strings.ToLower(text), "reconfirm") {
			t.Fatalf("the %s asks for a reconfirmation", name)
		}
	}
	if !strings.Contains(request.System, "Never write one that asks the record owner or the reader to confirm anything") {
		t.Fatal("the prompt allows an open question that asks someone to confirm")
	}
	if hasField(reflect.TypeFor[Reply](), "Reconfirmation") {
		t.Fatal("the reply type still carries a question for the record owner")
	}
}

func TestParseKeepsTheNoteWhenTheModelStillSendsAReconfirmation(t *testing.T) {
	reply, err := Parse(`{"relevant": true, "reason": "r", "title": "t", "summary": "s", "decisions": [], "open_questions": [], "reconfirmation": {"question": "Can you confirm?", "quote": "q"}}`)
	if err != nil || reply.Title != "t" || !reply.Relevant {
		t.Fatalf("a reply with the retired field was not read: %+v, %v", reply, err)
	}
}

func TestOpenQuestionsThatAskSomeoneToConfirmAreDropped(t *testing.T) {
	asks := []string{
		"Can you confirm the 12 June date?", "Could the record owner confirm the rate?", "Please reconfirm the day rate", "Deal owner to confirm EUR 800/day?",
		"Please confirm the 12 June date.", "Confirm whether the pilot starts in June", "Kindly confirm the rate", "The rate, please confirm.", "Have the record owner confirm the rate.",
	}
	kept := []string{
		"Has the customer confirmed the date?", "Is the 12 June date confirmed?", "Who will confirm the rate with the customer?",
		"Which security review applies to the pilot?",
		"Has the deal owner confirmed the date?", "Has the customer replied to Alex's 'Please confirm the date' message?",
	}
	raw, err := json.Marshal(map[string]any{"relevant": true, "title": "t", "summary": "s", "open_questions": append(append([]string{}, asks...), kept...)})
	if err != nil {
		t.Fatal(err)
	}
	reply, err := Parse(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(reply.OpenQuestions, kept) {
		t.Fatalf("open questions = %q, want only %q", reply.OpenQuestions, kept)
	}
}

func hasField(typ reflect.Type, name string) bool {
	_, ok := typ.FieldByName(name)
	return ok
}

func TestAutomaticRecapRequiresAnExactQuoteForEveryDecision(t *testing.T) {
	in := Input{Messages: []Message{{Text: "I approve the pilot, subject to Legal’s review."}}}
	reply := Reply{Relevant: true, Title: "Pilot approval", Summary: "The pilot was approved subject to Legal’s review.", Decisions: []string{"Conditional approval"}}
	if err := CheckForInput(reply, in); err == nil {
		t.Fatal("a decision without evidence was accepted")
	}
	reply.DecisionQuotes = []string{"The pilot was approved without conditions."}
	if err := CheckForInput(reply, in); err == nil {
		t.Fatal("an invented quote was accepted")
	}
	in.Messages = append(in.Messages, Message{Text: "Can you approve the pilot?"})
	reply.DecisionQuotes = []string{"Can you approve the pilot?"}
	if err := CheckForInput(reply, in); err == nil {
		t.Fatal("a request for approval was accepted as a decision")
	}
	reply.DecisionQuotes = []string{"I approve the pilot, subject to Legal’s review."}
	if err := CheckForInput(reply, in); err != nil {
		t.Fatalf("an exact source quote was refused: %v", err)
	}
}
