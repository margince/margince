// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"strings"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestDealFactStatesTheAmountAsAPersonReadsIt(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		minor    int64
		currency string
		want     string
	}{
		{4_800_000, "EUR", " 48000.00 EUR"},
		{4_800, "JPY", " 4800 JPY"},
	} {
		deal := deals.HomeDeal{Name: "Sensors", AmountMinor: &tc.minor, Currency: &tc.currency}
		summary := reviewDeal(deal, ids.NewV7(), time.Time{}, nil, nil).Summary
		if !strings.Contains(summary, tc.want) || strings.Contains(summary, "minor") {
			t.Errorf("%d %s reads %q, want %q", tc.minor, tc.currency, summary, tc.want)
		}
	}
}

// A stored mail keeps the quoted earlier mail and the sign-off; the deal fact
// must carry only what the sender wrote this time.
func TestDealFactReadsAMailWithoutItsQuotedHistoryOrSignOff(t *testing.T) {
	t.Parallel()
	reply := storedMail("Re: Demo", "Thursday 10:00 works for us.\n\nBest regards\nTom\n\nOn Tue, Anna Berg wrote:\n> Could we move the demo to Thursday?")
	summary := reviewDeal(deals.HomeDeal{}, ids.NewV7(), time.Time{}, []crmcontracts.Activity{reply}, nil).Summary
	if !strings.Contains(summary, "Thursday 10:00 works for us.") {
		t.Fatalf("the reply itself is missing: %q", summary)
	}
	for _, repeated := range []string{"Could we move the demo", "Best regards"} {
		if strings.Contains(summary, repeated) {
			t.Errorf("the deal fact repeats %q: %q", repeated, summary)
		}
	}
}

func TestDealFactLeavesOutTheTextOfAMailThatHasItsOwnFact(t *testing.T) {
	t.Parallel()
	offer := storedMail("Pricing options", "Happy to walk you through the pricing options.")
	own := map[string]bool{offer.Id.String(): true}
	summary := reviewDeal(deals.HomeDeal{}, ids.NewV7(), time.Time{}, []crmcontracts.Activity{offer}, own).Summary
	if strings.Contains(summary, "Happy to walk you") || !strings.Contains(summary, offer.Id.String()) {
		t.Fatalf("a mail with its own fact must keep its line and lose its text: %q", summary)
	}
	if summary := reviewDeal(deals.HomeDeal{}, ids.NewV7(), time.Time{}, []crmcontracts.Activity{offer}, nil).Summary; !strings.Contains(summary, "Happy to walk you") {
		t.Fatalf("a mail without its own fact lost its text: %q", summary)
	}
}

// storedMail is an email activity as the deal list returns it, with the
// preview composed by the activities projection.
func storedMail(subject, body string) crmcontracts.Activity {
	direction := crmcontracts.ActivityDirectionOutbound
	a := crmcontracts.Activity{
		Id: openapi_types.UUID(ids.NewV7()), Kind: crmcontracts.ActivityKindEmail, Direction: &direction,
		Subject: &subject, Body: &body,
	}
	a.EmailSummary = activities.RowEmailSummary(a)
	return a
}
