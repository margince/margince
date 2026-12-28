// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// The stored standing of a deal, written by dealstatus.StoredStandings and read
// through the deals store. The fixture is the 30 deals of the Home standing test.

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/dealstanding"
	"github.com/margince/margince/backend/internal/compose/dealstatus"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/dealrooms"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/events"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

type storedEnv struct {
	e      *integration.Env
	now    time.Time
	svc    *dealstatus.Service
	stored *dealstatus.StoredStandings
	reader context.Context
	system context.Context
	zone   *time.Location
	// unseated lists owners whose seat cannot be resolved, and reseated the
	// owner whose seat answers for the deals of another.
	unseated map[ids.UUID]bool
	reseated map[ids.UUID]ids.UUID
	perms    principal.Permissions
}

func newStoredEnv(t *testing.T, e *integration.Env, now time.Time) *storedEnv {
	t.Helper()
	perms := integration.AccountRepPerms
	perms.Objects = map[string]principal.ObjectGrant{}
	maps.Copy(perms.Objects, integration.AccountRepPerms.Objects)
	perms.Objects["signal"] = principal.ObjectGrant{Read: true}
	svc := dealstatus.NewService(e.Pool, e.Deals, e.Activities, dealrooms.NewStore(e.DB()), func() time.Time { return now })
	unseated, reseated := map[ids.UUID]bool{}, map[ids.UUID]ids.UUID{}
	seat := func(_ context.Context, _ pgx.Tx, owner ids.UUID) (context.Context, bool, error) {
		if unseated[owner] {
			return nil, false, nil
		}
		teams := []ids.UUID{e.Team1}
		if as, ok := reseated[owner]; ok {
			owner, teams = as, []ids.UUID{e.Team2}
		}
		return e.As(owner, teams, perms), true, nil
	}
	x := &storedEnv{
		e: e, now: now, svc: svc, stored: dealstatus.NewStoredStandings(svc, e.Deals, seat),
		unseated: unseated, reseated: reseated, perms: perms,
		reader: e.As(e.Rep1, []ids.UUID{e.Team1}, perms),
		system: principal.SystemActing(e.Admin(), "system:deal-standing"),
	}
	reads := standingExpectations{t: t, e: e, now: now}
	reads.load()
	x.zone = reads.zone
	return x
}

func (x *storedEnv) recompute(t *testing.T, dealIDs []ids.UUID) int {
	t.Helper()
	changed := 0
	err := database.WithTx(x.system, x.e.Pool, func(tx pgx.Tx) error {
		var err error
		changed, err = x.stored.RecomputeTx(x.system, tx, dealIDs)
		return err
	})
	if err != nil {
		t.Fatalf("recomputing the standings: %v", err)
	}
	return changed
}

func (x *storedEnv) read(t *testing.T, dealIDs []ids.UUID) map[ids.UUID]deals.StoredStanding {
	t.Helper()
	var rows map[ids.UUID]deals.StoredStanding
	err := database.WithTx(x.reader, x.e.Pool, func(tx pgx.Tx) error {
		var err error
		rows, err = x.e.Deals.ReadStandingsTx(x.reader, tx, dealIDs)
		return err
	})
	if err != nil {
		t.Fatalf("reading the stored standings: %v", err)
	}
	return rows
}

// agree checks the whole stored document of each deal against CurrentStandings.
// It reads the owner's standings at the same moment.
// It compares state, due time, source, counts and readiness identities.
// It compares the move with its operands, fingerprint and named contacts, and the citations.
// StateAt must give the same state.
func (x *storedEnv) agree(t *testing.T, label string, dealIDs []ids.UUID) {
	t.Helper()
	want, err := x.svc.CurrentStandings(x.reader, dealIDs)
	if err != nil {
		t.Fatalf("%s: reading the standings: %v", label, err)
	}
	rows := x.read(t, dealIDs)
	for _, id := range dealIDs {
		row, ok := rows[id]
		if !ok {
			t.Errorf("%s: deal %s has no stored standing", label, id)
			continue
		}
		doc, err := dealstatus.DecodeStored(row.Document)
		if err != nil {
			t.Fatal(err)
		}
		x.sameAsLive(t, label, id, doc, want[id])
		if shown := dealstatus.StateAt(x.now, x.zone, doc).State; shown != want[id].State {
			t.Errorf("%s: deal %s StateAt = %s, CurrentStandings = %s", label, id, shown, want[id].State)
		}
		if row.State != string(doc.State) || row.Version != dealstatus.StandingVersion {
			t.Errorf("%s: deal %s columns %s v%d do not repeat the document", label, id, row.State, row.Version)
		}
		if row.BoundaryAt != nil && !row.BoundaryAt.After(x.now) {
			t.Errorf("%s: deal %s stores a boundary %v that is not after now %v", label, id, row.BoundaryAt, x.now)
		}
	}
}

func (x *storedEnv) sameAsLive(t *testing.T, label string, id ids.UUID, got dealstatus.Stored, live dealstatus.Standing) {
	t.Helper()
	name := func(what string) string { return label + ": deal " + id.String() + " " + what }
	if got.State != live.State || got.Owner != live.Owner || got.Source.Kind != live.Source.Kind ||
		got.MoreRequests != live.MoreRequests || got.MoreRequestsAtLeast != live.MoreRequestsAtLeast || got.MoveWithheld != live.MoveWithheld {
		t.Errorf("%s: stored %s/%s/%s more %d(%v) withheld %v, live %s/%s/%s more %d(%v) withheld %v", name("state"),
			got.State, got.Owner, got.Source.Kind, got.MoreRequests, got.MoreRequestsAtLeast, got.MoveWithheld,
			live.State, live.Owner, live.Source.Kind, live.MoreRequests, live.MoreRequestsAtLeast, live.MoveWithheld)
	}
	if (got.Source.ActivityID != nil && *got.Source.ActivityID != live.Source.ActivityID) ||
		(got.Source.ActivityID == nil && live.Source.ActivityID != (ids.UUID{})) {
		t.Errorf("%s cites %v, live cites %v", name("source"), got.Source.ActivityID, live.Source.ActivityID)
	}
	if !sameInstant(got.DueAt, live.DueAt) || !sameInstant(got.EventAt, live.EventAt) || got.DueHasTime != live.DueHasTime {
		t.Errorf("%s stored due %v/%v event %v, live due %v/%v event %v", name("times"),
			got.DueAt, got.DueHasTime, got.EventAt, live.DueAt, live.DueHasTime, live.EventAt)
	}
	if len(got.Readiness) != len(live.Readiness) {
		t.Fatalf("%s stores %d readiness pieces, live %d", name("readiness"), len(got.Readiness), len(live.Readiness))
	}
	for i, piece := range live.Readiness {
		stored := got.Readiness[i]
		if stored.ActivityID != piece.ActivityID || stored.Kind != piece.Kind || !stored.At.Equal(piece.At) ||
			(stored.ContactID == nil) != (piece.ContactID == nil) || (piece.ContactID != nil && *stored.ContactID != *piece.ContactID) {
			t.Errorf("%s piece %d is %+v, live %+v", name("readiness"), i, stored, piece)
		}
	}
	if (got.Move == nil) != (live.Move.Action == dealstatus.ActionNone) {
		t.Fatalf("%s stored move %+v, live action %q", name("move"), got.Move, live.Move.Action)
	}
	cited := map[ids.UUID]bool{}
	for _, evidence := range got.Evidence {
		cited[evidence] = true
	}
	must := func(what string, id ids.UUID) {
		if !cited[id] {
			t.Errorf("%s: evidence %v lacks %s %s", name("citations"), got.Evidence, what, id)
		}
	}
	if live.Source.ActivityID != (ids.UUID{}) {
		must("the source", live.Source.ActivityID)
	}
	for _, piece := range live.Readiness {
		must("a readiness message", piece.ActivityID)
	}
	for _, request := range live.RequestIDs {
		must("a counted request", request)
	}
	if !slices.Equal(got.RequestIDs, live.RequestIDs) {
		t.Errorf("%s counts %v, live %v", name("requests"), got.RequestIDs, live.RequestIDs)
	}
	if got.Pending != nil && got.State != dealstatus.StateSuggested && got.State != dealstatus.StateReview {
		t.Errorf("%s keeps a pending item in state %s", name("pending"), got.State)
	}
	if got.Move == nil {
		return
	}
	if got.Move.Action != live.Move.Action {
		t.Errorf("%s stored %q, live %q", name("move action"), got.Move.Action, live.Move.Action)
	}
	if !sameJSON(got.Move.Arguments, dealstatus.IDArguments(live.Move)) {
		t.Errorf("%s stored operands %v, live ids %v", name("move operands"), got.Move.Arguments, dealstatus.IDArguments(live.Move))
	}
	if (got.Move.Fingerprint == nil) != (live.Move.Fingerprint == nil) || (got.Move.Fingerprint != nil && *got.Move.Fingerprint != *live.Move.Fingerprint) {
		t.Errorf("%s stored %v, live %v", name("move fingerprint"), got.Move.Fingerprint, live.Move.Fingerprint)
	}
	if want := dealstatus.NamedContacts(live.Move); !slices.Equal(got.Move.Contacts, want) {
		t.Errorf("%s stored %v, live %v", name("move contacts"), got.Move.Contacts, want)
	}
	if named, ok := dealstatus.NamedActivity(live.Move); ok {
		must("the move's activity", named)
	}
	for _, cite := range live.Move.Evidence {
		if cite.ActivityId != nil {
			must("move evidence", ids.UUID(*cite.ActivityId))
		}
	}
	for _, contact := range got.Move.Contacts {
		if !slices.Contains(got.Contacts, contact) {
			t.Errorf("%s: the document's contacts %v lack %s", name("contacts"), got.Contacts, contact)
		}
	}
}

func sameJSON(a, b any) bool { //craft:ignore naked-any compares two decoded argument maps by their JSON text
	left, _ := json.Marshal(a)
	right, _ := json.Marshal(b)
	return string(left) == string(right)
}

func sameInstant(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Equal(*b)
}

func dealIDsOf(fixture []standingDeal) []ids.UUID {
	out := make([]ids.UUID, 0, len(fixture))
	for _, d := range fixture {
		out = append(out, d.id)
	}
	return out
}

func TestTheStoredStandingEqualsCurrentStandingsForThirtyDeals(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	seeded := seedThirtyDeals(t, e)
	x := newStoredEnv(t, e, seeded.now)
	dealIDs := dealIDsOf(seeded.fixture)

	if changed := x.recompute(t, dealIDs); changed != len(dealIDs) {
		t.Fatalf("the first recompute changed %d rows, want %d", changed, len(dealIDs))
	}
	x.agree(t, "run one", dealIDs)

	for _, d := range seeded.fixture {
		var cited []ids.UUID
		for i, kind := range d.spec.pieces {
			if i == 0 || !d.spec.together {
				at := standingSent.Add(-time.Duration(seeded.serial) * time.Minute)
				cited = append(cited, seeded.capture(d.id, citedBody(d, kind), activities.OwedVerdictInformsUs, at))
			}
			seedReadiness(t, e, d.id, seeded.company, cited[len(cited)-1], kind, readinessWords[kind][d.lang], standingSent.Add(time.Duration(i)*time.Minute))
		}
	}
	x.recompute(t, dealIDs)
	x.agree(t, "run two", dealIDs)
}

func TestARecomputeFollowsAMailACompletedTaskAndABookedMeeting(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	seeded := seedThirtyDeals(t, e)
	x := newStoredEnv(t, e, seeded.now)
	byName := map[string]ids.UUID{}
	for _, d := range seeded.fixture {
		if d.lang == "en" {
			byName[d.spec.name] = d.id
		}
	}
	quiet, tasked := byName["nothing"], byName["own task tomorrow"]
	all := []ids.UUID{quiet, tasked}
	x.recompute(t, all)
	x.agree(t, "before", all)

	seeded.capture(quiet, "Please send the quote by 14:00.", activities.OwedVerdictAsksUs, standingSent.Add(90*time.Minute))
	x.recompute(t, []ids.UUID{quiet})
	x.agree(t, "after a captured mail", all)
	if doc := x.document(t, quiet); doc.State != dealstatus.StateActNow || doc.Source.Kind != dealstatus.SourceRequest {
		t.Errorf("after the mail the deal stands %s on %s, want act_now on its request", doc.State, doc.Source.Kind)
	}

	task := scalar[ids.UUID](t, e, `SELECT a.id FROM activity a JOIN activity_link l ON l.activity_id = a.id
		WHERE l.deal_id = $1 AND a.kind = 'task'`, tasked)
	// The settlement time only has to follow the task's own last write.
	settled := time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)
	if done, err := e.Activities.CompleteTask(e.Admin(), ids.From[ids.ActivityKind](task), settled); err != nil || !done {
		t.Fatalf("completing the task: done %v, err %v", done, err)
	}
	x.recompute(t, []ids.UUID{tasked})
	x.agree(t, "after a completed task", all)
	if doc := x.document(t, tasked); doc.State != dealstatus.StateWaiting {
		t.Errorf("after the task is done the deal stands %s, want waiting", doc.State)
	}

	startsAt := seeded.now.Add(48 * time.Hour)
	subject := "Review call"
	if _, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
		Kind: "meeting", MeetingStatus: new("booked"), Subject: &subject, OccurredAt: &startsAt,
		Links: []activities.ActivityLinkInput{{EntityType: "deal", EntityID: tasked}},
	}); err != nil {
		t.Fatal(err)
	}
	x.recompute(t, []ids.UUID{tasked})
	x.agree(t, "after a booked meeting", all)
	if doc := x.document(t, tasked); doc.State != dealstatus.StateScheduled || doc.Source.Kind != dealstatus.SourceMeeting {
		t.Errorf("after the booking the deal stands %s on %s, want scheduled on its meeting", doc.State, doc.Source.Kind)
	}
}

func (x *storedEnv) document(t *testing.T, deal ids.UUID) dealstatus.Stored {
	t.Helper()
	row, ok := x.read(t, []ids.UUID{deal})[deal]
	if !ok {
		t.Fatalf("deal %s has no stored standing", deal)
	}
	doc, err := dealstatus.DecodeStored(row.Document)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

type dealRow struct{ version, audits, events, updated string }

func (x *storedEnv) snapshot(t *testing.T, deal ids.UUID) dealRow {
	t.Helper()
	return dealRow{
		version: x.e.WsScalar(t, `SELECT version::text FROM deal WHERE id = $1`, deal),
		updated: x.e.WsScalar(t, `SELECT updated_at::text FROM deal WHERE id = $1`, deal),
		audits:  x.e.WsScalar(t, `SELECT count(*)::text FROM audit_log WHERE entity_id = $1`, deal),
		events:  x.e.WsScalar(t, `SELECT count(*)::text FROM event_outbox WHERE envelope->'entity'->>'id' = $1::text`, deal),
	}
}

func TestCheckingTheSameBuyerRequestLaterLeavesHomeCurrent(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	seeded := seedThirtyDeals(t, e)
	x := newStoredEnv(t, e, seeded.now)
	var deals []ids.UUID
	for _, d := range seeded.fixture {
		deals = append(deals, d.id)
	}
	x.recompute(t, deals)
	later := newStoredEnv(t, e, seeded.now.Add(time.Minute))
	checked := 0
	for _, deal := range deals {
		doc := x.document(t, deal)
		if doc.Move == nil || doc.Move.Basis == nil {
			continue
		}
		checked++
		before := x.snapshot(t, deal)
		if changed := later.recompute(t, []ids.UUID{deal}); changed != 0 || before != x.snapshot(t, deal) {
			t.Errorf("checking the same request again wrote deal %s", deal)
		}
	}
	if checked == 0 {
		t.Fatal("no stored move cited a timed request")
	}
}

func TestARecomputeIsIdempotentAndLeavesTheDealsWriteShapeAlone(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	seeded := seedThirtyDeals(t, e)
	x := newStoredEnv(t, e, seeded.now)
	deal := seeded.fixture[0].id
	before := x.snapshot(t, deal)
	capturedBy := e.WsScalar(t, `SELECT captured_by FROM deal WHERE id = $1`, deal)

	if changed := x.recompute(t, []ids.UUID{deal}); changed != 1 {
		t.Fatalf("the first recompute changed %d rows, want 1", changed)
	}
	computed := e.WsScalar(t, `SELECT standing_computed_at::text FROM deal WHERE id = $1`, deal)
	if changed := x.recompute(t, []ids.UUID{deal}); changed != 0 {
		t.Errorf("the second recompute changed %d rows, want 0", changed)
	}
	if again := e.WsScalar(t, `SELECT standing_computed_at::text FROM deal WHERE id = $1`, deal); again != computed {
		t.Errorf("an unchanged standing was rewritten: computed_at %s, then %s", computed, again)
	}
	// One audit row records the first write, a rewrite of the same document adds
	// none, and no event is emitted, so cg:deal-standing cannot feed itself.
	after := x.snapshot(t, deal)
	wantAudits := strconv.Itoa(atoi(t, before.audits) + 1)
	if after.version != before.version || after.updated != before.updated || after.events != before.events || after.audits != wantAudits {
		t.Errorf("a recompute left %+v, want the version, update time and events of %+v and one more audit row", after, before)
	}
	if got := e.WsScalar(t, `SELECT captured_by FROM deal WHERE id = $1`, deal); got != capturedBy {
		t.Errorf("captured_by is %q after a recompute, want %q", got, capturedBy)
	}
}

func TestAnArchivedDealLosesItsStandingAndAReaderWithoutTheGrantIsRefused(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	seeded := seedThirtyDeals(t, e)
	x := newStoredEnv(t, e, seeded.now)
	deal := seeded.fixture[0].id
	x.recompute(t, []ids.UUID{deal})

	blind := e.As(e.Rep1, []ids.UUID{e.Team1}, principal.Permissions{RowScope: principal.RowScopeOwn})
	err := database.WithTx(blind, e.Pool, func(tx pgx.Tx) error {
		_, err := e.Deals.ReadStandingsTx(blind, tx, []ids.UUID{deal})
		return err
	})
	if !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("a reader without the deal grant got %v, want permission denied", err)
	}

	e.WsExec(t, `UPDATE deal SET archived_at = now() WHERE id = $1`, deal)
	x.recompute(t, []ids.UUID{deal})
	if got := e.WsScalar(t, `SELECT (standing IS NULL)::text FROM deal WHERE id = $1`, deal); got != "true" {
		t.Errorf("an archived deal keeps its stored standing: standing is null = %s", got)
	}
}

func TestTheDealStandingTriggerQueuesTheDealsAnEventMoves(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	seeded := seedThirtyDeals(t, e)
	deal := seeded.fixture[0]
	mail := deal.mails[0]
	var queued []ids.UUID
	enqueue := func(_ context.Context, _ pgx.Tx, deal ids.UUID) error {
		queued = append(queued, deal)
		return nil
	}
	fresh := clocktest.Now(t)
	trigger := dealstanding.New(e.Pool, e.Deals, enqueue, slog.New(slog.DiscardHandler)).WithClock(func() time.Time { return fresh })
	event := func(eventType, entityType string, entity ids.UUID, payload string, at time.Time) events.Envelope {
		return events.Envelope{
			EventID: ids.NewV7(), Type: eventType, OccurredAt: at,
			Entity: events.EntityRef{Type: entityType, ID: entity}, Payload: json.RawMessage(payload),
		}
	}
	cases := []struct {
		name string
		env  events.Envelope
		want []ids.UUID
	}{
		{"a mail filed on the deal", event("activity.captured", "activity", mail, `{}`, fresh), []ids.UUID{deal.id}},
		{"the deal's own stage move", event("deal.stage_changed", "deal", deal.id, `{}`, fresh), []ids.UUID{deal.id}},
		{"an offer sent on the deal", event("offer.sent", "offer", ids.NewV7(), `{"deal_id":"`+deal.id.String()+`"}`, fresh), []ids.UUID{deal.id}},
		{"a room comment on the deal", event("deal_room.comment_posted", "deal_room", ids.NewV7(), `{"deal_id":"`+deal.id.String()+`"}`, fresh), []ids.UUID{deal.id}},
		{"a company edit that leaves the owner", event("company.updated", "company", ids.NewV7(), `{"changed_fields":{"name":"x"}}`, fresh), nil},
		{"a mail older than the backlog window", event("activity.captured", "activity", mail, `{}`, fresh.Add(-30*24*time.Hour)), nil},
		{"an event the standing does not rest on", event("contact.updated", "contact", ids.NewV7(), `{}`, fresh), nil},
	}
	for _, c := range cases {
		queued = nil
		if err := trigger.HandleEvent(context.Background(), c.env); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if len(queued) != len(c.want) || (len(c.want) == 1 && queued[0] != c.want[0]) {
			t.Errorf("%s: queued %v, want %v", c.name, queued, c.want)
		}
	}
}

func atoi(t *testing.T, text string) int {
	t.Helper()
	n, err := strconv.Atoi(text)
	if err != nil {
		t.Fatal(err)
	}
	return n
}
