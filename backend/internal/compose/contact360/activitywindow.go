// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contact360

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

const initialWindow = 2 * (sectionCap + 1)

type sectionWindow struct {
	prefix, where, content string
	fold                   connector.FoldBound
	more                   bool
}

type sectionCandidate struct {
	id           ids.UUID
	at           time.Time
	calendarMail bool
}

// A joined read-committed transaction needs the gate in the projecting
// statement. An unusually dense second also stays in SQL to keep copies whole.
func inlineWindow(ctx context.Context, where string, arg func(any) int, order sectionOrder, draft bool) (sectionWindow, error) {
	gate := activityDiscoverScope
	content := "TRUE"
	if draft {
		gate = activityScope
	} else {
		var err error
		content, err = auth.ActivityAudienceArm(ctx, "a", arg)
		if err != nil {
			return sectionWindow{}, err
		}
	}
	scope, err := gate(ctx, arg)
	if err != nil {
		return sectionWindow{}, err
	}
	window := sectionWindow{where: where + " AND (" + scope + ")", content: content}
	if order == byRecency {
		window.prefix = "WITH contact_candidates AS MATERIALIZED (SELECT a.id FROM activity a WHERE " + window.where + ") "
		gated := "a.id IN (SELECT id FROM contact_candidates)"
		window.where = gated + " AND " + foldInvitation(gated)
	}
	return window, nil
}

// A meeting outside the window can still stand for mail inside it.
type visibleWindow struct {
	shown, readable []ids.UUID
	meetings        []ids.UUID
}

func (w *visibleWindow) add(ctx context.Context, tx pgx.Tx, batch []sectionCandidate, draft bool, where string, args []any) (bool, error) {
	candidates := make([]ids.UUID, 0, len(batch))
	var mail []ids.UUID
	for _, row := range batch {
		candidates = append(candidates, row.id)
		if row.calendarMail {
			mail = append(mail, row.id)
		}
	}
	var meetings []ids.UUID
	if len(mail) > 0 {
		// A calendar series can extend past both windows. Let SQL fold it in that case.
		query := activities.InvitationMeetingsSQL(where, len(args)+1) + fmt.Sprintf(" LIMIT %d", initialWindow+1)
		var err error
		meetings, err = activityIDs(ctx, tx, query, append(args, mail))
		if err != nil || len(meetings) > initialWindow {
			return false, err
		}
	}
	access, err := auth.ActivityAccessOf(ctx, tx, append(candidates, meetings...))
	if err != nil {
		return false, err
	}
	for _, id := range candidates {
		v := access[id]
		if visibleInSection(v, draft) {
			w.shown = append(w.shown, id)
			if v.Content {
				w.readable = append(w.readable, id)
			}
		}
	}
	for _, id := range meetings {
		v := access[id]
		if visibleInSection(v, draft) {
			w.meetings = append(w.meetings, id)
		}
	}
	return true, nil
}

func visibleInSection(v auth.ActivityAccess, draft bool) bool {
	return v.Live && v.Discover && (!draft || v.Content)
}

func (w visibleWindow) projection(more bool, arg func(any) int) sectionWindow {
	member := func(set []ids.UUID) string { return "a.id = ANY(" + bind(arg(set)) + "::uuid[])" }
	result := sectionWindow{where: member(w.shown), content: "coalesce(" + member(w.readable) + ", false)", more: more}
	if len(w.meetings) > 0 {
		result.where += " AND " + foldInvitation(member(w.meetings))
	}
	return result
}

func foldInvitation(meetings string) string {
	return activities.InvitationFoldSQL(meetings, auth.WorkspaceAudienceSQL("a")+" AND a.restricted_at IS NULL")
}

func candidateWindow(ctx context.Context, tx pgx.Tx, where string, args []any, order sectionOrder, limit, offset int) ([]sectionCandidate, bool, error) {
	args = append(args, limit+1, offset)
	query := fmt.Sprintf(`SELECT a.id,a.occurred_at,a.kind='email' AND a.calendar_uid IS NOT NULL
 FROM activity a WHERE %s AND (%s) ORDER BY %s LIMIT $%d OFFSET $%d`, auth.ActivityReadableClause("a"), where, order, len(args)-1, len(args))
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, false, fmt.Errorf("read contact timeline candidates: %w", err)
	}
	batch, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (sectionCandidate, error) {
		var c sectionCandidate
		err := row.Scan(&c.id, &c.at, &c.calendarMail)
		return c, err
	})
	if err != nil || len(batch) <= limit {
		return batch, false, err
	}
	// Copies agree on the second. A cut through that second could change the representative.
	if order == byRecency {
		edge := batch[limit].at.Unix()
		for limit > 0 && batch[limit-1].at.Unix() == edge {
			limit--
		}
	}
	return batch[:limit], true, nil
}

func activityIDs(ctx context.Context, tx pgx.Tx, query string, args []any) ([]ids.UUID, error) {
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("find contact activities: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
}
