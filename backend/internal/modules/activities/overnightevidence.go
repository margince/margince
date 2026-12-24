// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/owndomain"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

func overnightCandidates(page []commonapi.Activity, reader ids.UUID) (tasks, events, approvals []ids.UUID, positions map[ids.UUID]int) {
	positions = map[ids.UUID]int{}
	for i := range page {
		task := &page[i]
		if task.Kind != commonapi.ActivityKindTask || task.SourceSystem == nil || *task.SourceSystem != provenance.OvernightReconcileSource {
			continue
		}
		task.SourceActivityId = nil
		task.FollowUpMove = reviewMove(task, reader)
		if task.SourceId == nil || task.ContentState == nil || *task.ContentState != commonapi.ActivityContentStateAvailable || reader.IsZero() {
			continue
		}
		_, event, direct := provenance.ParseFollowUpSourceID(*task.SourceId)
		var approval ids.UUID
		if !direct {
			id, err := ids.Parse(*task.SourceId)
			if err != nil {
				continue
			}
			approval = id
		}
		positions[ids.UUID(task.Id)] = i
		tasks = append(tasks, ids.UUID(task.Id))
		events = append(events, event)
		approvals = append(approvals, approval)
	}
	return tasks, events, approvals, positions
}

// withOvernightEvidence recovers older tasks without rewriting them.
// An old approval names the evidence in its released proposal. Both key
// formats must still agree with the live task, its holder and its filing.
func withOvernightEvidence(ctx context.Context, tx pgx.Tx, page []commonapi.Activity, asOf time.Time) error {
	reader := readerOrNobody(ctx)
	tasks, events, approvals, positions := overnightCandidates(page, reader)
	if len(tasks) == 0 || !auth.Allows(ctx, linkEntityDeal, principal.ActionRead) {
		return nil
	}
	args := []any{}
	arg := func(v any) int { args = append(args, v); return len(args) }
	scope, err := auth.ScopeClauseFor(ctx, linkEntityDeal, "d", arg)
	if err != nil {
		return err
	}
	if scope != "" {
		scope = " AND (" + scope + ")"
	}
	recipient, err := reviewRecipientSQL(ctx, arg)
	if err != nil {
		return err
	}
	query := fmt.Sprintf(overnightEvidenceSQL, arg(tasks), arg(events), arg(approvals), arg(reader), recipient) + scope +
		" AND " + relstrength.DealEvidenceSQL("m", "d.id") + " AND " + relstrength.InteractionCountsSQL("m", "t.created_at")
	readable, err := MailThreadReadableSQL(ctx, "evidence", arg)
	if err != nil {
		return err
	}
	query = `WITH evidence(task,id,thread_key,kind,channel_provider,direction,occurred_at,precision,version,recipient,answered) AS MATERIALIZED (` + query + `),
		readable_events AS MATERIALIZED (` + readable + `)
		SELECT e.task,e.id,e.kind,e.direction,e.occurred_at,e.precision,e.version,e.recipient,e.answered,
		` + MailMoveColumnSQL(ctx, arg, asOf, "readable_events") + `, ARRAY(` + auth.TrustedOwnDomainsSQL + `)
		FROM evidence e JOIN activity a ON a.id=e.id WHERE ` + InGatedSetSQL("readable_events", "a")
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("activities: reading overnight evidence: %w", err)
	}
	defer rows.Close()
	return attachOvernightEvidence(ctx, rows, page, positions, asOf)
}

// attachOvernightEvidence points each task row at its evidence. Only a caller
// who may act on mail and read contacts gets the evidence's next move.
func attachOvernightEvidence(ctx context.Context, rows pgx.Rows, page []commonapi.Activity, positions map[ids.UUID]int, asOf time.Time) error {
	var own *owndomain.Set
	actor, ok := principal.Actor(ctx)
	allowed := ok && actor.SeatType.CanMutate() && auth.Allows(ctx, "activity", principal.ActionCreate) && auth.Allows(ctx, "contact", principal.ActionRead)
	for rows.Next() {
		var task, event ids.UUID
		var evidence reviewEvidence
		var domains []string
		if err := rows.Scan(&task, &event, &evidence.kind, &evidence.direction, &evidence.at, &evidence.precision, &evidence.version, &evidence.recipient, &evidence.answered, &evidence.move, &domains); err != nil {
			return err
		}
		if own == nil {
			own = new(owndomain.New(domains))
		}
		row := &page[positions[task]]
		row.SourceActivityId = new(openapi_types.UUID(event))
		if evidence.kind != kindEmail {
			row.FollowUpMove = nil
		} else if row.FollowUpMove != nil {
			evidence.attach(row.FollowUpMove, event, asOf, *own, allowed)
		}
	}
	return rows.Err()
}

var overnightEvidenceSQL = `SELECT t.id,m.id,m.thread_key,m.kind,m.channel_provider,coalesce(m.direction,''),m.occurred_at,m.occurred_precision,m.version,
 %[5]s,
 EXISTS (SELECT 1 FROM comms_outbound undelivered
    WHERE undelivered.answers_activity_id=m.id AND undelivered.user_id=$%[4]d
    AND NOT (` + parkedWithoutReceipt + confirmedPark + `))
 FROM unnest($%[1]d::uuid[], $%[2]d::uuid[], $%[3]d::uuid[]) AS wanted(task,event,approval)
 JOIN activity t ON t.id=wanted.task
 JOIN activity_link link ON link.activity_id=t.id AND link.deal_id IS NOT NULL
 JOIN deal d ON d.id=link.deal_id AND d.archived_at IS NULL
 LEFT JOIN approval p ON p.id=wanted.approval AND p.id::text=t.source_id
   AND p.kind='` + provenance.FollowUpApprovalKind + `' AND p.status='approved' AND p.consumed_at IS NOT NULL
   AND p.target_entity_type='deal' AND p.target_entity_id=d.id
   AND p.proposed_change->>'deal_id'=d.id::text
 JOIN activity m ON m.id=coalesce(t.source_activity_id, CASE
    WHEN p.id IS NULL THEN wanted.event
    WHEN pg_input_is_valid(p.proposed_change->>'evidence_activity_id', 'uuid')
    THEN (p.proposed_change->>'evidence_activity_id')::uuid END)
 JOIN activity_link filing ON filing.activity_id=m.id AND filing.deal_id=d.id
 WHERE (t.source_activity_id IS NOT NULL OR (t.assignee_id=$%[4]d AND NOT t.is_done))
 AND t.archived_at IS NULL AND t.restricted_at IS NULL AND t.hidden_at IS NULL
 AND m.archived_at IS NULL AND m.restricted_at IS NULL AND m.hidden_at IS NULL
 AND (t.source_activity_id IS NULL OR t.source_activity_id=m.id)
 AND ((t.source_activity_id=m.id AND (t.is_done OR t.assignee_id IS DISTINCT FROM $%[4]d)) OR (t.captured_by='` + provenance.OvernightSweep + `' AND d.owner_id=t.assignee_id
       AND m.id=wanted.event AND t.source_id=` + provenance.FollowUpSourceSQL("d.id", "m.id") + `)
   OR (t.captured_by='` + provenance.OvernightAgent + `' AND p.proposed_change->>'evidence_activity_id'=m.id::text
       AND p.proposed_change->>'evidence_kind'=m.kind
       AND coalesce(nullif(p.proposed_change->>'doer_id',''),d.owner_id::text)=t.assignee_id::text))`

// The seller day and the batch of deal cards read smaller task projections.
// A task linked to several cards must be checked once for all of them.
func attachOpenTaskEvidence(ctx context.Context, tx pgx.Tx, asOf time.Time, pages ...[]OpenTask) error {
	copies := map[ids.UUID][]*OpenTask{}
	var checks []commonapi.Activity
	for _, tasks := range pages {
		for i := range tasks {
			task := &tasks[i]
			if task.SourceSystem != provenance.OvernightReconcileSource {
				continue
			}
			if len(copies[task.ID]) == 0 {
				checks = append(checks, commonapi.Activity{
					Id: openapi_types.UUID(task.ID), Kind: commonapi.ActivityKindTask,
					ContentState: new(commonapi.ActivityContentStateAvailable),
					Version:      &task.Version, AssigneeId: (*openapi_types.UUID)(task.AssigneeID), SourceSystem: &task.SourceSystem, SourceId: &task.sourceKey,
				})
			}
			copies[task.ID] = append(copies[task.ID], task)
		}
	}
	if err := withOvernightEvidence(ctx, tx, checks, asOf); err != nil {
		return err
	}
	for _, check := range checks {
		for _, task := range copies[ids.UUID(check.Id)] {
			task.FollowUpMove = check.FollowUpMove
			task.SourceActivityID = (*ids.UUID)(check.SourceActivityId)
		}
	}
	return nil
}
