// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/snapshotreads"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// JustInDays is how far back a record page leads with what arrived. Older
// unanswered mail belongs to the Worklist's waiting lane, which ranks it.
const JustInDays = 7

const latestInboundLimit = 10

// LatestInbound reads what they sent on one record in the last JustInDays that
// nobody has answered, newest first, and the record's last exchange. Mail and
// messages come from the waiting_reply read, so this never judges a thread on its own.
func (s *Store) LatestInbound(ctx context.Context, entityType string, entityID ids.UUID) (activitiesapi.LatestInboundList, error) {
	var out activitiesapi.LatestInboundList
	err := database.WithReadAdmission(ctx, s.db.Pool(), func(ctx context.Context) error {
		return database.WithSnapshot(ctx, s.db.Pool(), func(ctx context.Context) error {
			// Each read carries the row scope and plans far longer than it runs.
			return database.ReuseGenericPlans(ctx, func(ctx context.Context) (err error) {
				out, err = s.readLatestInbound(ctx, entityType, entityID)
				return err
			})
		})
	})
	return out, err
}

func (s *Store) readLatestInbound(ctx context.Context, entityType string, entityID ids.UUID) (activitiesapi.LatestInboundList, error) {
	now := s.now()
	since := now.Add(-JustInDays * 24 * time.Hour)
	var out activitiesapi.LatestInboundList
	err := s.tx(ctx, func(tx pgx.Tx) error {
		ctx, release, err := snapshotreads.OpenChecked(ctx, tx)
		if err != nil {
			return err
		}
		defer release()
		// An unknown record is a 404, which the timeline's own gate serves as an empty list.
		if err := auth.EnsureVisibleExisting(ctx, tx, entityType, entityID); err != nil {
			return err
		}
		columns, err := s.activityColumnsIn(ctx, tx)
		if err != nil {
			return err
		}
		read := func(in ListActivitiesInput) ([]commonapi.Activity, error) {
			in.EntityType, in.EntityID, in.AsOf, in.Columns = &entityType, &entityID, &now, columns
			rows, _, err := s.ListActivitiesIn(ctx, tx, in)
			return rows, err
		}
		limit, note, form := latestInboundLimit, string(commonapi.ActivityKindNote), provenance.WebFormSource
		waiting, err := read(ListActivitiesInput{OccurredAfter: &since, WaitingReply: true, Limit: &limit})
		if err != nil {
			return err
		}
		forms, err := read(ListActivitiesInput{OccurredAfter: &since, Kind: &note, SourceSystem: &form, Limit: &limit})
		if err != nil {
			return err
		}
		answers, err := s.newestTied(ctx, tx, ListActivitiesInput{
			EntityType: &entityType, EntityID: &entityID, AsOf: &now, Columns: columns, AnswersThem: true,
		})
		if err != nil {
			return err
		}
		if out.Data, err = markLatestInboundTasks(ctx, tx, unansweredInbound(waiting, forms, answers), now); err != nil {
			return err
		}
		if out.LastExchange, err = s.lastExchange(ctx, tx, entityType, entityID, now, columns); err != nil {
			return err
		}
		if out.LastInbound, err = s.lastWrote(ctx, tx, entityType, entityID, commonapi.ActivityDirectionInbound, now, columns); err != nil {
			return err
		}
		out.LastOutbound, err = s.lastWrote(ctx, tx, entityType, entityID, commonapi.ActivityDirectionOutbound, now, columns)
		return err
	})
	return out, err
}

// unansweredInbound merges the waiting mail and messages with the website forms no row of newestAnswers answers,
// newest first and at most latestInboundLimit. An older answer cannot answer a form the newest ones leave open.
func unansweredInbound(waiting, forms, newestAnswers []commonapi.Activity) []activitiesapi.LatestInbound {
	items := []activitiesapi.LatestInbound{}
	for _, row := range waiting {
		switch row.Kind {
		case commonapi.ActivityKindEmail:
			items = append(items, activitiesapi.LatestInbound{Activity: row, Kind: activitiesapi.LatestInboundKindEmail})
		case commonapi.ActivityKindMessage:
			items = append(items, activitiesapi.LatestInbound{Activity: row, Kind: activitiesapi.LatestInboundKindMessage})
		}
	}
	for _, row := range forms {
		answered := slices.ContainsFunc(newestAnswers, func(answer commonapi.Activity) bool {
			return occurredday.Answers(momentOf(answer), momentOf(row))
		})
		if !answered {
			items = append(items, activitiesapi.LatestInbound{Activity: row, Kind: activitiesapi.LatestInboundKindWebForm})
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].Activity.OccurredAt.After(items[j].Activity.OccurredAt)
	})
	if len(items) > latestInboundLimit {
		items = items[:latestInboundLimit]
	}
	return items
}

func momentOf(row commonapi.Activity) occurredday.Moment {
	return occurredday.Moment{At: row.OccurredAt, DateOnly: occurredday.IsDay(row.OccurredPrecision)}
}

// answersThemSQL keeps a row under alias a that answers them at now. That is
// anything we sent, or a call or meeting that kept us in touch
// (relstrength.HadContactSQL), so a meeting still to come answers nobody yet.
// A note answers nobody, and neither does a forward to self.
func answersThemSQL(now string) string {
	return `((a.kind IN ('email', 'message') AND a.direction = 'outbound' AND NOT ` + relstrength.ForwardToSelfSQL("a") +
		`) OR (a.kind IN ('call', 'meeting') AND ` + relstrength.HadContactSQL("a", now) + `))`
}

// markLatestInboundTasks drops an item a task already stands for, which
// waiting_reply does for mail and a form needs here, and sets accepts_request.
// That test is the one takeEmailRequest makes, so an item offered as accepting
// its request is one the server accepts.
func markLatestInboundTasks(ctx context.Context, tx pgx.Tx, items []activitiesapi.LatestInbound, now time.Time) ([]activitiesapi.LatestInbound, error) {
	if len(items) == 0 {
		return items, nil
	}
	wanted := make([]ids.UUID, len(items))
	for i, item := range items {
		wanted[i] = ids.UUID(item.Activity.Id)
	}
	args := []any{}
	arg := func(value any) int { args = append(args, value); return len(args) }
	in, instant := arg(wanted), fmt.Sprintf("$%d", arg(now))
	// A task that is no longer current work stands for nothing.
	current := storekit.CurrentTaskClause("task", now, "'[]'::jsonb", arg)
	rows, err := tx.Query(ctx, storekit.SQLf(`SELECT a.id,
 %s OR EXISTS (SELECT 1 FROM activity task WHERE task.kind = 'task'
   AND task.source_activity_id = a.id AND NOT task.is_done AND task.archived_at IS NULL AND %s),
 coalesce((%s) AND %s, false)
 FROM activity a WHERE a.id = ANY($%d)`, openRequestReminderSQL, current, reviewableRequestSQL(instant),
		occurredday.BegunSQL("a", instant), in), args...)
	if err != nil {
		return nil, fmt.Errorf("activities: reading what stands for the latest inbound: %w", err)
	}
	defer rows.Close()
	type mark struct{ hasTask, acceptsRequest bool }
	marks := map[ids.UUID]mark{}
	for rows.Next() {
		var id ids.UUID
		var m mark
		if err := rows.Scan(&id, &m.hasTask, &m.acceptsRequest); err != nil {
			return nil, err
		}
		marks[id] = m
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	open := items[:0]
	for _, item := range items {
		m := marks[ids.UUID(item.Activity.Id)]
		if m.hasTask {
			continue
		}
		// Accepting reads the request's content, which a withheld row refuses.
		withheld := item.Activity.ContentState != nil &&
			*item.Activity.ContentState == commonapi.ActivityContentStateWithheld
		item.AcceptsRequest = m.acceptsRequest && !withheld
		open = append(open, item)
	}
	return open, nil
}
