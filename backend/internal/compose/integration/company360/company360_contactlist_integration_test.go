// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package company360

import (
	"context"
	"errors"
	"fmt"
	"testing"

	company360svc "github.com/margince/margince/backend/internal/compose/company360"
	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// The whole account pages, and the ranking survives the page boundary.
//
// This is the read the 25-row section could not give: an account with more
// contacts than a summary carries, walked end to end without losing anybody or
// naming anybody twice. The contact waiting on a reply is seeded LAST so that a
// read which paged in id order would bury them on the final page.
func TestContactPageWalksTheWholeAccountInRankedOrder(t *testing.T) {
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
	mail := recordfixture.AccountMailDirectedAt(t, owner, e.WS, "Re: your proposal",
		"inbound", company360Clock.AddDate(0, 0, -3))
	recordfixture.LinkActivity(t, owner, mail, "contact", waiting)
	recordfixture.LinkActivitySender(t, owner, mail, waiting)

	limit := 10
	seen := map[ids.UUID]bool{}
	var cursor *string
	var first ids.UUID
	for page := range 5 {
		got, err := svc.ContactPage(ctx, ids.CompanyID{UUID: company},
			company360svc.ContactListQuery{Limit: &limit, Cursor: cursor})
		if err != nil {
			t.Fatalf("page %d: %v", page, err)
		}
		if page == 0 {
			first = ids.UUID(got.Data[0].ContactId)
		}
		for _, row := range got.Data {
			id := ids.UUID(row.ContactId)
			if seen[id] {
				t.Fatalf("page %d repeats contact %s — a reader would write to them twice", page, id)
			}
			seen[id] = true
		}
		if !got.Page.HasMore {
			break
		}
		if got.Page.NextCursor == nil {
			t.Fatal("has_more is set with no cursor to follow — the rest of the account is unreachable")
		}
		cursor = got.Page.NextCursor
	}
	if len(seen) != contacts {
		t.Fatalf("walked %d contacts of %d — the pages do not cover the account", len(seen), contacts)
	}
	if first != waiting {
		t.Fatalf("the first page opens on %s; the contact waiting on a reply is %s and the ranking must lead with them",
			first, waiting)
	}
}

// Each engagement state is its own filter, and the four partition the account.
// Answered needs BOTH directions with ours last: an inbound alone is the
// waiting case, and a fixture that stopped there would prove the old rule.
func TestContactPageNarrowsByEngagement(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	ctx := e.Admin()
	owner := testworkspace.OwnerConn(t)
	svc := company360Service(e)

	company := e.SeedCompany(t, "Brandt GmbH", nil)
	waiting := e.SeedContact(t, "Sabine Vogel", nil)
	answered := e.SeedContact(t, "Dietmar Rietsch", nil)
	silent := e.SeedContact(t, "Philipp Koenigs", nil)
	untried := e.SeedContact(t, "Ute Sommer", nil)
	for _, p := range []ids.UUID{waiting, answered, silent, untried} {
		employ(t, e, p, company, "Fleet")
	}
	unanswered := recordfixture.AccountMailDirectedAt(t, owner, e.WS, "Question", "inbound",
		company360Clock.AddDate(0, 0, -4))
	recordfixture.LinkActivity(t, owner, unanswered, "contact", waiting)
	recordfixture.LinkActivitySender(t, owner, unanswered, waiting)
	in := recordfixture.AccountMailDirectedAt(t, owner, e.WS, "Re: proposal", "inbound",
		company360Clock.AddDate(0, 0, -3))
	recordfixture.LinkActivity(t, owner, in, "contact", answered)
	recordfixture.LinkActivitySender(t, owner, in, answered)
	reply := recordfixture.AccountMailDirectedAt(t, owner, e.WS, "Re: Re: proposal", "outbound",
		company360Clock.AddDate(0, 0, -2))
	recordfixture.LinkActivity(t, owner, reply, "contact", answered)
	// One thread, so the reply answers their mail as the History badge reads it.
	if _, err := owner.Exec(context.Background(),
		`UPDATE activity SET thread_key = 'proposal-thread' WHERE id = ANY($1)`, []ids.UUID{in, reply}); err != nil {
		t.Fatalf("threading the reply: %v", err)
	}
	out := recordfixture.AccountMailDirectedAt(t, owner, e.WS, "Introduction", "outbound",
		company360Clock.AddDate(0, 0, -10))
	recordfixture.LinkActivity(t, owner, out, "contact", silent)

	for _, tc := range []struct {
		state contacts.Engagement
		want  ids.UUID
	}{
		{contacts.EngagementWaiting, waiting},
		{contacts.EngagementAnswered, answered},
		{contacts.EngagementNoReply, silent},
		{contacts.EngagementUntried, untried},
	} {
		state := tc.state
		got, err := svc.ContactPage(ctx, ids.CompanyID{UUID: company},
			company360svc.ContactListQuery{Status: &state})
		if err != nil {
			t.Fatalf("filtering by %s: %v", state, err)
		}
		if len(got.Data) != 1 {
			t.Fatalf("%s returned %d contacts, want exactly the one seeded in that state",
				state, len(got.Data))
		}
		if id := ids.UUID(got.Data[0].ContactId); id != tc.want {
			t.Fatalf("%s returned %s, want %s", state, id, tc.want)
		}
		if got.Data[0].Engagement != companiesapi.ContactEngagement(state) {
			t.Fatalf("%s returned a row labelled %s", state, got.Data[0].Engagement)
		}
	}
}

// A search matches the name or the title, and drops everyone else.
func TestContactPageSearchesNameAndTitle(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	ctx := e.Admin()
	svc := company360Service(e)

	company := e.SeedCompany(t, "Brandt GmbH", nil)
	byName := e.SeedContact(t, "Dietmar Rietsch", nil)
	byTitle := e.SeedContact(t, "Ute Sommer", nil)
	neither := e.SeedContact(t, "Jan Roth", nil)
	employ(t, e, byName, company, "Fleet")
	employ(t, e, byTitle, company, "Chief Financial Officer")
	employ(t, e, neither, company, "Workshop")

	// The title lives on the contact, not the employment edge, so set it there.
	e.WsExec(t, `UPDATE contact SET title = 'Chief Financial Officer' WHERE id = $1`, byTitle)

	for _, tc := range []struct {
		needle string
		want   ids.UUID
	}{
		{"rietsch", byName},
		{"financial", byTitle},
	} {
		needle := tc.needle
		got, err := svc.ContactPage(ctx, ids.CompanyID{UUID: company},
			company360svc.ContactListQuery{Query: &needle})
		if err != nil {
			t.Fatalf("searching %q: %v", needle, err)
		}
		if len(got.Data) != 1 {
			t.Fatalf("%q matched %d contacts, want 1", needle, len(got.Data))
		}
		if id := ids.UUID(got.Data[0].ContactId); id != tc.want {
			t.Fatalf("%q matched %s, want %s", needle, id, tc.want)
		}
	}
}

// A cursor minted under one order is refused by another.
//
// Every order here is derived in Go, so a token replayed against a different one
// names a position that order never had: the page would resume from the wrong
// place and skip contacts silently. Refusing is the only honest answer.
func TestContactPageRefusesACursorFromAnotherOrder(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	ctx := e.Admin()
	svc := company360Service(e)

	company := e.SeedCompany(t, "Brandt GmbH", nil)
	for i := range 5 {
		contact := e.SeedContact(t, fmt.Sprintf("Contact %02d", i), nil)
		employ(t, e, contact, company, "Fleet")
	}
	limit := 2
	first, err := svc.ContactPage(ctx, ids.CompanyID{UUID: company},
		company360svc.ContactListQuery{Limit: &limit})
	if err != nil {
		t.Fatal(err)
	}
	if first.Page.NextCursor == nil {
		t.Fatal("the fixture did not produce a second page")
	}
	_, err = svc.ContactPage(ctx, ids.CompanyID{UUID: company}, company360svc.ContactListQuery{
		Limit: &limit, Cursor: first.Page.NextCursor, Sort: "name",
	})
	if err == nil {
		t.Fatal("a cursor minted under the recommended order was accepted by the name order")
	}
}

// An account this caller cannot see is not found, not forbidden: the list must
// not become the way to learn that a company exists.
//
// The gate is GetCompanyTx, the same call the 360 opens with — so this
// asserts the list is behind it rather than re-proving the row scope that read
// already owns.
func TestContactPageHidesAnAccountItCannotRead(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	svc := company360Service(e)

	_, err := svc.ContactPage(e.Admin(), ids.CompanyID{UUID: ids.NewV7()},
		company360svc.ContactListQuery{})
	if err == nil {
		t.Fatal("an account that does not exist answered rather than hiding")
	}
	if !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("got %v, want not-found so existence stays hidden", err)
	}
}

// An omitted sort and an explicit `recommended` are one order, so a cursor from
// either must be accepted by the other. They were two raw strings, and a caller
// that started paging without naming a sort and then named the one it was
// already using was refused for a difference it could not see.
func TestContactPageTreatsAnOmittedSortAsRecommended(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	ctx := e.Admin()
	svc := company360Service(e)

	company := e.SeedCompany(t, "Brandt GmbH", nil)
	for i := range 5 {
		contact := e.SeedContact(t, fmt.Sprintf("Contact %02d", i), nil)
		employ(t, e, contact, company, "Fleet")
	}
	limit := 2
	first, err := svc.ContactPage(ctx, ids.CompanyID{UUID: company},
		company360svc.ContactListQuery{Limit: &limit})
	if err != nil {
		t.Fatal(err)
	}
	if first.Page.NextCursor == nil {
		t.Fatal("the fixture did not produce a second page")
	}
	if _, err := svc.ContactPage(ctx, ids.CompanyID{UUID: company}, company360svc.ContactListQuery{
		Limit: &limit, Cursor: first.Page.NextCursor, Sort: "recommended",
	}); err != nil {
		t.Fatalf("a cursor minted with no sort was refused by the sort it actually used: %v", err)
	}
}

// Both directions of a column order, because a table header is a toggle.
//
// The design system spells the reverse of a column by prefixing a minus onto
// that column's own field, so a contract declaring one spelling per column
// answers the second press with a 422 on a control the reader was invited to
// press. Both spellings are declared, and both have to sort.
func TestContactPageSortsEachColumnBothWays(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	ctx := e.Admin()
	svc := company360Service(e)

	company := e.SeedCompany(t, "Brandt GmbH", nil)
	for _, name := range []string{"Zara Zimmer", "Anna Adler", "Mia Mueller"} {
		contact := e.SeedContact(t, name, nil)
		employ(t, e, contact, company, "Fleet")
	}

	ascending, err := svc.ContactPage(ctx, ids.CompanyID{UUID: company},
		company360svc.ContactListQuery{Sort: "name"})
	if err != nil {
		t.Fatalf("sorting by name: %v", err)
	}
	descending, err := svc.ContactPage(ctx, ids.CompanyID{UUID: company},
		company360svc.ContactListQuery{Sort: "-name"})
	if err != nil {
		t.Fatalf("sorting by name reversed: %v", err)
	}
	if got := ascending.Data[0].FullName; got != "Anna Adler" {
		t.Fatalf("ascending opens on %q, want Anna Adler", got)
	}
	if got := descending.Data[0].FullName; got != "Zara Zimmer" {
		t.Fatalf("descending opens on %q, want Zara Zimmer", got)
	}
	// The same set either way: a direction reorders the account, it does not
	// filter it.
	if len(ascending.Data) != len(descending.Data) {
		t.Fatalf("the two directions returned %d and %d contacts",
			len(ascending.Data), len(descending.Data))
	}
}

// The intro draft names the contact it is written about — that is the whole
// point of the letter — and it asked only that the caller be human.
//
// It was the one of the six identity surfaces with no contact grant anywhere on
// its path. The roster, the coverage read and the role proposals all reach
// contacts.StrengthForCompanyContacts, which asks the grant; the assembled 360
// section asks auth.Require directly. This one asked neither, and it is the
// surface that spends the workspace's model budget writing prose about whoever
// it names.
//
// The seat below holds every OTHER grant the path needs — company for the
// account read, activity for the route ranking, custom_field for the catalog —
// so what it is missing is the contact grant and nothing else. Getting that
// fixture wrong is how this test first passed for the wrong reason: with the
// activity grant absent, introRoute refused first and the assertion never
// reached the identity read.
//
// The lane is nil deliberately: the refusal has to come before a model is
// called, so a nil Completer here is an assertion rather than an omission — if
// the gate moved below the draft, this panics instead of passing.
func TestTheIntroDraftIsRefusedWithoutTheContactGrant(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	svc := company360Service(e)
	company := e.SeedCompany(t, "Brandt GmbH", nil)
	contact := e.SeedContact(t, "Ana Roth", nil)
	employ(t, e, contact, company, "Fleet")

	noContacts := e.As(e.Rep1, []ids.UUID{e.Team1}, principal.Permissions{
		RoleKeys: []string{"rep"},
		Objects: map[string]principal.ObjectGrant{
			"company": {Read: true}, "relationship": {Read: true},
			"custom_field": {Read: true}, "computed_field": {Read: true},
			"activity": {Read: true}, "installation_settings": {Read: true},
		},
		RowScope: principal.RowScopeAll,
	})
	_, err := svc.IntroRequestDraft(noContacts, nil, nil, ids.CompanyID{UUID: company},
		company360svc.IntroRequest{
			ContactID: new(ids.From[ids.ContactKind](contact)),
			ViaUserID: ids.From[ids.UserKind](e.Rep2),
		})
	if !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("the intro draft answered %v for a seat with no contact grant, want "+
			"ErrPermissionDenied — without the gate this reaches contactIdentity and the "+
			"draft is written from the contact's name, title and email", err)
	}
}

// The positive control: a seat that HOLDS the contact grant gets past the
// identity read, and fails later and differently — on the route, because this
// fixture's colleague has never corresponded with the contact.
//
// Asserting the error is not-found rather than asserting a draft comes back:
// the draft needs a model lane, and what this has to hold is that the gate
// above admits a granted caller rather than refusing everyone.
func TestTheIntroDraftAdmitsASeatHoldingTheContactGrant(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	svc := company360Service(e)
	company := e.SeedCompany(t, "Brandt GmbH", nil)
	contact := e.SeedContact(t, "Ana Roth", nil)
	employ(t, e, contact, company, "Fleet")

	granted := e.As(e.Rep1, []ids.UUID{e.Team1}, principal.Permissions{
		RoleKeys: []string{"rep"},
		Objects: map[string]principal.ObjectGrant{
			"company": {Read: true}, "contact": {Read: true},
			"relationship": {Read: true}, "activity": {Read: true},
			"custom_field": {Read: true}, "computed_field": {Read: true},
			"installation_settings": {Read: true},
		},
		RowScope: principal.RowScopeAll,
	})
	_, err := svc.IntroRequestDraft(granted, nil, nil, ids.CompanyID{UUID: company},
		company360svc.IntroRequest{
			ContactID: new(ids.From[ids.ContactKind](contact)),
			ViaUserID: ids.From[ids.UserKind](e.Rep2),
		})
	if errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("a seat holding the contact grant was refused: %v", err)
	}
	if !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("intro draft = %v, want not-found from the route lookup — if this is nil the "+
			"fixture grew a route and the assertion should become a draft", err)
	}
}
