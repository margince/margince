// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package deals

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestBillingQuestionsFollowTheChosenOpenStageAndCanBeSkipped(t *testing.T) {
	t.Parallel()
	e := setupReviewEnv(t)
	ctx := e.productCtx()
	id, _, second := twoStagePipeline(t, e.configEnv)
	deal, err := e.store.GetDeal(ctx, id, storekit.LiveOnly)
	if err != nil {
		t.Fatal(err)
	}
	pipeline := ids.From[ids.PipelineKind](ids.UUID(*deal.PipelineId))
	later, err := e.store.CreateStage(ctx, CreateStageInput{PipelineID: pipeline, Name: "Delivery planning", Position: 2, Semantic: "open"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.UpdatePipeline(ctx, pipeline, UpdatePipelineInput{BillingStageSet: true, BillingAskedFromStageID: &second}); err != nil {
		t.Fatal(err)
	}
	got, err := e.store.GetPipeline(ctx, pipeline)
	if err != nil {
		t.Fatal(err)
	}
	if got.BillingAskedFromStageId == nil || ids.UUID(*got.BillingAskedFromStageId) != second.UUID {
		t.Fatalf("setting=%+v", got)
	}
	for _, stage := range *got.Stages {
		want := stage.Semantic == "won" || (stage.Semantic == "open" && stage.Position >= 1)
		if stage.AsksForBilling == nil || *stage.AsksForBilling != want {
			t.Fatalf("stage %s asks=%v,want %v", stage.Name, stage.AsksForBilling, want)
		}
		if stage.Semantic != "open" {
			terminal := ids.From[ids.StageKind](ids.UUID(stage.Id))
			if _, err := e.store.UpdatePipeline(ctx, pipeline, UpdatePipelineInput{BillingStageSet: true, BillingAskedFromStageID: &terminal}); err == nil {
				t.Fatal("terminal billing stage accepted")
			}
		}
	}
	other, err := e.store.CreatePipeline(ctx, CreatePipelineInput{Name: "Other"})
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := e.store.CreateStage(ctx, CreateStageInput{PipelineID: ids.From[ids.PipelineKind](ids.UUID(other.Id)), Name: "Foreign", Semantic: "open"})
	if err != nil {
		t.Fatal(err)
	}
	foreignID := ids.From[ids.StageKind](ids.UUID(foreign.Id))
	if _, err := e.store.UpdatePipeline(ctx, pipeline, UpdatePipelineInput{BillingStageSet: true, BillingAskedFromStageID: &foreignID}); err == nil {
		t.Fatal("another pipeline's stage accepted")
	}
	skipped, err := e.store.AdvanceDeal(ctx, id, AdvanceDealInput{ToStageID: second})
	if err != nil {
		t.Fatal(err)
	}
	lines, err := e.store.GetDealLines(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if skipped.WorkStartsOn != nil || len(lines.Lines) != 0 {
		t.Fatal("skip wrote billing answers")
	}
	if _, err := e.store.UpdateDeal(ctx, id, UpdateDealInput{AmountMinor: new(int64(240000)), Currency: new("EUR")}); err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	saved, err := e.store.AdvanceDeal(ctx, id, AdvanceDealInput{ToStageID: ids.From[ids.StageKind](ids.UUID(later.Id)), WorkStartsOn: &start, BillingMonths: new(24), BillingModel: new(BillingRecurring)})
	if err != nil {
		t.Fatal(err)
	}
	lines, err = e.store.GetDealLines(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Status != "open" || saved.WorkStartsOn == nil || len(lines.Lines) != 1 || lines.Lines[0].IntervalCount == nil || *lines.Lines[0].IntervalCount != 24 {
		t.Fatalf("stage answers=%+v,%+v", saved.Deal, lines)
	}
	if _, err := e.store.UpdatePipeline(ctx, pipeline, UpdatePipelineInput{BillingStageSet: true}); err != nil {
		t.Fatal(err)
	}
	reset, err := e.store.GetPipeline(ctx, pipeline)
	if err != nil {
		t.Fatal(err)
	}
	if reset.BillingAskedFromStageId != nil {
		t.Fatal("setting did not clear")
	}
}

func TestAWinCanSkipBillingAndTheEditCanFillItLater(t *testing.T) {
	t.Parallel()
	e := setupReviewEnv(t)
	ctx := e.productCtx()
	id, _, _ := twoStagePipeline(t, e.configEnv)
	e.store.startDeliveryForWonDeal = func(context.Context, pgx.Tx, ids.DealID, string) error { return nil }
	if _, err := e.store.UpdateDeal(ctx, id, UpdateDealInput{AmountMinor: new(int64(360000)), Currency: new("EUR")}); err != nil {
		t.Fatal(err)
	}
	deal, err := e.store.GetDeal(ctx, id, storekit.LiveOnly)
	if err != nil {
		t.Fatal(err)
	}
	pipeline, err := e.store.GetPipeline(ctx, ids.From[ids.PipelineKind](ids.UUID(*deal.PipelineId)))
	if err != nil {
		t.Fatal(err)
	}
	var won ids.StageID
	for _, stage := range *pipeline.Stages {
		if stage.Semantic == "won" {
			won = ids.From[ids.StageKind](ids.UUID(stage.Id))
		}
	}
	saved, err := e.store.AdvanceDeal(ctx, id, AdvanceDealInput{ToStageID: won, WonWithoutContractReason: new("purchase_order")})
	if err != nil {
		t.Fatal(err)
	}
	if saved.Status != "won" || saved.WorkStartsOn != nil {
		t.Fatalf("skipped win=%+v", saved.Deal)
	}
	lines, err := e.store.GetDealLines(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines.Lines) != 0 {
		t.Fatal("skip generated a line")
	}
	start := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	edited, err := e.store.UpdateDeal(ctx, id, UpdateDealInput{WorkStartsOn: &start, BillingMonths: new(36), BillingModel: new(BillingRecurring)})
	if err != nil {
		t.Fatal(err)
	}
	lines, err = e.store.GetDealLines(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if edited.WorkStartsOn == nil || edited.AmountMinor == nil || *edited.AmountMinor != 360000 || len(lines.Lines) != 1 || lines.Lines[0].UnitPriceMinor == nil || *lines.Lines[0].UnitPriceMinor != 10000 {
		t.Fatalf("filled win=%+v,%+v", edited, lines)
	}
}
