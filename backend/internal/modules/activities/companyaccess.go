// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/snapshotreads"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

type companyCandidates struct{ company ids.UUID }

type activitySet struct {
	bounded         bool
	shown, readable []ids.UUID
}

// Only the raw reach is shared across readers. ActivityAccessOf keys its
// decisions by the caller's grants. Large accounts keep the gate in SQL.
func companyActivityAccess(ctx context.Context, tx pgx.Tx, company ids.UUID) (activitySet, error) {
	if !snapshotreads.Active(ctx, tx) {
		return activitySet{}, nil
	}
	candidates, err := snapshotreads.Read(ctx, tx, companyCandidates{company}, func() ([]ids.UUID, error) {
		args := []any{company}
		query := "SELECT a.id FROM activity a WHERE a.archived_at IS NULL AND " + auth.ActivityReadableClause("a") + " AND " + CompanyLinkedActivityExists(len(args))
		return auth.BoundedActivityIDs(ctx, tx, query, args)
	})
	if err != nil || candidates == nil {
		return activitySet{}, err
	}
	return admittedSet(ctx, tx, candidates)
}

func admittedSet(ctx context.Context, tx pgx.Tx, candidates []ids.UUID) (activitySet, error) {
	access, err := auth.ActivityAccessOf(ctx, tx, candidates)
	if err != nil {
		return activitySet{}, err
	}
	out := activitySet{bounded: true}
	for _, id := range candidates {
		if access[id].Discover {
			out.shown = append(out.shown, id)
		}
		if access[id].Content {
			out.readable = append(out.readable, id)
		}
	}
	return out, nil
}

func activityMember(alias string, set []ids.UUID, arg func(any) int) string {
	return fmt.Sprintf("coalesce(%s.id = ANY($%d::uuid[]),false)", alias, arg(set))
}

// CompanyActivityContentClause applies only to live rows reached through CompanyLinkedActivityExists.
func CompanyActivityContentClause(ctx context.Context, tx pgx.Tx, company ids.CompanyID, arg func(any) int) (string, error) {
	access, err := companyActivityAccess(ctx, tx, company.UUID)
	if err != nil {
		return "", err
	}
	if !access.bounded {
		return auth.ActivityContentClause(ctx, "a", arg)
	}
	return activityMember("a", access.readable, arg), nil
}

// CompanyActivityDiscoverClause also admits rows whose text stays withheld.
func CompanyActivityDiscoverClause(ctx context.Context, tx pgx.Tx, company ids.CompanyID, arg func(any) int) (string, error) {
	access, err := companyActivityAccess(ctx, tx, company.UUID)
	if err != nil {
		return "", err
	}
	if !access.bounded {
		return auth.ActivityDiscoverClause(ctx, "a", arg)
	}
	return activityMember("a", access.shown, arg), nil
}

// CompanyReadableActivities returns the account's live activities whose content
// the caller may read. It returns nil when the gate must stay in SQL.
func CompanyReadableActivities(ctx context.Context, tx pgx.Tx, company ids.CompanyID) ([]ids.UUID, error) {
	access, err := companyActivityAccess(ctx, tx, company.UUID)
	if err != nil || !access.bounded {
		return nil, err
	}
	return append([]ids.UUID{}, access.readable...), nil
}
