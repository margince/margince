// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// DealCompany is the company a deal is filed under.
type DealCompany struct {
	ID   ids.UUID
	Name string
}

// QueueDealCompanies adds the read of each deal's company to a page batch. A
// deal or a company the reader may not see is absent from the answer.
func QueueDealCompanies(ctx context.Context, batch *pgx.Batch, dealIDs []ids.UUID, companies map[ids.UUID]DealCompany) error {
	if len(dealIDs) == 0 {
		return nil
	}
	if err := auth.Require(ctx, dealTable, principal.ActionRead); err != nil {
		return err
	}
	// A role that masks the deal's company on some rows reads it on none here.
	if masked, err := auth.MasksAnyRowOf(ctx, maskObject, filterCompanyID); masked || err != nil {
		return err
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	named := arg(dealIDs)
	dealScope, err := auth.ScopeClauseFor(ctx, dealTable, "d", arg)
	if err != nil {
		return err
	}
	if dealScope == "" {
		dealScope = predicateAlways
	}
	visibleCompany, companyRead, err := homeCompanyVisible(ctx, arg)
	if err != nil || !companyRead {
		return err
	}
	query := fmt.Sprintf(`SELECT d.id, c.id, c.display_name
		FROM deal d JOIN company c ON c.id = d.company_id
		WHERE d.id = ANY($%d) AND d.archived_at IS NULL AND (%s) AND %s`,
		named, dealScope, visibleCompany)
	batch.Queue(query, args...).Query(func(rows pgx.Rows) error {
		for rows.Next() {
			var deal ids.UUID
			var company DealCompany
			if err := rows.Scan(&deal, &company.ID, &company.Name); err != nil {
				return fmt.Errorf("read the companies of a page of deals: %w", err)
			}
			companies[deal] = company
		}
		return rows.Err()
	})
	return nil
}
