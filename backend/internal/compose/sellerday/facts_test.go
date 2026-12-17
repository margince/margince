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
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestDealFactStatesTheAmountInMajorUnits(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		minor    int64
		currency string
		want     string
	}{
		{4_800_000, "EUR", " 48000.00 EUR"},
		{4_800, "JPY", " 4800 JPY"},
		{480_000_000, "VND", " 480000000 VND"},
	} {
		deal := deals.HomeDeal{Name: "Sensors", AmountMinor: &tc.minor, Currency: &tc.currency}
		summary := factText(reviewDeal(deal, ids.NewV7(), time.Time{}, nil, nil, nil))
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
	summary := factText(reviewDeal(deals.HomeDeal{}, ids.NewV7(), time.Time{}, []crmcontracts.Activity{reply}, nil, nil))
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
	summary := factText(reviewDeal(deals.HomeDeal{}, ids.NewV7(), time.Time{}, []crmcontracts.Activity{offer}, nil, own))
	if strings.Contains(summary, "Happy to walk you") || !strings.Contains(summary, offer.Id.String()) {
		t.Fatalf("a mail with its own fact must keep its line and lose its text: %q", summary)
	}
	if summary := factText(reviewDeal(deals.HomeDeal{}, ids.NewV7(), time.Time{}, []crmcontracts.Activity{offer}, nil, nil)); !strings.Contains(summary, "Happy to walk you") {
		t.Fatalf("a mail without its own fact lost its text: %q", summary)
	}
}

// The goal tells the model the clock is local, so every time it reads is too.
func TestReviewFactsStateTimesOnTheReadersClock(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 1, 5, 8, 0, 0, 0, time.FixedZone("IST", 5*3600+1800))
	call := time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC)
	mail := storedMail("Agenda", "Agenda attached.")
	mail.OccurredAt = call
	deal := factText(reviewDeal(deals.HomeDeal{}, ids.NewV7(), now, []crmcontracts.Activity{mail}, nil, nil))
	lead := reviewLead(contacts.HomeLead{Name: "Ana", LastInboundAt: &call}, ids.NewV7(), now, "").Summary
	for name, summary := range map[string]string{"deal": deal, "lead": lead} {
		if !strings.Contains(summary, "2026-01-05T14:30:00+05:30") || strings.Contains(summary, "09:00:00Z") {
			t.Errorf("the %s fact states %q, want 14:30 on the reader's clock", name, summary)
		}
	}
}

func TestATouchTheReaderWroteSaysYou(t *testing.T) {
	t.Parallel()
	name := "Admin"
	mail := storedMail("Agenda", "Agenda attached.")
	mail.Voice = &crmcontracts.ActivityVoice{Author: &crmcontracts.ActivityAuthor{
		Kind: crmcontracts.ActivityAuthorKindColleague, DisplayName: &name, IsReader: true,
	}}
	summary := factText(reviewDeal(deals.HomeDeal{}, ids.NewV7(), time.Time{}, []crmcontracts.Activity{mail}, nil, nil))
	if !strings.Contains(summary, " by you ") || strings.Contains(summary, "Admin") {
		t.Fatalf("the reader's own mail reads %q, want it written by you", summary)
	}
}

func TestALeadWithNoMessagesSaysSoInsteadOfPrintingEmptyFields(t *testing.T) {
	t.Parallel()
	summary := reviewLead(contacts.HomeLead{Name: "Ana", Source: "manual"}, ids.NewV7(), time.Time{}, "").Summary
	if !strings.Contains(summary, "no messages yet") || strings.Contains(summary, "inbound") || strings.Contains(summary, "outbound") {
		t.Fatalf("a lead with no messages reads %q", summary)
	}
}

// A cut that leaves no mark reads as a mail that ends mid-sentence; the ask in
// its closing lines must survive the cut.
func TestALongMailIsCutVisiblyAndKeepsItsClosing(t *testing.T) {
	t.Parallel()
	long := storedMail("Scope", strings.Repeat("We reviewed the scope in detail. ", 30)+"Can you send the revised offer by Friday?")
	summary := factText(reviewDeal(deals.HomeDeal{}, ids.NewV7(), time.Time{}, []crmcontracts.Activity{long}, nil, nil))
	if !strings.Contains(summary, "…") || !strings.Contains(summary, "revised offer by Friday?") {
		t.Fatalf("the long mail reads %q", summary)
	}
}

func TestADismissalReachesTheReviewerInWordsAndOnlyWithAReason(t *testing.T) {
	t.Parallel()
	if got := DismissedNote("too_early"); got != "; reader dismissed the previous suggestion: it was too early" {
		t.Errorf("DismissedNote(too_early) = %q", got)
	}
	if got := DismissedNote(""); got != "" {
		t.Errorf("a set-aside with no current reason wrote %q", got)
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
