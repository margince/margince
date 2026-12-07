// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package company360

// The deals section: the account's open pipeline, plus the two lifetime
// figures the header shows. Both are taken over the caller's deal row
// scope, so a total can never disclose a deal the list does not.

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/labeltranslation"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/moneytotal"
)

// openDealsWhere is the ONE spelling of "an open deal of this account that this
// caller may list", for a query that aliases deal as d.
//
// Both this section and the suggestion rules build their query around it. That is
// what makes the rules' guarantee structural rather than a claim two queries have
// to keep in step: a suggestion cannot name a deal the card would refuse to show,
// because a condition added here reaches both.
func openDealsWhere(companyPos int, dealScope string) string {
	return fmt.Sprintf(
		`WHERE d.company_id = $%d AND d.status = 'open' AND d.archived_at IS NULL AND (%s)`,
		companyPos, dealScope)
}

// dealsSection reads the account's open deals plus the two lifetime
// figures the header shows. Closed values use the shared valuation rule,
// preserving frozen amounts and pricing legacy rows that have no freeze.
func dealsSection(ctx context.Context, tx pgx.Tx, companyID ids.CompanyID, now time.Time,
	baseCurrency string,
) (crmcontracts.Company360Deals, error) {
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	companyPos := arg(companyID)
	dealScope, err := scopeClause(ctx, "deal", "d", arg)
	if err != nil {
		return crmcontracts.Company360Deals{}, err
	}
	// The band prints each open deal's figure, so the mask reaches the column
	// here as it does the deal list. A masked deal keeps its name, its stage
	// and its place in the band and loses the number — withholding the row
	// would say the account has no business rather than that the size is not
	// this reader's to see.
	amountSQL, currencySQL, err := maskedDealMoney(ctx, tx, arg)
	if err != nil {
		return crmcontracts.Company360Deals{}, err
	}
	stageName := labeltranslation.SQL(ctx, "s.name", "s.name_translations", arg)
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT d.id, d.name, d.status, d.stage_id, %[5]s, %[3]s, %[7]s,
		       -- Read as text, then parsed below. pgx decodes a bare DATE into
		       -- its own type and refuses the contract's Date wrapper, so the
		       -- scan fails at RUNTIME on any deal that names a close date —
		       -- and it 500s the whole company page, not just this card.
		       to_char(d.expected_close_date, 'YYYY-MM-DD'),
		       d.created_at, d.last_activity_at, %[6]s, %[4]s
		FROM deal d
		LEFT JOIN stage s ON s.id = d.stage_id
		%[1]s
		ORDER BY d.created_at DESC, d.id DESC
		LIMIT %[2]d`, openDealsWhere(companyPos, dealScope), sectionLimit+1, amountSQL, deals.MeetingAheadSQL("d"), stageName, deals.PauseEndsSQL("d"), currencySQL), args...)
	if err != nil {
		return crmcontracts.Company360Deals{}, err
	}
	open, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (crmcontracts.Company360Deal, error) {
		var d crmcontracts.Company360Deal
		var id, stageID ids.UUID
		var stageIDPtr *ids.UUID
		var status string
		var amountMinor *int64
		var currency *string
		var createdAt time.Time
		var lastActivityAt, waitUntil *time.Time
		var closeOn *string
		var meetingAhead bool
		if err := row.Scan(&id, &d.Name, &status, &stageIDPtr, &d.StageName, &amountMinor, &currency,
			&closeOn, &createdAt, &lastActivityAt, &waitUntil, &meetingAhead); err != nil {
			return d, err
		}
		if closeOn != nil {
			parsed, err := time.Parse(time.DateOnly, *closeOn)
			if err != nil {
				return d, fmt.Errorf("reading the deal's expected close date: %w", err)
			}
			d.ExpectedCloseDate = &openapi_types.Date{Time: parsed}
		}
		d.DealId = openapi_types.UUID(id)
		d.Status = crmcontracts.Company360DealStatus(status)
		if stageIDPtr != nil {
			stageID = *stageIDPtr
			v := openapi_types.UUID(stageID)
			d.StageId = &v
		}
		if amountMinor != nil {
			d.Amount = &crmcontracts.Money{AmountMinor: amountMinor, Currency: currency}
		}
		d.Stalled = deals.IsStalled(status, createdAt, lastActivityAt, waitUntil, meetingAhead, now)
		return d, nil
	})
	if err != nil {
		return crmcontracts.Company360Deals{}, err
	}
	open, page := truncate(open)

	lifetime, lost, err := closedTotals(ctx, tx, companyID, now, baseCurrency)
	if err != nil {
		return crmcontracts.Company360Deals{}, err
	}
	return crmcontracts.Company360Deals{
		Data:        open,
		Page:        page,
		WonLifetime: lifetime,
		LostCount:   lost,
	}, nil
}

// closedTotals sums won money and counts lost deals over the same row
// scope the open list uses — a total that included deals the caller cannot
// open would disclose their existence through arithmetic.
func closedTotals(ctx context.Context, tx pgx.Tx, companyID ids.CompanyID, asOf time.Time,
	baseCurrency string,
) (crmcontracts.Money, int, error) {
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	companyPos := arg(companyID)
	dealScope, err := scopeClause(ctx, "deal", "d", arg)
	if err != nil {
		return crmcontracts.Money{}, 0, err
	}
	// The won TOTAL is a sum over the converted amount, so a mask that
	// withholds the figure on a row must withhold it here too: a total is the
	// one place a withheld number reappears whole. A masked row contributes
	// NULL, which SUM skips, and it still counts toward the LOST count beside
	// it — that one is about the deal's existence rather than its size.
	amount, err := auth.MaskedDerivedSQL(ctx, tx, "deal", "amount_minor_base", "d",
		deals.BaseValueSQL(fmt.Sprintf("$%d", arg(asOf)), fmt.Sprintf("$%d", arg(baseCurrency)), "d"), arg)
	if err != nil {
		return crmcontracts.Money{}, 0, err
	}
	nativeAmount, err := auth.MaskedExpressionSQL(ctx, tx, "deal", "amount_minor", "d", "d.amount_minor", arg)
	if err != nil {
		return crmcontracts.Money{}, 0, err
	}
	wonValue := moneytotal.FinalizeBaseTotalSQL("sum("+amount+") FILTER (WHERE d.status = 'won')", deals.UnpricedValueCountSQL(amount, nativeAmount, "d.status = 'won'"))
	var wonMinor *int64
	var lost int
	err = tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT %[3]s,
		       count(*) FILTER (WHERE d.status = 'lost')
		FROM deal d
		WHERE d.company_id = $%[1]d AND d.archived_at IS NULL
		  AND d.status IN ('won','lost') AND (%[2]s)`, companyPos, dealScope, wonValue), args...).Scan(&wonMinor, &lost)
	if err != nil {
		return crmcontracts.Money{}, 0, err
	}
	return crmcontracts.Money{AmountMinor: wonMinor, Currency: &baseCurrency}, lost, nil
}

// maskedDealMoney renders a deal's amount and currency under alias d. Each
// answers to its own mask, as on the deal read.
func maskedDealMoney(ctx context.Context, tx pgx.Tx, arg func(any) int) (amount, currency string, err error) {
	if amount, err = auth.MaskedColumnSQL(ctx, tx, "deal", "amount_minor", "d", "amount_minor", arg); err != nil {
		return "", "", err
	}
	currency, err = auth.MaskedColumnSQL(ctx, tx, "deal", "currency", "d", "currency", arg)
	return amount, currency, err
}
