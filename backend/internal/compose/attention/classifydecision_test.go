// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"context"
	"testing"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestCommercialStageDecisionsAreNotRoutineCleanup(t *testing.T) {
	for _, kind := range []string{"advance_deal", "progress_deal"} {
		t.Run(kind, func(t *testing.T) {
			row := classifyDecision(item("proposal", "approval", withKind(kind)), rankInstant).item
			if row.Level != levelAgreed || row.Consequence != "none" || len(row.Because) != 0 {
				t.Fatalf("commercial decision acquired a hygiene claim: %+v", row)
			}
		})
	}
	send := classifyDecision(item("send", "approval", withKind("send_email")), rankInstant).item
	if send.Level != levelBlocking || send.Consequence != "work_blocked" || len(send.Because) != 1 || send.Because[0].Kind != "blocks_customer_work" {
		t.Fatalf("send lost its blocking classification: %+v", send)
	}
	cleanup := classifyDecision(item("merge", "approval", withKind("merge_contacts")), rankInstant).item
	if cleanup.Level != levelRoutine || cleanup.Consequence != "data_drifts" || len(cleanup.Because) != 1 || cleanup.Because[0].Kind != "routine" {
		t.Fatalf("contact cleanup lost its routine classification: %+v", cleanup)
	}
}

func TestADealSuggestionIsAPossibleOpportunityNotCleanup(t *testing.T) {
	ranked := classifyDecision(item("scout", sourceDealSuggestion, withKind("open_deal")), rankInstant)
	row := ranked.item
	if row.Level != levelBlocking || row.Consequence != "none" || len(row.Because) != 0 {
		t.Fatalf("a deal suggestion was classified as cleanup: %+v", row)
	}
	if key, folds := batchKeyOf(ranked); folds {
		t.Fatalf("a deal suggestion folds into the %q group", key)
	}
}

type stubAudience struct{ outside map[ids.UUID]bool }

func (a stubAudience) OutsideAddressees(_ context.Context, _ []ids.UUID) (map[ids.UUID]bool, error) {
	return a.outside, nil
}

func TestACommitmentBlocksCustomerWorkOnlyWhenItsSourceNamesSomeoneOutside(t *testing.T) {
	source := ids.NewV7()
	cases := map[string]struct {
		change  map[string]any
		outside map[ids.UUID]bool
		blocked bool
	}{
		"source names a customer":       {map[string]any{"source_activity_id": source.String()}, map[ids.UUID]bool{source: true}, true},
		"source names only colleagues":  {map[string]any{"source_activity_id": source.String()}, nil, false},
		"customer's own promise chased": {map[string]any{"source_activity_id": source.String(), "follow_up_of": ids.NewV7().String()}, map[ids.UUID]bool{source: true}, false},
		"proposal without a source":     {map[string]any{"summary": "send the slides"}, map[ids.UUID]bool{source: true}, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			change := tc.change
			proposals := []commonapi.Approval{{Kind: "commitment_task", ProposedChange: &change}}
			feed := &Service{audience: stubAudience{outside: tc.outside}}
			items, err := feed.approvalItems(context.Background(), proposals)
			if err != nil {
				t.Fatal(err)
			}
			row := classifyDecision(items[0], rankInstant).item
			blocked := len(row.Because) == 1 && row.Because[0].Kind == "blocks_customer_work"
			if blocked != tc.blocked || (blocked && row.Level != levelBlocking) || (!blocked && row.Level != levelRoutine) {
				t.Fatalf("blocked=%v want %v: %+v", blocked, tc.blocked, row)
			}
		})
	}
}
