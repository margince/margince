// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homeadvice

import (
	"slices"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/events"
)

// censusOf lists the catalog types on the streams cg:home-advice reads.
func censusOf(t *testing.T, catalog []string, route func(string) (string, error)) []string {
	t.Helper()
	var streams []string
	for _, g := range events.Groups() {
		if g.Name == "cg:home-advice" {
			streams = g.Streams
		}
	}
	if len(streams) == 0 {
		t.Fatal("no cg:home-advice group, so nothing rewrites a deal's sentence")
	}
	var out []string
	for _, eventType := range catalog {
		stream, err := route(eventType)
		if err != nil {
			t.Fatalf("routing %s: %v", eventType, err)
		}
		if slices.Contains(streams, stream) {
			out = append(out, eventType)
		}
	}
	return out
}

func undecided(census []string) []string {
	var out []string
	for _, eventType := range census {
		if _, ok := DecisionOf(eventType); !ok {
			out = append(out, eventType)
		}
	}
	return out
}

func TestEveryDealAndActivityEventHasASentenceDecision(t *testing.T) {
	census := censusOf(t, events.Types(), events.StreamFor)
	if len(census) < 60 {
		t.Fatalf("the census found %d deal and activity types; the catalog holds more, so the filter is wrong", len(census))
	}
	for _, eventType := range undecided(census) {
		t.Errorf("%s rides a stream cg:home-advice reads, and the table has no decision for it: "+
			"say whether it can change what a deal's sentence is written from", eventType)
	}
	catalog := events.Types()
	for _, eventType := range Decided() {
		if !slices.Contains(catalog, eventType) {
			t.Errorf("the table decides %s, which is not a catalog type", eventType)
		}
		if decision, _ := DecisionOf(eventType); decision.Why == "" {
			t.Errorf("the table decides %s with no reason", eventType)
		}
	}
}

// A new type on the deal stream is caught, not read past.
func TestANewDealEventWithNoSentenceDecisionIsReported(t *testing.T) {
	withNewType := func(eventType string) (string, error) {
		if eventType == "deal.reopened" {
			return events.StreamFor("deal.updated")
		}
		return events.StreamFor(eventType)
	}
	census := censusOf(t, append(events.Types(), "deal.reopened"), withNewType)
	if got := undecided(census); !slices.Equal(got, []string{"deal.reopened"}) {
		t.Fatalf("undecided = %v, want the new type alone", got)
	}
}

// The sentence is written from the stored standing, so an event that cannot
// move the standing has no reason to queue a rewrite.
func TestOnlyEventsThatMoveTheStandingQueueARewrite(t *testing.T) {
	for _, eventType := range Decided() {
		decision, _ := DecisionOf(eventType)
		if decision.Rewrite && !events.DealStandingTypes.Has(eventType) && !alsoStands[eventType] {
			t.Errorf("%s queues a rewrite but is not in DealStandingTypes, so the standing the sentence reads does not move for it", eventType)
		}
	}
}

// alsoStands holds the counted types the deal standing consumer does not read
// but whose payloads the standing does. Each carries its reason.
var alsoStands = map[string]bool{
	"activity.marked_handled":       true, // a handled request is read by the standing's next recompute, which the rewrite runs first
	"activity.disposition_recorded": true, // the verdict is read by the standing's next recompute, which the rewrite runs first
	"activity.readiness_recorded":   true, // readiness is read by the standing's next recompute, which the rewrite runs first
}
