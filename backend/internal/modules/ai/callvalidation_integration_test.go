// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package ai

import (
	"testing"

	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestHomeValidationFollowsOnlyTheServingAttempt(t *testing.T) {
	t.Parallel()
	l := newSpendLedger(t, setupRateStore(t))
	logical := ids.NewV7()
	first := Call{LogicalCallID: logical, Attempt: 1, Kind: callKindCompletion, Task: TaskHomeReview, Tier: TierPremium, Provider: providerOpenAICompatible, ModelID: spendPricedModel, TokensIn: 120, TokensOut: 70}
	last := first
	last.Attempt, last.IsTerminal = 2, true
	if err := l.calls.Record(l.ctx, []Call{first, last}); err != nil {
		t.Fatal(err)
	}
	l.calls.RecordHomeValidation(l.ctx, logical, 2, []homereview.Validation{
		{Rule: "missing", Kind: "deal", FactNumber: 3, Outcome: "requested"},
		{Rule: "lead_explanation_too_long", Kind: "lead", FactNumber: 4, Happened: 34, Reason: 380, Next: 55, Outcome: "repaired"},
	})
	var total, repairs int
	err := l.env.owner.QueryRow(t.Context(), `SELECT count(*),count(*) FILTER(WHERE c.is_terminal AND v.turn=2 AND v.outcome='repaired' AND v.fact_number=4 AND v.reason_chars=380 AND v.next_chars=55 AND v.happened_chars=34)
 FROM home_review_validation v JOIN ai_call c ON c.id=v.ai_call_id WHERE c.logical_call_id=$1`, logical).Scan(&total, &repairs)
	if err != nil || total != 2 || repairs != 1 {
		t.Fatalf("checks %d repairs %d: %v", total, repairs, err)
	}
	if _, err := l.env.owner.Exec(t.Context(), `DELETE FROM ai_call WHERE logical_call_id=$1`, logical); err != nil {
		t.Fatal(err)
	}
	if err := l.env.owner.QueryRow(t.Context(), `SELECT count(*) FROM home_review_validation`).Scan(&total); err != nil || total != 0 {
		t.Fatalf("orphaned checks: %d %v", total, err)
	}
}
