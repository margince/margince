// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// The activity lists of one composed read, such as Home. Each list finds its
// candidates with a statement that holds no access gate. One statement then
// answers which of them the reader may see, and one reads the rows. Both have
// the same text for every list, so a connection plans each of them once.
//
// A candidate is an id nobody checked. It stays inside these functions until
// auth.ActivityAccessOf admits it.

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/snapshotreads"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// refillFactor is how much further each refill of a page reads, after the
// reader may not see enough of the candidates before it.
const refillFactor = 8

// gatesApart reports whether this list checks access in a statement of its
// own. The parts must see one state of the rows, so it needs the memo of a
// snapshot read. The waiting, request and folded lists keep the gate in their
// statement: they rank or group rows by what the gate admits.
func gatesApart(ctx context.Context, tx pgx.Tx, in ListActivitiesInput) bool {
	return snapshotreads.Active(ctx, tx) && !in.CollapseSeatCopies && !in.OrRemindersDue &&
		in.WaitingReplyAsOf == nil && in.RequestReviewAsOf == nil && in.RequestCurrentAsOf == nil
}

// admits is whether a list of this shape shows a row with this access.
func (in ListActivitiesInput) admits(access auth.ActivityAccess) bool {
	if filtersOnContent(in) {
		return access.Content
	}
	return access.Discover
}

// candidateRow is one unchecked row of a list, in the list's order.
type candidateRow struct {
	id  ids.UUID
	key *string
}

// readAdmittedPage reads a page and its lookahead row: the first limit+1
// candidates that the reader may see.
func readAdmittedPage(ctx context.Context, tx pgx.Tx, in ListActivitiesInput, limit int) (*storekit.ListSort, []pagedRow, error) {
	in.gatedApart = true
	where, _, sorted, args, err := listActivitiesFilter(ctx, in)
	if err != nil {
		return nil, nil, err
	}
	var page []candidateRow
	access := map[ids.UUID]auth.ActivityAccess{}
	for read := limit + 1; ; read *= refillFactor {
		rows, err := tx.Query(ctx, `SELECT a.id`+sorted.CursorKeySuffix()+` FROM activity a WHERE `+
			strings.Join(where, " AND ")+sorted.OrderBy()+fmt.Sprintf(" LIMIT %d", read), listPlanArgs(ctx, in, args)...)
		if err != nil {
			return nil, nil, fmt.Errorf("activities: reading a list's candidates: %w", err)
		}
		found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (c candidateRow, err error) {
			dest := []any{&c.id}
			if sorted.CursorKeySuffix() != "" {
				dest = append(dest, &c.key)
			}
			return c, row.Scan(dest...)
		})
		if err != nil {
			return nil, nil, fmt.Errorf("activities: reading a list's candidates: %w", err)
		}
		if access, err = auth.ActivityAccessOf(ctx, tx, candidateIDs(found)); err != nil {
			return nil, nil, err
		}
		page = admittedOf(in, found, access, limit+1)
		if len(page) > limit || len(found) < read {
			break
		}
	}
	rows, err := readAdmittedRows(ctx, tx, in, candidateIDs(page), access)
	if err != nil {
		return nil, nil, err
	}
	paged := make([]pagedRow, 0, len(page))
	for _, c := range page {
		if row, ok := rows[c.id]; ok {
			paged = append(paged, pagedRow{activity: row, key: c.key})
		}
	}
	return sorted, paged, nil
}

func candidateIDs(rows []candidateRow) []ids.UUID {
	out := make([]ids.UUID, len(rows))
	for i, row := range rows {
		out[i] = row.id
	}
	return out
}

// admittedOf keeps the first limit candidates the list may show.
func admittedOf(in ListActivitiesInput, found []candidateRow, access map[ids.UUID]auth.ActivityAccess, limit int) []candidateRow {
	kept := make([]candidateRow, 0, min(len(found), limit))
	for _, c := range found {
		if len(kept) < limit && in.admits(access[c.id]) {
			kept = append(kept, c)
		}
	}
	return kept
}

// readAdmittedRows reads the named rows that access admits. A row the reader
// may discover and not read comes back without its words, as a list shows it.
func readAdmittedRows(
	ctx context.Context, tx pgx.Tx, in ListActivitiesInput, named []ids.UUID, access map[ids.UUID]auth.ActivityAccess,
) (map[ids.UUID]crmcontracts.Activity, error) {
	out := make(map[ids.UUID]crmcontracts.Activity, len(named))
	var shown []ids.UUID
	// Never nil: a NULL array would leave the content decision NULL.
	readable := []ids.UUID{}
	for _, id := range named {
		if access[id].Discover {
			shown = append(shown, id)
		}
		if access[id].Content {
			readable = append(readable, id)
		}
	}
	if len(shown) == 0 {
		return out, nil
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	bound := fmt.Sprintf("a.id = ANY($%d::uuid[])", arg(shown))
	from, content := ActivityContentFrom("activity a", fmt.Sprintf("a.id = ANY($%d::uuid[])", arg(readable)))
	columns, err := activityColumns(ctx, content, arg)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT `+columns+` FROM `+from+` WHERE `+bound+` AND `+auth.ActivityAvailableClause("a"),
		listPlanArgs(ctx, in, args)...)
	if err != nil {
		return nil, fmt.Errorf("activities: reading the rows of a list: %w", err)
	}
	read, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (crmcontracts.Activity, error) { return scanActivity(ctx, row) })
	if err != nil {
		return nil, fmt.Errorf("activities: reading the rows of a list: %w", err)
	}
	for _, row := range read {
		out[ids.UUID(row.Id)] = row
	}
	return out, nil
}
