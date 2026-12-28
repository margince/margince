// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package salesprogress

import (
	"testing"

	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
)

func TestSaleTypeReadsWhatThePricedLinesSell(t *testing.T) {
	amount := int64(60_000)
	for name, c := range map[string]struct {
		amount *int64
		lines  lineKinds
		want   reportsapi.SalesProgressDealSaleType
	}{
		"all product":              {&amount, lineKinds{product: 60_000}, reportsapi.SalesProgressDealSaleTypeProduct},
		"all service":              {&amount, lineKinds{service: 60_000}, reportsapi.SalesProgressDealSaleTypeService},
		"both":                     {&amount, lineKinds{product: 30_000, service: 30_000}, reportsapi.SalesProgressDealSaleTypeProductAndService},
		"an unpriced remainder":    {&amount, lineKinds{product: 40_000}, reportsapi.SalesProgressDealSaleTypePartlyClassified},
		"a line of another kind":   {&amount, lineKinds{service: 50_000, other: 10_000}, reportsapi.SalesProgressDealSaleTypePartlyClassified},
		"no lines":                 {&amount, lineKinds{}, reportsapi.SalesProgressDealSaleTypeUnclassified},
		"only other kinds":         {&amount, lineKinds{other: 60_000}, reportsapi.SalesProgressDealSaleTypeUnclassified},
		"lines over the deal":      {&amount, lineKinds{product: 50_000, service: 20_000}, reportsapi.SalesProgressDealSaleTypeUnclassified},
		"a line in another money":  {&amount, lineKinds{product: 60_000, foreign: true}, reportsapi.SalesProgressDealSaleTypeUnclassified},
		"a deal without an amount": {nil, lineKinds{product: 60_000}, reportsapi.SalesProgressDealSaleTypeUnclassified},
	} {
		if got := saleType(c.amount, c.lines); got != c.want {
			t.Errorf("%s: saleType = %q, want %q", name, got, c.want)
		}
	}
}
