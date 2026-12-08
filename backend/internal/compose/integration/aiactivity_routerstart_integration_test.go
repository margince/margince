// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// The router's OPENING announcement, end to end against a real database.
//
// aiactivity_router_integration_test.go proves the settling half: what a call
// turned out to be, once it was over. These prove the half that makes the rail
// worth watching — that the occurrence exists, and says it is working, while
// the model is still being asked.

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/aiactivity"
)

// start announces a summarize call's beginning the way the router does before
// it serves an attempt, and answers the claim it made. The lease is the
// caller's, so a test can pin what the projection derives stale_after from
// rather than restating the router's own arithmetic. Summarize because it is a
// router-reported task every case here reads back; a task the router does not
// report goes through startCall and the meter directly, and asserts the refusal.
func (f *routerFixture) start(t *testing.T, lease time.Duration) ai.RailClaim {
	t.Helper()
	claim, announced := f.meter.AnnounceRailStart(f.ctx, f.startCall(ai.TaskSummarize), lease)
	if !announced {
		t.Fatal("the start of the summarize call was not announced")
	}
	return claim
}

// startCall is the call the router announces a start for: the identity the
// settle will land on and nothing about the outcome, because there is none yet.
func (f *routerFixture) startCall(task ai.Task) ai.Call {
	return ai.Call{
		LogicalCallID: f.corr,
		Task:          task,
		CorrelationID: &f.corr,
	}
}

// The whole point of the change: a rep who asks for a summary sees the work
// while it is happening, not a line that appears already finished.
//
// Asserted as a TRANSITION rather than as two independent states. A test that
// only checked the settled row would pass against a router that never announced
// a start at all — which is exactly the behaviour this replaces.
func TestACallSaysItIsRunningBeforeItSaysWhatItDid(t *testing.T) {
	t.Parallel()
	f := newRouterFixture(t)

	f.start(t, 5*time.Minute)
	f.drain(t)

	live := f.row(t, ai.TaskSummarize)
	if live.State != "running" {
		t.Fatalf("state after the start announcement = %q, want running", live.State)
	}
	if live.StartedAt == nil {
		t.Error("a running occurrence carries no started_at, which ai_task_run_queued_has_no_start forbids for any non-queued state")
	}
	if live.FinishedAt != nil {
		t.Errorf("a running occurrence carries finished_at %s, so the settled feed would order by a finish that has not happened", live.FinishedAt)
	}
	if live.StaleAfter == nil {
		t.Fatal("a running occurrence carries no lease, so a process killed here would claim to be working forever")
	}
	if !live.StaleAfter.After(*live.StartedAt) {
		t.Errorf("lease expires at %s, at or before the start %s — the occurrence is stale the instant it appears", live.StaleAfter, live.StartedAt)
	}

	f.call(t, ai.TaskSummarize, nil)
	f.drain(t)

	settled := f.row(t, ai.TaskSummarize)
	if settled.State != "done" {
		t.Errorf("state after the call settled = %q, want done", settled.State)
	}
	if settled.FinishedAt == nil {
		t.Error("a settled occurrence carries no finished_at")
	}
	if settled.Attempt != live.Attempt {
		t.Errorf("the start announced attempt %d and the settle announced %d — a settle that outranks its own start reopens the occurrence instead of closing it",
			live.Attempt, settled.Attempt)
	}
}

// One line, not two. The start and the settle are the same occurrence, and a
// key that disagreed between them would put a permanently-running row beside
// the finished one — the rail claiming a piece of work is both.
func TestTheStartAndTheSettleAreOneOccurrence(t *testing.T) {
	t.Parallel()
	f := newRouterFixture(t)

	f.start(t, 5*time.Minute)
	f.call(t, ai.TaskSummarize, nil)
	f.drain(t)

	var rows int
	if err := f.env.Pool.QueryRow(t.Context(), `
		SELECT count(*) FROM ai_task_run WHERE source = $1 AND ai_task = $2`,
		"ai_router", string(ai.TaskSummarize)).Scan(&rows); err != nil {
		t.Fatalf("counting the occurrences: %v", err)
	}
	if rows != 1 {
		t.Fatalf("a start and a settle produced %d occurrences, want 1", rows)
	}
}

// The settled row must LOSE its lease. stale_after is what makes a live row
// render stalled, and a settled row that kept one is a finished piece of work
// carrying a deadline it can no longer miss — harmless today only because the
// read derives stalled for live states, which is exactly the kind of guarantee
// that stops being true when somebody widens the arm.
func TestASettledOccurrenceKeepsNoLease(t *testing.T) {
	t.Parallel()
	f := newRouterFixture(t)

	f.start(t, 5*time.Minute)
	f.call(t, ai.TaskSummarize, nil)
	f.drain(t)

	if got := f.row(t, ai.TaskSummarize); got.StaleAfter != nil {
		t.Errorf("a settled occurrence still leases until %s", got.StaleAfter)
	}
}

// The lease the router derived is the lease the projection stores.
//
// Two readings of one value, and nothing else checks they agree: railLease
// computes a duration, the handler turns it into an instant, and a unit test of
// either half passes while the two disagree. A distinctive value rather than
// the five minutes the other tests use, so a projection that ignored the
// emitter's lease and substituted a default of its own would be caught rather
// than accidentally matched.
func TestTheProjectionStoresTheLeaseTheRouterDerived(t *testing.T) {
	t.Parallel()
	f := newRouterFixture(t)
	const lease = 97 * time.Second

	f.start(t, lease)
	f.drain(t)

	got := f.row(t, ai.TaskSummarize)
	if got.StartedAt == nil || got.StaleAfter == nil {
		t.Fatalf("a running occurrence is missing started_at (%v) or stale_after (%v)", got.StartedAt, got.StaleAfter)
	}
	if held := got.StaleAfter.Sub(*got.StartedAt); held != lease {
		t.Errorf("the projection leased the occurrence for %s, and the router asked for %s", held, lease)
	}
}

// A renewal is the same occurrence, believable for longer, and nothing else
// about it may move. The claim the start answered is what the router repeats
// before every further model call, and this is the end-to-end proof that
// repeating it extends the row rather than reopening it: same attempt, same
// start instant, a later lease — and the settle that follows still closes the
// attempt the start opened.
func TestARenewalExtendsTheLeaseAndKeepsTheClaim(t *testing.T) {
	t.Parallel()
	f := newRouterFixture(t)

	claim := f.start(t, 5*time.Minute)
	f.drain(t)
	opened := f.row(t, ai.TaskSummarize)

	f.meter.RenewRailLease(f.ctx, f.startCall(ai.TaskSummarize), claim, 5*time.Minute)
	f.drain(t)

	renewed := f.row(t, ai.TaskSummarize)
	if renewed.State != "running" || renewed.Attempt != opened.Attempt {
		t.Fatalf("state/attempt after the renewal = %s/%d, want running/%d — a renewal that moves either is a new fact, not a longer lease", renewed.State, renewed.Attempt, opened.Attempt)
	}
	if renewed.StartedAt == nil || opened.StartedAt == nil || !renewed.StartedAt.Equal(*opened.StartedAt) {
		t.Errorf("started_at moved from %v to %v on a renewal, so the lease is now aged from an instant the work did not begin at", opened.StartedAt, renewed.StartedAt)
	}
	if renewed.StaleAfter == nil || opened.StaleAfter == nil || !renewed.StaleAfter.After(*opened.StaleAfter) {
		t.Errorf("stale_after after the renewal = %v, not later than the start's %v — the row is no more believable than before", renewed.StaleAfter, opened.StaleAfter)
	}
	// The renewal is measured from now, not from the start: a lease of five
	// minutes must reach at least five minutes past the instant it was made,
	// which is after the start by however long the two announcements were apart.
	if held := renewed.StaleAfter.Sub(*renewed.StartedAt); held < 5*time.Minute {
		t.Errorf("the renewed lease reaches %s past the start, which is less than the %s the renewal itself asked for", held, 5*time.Minute)
	}

	f.call(t, ai.TaskSummarize, nil)
	f.drain(t)
	settled := f.row(t, ai.TaskSummarize)
	if settled.State != "done" || settled.Attempt != opened.Attempt {
		t.Errorf("state/attempt after the settle = %s/%d, want done/%d — the settle no longer closes the attempt the start opened", settled.State, settled.Attempt, opened.Attempt)
	}
}

// A renewal that reaches the projection after the flush settled the call — the
// last rung's renewal, delivered late — must not put a finished piece of work
// back on the rail as running.
func TestARenewalCannotReopenASettledOccurrence(t *testing.T) {
	t.Parallel()
	f := newRouterFixture(t)

	claim := f.start(t, 5*time.Minute)
	f.call(t, ai.TaskSummarize, nil)
	f.drain(t)

	f.meter.RenewRailLease(f.ctx, f.startCall(ai.TaskSummarize), claim, time.Hour)
	f.drain(t)

	got := f.row(t, ai.TaskSummarize)
	if got.State != "done" {
		t.Errorf("state after a late renewal = %q, want done", got.State)
	}
	if got.StaleAfter != nil {
		t.Errorf("a settled occurrence took a lease until %s from a late renewal", got.StaleAfter)
	}
}

// A call outside a correlation scope announces no start, for the same reason it
// announces no settle: storekit.Emit refuses an envelope without a correlation
// id, so the occurrence cannot exist. Opening one anyway would be worse than
// silence — the flush that would close it is refused too, so the row would
// claim to be working until its lease ran out.
func TestAStartOutsideACorrelationScopeIsNotAnnounced(t *testing.T) {
	t.Parallel()
	f := newRouterFixture(t)

	if _, announced := f.meter.AnnounceRailStart(f.ctx, ai.Call{
		LogicalCallID: f.corr,
		Task:          ai.TaskSummarize,
	}, 5*time.Minute); announced {
		t.Fatal("a call with no correlation id reported its start as announced")
	}
	f.drain(t)

	var rows int
	if err := f.env.Pool.QueryRow(t.Context(), `
		SELECT count(*) FROM ai_task_run WHERE source = $1`, "ai_router").Scan(&rows); err != nil {
		t.Fatalf("counting the occurrences: %v", err)
	}
	if rows != 0 {
		t.Fatalf("a call with no correlation id opened %d occurrence(s) that no flush can ever close", rows)
	}
}

// A sub-second lease must still be a lease. The projection reads stale_after as
// the whole answer to "is this row still believable", so a lease that truncated
// to zero seconds would arrive as NO lease — and a running occurrence without
// one is the row that claims to be working forever, which is the single failure
// the lease exists to prevent.
func TestASubSecondLeaseIsStillALease(t *testing.T) {
	t.Parallel()
	f := newRouterFixture(t)

	f.start(t, 500*time.Millisecond)
	f.drain(t)

	got := f.row(t, ai.TaskSummarize)
	if got.StaleAfter == nil {
		t.Fatal("a sub-second lease produced no stale_after, so the occurrence can never read stalled")
	}
	if got.StartedAt == nil || !got.StaleAfter.After(*got.StartedAt) {
		t.Errorf("lease expires at %v, at or before the start %v", got.StaleAfter, got.StartedAt)
	}
}

// A carrier owns the whole occurrence, both ends of it. The router staying
// silent at the settle is already gated; this is the OTHER direction, and it is
// the one a new emitter gets wrong — announcing a start for work whose carrier
// will announce its own puts two writers on one line.
func TestTheRouterAnnouncesNoStartForACarrierOwnedTask(t *testing.T) {
	t.Parallel()
	f := newRouterFixture(t)

	if _, announced := f.meter.AnnounceRailStart(f.ctx, f.startCall(ai.TaskAgentLoop), 5*time.Minute); announced {
		t.Fatal("the router reported a start as announced for a task the agent runner reports")
	}
	f.drain(t)

	var rows int
	if err := f.env.Pool.QueryRow(t.Context(), `
		SELECT count(*) FROM ai_task_run WHERE source = $1`, "ai_router").Scan(&rows); err != nil {
		t.Fatalf("counting the occurrences: %v", err)
	}
	if rows != 0 {
		t.Fatalf("the router announced %d start(s) for a task the agent runner reports", rows)
	}
}

// dbNow reads the DATABASE's clock, which is the one that matters here.
//
// stale_after is stamped from the database (started_at + the lease), and the
// sweep compares it against a cutoff the caller supplies. A cutoff taken from
// the test host compares two clocks, so these assertions would turn on host
// drift rather than on the predicate under test — and would fail on somebody
// else's machine for a reason that has nothing to do with the sweep.
func (f *routerFixture) dbNow(t *testing.T) time.Time {
	t.Helper()
	var now time.Time
	if err := f.env.Pool.QueryRow(t.Context(), `SELECT now()`).Scan(&now); err != nil {
		t.Fatalf("reading the database clock: %v", err)
	}
	return now
}

// sweep closes the router occurrences whose lease ran out before cutoff, the
// way the retention job does. Other sources' cutoff is left at the zero time.
func (f *routerFixture) sweep(t *testing.T, cutoff time.Time) int64 {
	t.Helper()
	closed, err := aiactivity.NewStore(f.env.DB()).CloseAbandonedRuns(f.ctx, cutoff, time.Time{})
	if err != nil {
		t.Fatalf("closing abandoned router occurrences: %v", err)
	}
	return closed
}

// A start that nothing ever settles must not sit on a rep's rail forever.
//
// This is the failure the start announcement CREATES and the reason the sweep
// exists: the router commits its start in its own transaction before the call,
// and the only thing that closes it is a flush that is best-effort by design. A
// flush that times out, or a process killed mid-call, leaves a row that renders
// stalled once its lease expires — and nothing else would ever reach it, because
// the live feed has no time bound and the settled purge only sees settled rows.
func TestAStartNothingSettledIsClosedByTheSweep(t *testing.T) {
	t.Parallel()
	f := newRouterFixture(t)

	// A one-second lease and a cutoff past it, rather than a backdated row: the
	// sweep takes its cutoff from the caller precisely so a test can reach the
	// real predicate without writing state the real writer never writes.
	f.start(t, time.Second)
	f.drain(t)
	if got := f.row(t, ai.TaskSummarize); got.State != "running" {
		t.Fatalf("state before the sweep = %q, want running", got.State)
	}

	if closed := f.sweep(t, f.dbNow(t).Add(time.Hour)); closed != 1 {
		t.Fatalf("the sweep closed %d occurrences, want 1", closed)
	}

	got := f.row(t, ai.TaskSummarize)
	if got.State != "failed" {
		t.Errorf("state after the sweep = %q, want failed", got.State)
	}
	if got.FinishedAt == nil {
		t.Error("the sweep settled the row without a finished_at, which ai_task_run_settled_has_finish forbids")
	}
	if got.StaleAfter != nil {
		t.Errorf("a settled row still leases until %s", got.StaleAfter)
	}
	if got.DegradeReason == nil || *got.DegradeReason != "abandoned" {
		t.Errorf("degrade reason = %v, want the sweep's own closed reason", got.DegradeReason)
	}
}

// The sweep must not close a call that is simply still working. Its whole
// predicate is the lease, and a sweep that ignored it would settle live work
// under a rep's eyes — the opposite failure, and the more visible one.
func TestTheSweepLeavesAnOccurrenceInsideItsLease(t *testing.T) {
	t.Parallel()
	f := newRouterFixture(t)

	f.start(t, time.Hour)
	f.drain(t)

	if closed := f.sweep(t, f.dbNow(t)); closed != 0 {
		t.Fatalf("the sweep closed %d occurrences that are still inside their lease, want 0", closed)
	}
	if got := f.row(t, ai.TaskSummarize); got.State != "running" {
		t.Errorf("state after the sweep = %q, want running — the sweep settled work that is still happening", got.State)
	}
}

// A CARRIER's live occurrence has its own cutoff, apart from the router's. A
// router cutoff however late leaves it; only its own cutoff closes it.
func TestTheSweepClosesACarriersLiveOccurrenceOnlyPastItsOwnCutoff(t *testing.T) {
	t.Parallel()
	f := newRunnerFixture(t)
	ctx := f.env.AgentCtxWithPassport(f.passport.UUID)
	if err := f.runs.EnqueueJob(ctx, f.spec.Name, f.trigger, &f.passport, f.dbNow(t)); err != nil {
		t.Fatalf("enqueuing the run: %v", err)
	}
	if _, created, err := f.runs.StartRun(ctx, f.spec, f.trigger, f.passport); err != nil || !created {
		t.Fatalf("claiming the run: created=%v err=%v", created, err)
	}
	f.drain(t)

	live, _ := f.feed(t)
	if len(live) != 1 {
		t.Fatalf("the runner has %d live occurrences before the sweep, want 1", len(live))
	}

	store := aiactivity.NewStore(f.env.DB())
	farFuture := f.dbNow(t).Add(365 * 24 * time.Hour)
	closed, err := store.CloseAbandonedRuns(ctx, farFuture, time.Time{})
	if err != nil || closed != 0 {
		t.Fatalf("a router cutoff closed %d carrier-owned occurrences (err %v), want 0", closed, err)
	}
	if live, _ = f.feed(t); len(live) != 1 {
		t.Fatalf("the runner has %d live occurrences after the router sweep, want 1", len(live))
	}
	if closed, err = store.CloseAbandonedRuns(ctx, time.Time{}, farFuture); err != nil || closed != 1 {
		t.Fatalf("the carrier cutoff closed %d occurrences (err %v), want 1", closed, err)
	}
	if live, _ = f.feed(t); len(live) != 0 {
		t.Errorf("the runner has %d live occurrences after its own cutoff passed, want 0", len(live))
	}
}
