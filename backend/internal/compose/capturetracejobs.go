// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The trace sweep's two job kinds: a cadenced dispatcher that enumerates the
// live fleet, and a workspace child that deletes one tenant's tail.
//
// Two rather than one for the reason every fan-out here is two: a kind that
// both ticks on a clock and carries a tenant has no honest answer for whose
// data the tick touched.

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/compose/channelcredentialreap"
	"github.com/margince/margince/backend/internal/compose/chatclarify"
	"github.com/margince/margince/backend/internal/compose/tracesweep"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/jobs"
)

// traceRetention is the window the sweep enforces, and the same one the read
// applies. They are one constant so a change cannot leave the API showing rows
// the sweep has already decided to delete, or hiding rows it still holds.
const traceRetention = capture.TraceWindowHours * time.Hour

// CaptureTraceSweepArgs runs one fleet-wide trace sweep.
type CaptureTraceSweepArgs struct{}

// Kind is the stable job identifier River persists in river_job.
func (CaptureTraceSweepArgs) Kind() string { return "capture_trace_sweep" }

// FleetWide marks this as answering for the whole installation: it owns no
// workspace, and walks them itself (jobs.FleetWide, ADR-0103).
func (CaptureTraceSweepArgs) FleetWide() {
	// Intentionally empty: jobs.FleetWide is a marker interface, and the method
	// exists to be satisfied rather than called. The pass's work is
	// Work(), which enumerates the fleet.
}

type captureTraceSweepWorker struct {
	pool   *pgxpool.Pool
	purger *CapturePurger
}

// Work sweeps the installation once through runCleanupPass. No table carries a
// workspace id, so one run covers every trace row. That includes rows an archived
// predecessor left. It runs when the installation has no company.
//
// Under the trace_payloads posture these rows hold correspondence content, so
// skipping any of them would keep it past the 24-hour retention this feature
// promises.
//
// One worker where there were two (ADR-0103).
func (w *captureTraceSweepWorker) Work(ctx context.Context, _ *river.Job[CaptureTraceSweepArgs]) error {
	return jobs.FaultContext(ctx, runCleanupPass(ctx, w.pool, w.sweep))
}

func (w *captureTraceSweepWorker) sweep(ctx context.Context) error {
	return tracesweep.Installation(ctx, w.pool, traceRetention, w.purger)
}

// ChatClarificationSweepArgs runs one fleet-wide pass over the forwards colleagues
// made to company chat accounts without naming an author.
type ChatClarificationSweepArgs struct{}

// Kind is the stable job identifier River persists in river_job.
func (ChatClarificationSweepArgs) Kind() string { return "chat_clarification_sweep" }

// FleetWide marks this as answering for the whole installation: it walks the
// workspaces itself (jobs.FleetWide).
func (ChatClarificationSweepArgs) FleetWide() {
	// Intentionally empty: jobs.FleetWide is a marker interface.
}

type chatClarificationSweepWorker struct{ sweep chatclarify.Sweep }

// Work asks the installation's colleagues who wrote what they forwarded. It
// sends messages, so it runs only while a company is live.
func (w *chatClarificationSweepWorker) Work(ctx context.Context, _ *river.Job[ChatClarificationSweepArgs]) error {
	return jobs.FaultContext(ctx, runInstallationPass(ctx, w.sweep.Pool, w.sweep.Workspace))
}

// ChannelCredentialReapArgs schedules one pass over the archived chat
// connections whose sealed credentials no delete has destroyed. The pass also
// sweeps the vault's queue of credentials no row names.
type ChannelCredentialReapArgs struct{}

// Kind is the stable job identifier River persists in river_job.
func (ChannelCredentialReapArgs) Kind() string { return "channel_credential_reap" }

// FleetWide marks this as answering for the whole installation (jobs.FleetWide).
func (ChannelCredentialReapArgs) FleetWide() {
	// Intentionally empty: jobs.FleetWide is a marker interface.
}

type channelCredentialReapWorker struct{ pass channelcredentialreap.Pass }

// Work retries the credential deletes that lifecycle changes could not finish.
// It runs only while a company is live, since the vault scopes each ref to it.
func (w *channelCredentialReapWorker) Work(ctx context.Context, _ *river.Job[ChannelCredentialReapArgs]) error {
	return jobs.FaultContext(ctx, runInstallationPass(ctx, w.pass.Pool, w.pass.Workspace))
}
