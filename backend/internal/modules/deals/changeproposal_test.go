// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"encoding/json"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestADealChangeProposalNeedsWhatItsAcceptWrites(t *testing.T) {
	deal, stage := ids.NewV7(), ids.NewV7()
	amount := int64(1200)
	negative := int64(-1)
	for name, test := range map[string]struct {
		in DealChangeProposal
		ok bool
	}{
		"amount":          {DealChangeProposal{DealID: deal, Change: DealChangeAmount, AmountMinor: &amount}, true},
		"stage":           {DealChangeProposal{DealID: deal, Change: DealChangeStage, ToStageID: &stage}, true},
		"amount missing":  {DealChangeProposal{DealID: deal, Change: DealChangeAmount}, false},
		"amount negative": {DealChangeProposal{DealID: deal, Change: DealChangeAmount, AmountMinor: &negative}, false},
		"stage missing":   {DealChangeProposal{DealID: deal, Change: DealChangeStage}, false},
		"no deal":         {DealChangeProposal{Change: DealChangeAmount, AmountMinor: &amount}, false},
		"unknown change":  {DealChangeProposal{DealID: deal, Change: "owner"}, false},
	} {
		raw, err := json.Marshal(test.in)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := UnmarshalDealChangeProposal(raw); (err == nil) != test.ok {
			t.Errorf("%s: err=%v, want ok=%t", name, err, test.ok)
		}
	}
	if _, err := UnmarshalDealChangeProposal([]byte(`{`)); err == nil {
		t.Error("an unreadable payload was accepted")
	}
}

func TestADealChangeIdentityNamesTheValueAskedFor(t *testing.T) {
	deal, stage := ids.NewV7(), ids.NewV7()
	amount := int64(1200)
	got := DealChangeProposal{DealID: deal, Change: DealChangeAmount, AmountMinor: &amount}.Identity()
	if got["amount_minor"] != "1200" || got["deal_id"] != deal.String() || got["to_stage_id"] != nil {
		t.Fatalf("identity=%v", got)
	}
	got = DealChangeProposal{DealID: deal, Change: DealChangeStage, ToStageID: &stage}.Identity()
	if got["to_stage_id"] != stage.String() || got["amount_minor"] != nil {
		t.Fatalf("identity=%v", got)
	}
}
