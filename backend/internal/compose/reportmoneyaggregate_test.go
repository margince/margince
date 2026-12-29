// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/moneytotal"
)

// Every aggregate the report engine offers says only what it can price over a
// converted amount. The functions come from the engine's own vocabulary, so one
// added later is held to the rule without anyone remembering to list it.
//
// A count is not money. Every other function has no answer for a group holding
// an amount that could not be priced. A sum alone reads an empty group as zero.
func TestEveryAggregateOverAConvertedAmountSaysOnlyWhatItCanPrice(t *testing.T) {
	const amount, coverage = "v.base", "v.unpriced"
	spec := reportSpec{
		measures:    map[string]string{"value": amount},
		sumCoverage: map[string]string{"value": coverage},
	}
	strictHead, _, found := strings.Cut(moneytotal.StrictBaseTotalSQL("", "sum("+coverage+")"), "ELSE")
	if !found {
		t.Fatal("the strict form has no ELSE arm, so the prefix below proves nothing")
	}

	for _, fn := range reportPlanVocabulary().Functions {
		_, sel, err := aggregateSelect(spec, reportAggregate{Fn: fn, Field: "value", As: "out"})
		if err != nil {
			t.Fatalf("%s over a converted amount: %v", fn, err)
		}
		switch fn {
		case aggFnCount:
			if strings.Contains(sel, coverage) {
				t.Errorf("count renders %q, want a count that reads no coverage", sel)
			}
		case aggFnSum:
			if want := moneytotal.IncompleteBaseTotalSQL("sum("+amount+")", "sum("+coverage+")"); !strings.HasPrefix(sel, want) {
				t.Errorf("sum renders %q, want the total that is whole or nothing %q", sel, want)
			}
		default:
			if !strings.HasPrefix(sel, strictHead) || !strings.Contains(sel, amount) {
				t.Errorf("%s renders %q, want the strict form over the amount", fn, sel)
			}
		}
	}
}

// A measure with no coverage is not a converted amount, and is aggregated as is.
func TestAnAggregateOverAnUncoveredMeasureIsLeftAsIs(t *testing.T) {
	spec := reportSpec{measures: map[string]string{"age": "v.age"}}
	if got := reportMoneyAggregateSQL(spec, reportAggregate{Fn: aggFnAvg, Field: "age"}, "v.age"); got != "avg(v.age)" {
		t.Errorf("an average over an uncovered measure renders %q, want avg(v.age)", got)
	}
}
