// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// A booked meeting on a lead can turn the lead into a contact with a deal, in
// the one write of POST /home/call-outcomes.

import (
	"maps"
	"net/http"
	"testing"
	"time"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	leadsapi "github.com/margince/margince/backend/internal/contracts/leads"
)

func (a *outcomeApp) leadMeeting(lead string, more AnyMap) AnyMap {
	body := AnyMap{
		"item": AnyMap{"kind": "lead", "id": lead}, "outcome": "meeting_booked",
		"at": a.utc(6, 10, 0).Format(time.RFC3339), "at_has_time": true,
	}
	maps.Copy(body, more)
	return body
}

func (a *outcomeApp) dealCount() int {
	a.t.Helper()
	var page struct {
		Data []commonapi.Deal `json:"data"`
	}
	if status := a.e.Call(a.t, "GET", "/v1/deals?limit=100", nil, nil, &page); status != http.StatusOK {
		a.t.Fatalf("GET /v1/deals = %d, want 200", status)
	}
	return len(page.Data)
}

func (a *outcomeApp) homeRead() briefapi.HomeDeals {
	a.t.Helper()
	var home briefapi.HomeDeals
	if status := a.e.Call(a.t, "GET", "/v1/home/deals", nil, nil, &home); status != http.StatusOK {
		a.t.Fatalf("GET /v1/home/deals = %d, want 200", status)
	}
	return home
}

func (a *outcomeApp) homeLeadNames() []string {
	a.t.Helper()
	home := a.homeRead()
	var out []string
	for _, row := range home.Leads.Rows {
		out = append(out, row.Name)
	}
	return out
}

func TestABookedMeetingOnALeadOpensOneContactWithOneDealAndTheLeadLeavesLeads(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	lead := a.ownedLead(AnyMap{"full_name": "Pat Prospect", "email": "pat@prospect.example", "source": "manual"})
	body := a.leadMeeting(lead, AnyMap{"open_deal": true})

	dealsBefore := a.dealCount()
	first, firstOut := a.outcomeKeyed(body, "open-the-deal")
	if first != http.StatusOK || firstOut.Opened == nil {
		t.Fatalf("status %d with %+v, want 200 and the opened contact and deal", first, firstOut.Opened)
	}
	retry, retryOut := a.outcomeKeyed(body, "open-the-deal")
	if retry != http.StatusOK || retryOut.Opened == nil || retryOut.Opened.DealId != firstOut.Opened.DealId {
		t.Fatalf("the retry answered %d with %+v, want the first answer again", retry, retryOut.Opened)
	}
	if got := a.dealCount(); got != dealsBefore+1 {
		t.Fatalf("%d deals after the press and its retry, want %d", got, dealsBefore+1)
	}
	if firstOut.Lead == nil || firstOut.Lead.Status != commonapi.LeadStatusPromoted {
		t.Fatalf("the lead is %+v, want promoted", firstOut.Lead)
	}
	var deal commonapi.Deal
	if status := a.e.Call(t, "GET", "/v1/deals/"+firstOut.Opened.DealId.String(), nil, nil, &deal); status != http.StatusOK {
		t.Fatalf("GET the new deal = %d, want 200", status)
	}
	var contact commonapi.Contact
	if status := a.e.Call(t, "GET", "/v1/contacts/"+firstOut.Opened.ContactId.String(), nil, nil, &contact); status != http.StatusOK {
		t.Fatalf("GET the new contact = %d, want 200", status)
	}
	if names := a.homeLeadNames(); len(names) != 0 {
		t.Errorf("Leads still lists %v after the lead became a deal", names)
	}
	shown := 0
	for _, row := range a.homeRead().Deals {
		if row.Id == firstOut.Opened.DealId {
			shown++
		}
	}
	if shown != 1 {
		t.Errorf("the new deal is on Home %d times, want once", shown)
	}
	if status, _ := a.outcome(body); status != http.StatusConflict {
		t.Errorf("a second press under a new key answered %d, want 409 for an archived lead", status)
	}
	if got := a.dealCount(); got != dealsBefore+1 {
		t.Errorf("%d deals after the second press, want %d", got, dealsBefore+1)
	}
}

func TestTheUndoOfAMeetingThatOpenedADealChangesNothing(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	lead := a.ownedLead(AnyMap{"full_name": "Pat Prospect", "email": "pat@prospect.example", "source": "manual"})
	out := a.mustOutcome(a.leadMeeting(lead, AnyMap{"open_deal": true}))
	undone := a.undo(out.Receipt)
	if undone.Status != briefapi.CallOutcomeResultStatusNothingToUndo {
		t.Fatalf("the undo answered %s, want nothing_to_undo", undone.Status)
	}
	var deal commonapi.Deal
	if status := a.e.Call(t, "GET", "/v1/deals/"+out.Opened.DealId.String(), nil, nil, &deal); status != http.StatusOK {
		t.Errorf("GET the deal after the undo = %d, want 200", status)
	}
}

func TestABookedMeetingOnALeadWithoutTheChoiceOpensNoDealAndKeepsTheLead(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	lead := a.ownedLead(AnyMap{"full_name": "Pat Prospect", "email": "pat@prospect.example", "source": "manual"})
	out := a.mustOutcome(a.leadMeeting(lead, nil))
	if out.Opened != nil || out.Lead == nil || out.Lead.Status == commonapi.LeadStatusPromoted {
		t.Fatalf("the answer is %+v, want the lead still open and no deal", out)
	}
}

func TestOpenDealIsRefusedOnADealAndOnOtherOutcomes(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	lead := a.ownedLead(AnyMap{"full_name": "Pat Prospect", "email": "pat@prospect.example", "source": "manual"})
	onDeal := a.onDeal("meeting_booked", AnyMap{"at": a.utc(6, 10, 0).Format(time.RFC3339), "at_has_time": true, "open_deal": true})
	if status, _ := a.outcome(onDeal); status != http.StatusUnprocessableEntity {
		t.Errorf("open_deal on a deal answered %d, want 422", status)
	}
	other := AnyMap{"item": AnyMap{"kind": "lead", "id": lead}, "outcome": "no_answer", "open_deal": true}
	if status, _ := a.outcome(other); status != http.StatusUnprocessableEntity {
		t.Errorf("open_deal on no_answer answered %d, want 422", status)
	}
}

func TestALeadClosedAsNotInterestedLeavesTheLeadsSection(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	lead := a.ownedLead(AnyMap{"full_name": "Pat Prospect", "email": "pat@prospect.example", "source": "manual"})
	a.mustOutcome(AnyMap{"item": AnyMap{"kind": "lead", "id": lead}, "outcome": "not_interested", "text": "No budget", "reason_id": a.noInterestReasonID()})
	for _, name := range a.homeLeadNames() {
		if name == "Pat Prospect" {
			t.Fatal("the closed lead is still in the Leads section")
		}
	}
}

func (a *outcomeApp) leadNow(id string) commonapi.Lead {
	a.t.Helper()
	var lead commonapi.Lead
	if status := a.e.Call(a.t, "GET", "/v1/leads/"+id, nil, nil, &lead); status != http.StatusOK {
		a.t.Fatalf("GET lead = %d, want 200", status)
	}
	return lead
}

func TestACallThatReachedNobodyLeavesTheFirstReplyTimerRunningAndAReachedCallMeetsIt(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	lead := a.ownedLead(AnyMap{"full_name": "Pat Prospect", "email": "pat@prospect.example", "source": "manual"})
	for _, outcome := range []string{"no_answer", "voicemail"} {
		a.mustOutcome(AnyMap{"item": AnyMap{"kind": "lead", "id": lead}, "outcome": outcome})
		if got := a.leadNow(lead); got.FirstResponseAt != nil {
			t.Fatalf("%s stamped the first reply at %v", outcome, got.FirstResponseAt)
		}
	}
	a.mustOutcome(a.leadMeeting(lead, nil))
	if got := a.leadNow(lead); got.FirstResponseAt == nil {
		t.Error("a reached call did not meet the first reply deadline")
	}
}

// noInterestReasonID is the id of the seeded "No interest" lead disqualify reason.
func (a *outcomeApp) noInterestReasonID() string {
	a.t.Helper()
	const label = "No interest"
	var list struct {
		Data []leadsapi.LeadDisqualifyReason `json:"data"`
	}
	if status := a.e.Call(a.t, "GET", "/v1/lead-disqualify-reasons", nil, nil, &list); status != http.StatusOK {
		a.t.Fatalf("GET /v1/lead-disqualify-reasons = %d, want 200", status)
	}
	for _, reason := range list.Data {
		if reason.Label == label {
			return reason.Id.String()
		}
	}
	a.t.Fatalf("no lead disqualify reason %q", label)
	return ""
}

func TestNotInterestedOnALeadNeedsAnActiveReasonAndKeepsItOnTheLead(t *testing.T) {
	t.Parallel()
	a := newOutcomeApp(t)
	lead := a.ownedLead(AnyMap{"full_name": "Pat Prospect", "email": "pat@prospect.example", "source": "manual"})
	item := AnyMap{"kind": "lead", "id": lead}
	if status, _ := a.outcome(AnyMap{"item": item, "outcome": "not_interested"}); status != http.StatusUnprocessableEntity {
		t.Errorf("no reason answered %d, want 422", status)
	}
	unknown := AnyMap{"item": item, "outcome": "not_interested", "reason_id": "00000000-0000-4000-8000-000000000000"}
	if status, _ := a.outcome(unknown); status != http.StatusUnprocessableEntity {
		t.Errorf("an unknown reason answered %d, want 422", status)
	}
	body := AnyMap{"item": item, "outcome": "not_interested", "reason_id": a.noInterestReasonID()}
	status, out := a.outcomeKeyed(body, "close-it")
	if status != http.StatusOK || out.Lead == nil || out.Lead.DisqualifyReasonId == nil || out.Lead.DisqualifyReasonId.String() != body["reason_id"] {
		t.Fatalf("closing answered %d with %+v, want the lead closed with the reason", status, out.Lead)
	}
	if retry, again := a.outcomeKeyed(body, "close-it"); retry != http.StatusOK || again.Receipt == nil || again.Receipt.CallId != out.Receipt.CallId {
		t.Errorf("the retry of a closed lead answered %d, want the first answer again", retry)
	}
}
