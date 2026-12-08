// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func seatOf(last byte, role string) DealStakeholder {
	var id ids.UUID
	id[15] = last
	return DealStakeholder{ContactID: id, Role: role}
}

func TestTheMainContactIsTheBestRankedRole(t *testing.T) {
	t.Parallel()
	committee := []DealStakeholder{seatOf(1, "blocker"), seatOf(2, "economic_buyer"), seatOf(3, "champion"), seatOf(4, "")}
	if got := pickMainContact(committee); got.ContactID != committee[2].ContactID {
		t.Fatalf("main contact = %v, want the champion", got)
	}
}

func TestASeatWithoutARoleRanksAfterEveryNamedRole(t *testing.T) {
	t.Parallel()
	committee := []DealStakeholder{seatOf(1, ""), seatOf(2, "blocker"), seatOf(3, "a_role_nobody_listed")}
	if got := pickMainContact(committee); got.Role != "blocker" {
		t.Fatalf("main contact role = %q, want blocker", got.Role)
	}
}

func TestTiedRolesPickTheLowestContactIDSoTheBoardIsStable(t *testing.T) {
	t.Parallel()
	committee := []DealStakeholder{seatOf(9, "champion"), seatOf(4, "champion"), seatOf(7, "champion")}
	if got := pickMainContact(committee); got.ContactID != committee[1].ContactID {
		t.Fatalf("main contact = %v, want the lowest id", got.ContactID)
	}
}

func TestAContactHoldingTwoRolesCountsAsOnePerson(t *testing.T) {
	t.Parallel()
	committee := []DealStakeholder{seatOf(1, "champion"), seatOf(1, "economic_buyer"), seatOf(2, "user")}
	if got := distinctContacts(committee); got != 2 {
		t.Fatalf("distinct contacts = %d, want 2", got)
	}
}
