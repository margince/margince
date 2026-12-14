// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"testing"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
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
	byName := map[string]crmcontracts.Deal{}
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
			perms := activityLifecyclePerms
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
