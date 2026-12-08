// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// The extension job seam, exercised end to end over a real migrated Postgres
// and a real River runner. A composed declaration becomes a cadenced dispatcher
// and a child. The tick runs pinned to the installation's workspace under the
// authority of the job. The two shapes this seam must never run are refused at
// boot.

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/pkg/extension"
)

// testJobDecl is the declaration every suite below composes from. Its cadence
// is deliberately long: RunOnStart is what fires the tick under test, and a
// short interval would let a second one land mid-assertion.
func testJobDecl() extension.JobDeclaration {
	return extension.JobDeclaration{
		Unit:              "jobtest",
		Job:               "refresh",
		Queue:             "default",
		Cadence:           time.Hour,
		DispatcherTimeout: 30 * time.Second,
		Timeout:           30 * time.Second,
		MaxAttempts:       2,
		Tier:              extension.TierAutoExecute,
		RequestedScope:    extension.ScopeRead,
	}
}

// composeJob registers one served extension job and answers the composition
// that serves it, whose own job table declares the job's kinds.
//
// classes are the unit's declared failure vocabulary, and they go through the
// real RegisterExtensions rather than being poked into the job table: only a
// class this installation REGISTERED is honoured on the write path, so a suite
// that registered its own would be proving something about a table nothing in
// production fills that way.
func composeJob(t *testing.T, decl extension.JobDeclaration, handle extension.JobHandler,
	classes ...extension.FailureClass,
) *Extensions {
	t.Helper()
	composed, err := RegisterExtensions(
		[]extension.Extension{{
			Name:           decl.Unit,
			Version:        "0.1.0",
			Description:    "A unit composed by a test.",
			Jobs:           []extension.Job{{Name: decl.Job, Handle: handle}},
			FailureClasses: classes,
		}},
		nil,
		[]extension.JobDeclaration{decl},
	)
	if err != nil {
		t.Fatalf("RegisterExtensions: %v", err)
	}
	return composed
}

// startRunner boots a runner carrying the composition's served jobs and returns
// its completed-job channel. Every core cadence is an hour, so the only ticks
// in flight are the RunOnStart ones.
func startRunner(t *testing.T, pool *pgxpool.Pool, composed *Extensions) (*jobs.Runner, <-chan *river.Event) {
	t.Helper()
	return startRunnerLogging(t, pool, composed, slog.New(slog.DiscardHandler))
}

// startRunnerLogging is startRunner with the process logger under the test's
// control, for the one assertion that is ABOUT what was logged.
func startRunnerLogging(t *testing.T, pool *pgxpool.Pool, composed *Extensions, log *slog.Logger) (*jobs.Runner, <-chan *river.Event) {
	t.Helper()
	return startRunnerWith(t, pool, log, JobRunnerConfig{Extensions: composed})
}

// startRunnerWith is startRunner with the whole runner configuration under the
// test's control.
func startRunnerWith(t *testing.T, pool *pgxpool.Pool, log *slog.Logger, cfg JobRunnerConfig) (*jobs.Runner, <-chan *river.Event) {
	t.Helper()
	runner, err := NewJobRunner(pool, log, cfg)
	if err != nil {
		t.Fatalf("NewJobRunner: %v", err)
	}
	sub, cancelSub := runner.SubscribeCompleted()
	t.Cleanup(cancelSub)
	if err := runner.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(integration.StartedJobRunner(t, runner))
	return runner, sub
}

// seedWorkspaces adds n further live workspaces beside the fixture's and answers
// every live workspace id.
//
// No agent seat is seeded. It used to be, in every workspace, for one reason:
// the dispatcher skipped a tenant it could not resolve one for. Nothing reads a
// seat on this path any more, so seeding one would be a fixture propping up a
// precondition the code no longer has.
func seedWorkspaces(t *testing.T, e *integration.Env, n int) []ids.UUID {
	t.Helper()
	ctx := context.Background()
	// The OWNER connection, not e.Pool: the app pool is workspace-bound and the rows
	// below are the tenant boundary itself, which no tenant may write.
	owner := integration.OwnerConn(t)
	live := []ids.UUID{e.WS}
	for range n {
		ws := ids.NewV7()
		if _, err := owner.Exec(ctx,
			`INSERT INTO installation_state (key, value) VALUES ('installation_company', jsonb_build_object('id', $1::uuid)) ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, ws); err != nil {
			t.Fatalf("seeding workspace: %v", err)
		}
		live = append(live, ws)
	}
	return live
}

// seedAgentSeat writes an installation agent seat and answers its id.
//
// This harness seeds none of its own — `integration.Setup` inserts four ordinary
// members and no migration seeds reference data — so a test whose subject is an
// operator ARCHIVING the seat has to put one there first. Without it the archive
// below matches zero rows and the test passes without ever reaching the state it
// names.
func seedAgentSeat(t *testing.T) ids.UUID {
	t.Helper()
	id := ids.NewV7()
	// The OWNER connection: app_user is written outside any tenant's authority.
	if _, err := integration.OwnerConn(t).Exec(context.Background(),
		`INSERT INTO app_user (id, email, display_name, is_agent, seat_type)
		 VALUES ($1, $2, 'Agent', true, 'full')`, id, id.String()+"@agent.test"); err != nil {
		t.Fatalf("seeding the agent seat: %v", err)
	}
	return id
}

// archiveTheAgentSeat is the operator action under test, and it asserts that it
// LANDED. A silent no-op here is the exact shape that would make the test above
// prove nothing: it would still see the tick run, having never removed the seat.
func archiveTheAgentSeat(t *testing.T, id ids.UUID) {
	t.Helper()
	tag, err := integration.OwnerConn(t).Exec(context.Background(),
		`UPDATE app_user SET status = 'deactivated', archived_at = now()
		  WHERE id = $1 AND is_agent`, id)
	if err != nil {
		t.Fatalf("archiving the agent seat: %v", err)
	}
	if tag.RowsAffected() != 1 {
		t.Fatalf("archiving the agent seat touched %d rows, want 1 — the installation was never in the state this test names", tag.RowsAffected())
	}
}

// awaitRows blocks until the job table holds want rows of kind, or the deadline
// fires. It reads the table rather than the subscription because what is under
// test is how many children the fan-out CREATED, and a subscription only
// reports the ones that also finished.
func awaitRows(t *testing.T, pool *pgxpool.Pool, kind string, want int) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), awaitBudget)
	defer cancel()
	var got int
	for {
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM river_job WHERE kind = $1`, kind).Scan(&got); err != nil {
			t.Fatalf("counting %s rows: %v", kind, err)
		}
		if got >= want {
			return got
		}
		select {
		case <-ctx.Done():
			t.Fatalf("timed out waiting for %d rows of %s; saw %d", want, kind, got)
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// TestDispatcherEnqueuesOneChildForTheInstallation: enablement is directory
// presence, so the tick has no per-tenant switch to consult. An installation
// holds one company. The dispatcher queues one child, and its args name no
// workspace.
func TestDispatcherEnqueuesOneChildForTheInstallation(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	integration.ApplyRiverSchema(t)

	decl := testJobDecl()
	composed := composeJob(t, decl, func(context.Context, extension.Runtime) error { return nil })
	startRunner(t, e.Pool, composed)

	if got := awaitRows(t, e.Pool, decl.ChildKind(), 1); got != 1 {
		t.Fatalf("child rows: got %d, want exactly one for the installation", got)
	}
	var withKey int
	if err := e.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM river_job WHERE kind = $1 AND args ? 'workspace_id'`, decl.ChildKind()).Scan(&withKey); err != nil {
		t.Fatalf("counting rows that name a workspace: %v", err)
	}
	if withKey != 0 {
		t.Fatalf("%d child row(s) name a workspace; the tick is the installation's", withKey)
	}
}

// TestAnInstallationWithNoAgentSeatStillTicks is the whole change, observable
// in one action.
//
// An operator who archives the agent identity used to stop every scheduled
// extension job in the installation — inbound message capture included — and
// the only signal was a gauge. That coupling is gone because the tick no longer
// resolves a seat to name: it answers as the JOB. So the seat is archived here
// and the assertion is that the tick RUNS, with no failed row anywhere.
//
// This test asserted the opposite until the tick stopped needing a seat. Its
// subject did not disappear; its answer inverted, which is why it is rewritten
// rather than deleted.
func TestAnInstallationWithNoAgentSeatStillTicks(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	integration.ApplyRiverSchema(t)
	archiveTheAgentSeat(t, seedAgentSeat(t))

	decl := testJobDecl()
	ticked := make(chan principal.Principal, 1)
	composed := composeJob(t, decl, func(ctx context.Context, _ extension.Runtime) error {
		actor, ok := principal.Actor(ctx)
		if !ok {
			return errors.New("the tick ran with no actor bound")
		}
		select {
		case ticked <- actor:
		default:
		}
		return nil
	})
	startRunner(t, e.Pool, composed)

	awaitRows(t, e.Pool, decl.ChildKind(), 1)

	select {
	case actor := <-ticked:
		// The handler ran, and the authority it ran under names the job. A
		// UserID here would mean a seat crept back in by another route.
		if want := "agent:" + decl.DispatcherKind(); actor.ID != want {
			t.Errorf("the tick acted as %q, want %q", actor.ID, want)
		}
		if actor.UserID != ids.Nil {
			t.Errorf("the tick acted for user %s, want none", actor.UserID)
		}
	case <-time.After(awaitBudget):
		t.Fatal("the child row was enqueued but the unit's handler never ran")
	}

	// And nothing failed on the way. Scoped to these two kinds rather than to
	// river_job as a whole: the table is shared with every other test in the
	// package, so an unscoped count reports another test's expected failure as
	// this one's regression.
	var failed int
	if err := e.Pool.QueryRow(context.Background(), `
		SELECT count(*) FROM river_job
		 WHERE kind = ANY($1)
		   AND (state IN ('discarded', 'retryable') OR errors <> '{}')`,
		[]string{decl.DispatcherKind(), decl.ChildKind()}).Scan(&failed); err != nil {
		t.Fatalf("counting failed rows: %v", err)
	}
	if failed != 0 {
		t.Fatalf("the dispatcher and its child hold %d failed/retrying row(s) with no seat present", failed)
	}
}

// TestChildrenUseByArgsUniqueness pins the unique key of a tick. sweepInsertOpts,
// the shared periodic-pass policy, is ByState only, and workspaceSweepOpts adds
// ByArgs. A tick of a job whose previous tick is still running must not start a
// second one, and the in-flight window is what enforces that.
func TestChildrenUseByArgsUniqueness(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	integration.ApplyRiverSchema(t)

	decl := testJobDecl()
	composed := composeJob(t, decl, func(context.Context, extension.Runtime) error { return nil })

	opts := workspaceSweepOpts(composed.declaredJobs(), decl.ChildKind())
	if !opts.UniqueOpts.ByArgs {
		t.Fatal("the child's insert options do not deduplicate ByArgs")
	}
	if len(opts.UniqueOpts.ByState) == 0 {
		t.Fatal("the child's insert options carry no in-flight state window — a tick would re-enqueue a pass that is still running")
	}
	if sweepInsertOpts().UniqueOpts.ByArgs {
		t.Fatal("sweepInsertOpts now deduplicates ByArgs — this test's premise is that it does not")
	}

	startRunner(t, e.Pool, composed)
	if got := awaitRows(t, e.Pool, decl.ChildKind(), 1); got != 1 {
		t.Fatalf("child rows: got %d, want one for the installation", got)
	}
}

// TestAJobWithNoLiveWorkspaceFailsAndDoesNotRun: the binding is the worker
// middleware, and a job it cannot bind fails with the handler never entered.
func TestAJobWithNoLiveWorkspaceFailsAndDoesNotRun(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	integration.ApplyRiverSchema(t)
	decl := testJobDecl()
	var mu sync.Mutex
	entered := 0
	composed := composeJob(t, decl, func(context.Context, extension.Runtime) error {
		mu.Lock()
		defer mu.Unlock()
		entered++
		return nil
	})
	archiveEveryWorkspace(t)
	runner, _ := startRunner(t, e.Pool, composed)
	if err := runner.Enqueue(context.Background(), extJobWorkspaceArgs{JobKind: decl.ChildKind()}, workspaceSweepOpts(composed.declaredJobs(), decl.ChildKind())); err != nil {
		t.Fatalf("enqueueing the child: %v", err)
	}
	waitUntil(t, func() bool {
		var attempted int
		if err := e.Pool.QueryRow(context.Background(),
			`SELECT count(*) FROM river_job WHERE kind = $1 AND attempt >= 1`, decl.ChildKind()).Scan(&attempted); err != nil {
			t.Fatalf("reading the child's attempts: %v", err)
		}
		return attempted > 0
	}, "the unbound job to be attempted")
	mu.Lock()
	defer mu.Unlock()
	if entered != 0 {
		t.Fatalf("the handler ran %d time(s) with no live workspace; the job must fail before it runs", entered)
	}
}

// TestPanickingTickFailsOneAttemptNotTheWorker: a unit's handler is ordinary
// third-party Go and may panic. What must survive is the runner — the blast
// radius of a bad tick is ONE attempt of ONE workspace's row, and every other
// kind on the same process keeps being worked.
func TestPanickingTickFailsOneAttemptNotTheWorker(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	integration.ApplyRiverSchema(t)
	seedWorkspaces(t, e, 0)

	decl := testJobDecl()
	composed := composeJob(t, decl, func(context.Context, extension.Runtime) error {
		panic("the unit's tick exploded")
	})
	logged := &syncBuffer{}
	runner, sub := startRunnerLogging(t, e.Pool, composed, slog.New(slog.NewJSONHandler(logged, nil)))

	// The row records the failure: River never marks a panicking attempt
	// completed.
	waitUntil(t, func() bool {
		var errs int
		if err := e.Pool.QueryRow(context.Background(),
			`SELECT coalesce(cardinality(errors), 0) FROM river_job WHERE kind = $1 LIMIT 1`,
			decl.ChildKind()).Scan(&errs); err != nil {
			return false
		}
		return errs > 0
	}, "the panicking tick to be recorded as a failed attempt")

	// The stored failure is deliberately NOT the diagnosis: river_job.errors is
	// fleet-visible with no RLS, so jobs.FaultContext replaces an unclassified
	// cause with a fixed sentence, and a third-party unit's panic value is
	// exactly the text that must not land there.
	var stored string
	if err := e.Pool.QueryRow(context.Background(),
		`SELECT errors[1] ->> 'error' FROM river_job WHERE kind = $1 LIMIT 1`,
		decl.ChildKind()).Scan(&stored); err != nil {
		t.Fatalf("reading the stored failure: %v", err)
	}
	if strings.Contains(stored, "exploded") {
		t.Fatalf("a unit's panic value reached the fleet-visible errors column:\n%s", stored)
	}

	// The ATTRIBUTION is in the log, and it is the only thing tick()'s own
	// recover buys over River's — which is what makes this the line that
	// separates testing this seam from testing River. River recovers a
	// panicking worker whatever we do, and `defer rt.release()` runs during
	// unwinding whether or not anything recovers, so everything asserted above
	// would hold against an implementation with no recover at all. What would
	// not hold is a log line naming WHOSE tick panicked: one args type serves
	// every composed job in the process, so River's own report names a shared
	// Go type and a kind string. Delete the recover in tick() and this goes red.
	waitUntil(t, func() bool {
		out := logged.String()
		return strings.Contains(out, `"unit":"jobtest"`) && strings.Contains(out, `"job":"refresh"`)
	}, "the panic to be logged against the unit and the job that raised it")

	// And the WORKER is still working. A close-date sweep enqueued after the
	// panic completes, which it could not if the panic had taken the runner
	// down with it.
	if err := runner.Enqueue(context.Background(), CloseDateSweepArgs{}, nil); err != nil {
		t.Fatalf("enqueueing after the panic: %v", err)
	}
	awaitKindCompleted(t, sub, CloseDateSweepArgs{}.Kind())
}

// TestConfirmFirstJobIsRefusedAtBoot: a job has no caller, so a confirm-first
// tier is a confirmation nobody can ever give. adaptExtensionTool already
// refuses the served-tool equivalent because this surface cannot STAGE the
// approval; the job seam refuses a fortiori — there is no request to hold open
// and no one whose decision would be recorded, so the refusal does not wait on
// a staging seam that may one day be wired.
func TestConfirmFirstJobIsRefusedAtBoot(t *testing.T) {
	t.Parallel()
	decl := testJobDecl()
	decl.Tier = extension.TierConfirmationRequired
	composed, err := RegisterExtensions(
		[]extension.Extension{{Name: decl.Unit, Version: "0.1.0", Description: "A unit composed by a test.", Jobs: []extension.Job{{
			Name: decl.Job, Handle: func(context.Context, extension.Runtime) error { return nil },
		}}}},
		nil, []extension.JobDeclaration{decl})
	if err == nil {
		t.Fatal("the boot accepted a confirm-first job — a tick nobody can be asked about must not be registered")
	}
	// A refused registration answers no composition: a boot that aborts must
	// serve nothing half-applied.
	if composed != nil {
		t.Fatalf("a refused boot answered a composition serving %d job(s)", len(composed.servedJobs()))
	}
}

// TestEgressScopedJobIsRefusedAtBoot: send/enrich on a timer is autonomous
// outbound authority. A served TOOL spending an outbound cap is refused because
// leaving the workspace requires the confirm-first tier this surface cannot
// stage; a JOB cannot hold that tier at all (see above), so the only thing left
// to grant is outbound authority with no human anywhere in the loop.
func TestEgressScopedJobIsRefusedAtBoot(t *testing.T) {
	t.Parallel()
	for _, scope := range []extension.Scope{extension.ScopeSend, extension.ScopeEnrich} {
		t.Run(string(scope), func(t *testing.T) {
			decl := testJobDecl()
			decl.RequestedScope = scope
			composed, err := RegisterExtensions(
				[]extension.Extension{{Name: decl.Unit, Version: "0.1.0", Description: "A unit composed by a test.", Jobs: []extension.Job{{
					Name: decl.Job, Handle: func(context.Context, extension.Runtime) error { return nil },
				}}}},
				nil, []extension.JobDeclaration{decl})
			if err == nil {
				t.Fatalf("the boot accepted a %s-scoped job — a scheduled pass may not leave the workspace", scope)
			}
			if composed != nil {
				t.Fatalf("a refused boot answered a composition serving %d job(s)", len(composed.servedJobs()))
			}
		})
	}
	// The two scopes that do NOT egress still compose, so the refusal above is
	// the egress rule and not a rule against every job.
	decl := testJobDecl()
	decl.RequestedScope = extension.ScopeWrite
	if composeJob(t, decl, func(context.Context, extension.Runtime) error { return nil }) == nil {
		t.Fatal("a write-scoped job composed no composition")
	}
}

// TestOverlappingTicksAreBounded asserts the two bounds rather than inheriting
// them from River's defaults, because both defaults are wrong here: an unset
// attempt cap is a 25-rung ladder on attempt⁴ backoff in place of the
// dispatcher's own tick, and an unset uniqueness window lets every tick stack a
// second pass on a tenant whose first one is still running.
func TestOverlappingTicksAreBounded(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	integration.ApplyRiverSchema(t)
	seedWorkspaces(t, e, 0)
	decl := testJobDecl()
	table := composeJob(t, decl, func(context.Context, extension.Runtime) error { return nil }).declaredJobs()

	// The declared attempt cap reaches the row, not River's ladder.
	spec, ok := table.SpecFor(decl.ChildKind())
	if !ok {
		t.Fatal("the composed child kind is not declared — the seam registered a kind SpecFor cannot answer for")
	}
	if spec.MaxAttempts != decl.MaxAttempts {
		t.Fatalf("child attempt cap: got %d, want the declared %d", spec.MaxAttempts, decl.MaxAttempts)
	}

	inserter, err := jobs.NewInserter(e.Pool, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("NewInserter: %v", err)
	}
	ctx := context.Background()

	// A second DISPATCHER tick while the first is in flight is suppressed: the
	// periodic entry's window is activeSweepStates, which is what reproduced the
	// old ticker's one-pass-at-a-time across replicas.
	for range 2 {
		if err := inserter.Enqueue(ctx, extJobDispatcherArgs{JobKind: decl.DispatcherKind()}, sweepInsertOpts()); err != nil {
			t.Fatalf("enqueueing the dispatcher: %v", err)
		}
	}
	if got := countJobRows(t, e.Pool, decl.DispatcherKind()); got != 1 {
		t.Fatalf("dispatcher rows after two ticks: got %d, want 1 — an in-flight pass must suppress the next", got)
	}

	// And a second child while the first is in flight, which is the same
	// window plus ByArgs.
	child := extJobWorkspaceArgs{JobKind: decl.ChildKind()}
	for range 2 {
		if err := inserter.Enqueue(ctx, child, workspaceSweepOpts(table, decl.ChildKind())); err != nil {
			t.Fatalf("enqueueing the child: %v", err)
		}
	}
	if got := countJobRows(t, e.Pool, decl.ChildKind()); got != 1 {
		t.Fatalf("child rows after two enqueues: got %d, want 1", got)
	}
}

func countJobRows(t *testing.T, pool *pgxpool.Pool, kind string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM river_job WHERE kind = $1`, kind).Scan(&n); err != nil {
		t.Fatalf("counting %s rows: %v", kind, err)
	}
	return n
}

// waitUntil polls a condition to a deadline, the same select-on-ctx shape
// awaitRows above uses: the condition is either a row River writes from
// another goroutine or a mutex-guarded map a job handler mutates on its own
// goroutine, and neither has a channel that reports "now check again" — so
// the wait is bounded by a context deadline and re-armed with time.After
// inside a select, never by an unconditional, uninterruptible time.Sleep.
func waitUntil(t *testing.T, cond func() bool, what string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), awaitBudget)
	defer cancel()
	for {
		if cond() {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("timed out waiting for %s", what)
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// syncBuffer is a writer several River goroutines log into at once. slog gives
// a handler no synchronisation of its own beyond the one write call, and
// bytes.Buffer is not safe for concurrent use.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// TestAComposedJobSnoozesWhileTheInstallationIsPausedAndRunsOnceItIsNot boots
// the real runner with a paused installation. The composed tick must snooze
// without running the unit's handler. Once the pause lifts and the snoozed row
// comes due, the tick runs.
func TestAComposedJobSnoozesWhileTheInstallationIsPausedAndRunsOnceItIsNot(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	integration.ApplyRiverSchema(t)
	seedWorkspaces(t, e, 0)

	var paused atomic.Bool
	paused.Store(true)
	var ticks atomic.Int32
	decl := testJobDecl()
	composed := composeJob(t, decl, func(context.Context, extension.Runtime) error {
		ticks.Add(1)
		return nil
	})
	startRunnerWith(t, e.Pool, slog.New(slog.DiscardHandler), JobRunnerConfig{
		Extensions: composed,
		Paused:     func(context.Context) bool { return paused.Load() },
	})

	var state string
	waitUntil(t, func() bool {
		state, _, _, _ = postponedRow(t, e.Pool, decl.DispatcherKind())
		return state == "scheduled" || state == "completed"
	}, "the dispatcher's first tick to finish or snooze")
	if state != "scheduled" {
		t.Fatalf("the dispatcher row is %q under a paused installation, want scheduled (snoozed)", state)
	}
	if n := ticks.Load(); n != 0 {
		t.Fatalf("the unit's handler ran %d times under a paused installation, want 0", n)
	}
	if n := countJobRows(t, e.Pool, decl.ChildKind()); n != 0 {
		t.Fatalf("the paused dispatcher queued %d children, want 0", n)
	}

	paused.Store(false)
	if _, err := e.Pool.Exec(context.Background(),
		`UPDATE river_job SET scheduled_at = now() WHERE kind = $1 AND state = 'scheduled'`,
		decl.DispatcherKind()); err != nil {
		t.Fatalf("bringing the snoozed tick due: %v", err)
	}
	waitUntil(t, func() bool { return ticks.Load() > 0 }, "the unit's handler to run once the pause lifts")
}
