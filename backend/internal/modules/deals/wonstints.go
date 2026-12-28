// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/stagemove"
)

// wonStintsSQL is the completed stage stints of the live won deals of
// pipeline $1. The health pace and the close-date pace both take their median
// of it. A stint runs from a move into a stage to the deal's next move, in the
// order the moves were written. A stint with an imported or synced move at
// either end is left out. Another system's move shows its pace, not this team's,
// and an import lands a deal's whole history in one instant. Columns: deal_id, stage_id, secs.
var wonStintsSQL = wonStints(false)

// wonStints renders the won-stint population. recordedOnly keeps only stints
// whose both ends were moves made in this installation, and archived wins too.
// The forecast learns only from recorded history, and an archived win is a win.
// The paces keep their legacy-inclusive, live-only rule.
//
// pipeline is the clause that selects the deals; it defaults to the deals of
// pipeline $1.
func wonStints(recordedOnly bool, pipeline ...string) string {
	scope := "d.pipeline_id = $1"
	if len(pipeline) > 0 {
		scope = pipeline[0]
	}
	live := " AND d.archived_at IS NULL"
	ends := stagemove.NotMadeElsewhereSQL("provenance") + " AND " + stagemove.NotMadeElsewhereSQL("left_provenance")
	if recordedOnly {
		// Archived wins count, but a duplicate merged into another does not.
		live = " AND " + StandingSQL("d")
		ends = "provenance = '" + stagemove.Recorded + "' AND left_provenance = '" + stagemove.Recorded + "'"
	}
	return `
	SELECT deal_id, stage_id, secs FROM (
		SELECT h.deal_id, h.to_stage_id AS stage_id, h.provenance,
		       lead(h.provenance) OVER moves AS left_provenance,
		       extract(epoch FROM lead(h.changed_at) OVER moves - h.changed_at) AS secs
		  FROM deal_stage_history h
		  JOIN deal d ON d.id = h.deal_id
		 WHERE ` + scope + ` AND d.status = 'won'` + live + `
		WINDOW moves AS (PARTITION BY h.deal_id ORDER BY h.changed_at, COALESCE(h.write_seq, 0), h.id)
	) stint
	 WHERE secs IS NOT NULL AND ` + ends
}

// StuckAfter is, per stage of one pipeline, how long nine in ten recorded won
// deals' stints in it lasted at most, archived wins included. A stage fewer
// than floor won deals passed through has no entry.
func StuckAfter(ctx context.Context, tx pgx.Tx, pipelineID ids.UUID, floor int) (map[string]time.Duration, error) {
	return stuckPace(ctx, tx, "d.pipeline_id = $1", pipelineID, floor)
}

// StuckAfterDealPipelines is StuckAfter over every pipeline the given deals sit
// in, in one read.
func StuckAfterDealPipelines(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID, floor int) (map[string]time.Duration, error) {
	return stuckPace(ctx, tx, "d.pipeline_id IN (SELECT pipeline_id FROM deal WHERE id = ANY($1) AND pipeline_id IS NOT NULL)", dealIDs, floor)
}

func stuckPace[S ids.UUID | []ids.UUID](ctx context.Context, tx pgx.Tx, pipeline string, scope S, floor int) (map[string]time.Duration, error) {
	rows, err := tx.Query(ctx, `
		WITH stints AS (`+wonStints(true, pipeline)+`)
		SELECT stage_id, percentile_cont(0.9) WITHIN GROUP (ORDER BY secs)
		  FROM stints GROUP BY stage_id HAVING count(DISTINCT deal_id) >= $2`, scope, floor)
	if err != nil {
		return nil, fmt.Errorf("deals: reading the won-deal stage pace: %w", err)
	}
	defer rows.Close()
	out := map[string]time.Duration{}
	for rows.Next() {
		var stage ids.UUID
		var secs float64
		if err := rows.Scan(&stage, &secs); err != nil {
			return nil, fmt.Errorf("deals: reading the won-deal stage pace: %w", err)
		}
		out[stage.String()] = time.Duration(secs * float64(time.Second))
	}
	return out, rows.Err()
}

// The comparison on the card weights each win once, even when a deal returned
// to the stage. Health scores keep their own all-time, per-visit population.
func attachStageMedian(ctx context.Context, tx pgx.Tx, deal *commonapi.Deal) error {
	if deal.Status != commonapi.DealStatusOpen || deal.StageId == nil || deal.PipelineId == nil {
		return nil
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	scope, err := auth.ScopeClauseFor(ctx, dealTable, "d", arg)
	if err != nil {
		return err
	}
	pipeline := storekit.SQLf("d.pipeline_id=$%d AND d.closed_at BETWEEN now()-interval '12 months' AND now()", arg(deal.PipelineId))
	if scope != "" {
		pipeline += " AND (" + scope + ")"
	}
	query := `WITH stints AS (` + wonStints(false, pipeline) + `), totals AS (
 SELECT deal_id,sum(secs) AS duration FROM stints
 WHERE stage_id=` + storekit.SQLf("$%d", arg(deal.StageId)) + ` GROUP BY deal_id)
 SELECT CASE WHEN count(*)>=` + storekit.SQLf("$%d", arg(stageVelocityMinWonDeals)) + `
 THEN round((percentile_cont(0.5) WITHIN GROUP(ORDER BY duration)/86400)::numeric,1)::float8 END FROM totals`
	return tx.QueryRow(ctx, query, args...).Scan(&deal.StageMedianDays)
}
