// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// What keeps a deal's stored standing true.
// A reader may not open what the owner could.
// An owner whose seat cannot be bound loses it; one who cannot sign in keeps it.
// An activity may be relinked away.
// A move may be set aside, working hours changed, or a clock boundary crossed.
// The shared trigger function and the events the consumer reads are held too.

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/dealstanding"
	"github.com/margince/margince/backend/internal/compose/dealstatus"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/events"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// askedDeal is the first English deal that holds a mail asking for something.
func askedDeal(t *testing.T, seeded thirtyDeals) standingDeal {
	t.Helper()
	for _, d := range seeded.fixture {
		if d.lang == "en" && len(d.mails) > 0 {
			return d
		}
	}
	t.Fatal("the fixture holds no deal with a request")
	return standingDeal{}
}

func (x *storedEnv) readAs(t *testing.T, ctx context.Context, dealIDs []ids.UUID) map[ids.UUID]dealstatus.Stored { //nolint:revive // the reader is the argument under test
	t.Helper()
	var docs map[ids.UUID]dealstatus.Stored
	err := database.WithTx(ctx, x.e.Pool, func(tx pgx.Tx) error {
		var err error
		docs, err = x.stored.ReadAsTx(ctx, tx, dealIDs)
		return err
	})
	if err != nil {
		t.Fatalf("reading the stored standings as a reader: %v", err)
	}
	return docs
}

func TestAReaderWhoCannotOpenTheCitedMailGetsNoEvidenceOfIt(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	seeded := seedThirtyDeals(t, e)
	x := newStoredEnv(t, e, seeded.now)
	deal := askedDeal(t, seeded)
	x.recompute(t, []ids.UUID{deal.id})

	owner := x.readAs(t, x.reader, []ids.UUID{deal.id})[deal.id]
	if owner.Source.Kind != dealstatus.SourceRequest || owner.Move == nil {
		t.Fatalf("the owner reads %s with move %v, want a request with a move", owner.Source.Kind, owner.Move)
	}
	for _, mail := range deal.mails {
		e.WsExec(t, `UPDATE activity SET audience = 'participants' WHERE id = $1`, mail)
	}
	colleague := x.readAs(t, e.Admin(), []ids.UUID{deal.id})[deal.id]
	if colleague.Source.Kind != dealstatus.SourceNone || colleague.State != dealstatus.StateWaiting ||
		colleague.Move != nil || len(colleague.Readiness) != 0 || len(colleague.Evidence) != 0 || colleague.DueAt != nil {
		t.Errorf("a reader outside the mail's audience reads %+v, want waiting with no source, move or evidence", colleague)
	}
	if again := x.readAs(t, x.reader, []ids.UUID{deal.id})[deal.id]; again.Source.Kind != dealstatus.SourceRequest {
		t.Errorf("the owner, inside the audience, reads %s after the change, want the request", again.Source.Kind)
	}
}

func TestAnUnresolvedSeatLosesTheStandingAndAnOwnerWhoCannotSignInKeepsIt(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	seeded := seedThirtyDeals(t, e)
	x := newStoredEnv(t, e, seeded.now)
	deal := seeded.fixture[0].id
	stored := func() string {
		return e.WsScalar(t, `SELECT (standing IS NOT NULL)::text FROM deal WHERE id = $1`, deal)
	}

	x.recompute(t, []ids.UUID{deal})
	if stored() != "true" {
		t.Fatal("the deal has no standing to lose")
	}
	x.unseated[e.Rep1] = true
	before := e.WsScalar(t, `SELECT count(*)::text FROM audit_log WHERE entity_id = $1`, deal)
	x.recompute(t, []ids.UUID{deal})
	if stored() != "false" || e.WsScalar(t, `SELECT (standing_boundary_at IS NULL)::text FROM deal WHERE id = $1`, deal) != "true" {
		t.Error("an owner whose seat cannot be resolved keeps the stored standing")
	}
	if after := e.WsScalar(t, `SELECT count(*)::text FROM audit_log WHERE entity_id = $1`, deal); after == before {
		t.Error("clearing the standing left no audit row")
	}

	x.unseated[e.Rep1] = false
	x.recompute(t, []ids.UUID{deal})

	wired := dealstatus.NewStoredStandings(x.svc, e.Deals, compose.DealStandingSeat(e.Pool))
	e.MoveToRole(t, e.Rep1, "rep")
	e.MoveToRole(t, e.Rep2, "rep")
	recomputeWith := func(stored *dealstatus.StoredStandings) {
		t.Helper()
		if err := database.WithTx(x.system, e.Pool, func(tx pgx.Tx) error {
			_, err := stored.RecomputeTx(x.system, tx, []ids.UUID{deal})
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	x.recompute(t, []ids.UUID{deal})
	e.WsExec(t, `UPDATE app_user SET archived_at = now() WHERE id = $1`, e.Rep1)
	recomputeWith(wired)
	if stored() != "true" {
		t.Error("an archived owner's open deal lost its stored standing")
	}
	e.WsExec(t, `UPDATE deal SET owner_id = $2 WHERE id = $1`, deal, e.Rep2)
	e.WsExec(t, `UPDATE app_user SET archived_at = now() WHERE id = $1`, e.Rep2)
	x.unseated[e.Rep2] = false
	recomputeWith(wired)
	if stored() != "true" {
		t.Error("an open deal reassigned to an owner who cannot sign in has no stored standing")
	}
}

func outboxEnvelope(t *testing.T, e *integration.Env, eventType string, entity ids.UUID) events.Envelope {
	t.Helper()
	raw := e.WsScalar(t, `SELECT envelope::text FROM event_outbox WHERE envelope->>'type' = $1 AND envelope->'entity'->>'id' = $2::text
		ORDER BY id DESC LIMIT 1`, eventType, entity)
	var env events.Envelope
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		t.Fatalf("reading the %s event: %v", eventType, err)
	}
	return env
}

func recordingTrigger(t *testing.T, e *integration.Env, queued *[]ids.UUID) *dealstanding.Trigger {
	t.Helper()
	now := clocktest.Now(t)
	enqueue := func(_ context.Context, _ pgx.Tx, deal ids.UUID) error {
		*queued = append(*queued, deal)
		return nil
	}
	return dealstanding.New(e.Pool, e.Deals, enqueue, slog.New(slog.DiscardHandler)).WithClock(func() time.Time { return now })
}

func TestRelinkingAnActivityRecomputesTheDealItLeft(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	seeded := seedThirtyDeals(t, e)
	from := askedDeal(t, seeded)
	mail := from.mails[0]
	to := seeded.fixture[0]
	if to.id == from.id {
		to = seeded.fixture[1]
	}
	if _, err := e.Activities.RelinkActivity(e.Admin(), ids.From[ids.ActivityKind](mail), activities.RelinkActivityInput{
		EntityType: "deal", EntityID: to.id, ReplaceExistingOfType: true,
	}); err != nil {
		t.Fatal(err)
	}
	var queued []ids.UUID
	trigger := recordingTrigger(t, e, &queued)
	if err := trigger.HandleEvent(context.Background(), outboxEnvelope(t, e, "activity.updated", mail)); err != nil {
		t.Fatal(err)
	}
	got := map[ids.UUID]bool{}
	for _, id := range queued {
		got[id] = true
	}
	if !got[to.id] || !got[from.id] {
		t.Errorf("a relink from %s to %s queued %v, want both deals", from.id, to.id, queued)
	}
}

func TestASetAsideMoveIsDroppedFromTheStoredStandingAndQueuesARecompute(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	seeded := seedThirtyDeals(t, e)
	x := newStoredEnv(t, e, seeded.now)
	var queued []ids.UUID
	x.svc.WithStandingQueue(func(_ context.Context, _ pgx.Tx, deal ids.UUID) error {
		queued = append(queued, deal)
		return nil
	})
	live, err := x.svc.CurrentStandings(x.reader, dealIDsOf(seeded.fixture))
	if err != nil {
		t.Fatal(err)
	}
	var deal ids.UUID
	var fingerprint string
	for id, standing := range live {
		if standing.Move.Action != dealstatus.ActionNone && standing.Move.Fingerprint != nil {
			deal, fingerprint = id, *standing.Move.Fingerprint
			break
		}
	}
	if fingerprint == "" {
		t.Fatal("no deal of the fixture has a move to set aside")
	}
	x.recompute(t, []ids.UUID{deal})
	if x.document(t, deal).Move == nil {
		t.Fatal("the deal stores no move before the set-aside")
	}
	if err := x.svc.DismissMove(x.reader, ids.From[ids.DealKind](deal), fingerprint, ""); err != nil {
		t.Fatal(err)
	}
	if len(queued) != 1 || queued[0] != deal {
		t.Errorf("the set-aside queued %v, want the deal %s", queued, deal)
	}
	x.recompute(t, []ids.UUID{deal})
	if doc := x.document(t, deal); doc.Move != nil || !doc.MoveWithheld {
		t.Errorf("after the set-aside the stored move is %+v withheld %v, want none withheld", doc.Move, doc.MoveWithheld)
	}
}

func TestSavingWorkingHoursQueuesARecomputeOfTheMembersOpenDeals(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	seeded := seedThirtyDeals(t, e)
	member := e.As(e.Rep1, []ids.UUID{e.Team1}, integration.AccountRepPerms)
	queuedDeals := func() string {
		return e.WsScalar(t, `SELECT count(DISTINCT args->>'deal_id')::text FROM river_job WHERE kind = 'deal_standing_recompute'`)
	}
	if got := queuedDeals(); got != "0" {
		t.Fatalf("%s recomputes are queued before any change", got)
	}
	save := func(startHour int) {
		t.Helper()
		hours := identity.WorkingHours{StartMinute: startHour * 60, EndMinute: 15 * 60, Days: []int{1, 2, 3, 4}}
		if _, err := compose.IdentityService(e.Pool).SaveMyWorkingHours(member, hours); err != nil {
			t.Fatal(err)
		}
	}
	save(7)
	if got := queuedDeals(); got != "30" {
		t.Errorf("saving working hours queued recomputes of %s deals, want the %d the member owns", got, len(seeded.fixture))
	}
	jobCount := func() string {
		return e.WsScalar(t, `SELECT count(*)::text FROM river_job WHERE kind = 'deal_standing_recompute'`)
	}
	save(8)
	if got := jobCount(); got != "30" {
		t.Errorf("%s recomputes after a second change, want the 30 still waiting to serve it", got)
	}
	e.WsExec(t, `UPDATE river_job SET state = 'running' WHERE kind = 'deal_standing_recompute'`)
	save(9)
	if got := jobCount(); got != "60" {
		t.Errorf("%s recomputes after a change during a run, want 30 running and 30 queued behind them", got)
	}
}

func TestTheDailySweepClearsADealThatLostItsOwner(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	seeded := seedThirtyDeals(t, e)
	x := newStoredEnv(t, e, seeded.now)
	deal := seeded.fixture[0].id
	x.recompute(t, []ids.UUID{deal})
	e.WsExec(t, `UPDATE deal SET owner_id = NULL WHERE id = $1`, deal)
	if err := database.WithTx(x.system, e.Pool, func(tx pgx.Tx) error {
		listed, err := e.Deals.OpenDealsToStandTx(x.system, tx, ids.Nil, 100, false, dealstatus.StandingVersion)
		if err != nil {
			return err
		}
		if !slices.Contains(listed, deal) {
			t.Error("the daily sweep does not list an ownerless deal that holds a standing")
		}
		_, err = x.stored.RecomputeTx(x.system, tx, listed)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if got := e.WsScalar(t, `SELECT (standing IS NULL)::text FROM deal WHERE id = $1`, deal); got != "true" {
		t.Error("the sweep left the standing of a deal with no owner")
	}
}

func TestACrossedClockBoundaryIsRecomputedByTheDueSweep(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	seeded := seedThirtyDeals(t, e)
	x := newStoredEnv(t, e, seeded.now)
	deal := seeded.fixture[0].id
	startsAt := seeded.now.Add(3 * time.Hour)
	subject := "Review call"
	if _, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
		Kind: "meeting", MeetingStatus: new("booked"), Subject: &subject, OccurredAt: &startsAt,
		Links: []activities.ActivityLinkInput{{EntityType: "deal", EntityID: deal}},
	}); err != nil {
		t.Fatal(err)
	}
	x.recompute(t, []ids.UUID{deal})
	if got := e.WsScalar(t, `SELECT standing_boundary_at::text FROM deal WHERE id = $1`, deal); got == "" ||
		e.WsScalar(t, `SELECT (standing_boundary_at = $2)::text FROM deal WHERE id = $1`, deal, startsAt) != "true" {
		t.Fatalf("the boundary is %q, want the meeting's start %v", got, startsAt)
	}
	log := slog.New(slog.DiscardHandler)
	early := dealstanding.NewPasses(e.Pool, x.stored, e.Deals, log).WithClock(func() time.Time { return seeded.now })
	if n, err := early.SweepDue(x.system); err != nil || n != 0 {
		t.Fatalf("a sweep before any boundary recomputed %d deals (%v), want 0", n, err)
	}

	later := startsAt.Add(time.Minute)
	y := newStoredEnv(t, e, later)
	due := dealstanding.NewPasses(e.Pool, y.stored, e.Deals, log).WithClock(func() time.Time { return later })
	if n, err := due.SweepDue(y.system); err != nil || n < 1 {
		t.Fatalf("the sweep after the meeting recomputed %d deals (%v), want the deal", n, err)
	}
	if doc := y.document(t, deal); doc.Source.Kind == dealstatus.SourceMeeting {
		t.Errorf("after the meeting began the deal still cites it: %+v", doc.Source)
	}
	if got := e.WsScalar(t, `SELECT (standing_boundary_at IS NULL OR standing_boundary_at > $2)::text FROM deal WHERE id = $1`, deal, later); got != "true" {
		t.Error("the sweep left the boundary behind the clock")
	}
}

func TestOnlyAStandingOnlyUpdateLeavesTheVersionAlone(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	seeded := seedThirtyDeals(t, e)
	deal := seeded.fixture[0].id
	contact := e.SeedContact(t, "Version probe", &e.Rep1)
	version := func(table string, id ids.UUID) string {
		return e.WsScalar(t, `SELECT version::text FROM `+table+` WHERE id = $1`, id)
	}
	step := func(label, sql string, id ids.UUID, table string, bumps bool) {
		t.Helper()
		before := version(table, id)
		e.WsExec(t, sql, id)
		got := version(table, id)
		if bumped := got != before; bumped != bumps {
			t.Errorf("%s: version %s then %s, bumps = %v want %v", label, before, got, bumped, bumps)
		}
	}
	step("a pure standing update", `UPDATE deal SET standing = '{"v":1}', standing_state = 'waiting', standing_boundary_at = now() WHERE id = $1`, deal, "deal", false)
	step("a real field update", `UPDATE deal SET name = name || ' x' WHERE id = $1`, deal, "deal", true)
	step("a combined update", `UPDATE deal SET name = name || ' y', standing_state = 'review' WHERE id = $1`, deal, "deal", true)
	step("a no-op update", `UPDATE deal SET name = name WHERE id = $1`, deal, "deal", true)
	step("an update of another table", `UPDATE contact SET updated_at = updated_at WHERE id = $1`, contact, "contact", true)
}

// TestEveryEventTheStandingRestsOnReachesItsDeals runs the consumer on one event
// of each type in events.DealStandingTypes.
// A type added to the set with no mapping to its deals fails here.
func TestEveryEventTheStandingRestsOnReachesItsDeals(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	seeded := seedThirtyDeals(t, e)
	deal := askedDeal(t, seeded)
	mail := deal.mails[0]
	contact := ids.MustParse(e.WsScalar(t, `SELECT contact_id::text FROM activity_link WHERE activity_id = $1 AND contact_id IS NOT NULL LIMIT 1`, mail))
	fresh := clocktest.Now(t)
	named := `{"deal_id":"` + deal.id.String() + `"}`
	type arrival struct {
		entityType string
		entity     ids.UUID
		payload    string
		reaches    bool
	}
	byFamily := map[string]func(eventType string) arrival{
		"activity":      func(string) arrival { return arrival{"activity", mail, `{}`, true} },
		"deal":          func(string) arrival { return arrival{"deal", deal.id, `{}`, true} },
		"offer":         func(string) arrival { return arrival{"offer", ids.NewV7(), named, true} },
		"deal_room":     func(string) arrival { return arrival{"deal_room", ids.NewV7(), named, true} },
		"user_timezone": func(string) arrival { return arrival{"user", e.Rep1, `{}`, true} },
		"user":          func(string) arrival { return arrival{"user", e.Rep1, `{"user_id":"` + e.Rep1.String() + `"}`, true} },
		"role":          func(string) arrival { return arrival{"user", e.Rep1, `{"user_id":"` + e.Rep1.String() + `"}`, true} },
		"team":          func(string) arrival { return arrival{"team", e.Team1, `{"user_id":"` + e.Rep1.String() + `"}`, true} },
		"company": func(string) arrival {
			return arrival{"company", ids.NewV7(), `{"changed_fields":{"owner_id":"x"}}`, false}
		},
		"contract": func(string) arrival { return arrival{"contract", ids.NewV7(), `{}`, false} },
		"signal":   func(string) arrival { return arrival{"signal", ids.NewV7(), `{}`, false} },
		"retention": func(eventType string) arrival {
			if eventType == "retention.restricted" {
				return arrival{"activity", mail, `{"action":"restrict","activity_id":"` + mail.String() + `"}`, true}
			}
			return arrival{"activity", mail, `{}`, true}
		},
	}
	for _, eventType := range events.DealStandingTypes.List() {
		family, _, _ := cutFamily(eventType)
		build, known := byFamily[family]
		if !known {
			t.Errorf("%s is in DealStandingTypes and the test has no case for its family %q", eventType, family)
			continue
		}
		a := build(eventType)
		var queued []ids.UUID
		env := events.Envelope{
			EventID: ids.NewV7(), Type: eventType, OccurredAt: fresh,
			Entity: events.EntityRef{Type: a.entityType, ID: a.entity}, Payload: json.RawMessage(a.payload),
		}
		if err := recordingTrigger(t, e, &queued).HandleEvent(context.Background(), env); err != nil {
			t.Errorf("%s: %v", eventType, err)
			continue
		}
		reached := false
		for _, id := range queued {
			reached = reached || id == deal.id
		}
		if reached != a.reaches {
			t.Errorf("%s queued %v, reaches the deal = %v want %v", eventType, queued, reached, a.reaches)
		}
	}
	var queued []ids.UUID
	erased := events.Envelope{
		EventID: ids.NewV7(), Type: "retention.applied", OccurredAt: fresh,
		Entity: events.EntityRef{Type: "contact", ID: contact}, Payload: json.RawMessage(`{}`),
	}
	if err := recordingTrigger(t, e, &queued).HandleEvent(context.Background(), erased); err != nil {
		t.Fatal(err)
	}
	if len(queued) == 0 {
		t.Error("the erasure of a contact on the deal's mail queued no recompute")
	}
}

func cutFamily(eventType string) (string, string, bool) {
	for i := range eventType {
		if eventType[i] == '.' {
			return eventType[:i], eventType[i+1:], true
		}
	}
	return eventType, "", false
}
