// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package commissions

// The ledger's enumerations: the page, and the open-liability summary.

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commissionsapi "github.com/margince/margince/backend/internal/contracts/commissions"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ListInput narrows the ledger.
type ListInput struct {
	Cursor           *string
	Limit            *int
	PartnerCompanyID *ids.CompanyID
	DealID           *ids.DealID
	Status           *string
}

// List pages the ledger under the caller's row scope.
func (s *Store) List(ctx context.Context, in ListInput) (commissionsapi.CommissionEntryListResponse, error) {
	if err := auth.Require(ctx, commissionObject, principal.ActionRead); err != nil {
		return commissionsapi.CommissionEntryListResponse{}, err
	}
	var out commissionsapi.CommissionEntryListResponse
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		out, err = listTx(ctx, tx, in)
		return err
	})
	return out, err
}

func listTx(ctx context.Context, tx pgx.Tx, in ListInput) (commissionsapi.CommissionEntryListResponse, error) {
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }

	where, err := listPredicates(ctx, tx, in, arg)
	if err != nil {
		return commissionsapi.CommissionEntryListResponse{}, err
	}

	limit := storekit.ClampLimit(in.Limit)
	query := storekit.SQLf(
		`SELECT %s FROM commission_entry WHERE %s ORDER BY created_at DESC, id DESC LIMIT $%d`,
		commissionColumns, strings.Join(where, " AND "), arg(limit+1))
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return commissionsapi.CommissionEntryListResponse{}, fmt.Errorf("list commission entries: %w", err)
	}
	defer rows.Close()

	entries := make([]commissionsapi.CommissionEntry, 0, limit)
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return commissionsapi.CommissionEntryListResponse{}, fmt.Errorf("scan commission entry: %w", err)
		}
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		return commissionsapi.CommissionEntryListResponse{}, fmt.Errorf("read commission page: %w", err)
	}

	page := commonapi.PageInfo{}
	// One row beyond the page proves another page exists without a second
	// count query, which would answer a different question under concurrency.
	if len(entries) > limit {
		entries = entries[:limit]
		last := entries[len(entries)-1]
		next, err := storekit.EncodeCursor("commissions", last.CreatedAt, ids.UUID(last.Id))
		if err != nil {
			return commissionsapi.CommissionEntryListResponse{}, err
		}
		page.NextCursor = &next
		page.HasMore = true
	}
	return commissionsapi.CommissionEntryListResponse{Data: entries, Page: page}, nil
}

// listPredicates renders the WHERE arms a ledger enumeration carries: the
// caller's inherited scope first, then whatever they narrowed by.
func listPredicates(ctx context.Context, tx pgx.Tx, in ListInput, arg func(any) int) ([]string, error) {
	where := []string{unboundedScope}
	scope, err := VisibleClause(ctx, "", arg)
	if err != nil {
		return nil, err
	}
	if scope != "" {
		where = append(where, scope)
	}
	// A page is where a withheld figure is cheapest to harvest, so the mask
	// narrows it exactly as the single read is narrowed.
	masked, err := maskExcludedClause(ctx, tx, arg)
	if err != nil {
		return nil, err
	}
	if masked != "" {
		where = append(where, masked)
	}
	if in.PartnerCompanyID != nil {
		where = append(where, storekit.SQLf("partner_company_id = $%d", arg(*in.PartnerCompanyID)))
	}
	if in.DealID != nil {
		where = append(where, storekit.SQLf("deal_id = $%d", arg(*in.DealID)))
	}
	if in.Status != nil {
		where = append(where, storekit.SQLf("status = $%d", arg(*in.Status)))
	}
	if in.Cursor != nil && *in.Cursor != "" {
		cursor, err := storekit.DecodeCursor("commissions", *in.Cursor)
		if err != nil {
			return nil, err
		}
		where = append(where, storekit.SQLf("(created_at, id) < ($%d, $%d)",
			arg(cursor.CreatedAt), arg(cursor.ID)))
	}
	return where, nil
}

// Summary answers what is owed, grouped by partner and status.
//
// Summed PER CURRENCY, never across one: adding EUR to VND produces a number
// that means nothing, and a liability figure nobody can act on is worse than
// no figure. A caller wanting one total converts deliberately.
func (s *Store) Summary(ctx context.Context) (commissionsapi.CommissionSummaryResponse, error) {
	if err := auth.Require(ctx, commissionObject, principal.ActionRead); err != nil {
		return commissionsapi.CommissionSummaryResponse{}, err
	}
	var out commissionsapi.CommissionSummaryResponse
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		out, err = summaryTx(ctx, tx)
		return err
	})
	return out, err
}

func summaryTx(ctx context.Context, tx pgx.Tx) (commissionsapi.CommissionSummaryResponse, error) {
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	where, _, err := readableWhere(ctx, tx, arg)
	if err != nil {
		return commissionsapi.CommissionSummaryResponse{}, err
	}

	rows, err := tx.Query(ctx, storekit.SQLf(
		`SELECT partner_company_id, status, currency, count(*), coalesce(sum(amount_minor), 0)
		   FROM commission_entry WHERE %s
		  GROUP BY partner_company_id, status, currency
		  ORDER BY partner_company_id, status, currency`, where), args...)
	if err != nil {
		return commissionsapi.CommissionSummaryResponse{}, fmt.Errorf("summarize commissions: %w", err)
	}
	defer rows.Close()

	out := commissionsapi.CommissionSummaryResponse{Data: []commissionsapi.CommissionSummaryRow{}}
	for rows.Next() {
		var row commissionsapi.CommissionSummaryRow
		var partner ids.UUID
		if err := rows.Scan(&partner, &row.Status, &row.Currency, &row.EntryCount, &row.AmountMinor); err != nil {
			return commissionsapi.CommissionSummaryResponse{}, fmt.Errorf("scan commission summary: %w", err)
		}
		row.PartnerCompanyId = openapi_types.UUID(partner)
		out.Data = append(out.Data, row)
	}
	if err := rows.Err(); err != nil {
		return commissionsapi.CommissionSummaryResponse{}, fmt.Errorf("read commission summary: %w", err)
	}
	return out, nil
}

// readableWhere is the predicate every total over the ledger reads under: the
// entries on deals the caller may see, as the page shows. A total over rows the
// caller cannot open would leak their value. withheld reports that a mask
// narrowed it, since one partner with one entry sums to that entry.
func readableWhere(ctx context.Context, tx pgx.Tx, arg func(any) int) (string, bool, error) {
	scope, err := VisibleClause(ctx, "", arg)
	if err != nil {
		return "", false, err
	}
	where := unboundedScope
	if scope != "" {
		where = scope
	}
	masked, err := maskExcludedClause(ctx, tx, arg)
	if err != nil {
		return "", false, err
	}
	if masked != "" {
		where += " AND " + masked
	}
	return where, masked != "", nil
}
