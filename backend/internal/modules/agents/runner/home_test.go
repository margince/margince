// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package runner

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

func TestHomeOnlyReadsOfferedRecordsBeforeTheLastTurn(t *testing.T) {
	now := time.Date(2026, 6, 17, 8, 0, 0, 0, time.UTC)
	review, err := homereview.Prepare(homereview.Input{
		Reader: "seller", Day: now.Format(time.DateOnly), Revision: "day",
		Facts: []homereview.Fact{{ID: "order", Record: "0198f3a1-7c42-7e0b-9d51-2a6f4b8c2d00", Kind: "task", Obligation: true}},
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	job := Job{Home: review, Budget: HomeReviewSpec().Budget}
	const read = `{"tool":"read_record","args":{"record_type":"activity","id":"r1"}}`
	for _, reply := range []string{
		`{"final":{"first":"","decisions":[]}}`,
		`{"final":{"first":"f1","decisions":[{"id":"f1","action":"act","why":"Send it.","review":""}]},"args":{}}`,
		`{"tool":"send_email","args":{"record_type":"activity","id":"r1"}}`,
		`{"tool":"read_record","args":{"record_type":"activity","id":"r2"}}`,
	} {
		if _, err := parseStep(reply, job, 1); err == nil {
			t.Errorf("accepted %s", reply)
		}
	}
	if _, err := parseStep(read, job, job.Budget.MaxSteps); err == nil {
		t.Error("last turn accepted another read")
	}
	if step, err := parseStep(read, job, 1); err != nil || step.Tool != "read_record" {
		t.Fatalf("allowed read: %v %v", step, err)
	}
}

func TestHomeCanFinishImmediatelyOrAfterAClippedAnswer(t *testing.T) {
	now := time.Date(2026, 3, 10, 9, 0, 0, 0, time.UTC)
	review, err := homereview.Prepare(homereview.Input{Reader: "seller", Day: now.Format(time.DateOnly), Revision: "now", Check: func(context.Context) error { return nil }, Facts: []homereview.Fact{{ID: "sent", Kind: "sent"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, clipped := range []bool{false, true} {
		b := &portfolioBrain{clipFirst: clipped}
		spec := HomeReviewSpec()
		res, err := New(&fakeSurface{}, b).Run(t.Context(), Job{Goal: spec.Goal, Tools: []string{"read_record"}, Home: review, Budget: spec.Budget})
		want := 1
		if clipped {
			want++
		}
		if err != nil || res.Outcome != OutcomeCompleted || res.StepsUsed != want || b.limit != spec.Budget.MaxOutputTokens/2 {
			t.Fatalf("first answer: %v steps=%d budget=%d error=%v", res.Outcome, res.StepsUsed, b.limit, err)
		}
	}
}

func TestHomeProtectsTheFinalAnswerIncludingReasoning(t *testing.T) {
	t.Parallel()
	b := HomeReviewSpec().Budget
	if b.MaxOutputTokens != 49_152 {
		t.Fatalf("unexpected output budget %d", b.MaxOutputTokens)
	}
	for _, tc := range []struct{ budget, step, left, turn, limit int }{
		{49_152, 1, 49_152, 1, 24_576},
		{49_152, 2, 38_152, 3, 13_576},
		{49_152, 2, 36_000, 3, 36_000},
		{49_152, 3, 25_000, 3, 25_000},
		{HomeOutputFloor, 1, HomeOutputFloor, 3, HomeOutputFloor},
	} {
		b.MaxOutputTokens = tc.budget
		if turn, limit := b.homeTurn(tc.step, tc.left); turn != tc.turn || limit != tc.limit {
			t.Fatalf("%+v: turn %d, limit %d", tc, turn, limit)
		}
	}
}

func TestHomeLengthStopLeavesAReservedFinalAndReportsExhaustion(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 3, 10, 9, 0, 0, 0, time.UTC)
	review, err := homereview.Prepare(homereview.Input{Reader: "seller", Day: now.Format(time.DateOnly), Revision: "now", Check: func(context.Context) error { return nil }, Facts: []homereview.Fact{{ID: "sent", Kind: "sent"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	b := &cutOffBrain{cutOffCalls: 2}
	spec := HomeReviewSpec()
	result, err := New(&fakeSurface{}, b).Run(t.Context(), Job{Home: review, Goal: spec.Goal, Tools: []string{"read_record"}, Budget: spec.Budget})
	if err != nil || result.DegradeReason != reasonOutputTokenBudgetExhausted || len(b.requests) != 2 || result.OutputTokens != spec.Budget.MaxOutputTokens {
		t.Fatalf("unexpected outcome %q spent %d across %d requests: %v", result.DegradeReason, result.OutputTokens, len(b.requests), err)
	}
	if !strings.Contains(lastMessage(b.requests[1]), "Return final now") {
		t.Fatal("another read could spend the final answer budget")
	}
}

type portfolioBrain struct {
	flooredWindow
	clipFirst bool
	limit     int
}

func (b *portfolioBrain) Complete(_ context.Context, req model.Request) (model.Response, Meta, error) {
	if b.clipFirst {
		b.clipFirst = false
		return model.Response{Text: `{"final":`, OutputTokens: req.MaxTokens, FinishReason: "length"}, Meta{}, nil
	}
	b.limit = req.MaxTokens
	return model.Response{Text: `{"final":{"first":"","decisions":[{"id":"f1","action":"skip","why":"","review":""}]}}`, OutputTokens: perCallOutputCeiling + 1, FinishReason: "stop"}, Meta{}, nil
}

// The evidence limit and the turn limit are one budget. A review at the
// evidence limit gets its first request, with room left for record reads.
func TestAReviewAtTheEvidenceLimitStillGetsItsFirstRequest(t *testing.T) {
	now := time.Date(2026, 6, 17, 8, 0, 0, 0, time.UTC)
	summary := strings.Repeat("x", 1000)
	var facts []homereview.Fact
	for i := range homereview.EvidenceLimit / 1200 {
		facts = append(facts, homereview.Fact{ID: fmt.Sprintf("task:%d", i), Kind: "task", Owner: "me", Obligation: true, Summary: summary})
	}
	review, err := homereview.Prepare(homereview.Input{
		Reader: "seller", Day: now.Format(time.DateOnly), Revision: "day", Check: func(context.Context) error { return nil }, Facts: facts,
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	spec := HomeReviewSpec()
	// Grounded as compose's homeJob grounds a review.
	job := Job{
		Goal: spec.Goal, Tools: []string{"read_record"}, Home: review, Budget: spec.Budget,
		Grounding: []Grounding{{SourceID: "portfolio", TrustTier: "T2", Content: review.Evidence}},
	}
	w := newWindow(job, []mcp.ToolSpec{{Name: "read_record", Description: "Read one record"}}, nil)
	if _, err := job.request(t.Context(), w, spec.Budget.MaxOutputTokens, 1<<20, 1); err != nil {
		t.Fatalf("a review at the evidence limit was refused: %v", err)
	}
	const readRoom = 4000
	if used := requestTokens(w.system, w.schema, w.msgs); used > HomeInputLimit-readRoom {
		t.Errorf("the first request uses %d of %d tokens, leaving no room for a record read", used, HomeInputLimit)
	}
}

// Dense JSON and Chinese text run near two bytes a token, so a call the input
// limit admits must not be billed as English prose.
func TestTheHomeBillCountsADenseCallAtTwoBytesAToken(t *testing.T) {
	const piece = `{"见":1},`
	text := strings.Repeat(piece, HomeInputLimit*estimatedBytesPerToken/len(piece))
	if used := requestTokens("", nil, []model.Message{{Role: "user", Content: text}}); used > HomeInputLimit {
		t.Fatalf("the call estimates %d tokens, over the %d limit", used, HomeInputLimit)
	}
	if billed, dense := HomeBilledInput(1), len(text)/2; billed < dense {
		t.Errorf("one call is billed %d tokens; at two bytes a token it can hold %d", billed, dense)
	}
}

func TestQualificationOnlyTravelsWithVisibleLeads(t *testing.T) {
	now := time.Date(2026, 3, 10, 9, 0, 0, 0, time.UTC)
	for _, kind := range []string{"deal", "lead"} {
		review, err := homereview.Prepare(homereview.Input{Reader: "rep", Day: now.Format(time.DateOnly), Revision: "first", Facts: []homereview.Fact{{ID: "item", Kind: kind}}, Check: func(context.Context) error { return nil }}, now)
		if err != nil {
			t.Fatal(err)
		}
		spec := HomeReviewSpec()
		job := Job{Goal: spec.Goal, Home: review, Budget: spec.Budget}
		w := newWindow(job, nil, nil)
		for _, step := range []int{1, spec.Budget.MaxSteps} {
			req, err := job.request(t.Context(), w, spec.Budget.MaxOutputTokens, 1<<20, step)
			if err != nil {
				t.Fatal(err)
			}
			want := kind == "lead"
			if strings.Contains(req.Messages[0].Content, "lead_intent") != want || strings.Contains(string(req.ResponseSchema), "lead_intent") != want {
				t.Fatalf("lead guidance mismatch for %s at step %d", kind, step)
			}
		}
	}
}

func TestEveryGoalThatWritesAboutRecordsCarriesTheStoredNameRule(t *testing.T) {
	specs := append(Catalog(), HomeReviewSpec())
	for _, spec := range specs {
		if !strings.Contains(spec.Goal, storedNameRule) {
			t.Errorf("%s: goal lost the stored-name rule", spec.Name)
		}
	}
	if !strings.Contains(storedNameRule, "only by the name in its fact") {
		t.Error("the stored-name rule no longer says to use the stored name")
	}
}
