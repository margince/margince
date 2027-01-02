// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"context"
	"errors"
	"math/big"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

func (s *Store) fillRevenue(ctx context.Context, tx pgx.Tx, from time.Time, count int, population RevenuePopulation, out *reportsapi.RevenueByMonth) error {
	deals, err := s.readRevenueDeals(ctx, tx, population)
	if err != nil {
		return err
	}
	inputs, err := s.revenueLineInputs(ctx, tx, deals)
	if err != nil {
		return err
	}
	out.Months = make([]openapi_types.Date, count)
	out.Totals = make([]int64, count)
	out.Rows, out.CannotSpread = []reportsapi.MonthlyRevenueDeal{}, []reportsapi.MonthlyRevenueDeal{}
	for index := range out.Months {
		out.Months[index] = openapi_types.Date{Time: from.AddDate(0, index, 0)}
	}
	out.CannotSpreadCount = new(0)
	rates := NewFXRates(out.BaseCurrency, s.clock())
	for _, deal := range deals {
		if revenueOutsideWindow(deal, inputs[deal.ID], from, count) {
			continue
		}
		row, err := s.revenueRow(ctx, tx, deal, inputs[deal.ID], from, count, rates)
		if err != nil {
			return err
		}
		if row.Reason != nil {
			*out.CannotSpreadCount++
			if len(out.CannotSpread) < 100 {
				out.CannotSpread = append(out.CannotSpread, row)
			}
			continue
		}
		for index, amount := range row.Amounts {
			out.Totals[index], err = minorFromBig(new(big.Int).Add(big.NewInt(out.Totals[index]), big.NewInt(amount)), "monthly_revenue", lineItemsField)
			if err != nil {
				return err
			}
		}
		out.Rows = append(out.Rows, row)
	}
	_, err = auth.StampWritable(ctx, tx, dealTable, out.CannotSpread,
		func(row reportsapi.MonthlyRevenueDeal) ids.UUID { return ids.UUID(row.DealId) },
		func(row *reportsapi.MonthlyRevenueDeal, may bool) { row.Writable = &may })
	return err
}

func (s *Store) revenueRow(ctx context.Context, tx pgx.Tx, d revenueDeal, lines []DealLineInput, from time.Time, count int, rates *FXRates) (reportsapi.MonthlyRevenueDeal, error) {
	out := reportsapi.MonthlyRevenueDeal{DealId: commonapi.Id(d.ID), Name: d.Name, Status: reportsapi.MonthlyRevenueDealStatus(d.Status), Amounts: []int64{}}
	if d.Amount == nil {
		reason, err := missingRevenueMoney(ctx, tx, ids.From[ids.DealKind](d.ID))
		if err != nil {
			return out, err
		}
		out.Reason = &reason
		return out, nil
	}
	if d.Currency == "" {
		d.Currency = rates.Base()
	}
	rate, found, err := revenueRate(ctx, tx, d, rates)
	if err != nil {
		return out, err
	}
	if !found {
		out.Reason = new(reportsapi.MonthlyRevenueDealReasonFxMissing)
		return out, nil
	}
	total, err := ConvertToBase(*d.Amount, rate, d.Currency, rates.Base())
	if err != nil {
		return out, err
	}
	out.AmountMinor = &total
	if d.StartWithheld {
		out.Reason = new(reportsapi.MonthlyRevenueDealReason("billing_withheld"))
		return out, nil
	}
	if len(lines) == 0 {
		out.Reason = new(reportsapi.MonthlyRevenueDealReasonNoLines)
		return out, nil
	}
	start := d.Start
	if start == nil && d.Status == string(DealOpen) {
		start = d.Close
		out.CloseDateUsed = start != nil
	}
	if start == nil {
		out.Reason = new(reportsapi.MonthlyRevenueDealReasonMissingStart)
		return out, nil
	}
	amounts, err := SpreadDealLines(lines, *start, from, count)
	if err != nil {
		if _, ok := errors.AsType[*BillingShapeError](err); !ok {
			return out, err
		}
		out.Reason = new(reportsapi.MonthlyRevenueDealReasonIncompleteLines)
		return out, nil
	}
	out.Amounts, err = weightedRevenueAmounts(d, amounts, rate, rates.Base())
	return out, err
}

func missingRevenueMoney(ctx context.Context, tx pgx.Tx, id ids.DealID) (reportsapi.MonthlyRevenueDealReason, error) {
	readable, err := dealAmountReadable(ctx, tx, id)
	if err != nil {
		return "", err
	}
	if readable {
		readable, err = dealCurrencyReadable(ctx, tx, id)
		if err != nil {
			return "", err
		}
	}
	if !readable {
		return reportsapi.MonthlyRevenueDealReasonMoneyWithheld, nil
	}
	return reportsapi.MonthlyRevenueDealReasonIncompleteLines, nil
}

func weightedRevenueAmounts(d revenueDeal, amounts []int64, rate pgtype.Numeric, base string) ([]int64, error) {
	probability := d.Probability
	if d.Status == string(DealWon) {
		probability = 100
	}
	weighted := make([]int64, len(amounts))
	for index, amount := range amounts {
		converted, err := ConvertToBase(amount, rate, d.Currency, base)
		if err != nil {
			return weighted, err
		}
		weighted[index], err = values.WeightedValue(converted, probability)
		if err != nil {
			return weighted, err
		}
	}
	return weighted, nil
}

func revenueRate(ctx context.Context, tx pgx.Tx, deal revenueDeal, rates *FXRates) (pgtype.Numeric, bool, error) {
	if deal.Currency == "" || deal.Currency == rates.Base() {
		var one pgtype.Numeric
		if err := one.Scan("1"); err != nil {
			return one, false, err
		}
		return one, true, nil
	}
	if deal.Status == string(DealWon) && deal.Rate.Valid {
		return deal.Rate, true, nil
	}
	rate, found, err := rates.For(ctx, tx, deal.Currency)
	return rate.Rate, found, err
}
