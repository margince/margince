// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// A pipeline with no criteria says so before any move, and configuring one
// stage allows exactly that one move. No setup change moves a deal.

import (
	"errors"
	"testing"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

func (v *stageMoveEnv) blockedStage(t *testing.T) string {
	t.Helper()
	return v.WsScalar(t, `SELECT coalesce(max(a->>'blocked_stage'), '') FROM assurance_deal_receipt r,
		jsonb_array_elements(r.verdict_actions->'actions') a WHERE r.deal_id = $1`, v.deal)
}

func (v *stageMoveEnv) stageName(t *testing.T, stage ids.StageID) string {
	t.Helper()
	return v.WsScalar(t, `SELECT name FROM stage WHERE id = $1`, stage)
}

// moveOf is the pipeline read's answer on one stage's automatic move.
func (v *stageMoveEnv) moveOf(t *testing.T, stage ids.StageID) *commonapi.StageAutomaticMove {
	t.Helper()
	pipeline, err := v.Deals.GetPipeline(v.Admin(), v.pipeline)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range *pipeline.Stages {
		if ids.UUID(s.Id) == stage.UUID {
			return s.AutomaticMove
		}
	}
	t.Fatalf("stage %s is not in the pipeline read", stage)
	return nil
}

func (v *stageMoveEnv) wantBlocked(t *testing.T, stage ids.StageID, reason string) {
	t.Helper()
	move := v.moveOf(t, stage)
	if move == nil || move.Ready != (reason == "") {
		t.Fatalf("automatic_move = %+v, want blocked reason %q", move, reason)
	}
	if reason != "" && (move.BlockedReason == nil || string(*move.BlockedReason) != reason) {
		t.Fatalf("automatic_move = %+v, want blocked reason %q", move, reason)
	}
}

// wantCriterion checks what the deal page is told about its one criterion.
func (v *stageMoveEnv) wantCriterion(t *testing.T, met bool) {
	t.Helper()
	check, err := v.Deals.DealStageCheck(v.owner(t), ids.From[ids.DealKind](v.deal))
	if err != nil {
		t.Fatal(err)
	}
	if check == nil || len(check.Criteria) != 1 || check.Criteria[0].Met != met {
		t.Fatalf("stage check = %+v, want the one criterion met=%t", check, met)
	}
}

func (v *stageMoveEnv) historyRows(t *testing.T) int {
	t.Helper()
	return v.WsCount(t, `SELECT count(*) FROM deal_stage_history WHERE deal_id = $1`, v.deal)
}

// threeOpenStages archives the later open stages, and every criterion, until
// the deal's pipeline has three open stages that ask for nothing.
func (v *stageMoveEnv) threeOpenStages(t *testing.T) (second, third ids.StageID) {
	t.Helper()
	second = v.next
	third = nextOpenStage(t, v.dealVerdictEnv, second)
	v.WsExec(t, `UPDATE stage SET archived_at = now() WHERE pipeline_id = $1 AND semantic = 'open'
		AND position > (SELECT position FROM stage WHERE id = $2)`, v.pipeline, third)
	v.WsExec(t, `UPDATE stage_exit_criterion SET archived_at = now()`)
	return second, third
}

func TestAConfiguredStageAllowsExactlyOneMove(t *testing.T) {
	t.Parallel()
	v := setupStageMove(t)
	second, third := v.threeOpenStages(t)
	v.wantBlocked(t, v.stage, "no_criteria")
	v.wantBlocked(t, second, "no_criteria")
	if move := v.moveOf(t, third); move != nil {
		t.Fatalf("the last open stage has nowhere to go, yet answers %+v", move)
	}
	if move := v.moveOf(t, v.stage); !move.Enabled || move.SuggestedCriteria == nil {
		t.Fatalf("a blocked stage = %+v, want the switch on and suggestions offered", move)
	}

	before := v.historyRows(t)
	criterion, err := v.Deals.CreateStageExitCriterion(v.Admin(), deals.CreateCriterionInput{
		StageID: v.stage, Key: "next_step", Label: "Next step agreed", Kind: string(deals.CriterionCustom),
	})
	if err != nil {
		t.Fatal(err)
	}
	if v.historyRows(t) != before || v.field(t, "stage_id") != v.stage.String() || v.field(t, "status") != "open" {
		t.Fatal("adding a criterion moved the deal")
	}
	v.wantBlocked(t, v.stage, "")

	v.wantCriterion(t, false)
	recordLedger(t, v.dealVerdictEnv, criterion.Id.String(), v.note)
	v.wantCriterion(t, true)
	v.move.criterion = criterion.Id.String()
	v.run(t)
	if got := v.field(t, "stage_id"); got != second.String() {
		t.Fatalf("stage = %s, want the second stage (outcomes %s)", got, v.outcomes(t))
	}
	v.move.silent = true
	v.run(t)
	if got := v.field(t, "stage_id"); got != second.String() || v.historyRows(t) != before+1 {
		t.Fatalf("stage = %s after %d moves, want exactly one", got, v.historyRows(t)-before)
	}
}

func TestASkipAcrossAnUnconfiguredStageNamesIt(t *testing.T) {
	t.Parallel()
	v := setupStageMove(t)
	third := nextOpenStage(t, v.dealVerdictEnv, v.next)
	v.move.to = third.String()
	v.run(t)
	if got := v.field(t, "stage_id"); got != v.stage.String() {
		t.Fatalf("stage = %s, want it left at %s", got, v.stage)
	}
	if got := v.outcomes(t); got != "move_stage="+deals.VerdictDroppedNoCriteria {
		t.Fatalf("outcomes = %s, want the unconfigured stage refused", got)
	}
	if got := v.blockedStage(t); got != v.stageName(t, v.next) {
		t.Fatalf("blocked stage = %q, want %q", got, v.stageName(t, v.next))
	}
}

func TestOptionalAndArchivedCriteriaLeaveAStageBlocked(t *testing.T) {
	t.Parallel()
	v := setupStageMove(t)
	optional := false
	if _, err := v.Deals.CreateStageExitCriterion(v.Admin(), deals.CreateCriterionInput{
		StageID: v.next, Key: "nice", Label: "Nice to know", Kind: string(deals.CriterionCustom), Required: &optional,
	}); err != nil {
		t.Fatal(err)
	}
	v.wantBlocked(t, v.next, "optional_only")
	v.wantBlocked(t, v.stage, "")
	v.WsExec(t, `UPDATE stage_exit_criterion SET archived_at = now() WHERE stage_id = $1`, v.stage)
	v.wantBlocked(t, v.stage, "no_criteria")
}

func TestACriterionArchivedWhileTheModelReadsStopsTheMove(t *testing.T) {
	t.Parallel()
	v := setupStageMove(t)
	v.move.during = func() {
		v.WsExec(t, `UPDATE stage_exit_criterion SET archived_at = now() WHERE stage_id = $1`, v.stage)
	}
	v.run(t)
	if got := v.field(t, "stage_id"); got != v.stage.String() {
		t.Fatalf("stage = %s, want it left at %s (outcomes %s)", got, v.stage, v.outcomes(t))
	}
}

func (v *stageMoveEnv) reword(t *testing.T, criterion, label string) {
	t.Helper()
	id, err := ids.ParseAs[ids.ExitCriterionKind](criterion)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Deals.UpdateStageExitCriterion(v.Admin(), v.stage, id, deals.UpdateCriterionInput{Label: &label}); err != nil {
		t.Fatal(err)
	}
}

func TestACriterionRewordedWhileTheModelReadsStopsTheMove(t *testing.T) {
	t.Parallel()
	v := setupStageMove(t)
	v.move.during = func() { v.reword(t, v.move.criterion, "Contract sent") }
	v.run(t)
	if got := v.field(t, "stage_id"); got != v.stage.String() {
		t.Fatalf("stage = %s, want it left at %s (outcomes %s)", got, v.stage, v.outcomes(t))
	}
}

func TestEvidenceForTheOldWordingNoLongerMeetsACriterion(t *testing.T) {
	t.Parallel()
	v := setupStageMove(t)
	// Saving a form unchanged keeps the evidence.
	v.reword(t, v.move.criterion, "Budget confirmed")
	v.wantCriterion(t, true)
	v.reword(t, v.move.criterion, "Security review passed")
	v.wantCriterion(t, false)
	v.run(t)
	if got := v.field(t, "stage_id"); got != v.stage.String() {
		t.Fatalf("stage = %s, want it left at %s (outcomes %s)", got, v.stage, v.outcomes(t))
	}
}

func TestEvidenceForAnOlderHintNoLongerMeetsACriterion(t *testing.T) {
	t.Parallel()
	v := setupStageMove(t)
	v.wantCriterion(t, true)
	id, err := ids.ParseAs[ids.ExitCriterionKind](v.move.criterion)
	if err != nil {
		t.Fatal(err)
	}
	hint := "Only a signed budget sheet counts"
	if _, err := v.Deals.UpdateStageExitCriterion(v.Admin(), v.stage, id, deals.UpdateCriterionInput{Hint: &hint, SetHint: true}); err != nil {
		t.Fatal(err)
	}
	v.wantCriterion(t, false)
}

func TestAClaimReadAgainstAnOlderWordingIsRefused(t *testing.T) {
	t.Parallel()
	v := setupStageMove(t)
	id, err := ids.ParseAs[ids.ExitCriterionKind](v.move.criterion)
	if err != nil {
		t.Fatal(err)
	}
	mail := v.seedDealActivity(t, "email", "inbound", "buyer@customer.example", "", "The budget is approved.")
	confidence := 0.9
	claim := deals.EvidenceInput{
		DealID: ids.From[ids.DealKind](v.deal), CriterionID: id, SourceType: deals.SourceActivity, SourceID: mail,
		AuthorSide: deals.AuthorBuyer, Commitment: deals.CommitmentAgreed, Met: true,
		Confidence: &confidence, ObservedAt: v.now, ExtractedBy: stageEvidenceExtractedBy,
		Asked: &deals.CriterionWording{Label: "An older question", Kind: string(deals.CriterionBuyerConfirmed)},
	}
	var refused *values.ParseError
	if _, err := v.Deals.RecordStageEvidence(v.Admin(), claim); !errors.As(err, &refused) || refused.Code != "criterion_reworded" {
		t.Fatalf("recording a claim read against older words = %v, want it refused as reworded", err)
	}
}

func TestACriterionAddedLaterMakesTheDealDueAgain(t *testing.T) {
	t.Parallel()
	v := setupStageMove(t)
	v.seedBuyer(t, "buyer@customer.example")
	mail := v.seedDealActivity(t, "email", "inbound", "buyer@customer.example", "", "Please send us the contract draft.")
	v.WsExec(t, `UPDATE stage_exit_criterion SET archived_at = now() WHERE stage_id = $1`, v.stage)
	v.move.note, v.move.criterion, v.move.quote = mail.String(), "", "send us the contract draft"
	v.move.silent = true
	v.run(t)
	v.move.silent = false

	criterion, err := v.Deals.CreateStageExitCriterion(v.Admin(), deals.CreateCriterionInput{
		StageID: v.stage, Key: "buyer_need", Label: "Buyer confirmed the need", Kind: string(deals.CriterionBuyerConfirmed),
	})
	if err != nil {
		t.Fatal(err)
	}
	v.move.criterion = criterion.Id.String()
	v.run(t)
	if got := v.field(t, "stage_id"); got != v.next.String() {
		t.Fatalf("stage = %s, want the next stage %s (outcomes %s)", got, v.next, v.outcomes(t))
	}
}

func TestTheDealPromisesNoMoveItsOwnerWouldNotGet(t *testing.T) {
	t.Parallel()
	v := setupStageMove(t)
	v.Deals.WithStageMoveOwnerSwitch(ownerMovesStages)
	promises := func(want bool) {
		t.Helper()
		check, err := v.Deals.DealStageCheck(v.Admin(), ids.From[ids.DealKind](v.deal))
		if err != nil {
			t.Fatal(err)
		}
		if check == nil || check.AutomaticMove == nil || check.AutomaticMove.Enabled != want {
			t.Fatalf("stage check = %+v, want automatic move enabled=%t", check, want)
		}
	}
	promises(true)
	autonomy := NewApprovalsService(InstallationDB(v.Pool))
	kind := deals.VerdictSwitch(deals.VerdictStageMoveCorrection)
	if _, err := autonomy.SetAutoApply(v.owner(t), kind, false); err != nil {
		t.Fatal(err)
	}
	promises(false)
	if _, err := autonomy.SetAutoApply(v.owner(t), kind, true); err != nil {
		t.Fatal(err)
	}
	v.WsExec(t, `UPDATE deal SET owner_id = NULL WHERE id = $1`, v.deal)
	promises(false)
}

func TestTheStageReadSaysWhenAutomaticMovesAreOff(t *testing.T) {
	t.Parallel()
	v := setupStageMove(t)
	v.WsExec(t, `INSERT INTO setting (key, value) VALUES ($1, 'false'::jsonb)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`, deals.StageAutopilotEnabled.Key())
	if move := v.moveOf(t, v.stage); move == nil || move.Enabled || !move.Ready {
		t.Fatalf("automatic_move = %+v, want ready but switched off", move)
	}
}
