// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package runner

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/homereview"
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
