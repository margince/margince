// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// The planned lane's open tasks, read at once: those due in a first window,
// those due later, and the reader's due reminders. The filter that decides
// which tasks are current work is most of such a statement. One statement
// finds the candidates of every window, so that filter is planned once.

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// TaskWindowsAsked is which open tasks ListTaskWindows reads.
type TaskWindowsAsked struct {
	// Tasks narrows whose tasks are read. Its OpenAndDueBy ends the first
	// window and its Limit bounds that window's list.
	Tasks ListActivitiesInput
	// LaterBy ends the window that starts where the first one ends.
	LaterBy    time.Time
	LaterLimit int
	// Reminders asks for every due reminder of the reader's own.
	Reminders bool
}

// TaskWindows answers TaskWindowsAsked. A reminded task is also in the list of
// the window it is due in.
type TaskWindows struct {
	Open, Later, Reminders []crmcontracts.Activity
	// OpenTotal counts the first window and the due reminders past the limit.
	OpenTotal int
}

// taskCandidate is one unchecked open task, the windows it falls in and its
// place in each order. Its place among the later tasks counts those only.
type taskCandidate struct {
	id                                  ids.UUID
	open, later, reminded               bool
	duePlace, laterPlace, reminderPlace int
}

// ListTaskWindows reads every window in one snapshot.
func (s *Store) ListTaskWindows(ctx context.Context, asked TaskWindowsAsked) (TaskWindows, error) {
	asked.Tasks.sentReader = readerOrNobody(ctx)
	if asked.Tasks.AsOf == nil {
		asked.Tasks.AsOf = new(s.now())
	}
	var out TaskWindows
	err := database.WithSnapshot(ctx, s.db.Pool(), func(ctx context.Context) error {
		return s.tx(ctx, func(tx pgx.Tx) (err error) {
			if err := requireActivityListScope(ctx, tx, asked.Tasks); err != nil {
				return err
			}
			if asked.Tasks.mailIdentities, err = listMailSeatIdentities(ctx, tx, asked.Tasks); err != nil {
				return err
			}
			out, err = readTaskWindows(ctx, tx, asked)
			return err
		})
	})
	return out, err
}

func readTaskWindows(ctx context.Context, tx pgx.Tx, asked TaskWindowsAsked) (TaskWindows, error) {
	statement, args, err := taskWindowsStatement(ctx, asked)
	if err != nil {
		return TaskWindows{}, err
	}
	in := asked.Tasks
	var open, later, reminded []taskCandidate
	var access map[ids.UUID]auth.ActivityAccess
	for read := asked.LaterLimit * refillFactor; ; read *= refillFactor {
		found, err := readTaskCandidates(ctx, tx, in, statement, append(slices.Clone(args), read))
		if err != nil {
			return TaskWindows{}, err
		}
		named := make([]ids.UUID, len(found))
		deepest := 0
		for i, c := range found {
			named[i] = c.id
			if c.later {
				deepest = max(deepest, c.laterPlace)
			}
		}
		if access, err = auth.ActivityAccessOf(ctx, tx, named); err != nil {
			return TaskWindows{}, err
		}
		found = slices.DeleteFunc(found, func(c taskCandidate) bool { return !in.admits(access[c.id]) })
		open = inWindow(found, func(c taskCandidate) (bool, int) { return c.open, c.duePlace })
		// A task of the first window can lie past read. Later ones before it are
		// then not read yet, so the later list stops at read.
		later = inWindow(found, func(c taskCandidate) (bool, int) { return c.later && c.laterPlace <= read, c.laterPlace })
		reminded = inWindow(found, func(c taskCandidate) (bool, int) { return c.reminded, c.reminderPlace })
		if len(later) >= asked.LaterLimit || deepest < read {
			total := 0
			for _, c := range found {
				if c.open || c.reminded {
					total++
				}
			}
			open = open[:min(len(open), storekit.ClampLimit(in.Limit))]
			later = later[:min(len(later), asked.LaterLimit)]
			lists, err := readTaskLists(ctx, tx, in, access, open, later, reminded)
			if err != nil {
				return TaskWindows{}, err
			}
			return TaskWindows{Open: lists[0], Later: lists[1], Reminders: lists[2], OpenTotal: total}, nil
		}
	}
}

// inWindow keeps the candidates of one window, in that window's order.
func inWindow(found []taskCandidate, window func(taskCandidate) (in bool, place int)) []taskCandidate {
	var kept []taskCandidate
	for _, c := range found {
		if in, _ := window(c); in {
			kept = append(kept, c)
		}
	}
	slices.SortFunc(kept, func(a, b taskCandidate) int {
		_, left := window(a)
		_, right := window(b)
		return left - right
	})
	return kept
}

// readTaskLists reads the rows of the lists once and deals them out.
func readTaskLists(
	ctx context.Context, tx pgx.Tx, in ListActivitiesInput, access map[ids.UUID]auth.ActivityAccess, lists ...[]taskCandidate,
) ([][]crmcontracts.Activity, error) {
	var named []ids.UUID
	asked := map[ids.UUID]bool{}
	for _, c := range slices.Concat(lists...) {
		if !asked[c.id] {
			asked[c.id] = true
			named = append(named, c.id)
		}
	}
	read, err := readAdmittedRows(ctx, tx, in, named, access)
	if err != nil {
		return nil, err
	}
	rows := make([]crmcontracts.Activity, 0, len(named))
	place := make(map[ids.UUID]int, len(named))
	for _, id := range named {
		if row, ok := read[id]; ok {
			place[id] = len(rows)
			rows = append(rows, row)
		}
	}
	if err := finishListedRows(ctx, tx, in, rows); err != nil {
		return nil, err
	}
	out := make([][]crmcontracts.Activity, len(lists))
	for i, list := range lists {
		for _, c := range list {
			if at, ok := place[c.id]; ok {
				out[i] = append(out[i], rows[at])
			}
		}
	}
	return out, nil
}

func readTaskCandidates(ctx context.Context, tx pgx.Tx, in ListActivitiesInput, statement string, args []any) ([]taskCandidate, error) {
	rows, err := tx.Query(ctx, statement, listPlanArgs(ctx, in, args)...)
	if err != nil {
		return nil, fmt.Errorf("activities: reading which open tasks are due: %w", err)
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (c taskCandidate, err error) {
		return c, row.Scan(&c.id, &c.open, &c.later, &c.reminded, &c.duePlace, &c.laterPlace, &c.reminderPlace)
	})
	if err != nil {
		return nil, fmt.Errorf("activities: reading which open tasks are due: %w", err)
	}
	return found, nil
}

// taskWindowsStatement reads every candidate of the first window and of the
// reminders. Of the later window it reads the first ones, up to the argument
// after args: an undated backlog can be long.
func taskWindowsStatement(ctx context.Context, asked TaskWindowsAsked) (string, []any, error) {
	until := asked.Tasks.OpenAndDueBy
	shared := asked.Tasks
	shared.gatedApart, shared.OpenAndDueBy, shared.Sort = true, nil, new(dueQueueSort)
	where, _, due, args, err := listActivitiesFilter(ctx, shared)
	if err != nil {
		return "", nil, err
	}
	arg := func(v any) int { args = append(args, v); return len(args) }
	open := asked.Tasks
	later := asked.Tasks
	later.OpenAndDueBy, later.OpenAndDueAfter = &asked.LaterBy, until
	reminded := sqlFalse
	if asked.Reminders {
		reminded = dueReminderClause("a", sprintf("$%d", arg(ReminderReader(ctx))), reminderClockOf(shared), arg)
	}
	soonest, err := timelineSort(ctx, ListActivitiesInput{RemindersDue: true}, arg)
	if err != nil {
		return "", nil, err
	}
	statement := fmt.Sprintf(`SELECT id, open, later, reminded, due_place, later_place, reminder_place FROM (
  SELECT a.id, w.open, w.later, w.reminded, row_number() OVER (%[4]s) AS due_place,
         row_number() OVER (PARTITION BY w.later %[4]s) AS later_place, row_number() OVER (%[5]s) AS reminder_place
    FROM activity a CROSS JOIN LATERAL (SELECT coalesce(%[1]s, false) AS open, coalesce(%[2]s, false) AS later, coalesce(%[3]s, false) AS reminded) w
   WHERE a.kind = 'task' AND NOT a.is_done AND (w.open OR w.later OR w.reminded) AND %[6]s) placed
 WHERE open OR reminded OR later_place <= $%[7]d`,
		allOf(openTaskWindowClauses(open, "", arg)), allOf(openTaskWindowClauses(later, "", arg)), reminded,
		due.OrderBy(), soonest.OrderBy(), strings.Join(where, " AND "), len(args)+1)
	return statement, args, nil
}

func allOf(clauses []string) string { return "(" + strings.Join(clauses, " AND ") + ")" }
