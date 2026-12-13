// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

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
