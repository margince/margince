// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/compose/companyscan"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/migration"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/generatedsummary"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// RoutineDueArgs requests one installation check, independent of the number of readers.
type RoutineDueArgs struct{}

// Kind names the periodic check in River.
func (RoutineDueArgs) Kind() string { return "routine_due" }

// FleetWide keeps the check independent of an individual seat.
func (RoutineDueArgs) FleetWide() {}

type routineDueWorker struct {
	pool     *pgxpool.Pool
	standing bool
}

func (w *routineDueWorker) Work(ctx context.Context, _ *river.Job[RoutineDueArgs]) error {
	return jobs.FaultContext(ctx, runInstallationPass(ctx, w.pool, func(ctx context.Context, _ ids.UUID) error {
		return w.dispatch(ctx, clientInsertMany(ctx))
	}))
}

// Check for candidates in one snapshot. The worker owns the exact deadline,
// locks and authorization, so a concurrent edit can only cause an extra wake.
func (w *routineDueWorker) dispatch(ctx context.Context, insert insertManyFunc) error {
	var history, imports, replies, proposals, voice, budget, lines bool
	err := database.WithTx(ctx, w.pool, func(tx pgx.Tx) error {
		params := ai.VoiceRecoveryParams(time.Now().UTC())
		params["standing"] = w.standing
		params["csv"] = migration.ConnectorCSV
		params["kinds"] = approvals.SortedAutoApplyKinds()
		err := tx.QueryRow(ctx, `SELECT
 EXISTS (SELECT FROM capture_connection WHERE `+capture.PendingHistorySQL+`),
 EXISTS (SELECT FROM import_run WHERE connector = @csv
       AND (source_released_at IS NULL OR status NOT IN ('cancelled','complete','undone'))),
 EXISTS (SELECT FROM activity WHERE `+activities.UnsettledReplySQL+`),
 EXISTS (SELECT FROM approval WHERE `+pendingProposalSQL+` AND kind = ANY(@kinds)),
 EXISTS (SELECT FROM voice_build WHERE `+ai.VoiceRecoverySQL+`),
 EXISTS (SELECT FROM site_read WHERE `+contacts.BudgetDeferredSiteReads+`)
 OR EXISTS (SELECT FROM company_scan WHERE `+companyscan.BudgetDeferredScans+`)
 OR EXISTS (SELECT FROM voice_build WHERE `+ai.BudgetDeferredVoiceBuilds+`),
 @standing AND EXISTS(SELECT FROM standing_line WHERE `+generatedsummary.DueStandingLineSQL+`)`,
			params).Scan(&history, &imports, &replies, &proposals, &voice, &budget, &lines)
		if err != nil || !history {
			return err
		}
		return enqueueHistoryNarrowing(ctx, tx, 0)
	})
	if err != nil {
		return err
	}
	var due []river.InsertManyParams
	for _, candidate := range []struct {
		ready bool
		args  river.JobArgs
	}{
		{imports, ImportRunSweepArgs{}},
		{replies, ReplySettledStampArgs{}},
		{proposals, ApprovalAutoApplyArgs{}},
		{voice, VoiceBuildRetryArgs{}},
		{budget, AIBudgetResumeArgs{}},
	} {
		if candidate.ready {
			due = append(due, river.InsertManyParams{Args: candidate.args, InsertOpts: periodicInsertOpts(candidate.args)})
		}
	}
	if lines {
		due = append(due, river.InsertManyParams{Args: StandingLineCheckArgs{}, InsertOpts: standingLineCheckInsertOpts()})
	}
	if len(due) == 0 {
		return nil
	}
	return insert(ctx, due)
}
