// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// Which attendee the meeting brief is about, against a real database.

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// leadRoom is a meeting with a referrer whose name sorts first and the buyer.
type leadRoom struct {
	meeting, referrer, buyer ids.UUID
}

func seedLeadRoom(t *testing.T, e *Env) leadRoom {
	t.Helper()
	owner := OwnerConn(t)
	referrals := companyIDOf(e.SeedCompany(t, "Aardvark Referrals", &e.Rep1))
	buyerCompany := companyIDOf(e.SeedCompany(t, "Zenith Logistics", &e.Rep1))
	room := leadRoom{
		referrer: e.SeedContact(t, "Aaron Advisor", &e.Rep1),
		buyer:    e.SeedContact(t, "Zoe Buyer", &e.Rep1),
	}
	shareCompanyEmployee(t, e, referrals, room.referrer, false)
	shareCompanyEmployee(t, e, buyerCompany, room.buyer, false)
	room.meeting = SeedIDRow(t, owner, `INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by)
		VALUES ($1, 'meeting', 'Intro call', $2, 'manual', 'human:x')`, roomTomorrow)
	for _, contact := range []ids.UUID{room.referrer, room.buyer} {
		LinkActivity(t, owner, room.meeting, "contact", contact)
		seatInRoom(t, owner, e.WS, room.meeting, contact)
	}
	return room
}

// briefedCompany is the company the plan prompt says the meeting is with.
func briefedCompany(t *testing.T, e *Env, meeting ids.UUID) string {
	t.Helper()
	lane := &planPromptLane{}
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, roomPerms)
	if _, err := meetingBriefService(e).WithLane(lane).Get(rep, meeting); err != nil {
		t.Fatalf("Get: %v", err)
	}
	return lane.planPrompt(t).Company
}

// The deal's company is the buyer, whoever sorts first by name.
func TestTheBriefIsAboutTheDealsCompanyNotTheFirstAttendee(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	room := seedLeadRoom(t, e)
	var buyerCompany ids.UUID
	if err := OwnerConn(t).QueryRow(context.Background(),
		`SELECT company_id FROM relationship WHERE contact_id = $1 AND kind = 'employment'`, room.buyer).
		Scan(&buyerCompany); err != nil {
		t.Fatal(err)
	}
	LinkActivity(t, OwnerConn(t), room.meeting, "deal", e.SeedOpenDealOn(t, "Zenith rollout", buyerCompany))
	if got := briefedCompany(t, e, room.meeting); got != "Zenith Logistics" {
		t.Errorf("the brief is about %q, want the deal's company Zenith Logistics", got)
	}
}

// With no deal and no organiser among the contacts, the first attendee by
// name leads.
func TestWithNoDealAndNoOrganiserTheFirstAttendeeLeads(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	room := seedLeadRoom(t, e)
	if got := briefedCompany(t, e, room.meeting); got != "Aardvark Referrals" {
		t.Errorf("the brief is about %q, want the first attendee's Aardvark Referrals", got)
	}
}

// With no deal, an organiser who is a contact leads.
func TestWithNoDealTheExternalOrganiserLeads(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	room := seedLeadRoom(t, e)
	if _, err := OwnerConn(t).Exec(context.Background(),
		`INSERT INTO activity_participant (activity_id, role, contact_id) VALUES ($1, 'organizer', $2)`,
		room.meeting, room.buyer); err != nil {
		t.Fatal(err)
	}
	if got := briefedCompany(t, e, room.meeting); got != "Zenith Logistics" {
		t.Errorf("the brief is about %q, want the organiser's Zenith Logistics", got)
	}
}
