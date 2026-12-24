// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package company360

// The deals section: the account's open pipeline, its won deals, and the two
// lifetime figures the header shows. Both are taken over the caller's deal row
// scope, so a total can never disclose a deal the list does not.

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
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

// wonDealsWhere is openDealsWhere for won deals. The same row scope keeps the
// list from naming a deal the won total hides.
func wonDealsWhere(companyPos int, dealScope string) string {
	return fmt.Sprintf(
		`WHERE d.company_id = $%d AND d.status = 'won' AND d.archived_at IS NULL AND (%s)`,
		companyPos, dealScope)
}

// dealQueryParts are the scope and mask fragments both deal lists share. They
// were built once against one argument list, so each list's query binds all
// of them.
type dealQueryParts struct {
	companyPos  int
	dealScope   string
	amountSQL   string
	currencySQL string
	stageName   string
	now         time.Time
}

// readCompanyDeals reads the open and the won list in one statement, so the
// 360's query budget does not grow with the second list. Each list returns
// one row past the section limit for truncate to judge.
func readCompanyDeals(ctx context.Context, tx pgx.Tx, p dealQueryParts, args []any,
) (open, won []companiesapi.Company360Deal, err error) {
	// A won deal is never stalled, so only the open branch reads its seat touch.
	// The close date is read as text and parsed below. pgx decodes a bare DATE
	// into its own type, which the contract's Date wrapper refuses. A date
	// column would fail the scan and 500 the whole page.
	branch := func(n int, where, order, seatTouch string) string {
		return fmt.Sprintf(`(SELECT d.id, d.name, d.status, d.stage_id, %[5]s, %[3]s, %[7]s,
		       to_char(d.expected_close_date, 'YYYY-MM-DD'),
		       d.created_at, d.last_activity_at, %[10]s, %[6]s, %[4]s, d.closed_at,
		       %[9]d AS branch, row_number() OVER (ORDER BY %[8]s) AS ord
		FROM deal d
		LEFT JOIN stage s ON s.id = d.stage_id
		%[1]s
		ORDER BY %[8]s
		LIMIT %[2]d)`, where, sectionLimit+1, p.amountSQL, deals.MeetingAheadSQL("d"), p.stageName, deals.PauseEndsSQL("d"), p.currencySQL, order, n, seatTouch)
	}
	rows, err := tx.Query(ctx, `SELECT * FROM (`+
		branch(0, openDealsWhere(p.companyPos, p.dealScope), "d.created_at DESC, d.id DESC", deals.SeatTouchSQL("d", "now()"))+
		` UNION ALL `+
		branch(1, wonDealsWhere(p.companyPos, p.dealScope), "d.closed_at DESC NULLS LAST, d.id DESC", "NULL::timestamptz")+
		`) u ORDER BY u.branch, u.ord`, args...)
	if err != nil {
		return nil, nil, err
	}
	all, err := collectCompanyDeals(rows, p.now)
	if err != nil {
		return nil, nil, err
	}
	open, won = splitWon(all)
	return open, won, nil
}

// splitWon parts the read rows into the open and the won list. Both start
// empty rather than nil: the contract requires `data`, and a nil list would
// reach the client as null on a company with no deals.
func splitWon(all []companiesapi.Company360Deal) (open, won []companiesapi.Company360Deal) {
	open, won = []companiesapi.Company360Deal{}, []companiesapi.Company360Deal{}
	for _, d := range all {
		if d.Status == companiesapi.Company360DealStatus("won") {
			won = append(won, d)
		} else {
			open = append(open, d)
		}
	}
	return open, won
}

func collectCompanyDeals(rows pgx.Rows, now time.Time) ([]companiesapi.Company360Deal, error) {
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (companiesapi.Company360Deal, error) {
		var d companiesapi.Company360Deal
		var id ids.UUID
		var stageIDPtr *ids.UUID
		var status string
		var amountMinor *int64
		var currency *string
		var createdAt time.Time
		var lastActivityAt, seatTouch, waitUntil *time.Time
		var closeOn *string
		var meetingAhead bool
		var branch, ord int
		if err := row.Scan(&id, &d.Name, &status, &stageIDPtr, &d.StageName, &amountMinor, &currency,
			&closeOn, &createdAt, &lastActivityAt, &seatTouch, &waitUntil, &meetingAhead, &d.ClosedAt, &branch, &ord); err != nil {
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
		d.Status = companiesapi.Company360DealStatus(status)
		if stageIDPtr != nil {
			v := openapi_types.UUID(*stageIDPtr)
			d.StageId = &v
		}
		if amountMinor != nil {
			d.Amount = &commonapi.Money{AmountMinor: amountMinor, Currency: currency}
		}
		d.Stalled = deals.IsStalled(status, createdAt, lastActivityAt, seatTouch, waitUntil, meetingAhead, now)
		return d, nil
	})
}

// dealsSection reads the account's open deals plus the two lifetime
// figures the header shows. Closed values use the shared valuation rule,
// preserving frozen amounts and pricing legacy rows that have no freeze.
func dealsSection(ctx context.Context, tx pgx.Tx, companyID ids.CompanyID, now time.Time,
	baseCurrency string,
) (companiesapi.Company360Deals, error) {
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	companyPos := arg(companyID)
	dealScope, err := companyDealScope(ctx, tx, arg)
	if err != nil {
		return companiesapi.Company360Deals{}, err
	}
	// A masked deal keeps its name, stage and place in the list and loses
	// the number. Withholding the row would say the account has no business.
	amountSQL, currencySQL, err := maskedDealMoney(ctx, tx, arg)
	if err != nil {
		return companiesapi.Company360Deals{}, err
	}
	stageName := labeltranslation.SQL(ctx, "s.name", "s.name_translations", arg)
	parts := dealQueryParts{
		companyPos: companyPos, dealScope: dealScope, amountSQL: amountSQL,
		currencySQL: currencySQL, stageName: stageName, now: now,
	}
	open, won, err := readCompanyDeals(ctx, tx, parts, args)
	if err != nil {
		return companiesapi.Company360Deals{}, err
	}
	open, page := truncate(open)
	won, wonPage := truncate(won)

	openable, err := deals.CompanyFilterAllowed(ctx)
	if err != nil {
		return companiesapi.Company360Deals{}, err
	}
	lifetime, lost, err := closedTotals(ctx, tx, companyID, now, baseCurrency)
	if err != nil {
		return companiesapi.Company360Deals{}, err
	}
	return companiesapi.Company360Deals{
		Data:         open,
		Page:         page,
		Won:          &won,
		WonPage:      &wonPage,
		ListOpenable: &openable,
		WonLifetime:  lifetime,
		LostCount:    lost,
	}, nil
}

// closedTotals sums won money and counts lost deals over the same row
// scope the open list uses — a total that included deals the caller cannot
// open would disclose their existence through arithmetic.
func closedTotals(ctx context.Context, tx pgx.Tx, companyID ids.CompanyID, asOf time.Time,
	baseCurrency string,
) (commonapi.Money, int, error) {
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	companyPos := arg(companyID)
	dealScope, err := companyDealScope(ctx, tx, arg)
	if err != nil {
		return commonapi.Money{}, 0, err
	}
	// The won TOTAL is a sum over the converted amount, so a mask that
	// withholds the figure on a row must withhold it here too: a total is the
	// one place a withheld number reappears whole. A masked row contributes
	// NULL, which SUM skips, and it still counts toward the LOST count beside
	// it — that one is about the deal's existence rather than its size.
	amount, err := auth.MaskedDerivedSQL(ctx, tx, "deal", "amount_minor_base", "d",
		deals.BaseValueSQL(fmt.Sprintf("$%d", arg(asOf)), fmt.Sprintf("$%d", arg(baseCurrency)), "d"), arg)
	if err != nil {
		return commonapi.Money{}, 0, err
	}
	nativeAmount, err := auth.MaskedExpressionSQL(ctx, tx, "deal", "amount_minor", "d", "d.amount_minor", arg)
	if err != nil {
		return commonapi.Money{}, 0, err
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
		return commonapi.Money{}, 0, err
	}
	return commonapi.Money{AmountMinor: wonMinor, Currency: &baseCurrency}, lost, nil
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
