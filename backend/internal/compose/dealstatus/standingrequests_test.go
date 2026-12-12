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

func requestSourceOf(kind, who, words string) activities.RequestSource {
	return activities.RequestSource{Kind: kind, Correspondent: who, Words: words}
}

func TestAMailAndACallOfOneBuyerAskingForACallAreOneRequestAndTheNewerDecides(t *testing.T) {
	mail, call := ids.NewV7(), ids.NewV7()
	base := time.Date(2026, 9, 14, 8, 0, 0, 0, time.UTC)
	x := standingExtras{sources: map[ids.UUID]activities.RequestSource{
		mail: requestSourceOf("email", "mira@brindle.test", "Please call me before 11:00"),
		call: requestSourceOf("call", "mira@brindle.test", "Bitte rufen Sie mich an"),
	}}
	kept, open := mergeSameRequest([]obligation{requestAt(mail, base), requestAt(call, base.Add(time.Hour))}, 2, x)
	if len(kept) != 1 || kept[0].id != call || open != 1 {
		t.Fatalf("kept %+v with %d open, want the newer call alone", kept, open)
	}
	if len(kept[0].folded) != 1 || kept[0].folded[0] != mail {
		t.Errorf("folded %v, want the mail", kept[0].folded)
	}
}

func TestTwoCallAsksOfOneChannelStayTwoRequests(t *testing.T) {
	first, second := ids.NewV7(), ids.NewV7()
	base := time.Date(2026, 9, 14, 8, 0, 0, 0, time.UTC)
	x := standingExtras{sources: map[ids.UUID]activities.RequestSource{
		first:  requestSourceOf("email", "mira@brindle.test", "Please call me about the invoice"),
		second: requestSourceOf("email", "mira@brindle.test", "Please call me about the site visit"),
	}}
	kept, open := mergeSameRequest([]obligation{requestAt(first, base), requestAt(second, base.Add(time.Hour))}, 2, x)
	if len(kept) != 2 || open != 2 {
		t.Fatalf("kept %d with %d open, want both: two asks of one channel are two things", len(kept), open)
	}
}

func TestACallAskOfAnotherBuyerIsNotTheSameRequest(t *testing.T) {
	mail, call := ids.NewV7(), ids.NewV7()
	base := time.Date(2026, 9, 14, 8, 0, 0, 0, time.UTC)
	x := standingExtras{sources: map[ids.UUID]activities.RequestSource{
		mail: requestSourceOf("email", "mira@brindle.test", "Please call me"),
		call: requestSourceOf("call", "joren@castell.test", "Please call me"),
	}}
	if kept, _ := mergeSameRequest([]obligation{requestAt(mail, base), requestAt(call, base)}, 2, x); len(kept) != 2 {
		t.Fatalf("kept %d, want both: two buyers asked", len(kept))
	}
}

func TestAQuoteAndAContractStayTwoRequests(t *testing.T) {
	quote, contract := ids.NewV7(), ids.NewV7()
	base := time.Date(2026, 9, 14, 8, 0, 0, 0, time.UTC)
	x := standingExtras{sources: map[ids.UUID]activities.RequestSource{
		quote:    requestSourceOf("email", "mira@brindle.test", "Could you send me the quote?"),
		contract: requestSourceOf("call", "mira@brindle.test", "Please also send the contract by 16:00."),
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
