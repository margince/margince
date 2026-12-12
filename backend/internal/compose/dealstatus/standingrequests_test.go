// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/signals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func requestAt(id ids.UUID, at time.Time) obligation {
	return obligation{kind: SourceRequest, id: id, owner: OwnerBuyer, at: &at, request: true}
}

func TestTwoCallAsksAreOneRequestAndTheNewerSourceDecides(t *testing.T) {
	older, newer := ids.NewV7(), ids.NewV7()
	base := time.Date(2026, 9, 14, 8, 0, 0, 0, time.UTC)
	x := standingExtras{sources: map[ids.UUID]activities.RequestSource{
		older: {Words: "Please call me before 11:00"}, newer: {Words: "Bitte rufen Sie mich an"},
	}}
	list := []obligation{requestAt(older, base), requestAt(newer, base.Add(time.Hour))}
	kept, open := mergeSameRequest(list, 2, x)
	if len(kept) != 1 || kept[0].id != newer || open != 1 {
		t.Fatalf("kept %+v with %d open, want the newer call ask alone", kept, open)
	}
	if len(kept[0].folded) != 1 || kept[0].folded[0] != older {
		t.Errorf("folded %v, want the older ask", kept[0].folded)
	}
}

func TestAQuoteAndAContractStayTwoRequests(t *testing.T) {
	quote, contract := ids.NewV7(), ids.NewV7()
	base := time.Date(2026, 9, 14, 8, 0, 0, 0, time.UTC)
	x := standingExtras{sources: map[ids.UUID]activities.RequestSource{
		quote: {Words: "Could you send me the quote?"}, contract: {Words: "Please also send the contract by 16:00."},
	}}
	kept, open := mergeSameRequest([]obligation{requestAt(quote, base), requestAt(contract, base)}, 2, x)
	if len(kept) != 2 || open != 2 {
		t.Fatalf("kept %d with %d open, want both: they ask for different things", len(kept), open)
	}
}

func TestReadinessIsContradictedOnlyByALaterSignal(t *testing.T) {
	found := time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC)
	pieces := []signals.Readiness{{At: found}}
	before, after := found.Add(-time.Hour), found.Add(time.Hour)
	cases := []struct {
		name string
		at   *time.Time
		want bool
	}{{"no signal", nil, false}, {"an older signal", &before, false}, {"a later signal", &after, true}}
	for _, c := range cases {
		if got := readinessContradicted(standingExtras{contradictedAt: c.at}, pieces); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	if readinessContradicted(standingExtras{contradictedAt: &after}, nil) {
		t.Error("a deal with no readiness has nothing to contradict")
	}
}

func TestSortOrdersByStateThenDueThenDealID(t *testing.T) {
	due := time.Date(2026, 9, 14, 11, 0, 0, 0, time.UTC)
	later := due.Add(time.Hour)
	a, b, c := ids.UUID{1}, ids.UUID{2}, ids.UUID{3}
	list := []Standing{
		{DealID: c, State: StateWaiting},
		{DealID: b, State: StateActNow, DueAt: &later},
		{DealID: a, State: StateActNow, DueAt: &due},
		{DealID: a, State: StateWaiting},
	}
	Sort(list)
	want := []ids.UUID{a, b, a, c}
	for i, s := range list {
		if s.DealID != want[i] {
			t.Fatalf("position %d is %v, want %v", i, s.DealID, want[i])
		}
	}
}
