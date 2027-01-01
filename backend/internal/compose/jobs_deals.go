// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// River wiring for the deals module's two scheduled passes, alongside the
// per-module job files this package already keeps (jobs_capture.go,
// jobs_retention.go). The adapters are the only code that knows about River;
// the deals correctors stay the River-agnostic seam.
//
// Each pass is a DISPATCHER plus a workspace worker: the dispatcher enumerates
// the fleet and enqueues one job per tenant, and the worker runs that tenant's
// pass. The provenance each worker binds is the provenance the old inline loop
// bound — the actor and the correlation id moved here verbatim, because they
// are what the audit rows this pass writes are recorded against.

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// CloseDateSweepArgs schedules one close-date hygiene pass (INV-CLOSE-PAST).
type CloseDateSweepArgs struct{}

// Kind is the stable job identifier River persists in river_job.
func (CloseDateSweepArgs) Kind() string { return "close_date_sweep" }

// FleetWide marks this as answering for the whole installation: it owns no
// workspace, and walks them itself (jobs.FleetWide, ADR-0103).
func (CloseDateSweepArgs) FleetWide() {}

// FollowUpReconcileArgs schedules one overnight follow-up reconciliation
// pass (features/07 §8a).
type FollowUpReconcileArgs struct{}

// Kind is the stable job identifier River persists in river_job.
func (FollowUpReconcileArgs) Kind() string { return "follow_up_reconcile" }

// FleetWide marks this as answering for the whole installation: it owns no
// workspace, and walks them itself (jobs.FleetWide, ADR-0103).
func (FollowUpReconcileArgs) FleetWide() {}

// closeDateSweepWorker corrects close dates for every live workspace.
//
// One worker where there were two (ADR-0103).
type closeDateSweepWorker struct {
	pool      *pgxpool.Pool
	corrector *deals.CloseDateCorrector
	// closer runs after the dates are corrected, in the same nightly pass, and
	// closes the deals the customer stopped answering.
	closer silentDealCloser
	// verdict runs last: it reads each open deal's evidence and may set its
	// close date, amount or probability, or move its stage.
	verdict dealVerdictPass
}

func (w *closeDateSweepWorker) Work(ctx context.Context, job *river.Job[CloseDateSweepArgs]) error {
	retries := 0
	if job != nil && job.JobRow != nil {
		retries = max(0, job.Attempt-1)
	}
	return jobs.FaultContext(ctx, runInstallationPass(ctx, w.pool, func(ctx context.Context, _ ids.UUID) error { return w.correctWorkspace(ctx, retries) }))
}

// closeDateWorkspaceWorker runs one workspace's pass.
// closeDateSweepActor is the principal the nightly close-date sweep runs as.
// Its run ledger and its corrections to unowned deals are attributed to it. A
// correction to an owned deal is written by Margince acting for the owner.
//
// Declared rather than typed at the call site because the suite asserting that
// attribution names the same principal the worker binds. Two hand-typed copies
// would agree only until one of them moved.
const closeDateSweepActor = "system:close-date"

func (w *closeDateSweepWorker) correctWorkspace(ctx context.Context, retries int) error {
	wsCtx := principal.SystemActing(ctx, closeDateSweepActor)
	// An earlier step that fails also stops the deal check, so the attempt opens
	// before the first one. Every step shares its correlation id.
	report := processorReport{status: processorFailed, retries: retries}
	start := time.Now()
	defer func() {
		recordProcessorAttempt(wsCtx, InstallationDB(w.pool), dealCheckID, CloseDateSweepArgs{}.Kind(), report, 0, start)
	}()
	if err := w.corrector.SweepWorkspace(wsCtx); err != nil {
		return jobs.FaultContext(ctx, err)
	}
	if _, err := w.closer.CloseWorkspace(wsCtx); err != nil {
		return jobs.FaultContext(ctx, err)
	}
	return jobs.FaultContext(ctx, w.verdict.RunWorkspace(wsCtx, &report))
}

// followUpReconcileWorker runs the overnight pass for every live workspace.
//
// One worker where there were two (ADR-0103).
type followUpReconcileWorker struct {
	pool       *pgxpool.Pool
	reconciler *deals.FollowUpReconciler
}

func (w *followUpReconcileWorker) Work(ctx context.Context, _ *river.Job[FollowUpReconcileArgs]) error {
	return jobs.FaultContext(ctx, runInstallationPass(ctx, w.pool, w.reconcileWorkspace))
}

func (w *followUpReconcileWorker) reconcileWorkspace(ctx context.Context, workspace ids.UUID) error {
	wsCtx := ctx
	// The overnight pass acts for no one. Its writes and stagings carry
	// system:overnight, and every read the reconciler makes is scoped by its
	// own query predicate.
	wsCtx = principal.SystemActing(wsCtx, overnightSweep)
	return jobs.FaultContext(ctx, w.reconciler.ReconcileWorkspace(wsCtx))
}
