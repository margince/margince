// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/dealverdict"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func dealDecision(correction string) dealverdict.Decision {
	change := deals.VerdictChange{
		Correction: correction, CloseDate: time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC), Probability: 60, AmountMinor: 12500,
		Currency: "EUR", Evidence: map[string]any{"basis": "stated", "quoted_words": "q", deals.CitedActivitiesEvidenceKey: []string{"a1"}, "to_stage": "Proposal"},
	}
	return dealverdict.Decision{Outcome: dealverdict.OutcomeApply, Change: &change}
}

func TestDealRefProtectsHumanStateAndProposesMoneyAndStage(t *testing.T) {
	id := ids.NewV7()
	for _, test := range []struct {
		name      string
		facts     dealReviewFacts
		outcome   dealOutcome
		action    homeRepairAction
		reason    string
		wantApply int
	}{
		{"close date applies", dealReviewFacts{}, dealOutcome{Decisions: []dealverdict.Decision{dealDecision(deals.VerdictCloseDateCorrection)}}, repairCorrectDeal, reasonDealCorrections, 1},
		{"human close date is protected", dealReviewFacts{CloseDateHuman: true}, dealOutcome{Decisions: []dealverdict.Decision{dealDecision(deals.VerdictCloseDateCorrection)}}, repairHumanReview, reasonDealProtected, 0},
		{"human probability is protected", dealReviewFacts{ProbabilityHuman: true}, dealOutcome{Decisions: []dealverdict.Decision{dealDecision(deals.VerdictProbabilityCorrection)}}, repairHumanReview, reasonDealProtected, 0},
		{"amount is proposed as a card", dealReviewFacts{}, dealOutcome{Decisions: []dealverdict.Decision{dealDecision(deals.VerdictAmountCorrection)}}, repairCorrectDeal, reasonDealOwnerOnly, 0},
		{"stage is proposed as a card", dealReviewFacts{}, dealOutcome{Decisions: []dealverdict.Decision{dealDecision(deals.VerdictStageMoveCorrection)}}, repairCorrectDeal, reasonDealOwnerOnly, 0},
		{"nothing to change", dealReviewFacts{}, dealOutcome{}, repairLeaveCurrent, reasonDealCurrent, 0},
		{"switched off", dealReviewFacts{}, dealOutcome{Reason: reasonDealSwitchedOff}, repairLeaveCurrent, reasonDealSwitchedOff, 0},
		{"declined", dealReviewFacts{}, dealOutcome{Reason: reasonClassificationDeclined}, repairHumanReview, reasonClassificationDeclined, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			ref := homeRepairDealRef(id, test.facts, test.outcome)
			if ref.Action != test.action || ref.Reason != test.reason || ref.Source != repairSourceDeal {
				t.Fatalf("ref=%+v", ref)
			}
			var plan reviewedDealPlan
			if ref.Plan != "" {
				if err := json.Unmarshal([]byte(ref.Plan), &plan); err != nil {
					t.Fatal(err)
				}
			}
			if len(plan.Changes) != test.wantApply {
				t.Fatalf("changes=%d", len(plan.Changes))
			}
			wire := dealCorrectionsWire(ref)
			if ref.Plan != "" && (wire == nil || len(*wire) == 0) {
				t.Fatal("a planned deal shows no corrections")
			}
		})
	}
}

func TestPlannedChangeRebuildsTheCitedEvidence(t *testing.T) {
	planned := planChangeOf(*dealDecision(deals.VerdictCloseDateCorrection).Change)
	encoded, err := json.Marshal(planned)
	if err != nil {
		t.Fatal(err)
	}
	var back dealPlanChange
	if err := json.Unmarshal(encoded, &back); err != nil {
		t.Fatal(err)
	}
	change, err := back.verdictChange()
	if err != nil {
		t.Fatal(err)
	}
	if cited := change.Cited(); len(cited) != 1 || cited[0] != "a1" {
		t.Fatalf("cited=%v", cited)
	}
	if change.CloseDate.Format(time.DateOnly) != "2027-03-01" || change.Evidence["quoted_words"] != "q" {
		t.Fatalf("change=%+v", change)
	}
}

func TestCoreConfigurationMovesWithTheRulesAndRefusesOtherTasks(t *testing.T) {
	got, err := coreAIConfiguration{}.ConfigurationFor(context.Background(), ai.TaskDealVerdict)
	if err != nil || got.Name != "core" || got.Version == "" {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	if _, err := (coreAIConfiguration{}).ConfigurationFor(context.Background(), ai.TaskOwedVerdict); err == nil {
		t.Fatal("a task with no deal rules got a configuration")
	}
}

type fixedConfiguration struct{ version string }

func (f fixedConfiguration) ConfigurationFor(context.Context, ai.Task) (reviewConfiguration, error) {
	return reviewConfiguration{Name: "own", Version: f.version}, nil
}

func TestChangedConfigurationRefusesTheReview(t *testing.T) {
	h := dataTaskHandlers{configuration: fixedConfiguration{version: "v2"}}
	review := dealReviewWire("own", "v1")
	if err := h.configurationHolds(context.Background(), review); err == nil {
		t.Fatal("a review made under older instructions activated")
	}
	if err := h.configurationHolds(context.Background(), dealReviewWire("own", "v2")); err != nil {
		t.Fatal(err)
	}
}

func dealReviewWire(name, version string) identityapi.HomeRepairReview {
	return identityapi.HomeRepairReview{Configuration: &struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	}{Name: name, Version: version}}
}

func TestAnOverlongPlanIsLeftForReview(t *testing.T) {
	decision := dealDecision(deals.VerdictCloseDateCorrection)
	decision.Change.Evidence["basis"] = strings.Repeat("x", maxDealPlanLength)
	ref := homeRepairDealRef(ids.NewV7(), dealReviewFacts{}, dealOutcome{Decisions: []dealverdict.Decision{decision}})
	if ref.Action != repairHumanReview || ref.Reason != reasonClassificationUncertain || ref.Plan != "" {
		t.Fatalf("ref=%+v", ref)
	}
}

func TestProtectionReadsTheLastWriterBeforeTheProvisionalFlagAndTreatsUnknownAsProtected(t *testing.T) {
	sql := dealProtectionSQL()
	for _, want := range []string{
		"ELSE (SELECT", "AND (d.expected_close_date IS NULL OR NOT d.close_date_provisional)",
		"IS NOT DISTINCT FROM $2", "coalesce(CASE WHEN", ", true)", ", false)), false)",
	} {
		if !strings.Contains(sql, want) {
			t.Errorf("protection read lacks %q", want)
		}
	}
	if strings.Contains(sql, "d.win_probability_set_by = $2") {
		t.Error("a null probability source still yields an unknown answer")
	}
}

func TestProposalKeepsWhatTheOwnerApproves(t *testing.T) {
	currency := "EUR"
	amount := proposalOf(deals.VerdictChange{Correction: deals.VerdictAmountCorrection, AmountMinor: 120000, Evidence: map[string]any{"basis": "quoted"}}, deals.VerdictValues{Currency: &currency})
	if amount.AmountMinor == nil || *amount.AmountMinor != 120000 || amount.Currency != "" || amount.Basis != "quoted" || amount.Value != "1200.00 EUR" {
		t.Fatalf("amount=%+v", amount)
	}
	stage := proposalOf(deals.VerdictChange{Correction: deals.VerdictStageMoveCorrection, Evidence: map[string]any{"to_stage": "Negotiation"}}, deals.VerdictValues{})
	if stage.Value != "Negotiation" || stage.ToStageID == "" || stage.AmountMinor != nil {
		t.Fatalf("stage=%+v", stage)
	}
}

func TestTheDealChangeCardPreviewsTheFieldItWrites(t *testing.T) {
	amount, err := commercialChangesOf(deals.DealChangeProposalKind, map[string]json.RawMessage{"amount_minor": json.RawMessage(`5`), "currency": json.RawMessage(`"EUR"`)})
	if err != nil || string(amount["amount_minor"]) != "5" || string(amount["currency"]) != `"EUR"` || amount[fieldStageID] != nil {
		t.Fatalf("amount=%v err=%v", amount, err)
	}
	stage, err := commercialChangesOf(deals.DealChangeProposalKind, map[string]json.RawMessage{"to_stage_id": json.RawMessage(`"s"`)})
	if err != nil || string(stage[fieldStageID]) != `"s"` || len(stage) != 1 {
		t.Fatalf("stage=%v err=%v", stage, err)
	}
}

func TestAProposalTheAcceptCouldNotApplyIsRefused(t *testing.T) {
	deal := ids.NewV7()
	if _, err := (dealProposal{Correction: deals.VerdictStageMoveCorrection, ToStageID: "not an id"}).changeFor(deal); err == nil {
		t.Error("a stage proposal without a readable stage was accepted")
	}
	if _, err := (dealProposal{Correction: deals.VerdictAmountCorrection}).changeFor(deal); err == nil {
		t.Error("an amount proposal without an amount was accepted")
	}
	amount := int64(5)
	change, err := (dealProposal{Correction: deals.VerdictAmountCorrection, AmountMinor: &amount, Currency: "EUR"}).changeFor(deal)
	if err != nil || change.Change != deals.DealChangeAmount || change.Currency != "EUR" || *change.AmountMinor != 5 {
		t.Errorf("change=%+v err=%v", change, err)
	}
}
