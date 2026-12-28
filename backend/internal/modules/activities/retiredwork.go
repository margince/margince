// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

func colleagueWorkSQL(scope string) string {
	// A previous filing repair can have removed the link. The qualify key still names the lead.
	return pristineRepairTaskSQL("t") + ` AND t.source_system IN ('` + provenance.LeadRepliedSource + `','` + provenance.LeadSLATaskSource + `','` + provenance.LeadForContactSource + `')
 AND EXISTS (SELECT 1 FROM lead ld WHERE ld.colleague_test_at IS NOT NULL ` + scope + `
 AND (EXISTS (SELECT 1 FROM activity_link l WHERE l.activity_id=t.id AND l.lead_id=ld.id)
 OR (t.source_system='` + provenance.LeadRepliedSource + `' AND t.source_id=t.source_activity_id::text||':'||ld.id::text)))`
}

func closedDealWorkSQL(scope string) string {
	return pristineRepairTaskSQL("t") + ` AND t.source_system='` + EmailRequestTaskSource + `' AND t.captured_by='` + OwedVerdictCapturedBy + `'
 AND ` + onlyClosedDealsSQL("t", scope)
}

// Keep the task on its record. Only retire an untouched suggestion from active work.
func pastDealSuggestionSQL(ctx context.Context) string {
	return "((" + storekit.TaskDueSQL("a") + ") IS NULL AND " + closedSuggestionSQL(ctx) + ")"
}

func closedSuggestionSQL(ctx context.Context) string {
	if !auth.ReadGranted(ctx, "deal") {
		return "false"
	}
	return `(a.kind='task' AND coalesce(a.source_system,'')='` + provenance.AcceptedRecommendationSource + `'
 AND a.version=1 AND a.remind_at IS NULL AND ` + onlyClosedDealsSQL("a", " AND d.closed_at >= a.occurred_at") + `)`
}

func onlyClosedDealsSQL(alias, scope string) string {
	return `EXISTS (SELECT 1 FROM activity_link l JOIN deal d ON d.id=l.deal_id
 WHERE l.activity_id=` + alias + `.id AND d.status IN ('won','lost') ` + scope + `)
 AND NOT EXISTS (SELECT 1 FROM activity_link l JOIN deal d ON d.id=l.deal_id WHERE l.activity_id=` + alias + `.id AND d.status='open' AND d.archived_at IS NULL)`
}

func (r LeadTaskRepair) retireLinkedWork(ctx context.Context, tx pgx.Tx, condition string, id ids.UUID, now time.Time) error {
	args := pgx.NamedArgs{"record": id}
	rows, err := tx.Query(ctx, `SELECT t.id FROM activity t WHERE t.restricted_at IS NULL AND `+condition+` ORDER BY t.id FOR UPDATE OF t`, args)
	if err != nil {
		return err
	}
	tasks, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return err
	}
	_, err = r.retireMatchingTasks(ctx, tx, tasks, condition, args, now)
	return err
}

const dealRequestActor = "system:deal_requests"

// ReconcileDealRequestsTx keeps edited reminders and requests shared with open deals.
func ReconcileDealRequestsTx(ctx context.Context, tx pgx.Tx, deal ids.DealID, reopen bool, now time.Time) error {
	if !reopen {
		return ClosedDealWork.retireLinkedWork(ctx, tx, closedDealWorkSQL(" AND d.id=@record"), deal.UUID, now)
	}
	// A later edit or a human completion supersedes the automatic close.
	return restoredDealWork.retireLinkedWork(ctx, tx, `t.kind='task' AND t.source_system='`+EmailRequestTaskSource+`' AND t.archived_at IS NULL AND t.is_done
 AND EXISTS(SELECT 1 FROM activity_link l WHERE l.deal_id=@record AND l.activity_id=t.id)
 AND (SELECT a.actor_type='system' AND a.actor_id='`+dealRequestActor+`' AND a.after->>'is_done'='true' FROM audit_log a WHERE a.entity_type='activity' AND a.entity_id=t.id ORDER BY a.id DESC LIMIT 1)`, deal.UUID, now)
}

func automaticTaskContext(ctx context.Context, reason LeadTaskRepair) context.Context {
	actor, _ := principal.Actor(ctx)
	name := dealRequestActor
	if reason == ColleagueWork {
		name = "system:colleague_work"
	}
	return principal.WithActor(ctx, principal.Principal{Type: principal.PrincipalSystem, ID: name, OnBehalfOf: actor.UserID, UserID: actor.UserID})
}

// RetireColleagueWork clears automatic work before a form filing loses its links.
func (s *Store) RetireColleagueWork(ctx context.Context, lead ids.UUID) error {
	if err := auth.Require(ctx, "activity", principal.ActionUpdate); err != nil {
		return err
	}
	return s.tx(ctx, func(tx pgx.Tx) error { return RetireColleagueWorkTx(ctx, tx, lead, s.now()) })
}

// RetireColleagueWorkTx uses the transaction that marked the lead as a test.
func RetireColleagueWorkTx(ctx context.Context, tx pgx.Tx, lead ids.UUID, now time.Time) error {
	return ColleagueWork.retireLinkedWork(ctx, tx, colleagueWorkSQL(" AND ld.id=@record"), lead, now)
}
