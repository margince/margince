// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package assurance

import (
	"slices"
	"testing"
	"time"
)

// A deal whose mail was not read raises nothing and closes nothing: its open
// decision waits for a night that could read it.
func TestAnUnreadDealKeepsItsDecision(t *testing.T) {
	t.Parallel()
	unread := healthy()
	unread.Undecided = &Undecided{Held: true}
	coverage := []SourceCoverage{{Source: sourceMail, State: CoverageChecked}}

	pass := askEveryRule(at(time.April, 30), []Subject{unread}, DefaultConfig(), coverage)

	key := TypeDealUndecided + ":" + unread.DealID
	if slices.Contains(pass.seen, key) {
		t.Error("an unread deal was recorded as seen with a decision")
	}
	if !slices.Contains(pass.kept(), key) {
		t.Errorf("kept = %v, want %s so the clearing leaves it open", pass.kept(), key)
	}
}

// One deal holds one decision, whatever its reason turns out to be.
func TestADecisionKeepsOneKeyWhenItsReasonChanges(t *testing.T) {
	t.Parallel()
	s := healthy()
	var keys []string
	for _, reason := range []UndecidedReason{UndecidedExpiredOffer, UndecidedSilentCloseOff} {
		s.Undecided = &Undecided{Reason: reason, Days: 130}
		found := ask(t, TypeDealUndecided, at(time.April, 30), s, DefaultConfig())
		keys = append(keys, LogicalKey(*found))
	}
	if keys[0] != keys[1] {
		t.Errorf("keys = %v, want one key for both reasons", keys)
	}
}
