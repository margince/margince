// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
	"github.com/margince/margince/backend/internal/shared/schema"
)

// meetingLines is a short transcript with one plain commitment on line 3.
func meetingLines() []string {
	return []string{
		"Dana: Thanks for walking us through the rollout plan.",
		"Priya: Any concerns from the security side?",
		"Priya: I'll send the revised pricing over by Friday.",
		"Dana: Perfect, we'll review it then.",
	}
}

func payloadOf(t *testing.T, steps ...proposedStep) transcriptPayload {
	t.Helper()
	list := steps
	return transcriptPayload{Proposals: &list}
}

func TestAReadingIsRefusedWhenItCitesALineTheTranscriptDoesNotHave(t *testing.T) {
	lines := meetingLines()
	for _, cited := range []int{0, -1, len(lines) + 1} {
		payload := payloadOf(t, proposedStep{
			Summary: "Send the revised pricing", Owner: "Priya",
			SourceLines: []int{cited}, Confidence: 0.9,
		})
		msg := validateTranscriptPayload(payload, lines, nil)
		if msg == "" {
			t.Fatalf("citing line %d of a %d-line transcript must be refused; an uncheckable citation reads as corroboration",
				cited, len(lines))
		}
		if !strings.Contains(msg, "lines 1 to") {
			t.Errorf("the refusal must name the range that does exist, got %q", msg)
		}
	}
}

func TestAReadingIsRefusedWhenItProposesSomethingItCannotPointAt(t *testing.T) {
	for _, tc := range []struct {
		name    string
		step    proposedStep
		wantMsg string
	}{
		{
			name:    "no lines cited at all",
			step:    proposedStep{Summary: "Send pricing", Owner: "Priya", Confidence: 0.9},
			wantMsg: "cites no line",
		},
		{
			name: "more lines than a located claim needs",
			step: proposedStep{
				Summary: "Send pricing", Owner: "Priya", Confidence: 0.9,
				SourceLines: []int{1, 1, 1, 1, 1, 1, 1},
			},
			wantMsg: "at most",
		},
		{
			name:    "no summary",
			step:    proposedStep{Owner: "Priya", SourceLines: []int{3}, Confidence: 0.9},
			wantMsg: "no summary",
		},
		{
			name:    "no owner",
			step:    proposedStep{Summary: "Send pricing", SourceLines: []int{3}, Confidence: 0.9},
			wantMsg: "no owner",
		},
		{
			name: "confidence outside the unit interval",
			step: proposedStep{
				Summary: "Send pricing", Owner: "Priya", SourceLines: []int{3}, Confidence: 1.5,
			},
			wantMsg: "outside [0,1]",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			msg := validateTranscriptPayload(payloadOf(t, tc.step), meetingLines(), nil)
			if msg == "" {
				t.Fatal("want a refusal")
			}
			if !strings.Contains(msg, tc.wantMsg) {
				t.Errorf("want the refusal to contain %q, got %q", tc.wantMsg, msg)
			}
		})
	}
}

func TestATranscriptThatStatesNothingIsAnAnswerAndAMissingKeyIsNot(t *testing.T) {
	empty := payloadOf(t)
	if msg := validateTranscriptPayload(empty, make([]string, 4), nil); msg != "" {
		t.Errorf("an empty list is the CORRECT answer for a transcript with no commitments, got refusal %q", msg)
	}
	if msg := validateTranscriptPayload(transcriptPayload{}, make([]string, 4), nil); msg == "" {
		t.Error("a reply with no proposals key did not answer the question and must be refused, not read as empty")
	}
}

func TestAReadingIsRefusedWhenItProposesMoreThanAMeetingCanHold(t *testing.T) {
	steps := make([]proposedStep, 0, maxTranscriptProposals+1)
	for range maxTranscriptProposals + 1 {
		steps = append(steps, proposedStep{
			Summary: "Send pricing", Owner: "Priya", SourceLines: []int{3}, Confidence: 0.9,
		})
	}
	msg := validateTranscriptPayload(payloadOf(t, steps...), meetingLines(), nil)
	if !strings.Contains(msg, "at most") {
		t.Errorf("over the cap must be refused with the cap named, got %q", msg)
	}
}

// A firm reading is kept and a guess is dropped. A tentative one is kept for
// a member to accept, even when it is only optional willingness.
func TestTheFloorKeepsFirmAndTentativeReadingsAndDropsAGuess(t *testing.T) {
	var steps []proposedStep
	for i, confidence := range []schema.Confidence{0.9, 0.69, 0.3, 0.29} {
		steps = append(steps, proposedStep{
			Meaning: &commitmentMeaning{State: "optional", DeadlinePrecision: "none"},
			Summary: fmt.Sprint(confidence), Owner: "Priya", SourceLines: []int{i + 1}, Confidence: confidence,
		})
	}
	if msg := validateTranscriptPayload(payloadOf(t, steps...), meetingLines(), nil); msg != "" {
		t.Fatalf("an unsure but well-formed reading is valid, got refusal %q", msg)
	}
	var kept []string
	for _, step := range aboveFloor(steps) {
		kept = append(kept, fmt.Sprintf("%s tentative=%v withheld=%q", step.Summary, step.tentative(), step.withheldOutcome()))
	}
	want := []string{`0.9 tentative=false withheld="semantic_optional"`, `0.69 tentative=true withheld=""`, `0.3 tentative=true withheld=""`}
	if !slices.Equal(kept, want) {
		t.Errorf("the floor kept %q, want %q", kept, want)
	}
}

func TestEvidenceQuotesTheTranscriptRatherThanTheModelsParaphrase(t *testing.T) {
	lines := meetingLines()
	activityID := ids.New[ids.ActivityKind]()
	evidence := stepEvidence(proposedStep{
		Summary: "Priya will get pricing across", Owner: "Priya", SourceLines: []int{3}, Confidence: 0.9,
	}, lines, activityID)

	if evidence.Snippet != lines[2] {
		t.Errorf("the snippet must be the transcript's own line %q so the human checks the text, not the summary; got %q",
			lines[2], evidence.Snippet)
	}
	if evidence.SourceType != "activity" || evidence.SourceID != activityID.UUID {
		t.Errorf("evidence must point back at the transcript activity, got %s/%s", evidence.SourceType, evidence.SourceID)
	}
	if len(evidence.SourceLines) != 1 || evidence.SourceLines[0] != 3 {
		t.Errorf("the cited line numbers must survive onto the evidence, got %v", evidence.SourceLines)
	}
}

func TestEvidenceTrimsAQuotationLongerThanTheApprovalsCapAccepts(t *testing.T) {
	long := strings.Repeat("y", approvals.MaxEvidenceSnippet*2)
	evidence := stepEvidence(
		proposedStep{Summary: "s", Owner: "o", SourceLines: []int{1}, Confidence: 1},
		[]string{long}, ids.New[ids.ActivityKind]())
	if len(evidence.Snippet) > approvals.MaxEvidenceSnippet {
		t.Errorf("a long cited line must be trimmed here rather than refused at staging, got %d bytes", len(evidence.Snippet))
	}
}

func TestTheRequestNumbersEveryLineAndFencesTheTranscript(t *testing.T) {
	req := transcriptRequest(ids.UUID{}, meetingLines(), "2026-03-04", string(textlang.English), nil, meetingEvidence{})
	if len(req.Messages) != 1 {
		t.Fatalf("want one user message, got %d", len(req.Messages))
	}
	prompt := req.Messages[0].Content
	for i, line := range meetingLines() {
		if !strings.Contains(prompt, strconv.Itoa(i+1)) || !strings.Contains(prompt, line) {
			t.Errorf("line %d must appear in the prompt with its number, or a citation cannot mean anything", i+1)
		}
	}
	if !strings.Contains(prompt, "between 1 and 4") {
		t.Error("the prompt must state the range of lines that exist, so an out-of-range citation is a refusal and not a surprise")
	}
	if req.System == "" {
		t.Error("the system prompt carries the fence rule; without it the transcript is not marked untrusted")
	}
	if req.ResponseSchema == nil {
		t.Error("the request must carry the generation-time shape guardrail")
	}
}

func TestTheValidatorRefusesOutputThatIsNotTheRequiredShape(t *testing.T) {
	validate := transcriptShapeValid(meetingLines(), nil)
	if err := validate("not json at all"); err == nil {
		t.Error("unparseable output must be refused")
	}
	good, err := json.Marshal(map[string]any{"proposals": []map[string]any{{
		"summary": "Send the revised pricing", "owner": "Priya",
		"commitment":   &commitmentMeaning{State: "open", DeadlinePrecision: "none"},
		"source_lines": []int{3}, "confidence": 0.9,
	}}})
	if err != nil {
		t.Fatalf("building the fixture reply: %v", err)
	}
	if err := validate(string(good)); err != nil {
		t.Errorf("a grounded, well-formed reading must pass, got %v", err)
	}
}

func TestATaskBodySaysWhoPromisedItAndWhereToCheck(t *testing.T) {
	one := transcriptCommitmentBody("Priya", []int{3})
	if !strings.Contains(one, "Priya") || !strings.Contains(one, "line 3") {
		t.Errorf("a single-line citation reads as %q; want the owner and 'line 3'", one)
	}
	many := transcriptCommitmentBody("Dana", []int{3, 4})
	if !strings.Contains(many, "lines 3, 4") {
		t.Errorf("a multi-line citation must pluralize and list them, got %q", many)
	}
}

// A due date is a CALENDAR day or nothing at all.
//
// The check stands between the model's answer and acceptance, which parses the
// same string again hours later with a reviewer no longer in front of it. A
// value admitted here that acceptance cannot read would fail with nobody to
// correct it, so the two must admit exactly the same set.
func TestADueDateIsACalendarDayOrEmpty(t *testing.T) {
	for _, c := range []struct {
		day     string
		admit   bool
		because string
	}{
		{"", true, "no stated deadline is the ordinary answer, not a refusal"},
		{"2026-09-08", true, "a plain calendar day is the whole point"},
		{"2026-02-30", false, "February has no thirtieth — a regex would admit this"},
		{"2026-13-01", false, "there is no thirteenth month"},
		{"2026-9-8", false, "acceptance parses YYYY-MM-DD, so a short form fails later"},
		{"Friday", false, "the day a contact says out loud is the model's job to resolve"},
		{"2026-09-08T00:00:00Z", false, "an instant fixes a zone extraction has no business fixing"},
	} {
		if got := validProposedDueDate(c.day); got != c.admit {
			t.Errorf("validProposedDueDate(%q) = %v, want %v — %s",
				c.day, got, c.admit, c.because)
		}
	}
}

func TestTheRequestCarriesTheStoredNamesInTheirOwnFence(t *testing.T) {
	req := transcriptRequest(ids.UUID{}, meetingLines(), "2026-03-04", string(textlang.English), nil, meetingEvidence{Names: []string{"KORTRON", "Kortron service deal"}})
	prompt := req.Messages[0].Content
	for _, want := range []string{"- KORTRON\n", "- Kortron service deal\n", "exactly as listed"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the prompt lacks %q", want)
		}
	}
	without := transcriptRequest(ids.UUID{}, meetingLines(), "2026-03-04", string(textlang.English), nil, meetingEvidence{}).Messages[0].Content
	if strings.Contains(without, "exactly as listed") {
		t.Error("a meeting filed on no record still carries the stored-names block")
	}
}

func TestSpokenSpansKeepCapitalisedRunsAndDropSpeakerLabels(t *testing.T) {
	spans := spokenSpans("Priya Raman: Kautron Systems wants the draft, and Friday works.\nDana: Finalize it.")
	for _, want := range []string{"Kautron Systems", "Kautron", "Friday", "Finalize"} {
		if !slices.Contains(spans, want) {
			t.Errorf("spans = %q, want %q among them", spans, want)
		}
	}
	if slices.Contains(spans, "Priya Raman") || slices.Contains(spans, "Dana") {
		t.Errorf("spans = %q, a speaker label is never a company", spans)
	}
}

func TestUsableSpanRefusesShortCommonAndContactNames(t *testing.T) {
	known := []string{"Kora Lindqvist"}
	for span, want := range map[string]bool{"Kautron": true, "Kor": false, "Friday": false, "Systems": false, "Kora": false, "Lindqvist": false} {
		if got := usableSpan(span, known); got != want {
			t.Errorf("usableSpan(%q) = %v, want %v", span, got, want)
		}
	}
}
