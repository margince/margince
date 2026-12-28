// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/snapshotreads"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// A reminder can stand for a message and a later reply can lift its snooze.
// Neither needs to be filed on the record itself.
func waitingAccess(ctx context.Context, tx pgx.Tx, in ListActivitiesInput) (activitySet, error) {
	if !recordWaitingRead(in) || !snapshotreads.Active(ctx, tx) {
		return activitySet{}, nil
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	reach, err := waitingReplyEntityClause(*in.EntityType, *in.EntityID, arg)
	if err != nil {
		return activitySet{}, err
	}
	// Include every set-aside thread. The waiting walk decides which replies wake it.
	aside := readerSetAsideSQL(fmt.Sprintf("$%d", arg(readerOrNobody(ctx))), "FALSE")
	query := fmt.Sprintf(`WITH messages AS NOT MATERIALIZED (
 SELECT a.id, a.thread_key, a.kind, a.channel_provider FROM activity a
 WHERE %s AND %s)
 SELECT request_task.id FROM messages a JOIN activity request_task
 ON request_task.source_activity_id=a.id AND request_task.source_system='%s'
 UNION ALL
 SELECT back.id FROM messages a
 JOIN activity back ON %s
 WHERE %s AND %s`,
		waitingInboundSQL, reach, EmailRequestTaskSource, correspondence.ThreadSQL("back", "a"), incomingReplySQL, aside)
	candidates, err := auth.BoundedActivityIDs(ctx, tx, query, args)
	if err != nil || candidates == nil {
		return activitySet{}, err
	}
	return admittedSet(ctx, tx, candidates)
}

func (s activitySet) waitingGates(ctx context.Context, arg func(any) int) (string, string, error) {
	if s.bounded {
		return activityMember("back", s.readable, arg), activityMember("request_task", s.shown, arg), nil
	}
	back, err := auth.ActivityContentClause(ctx, "back", arg)
	if err != nil {
		return "", "", err
	}
	task, err := requestTaskDiscoverClause(ctx, arg)
	return back, task, err
}

// A visible reminder can stand in for the mail even when somebody else
// holds it. The full waiting query has the scope needed to check this.
var otherHolderSQL = `$%[9]d = '00000000-0000-0000-0000-000000000000'::uuid
	OR (` + auth.WorkspaceAudienceSQL("request_task") + ` AND request_task.restricted_at IS NULL AND (%[22]s))
	OR ` + storekit.HumanWroteActivityClause("request_task")

func withoutRequestTaskSQL(reader, otherHolder string) string {
	return `NOT EXISTS (SELECT 1 FROM activity request_task
	     WHERE request_task.source_system = '` + EmailRequestTaskSource + `'
	       AND request_task.source_activity_id = a.id
	       AND (request_task.is_done OR (request_task.archived_at IS NULL
	         AND (request_task.assignee_id = ` + reader + ` OR ` + otherHolder + `))))`
}

// ConfirmedMailCoveredSQL lets Home skip the queue only when no visible
// request could still need a card. Filing on a deal alone proves nothing.
func ConfirmedMailCoveredSQL(ctx context.Context, reader ids.UUID, arg func(any) int) (string, error) {
	if !auth.ReadGranted(ctx, "activity") {
		return sqlTrue, nil
	}
	content, err := auth.ActivityMessageContentClause(ctx, "a", arg)
	if err != nil {
		return "", err
	}
	uncovered := withoutRequestTaskSQL(fmt.Sprintf("$%d", arg(reader)), sqlFalse)
	return `NOT EXISTS (SELECT FROM activity a WHERE ` + waitingInboundSQL + `
		AND ` + storekit.AsksUsClause("a") + ` AND ` + uncovered + ` AND (` + content + `))`, nil
}
