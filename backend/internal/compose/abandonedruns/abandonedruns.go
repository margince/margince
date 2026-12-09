// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package abandonedruns closes AI activity that no source will settle. It holds
// the retention pass's cutoffs, and the repair of scheduled runs whose terminal
// state never reached the projection.
package abandonedruns

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

const (
	// routerGrace is how long past its lease a router occurrence sits before the
	// sweep closes it. The flush that could settle it has finished or died by then.
	routerGrace = 2 * time.Hour
	// runGrace is the same for every other source. A carrier that still works
	// renews or re-arms long before a day has passed.
	runGrace = 24 * time.Hour
	// strandedRunWindow is how far back the repair looks. An older run is past
	// the rail's reach, and the sweep closes its row.
	strandedRunWindow = 60 * 24 * time.Hour
)

// Cutoffs are the lease ends before which the sweep closes a live router
// occurrence and any other one, at now.
func Cutoffs(now time.Time) (router, other time.Time) {
	return now.Add(-routerGrace), now.Add(-runGrace)
}

// DataTask announces again the terminal state of scheduled runs whose
// projection row never took it, so they leave "Running now".
func DataTask(db *database.DB, now func() time.Time) datatask.Task {
	store := runner.NewStore(db)
	return datatask.Task{ID: "core/1796688586_reannounce_stranded_agent_runs", Version: 1, Title: systemtext.Literal("datatask.title.core.1796688586_reannounce_stranded_agent_runs"), Steps: []datatask.Step{{
		Name: "reannounce_stranded_agent_runs", Limit: 50, MinLimit: 1,
		Audit: datatask.AuditPolicy{Reason: "runner.SaveOutcome announces the same terminal state, and raises the same attempt for a settled run, without an audit row"},
		Estimate: func(ctx context.Context, q datatask.Querier, maximum int64) (int64, bool, error) {
			return runner.CountStrandedRuns(ctx, q, now().Add(-strandedRunWindow), maximum)
		},
		Batch: func(ctx context.Context, tx pgx.Tx, in datatask.BatchIn) (datatask.BatchOut, error) {
			after, err := datatask.UUIDCursor(in.Cursor)
			if err != nil {
				return datatask.BatchOut{}, err
			}
			repaired, err := store.ReannounceStrandedRunsTx(ctx, tx, now().Add(-strandedRunWindow), after, in.Limit)
			if err != nil {
				return datatask.BatchOut{}, err
			}
			return datatask.AdvanceUUID(in, repaired, len(repaired))
		},
	}}}
}
