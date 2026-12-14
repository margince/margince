// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
)

// listBaseValue is what a list page adds to each row: the base-currency figure
// the Value sort orders by, and the day of its rate. columns is the SQL that
// selects them in the page statement, so they describe the same row and the
// same rates as the page.
type listBaseValue struct {
	columns  string
	currency string
}

// baseValueColumns renders the page's two extra select columns from
// valueInBaseSQL at the sort's valuation. A mask on the amount or the currency
// withholds the figure, so it never shows what the row hides. The rate day is
// null whenever the figure is.
func baseValueColumns(ctx context.Context, tx pgx.Tx, v dealValuation, arg func(any) int) (listBaseValue, error) {
	value, err := auth.MaskedDerivedSQL(ctx, tx, maskObject, "amount_minor_base", dealTable, valueInBaseSQL(v, arg), arg)
	if err != nil {
		return listBaseValue{}, err
	}
	day := BaseRateDaySQL(fmt.Sprintf("$%d::timestamptz", arg(v.at)), fmt.Sprintf("$%d::text", arg(v.base)), dealTable)
	figure := ", " + value + ", CASE WHEN " + value + " IS NULL THEN NULL ELSE " + day + " END"
	return listBaseValue{columns: figure, currency: v.base}, nil
}

// baseFigure is one row's scanned base-currency figure.
type baseFigure struct {
	minor *int64
	day   pgtype.Date
}

func (f *baseFigure) dests() []any { return []any{&f.minor, &f.day} }

func (f baseFigure) applyTo(d *crmcontracts.Deal, currency string) {
	if f.minor == nil {
		return
	}
	d.AmountBaseMinor, d.AmountBaseCurrency = f.minor, &currency
	if f.day.Valid {
		d.AmountBaseRateDate = &openapi_types.Date{Time: f.day.Time.In(time.UTC)}
	}
}

// selectList is the deal columns a list statement selects, with the base-currency
// figure when the page carries one.
func (b *listBaseValue) selectList() string {
	if b == nil {
		return dealColumns
	}
	return dealColumns + b.columns
}

// scan reads the rows of a statement built from selectList. A nil receiver is a
// page with no base-currency figure.
func (b *listBaseValue) scan(rows pgx.Rows, active []fieldcatalog.Column, sorted *storekit.ListSort) ([]crmcontracts.Deal, []*string, error) {
	return scanDealRows(rows, active, sorted, b)
}
