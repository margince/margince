// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package maileval

import (
	"errors"
	"math"
	"slices"
	"testing"
)

func TestOwnerRouteSelectsOneIndependentReview(t *testing.T) {
	negative := OwnerVote{Work: "no", Protection: "no", Action: "no"}
	work := OwnerVote{Work: "yes", Protection: "no", Action: "no"}
	candidate := OwnerVote{Work: "yes", Protection: "no", Action: "yes"}
	protected := OwnerVote{Work: "yes", Protection: "yes", Action: "no"}
	personal := OwnerVote{Work: "no", Protection: "yes", Action: "no", Topic: "personal"}
	uncertain := OwnerVote{Work: "no", Protection: labelAbstain, Action: "no"}
	for _, tc := range []struct {
		name, role string
		flags      Signals
		first      OwnerVote
		wantStage  OwnerStage
		second     OwnerVote
		want       Ranking
	}{
		{"ordinary decision", "direct", Signals{}, negative, "", OwnerVote{}, Ranking{"no", "no", "no"}},
		{"list request", "list", Signals{}, candidate, "", OwnerVote{}, Ranking{"no", "no", "no"}},
		{"verified broadcast", "list", Signals{"authenticated": true}, candidate, "", OwnerVote{}, Ranking{"no", "no", "no"}},
		{"verified list correspondence", "list", Signals{"authenticated": true, "reply": true}, candidate, "", OwnerVote{}, Ranking{"yes", "no", "no"}},
		{"list document", "list", Signals{"authenticated": true, "document": true}, candidate, "", OwnerVote{}, Ranking{"yes", "no", "no"}},
		{"newsletter with a document", "list", Signals{"authenticated": true, "document": true, "marketing": true}, candidate, "", OwnerVote{}, Ranking{"no", "no", "no"}},
		{"machine list", "list", Signals{"authenticated": true, "auto": true}, candidate, "", OwnerVote{}, Ranking{"no", "no", "no"}},
		{"request retracted", "direct", Signals{}, candidate, ReviewStage, negative, Ranking{"no", "no", "no"}},
		{"uncertain action", "direct", Signals{}, OwnerVote{Work: "yes", Protection: "no", Action: labelAbstain}, ReviewStage, candidate, Ranking{"yes", "no", "yes"}},
		{"copy cannot owe work", "copy", Signals{}, candidate, ReviewStage, candidate, Ranking{"yes", "no", "no"}},
		{"service notice", "direct", Signals{"service": true, "auto": true}, work, ReviewStage, negative, Ranking{"no", "no", "no"}},
		{"personal reply", "author", Signals{"sent": true, "thread": true, "reply": true}, negative, StrongStage, personal, Ranking{"no", "yes", "no"}},
		{"calendar uncertainty", "direct", Signals{"calendar": true}, uncertain, ContextStage, personal, Ranking{"no", "yes", "no"}},
		{"calendar invitation", "direct", Signals{"calendar": true}, work, "", OwnerVote{}, Ranking{"no", "no", "no"}},
		{"forwarded document", "direct", Signals{"reply": true, "document": true, "forward": true}, negative, ContextStage, candidate, Ranking{"yes", "no", "no"}},
		{"clear protected work", "direct", Signals{"reply": true, "document": true}, protected, "", OwnerVote{}, Ranking{"yes", "yes", "no"}},
		{"sensitive material", "unknown", Signals{"authenticated": true}, negative, ContextStage, personal, Ranking{"no", "yes", "no"}},
		{"masked role on advert", "unknown", Signals{"authenticated": true, "marketing": true}, negative, "", OwnerVote{}, Ranking{"no", "no", "no"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := OwnerEvidence{Readable: true, Role: tc.role, Direction: labelInbound, Flags: tc.flags}
			var asked []OwnerStage
			result, err := RouteOwnerMail(e, false, func(stage OwnerStage) (OwnerVote, error) {
				asked = append(asked, stage)
				if stage == DecisionStage {
					return tc.first, nil
				}
				return tc.second, nil
			})
			want := []OwnerStage{DecisionStage}
			if tc.wantStage != "" {
				want = append(want, tc.wantStage)
			}
			if err != nil || !slices.Equal(asked, want) || result != tc.want {
				t.Fatalf("stages %v ranking %v err %v, want %v %v", asked, result, err, want, tc.want)
			}
		})
	}
}

func TestOwnerRouteKeepsAccessAndAssignmentIndependent(t *testing.T) {
	e := OwnerEvidence{Role: "direct", Direction: labelInbound, Flags: Signals{"confidential": true}}
	got, err := RouteOwnerMail(e, false, nil)
	if err != nil || got != (Ranking{labelAbstain, labelYes, labelAbstain}) {
		t.Fatalf("unreadable mail: %v %v", got, err)
	}
	e.Readable = true
	got, err = RouteOwnerMail(e, true, func(stage OwnerStage) (OwnerVote, error) {
		if stage != ContextStage {
			t.Fatalf("disputed direction requested %s", stage)
		}
		return OwnerVote{Work: "yes", Protection: "no", Action: "yes", Topic: "assignment"}, nil
	})
	if err != nil || got != (Ranking{"yes", "yes", labelAbstain}) {
		t.Fatalf("context supplied an assignment or lost protection: %v %v", got, err)
	}
	e.LocalWork, e.LocalAssignment = true, true
	got, err = RouteOwnerMail(e, false, func(stage OwnerStage) (OwnerVote, error) {
		if stage != DecisionStage {
			t.Fatalf("independent assignment triggered %s", stage)
		}
		return OwnerVote{Work: "no", Protection: "no", Action: "no"}, nil
	})
	if err != nil || got != (Ranking{"yes", "yes", "yes"}) {
		t.Fatalf("lost assignment: %v %v", got, err)
	}
}

func TestOwnerRouteStopsOnInvalidOrFailedVotes(t *testing.T) {
	e := OwnerEvidence{Readable: true, Role: "direct", Direction: labelInbound, Flags: Signals{}}
	declined := errors.New("review unavailable")
	for _, stage := range []OwnerStage{DecisionStage, ReviewStage} {
		for _, failure := range []error{nil, declined} {
			got, err := RouteOwnerMail(e, false, func(s OwnerStage) (OwnerVote, error) {
				if stage == s {
					return OwnerVote{}, failure
				}
				return OwnerVote{Work: "yes", Protection: "no", Action: "yes"}, nil
			})
			if err == nil || failure != nil && !errors.Is(err, failure) || got != (Ranking{}) {
				t.Fatalf("accepted missing %s vote: %v %v", stage, got, err)
			}
		}
	}
}

func TestOwnerReplayChargesRetriesAcrossMessages(t *testing.T) {
	local := OwnerEvidence{Readable: true, Role: "direct", Direction: labelInbound, Flags: Signals{}}
	request := &OwnerVote{Work: "yes", Protection: "no", Action: "yes"}
	receipt := &OwnerVote{Work: "no", Protection: "no", Action: "no"}
	two, three, five := int64(2), int64(3), int64(5)
	sample := RouteSample{RetainedMicros: 49, Rows: []RouteRecord{
		{Local: local, Calls: map[OwnerStage]RecordedCall{
			DecisionStage: {request, []Attempt{{&two}}},
			ReviewStage:   {receipt, []Attempt{{&three}, {&five}}},
		}},
		{Local: local, Calls: map[OwnerStage]RecordedCall{
			DecisionStage: {receipt, []Attempt{{&two}}},
			StrongStage:   {request, []Attempt{{&five}}},
		}},
	}}
	got, err := ReplayOwnerRoutes(sample)
	if err != nil || got.Attempts != 4 || got.ExtraMicros != 12 || got.ExtraLimitMicros != 12 || got.TotalMicros != 61 ||
		len(got.Routes) != 2 || !slices.Equal(got.Routes[0], []OwnerStage{DecisionStage, ReviewStage}) ||
		!slices.Equal(got.Routes[1], []OwnerStage{DecisionStage}) || len(got.Rankings) != 2 ||
		got.Rankings[0] != (Ranking{"no", "no", "no"}) || got.Rankings[1] != got.Rankings[0] {
		t.Fatalf("unexpected replay: %+v %v", got, err)
	}
	for _, base := range []int64{0, -1, 25, 47, math.MaxInt64} {
		sample.RetainedMicros = base
		if result, err := ReplayOwnerRoutes(sample); err == nil || len(result.Rankings) > 0 {
			t.Fatalf("returned partial or unaffordable ranking for %d: %+v", base, result)
		}
	}
}

func TestOwnerReplayRequiresEvidenceAndCompleteCharges(t *testing.T) {
	local := OwnerEvidence{Readable: true, Role: "direct", Direction: labelInbound, Flags: Signals{}}
	request := &OwnerVote{Work: "yes", Protection: "no", Action: "yes"}
	one, refund, huge := int64(1), int64(-1), int64(math.MaxInt64)
	decision := RecordedCall{request, []Attempt{{&one}}}
	preloaded := local
	preloaded.Strong = request
	blocked := local
	blocked.Readable = false
	for _, row := range []RouteRecord{
		{Local: local},
		{Local: local, Calls: map[OwnerStage]RecordedCall{DecisionStage: decision, ReviewStage: decision, "invalid": decision}},
		{Local: preloaded, Calls: map[OwnerStage]RecordedCall{DecisionStage: decision, ReviewStage: decision}},
		{Local: blocked, Calls: map[OwnerStage]RecordedCall{DecisionStage: decision}},
		{Local: local, DirectionDisputed: true, Calls: map[OwnerStage]RecordedCall{DecisionStage: decision}},
		{Local: local, Calls: map[OwnerStage]RecordedCall{DecisionStage: decision}},
		{Local: local, Calls: map[OwnerStage]RecordedCall{DecisionStage: decision, ReviewStage: {nil, []Attempt{{&one}}}}},
		{Local: local, Calls: map[OwnerStage]RecordedCall{DecisionStage: decision, ReviewStage: {request, nil}}},
		{Local: local, Calls: map[OwnerStage]RecordedCall{DecisionStage: decision, ReviewStage: {request, []Attempt{{nil}, {&one}}}}},
		{Local: local, Calls: map[OwnerStage]RecordedCall{DecisionStage: decision, ReviewStage: {request, []Attempt{{&refund}}}}},
		{Local: local, Calls: map[OwnerStage]RecordedCall{DecisionStage: decision, ReviewStage: {request, []Attempt{{&huge}}}}},
	} {
		if _, err := ReplayOwnerRoutes(RouteSample{RetainedMicros: 10, Rows: []RouteRecord{row}}); err == nil {
			t.Fatalf("accepted invalid record: %+v", row)
		}
	}
}

func TestPartialMailSkipsOnlyReviewsThatCannotSettleWork(t *testing.T) {
	for _, tc := range []struct {
		name, role, direction          string
		flags                          Signals
		disputed, partial, local, skip bool
	}{
		{"unattributed calendar", "unknown", "inbound", Signals{"calendar": true}, true, true, false, true},
		{"list", "list", "inbound", Signals{}, false, true, false, true},
		{"bulk", "direct", "inbound", Signals{"bulk": true}, false, true, false, true},
		{"complete list", "list", "inbound", Signals{}, false, false, false, false},
		{"complete calendar", "unknown", "inbound", Signals{"calendar": true}, true, false, false, false},
		{"local work", "unknown", "inbound", Signals{"calendar": true}, true, true, true, false},
		{"participant", "direct", "inbound", Signals{"calendar": true}, true, true, false, false},
		{"reply", "unknown", "inbound", Signals{"calendar": true, "reply": true}, true, true, false, false},
		{"sent", "unknown", "outbound", Signals{"calendar": true, "sent": true}, true, true, false, false},
		{"document", "unknown", "inbound", Signals{"calendar": true, "document": true}, true, true, false, false},
		{"ordinary", "unknown", "inbound", Signals{}, false, true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := OwnerEvidence{Readable: true, Direction: tc.direction, Role: tc.role, Flags: tc.flags, Partial: tc.partial, LocalWork: tc.local}
			called := errors.New("dispatched")
			got, err := SelectOwnerMail(e, tc.disputed, func(OwnerStage, OwnerStage) (OwnerVote, error) { return OwnerVote{}, called })
			if !tc.skip {
				if !errors.Is(err, called) {
					t.Fatalf("expected dispatch, got %v", err)
				}
				return
			}
			if err != nil || got != (Ranking{Work: "no", Protection: labelAbstain, ActionCandidate: "no"}) {
				t.Fatalf("got %+v, %v", got, err)
			}
			for _, topic := range []string{"business", "personal", "legal", "assignment"} {
				e.Partial = false
				reviewed, err := SelectOwnerMail(e, tc.disputed, func(OwnerStage, OwnerStage) (OwnerVote, error) {
					return OwnerVote{Work: "yes", Action: "yes", Protection: "no", Topic: topic}, nil
				})
				if err != nil || reviewed.Work != got.Work || reviewed.ActionCandidate != got.ActionCandidate {
					t.Fatalf("%s review changed work or action: %+v, %v", topic, reviewed, err)
				}
			}
		})
	}
}

func TestPartialCalendarPreservesProtectionWithoutReview(t *testing.T) {
	e := OwnerEvidence{Readable: true, Partial: true, Role: labelUnknown, Direction: labelInbound, Flags: Signals{"calendar": true, "security": true}}
	got, err := SelectOwnerMail(e, true, nil)
	if err != nil || got.Protection != labelYes || got.Work != "no" || got.ActionCandidate != "no" {
		t.Fatalf("protected calendar: %+v, %v", got, err)
	}
}
