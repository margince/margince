// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

// WHO owes the reply, and how many promises each contact has missed — against a
// real database, because both answers are produced by SQL and neither can be
// checked any other way.
//
// The ownership walk is four LEFT JOINs and a COALESCE over four aggregates
// inside a statement that already groups. Nothing in the unit lane executes it:
// a wrong join, an arm reading the ungated link table, or a precedence in the
// wrong order all compile, and the store simply returns a different contact.

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// loadEnv is one workspace with two reps who own records between them.
type loadEnv struct {
	owner *pgx.Conn
	pool  *pgxpool.Pool
	ws    ids.UUID
	rep   ids.UUID
	other ids.UUID
}

func setupLoad(t *testing.T) *loadEnv {
	t.Helper()
	emptyDatabase(t)
	return joinLoad(t)
}

// joinLoad adds a second workspace beside the one the test already seeded,
// whose rows stay in place.
func joinLoad(t *testing.T) *loadEnv {
	t.Helper()
	ownerDSN := os.Getenv("MARGINCE_TEST_DSN")
	appDSN := os.Getenv("MARGINCE_TEST_APP_DSN")
	if ownerDSN == "" || appDSN == "" {
		t.Fatal("MARGINCE_TEST_DSN / MARGINCE_TEST_APP_DSN not set — run `make db-up` " +
			"(integration tests fail loudly, they never skip)")
	}
	ctx := context.Background()
	owner, err := pgx.Connect(ctx, ownerDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := owner.Close(context.Background()); err != nil {
			t.Errorf("closing owner connection: %v", err)
		}
	})
	if err := testdb.EnsureSchema(ctx, owner); err != nil {
		t.Fatal(err)
	}
	e := &loadEnv{owner: owner, ws: ids.NewV7(), rep: ids.NewV7(), other: ids.NewV7()}
	if _, err := owner.Exec(ctx, `INSERT INTO installation_state (key, value) VALUES ('installation_company', jsonb_build_object('id', $1::uuid)) ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, e.ws); err != nil {
		t.Fatal(err)
	}
	for _, user := range []ids.UUID{e.rep, e.other} {
		if _, err := owner.Exec(ctx,
			`INSERT INTO app_user (id, email, display_name) VALUES ($1, $2, 'Rep')`,
			user, "rep-"+user.String()+"@load.test"); err != nil {
			t.Fatal(err)
		}
	}
	pool, err := testdb.Pool(ctx, appDSN)
	if err != nil {
		t.Fatal(err)
	}
	testdb.AssertPoolsQuiesced(t)
	e.pool = pool
	return e
}

// as binds the reader at ALL row scope. The board is a team surface, so this is
// the tier that actually reads it — and it keeps these assertions about the
// OWNERSHIP walk rather than about the scope clauses, which have their own
// tests.
func (e *loadEnv) as() context.Context {
	ctx := context.Background()
	ctx = principal.WithCorrelationID(ctx, ids.NewV7())
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + e.rep.String(), UserID: e.rep,
		Permissions: principal.Permissions{
			RoleKeys: []string{"manager"},
			Objects: map[string]principal.ObjectGrant{
				"activity": {Read: true}, "contact": {Read: true},
				"deal": {Read: true}, "company": {Read: true},
				"lead": {Read: true},
			},
			RowScope: principal.RowScopeAll,
		},
	})
}

func (e *loadEnv) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := e.owner.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("seeding: %v", err)
	}
}

// waitFor reads who is waiting and returns the ONE row for the given message.
//
// By id rather than by taking the only row: the lane template is shared across
// this package's tests, so a message another test seeded is present too. An
// assertion over the whole answer would pass or fail on which tests ran.
func (e *loadEnv) waitFor(t *testing.T, activity ids.UUID) WaitingReply {
	t.Helper()
	rows, err := NewStore(database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws))).
		WaitingReplies(e.as(), time.Now())
	if err != nil {
		t.Fatalf("reading who is waiting: %v", err)
	}
	for _, row := range rows {
		if row.ActivityID == activity {
			return row
		}
	}
	t.Fatalf("the seeded wait is absent from %d returned rows — it qualifies on every "+
		"eligibility rule, so its absence is the read and not the fixture", len(rows))
	return WaitingReply{}
}

// seatAddress is the account address setupLoad gives a seat.
func seatAddress(seat ids.UUID) string { return "rep-" + seat.String() + "@load.test" }

// waitAbsent fails when the message is on the team waiting queue.
func (e *loadEnv) waitAbsent(t *testing.T, activity ids.UUID) {
	t.Helper()
	rows, err := NewStore(database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws))).
		WaitingReplies(e.as(), clocktest.Now(t))
	if err != nil {
		t.Fatalf("reading who is waiting: %v", err)
	}
	for _, row := range rows {
		if row.ActivityID == activity {
			t.Fatalf("mail no seat is addressed by is on the team queue: %+v", row)
		}
	}
}

// seedWait writes one unanswered inbound filed under the records given, and
// returns its id. Every rule the eligibility query applies is satisfied here —
// a sales link, inside the horizon, a human sender, no later reply — so what the
// assertions then vary is only the OWNERSHIP.
func (e *loadEnv) seedWait(t *testing.T, subject string, link string, target ids.UUID) ids.UUID {
	t.Helper()
	activity := ids.NewV7()
	e.exec(t, `INSERT INTO activity (id, kind, direction, subject, occurred_at, thread_key, source, captured_by)
		VALUES ($1, 'email', 'inbound', $2, now() - interval '2 days', $3, 'seed', 'system')`,
		activity, subject, "thread-"+activity.String())
	e.exec(t, `INSERT INTO activity_participant (id, activity_id, role, address)
		VALUES ($1, $2, 'from', 'buyer@customer.test')`, ids.NewV7(), activity)
	e.exec(t, `INSERT INTO activity_link (id, activity_id, entity_type, `+link+`)
		VALUES ($1, $2, $3, $4)`, ids.NewV7(), activity, link[:len(link)-3], target)
	return activity
}

func TestAWaitWithoutARecipientDoesNotInheritItsRecordOwner(t *testing.T) {
	e := setupLoad(t)
	contact := ids.NewV7()
	e.exec(t, `INSERT INTO contact (id, full_name, owner_id, source, captured_by)
		VALUES ($1, 'Buyer Contact', $2, 'seed', 'system')`, contact, e.other)
	activity := e.seedWait(t, "Question about pricing", "contact_id", contact)

	// Mail no seat is addressed by is nobody's wait: not the record owner's,
	// and not shared work either.
	e.waitAbsent(t, activity)
}

func TestADealOnTheThreadDoesNotOverrideTheMailRecipient(t *testing.T) {
	e := setupLoad(t)
	contact, deal, company := ids.NewV7(), ids.NewV7(), ids.NewV7()
	e.exec(t, `INSERT INTO company (id, display_name, owner_id, source, captured_by)
		VALUES ($1, 'Customer GmbH', $2, 'seed', 'system')`, company, e.rep)
	e.exec(t, `INSERT INTO contact (id, full_name, owner_id, source, captured_by)
		VALUES ($1, 'Buyer Contact', $2, 'seed', 'system')`, contact, e.rep)
	pipeline, stage := ids.NewV7(), ids.NewV7()
	// Named for its own id: pipeline_name_unique is installation-wide and the
	// lane template is shared across this package, so a fixed name collides with
	// whatever another test in this file seeded first.
	e.exec(t, `INSERT INTO pipeline (id, name) VALUES ($1, $2)`, pipeline, "Pipeline "+pipeline.String())
	e.exec(t, `INSERT INTO stage (id, pipeline_id, name, "position") VALUES ($1, $2, 'Qualified', 1)`,
		stage, pipeline)
	e.exec(t, `INSERT INTO deal (id, name, status, owner_id, company_id, pipeline_id, stage_id, source, captured_by)
		VALUES ($1, 'Zeta renewal', 'open', $2, $3, $4, $5, 'manual', 'system')`,
		deal, e.other, company, pipeline, stage)

	activity := e.seedWait(t, "Contract question", "contact_id", contact)
	e.exec(t, `INSERT INTO activity_participant (id, activity_id, role, address) VALUES ($1,$2,'to',$3)`, ids.NewV7(), activity, "rep-"+e.rep.String()+"@load.test")
	e.exec(t, `INSERT INTO activity_link (id, activity_id, entity_type, deal_id)
		VALUES ($1, $2, 'deal', $3)`, ids.NewV7(), activity, deal)

	if got := e.waitFor(t, activity); got.OwnerID != e.rep {
		t.Fatalf("mail named owner %v, want direct recipient %v rather than deal owner %v", got.OwnerID, e.rep, e.other)
	}
}

// A wait on a record nobody owns names nobody, rather than picking somebody.
func TestAWaitOnAnUnownedRecordNamesNobody(t *testing.T) {
	e := setupLoad(t)
	contact := ids.NewV7()
	e.exec(t, `INSERT INTO contact (id, full_name, source, captured_by)
		VALUES ($1, 'Unowned Buyer', 'seed', 'system')`, contact)
	activity := e.seedWait(t, "Question about pricing", "contact_id", contact)

	e.waitAbsent(t, activity)
}

// The overdue count is per assignee, counts only what is actually late, and
// reports the unassigned pile under the zero id.
func TestOverdueTasksAreCountedPerAssignee(t *testing.T) {
	e := setupLoad(t)
	seed := func(assignee *ids.UUID, due string, done bool) {
		// done_at travels with is_done: the activity_done_at CHECK refuses a
		// finished task with no moment on it.
		var doneAt *time.Time
		if done {
			at := time.Now()
			doneAt = &at
		}
		e.exec(t, `INSERT INTO activity (id, kind, subject, occurred_at, due_at, assignee_id, is_done, done_at, source, captured_by)
			VALUES ($1, 'task', 'A promise', now(), now() + $2::interval, $3, $4, $5, 'seed', 'system')`,
			ids.NewV7(), due, assignee, done, doneAt)
	}
	seed(&e.other, "-2 days", false)
	seed(&e.other, "-1 day", false)
	// Not late yet, so it is not overdue.
	seed(&e.other, "3 days", false)
	// Late but finished, so nobody owes it.
	seed(&e.other, "-5 days", true)
	// Late and nobody's.
	seed(nil, "-4 days", false)

	rows, err := NewStore(database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws))).
		OverdueLoadByAssignee(e.as(), time.Now())
	if err != nil {
		t.Fatalf("counting overdue tasks: %v", err)
	}
	per := map[ids.UUID]int{}
	for _, row := range rows {
		per[row.OwnerID] = row.Overdue
	}
	if per[e.other] != 2 {
		t.Errorf("the colleague was credited with %d overdue tasks, wanted the 2 that are "+
			"open and already late", per[e.other])
	}
	if per[ids.UUID{}] != 1 {
		t.Errorf("the unassigned overdue count was %d, wanted the 1 nobody holds",
			per[ids.UUID{}])
	}
	if _, counted := per[e.rep]; counted {
		t.Error("the reader was credited with overdue tasks they were never assigned")
	}
}

// Linked deal selection stays stable without turning either record owner into a recipient.
func TestAWaitNamesItsRecordWithoutBorrowingEitherOwner(t *testing.T) {
	e := setupLoad(t)
	pipeline, stage := ids.NewV7(), ids.NewV7()
	// Named for its own id: pipeline_name_unique is installation-wide and the
	// lane template is shared across this package, so a fixed name collides with
	// whatever another test in this file seeded first.
	e.exec(t, `INSERT INTO pipeline (id, name) VALUES ($1, $2)`, pipeline, "Pipeline "+pipeline.String())
	e.exec(t, `INSERT INTO stage (id, pipeline_id, name, "position") VALUES ($1, $2, 'Qualified', 1)`,
		stage, pipeline)

	// Two owners, told apart by how their ids sort.
	firstOwner, secondOwner := e.rep, e.other
	if secondOwner.String() < firstOwner.String() {
		firstOwner, secondOwner = secondOwner, firstOwner
	}
	// Two deals, likewise — and the FIRST deal goes to the SECOND owner, which
	// is what makes the two orderings disagree.
	firstDeal, secondDeal := ids.NewV7(), ids.NewV7()
	if secondDeal.String() < firstDeal.String() {
		firstDeal, secondDeal = secondDeal, firstDeal
	}
	e.exec(t, `INSERT INTO deal (id, name, status, owner_id, pipeline_id, stage_id, source, captured_by)
		VALUES ($1, 'First by id', 'open', $2, $3, $4, 'manual', 'system')`,
		firstDeal, secondOwner, pipeline, stage)
	e.exec(t, `INSERT INTO deal (id, name, status, owner_id, pipeline_id, stage_id, source, captured_by)
		VALUES ($1, 'Second by id', 'open', $2, $3, $4, 'manual', 'system')`,
		secondDeal, firstOwner, pipeline, stage)

	activity := e.seedWait(t, "Which deal is this about", "deal_id", firstDeal)
	e.exec(t, `INSERT INTO activity_link (id, activity_id, entity_type, deal_id)
		VALUES ($1, $2, 'deal', $3)`, ids.NewV7(), activity, secondDeal)

	// Addressed to a third seat that owns neither deal, so the owner can only
	// come from the recipient and never from a linked deal.
	addressed := ids.NewV7()
	e.exec(t, `INSERT INTO app_user (id, email, display_name) VALUES ($1, $2, 'Third')`, addressed, seatAddress(addressed))
	e.directlyTo(t, activity, addressed)
	got := e.waitFor(t, activity)
	if got.DealID != firstDeal {
		t.Fatalf("the row named deal %v, wanted the first by id %v — the fixture no longer "+
			"pins the two orderings against each other", got.DealID, firstDeal)
	}
	if got.OwnerID != addressed {
		t.Fatalf("the wait is owned by %v, want its sole addressed seat %v, not a deal owner", got.OwnerID, addressed)
	}
}

func TestAWaitOnAReadableUnownedRecordWithNoRecipientIsNobodys(t *testing.T) {
	e := setupLoad(t)
	contact := ids.NewV7()
	e.exec(t, `INSERT INTO contact (id, full_name, source, captured_by) VALUES ($1, 'Unassigned buyer', 'seed', 'system')`, contact)
	activity := e.seedWait(t, "Question about pricing", "contact_id", contact)
	e.waitAbsent(t, activity)
}

func TestAWaitingRecipientDoesNotRevealAnUnreadableRecordOwner(t *testing.T) {
	e := setupLoad(t)
	contact := ids.NewV7()
	e.exec(t, `INSERT INTO contact (id, full_name, owner_id, source, captured_by) VALUES ($1, 'Private buyer', $2, 'seed', 'system')`, contact, e.other)
	e.exec(t, `UPDATE contact SET visibility='owner', captured_by=$2 WHERE id=$1`, contact, "human:"+e.other.String())
	activity := e.seedWait(t, "Question about pricing", "contact_id", contact)
	visible := ids.NewV7()
	e.exec(t, `INSERT INTO contact (id, full_name, source, captured_by) VALUES ($1, 'Visible unassigned buyer', 'seed', 'system')`, visible)
	e.exec(t, `INSERT INTO activity_link (id, activity_id, entity_type, contact_id) VALUES ($1, $2, 'contact', $3)`, ids.NewV7(), activity, visible)
	ctx := e.as()
	actor, ok := principal.Actor(ctx)
	if !ok {
		t.Fatal("fixture has no reader")
	}
	actor.Permissions.RowScope = principal.RowScopeOwn
	e.exec(t, `UPDATE activity SET kind='email' WHERE id=$1`, activity)
	e.exec(t, `INSERT INTO activity_participant (id, activity_id, role, user_id, address) VALUES ($1, $2, 'to', $3, $4)`, ids.NewV7(), activity, e.rep, "rep-"+e.rep.String()+"@load.test")
	ctx = principal.WithActor(ctx, actor)
	e.exec(t, `UPDATE contact SET owner_id=$2 WHERE id=$1`, visible, e.rep)
	rows, err := NewStore(database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws))).WaitingReplies(ctx, clocktest.Now(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.ActivityID != activity {
			continue
		}
		if !row.OwnerKnown || row.OwnerID != e.rep || row.ContactID != visible {
			t.Fatal("waiting mail must name its direct recipient and only its readable contact")
		}
		return
	}
	t.Fatal("the visible message disappeared with its unreadable contact")
}

func TestAChatWaitDoesNotBorrowTheLinkedContactOwner(t *testing.T) {
	e := setupLoad(t)
	contact := ids.NewV7()
	e.exec(t, `INSERT INTO contact (id,full_name,owner_id,source,captured_by) VALUES ($1,'Chat buyer',$2,'seed','system')`, contact, e.rep)
	activity := e.seedWait(t, "Chat request", "contact_id", contact)
	e.exec(t, `UPDATE activity SET kind='message',channel_provider='telegram' WHERE id=$1`, activity)
	row := e.waitFor(t, activity)
	if !row.OwnerKnown || !row.OwnerID.IsZero() {
		t.Fatal("chat borrowed linked contact owner without personal responsibility evidence")
	}
	rows, err := NewStore(database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws))).WaitingRepliesForOwnerBefore(e.as(), clocktest.Now(t), WaitingPosition{}, e.rep)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.ActivityID == activity {
			t.Fatal("contact ownership put another seat's chat in Mine")
		}
	}
}
