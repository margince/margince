// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// The open deals Home lists for one reader: the deals they own and the deals of
// the companies they own, each once. One statement, two indexed arms.

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/labeltranslation"
	"github.com/margince/margince/backend/internal/shared/kernel/elapsed"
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
	StageEnteredAt *time.Time
	ForecastClose  *time.Time
	Scope          *string
	PauseEndsAt    *time.Time
	// AmountMinor and Currency are the reader's masked view of the deal's own
	// money. AmountMasked says a mask withheld an amount that exists.
	AmountMinor  *int64
	Currency     *string
	AmountMasked bool
	// BaseMinor is the amount in the base currency, nil when masked, unpriced
	// or without an amount.
	BaseMinor *int64
}

// PastForecast excludes masked and provisional dates at the source.
func (d HomeDeal) PastForecast(now time.Time, ownerZone *time.Location) bool {
	return d.ForecastClose != nil && ownerZone != nil && CloseDateIsPast(*d.ForecastClose, elapsed.CalendarDay(now, ownerZone))
}

// ReaderRole keeps the assessment and the deal row on the same ownership rules.
func (d HomeDeal) ReaderRole(reader ids.UUID) commonapi.HomeDealRowReaderRole {
	owner := d.OwnerID != nil && *d.OwnerID == reader
	accountOwner := d.CompanyOwnerID != nil && *d.CompanyOwnerID == reader
	switch {
	case owner && accountOwner:
		return commonapi.HomeDealRowReaderRoleBoth
	case owner:
		return commonapi.HomeDealRowReaderRoleDealOwner
	case accountOwner:
		return commonapi.HomeDealRowReaderRoleAccountOwner
	}
	return commonapi.HomeDealRowReaderRoleViewer
}

// HomeDealsTx lists every open deal where the reader owns the deal or the
// company, under the reader's own row scope. A company the reader may not read
// is named by neither id nor name. base is the installation's base currency.
func (s *Store) HomeDealsTx(ctx context.Context, tx pgx.Tx, reader ids.UUID, base string) ([]HomeDeal, error) {
	return s.listHomeDealsTx(ctx, tx, reader, base, nil)
}

// HomeDealsByIDTx reads the open deals named in dealIDs as Home draws them, for
// any reader who may read each deal. It is the batched form of HomeDealTx: the
// number of statements does not depend on how many deals are named. A deal that
// is not open, is archived or merged, or is out of the reader's row scope is
// left out.
func (s *Store) HomeDealsByIDTx(ctx context.Context, tx pgx.Tx, reader ids.UUID, base string, dealIDs []ids.UUID) ([]HomeDeal, error) {
	if len(dealIDs) == 0 {
		return nil, nil
	}
	return s.listHomeDealsTx(ctx, tx, reader, base, dealIDs)
}

// HomeDealTx reads one open deal as Home draws it, for any reader who may read
// the deal and not only its owners. The deal overview shows the row Home shows.
// It returns nil when the deal is not open, is archived or merged, or is out of
// the reader's row scope.
func (s *Store) HomeDealTx(ctx context.Context, tx pgx.Tx, reader ids.UUID, base string, deal ids.UUID) (*HomeDeal, error) {
	found, err := s.listHomeDealsTx(ctx, tx, reader, base, []ids.UUID{deal})
	if err != nil || len(found) == 0 {
		return nil, err
	}
	return &found[0], nil
}

// listHomeDealsTx lists the reader's deals, or the deals named in only.
func (s *Store) listHomeDealsTx(ctx context.Context, tx pgx.Tx, reader ids.UUID, base string, only []ids.UUID) ([]HomeDeal, error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return nil, err
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	// The owner arms name the reader. Deals by id need no reader argument,
	// and an argument no statement uses fails to prepare.
	me := 0
	if len(only) == 0 {
		me = arg(reader)
	}
	scope, err := auth.ScopeClauseFor(ctx, dealTable, "d", arg)
	if err != nil {
		return nil, err
	}
	// Row scope alone is not the object grant: a role with deal:read and no
	// company:read must not get a company's name, id or owner. It also has no
	// account-owner arm, because the company it would own is one it cannot read.
	visibleCompany, companyRead, err := homeCompanyVisible(ctx, arg)
	if err != nil {
		return nil, err
	}
	accountArm := ""
	if companyRead {
		accountArm = `
			UNION
			SELECT p.id FROM deal p JOIN company pc ON pc.id = p.company_id
			WHERE pc.owner_id = $` + fmt.Sprint(me) + ` AND p.status = 'open' AND p.archived_at IS NULL`
	}
	columns, err := homeDealColumns(ctx, tx, base, arg)
	if err != nil {
		return nil, err
	}
	where := "TRUE"
	if scope != "" {
		where = "(" + scope + ")"
	}
	candidates := `SELECT o.id FROM deal o WHERE o.owner_id = $` + fmt.Sprint(me) + ` AND o.status = 'open' AND o.archived_at IS NULL
` + accountArm
	if len(only) > 0 {
		candidates = `SELECT o.id FROM deal o WHERE o.id = ANY($` + fmt.Sprint(arg(only)) + `::uuid[]) AND o.status = 'open' AND o.archived_at IS NULL`
	}
	rows, err := tx.Query(ctx, `SELECT d.id, d.name, d.owner_id,
			CASE WHEN `+visibleCompany+` THEN c.id END, CASE WHEN `+visibleCompany+` THEN c.display_name END,
			CASE WHEN `+visibleCompany+` THEN c.owner_id END,
			`+columns+`
		FROM deal d
		JOIN stage st ON st.id = d.stage_id
		LEFT JOIN company c ON c.id = d.company_id
		WHERE d.id IN (`+candidates+`)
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
			&d.StageLabel, &d.StageEnteredAt, &d.ForecastClose, &d.Scope, &d.PauseEndsAt, &d.AmountMinor, &d.Currency, &d.AmountMasked, &d.BaseMinor); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// homeCompanyVisible gives the predicate that shows a deal's company, and
// whether the reader may read companies at all. Without company:read the
// predicate is closed.
func homeCompanyVisible(ctx context.Context, arg func(any) int) (visible string, companyRead bool, err error) {
	if !auth.ReadGranted(ctx, "company") {
		return sqlNever, false, nil
	}
	scope, err := auth.ScopeClauseFor(ctx, "company", "c", arg)
	if err != nil || scope == "" {
		return predicateAlways, err == nil, err
	}
	return "(" + scope + ")", true, nil
}

func homeDealColumns(ctx context.Context, tx pgx.Tx, base string, arg func(any) int) (string, error) {
	amount, err := auth.MaskedColumnSQL(ctx, tx, maskObject, "amount_minor", "d", "amount_minor", arg)
	if err != nil {
		return "", err
	}
	currency, err := auth.MaskedColumnSQL(ctx, tx, maskObject, "currency", "d", "currency", arg)
	if err != nil {
		return "", err
	}
	value, err := auth.MaskedDerivedSQL(ctx, tx, maskObject, "amount_minor_base", "d",
		BaseValueSQL("now()", fmt.Sprintf("$%d", arg(base)), "d"), arg)
	if err != nil {
		return "", err
	}
	stage := labeltranslation.SQL(ctx, "st.name", "st.name_translations", arg)
	label, err := auth.MaskedExpressionSQL(ctx, tx, maskObject, stageIDColumn, "d", stage, arg)
	if err != nil {
		return "", err
	}
	entered, err := auth.MaskedExpressionSQL(ctx, tx, maskObject, stageIDColumn, "d",
		"(SELECT max(h.changed_at) FROM deal_stage_history h WHERE h.deal_id=d.id AND h.to_stage_id=d.stage_id)", arg)
	if err != nil {
		return "", err
	}
	// A replacement awaiting confirmation is not the seller's forecast.
	forecast, err := auth.MaskedExpressionSQL(ctx, tx, maskObject, closeDateField, "d", "CASE WHEN NOT d.close_date_provisional THEN d.expected_close_date END", arg)
	if err != nil {
		return "", err
	}
	detail, err := auth.MaskedExpressionSQL(ctx, tx, maskObject, "description", "d", "left(d.description,600)", arg)
	if err != nil {
		return "", err
	}
	return "coalesce(" + label + ", ''), " + entered + `, ` + forecast + `, ` + detail + `, ` + PauseEndsSQL("d") + `, ` + amount + `, ` + currency + `, d.amount_minor IS NOT NULL AND ` + amount + ` IS NULL, ` + value, nil
}
