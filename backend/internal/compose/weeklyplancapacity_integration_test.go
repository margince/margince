// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// What the planned week already holds, over real migrated Postgres.
//
// The window is the whole subject. A capacity line that counted this week, or a
// fixed 168 hours, or a meeting somebody has already held would each be a
// plausible number that answers a different question than the one a rep is
// asking on a Monday — and none of them is visible without a database that
// knows the installation's reporting zone.

import (
	"context"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// capacityClock is a Wednesday, so "next week" is unambiguous and is not the
// week the fixture's own writes land in.
var capacityClock = time.Date(2026, 6, 10, 9, 0, 0, 0, time.UTC)

// THE WINDOW IS NEXT WEEK'S, AND ONLY BOOKED COUNTS.
//
// Three meetings, one in each of the weeks either side and one inside. Plus a
// held meeting inside the window, which must not count: the week has not
// happened, so a meeting with an outcome there is one somebody backdated, and
// counting it would inflate a figure a rep plans against.
func TestCapacityCountsOnlyBookedMeetingsInTheNamedWeeksLocalWindow(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, integration.AdminPerms)

	// capacityClock is Wednesday 10 June 2026; this week's Monday is the 8th,
	// so next week runs Monday 15 June to Sunday 21 June inclusive.
	// TWO in this week, so the count differs between the two windows. With one
	// in each, a seam reading the wrong week answers 1 either way and the
	// assertion cannot tell them apart — which is exactly how this test first
	// passed with the window shifted a week off.
	integration.BookMeeting(t, e, "This week — too early", capacityClock.AddDate(0, 0, 1), "booked")
	integration.BookMeeting(t, e, "This week — also too early", capacityClock.AddDate(0, 0, 2), "booked")
	integration.BookMeeting(t, e, "Next week — counts", time.Date(2026, 6, 16, 10, 0, 0, 0, time.UTC), "booked")
	integration.BookMeeting(t, e, "Next week but held", time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC), "held")
	integration.BookMeeting(t, e, "The week after — too late", time.Date(2026, 6, 23, 10, 0, 0, 0, time.UTC), "booked")

	// BookMeeting logs as the admin. Reading another seat would always return zero.
	seam := weeklyPlanCapacity{pool: e.Pool}
	// The week is NAMED by the caller, which is the plan's own
	// local_week_start in production. Derived from the clock instead, the
	// heading, the stored row and this line answered about three different
	// sets of seven days.
	nextWeek := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	got, err := seam.ForWeek(rep, e.AdminUser, nextWeek)
	if err != nil {
		t.Fatalf("reading the named week's capacity: %v", err)
	}
	if got.Meetings != 1 {
		t.Fatalf("one booked meeting falls in next week, got %d", got.Meetings)
	}
}

// The seam prices the week it is GIVEN, not the one after today.
//
// The fixture is asymmetric on purpose: two meetings in the current week and
// one in the next. A seam that ignored its argument and computed "next week"
// would answer 1 whichever week it was asked about, and the assertion could not
// tell the two apart — which is how the original defect survived, with the plan
// stored against one week and priced against another.
func TestCapacityPricesTheWeekItIsGiven(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, integration.AdminPerms)

	integration.BookMeeting(t, e, "This week — one", capacityClock.AddDate(0, 0, 1), "booked")
	integration.BookMeeting(t, e, "This week — two", capacityClock.AddDate(0, 0, 2), "booked")
	integration.BookMeeting(t, e, "Next week — one", time.Date(2026, 6, 16, 10, 0, 0, 0, time.UTC), "booked")

	seam := weeklyPlanCapacity{pool: e.Pool}
	thisWeek := time.Date(2026, 6, 8, 0, 0, 0, 0, time.UTC)
	nextWeek := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)

	current, err := seam.ForWeek(rep, e.AdminUser, thisWeek)
	if err != nil {
		t.Fatal(err)
	}
	if current.Meetings != 2 {
		t.Errorf("asked about the week of the 8th, counted %d meetings, want its two",
			current.Meetings)
	}
	coming, err := seam.ForWeek(rep, e.AdminUser, nextWeek)
	if err != nil {
		t.Fatal(err)
	}
	if coming.Meetings != 1 {
		t.Errorf("asked about the week of the 15th, counted %d meetings, want its one",
			coming.Meetings)
	}
}

// A meeting somebody else filed is still this rep's time.
//
// Attribution used to read captured_by alone, so a meeting a colleague booked
// on the rep's behalf — or a calendar connector imported — was absent from the
// capacity they plan against. The emptier that line looks, the more a rep
// commits to, so the error runs in the direction that hurts.
//
// host_user_id names whose meeting it is; captured_by names who filed it. The
// fallback to the capturer is bounded to rows carrying NO host, so a meeting
// naming one cannot also be claimed by whoever recorded it and counted twice.
func TestCapacityCountsAMeetingHostedByTheRepWhoeverFiledIt(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, integration.AdminPerms)
	owner := integration.OwnerConn(t)
	nextWeek := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)

	// Filed by the admin, hosted by Rep1 — the connector-import shape.
	if _, err := owner.Exec(context.Background(), `
		INSERT INTO activity (id, kind, subject, occurred_at, meeting_status,
		                      host_user_id, source, captured_by)
		VALUES ($1, 'meeting', 'Imported from the calendar', $2, 'booked', $3,
		        'manual', 'human:somebody-else')`,
		ids.NewV7(), time.Date(2026, 6, 16, 9, 0, 0, 0, time.UTC), e.Rep1); err != nil {
		t.Fatalf("seeding the hosted meeting: %v", err)
	}
	// Hosted by somebody else, filed by the admin: not this rep's time, and the
	// fixture would pass at 1 either way without it.
	if _, err := owner.Exec(context.Background(), `
		INSERT INTO activity (id, kind, subject, occurred_at, meeting_status,
		                      host_user_id, source, captured_by)
		VALUES ($1, 'meeting', 'A colleague''s meeting', $2, 'booked', $3,
		        'manual', 'human:somebody-else')`,
		ids.NewV7(), time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC), e.Rep2); err != nil {
		t.Fatalf("seeding the colleague's meeting: %v", err)
	}

	seam := weeklyPlanCapacity{pool: e.Pool}
	got, err := seam.ForWeek(rep, e.Rep1, nextWeek)
	if err != nil {
		t.Fatal(err)
	}
	if got.Meetings != 1 {
		t.Errorf("counted %d meetings for the rep who hosts one of the two, want 1", got.Meetings)
	}
}

// Only a meeting the rep takes part in is their time. An imported meeting with
// no seat here counts for nobody, and so does a host-less row the rep filed.
// The meeting the rep hosts counts.
func TestCapacityCountsOnlyAMeetingTheRepTakesPartIn(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, integration.AdminPerms)
	owner := integration.OwnerConn(t)
	nextWeek := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	filedBy := "human:" + e.Rep1.String()

	if _, err := owner.Exec(context.Background(), `
		INSERT INTO activity (id, kind, subject, occurred_at, meeting_status,
		                      source, source_system, source_id, source_author_name, captured_by)
		VALUES ($1, 'meeting', 'Imported, author unknown here', $2, 'booked',
		        'manual', 'import-test', 'm-1', 'Someone Elsewhere', $3)`,
		ids.NewV7(), time.Date(2026, 6, 16, 9, 0, 0, 0, time.UTC), filedBy); err != nil {
		t.Fatalf("seeding the imported meeting: %v", err)
	}
	if _, err := owner.Exec(context.Background(), `
		INSERT INTO activity (id, kind, subject, occurred_at, meeting_status, source, captured_by)
		VALUES ($1, 'meeting', 'Filed, no host', $2, 'booked', 'manual', $3)`,
		ids.NewV7(), time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC), filedBy); err != nil {
		t.Fatalf("seeding the host-less meeting: %v", err)
	}
	if _, err := owner.Exec(context.Background(), `
		INSERT INTO activity (id, kind, subject, occurred_at, meeting_status, source, captured_by, host_user_id)
		VALUES ($1, 'meeting', 'Hosted by the rep', $2, 'booked', 'manual', $3, $4)`,
		ids.NewV7(), time.Date(2026, 6, 18, 9, 0, 0, 0, time.UTC), filedBy, e.Rep1); err != nil {
		t.Fatalf("seeding the hosted meeting: %v", err)
	}

	seam := weeklyPlanCapacity{pool: e.Pool}
	got, err := seam.ForWeek(rep, e.Rep1, nextWeek)
	if err != nil {
		t.Fatal(err)
	}
	if got.Meetings != 1 {
		t.Errorf("counted %d meetings, want only the one the rep hosts", got.Meetings)
	}
}

// A meeting with NO recorded status counts, because a calendar connector writes
// none and every other surface reads that as one nothing has said is off.
//
// The strict form dropped exactly the rep whose week syncs automatically, and
// the direction is the one that hurts: the emptier the line looks, the more
// they commit to. The first fixture for this line hand-wrote 'booked' and so
// never touched the path an imported meeting takes.
func TestCapacityCountsAMeetingNobodyRecordedAStatusFor(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, integration.AdminPerms)

	// "" leaves meeting_status NULL, which is what the capture sink writes.
	integration.BookMeeting(t, e, "Synced from the rep's calendar",
		time.Date(2026, 6, 16, 10, 0, 0, 0, time.UTC), "")
	// And one the strict form already counted, so a seam that dropped BOTH
	// would fail here rather than passing with a plausible zero.
	integration.BookMeeting(t, e, "Booked by hand",
		time.Date(2026, 6, 17, 10, 0, 0, 0, time.UTC), "booked")

	seam := weeklyPlanCapacity{pool: e.Pool}
	got, err := seam.ForWeek(rep, e.AdminUser, time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("reading the named week's capacity: %v", err)
	}
	if got.Meetings != 2 {
		t.Fatalf("the week holds a synced meeting and a hand-booked one, and capacity says "+
			"%d — a meeting the connector imported carries no status, and dropping it "+
			"prices a week that looks freer than the rep's actually is", got.Meetings)
	}
}

// And the premise the case above rests on: the capture sink really does write
// no status, so this is the shape an imported meeting arrives in rather than a
// fixture convenience.
func TestACapturedMeetingArrivesWithNoStatus(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	seedCalendarConnection(t, e)

	id := seedCapturedMeeting(t, e, "evt-status", time.Now().Add(48*time.Hour),
		attendee{email: backfillOwner, response: "accepted", self: true},
		attendee{email: "buyer@acme.test", response: "accepted"})

	var status *string
	if err := e.Pool.QueryRow(context.Background(),
		`SELECT meeting_status FROM activity WHERE id = $1`, id).Scan(&status); err != nil {
		t.Fatalf("reading the captured meeting's status: %v", err)
	}
	if status != nil {
		t.Errorf("the sink wrote meeting_status %q — if it records one now, the readers that "+
			"admit NULL are carrying a case that no longer arises and should be re-read",
			*status)
	}
}
