// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"slices"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/compose/recordexport"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestADealRowCarriesTheFigureTheValueSortOrderedItBy(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	e.Deals.SetClock(func() time.Time { return fxTestNow })
	day := fxTestNow.Truncate(24 * time.Hour)
	pipeline := seedValueSortDeals(t, e, day, valueSortRates(), valueSortDeals)

	sort := "-amount_minor"
	rows, _, err := e.Deals.ListDeals(e.Admin(), deals.ListDealsInput{PipelineID: &pipeline, Sort: &sort})
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]commonapi.Deal{}
	var previous int64 = 1<<63 - 1
	for _, d := range rows {
		byName[d.Name] = d
		if d.AmountBaseMinor == nil {
			continue
		}
		if *d.AmountBaseMinor > previous {
			t.Errorf("%s shows %d after a row of %d: the figure and the sort order disagree", d.Name, *d.AmountBaseMinor, previous)
		}
		previous = *d.AmountBaseMinor
	}
	if want := int64(90_000); byName["Yen"].AmountBaseMinor == nil || *byName["Yen"].AmountBaseMinor != want {
		t.Errorf("the yen deal's base figure = %v, want %d", byName["Yen"].AmountBaseMinor, want)
	}
	if got := byName["Yen"].AmountBaseCurrency; got == nil || *got != "EUR" {
		t.Errorf("the yen deal's base currency = %v, want EUR", got)
	}
	if got := byName["Yen"].AmountBaseRateDate; got == nil || !got.Equal(day) {
		t.Errorf("the yen deal's rate day = %v, want %s", got, day.Format(time.DateOnly))
	}
	euro := byName["Euro thousand"]
	if euro.AmountBaseMinor == nil || *euro.AmountBaseMinor != 100_000 || euro.AmountBaseRateDate != nil {
		t.Errorf("a deal in the base currency carries its own amount and no rate day, got %v on %v", euro.AmountBaseMinor, euro.AmountBaseRateDate)
	}
	franc := byName["Franc without a rate"]
	if franc.AmountBaseMinor != nil || franc.AmountBaseCurrency != nil || franc.AmountBaseRateDate != nil {
		t.Errorf("a deal with no rate carries no figure, got %v %v %v", franc.AmountBaseMinor, franc.AmountBaseCurrency, franc.AmountBaseRateDate)
	}
}

func TestAMaskedAmountOrCurrencyHidesTheBaseFigureWithIt(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	e.Deals.SetClock(func() time.Time { return fxTestNow })
	pipeline := seedValueSortDeals(t, e, fxTestNow.Truncate(24*time.Hour), valueSortRates(), valueSortDeals)

	for _, field := range []string{"amount_minor", "currency"} {
		t.Run(field, func(t *testing.T) {
			perms := testworkspace.ActivityLifecyclePerms
			perms.Objects = map[string]principal.ObjectGrant{"deal": {Read: true}, "pipeline": {Read: true}}
			perms.FieldMasks = []principal.FieldMask{{Object: "deal", Field: field, Condition: principal.MaskAlways}}
			rep := e.As(e.Rep1, []ids.UUID{e.Team1}, perms)

			rows, _, err := e.Deals.ListDeals(rep, deals.ListDealsInput{PipelineID: &pipeline})
			if err != nil || len(rows) == 0 {
				t.Fatalf("listing under a mask: %d rows, err %v", len(rows), err)
			}
			for _, d := range rows {
				if d.AmountMinor != nil && d.Currency != nil {
					t.Fatalf("%s: the mask left the money standing, so this test proves nothing", d.Name)
				}
				if d.AmountBaseMinor != nil || d.AmountBaseCurrency != nil || d.AmountBaseRateDate != nil {
					t.Errorf("%s: the base figure outlived the masked field: %v %v %v", d.Name, d.AmountBaseMinor, d.AmountBaseCurrency, d.AmountBaseRateDate)
				}
			}
		})
	}
}

func TestAClosedDealKeepsItsFrozenFigureAndRateDayWhenTheRateSheetMoves(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	e.Deals.SetClock(func() time.Time { return fxTestNow })
	rateDay := fxTestNow.Truncate(24*time.Hour).AddDate(0, 0, -5)
	closeDay := fxTestNow.Truncate(24*time.Hour).AddDate(0, 0, -3)
	newDay := fxTestNow.Truncate(24 * time.Hour)
	if _, err := e.Deals.SetFxRate(e.Admin(), deals.SetFxRateInput{FromCurrency: "JPY", Rate: "0.006", EffectiveDate: rateDay}); err != nil {
		t.Fatal(err)
	}
	pipeline, open, won := DealFixture(t, e)
	seed := func(name string) ids.DealID {
		d, err := e.Deals.CreateDeal(e.Admin(), deals.CreateDealInput{
			Source: "manual", Name: name, PipelineID: pipeline, StageID: open,
			AmountMinor: new(int64(150_000)), Currency: new("JPY"),
		})
		if err != nil {
			t.Fatal(err)
		}
		return ids.From[ids.DealKind](ids.UUID(d.Id))
	}
	closed, stillOpen := seed("Closed yen"), seed("Open yen")
	e.Deals.SetClock(func() time.Time { return closeDay.Add(12 * time.Hour) })
	if _, err := e.Deals.AdvanceDeal(e.Admin(), closed, deals.AdvanceDealInput{ToStageID: won, WonWithoutContractReason: WonByImport()}); err != nil {
		t.Fatal(err)
	}
	e.Deals.SetClock(func() time.Time { return fxTestNow })
	if _, err := e.Deals.SetFxRate(e.Admin(), deals.SetFxRateInput{FromCurrency: "JPY", Rate: "0.007", EffectiveDate: newDay}); err != nil {
		t.Fatal(err)
	}

	rows, _, err := e.Deals.ListDeals(e.Admin(), deals.ListDealsInput{PipelineID: &pipeline})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rows {
		want, day := int64(90_000), closeDay
		if ids.UUID(d.Id) == stillOpen.UUID {
			want, day = 105_000, newDay
		} else if ids.UUID(d.Id) != closed.UUID {
			continue
		}
		if d.AmountBaseMinor == nil || *d.AmountBaseMinor != want || d.AmountBaseRateDate == nil || !d.AmountBaseRateDate.Equal(day) {
			t.Errorf("%s: figure %v on %v (frozen %v %v), want %d on %s", d.Name, *d.AmountBaseMinor, d.AmountBaseRateDate, d.FxRateToBase, d.FxRateDate, want, day.Format(time.DateOnly))
		}
	}
}

// The export orders its matched deals through the list read, which now needs the
// installation's base currency even for a plain name sort.
func TestTheDealExportOrdersThroughTheRealList(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	e.Deals.SetClock(func() time.Time { return fxTestNow })
	pipeline := seedValueSortDeals(t, e, fxTestNow.Truncate(24*time.Hour), valueSortRates(), valueSortDeals)
	rows, _, err := e.Deals.ListDeals(e.Admin(), deals.ListDealsInput{PipelineID: &pipeline})
	if err != nil {
		t.Fatal(err)
	}
	matched := make([]ids.UUID, len(rows))
	names := map[ids.UUID]string{}
	for i, d := range rows {
		matched[i] = ids.UUID(d.Id)
		names[ids.UUID(d.Id)] = d.Name
	}
	for sort, want := range map[string][]string{
		"name":          {"Dinar", "Dong", "Euro thousand", "Franc without a rate", "Yen"},
		"-amount_minor": {"Dinar", "Dong", "Euro thousand", "Yen", "Franc without a rate"},
	} {
		ordered, err := recordexport.Ordered(e.Admin(), e.DB(), "deal", sort, matched)
		if err != nil {
			t.Fatalf("exporting deals sorted by %s: %v", sort, err)
		}
		var got []string
		for _, id := range ordered {
			got = append(got, names[id])
		}
		if !slices.Equal(got, want) {
			t.Errorf("sort=%s exported %v, want %v", sort, got, want)
		}
	}
}
