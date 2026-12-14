// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// stampBaseValues gives each deal of a page the figure the Value sort ordered
// it by, read from valueInBaseSQL at the sort's valuation. A mask on the amount
// or the currency withholds it, so it never shows what the row hides.
func stampBaseValues(ctx context.Context, tx pgx.Tx, page []crmcontracts.Deal, v dealValuation) error {
	if err := auth.Require(ctx, dealTable, principal.ActionRead); err != nil {
		return err
	}
	if len(page) == 0 {
		return nil
	}
	var args []any
	arg := func(a any) int { args = append(args, a); return len(args) }
	value, err := auth.MaskedDerivedSQL(ctx, tx, maskObject, "amount_minor_base", dealTable, valueInBaseSQL(v, arg), arg)
	if err != nil {
		return err
	}
	day := BaseRateDaySQL(fmt.Sprintf("$%d::timestamptz", arg(v.at)), fmt.Sprintf("$%d::text", arg(v.base)), dealTable)
	dealIDs := make([]ids.UUID, len(page))
	for i, d := range page {
		dealIDs[i] = ids.UUID(d.Id)
	}
	query := `SELECT deal.id, ` + value + `, ` + day + ` FROM deal WHERE deal.id = ANY($` + fmt.Sprint(arg(dealIDs)) + `::uuid[])`
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("deals: read the base value of a page: %w", err)
	}
	defer rows.Close()
	type figure struct {
		minor *int64
		day   *time.Time
	}
	found := make(map[ids.UUID]figure, len(page))
	for rows.Next() {
		var id ids.UUID
		var f figure
		if err := rows.Scan(&id, &f.minor, &f.day); err != nil {
			return err
		}
		found[id] = f
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range page {
		f := found[ids.UUID(page[i].Id)]
		if f.minor == nil {
			continue
		}
		base := v.base
		page[i].AmountBaseMinor, page[i].AmountBaseCurrency = f.minor, &base
		if f.day != nil {
			day := openapi_types.Date{Time: *f.day}
			page[i].AmountBaseRateDate = &day
		}
	}
	return nil
}
