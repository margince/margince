// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// The open deals Home lists for one reader: the deals they own and the deals of
// the companies they own, each once. One statement, two indexed arms.

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// HomeDeal is one open deal as Home draws its header.
type HomeDeal struct {
	ID   ids.UUID
	Name string
	// OwnerID is the deal owner. CompanyOwnerID is the owner of the company.
	OwnerID        *ids.UUID
	CompanyID      *ids.UUID
	CompanyName    *string
	CompanyOwnerID *ids.UUID
	StageLabel     string
	// AmountMinor and Currency are the reader's masked view of the deal's own
	// money. AmountMasked says a mask withheld an amount that exists.
	AmountMinor  *int64
	Currency     *string
	AmountMasked bool
	// BaseMinor is the amount in the base currency, nil when masked, unpriced
	// or without an amount.
	BaseMinor *int64
}

// HomeDealsTx lists every open deal where the reader owns the deal or the
// company, under the reader's own row scope. A company the reader may not read
// is named by neither id nor name. base is the installation's base currency.
func (s *Store) HomeDealsTx(ctx context.Context, tx pgx.Tx, reader ids.UUID, base string) ([]HomeDeal, error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return nil, err
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	me := arg(reader)
	scope, err := auth.ScopeClauseFor(ctx, dealTable, "d", arg)
	if err != nil {
		return nil, err
	}
	// Row scope alone is not the object grant: a role with deal:read and no
	// company:read must not get a company's name, id or owner. It also has no
	// account-owner arm, because the company it would own is one it cannot read.
	companyRead := auth.ReadGranted(ctx, "company")
	companyScope := ""
	if companyRead {
		if companyScope, err = auth.ScopeClauseFor(ctx, "company", "c", arg); err != nil {
			return nil, err
		}
	}
	amount, err := auth.MaskedColumnSQL(ctx, tx, maskObject, "amount_minor", "d", "amount_minor", arg)
	if err != nil {
		return nil, err
	}
	currency, err := auth.MaskedColumnSQL(ctx, tx, maskObject, "currency", "d", "currency", arg)
	if err != nil {
		return nil, err
	}
	value, err := auth.MaskedDerivedSQL(ctx, tx, maskObject, "amount_minor_base", "d",
		BaseValueSQL("now()", fmt.Sprintf("$%d", arg(base)), "d"), arg)
	if err != nil {
		return nil, err
	}
	visibleCompany := predicateAlways
	accountArm := `
			UNION
			SELECT p.id FROM deal p JOIN company pc ON pc.id = p.company_id
			WHERE pc.owner_id = $` + fmt.Sprint(me) + ` AND p.status = 'open' AND p.archived_at IS NULL`
	if !companyRead {
		visibleCompany, accountArm = sqlNever, ""
	} else if companyScope != "" {
		visibleCompany = "(" + companyScope + ")"
	}
	where := "TRUE"
	if scope != "" {
		where = "(" + scope + ")"
	}
	rows, err := tx.Query(ctx, `SELECT d.id, d.name, d.owner_id,
			CASE WHEN `+visibleCompany+` THEN c.id END, CASE WHEN `+visibleCompany+` THEN c.display_name END,
			CASE WHEN `+visibleCompany+` THEN c.owner_id END,
			st.name, `+amount+`, `+currency+`, d.amount_minor IS NOT NULL AND `+amount+` IS NULL, `+value+`
		FROM deal d
		JOIN stage st ON st.id = d.stage_id
		LEFT JOIN company c ON c.id = d.company_id
		WHERE d.id IN (
			SELECT o.id FROM deal o WHERE o.owner_id = $`+fmt.Sprint(me)+` AND o.status = 'open' AND o.archived_at IS NULL
`+accountArm+`)
		AND d.merged_into_id IS NULL AND `+where+`
		ORDER BY d.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("read the deals Home lists: %w", err)
	}
	defer rows.Close()
	var out []HomeDeal
	for rows.Next() {
		var d HomeDeal
		if err := rows.Scan(&d.ID, &d.Name, &d.OwnerID, &d.CompanyID, &d.CompanyName, &d.CompanyOwnerID,
			&d.StageLabel, &d.AmountMinor, &d.Currency, &d.AmountMasked, &d.BaseMinor); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}
