// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package provenance

import (
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestFollowUpSourceIDRoundTrips(t *testing.T) {
	deal, mail := ids.NewV7(), ids.NewV7()

	gotDeal, gotMail, ok := ParseFollowUpSourceID(FollowUpSourceID(deal, mail))
	if !ok || gotDeal != deal || gotMail != mail {
		t.Fatalf("round trip = %v %v %v, want %v %v", gotDeal, gotMail, ok, deal, mail)
	}
	for _, other := range []string{"", "approval-1", deal.String(), deal.String() + "/", "x/" + mail.String()} {
		if _, _, ok := ParseFollowUpSourceID(other); ok {
			t.Errorf("ParseFollowUpSourceID(%q) named a mail", other)
		}
	}
}
