// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"bytes"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// DealActivityList retains the limit for each deal, rather than cutting a shared page.
type DealActivityList struct {
	Activities []crmcontracts.Activity
	Truncated  bool
}

// ListActivitiesByDealTx uses the timeline's admission and enrichment for a batch.
func ListActivitiesByDealTx(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID, in ListActivitiesInput) (map[ids.UUID]DealActivityList, error) {
	if err := requireActivityListScope(ctx, tx, in); err != nil {
		return nil, err
	}
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return nil, err
	}
	var err error
	if in.mailIdentities, err = listMailSeatIdentities(ctx, tx, in); err != nil {
		return nil, err
	}
	if len(in.InactiveDealOwners) > 0 && in.RequestCurrentAsOf != nil {
		if in.ownerMailIdentities, err = storekit.InactiveOwnerMailIdentities(ctx, tx, in.InactiveDealOwners); err != nil {
			return nil, err
		}
	}
	limit := storekit.ClampLimit(in.Limit)
	var found dealRows
	if gatesApart(ctx, tx, in) {
		found, err = readAdmittedDealRows(ctx, tx, dealIDs, in, limit+1)
	} else {
		found, err = readDealRowsInOneStatement(ctx, tx, dealIDs, in, limit+1)
	}
	if err != nil {
		return nil, err
	}
	return finishDealActivityLists(ctx, tx, found, in, limit)
}

// dealRows is each deal's activities in the list's order, and every named row
// once.
type dealRows struct {
	byDeal map[ids.UUID][]ids.UUID
	rows   map[ids.UUID]crmcontracts.Activity
}

// readDealRowsInOneStatement reads the first limit rows of each deal, with the
// access gate in the statement.
func readDealRowsInOneStatement(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID, in ListActivitiesInput, limit int) (dealRows, error) {
	where, content, sorted, args, err := listActivitiesFilter(ctx, in)
	if err != nil {
		return dealRows{}, err
	}
	arg := func(v any) int { args = append(args, v); return len(args) }
	deals, err := readableDealBatchSQL(ctx, dealIDs, arg)
	if err != nil {
		return dealRows{}, err
	}
	order := sorted.OrderBy()
	if in.RequestReviewAsOf != nil || in.RequestCurrentAsOf != nil {
		order = requestPriorityOrder
	}
	from := `deal d CROSS JOIN LATERAL (SELECT a.id FROM activity a
		WHERE ` + strings.Join(append(where, onDealSQL), " AND ") + order + fmt.Sprintf(" LIMIT %d", limit) +
		`) selected JOIN activity a ON a.id = selected.id`
	from, content = ActivityContentFrom(from, content)
	columns, err := activityColumns(ctx, content, arg)
	if err != nil {
		return dealRows{}, err
	}
	rows, err := tx.Query(ctx, `SELECT `+columns+`, d.id AS linked_deal_id
		FROM `+from+` WHERE `+deals+` ORDER BY d.id, `+strings.TrimPrefix(order, " ORDER BY "), listPlanArgs(ctx, in, args)...)
	if err != nil {
		return dealRows{}, err
	}
	defer rows.Close()
	out := dealRows{byDeal: map[ids.UUID][]ids.UUID{}, rows: map[ids.UUID]crmcontracts.Activity{}}
	for rows.Next() {
		var dealID ids.UUID
		activity, err := scanActivity(ctx, storekit.TrailingColumns{Row: rows, Dest: []any{&dealID}})
		if err != nil {
			return dealRows{}, err
		}
		id := ids.UUID(activity.Id)
		out.byDeal[dealID] = append(out.byDeal[dealID], id)
		out.rows[id] = activity
	}
	return out, rows.Err()
}

// readAdmittedDealRows reads the first limit rows of each deal that the reader
// may see. A deal whose candidates were mostly refused is read further, alone.
func readAdmittedDealRows(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID, in ListActivitiesInput, limit int) (dealRows, error) {
	in.gatedApart = true
	out := dealRows{byDeal: map[ids.UUID][]ids.UUID{}}
	access := map[ids.UUID]auth.ActivityAccess{}
	var named []ids.UUID
	for read, pending := limit, dealIDs; len(pending) > 0; read *= refillFactor {
		candidates, err := readDealCandidates(ctx, tx, pending, in, read)
		if err != nil {
			return dealRows{}, err
		}
		judged, err := auth.ActivityAccessOf(ctx, tx, slices.Concat(slices.Collect(maps.Values(candidates))...))
		if err != nil {
			return dealRows{}, err
		}
		maps.Copy(access, judged)
		pending = nil
		for deal, found := range candidates {
			complete := len(found) < read
			found = slices.DeleteFunc(found, func(id ids.UUID) bool { return !in.admits(access[id]) })
			if !complete && len(found) < limit {
				pending = append(pending, deal)
				continue
			}
			if len(found) > 0 {
				out.byDeal[deal] = found[:min(len(found), limit)]
				named = append(named, out.byDeal[deal]...)
			}
		}
	}
	slices.SortFunc(named, func(a, b ids.UUID) int { return bytes.Compare(a[:], b[:]) })
	var err error
	out.rows, err = readAdmittedRows(ctx, tx, in, slices.Compact(named), access)
	return out, err
}

// readDealCandidates reads the first limit unchecked rows of each deal the
// reader may see, in the list's order.
func readDealCandidates(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID, in ListActivitiesInput, limit int) (map[ids.UUID][]ids.UUID, error) {
	where, _, sorted, args, err := listActivitiesFilter(ctx, in)
	if err != nil {
		return nil, err
	}
	arg := func(v any) int { args = append(args, v); return len(args) }
	deals, err := readableDealBatchSQL(ctx, dealIDs, arg)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT d.id, picked.id FROM deal d CROSS JOIN LATERAL (
		SELECT a.id, row_number() OVER (%[1]s) AS place FROM activity a WHERE %[2]s %[1]s LIMIT %[3]d) picked
		WHERE %[4]s ORDER BY d.id, picked.place`,
		sorted.OrderBy(), strings.Join(append(where, onDealSQL), " AND "), limit, deals), listPlanArgs(ctx, in, args)...)
	if err != nil {
		return nil, fmt.Errorf("activities: reading the candidates on each deal: %w", err)
	}
	out := map[ids.UUID][]ids.UUID{}
	var deal, id ids.UUID
	if _, err := pgx.ForEachRow(rows, []any{&deal, &id}, func() error {
		out[deal] = append(out[deal], id)
		return nil
	}); err != nil {
		return nil, fmt.Errorf("activities: reading the candidates on each deal: %w", err)
	}
	return out, nil
}

// onDealSQL keeps the activities of the deal in the outer row.
const onDealSQL = `EXISTS (SELECT 1 FROM activity_link on_deal
		WHERE on_deal.activity_id = a.id AND on_deal.deal_id = d.id)`

const batchDealOwnerSQL = "d.owner_id"

func readableDealBatchSQL(ctx context.Context, dealIDs []ids.UUID, arg func(any) int) (string, error) {
	where := fmt.Sprintf("d.id = ANY($%d) AND d.archived_at IS NULL", arg(dealIDs))
	scope, err := auth.ScopeClauseFor(ctx, "deal", "d", arg)
	if scope != "" {
		where += " AND " + scope
	}
	return where, err
}

// finishDealActivityLists fills the rows once and deals them out, each deal cut
// to limit.
func finishDealActivityLists(ctx context.Context, tx pgx.Tx, found dealRows, in ListActivitiesInput, limit int) (map[ids.UUID]DealActivityList, error) {
	positions := make(map[ids.UUID]int, len(found.rows))
	unique := make([]crmcontracts.Activity, 0, len(found.rows))
	for id, row := range found.rows {
		positions[id] = len(unique)
		unique = append(unique, row)
	}
	var err error
	if in.FactsAndCreatorsOnly {
		err = finishCreatedFacts(ctx, tx, unique, listClock(in))
	} else {
		err = FinishActivityRows(ctx, tx, in.Columns, unique, listClock(in))
	}
	if err != nil {
		return nil, err
	}
	out := make(map[ids.UUID]DealActivityList, len(found.byDeal))
	for dealID, wanted := range found.byDeal {
		page := DealActivityList{Truncated: len(wanted) > limit}
		for _, id := range wanted[:min(len(wanted), limit)] {
			if at, read := positions[id]; read {
				page.Activities = append(page.Activities, unique[at])
			}
		}
		out[dealID] = page
	}
	return out, nil
}

// finishCreatedFacts fills rows with the mail facts and the creators and
// nothing else, for a reader that decides from who wrote a row.
func finishCreatedFacts(ctx context.Context, tx pgx.Tx, rows []crmcontracts.Activity, asOf time.Time) error {
	if err := WithEmailRowFacts(ctx, tx, rows, asOf); err != nil {
		return err
	}
	return WithCreators(ctx, tx, rows)
}

// LockDealActivitiesTx holds every activity linked to the deal until tx ends.
// A writer that changes one of them, such as a verdict on a mail, waits for tx.
// tx waits for a writer that got there first, and a later read in tx sees what
// it committed. Take it before any lock on the deal: writers lock the activity
// first and the deal after. A new link waits on a later lock of the deal row.
func LockDealActivitiesTx(ctx context.Context, tx pgx.Tx, deal ids.UUID) error {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `SELECT a.id FROM activity a JOIN activity_link al ON al.activity_id = a.id
		WHERE al.deal_id = $1 ORDER BY a.id FOR SHARE OF a`, deal); err != nil {
		return fmt.Errorf("activities: holding the deal's activities: %w", err)
	}
	return nil
}
