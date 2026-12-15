// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/forecasting"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func monthlyRevenueReader(pool *pgxpool.Pool) forecasting.RevenueReader {
	store := deals.NewStore(InstallationDB(pool), DealsInstallation())
	return func(ctx context.Context, from, to *time.Time, scope forecasting.Scope) (crmcontracts.RevenueByMonth, error) {
		population := func(ctx context.Context, tx pgx.Tx, arg func(any) int) (string, error) {
			_, _, clause, err := forecastPopulationClauses(ctx, tx, scope, nil, arg)
			return clause, err
		}
		privacy := func(ctx context.Context, tx pgx.Tx, report crmcontracts.RevenueByMonth) error {
			return monthlyRevenuePrivacy(ctx, tx, scope, report)
		}
		return store.RevenueByMonth(ctx, from, to, population, privacy)
	}
}

func monthlyRevenuePrivacy(ctx context.Context, tx pgx.Tx, scope forecasting.Scope, report crmcontracts.RevenueByMonth) error {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return err
	}
	resolved, err := ResolveAnalyticsScope(ctx, tx, requestedFromForecastScope(scope))
	if err != nil {
		return err
	}
	keys := []ids.UUID{}
	for _, row := range report.Rows {
		keys = append(keys, ids.UUID(row.DealId))
	}
	for _, row := range report.CannotSpread {
		keys = append(keys, ids.UUID(row.DealId))
	}
	rows, err := tx.Query(ctx, `SELECT id, owner_id FROM deal WHERE id=ANY(@deals) AND owner_id IS NOT NULL`, pgx.NamedArgs{"deals": keys})
	if err != nil {
		return err
	}
	owners, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (struct{ ID, Owner ids.UUID }, error) {
		var found struct{ ID, Owner ids.UUID }
		err := row.Scan(&found.ID, &found.Owner)
		return found, err
	})
	if err != nil {
		return err
	}
	byDeal := map[ids.UUID]ids.UUID{}
	all := []ids.UUID{}
	for _, row := range owners {
		byDeal[row.ID] = row.Owner
		all = append(all, row.Owner)
	}
	groups := [][]ids.UUID{all}
	for month := range report.Months {
		contributors := []ids.UUID{}
		for _, row := range report.Rows {
			if row.Amounts[month] != 0 {
				if owner, ok := byDeal[ids.UUID(row.DealId)]; ok {
					contributors = append(contributors, owner)
				}
			}
		}
		groups = append(groups, contributors)
	}
	return requireFlooredTotals(ctx, tx, resolved, groups)
}
