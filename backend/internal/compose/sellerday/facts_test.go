// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"strings"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/dealstatus"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/model"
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
		summary := factText(reviewDeal(deal, ids.NewV7(), time.Time{}, nil, nil, nil, nil, time.UTC, time.UTC))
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
	summary := factText(reviewDeal(deals.HomeDeal{}, ids.NewV7(), time.Time{}, []crmcontracts.Activity{reply}, nil, nil, nil, time.UTC, time.UTC))
	if !strings.Contains(summary, "Thursday 10:00 works for us.") {
		t.Fatalf("the reply itself is missing: %q", summary)
	}
	for _, repeated := range []string{"Could we move the demo", "Best regards"} {
		if strings.Contains(summary, repeated) {
			t.Errorf("the deal fact repeats %q: %q", repeated, summary)
		}
	}
}

// A lead's unanswered request has a fact of its own too. It must stay the
// lead's buyer evidence, or that lead can never be read as a buyer.
func TestALeadsOpenRequestStaysItsBuyerEvidence(t *testing.T) {
	t.Parallel()
	const request = "Please quote twelve level sensors."
	mail := touchAt(crmcontracts.ActivityKindEmail, crmcontracts.ActivityDirectionInbound, time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC), request)
	id := ids.UUID(mail.Id)
	lead := homereview.Fact{ID: "lead:1", Kind: leadKind, Record: ids.NewV7().String(), Owner: "me"}
	lead.Entries = append(lead.Entries, touchEntry(&lead, mail, touchBuyer, nil, time.UTC))
	waiting := homereview.Fact{ID: "mail:" + id.String(), Kind: "email", Record: id.String(), Owner: "me", Entries: mailText(id, mail.Body, homereview.Entry{Head: entryReceived, Open: true})}
	review, err := homereview.Prepare(homereview.Input{Reader: "rep", Revision: "1", Day: "2026-01-05", Facts: []homereview.Fact{lead, waiting}}, mail.OccurredAt)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(review.Evidence, `"buyer_evidence":["`+request) || !strings.Contains(review.Evidence, "[buyer_evidence 1]") {
		t.Fatalf("the lead lost its buyer's words: %s", review.Evidence)
	}
}

func TestAMailJoinedToItsTaskKeepsItsText(t *testing.T) {
	t.Parallel()
	mail := ids.NewV7()
	in := homereview.Input{Facts: []homereview.Fact{{ID: "activity:1", Kind: "task", Summary: "Answer Ana", SourceActivity: mail.String()}}}
	body := "See https://example.test/a?b=1 and send the form."
	includeMail(&in, map[string][]int{mail.String(): {0}}, homereview.Fact{Record: mail.String(), Summary: "Form", Entries: mailText(mail, &body, homereview.Entry{Head: entryReceived})})
	if len(in.Facts) != 1 || !strings.Contains(factText(in.Facts[0]), "See [link] and send the form.") {
		t.Fatalf("the task lost the request it was made from: %+v", in.Facts)
	}
}

// A mail filed on a deal the reader called not right carries the deal's note.
// It does so as its own fact and when it joins the task made from it.
func TestAMailOnADealCalledNotRightCarriesItsNote(t *testing.T) {
	t.Parallel()
	sent, asked, other := storedMail("Offer", "Here is the offer."), storedMail("Form", "Send the form."), storedMail("Other", "Hello.")
	note := DismissedNote(dealstatus.ReasonWrongContact)
	marked := map[string]string{sent.Id.String(): note, asked.Id.String(): note}
	in := homereview.Input{Subjects: &model.Subjects{}, Facts: []homereview.Fact{{ID: "activity:1", Kind: "task", Summary: "Send the form", SourceActivity: asked.Id.String()}}}
	mail := personalMail{facts: []homereview.Fact{
		{ID: "sent:1", Kind: "sent", Record: sent.Id.String(), Summary: "Offer"},
		{ID: "mail:1", Kind: "email", Record: asked.Id.String(), Summary: "Form"},
		{ID: "sent:2", Kind: "sent", Record: other.Id.String(), Summary: "Other"},
	}}
	mail.include(&in, marked)
	byID := map[string]string{}
	for _, f := range in.Facts {
		byID[f.ID] = f.Summary
	}
	if !strings.HasSuffix(byID["sent:1"], note) || !strings.HasSuffix(byID["activity:1"], note) || strings.Contains(byID["sent:2"], note) {
		t.Fatalf("only mail filed on the marked deal carries its note: %v", byID)
	}
}

func TestDealFactKeepsTheBodyOfATaskWhoseSubjectHasItsOwnFact(t *testing.T) {
	t.Parallel()
	task := touchAt(crmcontracts.ActivityKindTask, crmcontracts.ActivityDirectionOutbound, time.Time{}, "Ask for approval before Friday.")
	subject := "Call Ana"
	task.Subject = &subject
	own := map[string]bool{task.Id.String(): true}
	summary := factText(reviewDeal(deals.HomeDeal{}, ids.NewV7(), time.Time{}, []crmcontracts.Activity{task}, nil, nil, own, time.UTC, time.UTC))
	if strings.Contains(summary, "Call Ana") || !strings.Contains(summary, "Ask for approval before Friday.") {
		t.Fatalf("the task fact holds the subject only, so the deal must keep the body: %q", summary)
	}
}

// The goal tells the model the clock is local, so every time it reads is too.
func TestReviewFactsStateTimesOnTheReadersClock(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 1, 5, 8, 0, 0, 0, time.FixedZone("IST", 5*3600+1800))
	call := time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC)
	mail := storedMail("Agenda", "Agenda attached.")
	mail.OccurredAt = call
	deal := factText(reviewDeal(deals.HomeDeal{}, ids.NewV7(), now, []crmcontracts.Activity{mail}, nil, nil, nil, time.UTC, time.UTC))
	lead := reviewLead(contacts.HomeLead{Name: "Ana", LastInboundAt: &call}, ids.NewV7(), now, time.UTC, "").Summary
	for name, summary := range map[string]string{"deal": deal, "lead": lead} {
		if !strings.Contains(summary, "2026-01-05T14:30") || strings.Contains(summary, "T09:00") {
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
	summary := factText(reviewDeal(deals.HomeDeal{}, ids.NewV7(), time.Time{}, []crmcontracts.Activity{mail}, nil, nil, nil, time.UTC, time.UTC))
	if !strings.Contains(summary, " by you ") || strings.Contains(summary, "Admin") {
		t.Fatalf("the reader's own mail reads %q, want it written by you", summary)
	}
}

func TestALeadWithNoMessagesSaysSoInsteadOfPrintingEmptyFields(t *testing.T) {
	t.Parallel()
	summary := reviewLead(contacts.HomeLead{Name: "Ana", Source: "manual"}, ids.NewV7(), time.Time{}, time.UTC, "").Summary
	if !strings.Contains(summary, "no messages yet") || strings.Contains(summary, "inbound") || strings.Contains(summary, "outbound") {
		t.Fatalf("a lead with no messages reads %q", summary)
	}
}

// A cut that leaves no mark reads as a mail that ends mid-sentence; the ask in
// its closing lines must survive the cut.
func TestALongMailIsCutVisiblyAndKeepsItsClosing(t *testing.T) {
	t.Parallel()
	long := storedMail("Scope", strings.Repeat("We reviewed the scope in detail. ", 120)+"Can you send the revised offer by Friday?")
	summary := factText(reviewDeal(deals.HomeDeal{}, ids.NewV7(), time.Time{}, []crmcontracts.Activity{long}, nil, nil, nil, time.UTC, time.UTC))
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

func TestReviewMarksForecastPastOnTheOwnersDay(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 15, 20, 0, 0, 0, time.UTC)
	deal := deals.HomeDeal{ForecastClose: &now}
	east := time.FixedZone("East", 9*3600)
	if !strings.Contains(dealSummary(deal, now, east), "[past forecast]") {
		t.Error("the owner has crossed midnight")
	}
	if strings.Contains(dealSummary(deal, now.In(east), time.UTC), "[past forecast]") {
		t.Error("only the reader has crossed midnight")
	}
}
