// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// opusAdmittedRoom is what ai.ReviewOutputRoom admits for the claude-opus-5-5
// sheet rate ($4 in, $5 cache write, $20 out) on HomeBilledInput(2).
const opusAdmittedRoom = 25_424

// costlyBrain answers each request with the next scripted reply and keeps
// every request it was sent.
type costlyBrain struct {
	flooredWindow
	replies  []model.Response
	requests []model.Request
}

func (b *costlyBrain) Complete(_ context.Context, req model.Request) (model.Response, Meta, error) {
	b.requests = append(b.requests, req)
	reply := b.replies[0]
	if len(b.replies) > 1 {
		b.replies = b.replies[1:]
	}
	if reply.OutputTokens == 0 {
		reply.OutputTokens = req.MaxTokens
	}
	return reply, Meta{}, nil
}

func costlyReview(t *testing.T) *homereview.Review {
	t.Helper()
	now := time.Date(2026, 6, 17, 8, 0, 0, 0, time.UTC)
	review, err := homereview.Prepare(homereview.Input{
		Reader: "seller", Day: now.Format(time.DateOnly), Revision: "day", Check: func(context.Context) error { return nil },
		Facts: []homereview.Fact{{ID: "task", Kind: "task", Owner: "me", Obligation: true, Summary: "Send the quote", Record: "0198f3a1-7c42-7e0b-9d51-2a6f4b8c2d00"}},
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	return review
}

func runCostly(t *testing.T, b *costlyBrain) Result {
	t.Helper()
	spec := HomeReviewSpec()
	spec.Budget.MaxSteps, spec.Budget.MaxOutputTokens = 2, opusAdmittedRoom
	res, err := New(&fakeSurface{}, b).Run(t.Context(), Job{Goal: spec.Goal, Tools: []string{"read_record"}, Home: costlyReview(t), Budget: spec.Budget})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

const costlyFinal = `{"final":{"first":"f1","decisions":[{"id":"f1","action":"act","why":"Send the quote.","review":""}]}}`

func TestACostlyReviewerIsOfferedARecordReadOnItsFirstTurn(t *testing.T) {
	t.Parallel()
	b := &costlyBrain{replies: []model.Response{{Text: costlyFinal, OutputTokens: 500, FinishReason: "stop"}}}
	runCostly(t, b)
	first := b.requests[0]
	if !strings.Contains(string(first.ResponseSchema), "read_record") {
		t.Errorf("turn 1 schema offers no read_record; max tokens %d", first.MaxTokens)
	}
	if strings.Contains(lastMessage(first), "Return final now") {
		t.Errorf("turn 1 is final-only: %q", lastMessage(first))
	}
}

func TestACostlyReviewerCutOffOnItsFirstAnswerIsRetried(t *testing.T) {
	t.Parallel()
	b := &costlyBrain{replies: []model.Response{
		{Text: `{"final":{"first":"f1","decisions":[{"id":"f1","action":"act","why":"Send`, FinishReason: model.FinishReasonLength},
		{Text: costlyFinal, OutputTokens: 500, FinishReason: "stop"},
	}}
	res := runCostly(t, b)
	if res.Outcome != OutcomeCompleted || len(b.requests) != 2 {
		t.Errorf("a first answer cut at %d tokens ended the run: outcome %q (%s) after %d requests",
			b.requests[0].MaxTokens, res.Outcome, res.DegradeReason, len(b.requests))
	}
}

func TestACostlyReviewerRefusedOnValidationKeepsAFinalAnswersRoom(t *testing.T) {
	t.Parallel()
	b := &costlyBrain{replies: []model.Response{
		{Text: `{"final":{"first":"","decisions":[]}}`, OutputTokens: 12_000, FinishReason: "stop"},
		{Text: costlyFinal, OutputTokens: 500, FinishReason: "stop"},
	}}
	runCostly(t, b)
	if len(b.requests) < 2 {
		t.Fatalf("the refused answer was not retried: %d requests", len(b.requests))
	}
	if retry := b.requests[1].MaxTokens; retry < HomeOutputFloor {
		t.Errorf("the validation retry may write %d tokens, under the %d a final answer is reserved", retry, HomeOutputFloor)
	}
}

func TestHomeKeepsACorrectionAfterReadingARecord(t *testing.T) {
	t.Parallel()
	const read = `{"tool":"read_record","args":{"record_type":"activity","id":"r1"}}`
	const missed = `{"final":{"first":"","decisions":[]}}`
	for _, draft := range []model.Response{
		{Text: missed, OutputTokens: 200},
		{Text: read, OutputTokens: 50},
		{Text: `{"final":`, FinishReason: model.FinishReasonLength},
	} {
		b := &costlyBrain{replies: []model.Response{{Text: read, OutputTokens: 100}, draft, {Text: costlyFinal, OutputTokens: 200}}}
		spec := HomeReviewSpec()
		surface := &fakeSurface{results: map[string]json.RawMessage{"read_record": json.RawMessage(`{}`)}}
		res, err := New(surface, b).Run(t.Context(), Job{Goal: spec.Goal, Tools: []string{"read_record"}, Home: costlyReview(t), Budget: spec.Budget})
		if err != nil || res.Outcome != OutcomeCompleted || len(b.requests) != 3 || len(surface.calls) != 1 {
			t.Fatalf("after %q: %v, %v, %d requests, %d reads", draft.Text, res.Outcome, err, len(b.requests), len(surface.calls))
		}
		for _, req := range b.requests[1:] {
			if strings.Contains(string(req.ResponseSchema), "read_record") || req.MaxTokens < HomeOutputFloor {
				t.Fatalf("expected final only with room for the whole review, got %d tokens and %s", req.MaxTokens, req.ResponseSchema)
			}
		}
	}
}

func TestHomeReportsAnInvalidLastAnswerWithoutDisclosingIt(t *testing.T) {
	t.Parallel()
	for reply, cause := range map[string]string{
		`{"customer":"private"}`:                "JSON format",
		`{"final":{"first":"","decisions":[]}}`: "keep every personal obligation",
	} {
		b := &costlyBrain{replies: []model.Response{{Text: reply, OutputTokens: 30}}}
		res := runCostly(t, b)
		if res.Outcome != OutcomeDegraded || res.DegradeReason != reasonInvalidHomeReview || len(b.requests) != 2 {
			t.Fatalf("unexpected result: %s %q after %d requests", res.Outcome, res.DegradeReason, len(b.requests))
		}
		if !strings.Contains(res.DegradeCause, cause) || strings.Contains(res.DegradeCause, "customer") || strings.Contains(string(res.Final), cause) {
			t.Fatalf("operator cause %q, public answer %s", res.DegradeCause, res.Final)
		}
	}
}

func TestHomeDoesNotUseARefusedRecordAsEvidence(t *testing.T) {
	t.Parallel()
	const read = `{"tool":"read_record","args":{"record_type":"activity","id":"r1"}}`
	for _, surface := range []*fakeSurface{
		{errs: map[string]error{"read_record": errors.New("private detail")}},
		{results: map[string]json.RawMessage{"read_record": json.RawMessage(`{"body":"private detail` + strings.Repeat("a", 16000) + `"}`)}},
	} {
		review := costlyReview(t)
		b := &costlyBrain{replies: []model.Response{{Text: read, OutputTokens: 50}, {Text: costlyFinal, OutputTokens: 200}}}
		spec := HomeReviewSpec()
		res, err := New(surface, b).Run(t.Context(), Job{Goal: spec.Goal, Tools: []string{"read_record"}, Home: review, Budget: spec.Budget})
		if err != nil || res.Outcome != OutcomeCompleted || len(b.requests) != 2 || len(surface.calls) != 1 || len(res.Steps) != 1 || res.Steps[0].Admission != AdmissionRefused {
			t.Fatalf("refusal: %+v, %v", res, err)
		}
		messages, err := json.Marshal(b.requests[1].Messages)
		if err != nil || strings.Contains(string(messages), "private detail") || !strings.Contains(string(messages), "Record unavailable") {
			t.Fatalf("unexpected model input: %s %v", messages, err)
		}
		saved, err := review.Accept(res.Final)
		if err != nil || saved.UsedTools || len(saved.Reads) != 0 || saved.Partial != (surface.errs != nil) {
			t.Fatalf("refused read left a dependency: %+v %v", saved.Reads, err)
		}
	}
}

func TestOneBadDecisionCostsOnlyOneSmallCorrection(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 17, 8, 0, 0, 0, time.UTC)
	in := homereview.Input{Reader: "seller", Day: now.Format(time.DateOnly), Revision: "demo", Check: func(ctx context.Context) error { return ctx.Err() }}
	rows := make([]homereview.Decision, 57)
	for i := range rows {
		in.Facts = append(in.Facts, homereview.Fact{ID: fmt.Sprintf("task:%d", i+1), Kind: "task", Obligation: true, Summary: "Prepare the quote."})
		rows[i] = homereview.Decision{ID: fmt.Sprintf("f%d", i+1), Action: "routine", Why: "Check the delivery date before sending the order."}
	}
	rows[0].Action = "act"
	review, err := homereview.Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	reply := func(decisions []homereview.Decision) string {
		body, err := json.Marshal(decisions)
		if err != nil {
			t.Fatal(err)
		}
		return `{"final":{"first":"f1","decisions":` + string(body) + `}}`
	}
	full, patch := reply(rows), reply(rows[56:])
	rows[56].Why = ""
	b := &costlyBrain{replies: []model.Response{{Text: reply(rows), OutputTokens: 6000}, {Text: patch, OutputTokens: 130}}}
	spec := HomeReviewSpec()
	res, err := New(&fakeSurface{}, b).Run(t.Context(), Job{Goal: spec.Goal, Tools: []string{"read_record"}, Home: review, Budget: spec.Budget})
	if err != nil || res.Outcome != OutcomeCompleted || len(b.requests) != 2 {
		t.Fatalf("correction: %v %v, %d calls", err, res.Outcome, len(b.requests))
	}
	out, err := review.Accept(res.Final)
	if err != nil || len(out.Decisions) != len(rows) || out.First != "task:1" || out.Partial {
		t.Fatalf("incomplete correction: %v %+v", err, out)
	}
	retry := b.requests[1]
	if !json.Valid(retry.ResponseSchema) || !strings.Contains(string(retry.ResponseSchema), `"enum":["f57"]`) || !strings.Contains(lastMessage(retry), "f57:") || strings.Contains(lastMessage(retry), "f2:") || retry.MaxTokens >= HomeOutputFloor || len(patch)*20 >= len(full) {
		t.Fatalf("unbounded correction: %d %q", retry.MaxTokens, lastMessage(retry))
	}
	t.Logf("scripted full reply %d bytes, patch %d bytes, correction cap %d tokens", len(full), len(patch), retry.MaxTokens)
}
