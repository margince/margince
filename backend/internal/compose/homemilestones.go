// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/labeltranslation"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// A later reversal or demotion invalidates the original milestone. Ownership
// comes from the recorded event, so reassignment cannot manufacture credit.
func queueHomeMilestones(ctx context.Context, tx pgx.Tx, batch *pgx.Batch, now time.Time, out *[]briefapi.HomeMilestone) error {
	return queueMilestonePage(ctx, tx, batch, now, nil, 30, out)
}

func queueMilestonePage(ctx context.Context, tx pgx.Tx, batch *pgx.Batch, now time.Time, after *MilestoneCursor, limit int, out *[]briefapi.HomeMilestone) error {
	actor, ok := principal.Actor(ctx)
	if !ok || actor.UserID.IsZero() {
		return auth.RequireMember(ctx)
	}
	var b reportingBindings
	reader, since, at := b.add(actor.UserID), b.add(now.AddDate(0, 0, -7)), b.add(now)
	var queries []string
	if auth.ReadGranted(ctx, "deal") {
		scope, err := subjectVisibleSQL(ctx, tx, "deal", "d", []string{fieldOwnerID, reportingStatusField, fieldStageID, fieldPipelineID}, &b)
		if err != nil {
			return err
		}
		name, err := auth.MaskedColumnSQL(ctx, tx, "deal", "name", "d", "name", b.arg)
		if err != nil {
			return err
		}
		money, _, err := reportingFieldScope(ctx, tx, "deal", "d", []string{fieldAmountMinor, fieldCurrency}, &b)
		if err != nil {
			return err
		}
		queries = append(queries, `
 SELECT `+name+` AS record_name,h.id AS event_id,CASE WHEN d.status='won' THEN 'won' ELSE 'advanced' END AS kind,h.changed_at AS occurred_at,d.id AS record_id,'deal' AS record_type,
  `+labeltranslation.SQL(ctx, "src.name", "src.name_translations", b.arg)+` AS from_stage,
  `+labeltranslation.SQL(ctx, "dst.name", "dst.name_translations", b.arg)+` AS to_stage,
  CASE WHEN `+money+` THEN h.amount_minor_at_change END AS amount_minor,
  CASE WHEN `+money+` THEN h.currency_at_change::text END AS currency
 FROM deal_stage_history h JOIN deal d ON d.id=h.deal_id
 JOIN stage dst ON dst.id=h.to_stage_id LEFT JOIN stage src ON src.id=h.from_stage_id AND src.pipeline_id=d.pipeline_id
 WHERE `+scope+` AND h.owner_id_at_change=`+reader+` AND d.archived_at IS NULL AND d.merged_into_id IS NULL
  AND h.id=(SELECT id FROM deal_stage_history WHERE deal_id=d.id ORDER BY changed_at DESC,write_seq DESC LIMIT 1)
  AND h.to_stage_id=d.stage_id AND h.pipeline_id_at_change=d.pipeline_id
  AND h.provenance='recorded' AND h.reversal_of IS NULL AND h.changed_at BETWEEN `+since+` AND `+at+`
  AND ((d.status='won' AND h.semantic_at_change='won') OR
       (d.status='open' AND h.semantic_at_change='open' AND h.to_position_at_change>h.from_position_at_change))`)
	}
	if auth.ReadGranted(ctx, "lead") {
		leadScope, err := subjectVisibleSQL(ctx, tx, "lead", "l", reportingLeadFields(reportingLeadsQualified), &b)
		if err != nil {
			return err
		}
		name, err := leadLabelSQL(ctx, tx, &b, "NULL")
		if err != nil {
			return err
		}
		queries = append(queries, `
 SELECT `+name+` AS record_name,qualified.id AS event_id,'qualified' AS kind,qualified.qualified_at AS occurred_at,l.id AS record_id,'lead' AS record_type,
  NULL::text AS from_stage,NULL::text AS to_stage,NULL::bigint AS amount_minor,NULL::text AS currency
 FROM lead l `+firstQualificationSQL(at)+`
 WHERE `+leadScope+` AND l.status='promoted' AND l.qualified_deal_id IS NOT NULL
  AND l.archived_at=l.promoted_at AND l.full_name IS DISTINCT FROM `+b.add(anonymizedLeadName)+`
  AND l.promoted_at=qualified.qualified_at AND l.promoted_at>=`+since+` AND qualified.owner_id=`+reader)
	}
	if len(queries) == 0 {
		*out = []briefapi.HomeMilestone{}
		return nil
	}
	query := "SELECT * FROM (" + strings.Join(queries, " UNION ALL ") + ") progress"
	if after != nil {
		query += " WHERE (kind='won',occurred_at,event_id)<(" + b.add(after.Won) + "," + b.add(after.Occurred) + "," + b.add(after.Event) + ")"
	}
	query += " ORDER BY (kind='won') DESC,occurred_at DESC,event_id DESC LIMIT " + b.add(limit)
	batch.Queue(query, b.values...).Query(func(rows pgx.Rows) error {
		var err error
		*out, err = pgx.CollectRows(rows, pgx.RowToStructByName[briefapi.HomeMilestone])
		return err
	})
	return nil
}
