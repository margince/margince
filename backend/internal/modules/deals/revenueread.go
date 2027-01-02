// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

type revenueDeal struct {
	ID            ids.UUID
	Name, Status  string
	Start, Close  *time.Time
	StartWithheld bool
	Amount        *int64
	Currency      string
	Rate          pgtype.Numeric
	Probability   int
}

// RevenuePrivacy enforces aggregate disclosure limits in the reader’s transaction.
type RevenuePrivacy func(context.Context, pgx.Tx, reportsapi.RevenueByMonth) error

// RevenuePopulation restricts deals to the reader’s permitted reporting scope.
type RevenuePopulation func(context.Context, pgx.Tx, func(any) int) (string, error)

// RevenueByMonth spreads readable contract revenue over its billing months.
func (s *Store) RevenueByMonth(ctx context.Context, from, to *time.Time, population RevenuePopulation, privacy RevenuePrivacy) (reportsapi.RevenueByMonth, error) {
	var out reportsapi.RevenueByMonth
	if population == nil || privacy == nil {
		return out, apperrors.ErrPermissionDenied
	}
	for _, object := range []string{"forecast", dealTaggableType} {
		if err := auth.Require(ctx, object, principal.ActionRead); err != nil {
			return out, err
		}
	}
	err := s.Tx(ctx, func(tx pgx.Tx) error {
		start, count, base, err := s.revenueWindow(ctx, tx, from, to)
		if err != nil {
			return err
		}
		out = reportsapi.RevenueByMonth{BaseCurrency: base}
		if err := s.fillRevenue(ctx, tx, start, count, population, &out); err != nil {
			return err
		}
		return privacy(ctx, tx, out)
	})
	return out, err
}

func (s *Store) revenueWindow(ctx context.Context, tx pgx.Tx, from, to *time.Time) (time.Time, int, string, error) {
	base, err := s.installation.BaseCurrencyApplied(ctx, tx)
	if err != nil {
		return time.Time{}, 0, "", err
	}
	zone, err := s.installation.TimezoneApplied(ctx, tx)
	if err != nil {
		return time.Time{}, 0, "", err
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return time.Time{}, 0, "", err
	}
	start := firstOfMonth(s.clock().In(loc))
	if from != nil {
		start = firstOfMonth(*from)
	}
	end := start.AddDate(0, 11, 0)
	if to != nil {
		end = firstOfMonth(*to)
	}
	count := monthIndex(end) - monthIndex(start) + 1
	if count < 1 || count > 60 {
		return time.Time{}, 0, "", &BillingShapeError{Field: "to", Reason: "Choose a range from 1 to 60 months."}
	}
	return start, count, base, nil
}

func (s *Store) readRevenueDeals(ctx context.Context, tx pgx.Tx, population RevenuePopulation) ([]revenueDeal, error) {
	if err := auth.Require(ctx, dealTaggableType, principal.ActionRead); err != nil {
		return nil, err
	}
	var args []any
	arg := func(value any) int { args = append(args, value); return len(args) }
	scope, err := auth.ScopeClauseFor(ctx, dealTable, "d", arg)
	if scope == "" {
		scope = whereSeed
	}
	if err != nil {
		return nil, err
	}
	populationClause, err := population(ctx, tx, arg)
	if err != nil {
		return nil, err
	}
	if populationClause != "" {
		scope = "(" + scope + ") AND (" + populationClause + ")"
	}
	amount, err := auth.MaskedColumnSQL(ctx, tx, dealTaggableType, "amount_minor", "d", "amount_minor", arg)
	if err != nil {
		return nil, err
	}
	amount, err = auth.MaskedDerivedSQL(ctx, tx, dealTaggableType, "amount_minor_base", "d", amount, arg)
	if err != nil {
		return nil, err
	}
	amount, err = auth.MaskedExpressionSQL(ctx, tx, dealTaggableType, "currency", "d", amount, arg)
	if err != nil {
		return nil, err
	}
	start, err := auth.MaskedColumnSQL(ctx, tx, dealTaggableType, "work_starts_on", "d", "work_starts_on", arg)
	if err != nil {
		return nil, err
	}
	closeDay, err := auth.MaskedColumnSQL(ctx, tx, dealTaggableType, "expected_close_date", "d", "expected_close_date", arg)
	if err != nil {
		return nil, err
	}
	readableStart, maskedStart, err := auth.MaskExcludedClause(ctx, tx, dealTaggableType, "work_starts_on", "d", arg)
	if err != nil {
		return nil, err
	}
	withheldStart := "FALSE"
	if maskedStart {
		withheldStart = "NOT (" + readableStart + ")"
	}
	chance, err := s.revenueChanceSQL(ctx, tx, arg)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT d.id,d.name,d.status,%s,%s,%s,coalesce(d.currency,''),d.fx_rate_to_base,coalesce(%s,0),%s
 FROM deal d
 WHERE d.archived_at IS NULL AND d.status IN ('open','won') AND %s ORDER BY d.name,d.id`, start, closeDay, amount, chance, withheldStart, scope), args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (revenueDeal, error) {
		var d revenueDeal
		err := row.Scan(&d.ID, &d.Name, &d.Status, &d.Start, &d.Close, &d.Amount, &d.Currency, &d.Rate, &d.Probability, &d.StartWithheld)
		return d, err
	})
}

// revenueChanceSQL is the win chance the deal page and the forecast show. A
// store with no reader keeps the stored probability, as stampWinChances does.
func (s *Store) revenueChanceSQL(ctx context.Context, tx pgx.Tx, arg func(any) int) (string, error) {
	if s.winChanceSQL == nil {
		return WinProbabilitySQL("d"), nil
	}
	return s.winChanceSQL(ctx, tx, s.clock(), "d", arg)
}
