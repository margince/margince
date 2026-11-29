// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integrations

// The three admission guarantees that only a real database can prove, each
// written against a defect that actually shipped:
//
//   - a caller cannot buy enrichment for a contact they may not see;
//   - a run refused on its second credit pool holds NOTHING;
//   - a queued run always has a job to execute it.
//
// None of these can be checked in a unit test. The row scope is a SQL
// predicate, the reservation is several statements under row locks, and the
// hand-off is a constraint on what may be committed together.

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/provider"
)

type runsEnv struct {
	store *Store
	ctx   context.Context
	ws    ids.UUID
	// mine is visible AND writable by the acting principal; theirs is another
	// rep's capture-private contact, which no other seat can read.
	mine   ids.ContactID
	theirs ids.ContactID
	// theirsInBook is the subject the visibility probe could never refuse:
	// another rep's PROMOTED contact. contact is an identity table, so every
	// seat reads it and only the write arm separates them — which is why a run
	// gated on visibility was gated on nothing at all.
	theirsInBook ids.ContactID
	owner        *pgx.Conn
	// provider is the vendor this environment's connection and adapter are
	// for, so a test can name it without restating the fixture's choice.
	provider string
	// enqueued counts durable hand-offs, so a test can prove one happened.
	enqueued int
	// vault and fake are the store's own instances, exposed so the execution
	// tests can seal a credential and read the egress counter.
	vault keyvault.Vault
	fake  *OfflineProvider
}

func setupRuns(t *testing.T, cfg runsConfig) *runsEnv {
	t.Helper()
	ownerDSN := os.Getenv("MARGINCE_TEST_DSN")
	appDSN := os.Getenv("MARGINCE_TEST_APP_DSN")
	if ownerDSN == "" || appDSN == "" {
		t.Fatal("MARGINCE_TEST_DSN / MARGINCE_TEST_APP_DSN not set — run `make db-up` (integration tests fail loudly, they never skip)")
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
	// To head before anything else touches this database: testdb.Pool refuses
	// until EnsureSchema has run, and EnsureSchema still REBUILDS whenever it
	// cannot prove the database is a fresh lane clone — so a seed written
	// before it would be dropped rather than reset.
	if err := testdb.EnsureSchema(ctx, owner); err != nil {
		t.Fatal(err)
	}

	e := &runsEnv{
		ws: ids.NewV7(), owner: owner,
		mine:         ids.New[ids.ContactKind](),
		theirs:       ids.New[ids.ContactKind](),
		theirsInBook: ids.New[ids.ContactKind](),
	}

	if _, err := owner.Exec(ctx, `INSERT INTO installation_state (key, value) VALUES ('installation_company', jsonb_build_object('id', $1::uuid)) ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, e.ws); err != nil {
		t.Fatal(err)
	}
	actor := ids.NewV7()
	if _, err := owner.Exec(ctx, `
		INSERT INTO app_user (id, email, display_name, status)
		VALUES ($1, $2, 'Test Rep', 'active')`, actor, "rep-"+actor.String()+"@example.com"); err != nil {
		t.Fatal(err)
	}
	// A SECOND user, on no shared team, to own the record the acting rep must
	// not reach. An unowned contact will not do: the own-scope predicate is
	// `owner_id IS NULL OR owner_id = me`, so a record nobody owns is visible
	// to everybody by design — the thing that hides a record is somebody
	// ELSE owning it.
	stranger := ids.NewV7()
	if _, err := owner.Exec(ctx, `
		INSERT INTO app_user (id, email, display_name, status)
		VALUES ($1, $2, 'Another Rep', 'active')`, stranger, "other-"+stranger.String()+"@example.com"); err != nil {
		t.Fatal(err)
	}
	for _, p := range []struct {
		id         ids.ContactID
		owner      *ids.UUID
		visibility string
	}{
		{e.mine, &actor, "workspace"},
		{e.theirs, &stranger, "owner"},
		{e.theirsInBook, &stranger, "workspace"},
	} {
		if _, err := owner.Exec(ctx, `
			INSERT INTO contact (id, owner_id, visibility, full_name, source, captured_by)
			VALUES ($1, $2, $3, 'Anna Muster', 'manual', 'human:test')`,
			p.id, p.owner, p.visibility); err != nil {
			t.Fatal(err)
		}
	}
	// The package's tests share one database: a contact left live would take a
	// place in the next test's sweep.
	t.Cleanup(func() {
		if _, err := owner.Exec(context.Background(), `UPDATE contact SET archived_at = now() WHERE id = ANY($1)`,
			[]ids.ContactID{e.mine, e.theirs, e.theirsInBook}); err != nil {
			t.Errorf("archiving the environment's contacts: %v", err)
		}
	})

	// provider_connection is unique per provider — it is installation-owned,
	// so there is exactly one row per provider for the whole database. Upsert
	// rather than insert, so two environments in one test binary do not
	// collide on a table that is deliberately a singleton.
	var connID ids.UUID
	if err := owner.QueryRow(ctx, `
		INSERT INTO provider_connection
		       (id, provider, status, mode, preset, categories, daily_run_limit)
		VALUES ($1, $2, 'connected', 'automatic_on_create', 'full',
		        ARRAY['professional_email','mobile'], NULL)
		ON CONFLICT (provider) DO UPDATE SET status = 'connected'
		RETURNING id`, ids.NewV7(), cfg.providerOf()).Scan(&connID); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx,
		`DELETE FROM provider_connection_budget WHERE connection_id = $1`, connID); err != nil {
		t.Fatal(err)
	}
	for pool, ceiling := range cfg.ceilings {
		if _, err := owner.Exec(ctx, `
			INSERT INTO provider_connection_budget (connection_id, pool, monthly_ceiling)
			VALUES ($1, $2, $3)`, connID, pool, ceiling); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		if _, err := owner.Exec(context.Background(),
			`DELETE FROM provider_connection WHERE id = $1`, connID); err != nil {
			t.Errorf("cleaning the connection: %v", err)
		}
	})

	pool, err := testdb.Pool(ctx, appDSN)
	if err != nil {
		t.Fatal(err)
	}
	// Registered where the pool is handed out, before the test adds any cleanup
	// of its own, so it runs last and sees a package that has genuinely stopped.
	// The pool outlives the test now, so a goroutine still holding a connection
	// would go on writing into the database the NEXT test just reset.
	testdb.AssertPoolsQuiesced(t)

	e.provider = cfg.providerOf()
	e.fake = NewOfflineProvider(0, time.Now).Named(e.provider)
	reg, err := NewRegistry(e.fake)
	if err != nil {
		t.Fatal(err)
	}
	e.vault = keyvault.NewMemory()
	store, err := NewStore(database.BindTo(pool, ids.From[ids.WorkspaceKind](e.ws)),
		e.vault, reg, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	store.WithDomain(
		func(context.Context, pgx.Tx, string) (FenceVerdict, error) {
			return FenceVerdict{Allowed: true}, nil
		},
		nil,
		func(context.Context, pgx.Tx, string) (provider.ContactIdentifiers, error) {
			return cfg.identifiersOf(), nil
		},
	)
	// The requester's company standing. Bound by default to "holds it",
	// because these suites are about budgets, fences and submission and would
	// otherwise all model a rep who cannot read companies. The withheld case
	// has its own fixture.
	store.WithRequesterStanding(func(context.Context, pgx.Tx, string) (bool, error) {
		return !cfg.requesterLacksCompanyRead, nil
	})
	if !cfg.withoutEnqueue {
		store.WithSubmitEnqueue(func(context.Context, pgx.Tx, string, string) error {
			e.enqueued++
			return nil
		})
	}
	e.store = store
	e.ctx = principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + actor.String(), UserID: actor,
		Permissions: principal.Permissions{
			Objects: map[string]principal.ObjectGrant{
				// Update, not Read: a run does not read the subject, it writes
				// bought facts onto them. Read alone is the read_only seat, and
				// what that seat must not do is exactly this.
				"contact": {Read: true, Update: true},
				// The EMPLOYER travels with the subject, and reading it is the
				// company grant's question — SubjectIdentifiers withholds
				// the company name and domain without it, which leaves an
				// otherwise-matchable contact unmatchable. A rep holds this;
				// the fixture simply never needed to say so until the employer
				// read was gated.
				"company": {Read: true},
				// What enrichment COSTS is readable by any seat that may see
				// the connection — a rep asking "are we out of credits" is
				// asking about the installation, not about a contact.
				"integrations": {Read: true},
			},
			// Own-scope on purpose: this is the scope a rep has. A contact is
			// workspace-readable identity, so what the gate must refuse is the
			// other rep's capture-private contact, not merely one they do not own.
			RowScope: principal.RowScopeOwn,
		},
	})
	return e
}

type runsConfig struct {
	ceilings       map[string]int
	withoutEnqueue bool
	// requesterLacksCompanyRead models a run queued by a rep who may not read
	// companies, so the employer must not travel with the subject when
	// the connector re-resolves it under its own system principal.
	requesterLacksCompanyRead bool
	// subjectLastName picks the fake's scenario, which it reads out of the
	// subject's name. Empty means Muster, which succeeds.
	subjectLastName string
	// identifiers replaces what the subject seam returns. Set it to model a
	// record the provider cannot match on; nil means a name with a company,
	// which every rule the shipped adapters declare is satisfied by.
	identifiers *provider.ContactIdentifiers
	// provider names the vendor this environment's connection and adapter are
	// for. Empty means surfe, which is what almost every test wants; a test
	// asserting that something is derived FROM the run sets it, because a
	// fixture carrying one name cannot tell derivation from a hard-coded
	// constant that happens to match.
	provider string
}

// subjectOf is the last name the fake is asked about.
func (c runsConfig) subjectOf() string {
	if c.subjectLastName == "" {
		return "Muster"
	}
	return c.subjectLastName
}

// identifiersOf is what the subject seam returns. The default carries a name
// AND a company, which is what the provider's rules require — so a test that
// does not care about matching gets a subject the lookup can proceed on.
func (c runsConfig) identifiersOf() provider.ContactIdentifiers {
	if c.identifiers != nil {
		return *c.identifiers
	}
	return provider.ContactIdentifiers{
		FirstName: "Anna", LastName: c.subjectOf(), CompanyName: "Example",
	}
}

// providerOf is the vendor an environment runs as.
func (c runsConfig) providerOf() string {
	if c.provider == "" {
		return "surfe"
	}
	return c.provider
}

// The defect: QueueRun checked the role grant but never the row scope, so a
// rep could name any contact id and buy data on a record outside their scope.
func TestQueueRunRefusesASubjectTheCallerCannotSee(t *testing.T) {
	e := setupRuns(t, runsConfig{})

	if _, err := e.store.QueueRun(e.ctx, provider.QueueInput{
		ContactID: e.theirs.String(), Provider: "surfe", Trigger: provider.TriggerManual,
	}); err == nil {
		t.Fatal("queued a paid run for a contact outside the caller's row scope")
	}

	// Nothing was written: the refusal happens before any row exists, so there
	// is no skipped run to explain a purchase that was never authorized.
	var runs int
	if err := e.owner.QueryRow(context.Background(),
		`SELECT count(*) FROM provider_run WHERE contact_id = $1`, e.theirs).Scan(&runs); err != nil {
		t.Fatal(err)
	}
	if runs != 0 {
		t.Errorf("%d run rows exist for an unauthorized subject", runs)
	}

	// The caller's OWN contact still works, so the gate refuses the right thing.
	if _, err := e.store.QueueRun(e.ctx, provider.QueueInput{
		ContactID: e.mine.String(), Provider: "surfe", Trigger: provider.TriggerManual,
	}); err != nil {
		t.Fatalf("a visible subject was refused: %v", err)
	}
}

// The subject a visibility probe can never refuse. contact is an identity table,
// so its owner arm renders TRUE for every seat: another rep's PROMOTED contact
// is readable by the whole workspace, and a run gated on EnsureVisible admitted
// it. The write arm is the only thing that separates two reps on that table, so
// this is the case the old gate could not see — a rep spending the
// installation's credits to land provider claims on a colleague's record.
//
// ErrPermissionDenied exactly, not "an error": the caller was already told this
// contact is theirs to read, so a 404 here would hide nothing and would send
// them looking for a record that is plainly in their list.
func TestQueueRunRefusesASubjectTheCallerMaySeeButNotChange(t *testing.T) {
	e := setupRuns(t, runsConfig{})

	_, err := e.store.QueueRun(e.ctx, provider.QueueInput{
		ContactID: e.theirsInBook.String(), Provider: "surfe", Trigger: provider.TriggerManual,
	})
	if !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("queueing a run on a colleague's readable contact = %v, want ErrPermissionDenied", err)
	}

	// Nothing was bought and nothing was held: the refusal lands before the
	// run row, so no credit is reserved against work nobody authorized.
	if runs := e.runRows(t, e.theirsInBook); runs != 0 {
		t.Errorf("%d run rows exist for a subject the caller cannot change", runs)
	}
	if e.enqueued != 0 {
		t.Errorf("%d submit jobs enqueued for a refused run", e.enqueued)
	}

	// The positive control, and it is not the same as the one above: the caller
	// may still enrich their OWN contact, so the gate narrowed the write scope
	// rather than closing the feature.
	if _, err := e.store.QueueRun(e.ctx, provider.QueueInput{
		ContactID: e.mine.String(), Provider: "surfe", Trigger: provider.TriggerManual,
	}); err != nil {
		t.Fatalf("the caller's own subject was refused: %v", err)
	}
}

// The seat whose entire purpose is that it changes nothing. read_only holds
// contact.read and not contact.update, and the old object gate asked for read —
// so the lowest seat in the product could spend the installation's credits and
// land provider claims on a contact. The row arm cannot catch this one: the
// subject here is the caller's OWN record, and it is the ACTION that is wrong.
func TestQueueRunRefusesASeatThatMayReadContactsButNotChangeThem(t *testing.T) {
	e := setupRuns(t, runsConfig{})

	_, err := e.store.QueueRun(e.readOnlyCtx(), provider.QueueInput{
		ContactID: e.mine.String(), Provider: "surfe", Trigger: provider.TriggerManual,
	})
	if !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("a read-only seat queued a paid run = %v, want ErrPermissionDenied", err)
	}
	if runs := e.runRows(t, e.mine); runs != 0 {
		t.Errorf("%d run rows exist for a seat that may not change the subject", runs)
	}
	if e.enqueued != 0 {
		t.Errorf("%d submit jobs enqueued for a refused run", e.enqueued)
	}
}

// readOnlyCtx is the acting principal with the update grant taken away —
// the seeded read_only seat's shape, on the same user and workspace, so what
// separates it from e.ctx is the one grant under test and nothing else.
func (e *runsEnv) readOnlyCtx() context.Context {
	actor, ok := principal.Actor(e.ctx)
	if !ok {
		panic("the runs environment has no actor to narrow")
	}
	actor.Permissions.Objects = map[string]principal.ObjectGrant{
		"contact":      {Read: true},
		"integrations": {Read: true},
	}
	return principal.WithActor(e.ctx, actor)
}

// runRows counts the provider runs recorded for one subject, which is how each
// refusal above proves it wrote nothing rather than merely answering an error.
func (e *runsEnv) runRows(t *testing.T, contact ids.ContactID) int {
	t.Helper()
	var runs int
	if err := e.owner.QueryRow(context.Background(),
		`SELECT count(*) FROM provider_run WHERE contact_id = $1`, contact).Scan(&runs); err != nil {
		t.Fatal(err)
	}
	return runs
}

// The defect: pools were locked, checked and inserted in one pass, so a run
// refused on its SECOND pool committed the first pool's hold — credits held
// against work that will never happen.
func TestARunRefusedOnItsSecondPoolHoldsNothing(t *testing.T) {
	// email has room; mobile does not. Alphabetical lock order means email is
	// reserved first, so this is exactly the case that used to leak.
	e := setupRuns(t, runsConfig{ceilings: map[string]int{"email": 10, "mobile": 0}})

	run, err := e.store.QueueRun(e.ctx, provider.QueueInput{
		ContactID: e.mine.String(), Provider: "surfe", Trigger: provider.TriggerManual,
	})
	if err != nil {
		t.Fatal(err)
	}
	if run.State != provider.RunSkipped || run.SkipReason != provider.SkipBudgetExhausted {
		t.Fatalf("run is %s/%s, want skipped/budget_exhausted", run.State, run.SkipReason)
	}

	var held int
	if err := e.owner.QueryRow(context.Background(),
		`SELECT count(*) FROM provider_run_reservation WHERE run_id = $1`, run.ID).Scan(&held); err != nil {
		t.Fatal(err)
	}
	if held != 0 {
		t.Errorf("%d reservations survive on a skipped run — the hold is not all-or-nothing, and those credits are lost to the customer's ceiling for the month", held)
	}
}

// The defect: a nil enqueue callback committed a queued run with no job, which
// would occupy the live-run index forever while nothing executed it.
func TestAQueuedRunAlwaysHasAJob(t *testing.T) {
	e := setupRuns(t, runsConfig{withoutEnqueue: true})

	_, err := e.store.QueueRun(e.ctx, provider.QueueInput{
		ContactID: e.mine.String(), Provider: "surfe", Trigger: provider.TriggerManual,
	})
	if err == nil {
		t.Fatal("queued a run with no way to execute it")
	}

	var runs int
	if err := e.owner.QueryRow(context.Background(),
		`SELECT count(*) FROM provider_run WHERE contact_id = $1 AND state = 'queued'`,
		e.mine).Scan(&runs); err != nil {
		t.Fatal(err)
	}
	if runs != 0 {
		t.Errorf("%d inert queued runs committed; each one blocks its subject forever", runs)
	}

	// With the hand-off bound, the same call commits both.
	e2 := setupRuns(t, runsConfig{})
	if _, err := e2.store.QueueRun(e2.ctx, provider.QueueInput{
		ContactID: e2.mine.String(), Provider: "surfe", Trigger: provider.TriggerManual,
	}); err != nil {
		t.Fatal(err)
	}
	if e2.enqueued != 1 {
		t.Errorf("%d jobs enqueued, want 1 — the run and its job commit together or not at all", e2.enqueued)
	}
}

// A record the provider cannot match on is declined before anything is spent,
// and the decline says which fact is missing.
//
// The defect this pins: a contact captured from a calendar invite carries a
// name and an address and nothing else. Sent anyway, the vendor rejects the
// REQUEST with a 400 — which the platform can only read as a provider fault,
// so it marks the whole CONNECTION broken. One unlookupable contact then makes
// every other lookup report "the last call to the provider failed", and the
// sweep re-breaks it on every tick. In the installation that surfaced this,
// 214 of 1045 contacts were in exactly this state.
func TestASubjectWithNothingToMatchOnIsNeverSent(t *testing.T) {
	e := setupRuns(t, runsConfig{identifiers: &provider.ContactIdentifiers{
		FirstName: "Lars", LastName: "Jankowfsky",
	}})

	run, err := e.store.QueueRun(e.ctx, provider.QueueInput{
		ContactID: e.mine.String(), Provider: "surfe", Trigger: provider.TriggerManual,
	})
	if err != nil {
		t.Fatal(err)
	}
	if run.State != provider.RunSkipped || run.SkipReason != provider.SkipNoIdentifiers {
		t.Fatalf("run is %s/%s, want skipped/no_identifiers", run.State, run.SkipReason)
	}
	if e.enqueued != 0 {
		t.Errorf("%d jobs enqueued for a subject the provider cannot look up; each one spends a call that "+
			"comes back a rejection and marks the connection broken", e.enqueued)
	}

	var held int
	if err := e.owner.QueryRow(context.Background(),
		`SELECT count(*) FROM provider_run_reservation WHERE run_id = $1`, run.ID).Scan(&held); err != nil {
		t.Fatal(err)
	}
	if held != 0 {
		t.Errorf("%d reservations held for a run that was never sent, so the customer's ceiling is spent "+
			"on a lookup that never happened", held)
	}
}

// The same guard must not refuse a subject the provider CAN place. Without
// this case the one above passes against a guard that declines everybody,
// which reads as a working feature and silences the lane completely.
func TestASubjectWithACompanyIsStillSent(t *testing.T) {
	e := setupRuns(t, runsConfig{identifiers: &provider.ContactIdentifiers{
		FirstName: "Anna", LastName: "Muster", CompanyDomain: "example.com",
	}})

	run, err := e.store.QueueRun(e.ctx, provider.QueueInput{
		ContactID: e.mine.String(), Provider: "surfe", Trigger: provider.TriggerManual,
	})
	if err != nil {
		t.Fatal(err)
	}
	if run.State != provider.RunQueued {
		t.Fatalf("run is %s/%s, want queued: a last name with a company domain is one of the two "+
			"combinations the provider declares it can match on", run.State, run.SkipReason)
	}
	if e.enqueued != 1 {
		t.Errorf("%d jobs enqueued, want 1", e.enqueued)
	}
}

// A profile link alone is the other rule, and it carries no name at all.
func TestAProfileLinkAloneIsEnoughToBeSent(t *testing.T) {
	e := setupRuns(t, runsConfig{identifiers: &provider.ContactIdentifiers{
		LinkedInURL: "https://www.linkedin.com/in/someone",
	}})

	run, err := e.store.QueueRun(e.ctx, provider.QueueInput{
		ContactID: e.mine.String(), Provider: "surfe", Trigger: provider.TriggerManual,
	})
	if err != nil {
		t.Fatal(err)
	}
	if run.State != provider.RunQueued {
		t.Fatalf("run is %s/%s, want queued: a profile link is the identifier the provider matches on "+
			"most directly, and a subject carrying one needs no name", run.State, run.SkipReason)
	}
}
