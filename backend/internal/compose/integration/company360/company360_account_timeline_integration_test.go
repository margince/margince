// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package company360

// What "this activity belongs to this account" means, proved over a real
// database and through every surface that asks the question.
//
// Mail is filed against the CONTACT it was with, so an account whose timeline
// matched only its own activity_link rows showed a rep an empty page for a
// company they had been emailing all week. The account is reached through
// three links — its own, its deal's, and a LIVE employment — and the timeline
// list, the company view's section and the since-last-visit count all read the
// same walk, so they cannot answer differently about one activity.
//
// The walk widens WHICH activities belong to the account. It must not widen
// WHO may read one, which is the row-scope case below.

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// accountMailAt logs one inbound email at a fixed instant and returns its id.
// Both timestamps are set: occurred_at orders the timeline, created_at is what
// the since-last-visit count compares against the baseline.
func accountMailAt(t *testing.T, owner *pgx.Conn, ws ids.UUID, subject string, at time.Time) ids.UUID {
	t.Helper()
	id := ids.NewV7()
	if _, err := owner.Exec(context.Background(), `INSERT INTO activity (id, kind, direction, subject, occurred_at, created_at, source, captured_by)
		VALUES ($1, 'email', 'inbound', $2, $3, $3, 'manual', 'human:x')`,
		id, subject, at); err != nil {
		t.Fatalf("seeding %q: %v", subject, err)
	}
	return id
}

// accountMeetingAt seeds a meeting. A meeting carries no direction — nobody
// sends one — and, since 1788000100, may carry no company link either:
// the only way it reaches an account is through the contacts who were in it.
func accountMeetingAt(t *testing.T, owner *pgx.Conn, subject string, at time.Time) ids.UUID {
	t.Helper()
	id := ids.NewV7()
	if _, err := owner.Exec(context.Background(), `INSERT INTO activity (id, kind, subject, occurred_at, created_at, source, captured_by)
		VALUES ($1, 'meeting', $2, $3, $3, 'manual', 'human:x')`,
		id, subject, at); err != nil {
		t.Fatalf("seeding meeting %q: %v", subject, err)
	}
	return id
}

// attend puts a contact on an event as a PARTICIPANT and nothing else — no
// activity_link, which is the shape the account walk used to miss entirely.
func attend(t *testing.T, owner *pgx.Conn, activity, contact ids.UUID) {
	t.Helper()
	if _, err := owner.Exec(context.Background(),
		`INSERT INTO activity_participant (activity_id, contact_id, role) VALUES ($1, $2, 'attendee')`,
		activity, contact); err != nil {
		t.Fatalf("seeding participant: %v", err)
	}
}

// employ ties a contact to a company as a current employee, in the role
// the graph draws them in.
func employ(t *testing.T, e *recordfixture.Env, contact, company ids.UUID, title string) {
	t.Helper()
	e.WsExec(t, `INSERT INTO relationship (kind, contact_id, company_id, role, source, captured_by)
		VALUES ('employment', $1, $2, $3, 'manual', 'human:x')`, contact, company, title)
}

// employAt ties a contact to a company. endedOn nil is a live employment;
// a date ends it.
func employAt(t *testing.T, e *recordfixture.Env, contact, company ids.UUID, endedOn *time.Time) {
	t.Helper()
	e.WsExec(t, `INSERT INTO relationship
		(kind, contact_id, company_id, started_at, ended_at, source, captured_by)
		VALUES ('employment', $1, $2, DATE '2026-01-01', $3::date, 'manual', 'human:x')`, contact, company, endedOn)
}

// accountTimeline lists the account's timeline the way GET /activities does.
func accountTimeline(ctx context.Context, t *testing.T, e *recordfixture.Env, company ids.UUID, limit int, cursor string) ([]ids.UUID, string) {
	t.Helper()
	entityType := "company"
	in := activities.ListActivitiesInput{EntityType: &entityType, EntityID: &company, Limit: &limit}
	if cursor != "" {
		in.Cursor = &cursor
	}
	rows, page, err := e.Activities.ListActivities(ctx, in)
	if err != nil {
		t.Fatalf("listing the account timeline: %v", err)
	}
	got := make([]ids.UUID, 0, len(rows))
	for _, row := range rows {
		got = append(got, ids.UUID(row.Id))
	}
	return got, page.NextCursor
}

// containsActivity reports whether the listed timeline holds one activity.
func containsActivity(got []ids.UUID, want ids.UUID) bool {
	return slices.Contains(got, want)
}

// The three arms and their two exclusions, on one account, read through the
// timeline list and the company view's own section — which must agree,
// because the section is that list.
func TestAccountTimelineReachesMailThroughItsContactsAndDeals(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	owner := testworkspace.OwnerConn(t)
	svc := company360Service(e)
	pipeline, stage, _ := recordfixture.DealFixture(t, e)

	company := e.SeedCompany(t, "Acme", &e.Rep1)
	other := e.SeedCompany(t, "Globex", &e.Rep1)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms)

	employee := e.SeedContact(t, "Dana Buyer", &e.Rep1)
	employAt(t, e, employee, company, nil)
	leaver := e.SeedContact(t, "Sam Leaver", &e.Rep1)
	ended := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	employAt(t, e, leaver, company, &ended)
	stranger := e.SeedContact(t, "Kim Elsewhere", &e.Rep1)
	employAt(t, e, stranger, other, nil)

	deal := e.SeedDeal(t, "Acme renewal", pipeline, stage, &e.Rep1)
	e.WsExec(t, `UPDATE deal SET company_id = $2 WHERE id = $1`, deal, company)

	direct := accountMailAt(t, owner, e.WS, "direct", company360Clock.Add(-1*time.Hour))
	recordfixture.LinkToCompany(t, e, direct, company)
	viaContact := accountMailAt(t, owner, e.WS, "via a current employee", company360Clock.Add(-2*time.Hour))
	recordfixture.LinkActivity(t, owner, viaContact, "contact", employee)
	viaDeal := accountMailAt(t, owner, e.WS, "via the deal", company360Clock.Add(-3*time.Hour))
	recordfixture.LinkActivity(t, owner, viaDeal, "deal", deal)
	viaLeaver := accountMailAt(t, owner, e.WS, "via a former employee", company360Clock.Add(-4*time.Hour))
	recordfixture.LinkActivity(t, owner, viaLeaver, "contact", leaver)
	viaStranger := accountMailAt(t, owner, e.WS, "via another account's contact", company360Clock.Add(-5*time.Hour))
	recordfixture.LinkActivity(t, owner, viaStranger, "contact", stranger)

	listed, _ := accountTimeline(rep, t, e, company, 25, "")
	for _, want := range []struct {
		id   ids.UUID
		what string
	}{
		{direct, "an activity linked to the account itself"},
		{viaContact, "mail filed against a current employee"},
		{viaDeal, "mail filed against the account's deal"},
	} {
		if !containsActivity(listed, want.id) {
			t.Errorf("the account timeline omits %s (%v): %v", want.what, want.id, listed)
		}
	}
	for _, unwanted := range []struct {
		id   ids.UUID
		what string
	}{
		{viaLeaver, "mail filed against someone who has LEFT the company"},
		{viaStranger, "mail filed against a contact at another account"},
	} {
		if containsActivity(listed, unwanted.id) {
			t.Errorf("the account timeline includes %s (%v): %v", unwanted.what, unwanted.id, listed)
		}
	}

	// The company view's section is the same list, so it must hold the same set.
	view, err := svc.Assemble(rep, ids.From[ids.CompanyKind](company))
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}
	if view.Activities == nil {
		t.Fatal("the activities section is absent for a rep who may read the timeline")
	}
	section := make([]ids.UUID, 0, len(view.Activities.Data))
	for _, row := range view.Activities.Data {
		section = append(section, ids.UUID(row.Id))
	}
	if len(section) != len(listed) {
		t.Errorf("the 360 section holds %d activities, the timeline list %d — one read, two answers",
			len(section), len(listed))
	}
	if !containsActivity(section, viaContact) {
		t.Errorf("the 360 activities section omits mail filed against a current employee: %v", section)
	}
}

// A COMPANY IS REACHED THROUGH THE CONTACTS WHO WERE IN THE ROOM. A meeting may
// carry no company link, and capture puts the far side on the invitation
// rather than in activity_link — so a walk that starts only from the links
// answers an account's afternoon with nothing in it.
//
// The exclusions the linked arm already makes hold here too: a former
// employee's meeting is not this account's, and neither is one whose only
// attendee works somewhere else.
func TestAccountTimelineReachesAMeetingThroughSomebodyInTheRoom(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	owner := testworkspace.OwnerConn(t)

	company := e.SeedCompany(t, "Acme", &e.Rep1)
	other := e.SeedCompany(t, "Globex", &e.Rep1)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms)

	employee := e.SeedContact(t, "Dana Buyer", &e.Rep1)
	employAt(t, e, employee, company, nil)
	leaver := e.SeedContact(t, "Sam Leaver", &e.Rep1)
	ended := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	employAt(t, e, leaver, company, &ended)
	stranger := e.SeedContact(t, "Kim Elsewhere", &e.Rep1)
	employAt(t, e, stranger, other, nil)

	withEmployee := accountMeetingAt(t, owner, "the quarterly review", company360Clock.Add(-1*time.Hour))
	attend(t, owner, withEmployee, employee)
	withLeaver := accountMeetingAt(t, owner, "a call with somebody who has left", company360Clock.Add(-2*time.Hour))
	attend(t, owner, withLeaver, leaver)
	withStranger := accountMeetingAt(t, owner, "another account's meeting", company360Clock.Add(-3*time.Hour))
	attend(t, owner, withStranger, stranger)

	listed, _ := accountTimeline(rep, t, e, company, 25, "")
	if !containsActivity(listed, withEmployee) {
		t.Errorf("the account timeline omits a meeting whose only contact is on the invitation (%v): %v",
			withEmployee, listed)
	}
	for _, unwanted := range []struct {
		id   ids.UUID
		what string
	}{
		{withLeaver, "a meeting attended only by somebody who has LEFT the company"},
		{withStranger, "a meeting attended only by a contact at another account"},
	} {
		if containsActivity(listed, unwanted.id) {
			t.Errorf("the account timeline includes %s (%v): %v", unwanted.what, unwanted.id, listed)
		}
	}
}

// The account walk decides WHICH activities belong to the account. WHO may
// read one is still the activity link-walk read gate, so reaching further must
// not hand a rep an item whose only link is a contact they cannot open — here
// a colleague's capture-private contact.
func TestTheAccountWalkDoesNotWidenTheCallersReadScope(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	owner := testworkspace.OwnerConn(t)

	company := e.SeedCompany(t, "Acme", &e.Rep1)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms)

	// Both contacts work at the account; one is capture-private to Rep3.
	mine := e.SeedContact(t, "My Contact", &e.Rep1)
	employAt(t, e, mine, company, nil)
	theirs := e.SeedContact(t, "Their Private Contact", &e.Rep3)
	e.MakeCapturePrivate(t, "contact", theirs, e.Rep3)
	employAt(t, e, theirs, company, nil)

	visible := accountMailAt(t, owner, e.WS, "terms", company360Clock.Add(-1*time.Hour))
	recordfixture.LinkActivity(t, owner, visible, "contact", mine)
	hidden := accountMailAt(t, owner, e.WS, "confidential terms", company360Clock.Add(-2*time.Hour))
	recordfixture.LinkActivity(t, owner, hidden, "contact", theirs)

	listed, _ := accountTimeline(rep, t, e, company, 25, "")
	if containsActivity(listed, hidden) {
		t.Errorf("the account timeline hands a rep an activity whose only link "+
			"is a contact they cannot read (%v): %v", hidden, listed)
	}
	// The positive control: reaching through a contact still works, so the gate
	// narrows the page rather than emptying it.
	if !containsActivity(listed, visible) {
		t.Errorf("the account timeline omits mail filed against a contact the rep can read (%v): %v",
			visible, listed)
	}
}

// Paging the account timeline must lose nothing and repeat nothing, including
// an activity reachable through TWO arms at once — the case a join would
// duplicate and a duplicate is what shifts a keyset page boundary.
func TestAccountTimelinePagesWithoutDuplicatesOrOmissions(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	owner := testworkspace.OwnerConn(t)

	company := e.SeedCompany(t, "Acme", &e.Rep1)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms)
	contact := e.SeedContact(t, "Dana Buyer", &e.Rep1)
	employAt(t, e, contact, company, nil)

	// Five mails, one hour apart, alternating how they reach the account; the
	// third is linked BOTH ways.
	want := make([]ids.UUID, 0, 5)
	for i := range 5 {
		mail := accountMailAt(t, owner, e.WS, "thread", company360Clock.Add(-time.Duration(i+1)*time.Hour))
		if i%2 == 0 {
			recordfixture.LinkToCompany(t, e, mail, company)
		}
		if i%2 == 1 || i == 2 {
			recordfixture.LinkActivity(t, owner, mail, "contact", contact)
		}
		want = append(want, mail)
	}

	seen := map[ids.UUID]int{}
	var order []ids.UUID
	cursor := ""
	for range 5 {
		got, next := accountTimeline(rep, t, e, company, 2, cursor)
		for _, id := range got {
			seen[id]++
			order = append(order, id)
		}
		cursor = next
		if cursor == "" {
			break
		}
	}
	if cursor != "" {
		t.Fatalf("the timeline still reports more after five pages of two over five activities")
	}
	if len(order) != len(want) {
		t.Errorf("paging returned %d activities, want %d: %v", len(order), len(want), order)
	}
	for _, id := range want {
		if seen[id] != 1 {
			t.Errorf("activity %v was returned %d times across the pages, want exactly 1", id, seen[id])
		}
	}
	// Newest first, which is the order the cursor is built from.
	for i, id := range order {
		if i < len(want) && id != want[i] {
			t.Errorf("page position %d = %v, want %v (newest first, stable across the boundary)", i, id, want[i])
		}
	}
}

// since_last_visit counts what the page shows. Mail that reaches the account
// only through a contact is on the page, so it is new here too — a rep told
// "0 new" above three unread emails would stop trusting the marker.
func TestSinceLastVisitCountsMailRolledUpThroughAContact(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	owner := testworkspace.OwnerConn(t)
	svc := company360Service(e)

	company := e.SeedCompany(t, "Acme", &e.Rep1)
	companyID := ids.From[ids.CompanyKind](company)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms)
	contact := e.SeedContact(t, "Dana Buyer", &e.Rep1)
	employAt(t, e, contact, company, nil)

	// Mail that arrived BEFORE the visit is not new; the ack pins the baseline
	// at the read's own instant.
	before := accountMailAt(t, owner, e.WS, "old thread", company360Clock.Add(-time.Hour))
	recordfixture.LinkActivity(t, owner, before, "contact", contact)
	if _, err := svc.Acknowledge(rep, companyID); err != nil {
		t.Fatalf("acknowledging the visit: %v", err)
	}
	after := accountMailAt(t, owner, e.WS, "new thread", company360Clock.Add(time.Hour))
	recordfixture.LinkActivity(t, owner, after, "contact", contact)

	view, err := svc.Assemble(rep, companyID)
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}
	if view.SinceLastVisit == nil {
		t.Fatal("since_last_visit is absent for a rep who may read the timeline")
	}
	if view.SinceLastVisit.NewActivities != 1 {
		t.Errorf("new_activities = %d, want 1 — the one mail filed against a contact since the visit",
			view.SinceLastVisit.NewActivities)
	}
	if view.SinceLastVisit.BaselineAt == nil || !view.SinceLastVisit.BaselineAt.Equal(company360Clock) {
		t.Errorf("baseline_at = %v, want the acknowledged instant %v",
			view.SinceLastVisit.BaselineAt, company360Clock)
	}
}

// TestLastTouchSeparatesWhoWroteLastAndWalksTheSameThreeLinks pins the pair
// that replaced the header's 0-100 score (AC-company-2). One "last touch"
// would collapse the only distinction that matters — an account we mailed a
// fortnight ago with no reply reads identically to one that just wrote to us.
func TestLastTouchSeparatesWhoWroteLastAndWalksTheSameThreeLinks(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	owner := testworkspace.OwnerConn(t)
	svc := company360Service(e)

	company := e.SeedCompany(t, "Scale Commerce", &e.Rep1)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms)
	employee := e.SeedContact(t, "Christian Contact", &e.Rep1)
	employAt(t, e, employee, company, nil)

	// The newest inbound reaches the account only through its contact, which
	// is how capture files real mail. The older one is filed on the account
	// alone, so it moves neither clock: the clocks roll up the contacts'.
	oldInbound := recordfixture.AccountMailDirectedAt(t, owner, e.WS, "old reply", "inbound", company360Clock.Add(-90*time.Hour))
	recordfixture.LinkToCompany(t, e, oldInbound, company)
	newInbound := recordfixture.AccountMailDirectedAt(t, owner, e.WS, "their reply", "inbound", company360Clock.Add(-30*time.Hour))
	recordfixture.LinkActivity(t, owner, newInbound, "contact", employee)
	recordfixture.LinkActivitySender(t, owner, newInbound, employee)
	outbound := recordfixture.AccountMailDirectedAt(t, owner, e.WS, "our nudge", "outbound", company360Clock.Add(-2*time.Hour))
	recordfixture.LinkActivity(t, owner, outbound, "contact", employee)

	view, err := svc.Assemble(rep, ids.From[ids.CompanyKind](company))
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}
	if view.LastInboundAt == nil || !view.LastInboundAt.Equal(company360Clock.Add(-30*time.Hour)) {
		t.Errorf("last inbound = %v, want the contact-linked reply at -30h", view.LastInboundAt)
	}
	if view.LastOutboundAt == nil || !view.LastOutboundAt.Equal(company360Clock.Add(-2*time.Hour)) {
		t.Errorf("last outbound = %v, want our nudge at -2h", view.LastOutboundAt)
	}
}

// TestLastTouchIsNullRatherThanZeroWhenNothingWasCaptured keeps "we have never
// heard from them" distinct from "we never looked". Null is the account's
// answer; an absent section would be the caller's.
func TestLastTouchIsNullRatherThanZeroWhenNothingWasCaptured(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	owner := testworkspace.OwnerConn(t)
	svc := company360Service(e)

	company := e.SeedCompany(t, "Silent Co", &e.Rep1)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AccountRepPerms)
	employee := e.SeedContact(t, "Quiet Contact", &e.Rep1)
	employAt(t, e, employee, company, nil)
	outbound := recordfixture.AccountMailDirectedAt(t, owner, e.WS, "our first mail", "outbound", company360Clock.Add(-time.Hour))
	recordfixture.LinkActivity(t, owner, outbound, "contact", employee)

	view, err := svc.Assemble(rep, ids.From[ids.CompanyKind](company))
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}
	if view.LastInboundAt != nil {
		t.Errorf("last inbound = %v, want null — they have never written", view.LastInboundAt)
	}
	if view.LastOutboundAt == nil {
		t.Error("last outbound is null, but we mailed them an hour ago")
	}
}
