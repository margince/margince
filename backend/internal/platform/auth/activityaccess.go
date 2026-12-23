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
	"maps"
	"slices"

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
// Outside a snapshot a caller reads its rows first and asks here after, so a
// grant taken back in between still hides the row.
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

// BoundedActivityIDs returns nil when the gate must stay in SQL.
// An empty slice means the candidate query found nothing.
func BoundedActivityIDs(ctx context.Context, tx pgx.Tx, query string, args []any) ([]ids.UUID, error) {
	const batch = 512
	if !snapshotreads.Active(ctx, tx) {
		return nil, nil
	}
	rows, err := tx.Query(ctx, fmt.Sprintf("SELECT * FROM (%s) candidates LIMIT %d", query, batch+1), args...)
	if err != nil {
		return nil, fmt.Errorf("read activity candidates: %w", err)
	}
	candidates, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return nil, fmt.Errorf("scan activity candidates: %w", err)
	}
	if len(candidates) > batch {
		return nil, nil
	}
	return candidates, nil
}

// ActivityContentAmong gates a projection whose candidate query returns activity ids.
// A larger set or a transaction without a snapshot keeps the check in the projection.
func ActivityContentAmong(ctx context.Context, tx pgx.Tx, alias, query string, args []any, arg func(any) int) (string, error) {
	candidates, err := BoundedActivityIDs(ctx, tx, query, args)
	if err != nil {
		return "", err
	}
	if candidates == nil {
		return ActivityContentClause(ctx, alias, arg)
	}
	return ActivityContentForIDs(ctx, tx, alias, candidates, arg)
}

// ActivityContentForIDs keeps archive policy with the reader, as ActivityContentClause does.
func ActivityContentForIDs(ctx context.Context, tx pgx.Tx, alias string, candidates []ids.UUID, arg func(any) int) (string, error) {
	if !snapshotreads.Active(ctx, tx) {
		return ActivityContentClause(ctx, alias, arg)
	}
	allowed, err := permittedContent(ctx, tx, candidates)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s.id = ANY($%d::uuid[])", alias, arg(allowed)), nil
}

func permittedContent(ctx context.Context, tx pgx.Tx, candidates []ids.UUID) ([]ids.UUID, error) {
	allowed, err := ActivityContentSubset(ctx, tx, candidates, false)
	if err != nil {
		return nil, err
	}
	return slices.AppendSeq([]ids.UUID{}, maps.Keys(allowed)), nil
}

// ContentReadableInSnapshot returns the same id set as ContentReadableActivitiesSQL.
// The candidate CTE belongs to both the standalone read and its consumer.
func ContentReadableInSnapshot(ctx context.Context, tx pgx.Tx, with, need string, args []any, arg func(any) int) (string, error) {
	candidates, err := BoundedActivityIDs(ctx, tx, with+" "+need, args)
	if err != nil {
		return "", err
	}
	if candidates == nil {
		return ContentReadableActivitiesSQL(ctx, need, arg)
	}
	allowed, err := permittedContent(ctx, tx, candidates)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("SELECT unnest($%d::uuid[]) AS id", arg(allowed)), nil
}

// CountReadableActivities counts a query's distinct activity ids, with archive policy in the query.
func CountReadableActivities(ctx context.Context, tx pgx.Tx, query string, args []any) (int, error) {
	candidates, err := BoundedActivityIDs(ctx, tx, query, args)
	if err != nil {
		return 0, err
	}
	if candidates != nil {
		allowed, err := ActivityContentSubset(ctx, tx, candidates, false)
		return len(allowed), err
	}
	readable, err := ContentReadableActivitiesSQL(ctx, query, func(v any) int { args = append(args, v); return len(args) })
	if err != nil {
		return 0, err
	}
	var n int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM ("+readable+") permitted", args...).Scan(&n); err != nil {
		return 0, fmt.Errorf("count readable activities: %w", err)
	}
	return n, nil
}
