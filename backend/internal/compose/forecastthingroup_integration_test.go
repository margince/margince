// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/forecasting"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestAThinProbabilityGroupWithholdsTheCompanyForecast(t *testing.T) {
	t.Parallel()
	f := newStageCohortFixture(t)
	typed := f.stage(0)
	others := f.env.addMembers(t, f.env.Team1, "two@forecast.test", "three@forecast.test", "four@forecast.test", "five@forecast.test")
	owners := append([]ids.UUID{f.env.Rep1}, others...)
	today := clocktest.Now(t)
	ownDeal := f.openDealOf(t, owners[0], typed, today)
	singledOut := f.openDealOf(t, owners[1], typed, today)
	for _, owner := range owners[2:] {
		f.openDealOf(t, owner, typed, today)
	}
	reader, ok := principal.Actor(f.forecastReader())
	if !ok {
		t.Fatal("forecast reader has no principal")
	}
	reader.Permissions.RoleKeys = []string{"admin"}
	reader.Permissions.Objects["deal"] = principal.ObjectGrant{Read: true, Update: true}
	ctx := principal.WithCorrelationID(principal.WithActor(f.forecastReader(), reader), ids.NewV7())
	handlers := newForecastHandlers(f.env.Pool, func() time.Time { return today })
	ask := func(scope string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/forecast?as_of="+today.Format(time.DateOnly)+"&contributions=true&"+scope, nil).WithContext(ctx)
		crmcontracts.Handler(Server{forecastHandlers: handlers}).ServeHTTP(rec, req)
		return rec
	}
	f.env.showIndividualPerformance(t, false)
	control := ask("scope_kind=workspace")
	var before reportsapi.ForecastReadings
	decodeWire(t, control, http.StatusOK, &before)
	if before.OpenMinor != int64(len(owners))*1_000_000 || before.Contributions == nil || len(*before.Contributions) != 1 {
		t.Fatal("the unsplit company total or own contribution was missing")
	}
	f.env.showIndividualPerformance(t, true)
	chance := 77
	for _, deal := range []ids.UUID{ownDeal, singledOut} {
		if _, err := f.store.UpdateDeal(ctx, ids.From[ids.DealKind](deal), deals.UpdateDealInput{WinProbability: &chance}); err != nil {
			t.Fatal(err)
		}
	}
	shown := f.forecastOverHTTP(t, today)
	row := contributionOfDeal(t, *shown.Contributions, singledOut)
	if row.ProbabilitySource == nil || string(*row.ProbabilitySource) != "human" {
		t.Fatal("the singleton deal did not use the human probability")
	}
	f.env.showIndividualPerformance(t, false)
	for _, scope := range []string{"", "scope_kind=workspace"} {
		rec := ask(scope)
		var problem struct {
			Code string `json:"code"`
		}
		body := rec.Body.String()
		decodeWire(t, rec, http.StatusForbidden, &problem)
		if problem.Code != individualOffCode || !strings.Contains(body, "forecast is withheld in full") {
			t.Fatalf("company forecast refusal = %s", rec.Body.String())
		}
	}
	own := ask("scope_kind=owner&scope_id=" + f.env.Rep1.String())
	var personal reportsapi.ForecastReadings
	decodeWire(t, own, http.StatusOK, &personal)
	if personal.Contributions == nil || len(*personal.Contributions) != 1 || personal.WeightedMinor <= 0 {
		t.Fatal("the owner did not receive their actual figures")
	}
	if got := contributionOfDeal(t, *personal.Contributions, ownDeal); got.ProbabilitySource == nil || string(*got.ProbabilitySource) != "human" {
		t.Fatal("the personal forecast omitted the owner's edited deal")
	}
}

func TestMonthlyRevenueWithholdsAMonthMadeByOneColleague(t *testing.T) {
	t.Parallel()
	e := setupForecast(t)
	third := e.addMembers(t, e.Team1, "third-revenue@example.test")[0]
	ctx := reportingActor(e)
	store := deals.NewStore(InstallationDB(e.Pool), DealsInstallation())
	start := clocktest.Now(t)
	start = time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, time.UTC)
	for index, owner := range []ids.UUID{e.Rep1, e.Rep3, third} {
		ownerID := ids.From[ids.UserKind](owner)
		head, err := store.CreateDeal(ctx, deals.CreateDealInput{Name: "Monthly scope", AmountMinor: new(int64(20000)), Currency: new("EUR"), PipelineID: ids.From[ids.PipelineKind](e.pipeline), StageID: ids.From[ids.StageKind](e.stages[20]), OwnerID: &ownerID, Source: "manual"})
		if err != nil {
			t.Fatal(err)
		}
		id := ids.From[ids.DealKind](ids.UUID(head.Id))
		if _, err := store.UpdateDeal(ctx, id, deals.UpdateDealInput{WorkStartsOn: &start}); err != nil {
			t.Fatal(err)
		}
		line := deals.AddDealLineInput{ReplaceEstimate: true, ExpectedRevision: 0, Currency: new("EUR"), Description: new("Billing"), Quantity: new("1"), UnitPriceMinor: new(int64(10000)), BillingModel: new(deals.BillingOneTime)}
		if index == 2 {
			line.BillingModel = new(deals.BillingRecurring)
			line.IntervalMonths = new(1)
			line.IntervalCount = new(2)
		}
		if _, err := store.AddDealLine(ctx, id, line); err != nil {
			t.Fatal(err)
		}
	}
	read := monthlyRevenueReader(e.Pool)
	end := start.AddDate(0, 1, 0)
	e.showIndividualPerformance(t, true)
	if out, err := read(ctx, &start, &end, forecasting.Scope{Kind: forecasting.ScopeWorkspace}); err != nil || len(out.Rows) != 3 {
		t.Fatalf("visible monthly report: %+v/%v", out, err)
	}
	e.showIndividualPerformance(t, false)
	if _, err := read(ctx, &start, &end, forecasting.Scope{Kind: forecasting.ScopeWorkspace}); err == nil {
		t.Fatal("a lone colleague month was disclosed")
	}
	if _, err := read(ctx, &start, &end, forecasting.Scope{Kind: forecasting.ScopeOwner, ID: &e.Rep1}); err != nil {
		t.Fatalf("own monthly report refused: %v", err)
	}
}
