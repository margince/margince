// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package briefviews

// Which attendee the meeting brief is about, against a real database.

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/viewfixture"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// leadRoom is a meeting with a referrer whose name sorts first and the buyer.
type leadRoom struct {
	meeting, referrer, buyer ids.UUID
}

func seedLeadRoom(t *testing.T, e *integration.Env) leadRoom {
	t.Helper()
	owner := integration.OwnerConn(t)
	referrals := ids.From[ids.CompanyKind](e.SeedCompany(t, "Aardvark Referrals", &e.Rep1))
	buyerCompany := ids.From[ids.CompanyKind](e.SeedCompany(t, "Zenith Logistics", &e.Rep1))
	room := leadRoom{
		referrer: e.SeedContact(t, "Aaron Advisor", &e.Rep1),
		buyer:    e.SeedContact(t, "Zoe Buyer", &e.Rep1),
	}
	integration.ShareCompanyEmployee(t, e, referrals, room.referrer, false)
	integration.ShareCompanyEmployee(t, e, buyerCompany, room.buyer, false)
	room.meeting = integration.SeedIDRow(t, owner, `INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by)
		VALUES ($1, 'meeting', 'Intro call', $2, 'manual', 'human:x')`, viewfixture.Tomorrow)
	for _, contact := range []ids.UUID{room.referrer, room.buyer} {
		integration.LinkActivity(t, owner, room.meeting, "contact", contact)
		seatInRoom(t, owner, e.WS, room.meeting, contact)
	}
	return room
}

// briefedCompany is the company the plan prompt says the meeting is with.
func briefedCompany(t *testing.T, e *integration.Env, meeting ids.UUID) string {
	t.Helper()
	lane := &planPromptLane{}
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, viewfixture.TeamGrants)
	if _, err := meetingBriefService(e).WithLane(lane).Get(rep, meeting); err != nil {
		t.Fatalf("Get: %v", err)
	}
	return lane.planPrompt(t).Company
}

// The deal's company is the buyer, whoever sorts first by name.
func TestTheBriefIsAboutTheDealsCompanyNotTheFirstAttendee(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	room := seedLeadRoom(t, e)
	var buyerCompany ids.UUID
	if err := integration.OwnerConn(t).QueryRow(context.Background(),
		`SELECT company_id FROM relationship WHERE contact_id = $1 AND kind = 'employment'`, room.buyer).
		Scan(&buyerCompany); err != nil {
		t.Fatal(err)
	}
	integration.LinkActivity(t, integration.OwnerConn(t), room.meeting, "deal", e.SeedOpenDealOn(t, "Zenith rollout", buyerCompany))
	if got := briefedCompany(t, e, room.meeting); got != "Zenith Logistics" {
		t.Errorf("the brief is about %q, want the deal's company Zenith Logistics", got)
	}
}

// With no deal and no organiser among the contacts, the first attendee by
// name leads.
func TestWithNoDealAndNoOrganiserTheFirstAttendeeLeads(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	room := seedLeadRoom(t, e)
	if got := briefedCompany(t, e, room.meeting); got != "Aardvark Referrals" {
		t.Errorf("the brief is about %q, want the first attendee's Aardvark Referrals", got)
	}
}

// With no deal, an organiser who is a contact leads.
func TestWithNoDealTheExternalOrganiserLeads(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	room := seedLeadRoom(t, e)
	if _, err := integration.OwnerConn(t).Exec(context.Background(),
		`INSERT INTO activity_participant (activity_id, role, contact_id) VALUES ($1, 'organizer', $2)`,
		room.meeting, room.buyer); err != nil {
		t.Fatal(err)
	}
	if got := briefedCompany(t, e, room.meeting); got != "Zenith Logistics" {
		t.Errorf("the brief is about %q, want the organiser's Zenith Logistics", got)
	}
}

// A brief no contact leads still reports the project it is narrowed to. That
// is a room led by a lead record, or a room with nobody in it.
func TestABriefNoContactLeadsReportsItsScope(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	owner := integration.OwnerConn(t)
	company := e.SeedCompany(t, "Lumen Labs", &e.Rep1)
	project := integration.SeedIDRow(t, owner, `INSERT INTO project (id, owner_id, name, key, phase, company_id, source, captured_by)
		VALUES ($1, $2, 'Pilot', 'PIL-1', 'delivering', $3, 'manual', 'human:x')`, e.Rep1, company)
	lead := integration.SeedIDRow(t, owner, `INSERT INTO lead (id, owner_id, full_name, source, captured_by)
		VALUES ($1, $2, 'Lena Lead', 'manual', 'human:x')`, e.Rep1)
	meeting := func(subject string, withLead, filed bool) ids.UUID {
		t.Helper()
		id := integration.SeedIDRow(t, owner, `INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by)
			VALUES ($1, 'meeting', $2, $3, 'manual', 'human:x')`, subject, viewfixture.Tomorrow)
		if withLead {
			e.WsExec(t, `INSERT INTO activity_link (activity_id, entity_type, lead_id) VALUES ($1, 'lead', $2)`, id, lead)
		}
		if filed {
			e.WsExec(t, `INSERT INTO activity_link (activity_id, entity_type, project_id) VALUES ($1, 'project', $2)`, id, project)
		}
		return id
	}
	// withoutGrant with no object named is a deep copy, so adding the lead
	// grant leaves roomPerms as the other tests read it.
	perms := viewfixture.WithoutGrant(viewfixture.TeamGrants, "")
	perms.Objects["lead"] = principal.ObjectGrant{Read: true}
	perms.RowScope = principal.RowScopeAll
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, perms)

	for _, tc := range []struct {
		name     string
		meeting  ids.UUID
		reported bool
	}{
		{"a lead's room filed under the project", meeting("Pilot kickoff", true, true), true},
		{"an empty room filed under the project", meeting("Pilot review", false, true), true},
		{"a lead's room read unscoped", meeting("Intro call", true, false), false},
	} {
		brief, err := meetingBriefService(e).Get(rep, tc.meeting)
		if err != nil {
			t.Fatalf("%s: Get: %v", tc.name, err)
		}
		switch {
		case !tc.reported && brief.Scope != nil:
			t.Errorf("%s: the brief reports scope %+v, want none", tc.name, *brief.Scope)
		case tc.reported && (brief.Scope == nil || ids.UUID(brief.Scope.ProjectId) != project):
			t.Errorf("%s: the brief reports scope %+v, want the project it is filed under", tc.name, brief.Scope)
		}
	}
}
