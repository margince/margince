// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package projects

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// CompanyDeliveryTx treats delivery as work owed, excluding opportunities alone.
func CompanyDeliveryTx(ctx context.Context, tx pgx.Tx, company ids.CompanyID, lock bool) (active, complete bool, err error) {
	if err := auth.EnsureLinkTarget(ctx, tx, "company", company.UUID); err != nil {
		return false, false, err
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	companyPos, phasePos := arg(company), arg(PhaseDelivering)
	scope, granted, err := projectReadScope(ctx, arg)
	if err != nil || !granted {
		return false, false, err
	}
	// Whether an account still has delivery is a fact about the account, so
	// the edges are read whole, whatever this caller may read of them.
	onProject := companyProjectSQL(companyPos)
	from := "project"
	if lock {
		// Removing a company takes its project's edges FOR UPDATE, so sharing
		// them here holds the delivery fact still. A new edge to the company
		// waits on the company row the decision has already locked.
		if _, err := tx.Exec(ctx, "SELECT 1 FROM relationship c WHERE c.kind = $1 AND c.company_id = $2"+
			" AND c.archived_at IS NULL FOR SHARE", auth.ProjectCompanyKind, company); err != nil {
			return false, false, fmt.Errorf("lock account delivery edges: %w", err)
		}
		// Name the scope and continuity columns so custom-field DDL cannot change the locked row shape.
		from = "(SELECT id, company_id, owner_id, phase, archived_at FROM project p WHERE " + onProject + " ORDER BY id FOR UPDATE)"
	}
	query := storekit.SQLf(`SELECT coalesce(bool_or(p.phase = $%d AND %s), false), coalesce(bool_and(%s), true)
 FROM %s p WHERE %s AND p.archived_at IS NULL`, phasePos, scope, scope, from, onProject)
	if err := tx.QueryRow(ctx, query, args...).Scan(&active, &complete); err != nil {
		return false, false, fmt.Errorf("read account delivery continuity: %w", err)
	}
	return active, complete, nil
}

// companyProjectSQL holds p to a project the company is on now, by a live
// edge: the stored company_id keeps naming a company taken off the project.
func companyProjectSQL(companyPos int) string {
	return storekit.SQLf("p.id IN (SELECT c.project_id FROM relationship c WHERE c.kind = '%s'"+
		" AND c.company_id = $%d AND c.archived_at IS NULL)", auth.ProjectCompanyKind, companyPos)
}

// projectReadScope is the clause that holds p to the projects the caller may
// read; granted is false for a caller without the project read grant.
func projectReadScope(ctx context.Context, arg func(any) int) (scope string, granted bool, err error) {
	if !auth.ReadGranted(ctx, projectObject) {
		return "", false, nil
	}
	scope, err = auth.ScopeClauseFor(ctx, projectObject, "p", arg)
	if scope == "" {
		scope = "TRUE"
	}
	return scope, err == nil, err
}

// CompanyHasDeliveringProjectTx answers whether the company is on a project
// in delivery that the caller may read. A project the caller cannot read
// changes nothing, so the answer discloses no hidden project.
func CompanyHasDeliveringProjectTx(ctx context.Context, tx pgx.Tx, company ids.UUID) (bool, error) {
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	companyPos, phasePos := arg(company), arg(PhaseDelivering)
	scope, granted, err := projectReadScope(ctx, arg)
	if err != nil || !granted {
		return false, err
	}
	query := storekit.SQLf(`SELECT EXISTS (SELECT 1 FROM project p WHERE p.phase = $%d AND p.archived_at IS NULL AND %s AND %s)`,
		phasePos, scope, companyProjectSQL(companyPos))
	var delivering bool
	if err := tx.QueryRow(ctx, query, args...).Scan(&delivering); err != nil {
		return false, fmt.Errorf("read whether the company has a delivering project: %w", err)
	}
	return delivering, nil
}
