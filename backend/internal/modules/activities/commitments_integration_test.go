// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

// What the open-promise read discloses, against a real database and a real
// row scope.
//
// Both claims here answer SUCCESSFULLY when they are broken, which is why they
// need a database rather than a string assertion over the built SQL. Delete
// `AND `+visible from attachTaskAbout and every unit test in this package still
// passes — the deal's name simply appears in an answer it should not be in.
// Delete the narrowing gate and a caller learns a project exists by asking
// about its promises. Neither failure raises anything.
//
// The rows are seeded as the table OWNER, so the reads below run against rows
// this store did not write — the shape a real workspace has.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// The names the assertions hunt for. A caller who may not read the deal must
// never be told either of these, and they are distinctive enough that a
// substring search over the whole answer is conclusive.
const (
	hiddenContactName = "Zeta Privatkontakt"
	visibleContactNam = "Ada Lovelace"
	hiddenProjectNam  = "Confidential Zeta rollout"
)

// promiseEnv is one workspace with two reps, and records owned by each.
type promiseEnv struct {
	owner *pgx.Conn
	pool  *pgxpool.Pool
	ws    ids.UUID
	// rep is the caller every read below is made as; other owns the records
	// rep must not see.
	rep   ids.UUID
	other ids.UUID
}

func setupPromises(t *testing.T) *promiseEnv {
	t.Helper()
	db := testdb.New(t)
	ctx := context.Background()
	owner, err := pgx.Connect(ctx, db.OwnerDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := owner.Close(context.Background()); err != nil {
			t.Errorf("closing owner connection: %v", err)
		}
	})
	// A plan that walks the seeded mail can outrun the package's whole budget,
	// and then go test kills the package with no test named. Capped, it fails
	// as the test that ran it.
	if err := testdb.CapStatements(ctx, owner); err != nil {
		t.Fatal(err)
	}

	e := &promiseEnv{owner: owner, ws: ids.NewV7(), rep: ids.NewV7(), other: ids.NewV7()}
	if _, err := owner.Exec(ctx,
		`INSERT INTO installation_state (key, value) VALUES ('installation_company', jsonb_build_object('id', $1::uuid)) ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, e.ws); err != nil {
		t.Fatal(err)
	}
	for _, user := range []ids.UUID{e.rep, e.other} {
		if _, err := owner.Exec(ctx,
			`INSERT INTO app_user (id, email, display_name) VALUES ($1, $2, 'Rep')`, user, "rep-"+user.String()+"@promises.test"); err != nil {
			t.Fatal(err)
		}
	}
	pool, err := testdb.Pool(ctx, db.AppDSN)
	if err != nil {
		t.Fatal(err)
	}
	// Registered where the pool is handed out, before the test adds any cleanup
	// of its own, so it runs last and sees a package that has genuinely stopped.
	testdb.AssertPoolsQuiesced(t)
	e.pool = pool
	return e
}

func TestARunawayStatementFailsAsTheTestThatSentIt(t *testing.T) {
	t.Parallel()
	e := setupPromises(t)
	if capped, setting, err := testdb.StatementsCapped(context.Background(), e.owner); err != nil || !capped {
		t.Fatalf("the owner connection's statement_timeout is %q (%v), want %v", setting, err, testdb.OwnerStatementCeiling)
	}
}

// as binds the rep at OWN row scope — the narrowest real caller, and the one
// for whom every scope clause in this read is non-empty.
func (e *promiseEnv) as() context.Context {
	return e.asWithout("")
}

// asWithout is as() for a role that holds no read grant on object.
func (e *promiseEnv) asWithout(object string) context.Context {
	grants := map[string]principal.ObjectGrant{
		"activity": {Read: true}, "contact": {Read: true},
		"deal": {Read: true}, "project": {Read: true},
		"company": {Read: true}, "lead": {Read: true},
	}
	delete(grants, object)
	ctx := context.Background()
	ctx = principal.WithCorrelationID(ctx, ids.NewV7())
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + e.rep.String(), UserID: e.rep,
		Permissions: principal.Permissions{
			RoleKeys: []string{"rep"},
			Objects:  grants,
			RowScope: principal.RowScopeOwn,
		},
	})
}

// exec runs one owner statement, failing the test on error.
func (e *promiseEnv) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := e.owner.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("seeding: %v", err)
	}
}

// seedSplitTask writes the shape the disclosure rule is about: ONE open task
// linked both to a contact the caller owns and to a capture-private contact
// (visibility='owner') owned by somebody else. A contact is workspace-readable
// identity, so only capture privacy still puts a linked record outside the
// caller's row scope.
//
// The activity gate is an ANY-LINK rule, so the visible contact makes the task
// readable — and that is correct. What must not follow is being told the name
// of the private contact on the other link.
func (e *promiseEnv) seedSplitTask(t *testing.T) (taskID, hiddenContactID ids.UUID) {
	t.Helper()
	contactID := ids.NewV7()
	hiddenContactID, taskID = ids.NewV7(), ids.NewV7()

	e.exec(t, `INSERT INTO contact (id, full_name, owner_id, source, captured_by)
		VALUES ($1, $2, $3, 'seed', 'system')`, contactID, visibleContactNam, e.rep)
	// Captured privately by the OTHER rep, so nobody else can read it.
	e.exec(t, `INSERT INTO contact (id, full_name, owner_id, visibility, source, captured_by)
		VALUES ($1, $2, $3, 'owner', 'seed', 'system')`, hiddenContactID, hiddenContactName, e.other)

	e.exec(t, `INSERT INTO activity (id, kind, subject, occurred_at, due_at, assignee_id, is_done, source, captured_by)
		VALUES ($1, 'task', 'Renew the Zeta contract', now(), now() - interval '2 days',
			$2, false, 'seed', 'system')`, taskID, e.rep)
	e.exec(t, `INSERT INTO activity_link (id, activity_id, entity_type, contact_id)
		VALUES ($1, $2, 'contact', $3)`, ids.NewV7(), taskID, contactID)
	e.exec(t, `INSERT INTO activity_link (id, activity_id, entity_type, contact_id)
		VALUES ($1, $2, 'contact', $3)`, ids.NewV7(), taskID, hiddenContactID)
	return taskID, hiddenContactID
}

// A task reachable through a visible contact is readable in full. Being told
// what ELSE it is about is a second question, and the answer to it is bounded
// by the caller's scope on each linked record — not by the task's.
func TestAPromiseNamesOnlyTheRecordsItsReaderMaySee(t *testing.T) {
	t.Parallel()
	e := setupPromises(t)
	taskID, hiddenContactID := e.seedSplitTask(t)

	tasks, _, err := NewStore(database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws))).ListOpenTasks(e.as(), ListOpenTasksInput{})
	if err != nil {
		t.Fatalf("listing open tasks: %v", err)
	}

	var found *OpenTask
	for i := range tasks {
		if tasks[i].ID == taskID {
			found = &tasks[i]
		}
	}
	if found == nil {
		t.Fatal("the task linked to a contact the caller owns is missing — the any-link " +
			"rule makes it readable, so this test would prove nothing about what it names")
	}

	named := map[string]string{}
	for _, about := range found.About {
		named[about.EntityID.String()] = about.Name
	}
	if _, told := named[hiddenContactID.String()]; told {
		t.Errorf("the answer names another rep's capture-private contact (%s) — an activity readable "+
			"through one visible link does not license disclosing the others", hiddenContactID)
	}
	for id, name := range named {
		if name == hiddenContactName {
			t.Errorf("the answer carries the private contact's NAME against %s, which is the "+
				"disclosure the link-visibility clause exists to prevent", id)
		}
	}
	// And the visible half IS named, or the assertions above would pass over an
	// answer that simply carries nothing.
	if !strings.Contains(strings.Join(namesIn(named), "|"), visibleContactNam) {
		t.Errorf("the answer names none of the records the caller CAN see (%v) — the "+
			"projection is empty, so its filtering proved nothing", named)
	}
}

// Narrowing to a record is a question about that record. A caller who may not
// read it is answered not-found, the same as for an id that names nothing —
// otherwise the reply "here are its promises" is itself the disclosure.
func TestNarrowingToAnUnreadableRecordAnswersNotFound(t *testing.T) {
	t.Parallel()
	e := setupPromises(t)
	hiddenCompanyID, taskID := ids.NewV7(), ids.NewV7()
	// Another rep's unpromoted capture: capture privacy holds it to its own
	// owner, and every other shareable record type is read by every seat
	// (platform/auth tableclass.go), so this is the narrowing target a caller
	// can genuinely not reach.
	e.exec(t, `INSERT INTO company (id, display_name, owner_id, visibility, source, captured_by)
		VALUES ($1, 'Zeta GmbH', $2, 'owner', 'seed', 'system')`, hiddenCompanyID, e.other)
	// The task is assigned to the CALLER, so nothing about the task itself is
	// what hides it — only the company the sweep is narrowed to.
	e.exec(t, `INSERT INTO activity (id, kind, subject, occurred_at, due_at, assignee_id, is_done, source, captured_by)
		VALUES ($1, 'task', 'Ship the Zeta rollout', now(), now(), $2, false, 'seed', 'system')`,
		taskID, e.rep)
	e.exec(t, `INSERT INTO activity_link (id, activity_id, entity_type, company_id)
		VALUES ($1, $2, 'company', $3)`, ids.NewV7(), taskID, hiddenCompanyID)

	companyType := "company"
	_, _, err := NewStore(database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws))).ListOpenTasks(e.as(), ListOpenTasksInput{
		EntityType: &companyType, EntityID: &hiddenCompanyID,
	})
	if !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("narrowing to another rep's unpromoted capture → %v, want ErrNotFound — an "+
			"answer of any kind tells the caller the company is there", err)
	}
}

// Row scope reads every shared company, so only the object grant keeps a role
// from asking which promises a company it may not open holds. The narrowing is
// refused as an object denial, and the same question with the grant answers.
func TestNarrowingToARecordTypeTheRoleMayNotReadIsRefused(t *testing.T) {
	t.Parallel()
	e := setupPromises(t)
	companyID, taskID := ids.NewV7(), ids.NewV7()
	e.exec(t, `INSERT INTO company (id, display_name, owner_id, source, captured_by)
		VALUES ($1, 'Acme GmbH', $2, 'seed', 'system')`, companyID, e.other)
	e.exec(t, `INSERT INTO activity (id, kind, subject, occurred_at, due_at, assignee_id, is_done, source, captured_by)
		VALUES ($1, 'task', 'Send Acme the renewal', now(), now(), $2, false, 'seed', 'system')`,
		taskID, e.rep)
	e.exec(t, `INSERT INTO activity_link (id, activity_id, entity_type, company_id)
		VALUES ($1, $2, 'company', $3)`, ids.NewV7(), taskID, companyID)

	store := NewStore(database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws)))
	companyType := "company"
	in := ListOpenTasksInput{EntityType: &companyType, EntityID: &companyID}
	tasks, _, err := store.ListOpenTasks(e.as(), in)
	if err != nil {
		t.Fatalf("narrowing to a shared company with the company grant: %v", err)
	}
	if len(tasks) != 1 {
		t.Fatalf("narrowing to the company with the grant answered %d tasks, want its one promise", len(tasks))
	}
	if _, _, err := store.ListOpenTasks(e.asWithout("company"), in); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("narrowing to a company without the company grant → %v, want ErrPermissionDenied", err)
	}
}

// namesIn is the map's values, for the containment assertion above.
func namesIn(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

// A per-deal read of open tasks keeps one family of system work and the deal
// owner's seat, both applied before the limit.
func TestOpenTasksOnADealKeepTheNamedSourceAndTheOwnersSeat(t *testing.T) {
	t.Parallel()
	e := setupPromises(t)
	pipeline, stage, deal := ids.NewV7(), ids.NewV7(), ids.NewV7()
	e.exec(t, `INSERT INTO pipeline (id, name) VALUES ($1, $2)`, pipeline, "Pipeline "+pipeline.String())
	e.exec(t, `INSERT INTO stage (id, pipeline_id, name, "position") VALUES ($1, $2, 'Qualified', 1)`, stage, pipeline)
	e.exec(t, `INSERT INTO deal (id, name, status, owner_id, pipeline_id, stage_id, source, captured_by)
		VALUES ($1, 'Source deal', 'open', $2, $3, $4, 'manual', 'system')`, deal, e.rep, pipeline, stage)
	task := func(source string, assignee *ids.UUID, dueDays int) ids.UUID {
		id := ids.NewV7()
		e.exec(t, `INSERT INTO activity (id, kind, subject, occurred_at, due_at, assignee_id, is_done, source, source_system, captured_by)
			VALUES ($1, 'task', 'Task', now(), now() + make_interval(days => $2), $3, false, 'seed', NULLIF($4, ''), 'system')`,
			id, dueDays, assignee, source)
		e.exec(t, `INSERT INTO activity_link (id, activity_id, entity_type, deal_id) VALUES ($1, $2, 'deal', $3)`, ids.NewV7(), id, deal)
		return id
	}
	mine, theirs := e.rep, e.other
	other := task("assurance", &mine, 1)
	task("no_activity_reminder", &theirs, 2)
	review := task("no_activity_reminder", &mine, 9)
	unassigned := task("check_in_cadence", nil, 10)

	dealType := "deal"
	store := NewStore(database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws)))
	got, _, err := store.ListOpenTasks(e.as(), ListOpenTasksInput{
		EntityType: &dealType, EntityID: &deal, Limit: 2,
		OnlySourceSystems:  []string{"no_activity_reminder", "check_in_cadence"},
		AssignedToOrNobody: &mine,
	})
	if err != nil {
		t.Fatal(err)
	}
	var found []ids.UUID
	for _, row := range got {
		found = append(found, row.ID)
	}
	if len(found) != 2 || found[0] != review || found[1] != unassigned {
		t.Fatalf("read %v, want the owner's review %v then the unassigned reminder %v (not %v or a colleague's)", found, review, unassigned, other)
	}
}
