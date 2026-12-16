// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package auth

// The activity gates asked of many rows at once. A read that shows activities
// from many lists finds its candidates first, without a gate, and asks here
// which of them the caller may see. Postgres then plans the gates once per
// connection and not once per list.

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/snapshotreads"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ActivityAccess is what the caller may do with one activity. The zero value
// is a row that is missing or that the caller may not learn about.
type ActivityAccess struct {
	// Discover is ActivityDiscoverClause: the caller may learn that it exists.
	Discover bool
	// Content is ActivityContentClause: the caller may read what it says.
	Content bool
	// Live is false for an archived row.
	Live bool
}

// ActivityAccessOf answers both activity gates for rowIDs in one statement.
// Inside a snapshotreads memo it asks only about the ids the same caller has
// not asked about yet. An id absent from the answer is the zero ActivityAccess.
// Outside a snapshot the check and the read that follows are two statements, so
// a change committed between them shows on the next read.
func ActivityAccessOf(ctx context.Context, tx pgx.Tx, rowIDs []ids.UUID) (map[ids.UUID]ActivityAccess, error) {
	p, err := rbacActor(ctx)
	if err != nil || len(rowIDs) == 0 {
		return map[ids.UUID]ActivityAccess{}, err
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	statement := accessStatements.render(p, "a", arg, accessStatementFor)
	// The text and its values are the whole rule for this caller, so another
	// caller in the same snapshot has another key.
	key := accessMemoKey{statement: statement, values: fmt.Sprint(args)}
	known, err := snapshotreads.Read(ctx, tx, key, func() (map[ids.UUID]ActivityAccess, error) {
		return map[ids.UUID]ActivityAccess{}, nil
	})
	if err != nil {
		return nil, err
	}
	asked := make([]ids.UUID, 0, len(rowIDs))
	pending := make(map[ids.UUID]bool, len(rowIDs))
	for _, id := range rowIDs {
		if _, done := known[id]; !done && !pending[id] {
			pending[id] = true
			asked = append(asked, id)
		}
	}
	if len(asked) > 0 {
		if err := readActivityAccess(ctx, tx, fmt.Sprintf("%s AND a.id = ANY($%d)", statement, arg(asked)), args, asked, known); err != nil {
			return nil, err
		}
	}
	out := make(map[ids.UUID]ActivityAccess, len(rowIDs))
	for _, id := range rowIDs {
		if access := known[id]; access.Discover {
			out[id] = access
		}
	}
	return out, nil
}

type accessMemoKey struct{ statement, values string }

// readActivityAccess adds the answer for each asked id to known, a refused one
// as the zero value. It adds nothing when the statement fails.
func readActivityAccess(ctx context.Context, tx pgx.Tx, statement string, args []any, asked []ids.UUID, known map[ids.UUID]ActivityAccess) error {
	rows, err := tx.Query(ctx, statement, args...)
	if err != nil {
		return fmt.Errorf("auth: reading which activities the caller may see: %w", err)
	}
	found := make(map[ids.UUID]ActivityAccess, len(asked))
	var id ids.UUID
	access := ActivityAccess{Discover: true}
	if _, err := pgx.ForEachRow(rows, []any{&id, &access.Live, &access.Content}, func() error {
		found[id] = access
		return nil
	}); err != nil {
		return fmt.Errorf("auth: reading which activities the caller may see: %w", err)
	}
	for _, id := range asked {
		known[id] = found[id]
	}
	return nil
}

// accessStatementFor is the statement up to its id test.
func accessStatementFor(p principal.Principal, alias string, arg func(any) int) string {
	return fmt.Sprintf(`SELECT %[1]s.id, %[1]s.archived_at IS NULL, coalesce((%[2]s), false) FROM activity %[1]s WHERE %[3]s`,
		alias, contentPastDiscover(p, alias, arg), discoverGateFor(p, alias, arg))
}

// ActivityContentSubset is EnsureActivityContentVisible, or its Live twin, over
// many activities.
func ActivityContentSubset(ctx context.Context, tx pgx.Tx, rowIDs []ids.UUID, live bool) (map[ids.UUID]bool, error) {
	return activitySubset(ctx, tx, rowIDs, live, func(a ActivityAccess) bool { return a.Content })
}

// ActivityDiscoverSubset is EnsureActivityVisible, or its Live twin, over many
// activities.
func ActivityDiscoverSubset(ctx context.Context, tx pgx.Tx, rowIDs []ids.UUID, live bool) (map[ids.UUID]bool, error) {
	return activitySubset(ctx, tx, rowIDs, live, func(a ActivityAccess) bool { return a.Discover })
}

func activitySubset(ctx context.Context, tx pgx.Tx, rowIDs []ids.UUID, live bool, admits func(ActivityAccess) bool) (map[ids.UUID]bool, error) {
	access, err := ActivityAccessOf(ctx, tx, rowIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[ids.UUID]bool, len(access))
	for id, a := range access {
		if admits(a) && (a.Live || !live) {
			out[id] = true
		}
	}
	return out, nil
}
