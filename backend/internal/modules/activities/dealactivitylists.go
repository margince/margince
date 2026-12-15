// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/workforce"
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
	if in.InactiveDealOwnerMail && in.RequestCurrentAsOf != nil {
		if in.ownerMailIdentities, err = inactiveOwnersMail(ctx, tx, dealIDs); err != nil {
			return nil, err
		}
	}
	where, content, sorted, args, err := listActivitiesFilter(ctx, in)
	if err != nil {
		return nil, err
	}
	arg := func(v any) int { args = append(args, v); return len(args) }
	deals, err := readableDealBatchSQL(ctx, dealIDs, arg)
	if err != nil {
		return nil, err
	}
	where = append(where, `EXISTS (SELECT 1 FROM activity_link on_deal
		WHERE on_deal.activity_id = a.id AND on_deal.deal_id = d.id)`)
	order := sorted.OrderBy()
	if in.RequestReviewAsOf != nil || in.RequestCurrentAsOf != nil {
		order = requestPriorityOrder
	}
	limit := storekit.ClampLimit(in.Limit)
	from := `deal d CROSS JOIN LATERAL (SELECT a.id FROM activity a
		WHERE ` + strings.Join(where, " AND ") + order + fmt.Sprintf(" LIMIT %d", limit+1) +
		`) selected JOIN activity a ON a.id = selected.id`
	from, content = ActivityContentFrom(from, content)
	columns, err := activityColumns(ctx, content, arg)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT `+columns+`, d.id AS linked_deal_id
		FROM `+from+` WHERE `+deals+` ORDER BY d.id, `+strings.TrimPrefix(order, " ORDER BY "), waitingListArgs(ctx, in, args)...)
	if err != nil {
		return nil, err
	}
	return collectDealActivityLists(ctx, tx, rows, in, limit)
}

// batchDealOwnerSQL is the owner of the deal a batched read's row is read for.
const batchDealOwnerSQL = "d.owner_id"

// inactiveOwnersMail reads the addresses of the deals' owners who no longer
// sign in. They count only on those owners' own deals, so no other read sees them.
func inactiveOwnersMail(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID) (map[string][]string, error) {
	// Skip both identity reads when every owner can still sign in or accept an invitation.
	rows, err := tx.Query(ctx, `SELECT DISTINCT d.owner_id FROM deal d
 JOIN app_user u ON u.id = d.owner_id
 WHERE d.id = ANY($1) AND u.removed_at IS NULL AND NOT (`+workforce.ActivatableMemberSQL("u")+`)`, dealIDs)
	if err != nil {
		return nil, fmt.Errorf("activities: reading the deals' owners: %w", err)
	}
	owners, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return nil, fmt.Errorf("activities: reading the deals' owners: %w", err)
	}
	return storekit.InactiveOwnerMailIdentities(ctx, tx, owners)
}

func readableDealBatchSQL(ctx context.Context, dealIDs []ids.UUID, arg func(any) int) (string, error) {
	where := fmt.Sprintf("d.id = ANY($%d) AND d.archived_at IS NULL", arg(dealIDs))
	scope, err := auth.ScopeClauseFor(ctx, "deal", "d", arg)
	if scope != "" {
		where += " AND " + scope
	}
	return where, err
}

func collectDealActivityLists(ctx context.Context, tx pgx.Tx, rows pgx.Rows, in ListActivitiesInput, limit int) (map[ids.UUID]DealActivityList, error) {
	defer rows.Close()
	byDeal := map[ids.UUID][]ids.UUID{}
	positions := map[ids.UUID]int{}
	var unique []crmcontracts.Activity
	for rows.Next() {
		var dealID ids.UUID
		activity, err := scanActivity(ctx, storekit.TrailingColumns{Row: rows, Dest: []any{&dealID}})
		if err != nil {
			return nil, err
		}
		id := ids.UUID(activity.Id)
		byDeal[dealID] = append(byDeal[dealID], id)
		if _, seen := positions[id]; !seen {
			positions[id] = len(unique)
			unique = append(unique, activity)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	var err error
	if in.FactsAndCreatorsOnly {
		err = finishCreatedFacts(ctx, tx, unique, listClock(in))
	} else {
		err = FinishActivityRows(ctx, tx, in.Columns, unique, listClock(in))
	}
	if err != nil {
		return nil, err
	}
	out := make(map[ids.UUID]DealActivityList, len(byDeal))
	for dealID, wanted := range byDeal {
		page := DealActivityList{Truncated: len(wanted) > limit}
		for _, id := range wanted[:min(len(wanted), limit)] {
			page.Activities = append(page.Activities, unique[positions[id]])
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
