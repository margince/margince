// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// A later reversal or demotion invalidates the original milestone. Ownership
// comes from the recorded event, so reassignment cannot manufacture credit.
func queueHomeMilestones(ctx context.Context, tx pgx.Tx, batch *pgx.Batch, now time.Time, out *[]crmcontracts.HomeMilestone) error {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return err
	}
	actor, ok := principal.Actor(ctx)
	if !ok || actor.UserID.IsZero() {
		return auth.RequireMember(ctx)
	}
	var b reportingBindings
	scope, err := subjectVisibleSQL(ctx, tx, "deal", "d", []string{fieldOwnerID, reportingStatusField, "stage_id", "pipeline_id"}, &b)
	if err != nil {
		return err
	}
	reader, since, at := b.add(actor.UserID), b.add(now.AddDate(0, 0, -7)), b.add(now)
	query := `
 SELECT h.id AS event_id,CASE WHEN d.status='won' THEN 'won' ELSE 'advanced' END,h.changed_at AS occurred_at,d.id,'deal'
 FROM deal d
 JOIN LATERAL (SELECT * FROM deal_stage_history WHERE deal_id=d.id
     ORDER BY changed_at DESC,write_seq DESC LIMIT 1) h ON true
 WHERE ` + scope + ` AND d.owner_id=` + reader + ` AND d.archived_at IS NULL AND h.owner_id_at_change=d.owner_id
  AND h.to_stage_id=d.stage_id AND h.pipeline_id_at_change=d.pipeline_id
  AND h.provenance='recorded' AND h.reversal_of IS NULL
  AND h.changed_at BETWEEN ` + since + ` AND ` + at + `
  AND ((d.status='won' AND h.semantic_at_change='won') OR
       (d.status='open' AND h.semantic_at_change='open' AND h.to_position_at_change>h.from_position_at_change))`
	if auth.Require(ctx, "lead", principal.ActionRead) == nil {
		leadScope, err := subjectVisibleSQL(ctx, tx, "lead", "l", reportingLeadFields(reportingLeadsQualified), &b)
		if err != nil {
			return err
		}
		query += ` UNION ALL
 SELECT qualified.id,'qualified',qualified.qualified_at,l.id,'lead'
 FROM lead l ` + firstQualificationSQL(at) + `
 WHERE ` + leadScope + ` AND l.status='promoted' AND l.qualified_deal_id IS NOT NULL
  AND l.promoted_at=qualified.qualified_at AND l.promoted_at>=` + since + ` AND qualified.owner_id=` + reader
	}
	batch.Queue(query+" ORDER BY occurred_at DESC,event_id DESC LIMIT 30", b.values...).Query(func(rows pgx.Rows) error {
		milestones, err := pgx.CollectRows(rows, pgx.RowToStructByPos[crmcontracts.HomeMilestone])
		if err == nil {
			*out = milestones
		}
		return err
	})
	return nil
}
