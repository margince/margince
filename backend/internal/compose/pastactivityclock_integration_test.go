// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// last_activity_at counts only what has happened. A booked meeting ahead does
// not move the deal, contact or company clock until its start passes. Then the
// past_activity_clock_refold worker moves it, however long it was down.
// Activities land through LogActivity. Time passes on a pool whose now() is
// shifted, so the clock functions and the refold window see one instant.

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// shiftedPool answers an app-role pool whose now() is the real one plus shift.
// Its own schema holds the shifted now() ahead of pg_catalog's on this pool's
// search path only, so no other connection's clock moves.
func shiftedPool(t *testing.T, shift time.Duration) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	owner := integration.OwnerConn(t)
	if _, err := owner.Exec(ctx, `
		CREATE SCHEMA IF NOT EXISTS clockshift_test;
		GRANT USAGE ON SCHEMA clockshift_test TO PUBLIC;
		CREATE OR REPLACE FUNCTION clockshift_test.now() RETURNS timestamptz LANGUAGE sql STABLE AS $$
			SELECT pg_catalog.now() + coalesce(nullif(current_setting('margince_test.clock_shift', true), ''), '0')::interval
		$$;`); err != nil {
		t.Fatalf("installing the shifted clock: %v", err)
	}
	cfg, err := database.PoolConfig(testdb.For(t).AppDSN)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = `"$user", public, clockshift_test, pg_catalog`
	cfg.ConnConfig.RuntimeParams["margince_test.clock_shift"] = shift.String()
	pool, err := testdb.OwnPoolFromConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	var moved time.Time
	if err := pool.QueryRow(ctx, `SELECT now() - pg_catalog.now()`).Scan(new(time.Duration)); err != nil {
		t.Fatalf("the shifted pool cannot read its clock: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT now()`).Scan(&moved); err != nil || moved.Before(clocktest.Now(t).Add(shift-time.Minute)) {
		t.Fatalf("the shifted pool reads now() = %v (%v), want about %v ahead", moved, err, shift)
	}
	return pool
}

// runRefold runs the production worker on the given pool until one run reads
// up to the pool's clock. A run stops at the oldest transaction open in the
// database, which runs on the real clock. So a background write of the app can
// hold a shifted run short of everything the test filed.
func runRefold(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	worker := &pastActivityClockWorker{pool: pool, identity: identity.NewService(pool), log: slog.New(slog.DiscardHandler)}
	var started time.Time
	if err := pool.QueryRow(context.Background(), `SELECT now()`).Scan(&started); err != nil {
		t.Fatalf("reading the refold pool's clock: %v", err)
	}
	// Twice clockRefoldSettle: a run held back only by the settle reaches it.
	reach := started.Add(-10 * time.Minute)
	testdb.WaitForContention(t, nil, "", "no refold run read up to the pool's clock", func(ctx context.Context) (bool, error) {
		if err := worker.Work(ctx, &river.Job[PastActivityClockRefoldArgs]{}); err != nil {
			return false, err
		}
		var mark time.Time
		err := pool.QueryRow(ctx, `SELECT (value->>'passed_up_to')::timestamptz FROM installation_state WHERE key = $1`,
			string(storekit.StateActivityClockRefoldMark)).Scan(&mark)
		return err == nil && !mark.Before(reach), err
	})
}

// accountFixture is a company, one contact it employs and one of its deals.
type accountFixture struct {
	clockFixture
	company, contact, deal ids.UUID
}

func newAccountFixture(t *testing.T) accountFixture {
	t.Helper()
	f := accountFixture{clockFixture: newClockFixture(t)}
	f.company = f.e.SeedCompany(t, "Past Clock Co", nil)
	companyID := ids.From[ids.CompanyKind](f.company)
	f.contact = integration.EmployedAt(t, f.e, f.company, "Pia Past")
	f.deal = f.newDeal(t, "Past clock deal", &companyID)
	return f
}

// log files one activity on the contact and the deal.
func (f accountFixture) log(t *testing.T, kind string, at time.Time) {
	t.Helper()
	subject := "Past clock " + kind
	in := activities.LogActivityInput{
		Kind: kind, Subject: &subject, OccurredAt: &at, Source: "manual",
		Links: []activities.ActivityLinkInput{onRecord("contact", f.contact), onRecord("deal", f.deal)},
	}
	if kind == "meeting" {
		in.MeetingStatus = new("booked")
	}
	if kind == "email" {
		in.Direction = new("inbound")
	}
	syncedFromPhone(&in, at)
	if _, _, err := f.e.Activities.LogActivity(f.e.Admin(), in); err != nil {
		t.Fatalf("logging the %s: %v", kind, err)
	}
}

// syncedFromPhone files a note or call as synced, since a hand-logged one may
// not be dated ahead and these cases need one that is.
func syncedFromPhone(in *activities.LogActivityInput, at time.Time) {
	if in.Kind != "note" && in.Kind != "call" {
		return
	}
	in.Source, in.SourceSystem = "capture", new("phone-system")
	in.SourceID = new(*in.Subject + at.Format(time.RFC3339Nano))
}

// assertClocks holds the contact, company and deal clock to want.
func (f accountFixture) assertClocks(t *testing.T, want time.Time, why string) {
	t.Helper()
	contact, err := f.e.Contacts.GetContact(f.e.Admin(), ids.From[ids.ContactKind](f.contact), storekit.LiveOnly)
	if err != nil {
		t.Fatal(err)
	}
	company, err := f.e.Contacts.GetCompany(f.e.Admin(), ids.From[ids.CompanyKind](f.company), storekit.LiveOnly)
	if err != nil {
		t.Fatal(err)
	}
	for _, clock := range []struct {
		record string
		at     *time.Time
	}{{"contact", contact.LastActivityAt}, {"company", company.LastActivityAt}, {"deal", f.dealClock(t, f.deal)}} {
		if clock.at == nil || !clock.at.Equal(want) {
			t.Errorf("%s last_activity_at = %v, want %v: %s", clock.record, clock.at, want, why)
		}
	}
}

func TestAFutureMeetingIsNotTheLastActivity(t *testing.T) {
	t.Parallel()
	f := newAccountFixture(t)
	mailed, meetsAt := f.now.AddDate(0, 0, -3), f.now.AddDate(0, 0, 7)
	f.log(t, "email", mailed)
	f.log(t, "meeting", meetsAt)
	f.assertClocks(t, mailed, "a meeting next week has not happened")

	runRefold(t, f.e.Pool)
	f.assertClocks(t, mailed, "a refold before the meeting starts must not count it")

	runRefold(t, shiftedPool(t, 8*24*time.Hour))
	f.assertClocks(t, meetsAt, "once the meeting has started, the refold counts it")
}

func TestAFutureDatedNoteCallOrEmailIsNotTheLastActivity(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"note", "call", "email"} {
		t.Run(kind, func(t *testing.T) {
			f := newAccountFixture(t)
			mailed := f.now.AddDate(0, 0, -3)
			f.log(t, "email", mailed)
			f.log(t, kind, f.now.AddDate(70, 0, 0))
			f.assertClocks(t, mailed, "a "+kind+" dated years ahead has not happened")
		})
	}
}

// The worker did not run for days around the meeting's start. The mark is
// where the last run left it, so the first run after the outage still reaches it.
func TestAMeetingThatStartedDuringAnOutageStillMovesTheClock(t *testing.T) {
	t.Parallel()
	f := newAccountFixture(t)
	mailed, meetsAt := f.now.AddDate(0, 0, -3), f.now.AddDate(0, 0, 1)
	f.log(t, "email", mailed)
	f.log(t, "meeting", meetsAt)

	runRefold(t, shiftedPool(t, 4*24*time.Hour))
	f.assertClocks(t, meetsAt, "a meeting that started three days before the next run")
}

// logDay files a day entry of kind for date on the contact and the deal.
func (f accountFixture) logDay(t *testing.T, kind string, date time.Time) time.Time {
	t.Helper()
	at := occurredday.Anchor(date)
	subject := "Past clock day " + kind
	in := activities.LogActivityInput{
		Kind: kind, Subject: &subject, OccurredAt: &at, OccurredPrecision: activities.PrecisionDay, Source: "manual",
		Links: []activities.ActivityLinkInput{onRecord("contact", f.contact), onRecord("deal", f.deal)},
	}
	syncedFromPhone(&in, at)
	if _, _, err := f.e.Activities.LogActivity(f.e.Admin(), in); err != nil {
		t.Fatalf("logging the day %s: %v", kind, err)
	}
	return at
}

// shiftTo answers the shift that puts a pool's now() at the given local time
// on date, in zone.
func shiftTo(t *testing.T, date time.Time, hour int, zone *time.Location) time.Duration {
	t.Helper()
	year, month, day := date.Date()
	return time.Until(time.Date(year, month, day, hour, 0, 0, 0, zone))
}

// A day call logged yesterday for today counts from the start of its date. In
// Kiritimati that start is fourteen hours before the noon UTC it is stored at,
// so the morning refold moves the clock, not the walk.
func TestADayCallDatedTodayMovesTheClockOnAMorningRefold(t *testing.T) {
	t.Parallel()
	f := newAccountFixture(t)
	f.e.WsExec(t, `UPDATE setting SET value = '"Pacific/Kiritimati"'::jsonb WHERE key = 'installation.timezone'`)
	kiritimati, err := time.LoadLocation("Pacific/Kiritimati")
	if err != nil {
		t.Fatal(err)
	}
	mailed := f.now.AddDate(0, 0, -3)
	f.log(t, "email", mailed)
	callDate := f.now.In(kiritimati).AddDate(0, 0, 2)
	called := f.logDay(t, "call", callDate)
	f.assertClocks(t, mailed, "a call dated two days ahead has not happened")

	runRefold(t, shiftedPool(t, shiftTo(t, callDate.AddDate(0, 0, -1), 20, kiritimati)))
	f.assertClocks(t, mailed, "the evening before its date, the call is still ahead")

	runRefold(t, shiftedPool(t, shiftTo(t, callDate, 8, kiritimati)))
	f.assertClocks(t, called, "on the morning of its date the call has happened, before its stored noon")
}

// A day meeting takes place when its date ends. West of UTC that is after the
// noon the walk passes, so the refold after the date ends moves the clock.
func TestADayMeetingMovesTheClockOnceItsDateEnds(t *testing.T) {
	t.Parallel()
	f := newAccountFixture(t)
	f.e.WsExec(t, `UPDATE setting SET value = '"America/Los_Angeles"'::jsonb WHERE key = 'installation.timezone'`)
	losAngeles, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Fatal(err)
	}
	mailed := f.now.AddDate(0, 0, -3)
	f.log(t, "email", mailed)
	date := f.now.In(losAngeles).AddDate(0, 0, 2)
	met := f.logDay(t, "meeting", date)

	runRefold(t, shiftedPool(t, shiftTo(t, date, 13, losAngeles)))
	f.assertClocks(t, mailed, "on its own date the day meeting has not yet taken place")

	runRefold(t, shiftedPool(t, shiftTo(t, date.AddDate(0, 0, 1), 1, losAngeles)))
	f.assertClocks(t, met, "once its date is over the meeting has taken place")
}

// East of UTC+12 a day meeting's date ends before its stored noon. The refold
// after the date ends moves the clock, before the walk reaches the noon.
func TestADayMeetingEastOfUTCPlus12MovesTheClockBeforeItsStoredNoon(t *testing.T) {
	t.Parallel()
	f := newAccountFixture(t)
	f.e.WsExec(t, `UPDATE setting SET value = '"Pacific/Kiritimati"'::jsonb WHERE key = 'installation.timezone'`)
	kiritimati, err := time.LoadLocation("Pacific/Kiritimati")
	if err != nil {
		t.Fatal(err)
	}
	mailed := f.now.AddDate(0, 0, -3)
	f.log(t, "email", mailed)
	date := f.now.In(kiritimati).AddDate(0, 0, 2)
	met := f.logDay(t, "meeting", date)

	runRefold(t, shiftedPool(t, shiftTo(t, date, 13, kiritimati)))
	f.assertClocks(t, mailed, "on its own date the day meeting has not yet taken place")

	year, month, day := date.AddDate(0, 0, 1).Date()
	if refoldAt := time.Date(year, month, day, 1, 0, 0, 0, kiritimati); !refoldAt.Before(met) {
		t.Fatalf("the refold at %v is not before the stored noon %v, so this test proves nothing", refoldAt, met)
	}
	runRefold(t, shiftedPool(t, shiftTo(t, date.AddDate(0, 0, 1), 1, kiritimati)))
	f.assertClocks(t, met, "once its date is over the meeting has taken place, before its stored noon")
}

// The day entries come a batch at a time, each after the last one's key. A date
// holding more entries than a batch is read whole.
func TestDayEntriesAreReadABatchAtATime(t *testing.T) {
	t.Parallel()
	f := newAccountFixture(t)
	kiritimati, err := time.LoadLocation("Pacific/Kiritimati")
	if err != nil {
		t.Fatal(err)
	}
	date := f.now.In(kiritimati).AddDate(0, 0, 2)
	f.logDay(t, "call", date)
	f.logDay(t, "note", date)
	year, month, day := date.Date()
	asOf := time.Date(year, month, day, 8, 0, 0, 0, kiritimati)
	mark := activities.ClockRefoldMark{At: asOf.AddDate(0, 0, -1)}
	ctx := principal.SystemActing(context.Background(), pastActivityClockActor)

	seen := map[ids.UUID]bool{}
	var after activities.ClockRefoldMark
	for range 3 {
		var page activities.PassedActivities
		if err := f.e.DB().Tx(ctx, func(tx pgx.Tx) (err error) {
			page, err = activities.DayActivitiesComeTx(ctx, tx, mark, asOf, kiritimati, after, 1)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if page.Count == 0 {
			break
		}
		if page.Count != 1 || seen[page.Through.ID] {
			t.Fatalf("a batch of one read %d entries ending at %v, want one not read before", page.Count, page.Through)
		}
		seen[page.Through.ID] = true
		after = page.Through
	}
	if len(seen) != 2 {
		t.Errorf("the batches read %d day entries, want both dated today", len(seen))
	}
}

// clockRow is what a rewrite would change on a record even when its value stands.
type clockRow struct {
	xmin, version int64
	updatedAt     time.Time
}

func readClockRow(t *testing.T, e *integration.Env, table string, id ids.UUID) clockRow {
	t.Helper()
	var row clockRow
	if err := e.Pool.QueryRow(context.Background(),
		`SELECT xmin::text::bigint, version, updated_at FROM `+pgx.Identifier{table}.Sanitize()+` WHERE id = $1`, id).
		Scan(&row.xmin, &row.version, &row.updatedAt); err != nil {
		t.Fatal(err)
	}
	return row
}

// A run never reads past a transaction still open, so the meeting waits for
// the next run after that writer is done.
func TestARefoldWaitsForATransactionStillOpen(t *testing.T) {
	t.Parallel()
	f := newAccountFixture(t)
	mailed := f.now.AddDate(0, 0, -3)
	f.log(t, "email", mailed)
	meetsAt := f.now.AddDate(0, 0, 2)
	f.log(t, "meeting", meetsAt)
	later := shiftedPool(t, 3*24*time.Hour)
	open, err := f.e.Pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := open.Rollback(context.Background()); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			t.Error(err)
		}
	})
	if _, err := open.Exec(context.Background(), `SELECT 1`); err != nil {
		t.Fatal(err)
	}
	worker := &pastActivityClockWorker{pool: later, identity: identity.NewService(later), log: slog.New(slog.DiscardHandler)}
	if err := worker.Work(boundBackground(t), &river.Job[PastActivityClockRefoldArgs]{}); err != nil {
		t.Fatal(err)
	}
	f.assertClocks(t, mailed, "a run held at an open transaction leaves the meeting ahead")
	if err := open.Rollback(context.Background()); err != nil {
		t.Fatal(err)
	}
	runRefold(t, later)
	f.assertClocks(t, meetsAt, "the run after the writer is done counts the meeting")
}

func TestASecondRefoldWritesNothing(t *testing.T) {
	t.Parallel()
	f := newAccountFixture(t)
	f.log(t, "email", f.now.AddDate(0, 0, -3))
	meetsAt := f.now.AddDate(0, 0, 2)
	f.log(t, "meeting", meetsAt)
	later := shiftedPool(t, 3*24*time.Hour)
	runRefold(t, later)
	f.assertClocks(t, meetsAt, "the first refold moves the clocks")

	before := map[string]clockRow{}
	for table, id := range map[string]ids.UUID{"contact": f.contact, "company": f.company, "deal": f.deal} {
		before[table] = readClockRow(t, f.e, table, id)
	}
	// The mark goes back a day, so this run reads the meeting again. A second
	// pass over the same records must rewrite none of them.
	f.e.WsExec(t, `UPDATE installation_state SET value = jsonb_set(value, '{passed_up_to}', to_jsonb(now() - interval '1 day')) WHERE key = 'activity_clock_refold_mark'`)
	runRefold(t, later)
	for table, id := range map[string]ids.UUID{"contact": f.contact, "company": f.company, "deal": f.deal} {
		if after := readClockRow(t, f.e, table, id); after != before[table] {
			t.Errorf("%s: the second refold rewrote the row (%+v → %+v), want it untouched", table, before[table], after)
		}
	}
}

// Two refolds that reach the same records, and a write filed under them, run
// at once. Each locks its whole set first, in the order every writer shares.
func TestOverlappingRefoldsAndAWriteDoNotDeadlock(t *testing.T) {
	t.Parallel()
	f := newAccountFixture(t)
	second := integration.EmployedAt(t, f.e, f.company, "Quinn Past")
	ctx := principal.SystemActing(context.Background(), pastActivityClockActor)
	sets := []storekit.LastActivityTargets{
		{Contacts: []ids.UUID{f.contact, second}, Deals: []ids.UUID{f.deal}},
		{Contacts: []ids.UUID{second, f.contact}, Companies: []ids.UUID{f.company}, Deals: []ids.UUID{f.deal}},
	}
	var wg sync.WaitGroup
	errs := make(chan error, 2*len(sets)*10+10)
	for round := range 10 {
		for _, set := range sets {
			wg.Go(func() {
				errs <- f.e.DB().Tx(ctx, func(tx pgx.Tx) error { return refoldClocksTx(ctx, tx, set) })
			})
		}
		wg.Go(func() {
			at := f.now.AddDate(0, 0, -round)
			subject := "Concurrent note"
			_, _, err := f.e.Activities.LogActivity(f.e.Admin(), activities.LogActivityInput{
				Kind: "note", Subject: &subject, OccurredAt: &at, Source: "manual",
				Links: []activities.ActivityLinkInput{onRecord("contact", second), onRecord("deal", f.deal)},
			})
			errs <- err
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("a refold or write running alongside the others failed: %v", err)
		}
	}
}

func TestTheDataTaskMovesBackAClockTheOldRuleLeftInTheFuture(t *testing.T) {
	t.Parallel()
	f := newAccountFixture(t)
	mailed := f.now.AddDate(0, 0, -3)
	f.log(t, "email", mailed)
	f.log(t, "meeting", f.now.AddDate(0, 0, 9))
	// The rule before 1792656701 stored the meeting's start; this is that row.
	for _, table := range []string{"contact", "company", "deal"} {
		f.e.WsExec(t, `UPDATE `+pgx.Identifier{table}.Sanitize()+` SET last_activity_at = now() + interval '9 days'
			WHERE id = ANY($1)`, []ids.UUID{f.contact, f.company, f.deal})
	}

	task := pastActivityClocksDataTask()
	ctx := datatask.Acting(context.Background(), task.ID)
	runTask := func() int {
		changed := 0
		for _, step := range task.Steps {
			err := f.e.DB().Tx(ctx, func(tx pgx.Tx) error {
				out, err := step.Batch(ctx, tx, datatask.BatchIn{Limit: step.Limit})
				changed += out.Changed
				return err
			})
			if err != nil {
				t.Fatalf("running step %s: %v", step.Name, err)
			}
		}
		return changed
	}
	if got := runTask(); got == 0 {
		t.Error("the data task changed no record, want the clocks dated in the future moved")
	}
	f.assertClocks(t, mailed, "a stored clock in the future goes back to what has happened")
	if got := runTask(); got != 0 {
		t.Errorf("a second run changed %d records, want none", got)
	}
}
