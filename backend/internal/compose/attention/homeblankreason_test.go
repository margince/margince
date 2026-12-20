// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"encoding/json"
	"testing"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/homereview"
)

func TestADisputedTaskWithAnUnsafeTitlePublishesNoBlankPriority(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	for _, title := range []string{
		"Call f1 support about the order",
		"Follow up on order 0198f3a1-7c42-7e0b-9d51-2a6f4b8c2d00",
	} {
		for _, action := range []string{"act", "check"} {
			in := homereview.Input{
				Reader: "rep", Revision: "2", Day: now.Format(time.DateOnly), Members: []string{"Sara Lindqvist"},
				TaskTitles: map[string]string{"activity:task": title},
				Facts:      []homereview.Fact{{ID: "activity:task", Kind: "task", Owner: "me", Obligation: true, Summary: title}},
			}
			review, err := homereview.Prepare(in, now)
			if err != nil {
				t.Fatal(err)
			}
			answer := `{"first":"f1","decisions":[{"id":"f1","action":"` + action + `","why":"Ask Sara Lindqvist to place the order.","review":""}]}`
			result, err := review.Accept(json.RawMessage(answer))
			if err != nil || !in.CanPublish(result) {
				t.Fatalf("%q/%s: the review was not publishable: %v", title, action, err)
			}
			for _, d := range PersonalPriorities(result, true).Review.Decisions {
				priority := d.Action == crmcontracts.HomeDecisionActionAct || d.Action == crmcontracts.HomeDecisionActionCheck
				if priority && d.Why == "" {
					t.Errorf("%q: a %s card is published with an empty reason", title, d.Action)
				}
			}
		}
	}
}
