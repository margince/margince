// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// QueueHomeMilestones reports progress on the seller's own deals. Only the latest
// recorded transition still in force counts, so a reversal cannot be a win.
func QueueHomeMilestones(ctx context.Context, batch *pgx.Batch, now time.Time, out *[]crmcontracts.HomeMilestone) error {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return err
	}
	actor, ok := principal.Actor(ctx)
	if !ok || actor.UserID.IsZero() {
		return auth.RequireMember(ctx)
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	scope, err := auth.ScopeClauseFor(ctx, dealTable, "d", arg)
	if err != nil {
		return err
	}
	if scope != "" {
		scope = " AND (" + scope + ")"
	}
	query := storekit.SQLf(`
 SELECT d.id,h.id,CASE WHEN d.status='won' THEN 'won' ELSE 'advanced' END,h.changed_at
 FROM deal d
 JOIN LATERAL (SELECT * FROM deal_stage_history WHERE deal_id=d.id
     ORDER BY changed_at DESC,write_seq DESC LIMIT 1) h ON true
 WHERE d.owner_id=$%[1]d AND d.archived_at IS NULL AND h.owner_id_at_change=d.owner_id
  AND h.to_stage_id=d.stage_id AND h.pipeline_id_at_change=d.pipeline_id
  AND h.provenance='recorded' AND h.reversal_of IS NULL
  AND h.changed_at BETWEEN $%[2]d AND $%[3]d
  AND ((d.status='won' AND h.semantic_at_change='won') OR
       (d.status='open' AND h.semantic_at_change='open' AND h.to_position_at_change>h.from_position_at_change))`,
		arg(actor.UserID), arg(now.AddDate(0, 0, -7)), arg(now))
	batch.Queue(query+scope+" ORDER BY h.changed_at DESC,h.id DESC LIMIT 30", args...).Query(func(rows pgx.Rows) error {
		milestones, err := pgx.CollectRows(rows, pgx.RowToStructByPos[crmcontracts.HomeMilestone])
		if err == nil {
			*out = milestones
		}
		return err
	})
	return nil
}
