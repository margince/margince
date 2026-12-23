// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/snapshotreads"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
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
	query := fmt.Sprintf(`WITH messages AS NOT MATERIALIZED (
 SELECT a.id, a.thread_key, a.kind, a.channel_provider FROM activity a
 WHERE a.archived_at IS NULL AND a.direction='inbound' AND a.kind IN ('email','message') AND %s)
 SELECT request_task.id FROM messages a JOIN activity request_task
 ON request_task.source_activity_id=a.id AND request_task.source_system='%s'
 UNION ALL
 SELECT back.id FROM messages a JOIN activity_reader_state mine ON mine.activity_id=a.id
 JOIN activity back ON %s
 WHERE mine.reader_id=$%d AND mine.state='%s' AND mine.reopen_on='reply' AND back.direction='inbound'`,
		reach, EmailRequestTaskSource, correspondence.ThreadSQL("back", "a"), arg(readerOrNobody(ctx)), stateSnoozed)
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
