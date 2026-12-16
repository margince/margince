// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package runner

import (
	"context"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/homereview"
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

func TestHomeCanFinishThePortfolioOnItsFirstTurn(t *testing.T) {
	now := time.Date(2026, 3, 10, 9, 0, 0, 0, time.UTC)
	review, err := homereview.Prepare(homereview.Input{Reader: "seller", Day: now.Format(time.DateOnly), Revision: "now", Check: func(context.Context) error { return nil }, Facts: []homereview.Fact{{ID: "sent", Kind: "sent"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	b := &portfolioBrain{}
	spec := HomeReviewSpec()
	res, err := New(&fakeSurface{}, b).Run(t.Context(), Job{Goal: spec.Goal, Tools: []string{"read_record"}, Home: review, Budget: spec.Budget})
	if err != nil || res.Outcome != OutcomeCompleted || res.StepsUsed != 1 || b.limit != spec.Budget.MaxOutputTokens {
		t.Fatalf("first answer: %v steps=%d budget=%d error=%v", res.Outcome, res.StepsUsed, b.limit, err)
	}
}

type portfolioBrain struct {
	flooredWindow
	limit int
}

func (b *portfolioBrain) Complete(_ context.Context, req model.Request) (model.Response, Meta, error) {
	b.limit = req.MaxTokens
	return model.Response{Text: `{"final":{"first":"","decisions":[{"id":"f1","action":"skip","why":"","review":""}]}}`, OutputTokens: perCallOutputCeiling + 1, FinishReason: "stop"}, Meta{}, nil
}
