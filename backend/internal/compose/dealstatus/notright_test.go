// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestTheSameAdviceKeepsItsNameWhenOnlyItsTimesMove(t *testing.T) {
	t.Parallel()
	request := ids.UUID{1}
	soon, later := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC), time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	first := RecommendationID(Shown{State: StateActNow, Source: Source{Kind: SourceRequest, ActivityID: request}, DueAt: &soon}, nil)
	again := RecommendationID(Shown{State: StateActNow, Source: Source{Kind: SourceRequest, ActivityID: request}, DueAt: &later}, nil)
	if first == "" || first != again {
		t.Fatalf("a due time that moved renamed the advice: %q then %q", first, again)
	}
}

func TestNewEvidenceGivesTheAdviceANewName(t *testing.T) {
	t.Parallel()
	state := Shown{State: StateSuggested, Source: Source{Kind: SourceReadiness, ActivityID: ids.UUID{1}}}
	one := RecommendationID(state, []ids.UUID{{1}, {2}})
	more := RecommendationID(state, []ids.UUID{{1}, {2}, {3}})
	other := RecommendationID(Shown{State: StateActNow, Source: Source{Kind: SourceRequest, ActivityID: ids.UUID{9}}}, nil)
	if one == more || one == other {
		t.Fatalf("new evidence or a new request kept the old name: %q %q %q", one, more, other)
	}
	if again := RecommendationID(state, []ids.UUID{{2}, {1}}); again != one {
		t.Fatalf("the order of the pieces renamed the advice")
	}
}

func TestAStateThatGivesNoAdviceHasNoName(t *testing.T) {
	t.Parallel()
	for _, state := range []State{StateWaiting, StateScheduled} {
		if id := RecommendationID(Shown{State: state}, nil); id != "" {
			t.Errorf("%s names advice %q", state, id)
		}
	}
}

func TestOnlyTheFourReasonsAreValid(t *testing.T) {
	t.Parallel()
	for _, reason := range NotRightReasons {
		if !ValidNotRightReason(reason) {
			t.Errorf("%q is refused", reason)
		}
	}
	for _, reason := range []string{"", "other", "WRONG_CONTACT"} {
		if ValidNotRightReason(reason) {
			t.Errorf("%q is accepted", reason)
		}
	}
}

func TestASofterSignalLiftsAWaitingDealButNeverAboveAnExplicitRequest(t *testing.T) {
	t.Parallel()
	loc := time.UTC
	now := time.Date(2026, 12, 14, 9, 0, 0, 0, loc)
	event := now.Add(-48 * time.Hour)
	id := func(n byte) ids.UUID { return ids.UUID{n} }
	entries := []HomeEntry{
		{DealID: id(1), Shown: Shown{State: StateWaiting, EventAt: &event}},
		{DealID: id(2), Shown: Shown{State: StateWaiting, EventAt: &event}, Soft: 0.1},
		{DealID: id(3), Shown: Shown{State: StateActNow, DueAt: &now}},
	}
	OrderHome(entries, now, loc)
	got := []byte{entries[0].DealID[0], entries[1].DealID[0], entries[2].DealID[0]}
	if string(got) != string([]byte{3, 2, 1}) {
		t.Fatalf("order = %v, want the request first, then the softer signal, then the rest", got)
	}
}
