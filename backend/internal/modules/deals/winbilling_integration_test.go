// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package deals

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestAWinRecordsWorkStartAndGeneratesTheContractLine(t *testing.T) {
	t.Parallel()
	for _, withLines := range []bool{false, true} {
		t.Run(map[bool]string{false: "typed total", true: "existing lines"}[withLines], func(t *testing.T) {
			e := setupReviewEnv(t)
			e.store.startDeliveryForWonDeal = func(context.Context, pgx.Tx, ids.DealID) error { return nil }
			id, _, _ := twoStagePipeline(t, e.configEnv)
			ctx := e.productCtx()
			amount := int64(360000)
			if _, err := e.store.UpdateDeal(ctx, id, UpdateDealInput{AmountMinor: &amount, Currency: new("EUR")}); err != nil {
				t.Fatal(err)
			}
			if withLines {
				if _, err := e.store.AddDealLine(ctx, id, AddDealLineInput{ExpectedRevision: 0, ReplaceEstimate: true, Description: new("Service"), Quantity: new("1"), UnitPriceMinor: &amount, BillingModel: new(BillingOneTime)}); err != nil {
					t.Fatal(err)
				}
			}
			deal, err := e.store.GetDeal(ctx, id, storekit.LiveOnly)
			if err != nil {
				t.Fatal(err)
			}
			var won ids.UUID
			if err := e.owner.QueryRow(ctx, `SELECT id FROM stage WHERE pipeline_id=$1 AND semantic='won' AND archived_at IS NULL`, *deal.PipelineId).Scan(&won); err != nil {
				t.Fatal(err)
			}
			start := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
			input := AdvanceDealInput{ToStageID: ids.From[ids.StageKind](won), WorkStartsOn: &start, IfVersion: (*int64)(deal.Version), WonWithoutContractReason: new("purchase_order")}
			if !withLines {
				input.BillingMonths, input.BillingModel = new(36), new(BillingRecurring)
			}
			preview, err := e.store.PreviewAdvanceDeal(ctx, id, input)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(preview.After), "work_starts_on") {
				t.Fatalf("preview omits work start: %s", preview.After)
			}
			before, err := e.store.GetDealLines(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			if !withLines && len(before.Lines) != 0 {
				t.Fatal("preview wrote a billing line")
			}
			saved, err := e.store.AdvanceDeal(ctx, id, input)
			if err != nil {
				t.Fatal(err)
			}
			if saved.Status != "won" || saved.WorkStartsOn == nil || !saved.WorkStartsOn.Equal(start) || saved.AmountMinor == nil || *saved.AmountMinor != amount {
				t.Fatalf("won deal = %+v", saved.Deal)
			}
			lines, err := e.store.GetDealLines(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			if len(lines.Lines) != 1 || lines.Mode != "lines" {
				t.Fatalf("won commercial state = %+v", lines)
			}
			if !withLines && (lines.Lines[0].IntervalCount == nil || *lines.Lines[0].IntervalCount != 36 || lines.Lines[0].UnitPriceMinor == nil || *lines.Lines[0].UnitPriceMinor != 10000) {
				t.Fatalf("monthly line = %+v", lines.Lines[0])
			}
		})
	}
}

func TestOneTimeMilestonesRoundTripAndRecurringLinesRefuseThem(t *testing.T) {
	t.Parallel()
	e := setupReviewEnv(t)
	id, _, _ := twoStagePipeline(t, e.configEnv)
	ctx := e.productCtx()
	state, err := e.store.AddDealLine(ctx, id, AddDealLineInput{ExpectedRevision: 0, Currency: new("EUR"), ReplaceEstimate: true, Description: new("Milestone"), Quantity: new("1"), UnitPriceMinor: new(int64(100)), BillingModel: new(BillingOneTime), BillsInMonth: new(4)})
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Lines) != 1 || state.Lines[0].BillsInMonth == nil || *state.Lines[0].BillsInMonth != 4 {
		t.Fatalf("milestone = %+v", state)
	}
	_, err = e.store.UpdateDealLine(ctx, id, ids.UUID(state.Lines[0].Id), UpdateDealLineInput{ExpectedRevision: state.CommercialRevision, Classified: true, BillingModel: new(BillingRecurring), IntervalMonths: new(1), IntervalCountSet: true, IntervalCount: new(12), BillsInMonthSet: true, BillsInMonth: new(4)})
	if err == nil {
		t.Fatal("recurring line accepted a one-time billing month")
	}
}

func TestWinPreviewAndWorkStartWritesRespectMaskedFields(t *testing.T) {
	t.Parallel()
	e := setupReviewEnv(t)
	id, _, _ := twoStagePipeline(t, e.configEnv)
	deal, err := e.store.GetDeal(e.productCtx(), id, storekit.LiveOnly)
	if err != nil {
		t.Fatal(err)
	}
	var won ids.UUID
	if err := e.owner.QueryRow(e.productCtx(), `SELECT id FROM stage WHERE pipeline_id=$1 AND semantic='won' AND archived_at IS NULL`, *deal.PipelineId).Scan(&won); err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	input := AdvanceDealInput{ToStageID: ids.From[ids.StageKind](won), WorkStartsOn: &start, BillingMonths: new(12), BillingModel: new(BillingRecurring)}
	if _, err := e.store.PreviewAdvanceDeal(e.maskedSeller(), id, input); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("hidden amount preview = %v", err)
	}
	actor, ok := principal.Actor(e.maskedSeller())
	if !ok {
		t.Fatal("fixture has no actor")
	}
	actor.Permissions.FieldMasks = []principal.FieldMask{{Object: "deal", Field: "work_starts_on", Condition: principal.MaskAlways}}
	ctx := principal.WithActor(e.maskedSeller(), actor)
	if _, err := e.store.PreviewAdvanceDeal(ctx, id, input); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("hidden start preview = %v", err)
	}
	for _, update := range []UpdateDealInput{{WorkStartsOn: &start}, {Clear: []string{"work_starts_on"}}} {
		if _, err := e.store.UpdateDeal(ctx, id, update); !errors.Is(err, apperrors.ErrPermissionDenied) {
			t.Fatalf("hidden start write = %v", err)
		}
	}
}

func TestBillingKeepsProductsAndRoundsEachShare(t *testing.T) {
	t.Parallel()
	e := setupReviewEnv(t)
	id, _, _ := twoStagePipeline(t, e.configEnv)
	ctx := e.productCtx()
	if _, err := e.store.UpdateDeal(ctx, id, UpdateDealInput{AmountMinor: new(int64(100)), Currency: new("EUR")}); err != nil {
		t.Fatal(err)
	}
	a := seedPricedProduct(t, e, "Consulting", 70, "EUR")
	b := seedPricedProduct(t, e, "Equipment", 80, "EUR")
	_, err := e.store.ReplaceDealProducts(ctx, id, readTag(t, e, id), []dealsapi.DealProductInput{
		{ProductId: openapi_types.UUID(a.UUID), AmountMinor: new(int64(50))},
		{ProductId: openapi_types.UUID(b.UUID)},
	})
	if err != nil {
		t.Fatal(err)
	}
	preview, err := e.store.PreviewWinBilling(ctx, id, BillingPreviewInput{Months: 3, Model: BillingRecurring})
	if err != nil {
		t.Fatal(err)
	}
	if preview.ContractTotalMinor != 102 || preview.UnitPriceMinor != 34 {
		t.Fatalf("per-product rounding: %+v", preview)
	}
	saved, err := e.store.UpdateDeal(ctx, id, UpdateDealInput{BillingMonths: new(3), BillingModel: new(BillingRecurring), ConfirmedBillingTotalMinor: &preview.ContractTotalMinor})
	if err != nil {
		t.Fatal(err)
	}
	if saved.BillingModel == nil || *saved.BillingModel != BillingRecurring || saved.BillingMonths == nil || *saved.BillingMonths != 3 || saved.AmountMinor == nil || *saved.AmountMinor != 102 {
		t.Fatalf("saved deal: %+v", saved)
	}
	products, err := e.store.ListDealProducts(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	for _, product := range []ids.ProductID{a, b} {
		got := allocationOf(t, products, product)
		if got.AmountMinor == nil || *got.AmountMinor != 51 || got.Source != "line" {
			t.Fatalf("allocation: %+v", got)
		}
	}
}
