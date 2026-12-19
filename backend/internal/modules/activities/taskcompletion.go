// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"maps"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

func openAnswerTaskSQL(task string) string {
	return task + `.kind='task' AND NOT ` + task + `.is_done AND ` + task + `.archived_at IS NULL AND ` + task + `.restricted_at IS NULL AND NOT ` + reopenedAfterAnswerSQL(task)
}

// Keep a previous winner in contention on replay, even after Undo.
func answerPoolSQL(task, evidence string) string {
	return task + `.kind='task' AND (` + openAnswerTaskSQL(task) + ` OR EXISTS (SELECT 1 FROM audit_log used
 WHERE used.entity_type='activity' AND used.entity_id=` + task + `.id
 AND used.evidence->>'` + taskAnsweredBy + `'=` + evidence + `.id::text))`
}

// Contact overlap cannot override a different deal or an unrelated email thread.
func answerRankSQL(task, evidence string) string {
	return `CASE
 WHEN NOT (` + openAnswerTaskSQL(task) + `) THEN 5
 WHEN ` + evidence + `.source_activity_id=` + task + `.id THEN 4
 WHEN EXISTS (SELECT 1 FROM comms_outbound sent_reply WHERE sent_reply.activity_id=` + evidence + `.id
 AND sent_reply.answers_activity_id=` + task + `.source_activity_id) THEN 4
 WHEN EXISTS (SELECT 1 FROM activity origin WHERE origin.id=` + task + `.source_activity_id AND ` + correspondence.ThreadSQL(evidence, "origin") + `) THEN 3
 WHEN ` + evidence + `.kind='email' AND EXISTS (SELECT 1 FROM activity origin WHERE origin.id=` + task + `.source_activity_id
 AND origin.kind='email' AND origin.thread_key<>'') THEN 0
 WHEN EXISTS (SELECT 1 FROM activity_link tracked JOIN activity_link proof ON proof.activity_id=` + evidence + `.id
 AND proof.deal_id=tracked.deal_id WHERE tracked.activity_id=` + task + `.id) THEN 2
 WHEN EXISTS (SELECT 1 FROM activity_link tracked WHERE tracked.activity_id=` + task + `.id AND tracked.deal_id IS NOT NULL) THEN 0
 ELSE 1 END`
}

type answerCandidate struct {
	id   ids.UUID
	rank int
}

// A replay page or a new-task event may narrow the write, never the decision.
// Lock in task order, since a second answer can cover the same records.
func uniqueAnswerTx(ctx context.Context, tx pgx.Tx, query string, args schedulingArgs, only *ids.UUID) (ids.UUID, error) {
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return ids.UUID{}, err
	}
	defer rows.Close()
	var best answerCandidate
	var tied bool
	for rows.Next() {
		var next answerCandidate
		if err := rows.Scan(&next.id, &next.rank); err != nil {
			return ids.UUID{}, err
		}
		if next.rank > best.rank {
			best, tied = next, false
		} else if next.rank == best.rank && next.id != best.id {
			tied = true
		}
	}
	if err := rows.Err(); err != nil {
		return ids.UUID{}, err
	}
	if tied || best.rank == 0 || best.rank == 5 || (only != nil && best.id != *only) {
		return ids.UUID{}, nil
	}
	return best.id, nil
}

func (s *Store) completeAnswerTx(ctx context.Context, tx pgx.Tx, evidence ids.ActivityID, task ids.UUID, in UpdateActivityInput) (int, error) {
	if task.IsZero() {
		return 0, nil
	}
	at := s.now()
	in.IsDone, in.recordedAt, in.recordZone = new(true), &at, s.recordZone
	trail := map[string]any{taskAnsweredBy: evidence.String()}
	maps.Copy(trail, in.Trail.Evidence)
	in.Trail.Evidence = trail
	if _, err := updateActivityInTx(ctx, tx, ids.From[ids.ActivityKind](task), in); err != nil {
		return 0, err
	}
	return 1, nil
}

// A lead response deadline is met by the team reaching the buyer, not by
// receiving another inquiry or importing an old interaction.
func (s *Store) completeLeadOutreach(ctx context.Context, evidence ids.ActivityID) (int, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return 0, err
	}
	completed := 0
	err := s.tx(ctx, func(tx pgx.Tx) error {
		args := schedulingArgs{}
		query := `SELECT task.id,` + answerRankSQL("task", "touch") + ` FROM activity task JOIN activity touch ON touch.id=` + args.add(evidence) + `
 WHERE ` + answerPoolSQL("task", "touch") + `
 AND ` + systemWorkSQL("task", args.add([]string{provenance.LeadSLATaskSource, provenance.LeadForContactSource})) + `
 AND ` + systemCapturedSQL("task", args.add(systemCapturedBy), args.add(systemCapturedByPattern)) + `
 AND EXISTS (SELECT 1 FROM activity_link l JOIN activity_link target ON target.lead_id=l.lead_id
 WHERE l.activity_id=touch.id AND target.activity_id=task.id)
 AND touch.archived_at IS NULL AND touch.restricted_at IS NULL
 AND ` + relstrength.InteractionCountsAtSQL("touch", "now()") + ` AND ` + occurredday.FromSQL("touch", "task.created_at") + `
 AND (touch.kind IN ('call','meeting') OR (touch.direction='outbound' AND ` + replyWentSQL("touch") + `
 AND (touch.kind<>'email' OR (touch.counterparty_outbound_attested AND ` + replyGuardSQL("touch") + ` IS NULL))))
 ORDER BY task.id FOR UPDATE OF task`
		task, err := uniqueAnswerTx(ctx, tx, query, args, nil)
		if err != nil {
			return err
		}
		completed, err = s.completeAnswerTx(ctx, tx, evidence, task, UpdateActivityInput{})
		return err
	})
	return completed, err
}
