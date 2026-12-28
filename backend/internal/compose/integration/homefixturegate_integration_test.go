// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// The release gate of the new Home (rows 2, 5 and 6) on the 30-deal fixture.
// The buyer's channel decides the action. A seller in another zone and in
// German sees the fixture on their own clock. No advice path writes a
// follow-up.

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/dealstatus"
	"github.com/margince/margince/backend/internal/compose/integration"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// rowsByShape names each row of the read by the shape of its deal.
func (h *homeFixture) rowsByShape(out briefapi.HomeDeals) map[string]commonapi.HomeDealRow {
	rows := make(map[string]commonapi.HomeDealRow, len(out.Deals))
	for _, row := range out.Deals {
		rows[h.shapeOf(ids.UUID(row.Id))] = row
	}
	return rows
}

// A contact with no phone number gets the Email action, and the same contact
// gets the Call action once a number is on file.
func TestTheSuggestedSmallDealOffersEmailWithoutAPhoneAndCallWithOne(t *testing.T) {
	t.Parallel()
	h := buildHomeFixture(t, "en", smallReadiness)

	row := h.rowsByShape(h.homeDeals())[shapeSmall]
	if row.State != commonapi.HomeDealRowStateSuggested {
		t.Fatalf("the small deal is %s, want suggested", row.State)
	}
	if row.Contact == nil || row.Contact.HasPhone {
		t.Fatalf("the buyer has a phone number on file: %+v", row.Contact)
	}
	if row.Action == nil || row.Action.Kind != commonapi.HomeDealActionKindEmail {
		t.Fatalf("a buyer without a phone number gets %+v, want the Email action", row.Action)
	}

	h.e.WsExec(t, `INSERT INTO contact_phone (contact_id, phone, phone_type, is_primary, position, source, captured_by)
		VALUES ($1, '+4930111111', 'work', true, 0, 'manual', 'user:test')`, h.buyers[shapeSmall])
	row = h.rowsByShape(h.homeDeals())[shapeSmall]
	if row.Action == nil || row.Action.Kind != commonapi.HomeDealActionKindCall {
		t.Fatalf("a buyer with a phone number gets %+v, want the Call action", row.Action)
	}
}

// followUps counts the tasks the fixture holds.
func (h *homeFixture) followUps() int {
	h.t.Helper()
	return h.e.WsCount(h.t, `SELECT count(*) FROM activity WHERE kind = 'task'`)
}

// twinFollowUps counts the deals that hold two follow-ups with one subject.
// The tasks that carry a source system are the requests read from mail and
// calls, which are not follow-ups.
func (h *homeFixture) twinFollowUps() int {
	h.t.Helper()
	return h.e.WsCount(h.t, `SELECT count(*) FROM (
		SELECT l.deal_id, a.subject FROM activity a
		JOIN activity_link l ON l.activity_id = a.id AND l.entity_type = 'deal'
		WHERE a.kind = 'task' AND a.source_system IS NULL
		GROUP BY l.deal_id, a.subject HAVING count(*) > 1) twins`)
}

// Reading Home through the advice paths, again and again, creates no
// follow-up and no twin of one, in every run of the fixture.
func TestNoRunOfTheFixtureCreatesAFollowUpThroughTheAdvice(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, lang string
		mode       smallMode
	}{
		{"en mail", "en", smallMail},
		{"de mail", "de", smallMail},
		{"mixed mail", "mixed", smallMail},
		{"en readiness", "en", smallReadiness},
		{"de readiness", "de", smallReadiness},
		{"en call", "en", smallCall},
		{"en next week", "en", smallNextWeek},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			h := buildHomeFixture(t, c.lang, c.mode)
			before := h.followUps()
			if twins := h.twinFollowUps(); twins != 0 {
				t.Fatalf("%d deals hold twin follow-ups before any read", twins)
			}
			for range 2 {
				h.homeDeals()
				h.read()
			}
			if after := h.followUps(); after != before {
				t.Errorf("the advice created %d follow-ups, want none", after-before)
			}
			if twins := h.twinFollowUps(); twins != 0 {
				t.Errorf("%d deals hold twin follow-ups after the reads, want none", twins)
			}
		})
	}
}

// sameOnTheSellersClock fails when a row of the far seller differs from the
// row of the same deal for a UTC seller. The UTC seller's clock reads the
// same times. The far seller's instants lie shift later.
func sameOnTheSellersClock(t *testing.T, shape string, ref, far commonapi.HomeDealRow, shift time.Duration) {
	t.Helper()
	if ref.State != far.State {
		t.Errorf("%s is %s on the seller's clock, want %s", shape, far.State, ref.State)
	}
	if ref.Sentence.Text != far.Sentence.Text {
		t.Errorf("%s says %q on the seller's clock, want %q", shape, far.Sentence.Text, ref.Sentence.Text)
	}
	if (ref.Due == nil) != (far.Due == nil) {
		t.Errorf("%s: a due time is %v for the reference and %v on the seller's clock", shape, ref.Due, far.Due)
	} else if ref.Due != nil {
		if !far.Due.At.Equal(ref.Due.At.Add(shift)) || far.Due.HasTime != ref.Due.HasTime || far.Due.Owner != ref.Due.Owner {
			t.Errorf("%s is due %+v on the seller's clock, want %+v moved by %s", shape, *far.Due, *ref.Due, shift)
		}
		if (ref.Due.WindowPassed != nil && *ref.Due.WindowPassed) != (far.Due.WindowPassed != nil && *far.Due.WindowPassed) {
			t.Errorf("%s: the buyer's window differs on the seller's clock", shape)
		}
	}
	// A task is cited by the time it was written.
	// That is the wall clock of the run, not a time of the fixture.
	// So it moves with no zone.
	if ref.Source.Kind == commonapi.HomeDealSourceKindTask {
		return
	}
	if (ref.Source.At == nil) != (far.Source.At == nil) || (ref.Source.At != nil && !far.Source.At.Equal(ref.Source.At.Add(shift))) {
		t.Errorf("%s cites %v on the seller's clock, want %v moved by %s", shape, far.Source.At, ref.Source.At, shift)
	}
}

// A seller in another zone who reads Home in German gets the states, the
// order and the dates of a seller in UTC. This holds when every time of the
// fixture is moved onto the other seller's clock.
func TestAGermanSellerInAnotherZoneSeesTheFixtureOnTheirOwnClock(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, zone string
		mode       smallMode
	}{
		{"run one in Auckland", "Pacific/Auckland", smallMail},
		{"run two in Los Angeles", "America/Los_Angeles", smallReadiness},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			ref := buildHomeFixtureFor(t, "de", c.mode, "UTC", "de")
			far := buildHomeFixtureFor(t, "de", c.mode, c.zone, "de")
			if far.shift == 0 {
				t.Fatalf("the seller in %s has no offset from UTC", c.zone)
			}
			got, want := far.homeDeals(), ref.homeDeals()
			if len(got.Deals) != 30 {
				t.Fatalf("%d rows, want 30", len(got.Deals))
			}
			small, after := dealstatus.StateActNow, []string(nil)
			first := []string{shapeSmall}
			if c.mode == smallReadiness {
				small, first, after = dealstatus.StateSuggested, nil, []string{shapeSmall}
			}
			far.assertHomeOrder(t, got, first, after)
			far.assertRowStates(t, got, small)

			farRows, refRows := far.rowsByShape(got), ref.rowsByShape(want)
			for shape := range far.deal {
				sameOnTheSellersClock(t, shape, refRows[shape], farRows[shape], far.shift)
			}
			if c.mode == smallMail {
				loc, err := time.LoadLocation(c.zone)
				if err != nil {
					t.Fatal(err)
				}
				due := farRows[shapeSmall].Due
				local := time.Date(2026, 9, 14, 11, 0, 0, 0, loc)
				if due == nil || !due.At.Equal(local) {
					t.Errorf("the small deal is due %v, want the buyer's 11:00 on the seller's Monday, %v", due, local)
				}
			}

			far.locale = "en"
			english := far.rowsByShape(far.homeDeals())
			if english[shapeSmall].Sentence.Text == farRows[shapeSmall].Sentence.Text {
				t.Errorf("the German seller reads %q, the same as an English seller", farRows[shapeSmall].Sentence.Text)
			}
		})
	}
}

// "Call me next week" has no day.
// So the deal is due on the Monday of next week.
// The time is the start of the seller's working hours in the seller's zone.
func TestACallMeNextWeekIsDueOnTheSellersMondayMorning(t *testing.T) {
	t.Parallel()
	for _, zone := range []string{"Pacific/Auckland", "America/Los_Angeles"} {
		t.Run(zone, func(t *testing.T) {
			t.Parallel()
			h := buildHomeFixtureFor(t, "de", smallNextWeek, zone, "de")
			loc, err := time.LoadLocation(zone)
			if err != nil {
				t.Fatal(err)
			}
			row := h.rowsByShape(h.homeDeals())[shapeSmall]
			want := time.Date(2026, 9, 21, 9, 0, 0, 0, loc)
			if row.State != commonapi.HomeDealRowStateScheduled || row.Due == nil || !row.Due.At.Equal(want) || !row.Due.HasTime {
				t.Errorf("the small deal is %s due %+v, want scheduled for %v", row.State, row.Due, want)
			}
		})
	}
}

// A deal's standing is the deal owner's day for every reader.
// The owner sits in Auckland, where it is already the 15th.
// The installation (UTC) and the company owner (Los Angeles) are still on the 14th.
// A task due on the 15th with no time of day is due today for the owner.
// The colleague reads the same state and the same end-of-day instant.
func TestADealsDueDayIsTheOwnersDayForEveryReader(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	w := newRequestWorld(t, e)
	w.hours(e.Rep1, "Pacific/Auckland", 9*60)
	w.hours(e.Rep3, "America/Los_Angeles", 9*60)
	auckland, err := time.LoadLocation("Pacific/Auckland")
	if err != nil {
		t.Fatal(err)
	}
	company := e.SeedCompany(t, "Zone Buyer", &e.Rep3)
	deal := w.deal("Due on the owner's day", e.Rep1)
	e.WsExec(t, `UPDATE deal SET company_id = $2 WHERE id = $1`, deal, company)
	owner := ids.From[ids.UserKind](e.Rep1)
	chosen := commonapi.IntentTime{WallClock: "2026-09-15T23:59:59", Timezone: "Pacific/Auckland"}
	if _, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
		Kind: "task", Subject: new("Send the reference list"), DueIntent: &chosen, Source: "manual", AssigneeID: &owner,
		Links: []activities.ActivityLinkInput{{EntityType: "deal", EntityID: deal}},
	}); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 9, 14, 15, 0, 0, 0, time.UTC)
	newStoredEnv(t, e, now).recompute(t, []ids.UUID{deal})
	svc := compose.NewAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return now })
	read := func(seat ids.UUID) commonapi.HomeDealRow {
		t.Helper()
		out, err := svc.HomeDeals(w.reader(seat))
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range out.Deals {
			if ids.UUID(row.Id) == deal {
				return row
			}
		}
		t.Fatalf("seat %s does not list the deal", seat)
		return commonapi.HomeDealRow{}
	}
	want := time.Date(2026, 9, 15, 23, 59, 59, 0, auckland)
	seller, colleague := read(e.Rep1), read(e.Rep3)
	if seller.State != commonapi.HomeDealRowStateActNow || seller.Due == nil || !seller.Due.At.Equal(want) {
		t.Errorf("the owner reads %s due %+v, want act now due %v", seller.State, seller.Due, want)
	}
	if colleague.State != seller.State || colleague.Due == nil || seller.Due == nil || !colleague.Due.At.Equal(seller.Due.At) {
		t.Errorf("the colleague reads %s due %+v, want what the owner reads: %s due %+v", colleague.State, colleague.Due, seller.State, seller.Due)
	}
}
