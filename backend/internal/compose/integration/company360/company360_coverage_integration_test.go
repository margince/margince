// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package company360

import (
	"errors"
	"fmt"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// The counts describe the WHOLE account, not a page of it.
//
// A coverage figure taken from a page is a figure about the page, and the
// reader cannot tell the two apart — so an account with more contacts than any
// page carries must still count all of them.
func TestCoverageCountsTheWholeAccount(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	ctx := e.Admin()
	owner := testworkspace.OwnerConn(t)
	svc := company360Service(e)

	company := e.SeedCompany(t, "Brandt GmbH", nil)
	const contacts = 30
	var waiting ids.UUID
	for i := range contacts {
		contact := e.SeedContact(t, fmt.Sprintf("Contact %02d", i), nil)
		employ(t, e, contact, company, "Fleet")
		waiting = contact
	}
	// One inbound with no reply from us: the contact is waiting, not answered —
	// receiving mail is not the same fact as having answered it.
	mail := recordfixture.AccountMailDirectedAt(t, owner, e.WS, "Re: proposal",
		"inbound", company360Clock.AddDate(0, 0, -3))
	recordfixture.LinkActivity(t, owner, mail, "contact", waiting)
	recordfixture.LinkActivitySender(t, owner, mail, waiting)

	got, err := svc.Coverage(ctx, ids.CompanyID{UUID: company}, nil)
	if err != nil {
		t.Fatalf("reading coverage: %v", err)
	}
	if got.Summary.ContactsTotal != contacts {
		t.Fatalf("counted %d contacts, want %d — the summary is reading a page",
			got.Summary.ContactsTotal, contacts)
	}
	if got.Summary.Waiting != 1 || got.Summary.Answered != 0 || got.Summary.Untried != contacts-1 {
		t.Fatalf("waiting=%d answered=%d untried=%d, want 1, 0 and %d",
			got.Summary.Waiting, got.Summary.Answered, got.Summary.Untried, contacts-1)
	}
	// The way in is the contact waiting on our reply, by the same ranking the
	// list uses.
	if got.BestWayIn == nil {
		t.Fatal("no way in named on an account where somebody is waiting on us")
	}
	if id := ids.UUID(got.BestWayIn.ContactId); id != waiting {
		t.Fatalf("the way in is %s, want the contact waiting on a reply (%s)", id, waiting)
	}
}

// An account where everyone was written to and nobody replied has no way IN to
// name. Following up again is a decision the reader makes, not a route the page
// recommends, and naming the least-cold contact would dress one up as the other.
func TestCoverageNamesNoWayInWhenNobodyHasAnswered(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	ctx := e.Admin()
	owner := testworkspace.OwnerConn(t)
	svc := company360Service(e)

	company := e.SeedCompany(t, "Brandt GmbH", nil)
	contact := e.SeedContact(t, "Philipp Koenigs", nil)
	employ(t, e, contact, company, "CFO")
	out := recordfixture.AccountMailDirectedAt(t, owner, e.WS, "Introduction",
		"outbound", company360Clock.AddDate(0, 0, -10))
	recordfixture.LinkActivity(t, owner, out, "contact", contact)

	got, err := svc.Coverage(ctx, ids.CompanyID{UUID: company}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.BestWayIn != nil {
		t.Fatalf("named %s as a way in on an account where nobody has answered",
			got.BestWayIn.FullName)
	}
	if got.Summary.NoReply != 1 {
		t.Fatalf("no_reply=%d, want 1", got.Summary.NoReply)
	}
}

// A missing champion is reported only when the committee could be read whole.
func TestCoverageReportsAChampionGapOnACompleteCommittee(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	ctx := e.Admin()
	svc := company360Service(e)

	company := e.SeedCompany(t, "Brandt GmbH", nil)
	pipeline, openStage, _ := recordfixture.DealFixture(t, e)
	deal := e.SeedDeal(t, "Retrofit 2026", pipeline, openStage, nil)
	buyer := e.SeedContact(t, "Ute Sommer", nil)
	employ(t, e, buyer, company, "Procurement")
	// The deal has to belong to this account for the coverage read to find it.
	e.WsExec(t, `UPDATE deal SET company_id = $1 WHERE id = $2`, company, deal)
	e.WsExec(t, `INSERT INTO relationship (kind, contact_id, deal_id, role, source, captured_by)
		VALUES ('deal_stakeholder', $1, $2, 'economic_buyer', 'manual', 'human:x')`, buyer, deal)

	got, err := svc.Coverage(ctx, ids.CompanyID{UUID: company}, nil)
	if err != nil {
		t.Fatalf("reading coverage: %v", err)
	}
	if got.Committee == nil {
		t.Fatal("no committee for a caller who may read the deal")
	}
	if got.Committee.UnlistedSeats != 0 {
		t.Fatalf("%d seats unlisted for an admin who can see every contact",
			got.Committee.UnlistedSeats)
	}
	// The economic buyer is held, the champion is not.
	if len(got.Committee.Gaps) != 1 || got.Committee.Gaps[0] != "champion" {
		t.Fatalf("gaps = %v, want exactly [champion]", got.Committee.Gaps)
	}
	if len(got.Committee.Seats) != 1 || got.Committee.Seats[0].Role != "economic_buyer" {
		t.Fatalf("seats = %+v, want the one economic buyer", got.Committee.Seats)
	}
	if !got.Completeness.CommitteeRead {
		t.Fatal("committee_read is false on a committee that was read")
	}
}

// A stored role is free text, so " Economic_Buyer " holds the economic buyer
// seat and only the champion is a gap.
func TestCoverageReadsAHeldRoleInAnyCase(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	company := e.SeedCompany(t, "Brandt GmbH", nil)
	pipeline, openStage, _ := recordfixture.DealFixture(t, e)
	deal := e.SeedDeal(t, "Retrofit 2026", pipeline, openStage, nil)
	buyer := e.SeedContact(t, "Ute Sommer", nil)
	employ(t, e, buyer, company, "Procurement")
	e.WsExec(t, `UPDATE deal SET company_id = $1 WHERE id = $2`, company, deal)
	e.WsExec(t, `INSERT INTO relationship (kind, contact_id, deal_id, role, source, captured_by)
		VALUES ('deal_stakeholder', $1, $2, ' Economic_Buyer ', 'manual', 'human:x')`, buyer, deal)

	got, err := company360Service(e).Coverage(e.Admin(), ids.CompanyID{UUID: company}, nil)
	if err != nil {
		t.Fatalf("reading coverage: %v", err)
	}
	if got.Committee == nil || len(got.Committee.Gaps) != 1 || got.Committee.Gaps[0] != "champion" {
		t.Fatalf("committee = %+v, want exactly the champion gap", got.Committee)
	}
}

// An account the caller cannot see answers not-found, so this read does not
// become the way to learn that a company exists.
func TestCoverageHidesAnAccountItCannotRead(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	svc := company360Service(e)

	_, err := svc.Coverage(e.Admin(), ids.CompanyID{UUID: ids.NewV7()}, nil)
	if err == nil {
		t.Fatal("an account that does not exist answered rather than hiding")
	}
	if !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("got %v, want not-found", err)
	}
}

// An account with no open deal has no committee to read, and says so as a
// COMPLETE answer rather than a refused one — there is no deal to hold a
// committee, which is different from being unable to look.
func TestCoverageSeparatesNoDealFromNoAccess(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	ctx := e.Admin()
	svc := company360Service(e)

	company := e.SeedCompany(t, "Brandt GmbH", nil)
	contact := e.SeedContact(t, "Jan Roth", nil)
	employ(t, e, contact, company, "Workshop")

	got, err := svc.Coverage(ctx, ids.CompanyID{UUID: company}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Completeness.CommitteeRead {
		t.Fatal("an account with no open deal must read as complete, not refused")
	}
	if got.Committee != nil {
		t.Fatal("a committee was reported for an account with no open deal")
	}
	if got.SelectedDealId != nil {
		t.Fatal("a deal was selected on an account with none open")
	}
}

// The unlisted-seat count is what keeps a gap honest.
//
// deals.Stakeholders applies the contact row scope itself, so a seat whose
// holder the reader cannot see is absent from the slice rather than anonymous.
// If gaps were computed from that slice alone, a champion the reader may not
// see would read as NO champion — a hole that does not exist. seatCount reads
// the true total, and gaps stay empty whenever the two disagree.
//
// Seeded by archiving nothing and hiding nobody: this repo's access model lets
// every reader see every contact, so an unlisted seat is reachable here only by
// removing the contact row the seat points at. That is the shape the guard has
// to survive, and it is why the count is read separately rather than taken
// from len(seats).
func TestCoverageReportsNoGapWhenASeatIsUnlisted(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	ctx := e.Admin()
	svc := company360Service(e)

	company := e.SeedCompany(t, "Brandt GmbH", nil)
	pipeline, openStage, _ := recordfixture.DealFixture(t, e)
	deal := e.SeedDeal(t, "Retrofit 2026", pipeline, openStage, nil)
	e.WsExec(t, `UPDATE deal SET company_id = $1 WHERE id = $2`, company, deal)

	champion := e.SeedContact(t, "Dietmar Rietsch", nil)
	employ(t, e, champion, company, "Managing Director")
	e.WsExec(t, `INSERT INTO relationship (kind, contact_id, deal_id, role, source, captured_by)
		VALUES ('deal_stakeholder', $1, $2, 'champion', 'manual', 'human:x')`, champion, deal)
	// The seat outlives the contact row it names: the stakeholder read joins
	// contact and drops it, while the count still sees the relationship.
	e.WsExec(t, `UPDATE contact SET archived_at = now() WHERE id = $1`, champion)

	got, err := svc.Coverage(ctx, ids.CompanyID{UUID: company}, nil)
	if err != nil {
		t.Fatalf("reading coverage: %v", err)
	}
	if got.Committee == nil {
		t.Fatal("no committee for a caller who may read the deal")
	}
	if got.Committee.UnlistedSeats != 1 {
		t.Fatalf("unlisted_seats = %d, want 1 — the seat whose holder was dropped",
			got.Committee.UnlistedSeats)
	}
	if len(got.Committee.Gaps) != 0 {
		t.Fatalf("gaps = %v over a partial committee; the deal HAS a champion seat this read could not list",
			got.Committee.Gaps)
	}
}

// A reader without the deal grant learns nothing about the deals.
//
// Row scope answers WHICH deals, never WHETHER this caller may ask: a caller
// holding company, contact and relationship but not deal was being served
// deal names and the committee on them, because the read reached for
// scopeClause and never for the object grant behind it.
func TestCoverageWithholdsDealsFromAReaderWithoutTheGrant(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	svc := company360Service(e)

	company := e.SeedCompany(t, "Brandt GmbH", nil)
	pipeline, openStage, _ := recordfixture.DealFixture(t, e)
	deal := e.SeedDeal(t, "Retrofit 2026", pipeline, openStage, nil)
	e.WsExec(t, `UPDATE deal SET company_id = $1 WHERE id = $2`, company, deal)
	buyer := e.SeedContact(t, "Ute Sommer", nil)
	employ(t, e, buyer, company, "Procurement")
	e.WsExec(t, `INSERT INTO relationship (kind, contact_id, deal_id, role, source, captured_by)
		VALUES ('deal_stakeholder', $1, $2, 'economic_buyer', 'manual', 'human:x')`, buyer, deal)

	got, err := svc.Coverage(e.As(e.Rep1, []ids.UUID{e.Team1}, company360NoDealPerms),
		ids.CompanyID{UUID: company}, nil)
	if err != nil {
		t.Fatalf("the read failed rather than withholding: %v", err)
	}
	if len(got.Deals) != 0 {
		t.Fatalf("named %d deal(s) to a reader with no deal grant: %+v",
			len(got.Deals), got.Deals)
	}
	if got.Committee != nil {
		t.Fatal("served a committee to a reader who may not read the deal it sits on")
	}
	if got.Completeness.CommitteeRead {
		t.Fatal("claimed the committee was read when the caller may not read deals")
	}
	// The rest of the account still answers: a withheld section is not a
	// refused page.
	if got.Summary.ContactsTotal != 1 {
		t.Fatalf("contacts_total = %d, want the roster to survive the withholding",
			got.Summary.ContactsTotal)
	}
}

// A seat carries who on our side can reach it, from the same reader the 360's
// contacts section uses. A second route ranking would let the map and the roster
// disagree about which colleague to ask.
func TestCoverageSeatsCarryTheirRoutes(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	ctx := e.Admin()
	owner := testworkspace.OwnerConn(t)
	svc := company360Service(e)

	company := e.SeedCompany(t, "Brandt GmbH", nil)
	pipeline, openStage, _ := recordfixture.DealFixture(t, e)
	deal := e.SeedDeal(t, "Retrofit 2026", pipeline, openStage, nil)
	e.WsExec(t, `UPDATE deal SET company_id = $1 WHERE id = $2`, company, deal)

	buyer := e.SeedContact(t, "Ute Sommer", nil)
	employ(t, e, buyer, company, "Procurement")
	e.WsExec(t, `INSERT INTO relationship (kind, contact_id, deal_id, role, source, captured_by)
		VALUES ('deal_stakeholder', $1, $2, 'economic_buyer', 'manual', 'human:x')`, buyer, deal)
	// One colleague who has actually exchanged mail with them.
	seedTouch(t, e, owner, "email", &e.Rep1, buyer)

	got, err := svc.Coverage(ctx, ids.CompanyID{UUID: company}, nil)
	if err != nil {
		t.Fatalf("reading coverage: %v", err)
	}
	if got.Committee == nil || len(got.Committee.Seats) != 1 {
		t.Fatalf("expected one seat, got %+v", got.Committee)
	}
	routes := got.Committee.Seats[0].Routes
	if routes == nil {
		t.Fatal("the seat carries no routes for a caller who may read activity")
	}
	if routes.Untried {
		t.Fatal("a seat somebody has exchanged mail with reads as untried")
	}
	if len(routes.Top) == 0 {
		t.Fatal("no colleague named on a seat with a recorded exchange")
	}
}

// A seat the product read out of messages is marked; one a human typed is not.
//
// The mark comes off the row's own captured_by, which is the same identity
// every agent write in this tree carries — so the card can say which part of
// the committee is the product's reading and which a colleague asserted.
func TestCoverageMarksASeatTheProductRead(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	ctx := e.Admin()
	svc := company360Service(e)

	company := e.SeedCompany(t, "Brandt GmbH", nil)
	pipeline, openStage, _ := recordfixture.DealFixture(t, e)
	deal := e.SeedDeal(t, "Retrofit 2026", pipeline, openStage, nil)
	e.WsExec(t, `UPDATE deal SET company_id = $1 WHERE id = $2`, company, deal)

	typed := e.SeedContact(t, "Ute Sommer", nil)
	read := e.SeedContact(t, "Dietmar Rietsch", nil)
	employ(t, e, typed, company, "Procurement")
	employ(t, e, read, company, "Managing Director")
	e.WsExec(t, `INSERT INTO relationship (kind, contact_id, deal_id, role, source, captured_by)
		VALUES ('deal_stakeholder', $1, $2, 'economic_buyer', 'manual', 'human:x')`, typed, deal)
	e.WsExec(t, `INSERT INTO relationship (kind, contact_id, deal_id, role, source, captured_by)
		VALUES ('deal_stakeholder', $1, $2, 'champion', 'ai_proposal', 'agent:propose_roles')`,
		read, deal)

	got, err := svc.Coverage(ctx, ids.CompanyID{UUID: company}, nil)
	if err != nil {
		t.Fatalf("reading coverage: %v", err)
	}
	if got.Committee == nil {
		t.Fatal("no committee")
	}
	marked := map[string]bool{}
	for _, seat := range got.Committee.Seats {
		marked[seat.FullName] = seat.AiSuggested != nil && *seat.AiSuggested
	}
	if !marked["Dietmar Rietsch"] {
		t.Fatal("the seat the product read is not marked as suggested")
	}
	if marked["Ute Sommer"] {
		t.Fatal("a seat a human typed is marked as the product's reading")
	}
}

// The mark is scoped to the deal it is about.
//
// A contact can sit on two deals. Keyed by contact alone, the provenance read
// carried whichever row the scan returned last — so a seat a colleague typed
// on THIS deal could be marked as the product's reading because of an
// unrelated deal somewhere else.
func TestCoverageMarksPerDealRatherThanPerContact(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	ctx := e.Admin()
	svc := company360Service(e)

	company := e.SeedCompany(t, "Brandt GmbH", nil)
	pipeline, openStage, _ := recordfixture.DealFixture(t, e)
	here := e.SeedDeal(t, "Retrofit 2026", pipeline, openStage, nil)
	elsewhere := e.SeedDeal(t, "Service renewal", pipeline, openStage, nil)
	e.WsExec(t, `UPDATE deal SET company_id = $1 WHERE id = $2`, company, here)
	e.WsExec(t, `UPDATE deal SET updated_at = now() - interval '1 day' WHERE id = $1`, elsewhere)

	contact := e.SeedContact(t, "Ute Sommer", nil)
	employ(t, e, contact, company, "Procurement")
	// Typed by a colleague on the deal this page is about.
	e.WsExec(t, `INSERT INTO relationship (kind, contact_id, deal_id, role, source, captured_by)
		VALUES ('deal_stakeholder', $1, $2, 'economic_buyer', 'manual', 'human:x')`, contact, here)
	// Read by the product on a different deal entirely.
	e.WsExec(t, `INSERT INTO relationship (kind, contact_id, deal_id, role, source, captured_by)
		VALUES ('deal_stakeholder', $1, $2, 'champion', 'ai_proposal', 'agent:propose_roles')`,
		contact, elsewhere)

	got, err := svc.Coverage(ctx, ids.CompanyID{UUID: company}, nil)
	if err != nil {
		t.Fatalf("reading coverage: %v", err)
	}
	if got.Committee == nil || len(got.Committee.Seats) == 0 {
		t.Fatalf("no committee: %+v", got.Committee)
	}
	for _, seat := range got.Committee.Seats {
		if seat.AiSuggested != nil && *seat.AiSuggested {
			t.Fatalf("a seat typed on this deal is marked as the product's reading, because of another deal's row: %+v", seat)
		}
	}
}
