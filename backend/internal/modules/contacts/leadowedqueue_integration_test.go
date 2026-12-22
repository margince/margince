// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contacts

// The owed-a-reply dial belongs in the QUERY, and this is why.
//
// A caller reading this queue takes a bounded page. Answered leads sort by the
// same keys as unanswered ones when no first-response target is set, so a
// caller filtering after the cut loses every unanswered lead that sat behind an
// answered one — and reports the shortfall as "none owed" rather than as a page
// that was cut.
//
// TWO GUARDS hold this and the test proves the outcome rather than either one:
// the dial puts `first_response_at IS NULL` in the WHERE clause, and the band
// in leadQueueRank sorts answered leads last even with no target set. Removing
// one alone leaves this green; removing both returns an answered lead here.
// Both exist deliberately — the dial is what a caller asks for, the band is
// what every other reader of this queue gets without asking.

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
)

func TestTheOwedDialKeepsAnsweredLeadsOutOfTheBoundedPage(t *testing.T) {
	t.Parallel()
	e := setupPromoteConsent(t)

	// Answered leads first, so an unfiltered read of one row returns one of
	// them and the unanswered lead is the one that would be lost.
	var answered []ids.UUID
	for _, name := range []string{"Answered A", "Answered B"} {
		lead, _, err := e.store.CreateLead(e.ctx, CreateLeadInput{
			FullName: new(name), Source: "manual",
		})
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		answered = append(answered, ids.UUID(lead.Id))
	}
	// Stamped from the DATABASE's clock, which is the one that wrote
	// created_at. Taken from the Go process instead, the two run independently
	// — and a container a few milliseconds ahead makes the response precede
	// the creation it must follow, which lead_first_response_follows_creation
	// correctly refuses. The test then fails on a constraint the product is
	// right to enforce, under parallel load and nowhere else.
	for _, id := range answered {
		if _, err := e.owner.Exec(e.ctx,
			`UPDATE lead SET first_response_at = now() WHERE id = $1`, id); err != nil {
			t.Fatalf("stamping a first response: %v", err)
		}
	}
	owedLead, _, err := e.store.CreateLead(e.ctx, CreateLeadInput{
		FullName: new("Nobody has answered this one"), Source: "manual",
	})
	if err != nil {
		t.Fatal(err)
	}

	e.seedLeadTouch(t, ids.From[ids.LeadKind](ids.UUID(owedLead.Id)), "email", "inbound", "human:x", "manual", owedLead.CreatedAt)

	// A page smaller than the answered set: without the dial this returns only
	// answered leads and the caller concludes nothing is owed.
	one := 1
	owed := true
	rows, _, err := e.store.ListLeads(e.ctx, ListLeadsInput{Limit: &one, OwedAReply: &owed})
	if err != nil {
		t.Fatalf("listing owed leads: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("owed page = %d rows, want the one unanswered lead", len(rows))
	}
	if ids.UUID(rows[0].Id) != ids.UUID(owedLead.Id) {
		t.Errorf("the bounded page returned %q, want the unanswered lead — an answered one "+
			"filled the cut", *rows[0].FullName)
	}
}

func TestARealInquiryOutranksFitWithoutChangingAcquisition(t *testing.T) {
	t.Parallel()
	for _, target := range []bool{false, true} {
		t.Run(map[bool]string{true: "with target", false: "without target"}[target], func(t *testing.T) {
			e := setupPromoteConsent(t)
			if target {
				e.enableFirstResponseSLA(t)
			}
			cold := newLead(t, e, CreateLeadInput{Source: "import", Title: new("CEO"), Origin: new("linkedin")})
			unknown := newLead(t, e, CreateLeadInput{Source: "import"})
			buyer := newLead(t, e, CreateLeadInput{Source: "manual"})
			e.seedLeadTouch(t, ids.From[ids.LeadKind](ids.UUID(buyer.Id)), "email", "inbound", "human:x", "manual", buyer.CreatedAt)
			ctx := e.assessmentReader(t, buyer.CreatedAt)
			first, page, err := e.store.ListLeads(ctx, ListLeadsInput{Limit: new(1)})
			if err != nil || len(first) != 1 || first[0].Id != buyer.Id || first[0].ReplyDue == nil || !*first[0].ReplyDue || first[0].Score >= cold.Score || !page.HasMore {
				t.Fatalf("first page = %+v, %v", first, err)
			}
			next, _, err := e.store.ListLeads(ctx, ListLeadsInput{Cursor: &page.NextCursor, Limit: new(1)})
			if err != nil || len(next) != 1 || next[0].Id != cold.Id || *next[0].ReplyDue {
				t.Fatalf("next page = %+v, %v", next, err)
			}
			for flow, id := range map[string]ids.UUID{"inbound": ids.UUID(buyer.Id), "outbound": ids.UUID(cold.Id), "unclassified": ids.UUID(unknown.Id)} {
				rows, _, err := e.store.ListLeads(ctx, ListLeadsInput{LeadFlow: &flow})
				if err != nil || len(rows) != 1 || ids.UUID(rows[0].Id) != id || rows[0].LeadFlow == nil || *rows[0].LeadFlow != flow {
					t.Fatalf("%s = %+v, %v", flow, rows, err)
				}
			}
		})
	}
}

func TestAnOutboundProspectCanOweAReplyWithoutChangingFlow(t *testing.T) {
	t.Parallel()
	e := setupPromoteConsent(t)
	e.enableFirstResponseSLA(t)
	prospect := newLead(t, e, CreateLeadInput{Source: "manual"})
	id := ids.From[ids.LeadKind](ids.UUID(prospect.Id))
	sent := prospect.CreatedAt.Add(time.Minute)
	e.seedLeadTouch(t, id, "email", "outbound", "human:x", "manual", sent)
	if set, err := e.store.RecordLeadFirstResponse(e.ctx, id, sent); err != nil || !set {
		t.Fatalf("first contact: %v, %v", set, err)
	}
	e.seedLeadTouch(t, id, "email", "inbound", "human:x", "manual", sent.Add(time.Minute))
	ctx := e.assessmentReader(t, sent.Add(2*time.Minute))
	ask := ListLeadsInput{LeadFlow: new("outbound"), OwedAReply: new(true)}
	rows, _, err := e.store.ListLeads(ctx, ask)
	if err != nil || len(rows) != 1 || rows[0].Id != prospect.Id || rows[0].ReplyDue == nil || !*rows[0].ReplyDue {
		t.Fatalf("outbound inquiry = %+v, %v", rows, err)
	}
	newLead(t, e, CreateLeadInput{Title: new("CEO"), Source: "import"})
	first, _, err := e.store.ListLeads(ctx, ListLeadsInput{Limit: new(1)})
	if err != nil || len(first) != 1 || first[0].Id != prospect.Id || first[0].FirstResponseAt == nil || !first[0].FirstResponseAt.Equal(sent) {
		t.Fatalf("rank or first contact changed: %+v, %v", first, err)
	}
	e.seedLeadTouch(t, id, "email", "outbound", "human:x", "manual", sent.Add(3*time.Minute))
	ctx = e.assessmentReader(t, sent.Add(4*time.Minute))
	if rows, _, err = e.store.ListLeads(ctx, ask); err != nil || len(rows) != 0 {
		t.Fatalf("answered lead remains due: %+v, %v", rows, err)
	}
	e.seedLeadTouch(t, id, "email", "inbound", "human:x", "manual", sent.Add(5*time.Minute))
	ctx = e.assessmentReader(t, sent.Add(6*time.Minute))
	closed, err := e.store.DisqualifyLead(e.ctx, id, DisqualifyLeadInput{})
	if err != nil {
		t.Fatal(err)
	}
	if closed.ReplyDue == nil || *closed.ReplyDue {
		t.Fatal("closed lead still requires a first response")
	}
	ask.IncludeArchived = true
	if rows, _, err = e.store.ListLeads(ctx, ask); err != nil || len(rows) != 0 {
		t.Fatalf("closed leads in response queue = %+v, %v", rows, err)
	}
}

func TestABuyerMessageDatedOnTheAnsweredDayIsNotALaterMessage(t *testing.T) {
	t.Parallel()
	e := setupPromoteConsent(t)
	day := time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC)
	lead := e.assessmentLead(t, "dated@buyer.test", "manual", day)
	answered := day.Add(9 * time.Hour)
	e.seedLeadTouch(t, lead, "email", "outbound", "human:x", "manual", answered)
	if set, err := e.store.RecordLeadFirstResponse(e.ctx, lead, answered); err != nil || !set {
		t.Fatalf("first response: %v, %v", set, err)
	}
	// The anchor at noon UTC lies after the 09:00 answer, though the date
	// cannot tell whether the buyer wrote before or after it.
	dated := occurredday.Anchor(day)
	e.seedLeadTouch(t, lead, "email", "inbound", "human:x", "manual", dated)
	e.mustExec(t, `UPDATE activity SET occurred_precision='day' WHERE occurred_at=$1
		AND id IN (SELECT activity_id FROM activity_link WHERE lead_id=$2)`, dated, lead)
	ask := ListLeadsInput{OwedAReply: new(true)}
	ctx := e.assessmentReader(t, day.Add(48*time.Hour))
	if rows, _, err := e.store.ListLeads(ctx, ask); err != nil || len(rows) != 0 {
		t.Fatalf("a same-day dated message reads as a later one: %+v, %v", rows, err)
	}
	e.seedLeadTouch(t, lead, "email", "inbound", "human:x", "manual", answered.Add(5*time.Hour))
	rows, _, err := e.store.ListLeads(ctx, ask)
	if err != nil || len(rows) != 1 || rows[0].ReplyDue == nil || !*rows[0].ReplyDue {
		t.Fatalf("a timed message after the answer = %+v, %v", rows, err)
	}
}
