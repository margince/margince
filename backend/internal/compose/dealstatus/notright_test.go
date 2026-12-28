// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/buyerreadiness"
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

func TestEverySofterKindIsSoftAndOtherKindsAreNot(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"invoice_address_asked", "start_date_asked", "contract_terms_asked", "procurement_asked"} {
		if !buyerreadiness.Soft(kind) || !buyerreadiness.Valid(kind) {
			t.Errorf("%s must be a valid softer signal", kind)
		}
	}
	for _, kind := range []string{"budget_confirmed", "legal_cleared", "signing_copy_asked"} {
		if buyerreadiness.Soft(kind) {
			t.Errorf("%s is a statement that the way is clear, not a softer signal", kind)
		}
	}
}

func TestASofterSignalLiftsAWaitingDealButNeverAboveAnExplicitRequest(t *testing.T) {
	t.Parallel()
	loc := time.UTC
	now := time.Date(2026, 12, 14, 9, 0, 0, 0, loc)
	event := now.Add(-48 * time.Hour)
	entries := []HomeEntry{
		{Row: homeDeal(1), Shown: Shown{State: StateWaiting, EventAt: &event}},
		{Row: homeDeal(2), Shown: Shown{State: StateWaiting, EventAt: &event}, Soft: buyerreadiness.SoftSignalWeight},
		{Row: homeDeal(3), Shown: Shown{State: StateActNow, DueAt: &now}},
	}
	OrderHome(entries, now, loc)
	got := []byte{entries[0].Row.Id[0], entries[1].Row.Id[0], entries[2].Row.Id[0]}
	if string(got) != string([]byte{3, 2, 1}) {
		t.Fatalf("order = %v, want the request first, then the softer signal, then the rest", got)
	}
}
