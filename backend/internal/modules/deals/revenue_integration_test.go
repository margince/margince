// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package deals

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestMonthlyRevenueUsesScopedDealsAndExplicitBilling(t *testing.T) {
	t.Parallel()
	e := setupReviewEnv(t)
	population := func(ctx context.Context, _ pgx.Tx, arg func(any) int) (string, error) {
		return auth.OwnerScopeClauseFor(ctx, "deal", "d", arg)
	}
	id, stage, _ := twoStagePipeline(t, e.configEnv)
	ctx := humanWith(e.ws, e.admin, map[string]principal.ObjectGrant{"deal": {Read: true, Update: true}, "forecast": {Read: true}, "pipeline": {Read: true, Update: true}})
	from := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	e.store.SetClock(func() time.Time { return from })
	if _, err := e.store.UpdateStage(ctx, stage, UpdateStageInput{WinProbability: new(50)}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.UpdateDeal(ctx, id, UpdateDealInput{ExpectedClose: &from}); err != nil {
		t.Fatal(err)
	}
	revision := int64(0)
	for _, month := range []int{1, 4, 7} {
		state, err := e.store.AddDealLine(ctx, id, AddDealLineInput{ExpectedRevision: revision, Currency: new("EUR"), Description: new("Milestone"), Quantity: new("1"), UnitPriceMinor: new(int64(10000)), BillingModel: new(BillingOneTime), BillsInMonth: &month})
		if err != nil {
			t.Fatal(err)
		}
		revision = state.CommercialRevision
	}
	report, err := e.store.RevenueByMonth(ctx, &from, new(from.AddDate(0, 8, 0)), population, allowRevenuePrivacy)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Rows) != 1 || !report.Rows[0].CloseDateUsed {
		t.Fatalf("fallback row = %+v", report)
	}
	for index, amount := range report.Rows[0].Amounts {
		want := int64(0)
		if index == 0 || index == 3 || index == 6 {
			want = 5000
		}
		if amount != want || report.Totals[index] != want {
			t.Fatalf("month %d = %d total %d want %d", index+1, amount, report.Totals[index], want)
		}
	}
	if _, err := e.store.UpdateDeal(ctx, id, UpdateDealInput{WinProbability: new(25)}); err != nil {
		t.Fatal(err)
	}
	overridden, err := e.store.RevenueByMonth(ctx, &from, new(from.AddDate(0, 8, 0)), population, allowRevenuePrivacy)
	if err != nil {
		t.Fatal(err)
	}
	if len(overridden.Rows) != 1 || overridden.Rows[0].Amounts[0] != 2500 || overridden.Totals[0] != 2500 {
		t.Fatalf("effective probability ignored: %+v", overridden)
	}
	own, ok := principal.Actor(ctx)
	if !ok {
		t.Fatal("fixture has no actor")
	}
	masked := own
	masked.Permissions.RowScope = principal.RowScopeOwn
	masked.Permissions.FieldMasks = []principal.FieldMask{{Object: "deal", Field: "work_starts_on", Condition: principal.MaskAlways}}
	withheld, err := e.store.RevenueByMonth(principal.WithActor(ctx, masked), &from, new(from.AddDate(0, 8, 0)), population, allowRevenuePrivacy)
	if err != nil {
		t.Fatal(err)
	}
	if len(withheld.Rows) != 0 || len(withheld.CannotSpread) != 1 || withheld.CannotSpread[0].Reason == nil || string(*withheld.CannotSpread[0].Reason) != "billing_withheld" || withheld.CannotSpread[0].CloseDateUsed {
		t.Fatalf("masked start claimed a missing date or allocated revenue: %+v", withheld)
	}
	own.UserID = ids.NewV7()
	own.ID = "human:" + own.UserID.String()
	own.Permissions.RowScope = principal.RowScopeOwn
	hidden, err := e.store.RevenueByMonth(principal.WithActor(ctx, own), &from, new(from.AddDate(0, 8, 0)), population, allowRevenuePrivacy)
	if err != nil {
		t.Fatal(err)
	}
	if len(hidden.Rows) != 0 || len(hidden.CannotSpread) != 0 {
		t.Fatalf("another owner's deals leaked: %+v", hidden)
	}
	deal, err := e.store.GetDeal(ctx, id, storekit.LiveOnly)
	if err != nil {
		t.Fatal(err)
	}
	if deal.WorkStartsOn != nil {
		t.Fatal("reading revenue wrote the guessed work start")
	}
}

func TestRevenueUsesCurrentRatesForOpenDealsAndFrozenRatesForWonDeals(t *testing.T) {
	t.Parallel()
	e := setupReviewEnv(t)
	day := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	e.seedRate(t, "USD", "0.5", day)
	var frozen pgtype.Numeric
	if err := frozen.Scan("0.25"); err != nil {
		t.Fatal(err)
	}
	ctx := e.productCtx()
	if err := e.store.Tx(ctx, func(tx pgx.Tx) error {
		for _, status := range []string{"open", "won"} {
			rate, found, err := revenueRate(ctx, tx, revenueDeal{Status: status, Currency: "USD", Rate: frozen}, NewFXRates("EUR", day))
			if err != nil {
				return err
			}
			if !found {
				t.Fatalf("%s rate missing", status)
			}
			amount, err := ConvertToBase(10000, rate, "USD", "EUR")
			if err != nil {
				return err
			}
			want := int64(5000)
			if status == "won" {
				want = 2500
			}
			if amount != want {
				t.Fatalf("%s revenue=%d,want %d", status, amount, want)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestSkippedBillingStillShowsTheContractTotalInTheRevenueReport(t *testing.T) {
	t.Parallel()
	e := setupReviewEnv(t)
	ctx := e.productCtx()
	actor, ok := principal.Actor(ctx)
	if !ok {
		t.Fatal("fixture has no actor")
	}
	actor.Permissions.Objects["forecast"] = principal.ObjectGrant{Read: true}
	ctx = principal.WithActor(ctx, actor)
	e.store.startDeliveryForWonDeal = func(context.Context, pgx.Tx, ids.DealID, string) error { return nil }
	id, _, _ := twoStagePipeline(t, e.configEnv)
	if _, err := e.store.UpdateDeal(ctx, id, UpdateDealInput{AmountMinor: new(int64(123456)), Currency: new("EUR")}); err != nil {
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
	for _, stage := range *pipeline.Stages {
		if stage.Semantic == "won" {
			if _, err := e.store.AdvanceDeal(ctx, id, AdvanceDealInput{ToStageID: ids.From[ids.StageKind](ids.UUID(stage.Id)), WonWithoutContractReason: new("purchase_order")}); err != nil {
				t.Fatal(err)
			}
		}
	}
	population := func(ctx context.Context, _ pgx.Tx, arg func(any) int) (string, error) {
		return auth.OwnerScopeClauseFor(ctx, "deal", "d", arg)
	}
	from := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	report, err := e.store.RevenueByMonth(ctx, &from, new(from.AddDate(0, 11, 0)), population, allowRevenuePrivacy)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.CannotSpread) != 1 || report.CannotSpread[0].AmountMinor == nil || *report.CannotSpread[0].AmountMinor != 123456 || report.CannotSpread[0].Reason == nil || string(*report.CannotSpread[0].Reason) != "no_lines" {
		t.Fatalf("skipped contract=%+v", report)
	}
}

func allowRevenuePrivacy(context.Context, pgx.Tx, reportsapi.RevenueByMonth) error { return nil }
