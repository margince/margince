// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

// The sync that leaves mail unread recovers it without its owner asking. It
// queues a history import over the unread dates alone, and the worker pages it
// through the same capture path as any import.

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	capturemod "github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// gapRecovery is a recovery run as the database holds it.
type gapRecovery struct {
	id       ids.UUID
	status   string
	from, to time.Time
	window   *int
}

// recoveries reads every recovery run on the connection, oldest first.
func (r recoveryEnv) recoveries(t *testing.T) []gapRecovery {
	t.Helper()
	var out []gapRecovery
	err := database.WithTx(r.e.Admin(), r.e.Pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(), `
			SELECT id, status, recovers_from, recovers_to, window_months FROM capture_backfill
			 WHERE connection_id = $1 AND recovers_to IS NOT NULL ORDER BY created_at`, r.connection)
		if err != nil {
			return err
		}
		for rows.Next() {
			var run gapRecovery
			if err := rows.Scan(&run.id, &run.status, &run.from, &run.to, &run.window); err != nil {
				return err
			}
			out = append(out, run)
		}
		return rows.Err()
	})
	if err != nil {
		t.Fatalf("reading the recoveries: %v", err)
	}
	return out
}

// page drives one queued run to its end, as the worker would.
func (r recoveryEnv) page(t *testing.T, run ids.UUID) {
	t.Helper()
	for page := 0; ; page++ {
		done, _, _, err := r.registry.RunBackfillStep(context.Background(), run)
		if err != nil {
			t.Fatalf("recovery page %d: %v", page, err)
		}
		if done {
			return
		}
		if page > 20 {
			t.Fatal("the recovery never finished")
		}
	}
}

// The reported shape, with nobody starting an import. The mailbox went quiet
// past Gmail's history cursor, and the sync after the stall read the newest 50.
// That sync queues a recovery over the dates it left out, which files the sent
// follow-up and settles Home's reminder. It reads nothing outside the gap, and
// the owner's own import still reads as the three months they chose.
func TestASyncThatLostItsCursorRecoversTheMailItLeftOut(t *testing.T) {
	t.Parallel()
	connected := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	r := newRecoveryEnv(t, connected)
	r.sync(t)
	chosen := r.recoverWindow(t)

	const buyer = "buyer@acme.example"
	contact, meeting := r.customerMet(t, buyer, connected.Add(25*time.Hour))
	followUp := gmailNote{
		id: "follow-up", from: "Rep <" + recoveryOwner + ">", to: "Buyer <" + buyer + ">",
		subject: "Good to meet you", at: connected.AddDate(0, 0, 2), sent: true,
	}
	beforeTheGap := gmailNote{
		id: "before-the-gap", from: "Rep <" + recoveryOwner + ">", to: "Buyer <" + buyer + ">",
		subject: "Ahead of the conference", at: connected.AddDate(0, 0, -10), sent: true,
	}
	stalled := connected.AddDate(0, 0, 13)
	family := gmailNote{
		id: "family", from: "Aunt <aunt@family.example>", to: recoveryOwner,
		subject: "Sunday", at: stalled.Add(time.Hour),
	}
	seedPersonalThread(t, r.e, r.e.Rep1, family.id+"@mail.example", []string{"aunt@family.example"})
	r.mailbox.deliver(append([]gmailNote{beforeTheGap, followUp, family}, newsletters(stalled, 55)...)...)

	resumed := connected.AddDate(0, 0, 14)
	*r.now = resumed
	r.sync(t)

	if !r.activityOf(t, followUp).IsZero() {
		t.Fatal("the follow-up older than the 50 newest was read; the case under test is the one it is not")
	}
	gapEnd := stalled.Add(6 * time.Minute)
	queued := r.recoveries(t)
	if len(queued) != 1 {
		t.Fatalf("the sync that left mail unread queued %d recoveries, want one", len(queued))
	}
	recovery := queued[0]
	if recovery.status != "queued" || !recovery.from.Equal(connected) || !recovery.to.Equal(gapEnd) || recovery.window != nil {
		t.Fatalf("the recovery is %s over %s..%s with window %v, want queued over the gap %s..%s and no window",
			recovery.status, recovery.from, recovery.to, recovery.window, connected, gapEnd)
	}
	if row := r.connectionRow(t); row.UnreadFrom == nil || !row.Recovering {
		t.Fatalf("the owner's connection reads unread from %v, recovering %v; want the gap under recovery", row.UnreadFrom, row.Recovering)
	}
	if !r.owesFollowUp(t, meeting, resumed) {
		t.Fatal("before the recovery, Home did not ask for the follow-up the mailbox has not shown it")
	}
	before := r.captureState(t)

	r.page(t, recovery.id)

	run := r.recoveries(t)[0]
	if run.status != "done" {
		t.Fatalf("the recovery ended %s, want done", run.status)
	}
	var scanned int
	if err := database.WithTx(r.e.Admin(), r.e.Pool, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `SELECT scanned FROM capture_backfill WHERE id = $1`, run.id).Scan(&scanned)
	}); err != nil {
		t.Fatalf("reading what the recovery scanned: %v", err)
	}
	if scanned != 7 {
		t.Errorf("the recovery scanned %d messages, want the 7 inside the gap and none on either side of it", scanned)
	}
	if !r.activityOf(t, beforeTheGap).IsZero() {
		t.Error("the recovery read mail from before the gap")
	}

	recovered := r.activityOf(t, followUp)
	if recovered.IsZero() {
		t.Fatal("the recovery did not file the follow-up the sync left out")
	}
	if got := r.count(t, `SELECT count(*) FROM activity WHERE kind = 'email'`); got != 57 {
		t.Errorf("%d messages after the recovery, want 57: the 50 the sync read and the 7 of the gap, each once", got)
	}
	if got := r.count(t, `SELECT count(*) FROM activity_link WHERE activity_id = $1 AND contact_id = $2`, recovered, contact); got != 1 {
		t.Errorf("the follow-up is linked to its contact %d times, want once", got)
	}
	timeline, _, err := activities.NewStore(r.e.DB()).ListActivities(ownerReader(r.e), activities.ListActivitiesInput{
		EntityType: new("contact"), EntityID: &contact,
	})
	if err != nil {
		t.Fatalf("reading the contact's history as its owner: %v", err)
	}
	if !slices.ContainsFunc(timeline, func(a crmcontracts.Activity) bool { return ids.UUID(a.Id) == recovered }) {
		t.Errorf("the owner does not see the recovered follow-up in the contact's history (%d rows)", len(timeline))
	}
	if r.owesFollowUp(t, meeting, resumed) {
		t.Error("Home still asks for a follow-up the recovery filed")
	}
	if audience, _ := audienceOf(t, r.e, r.activityOf(t, family)); audience != "participants" {
		t.Errorf("the recovery opened mail on a private thread to %q", audience)
	}
	after := r.captureState(t)
	for id, shape := range before {
		if after[id] != shape {
			t.Errorf("the recovery changed mail the sync had already captured: %s became %s", shape, after[id])
		}
	}

	row := r.connectionRow(t)
	if row.UnreadFrom != nil || row.UnreadTo != nil || row.Recovering {
		t.Errorf("after the recovery the connection reads unread %v..%v, recovering %v; want neither", row.UnreadFrom, row.UnreadTo, row.Recovering)
	}
	if row.Backfill == nil || row.Backfill.ID != chosen.ID || row.Backfill.WindowMonths != 3 {
		t.Errorf("the owner's import reads as %+v, want the three months they chose", row.Backfill)
	}
	yields, err := r.registry.BackfillYields(r.owner, capturemod.ProviderMailbox("gmail"), ids.From[ids.UserKind](r.e.Rep1), 3)
	if err != nil || yields.Scanned != int64(chosen.Scanned) {
		t.Errorf("the cost preview reads yields %+v, %v; want the owner's own window's, which scanned %d", yields, err, chosen.Scanned)
	}

	*r.now = resumed.Add(time.Hour)
	r.sync(t)
	if got := len(r.recoveries(t)); got != 1 {
		t.Errorf("%d recoveries after a sync with nothing unread, want the one", got)
	}
}

// An installation caps how far back an import may reach, and a recovery is held
// to it like the owner's own import. The part of the gap older than the cap
// stays unread, and a later sync does not queue it again.
func TestARecoveryReachesNoFurtherBackThanTheImportCap(t *testing.T) {
	t.Parallel()
	connected := time.Date(2025, 6, 1, 9, 0, 0, 0, time.UTC)
	r := newRecoveryEnv(t, connected)
	r.registry.WithMaxBackfillMonths(3)
	r.sync(t)

	resumed := connected.AddDate(1, 0, 0)
	floor := resumed.AddDate(0, -3, 0)
	pastTheCap := gmailNote{
		id: "past-the-cap", from: "Rep <" + recoveryOwner + ">", to: "Buyer <buyer@acme.example>",
		subject: "Older than the cap", at: floor.AddDate(0, 0, -7), sent: true,
	}
	withinTheCap := gmailNote{
		id: "within-the-cap", from: "Rep <" + recoveryOwner + ">", to: "Buyer <buyer@acme.example>",
		subject: "Inside the cap", at: floor.AddDate(0, 0, 7), sent: true,
	}
	r.mailbox.deliver(append([]gmailNote{pastTheCap, withinTheCap}, newsletters(resumed.AddDate(0, 0, -1), 55)...)...)
	*r.now = resumed
	r.sync(t)

	queued := r.recoveries(t)
	if len(queued) != 1 || !queued[0].from.Equal(floor) {
		t.Fatalf("the recoveries are %+v, want one starting at the cap %s", queued, floor)
	}
	r.page(t, queued[0].id)

	if r.activityOf(t, withinTheCap).IsZero() {
		t.Error("the recovery did not read the mail inside the cap")
	}
	if !r.activityOf(t, pastTheCap).IsZero() {
		t.Error("the recovery read mail older than the installation lets any import reach")
	}
	row := r.connectionRow(t)
	if row.UnreadFrom == nil || row.UnreadTo == nil || !row.UnreadFrom.Equal(connected) || !row.UnreadTo.Equal(floor) || row.Recovering {
		t.Errorf("the connection reads unread %v..%v, recovering %v; want %s..%s left for the owner", row.UnreadFrom, row.UnreadTo, row.Recovering, connected, floor)
	}
	*r.now = resumed.Add(time.Hour)
	r.sync(t)
	if got := len(r.recoveries(t)); got != 1 {
		t.Errorf("%d recoveries after a sync, want the one: the part past the cap is not queued again", got)
	}
}

// A three-month cap reaches back to 3 March on 31 May and to 1 March a day
// later. The cap moved and the period did not, so a recovery the owner's import
// stopped is not asked for again.
func TestAStoppedRecoveryIsNotQueuedAgainWhenTheCapMovesBack(t *testing.T) {
	t.Parallel()
	connected := time.Date(2025, 6, 1, 9, 0, 0, 0, time.UTC)
	r := newRecoveryEnv(t, connected)
	r.registry.WithMaxBackfillMonths(3)
	r.sync(t)

	resumed := time.Date(2026, 5, 31, 9, 0, 0, 0, time.UTC)
	r.mailbox.deliver(newsletters(resumed.AddDate(0, 0, -1), 55)...)
	*r.now = resumed
	r.sync(t)
	if got := len(r.recoveries(t)); got != 1 {
		t.Fatalf("%d recoveries after the gap, want one", got)
	}
	r.recoverWindow(t)

	*r.now = time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	r.sync(t)
	runs := r.recoveries(t)
	if len(runs) != 1 || runs[0].status != "cancelled" {
		t.Errorf("the recoveries are %+v, want only the one the owner's import stopped", runs)
	}
}
