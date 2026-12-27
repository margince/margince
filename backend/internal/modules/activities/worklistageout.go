// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"time"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
)

// worklistAgeOutDays is how long past its due date an open task stays on the
// Worklist. Past it an unadopted task is history rather than today's work, and a queue
// that keeps every missed date forever is one nobody can finish. The task itself
// is untouched: still open and still on its record.
const worklistAgeOutDays = 30

// worklistAgeOutClause keeps a row unless it is a task due more than
// worklistAgeOutDays before asOf. A human reopening keeps the task current.
// A row still pinned in effect by the user that
// pinner names stays regardless, because a pin is someone keeping it on purpose.
// So does a task whose reminder is due for that user: they asked to be reminded.
//
// dayZone is the SQL zone the 30 days count in (storekit.DayZoneSQL), the list's
// own. pinner is a SQL expression, not a value: the reader's own placeholder
// for the day's page, the assignee column for the team board.
func worklistAgeOutClause(ctx context.Context, asOf time.Time, pinner, identities, dayZone string, arg func(any) int) string {
	floor := sprintf("$%d", arg(asOf.AddDate(0, 0, -worklistAgeOutDays)))
	return storekit.CurrentTaskClause("a", asOf, identities, arg) + " AND " + sprintf(`(a.kind <> 'task' OR (`+storekit.TaskDueSQL("a")+` IS NULL AND NOT `+closedSuggestionSQL(ctx)+`) OR `+storekit.TaskDueFromInSQL("a", floor, dayZone)+`
		OR `+humanReopenedTaskSQL("a")+`
		OR (%s, a.id::text) IN (SELECT reader_id, row_id FROM %s wp WHERE wp.source = '`+string(briefapi.WorklistItemSourceTask)+`')
		OR %s)`,
		pinner, auth.EffectiveWorklistPinsSQL(arg),
		dueReminderClause("a", pinner, asOf, arg))
}

func humanReopenedTaskSQL(alias string) string {
	return `EXISTS (SELECT 1 FROM audit_log adoption WHERE adoption.entity_type = 'activity'
 AND adoption.entity_id = ` + alias + `.id AND adoption.actor_type = 'human'
 AND adoption.before->>'is_done' = 'true' AND adoption.after->>'is_done' = 'false'
 AND ` + storekit.AuditNotFromAnImport("adoption") + `)`
}

// worklistClauses are the narrowings that make a read the Worklist's.
func worklistClauses(ctx context.Context, in ListActivitiesInput, arg func(any) int) []string {
	if in.WorklistAsOf == nil {
		return nil
	}
	reader := readerOrNobody(ctx)
	if in.OwnQueueOf != nil {
		reader = in.OwnQueueOf.UUID
	} else if in.AssigneeID != nil {
		reader = in.AssigneeID.UUID
	}
	pinner := sprintf("$%d", arg(reader))
	return []string{
		auth.LiveIntakeTaskClause("a"),
		worklistAgeOutClause(ctx, *in.WorklistAsOf, pinner, sprintf("$%d::jsonb", arg(in.mailIdentities)), storekit.DayZoneSQL(in.DayZone, arg), arg),
	}
}
