// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package search

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	searchapi "github.com/margince/margince/backend/internal/contracts/search"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
)

// hitLinkOrder is which record an activity hit names when it is filed on
// several: the deal says most about why it happened, a project least.
var hitLinkOrder = []string{entityDeal, entityCompany, entityContact, entityLead, entityProject}

// attachActivityContext fills Activity on the page's activity hits in one
// statement: kind, date and the first record in hitLinkOrder the caller may
// read. A record outside their grants or scope is passed over for the next.
func attachActivityContext(ctx context.Context, tx pgx.Tx, hits []Hit) error {
	var activityIDs []ids.UUID
	for i := range hits {
		if hits[i].Type == hitTypeActivity {
			activityIDs = append(activityIDs, hits[i].ID)
		}
	}
	if len(activityIDs) == 0 {
		return nil
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	linked, err := linkedRecordSQL(ctx, arg)
	if err != nil {
		return err
	}
	// The day History places the row at, so a booked meeting reads under the
	// zone rules of today, as History reads it.
	statement := fmt.Sprintf(`SELECT a.id, a.kind, %s, a.occurred_precision,
		%s, coalesce(a.due_has_time, false), %s, coalesce(a.is_done, false), n.entity_type, n.id, n.name
		FROM activity a %s WHERE a.id = ANY($%d)`,
		occurredday.BookedStartSQL("a"), storekit.TaskDueSQL("a"), storekit.IntentWireSQL("a", "due"), linked, arg(activityIDs))
	contexts, err := readActivityContexts(ctx, tx, statement, args)
	if err != nil {
		return err
	}
	for i := range hits {
		if found, ok := contexts[hits[i].ID]; ok && hits[i].Type == hitTypeActivity {
			hits[i].Activity = &found
		}
	}
	return nil
}

// linkedRecordSQL joins each activity to its first readable linked record.
// A caller who may read no linkable type joins a row of NULLs.
func linkedRecordSQL(ctx context.Context, arg func(any) int) (string, error) {
	var legs []string
	for rank, entity := range hitLinkOrder {
		if !auth.ReadGranted(ctx, entity) {
			continue
		}
		branch, ok := activityLinkArm{entity: entity}.branch()
		if !ok {
			return "", fmt.Errorf("search: no search branch declares %q, so an activity hit cannot name it", entity)
		}
		scope, err := auth.ScopeClauseFor(ctx, entity, "t", arg)
		if err != nil {
			return "", err
		}
		if scope == "" {
			scope = sqlTrue
		}
		// Unqualified, as hopNeighbors spells it: a lead's title reads several columns.
		legs = append(legs, fmt.Sprintf(
			`SELECT %d AS rank, '%s'::text AS entity_type, t.id, (%s)::text AS name
			FROM activity_link hl JOIN %s t ON t.id = hl.%s
			WHERE hl.activity_id = a.id AND t.archived_at IS NULL AND (%s) IS NOT NULL AND (%s)`,
			rank, entity, branch.title, branch.table, anchorLinkColumn[entity], branch.title, scope))
	}
	if len(legs) == 0 {
		return "LEFT JOIN LATERAL (SELECT NULL::text AS entity_type, NULL::uuid AS id, NULL::text AS name) n ON true", nil
	}
	return "LEFT JOIN LATERAL (" + strings.Join(legs, " UNION ALL ") +
		" ORDER BY rank, name, id LIMIT 1) n ON true", nil
}

func readActivityContexts(ctx context.Context, tx pgx.Tx, statement string, args []any) (map[ids.UUID]searchapi.SearchHitActivity, error) {
	rows, err := tx.Query(ctx, statement, args...)
	if err != nil {
		return nil, fmt.Errorf("search: reading this page's activity context: %w", err)
	}
	defer rows.Close()
	contexts := map[ids.UUID]searchapi.SearchHitActivity{}
	for rows.Next() {
		activityID, found, err := scanActivityContext(rows)
		if err != nil {
			return nil, fmt.Errorf("search: reading this page's activity context: %w", err)
		}
		contexts[activityID] = found
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("search: reading this page's activity context: %w", err)
	}
	return contexts, nil
}

func scanActivityContext(rows pgx.Rows) (ids.UUID, searchapi.SearchHitActivity, error) {
	var (
		activityID             ids.UUID
		kind, precision        string
		occurredAt             time.Time
		dueAt                  *time.Time
		dueIntent              *commonapi.IntentTime
		dueHasTime, isDone     bool
		linkedType, linkedName *string
		linkedID               *ids.UUID
	)
	if err := rows.Scan(&activityID, &kind, &occurredAt, &precision, &dueAt, &dueHasTime, &dueIntent, &isDone,
		&linkedType, &linkedID, &linkedName); err != nil {
		return ids.UUID{}, searchapi.SearchHitActivity{}, err
	}
	found := searchapi.SearchHitActivity{
		Kind:              searchapi.SearchHitActivityKind(kind),
		OccurredAt:        occurredAt,
		OccurredPrecision: commonapi.OccurredPrecision(precision),
	}
	if found.Kind == searchapi.SearchHitActivityKindTask {
		found.IsDone = &isDone
		if dueAt != nil {
			found.DueAt, found.DueHasTime, found.DueIntent = dueAt, &dueHasTime, dueIntent
		}
	}
	if linkedType != nil && linkedID != nil && linkedName != nil {
		found.Linked = &searchapi.SearchHitLinkedRecord{
			EntityType: searchapi.SearchHitLinkedRecordEntityType(*linkedType),
			Id:         openapi_types.UUID(*linkedID),
			Name:       *linkedName,
		}
	}
	return activityID, found, nil
}
