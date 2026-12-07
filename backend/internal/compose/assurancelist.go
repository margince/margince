// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The findings one caller may see.
//
// The list goes through the deal's own row scope rather than reading
// assurance_exception directly. On a deal that predicate renders TRUE — deals
// are an IDENTITY table, workspace-readable by every seat, and what keeps one
// the owner's is the write arm rather than the read arm (auth/tableclass.go).
// So today the scope narrows nothing here.
//
// The join is what makes that a DECISION rather than an accident. A finding
// reaches a reader only if the deal it is about does, so the day a record type
// arrives scoped — or a deal stops being workspace-readable — this list narrows
// with it instead of quietly outliving the rule. Reading the exception table
// alone would leave a second answer to "who may see this deal" that nothing
// keeps in step.
//
// It lives in compose rather than in the assurance module because the clause is
// over `deal`, which the module does not own and may not import.

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/assurancefloor"
	"github.com/margince/margince/backend/internal/compose/assurancepair"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/assurance"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/forecasting"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// AssuranceExceptions reads the open findings this caller may see.
//
// The scope is applied in SQL rather than by filtering afterwards. Filtering a
// full list in Go means the rows crossed a boundary they should not have, and
// the count of what was dropped is itself a statement about how much there is.
func AssuranceExceptions(ctx context.Context, tx pgx.Tx) ([]assurance.Exception, error) {
	return assuranceExceptionsOwnedBy(ctx, tx, nil, nil, 0)
}

// AssuranceExceptionsIn reads them for one population, narrowed by the same
// rule the forecast and the reports measure that population by. A population
// the caller may not measure is refused there.
func AssuranceExceptionsIn(
	ctx context.Context, tx pgx.Tx, population assurance.Population,
) ([]assurance.Exception, error) {
	if population.Kind == "" {
		if population.ID != nil {
			return nil, fmt.Errorf("scope_id names a team or owner and needs scope_kind: %w", apperrors.ErrInvalidArgument)
		}
	}
	var requested *RequestedScope
	if population.Kind != "" {
		requested = &RequestedScope{Kind: population.Kind, ID: population.ID}
	}
	frame := crmcontracts.ReportingContext{}
	selection := crmcontracts.ReportingSelection{ProductId: (*crmcontracts.ReportingProductId)(population.ProductID), Country: population.Country, Industry: population.Industry}
	if err := reportingDimensionContext(ctx, tx, selection, &frame); err != nil {
		return nil, err
	}
	found, err := assuranceExceptionsWith(ctx, tx, nil, requested, 0, nil, frame)
	if err != nil {
		return nil, err
	}
	return found, requireFlooredFindings(ctx, tx, requested, found)
}

// requireFlooredFindings holds the list's groups and totals to the floor while
// the switch is off. Those are each type's count, its exposure per currency,
// and the whole list. With no scope named the list covers every deal the
// reader may read, so it is judged by its contributors, as a company total is.
func requireFlooredFindings(ctx context.Context, tx pgx.Tx, requested *RequestedScope, found []assurance.Exception) error {
	allowed, err := individualPerformance(ctx, tx)
	if err != nil || allowed {
		return err
	}
	resolved := ResolvedScope{Kind: ScopeKindWorkspace}
	if requested != nil {
		if resolved, err = ResolveAnalyticsScope(ctx, tx, *requested); err != nil {
			return err
		}
	}
	groups, err := assurancefloor.ListGroups(ctx, tx, populationMembers, found)
	if err != nil {
		return err
	}
	return requireFlooredTotals(ctx, tx, resolved, groups)
}

// TeamAssuranceExceptions reads the open findings on deals the members own
// now, with the findings on the team's own calls. Ownership is the deal's live
// owner, never the finding's own owner_id, which is set when the finding is
// first raised and not kept in step.
func TeamAssuranceExceptions(
	ctx context.Context, tx pgx.Tx, teamID ids.UUID, members []ids.UUID, limit int,
) ([]assurance.Exception, error) {
	// A read for named owners skips call findings, so the team's are read by
	// the team's scope and merged into the one ranking.
	calls, err := assuranceCallExceptions(ctx, tx, nil, &RequestedScope{Kind: forecasting.ScopeTeam, ID: &teamID})
	if err != nil {
		return nil, err
	}
	// Nil owners read every deal, so a team with nobody left keeps only its calls.
	if len(members) == 0 {
		return rankedWithin(ctx, tx, calls, limit)
	}
	return assuranceExceptionsWith(ctx, tx, members, nil, limit, calls)
}

// assuranceDealExceptionsOwnedBy is both deal readers' body. Nil owners reads every
// finding the caller may see; a zero limit reads them all.
func assuranceDealExceptionsOwnedBy(
	ctx context.Context, tx pgx.Tx, owners []ids.UUID, requested *RequestedScope, limit int, dimensions ...crmcontracts.ReportingContext,
) ([]assurance.Exception, error) {
	// Both halves, and the object half first. Every finding here is ABOUT a
	// deal and carries its name, so the row scope below answers which deals
	// and never whether this caller may read deals at all — under row_scope=all
	// it answers everything. The one caller is a model tool (list_input_checks),
	// which makes the object half the difference between a scoped answer and a
	// list of deal names a seat could not open on any screen.
	//
	// No findings rather than a refusal: "nothing to check" is a real answer
	// this tool already returns, and it is the one that leaves the caller with
	// what they may see.
	if !auth.ReadGranted(ctx, tableDeal) {
		return nil, nil
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }

	scopeClause, err := auth.ScopeClauseFor(ctx, tableDeal, "d", arg)
	if err != nil {
		return nil, err
	}
	if scopeClause == "" {
		scopeClause = sqlUnnarrowed
	}
	if owners != nil {
		scopeClause = fmt.Sprintf("(%s) AND d.owner_id = ANY($%d)", scopeClause, arg(owners))
	}
	if requested != nil {
		_, population, err := AnalyticsPopulationClause(ctx, tx, *requested, "d", arg, unownedIsPartOfDefault)
		if err != nil {
			return nil, err
		}
		if population != "" {
			scopeClause = "(" + scopeClause + ") AND " + population
		}
	}
	if len(dimensions) > 0 {
		bindings := reportingBindings{values: args}
		dimensionWhere, err := dealDimensionSQL(ctx, dimensions[0], &bindings, "d")
		if err != nil {
			return nil, err
		}
		args = bindings.values
		scopeClause = "(" + scopeClause + ")" + dimensionWhere
	}
	// The finding's amount is the deal figure this statement selects and ranks
	// by, so its mask is rendered here, beside the statement.
	affected, err := auth.MaskedExpressionSQL(ctx, tx, tableDeal, "amount_minor", "d", rawFindingMoney.affected, arg)
	if err != nil {
		return nil, err
	}
	money, err := maskedFindingMoney(ctx, tx, affected, arg)
	if err != nil {
		return nil, err
	}
	bound := ""
	if limit > 0 {
		bound = fmt.Sprintf(" LIMIT $%d", arg(limit))
	}

	// An INNER join to deal, so a finding whose subject is not a deal — or is a
	// deal that has since been archived away — does not arrive without a
	// visibility decision having been made about it. A LEFT join would let
	// exactly the rows nobody can gate through.
	sql := fmt.Sprintf(`
		SELECT %s, d.name, d.owner_id
		FROM assurance_exception e
		JOIN deal d ON d.id = e.subject_id
		%s
		WHERE e.status = 'open' AND e.subject_kind = 'deal' AND d.archived_at IS NULL
		  AND %s
		ORDER BY `+findingRank+`, e.id`+bound,
		exceptionSelect(money), findingPricedJoin(money), scopeClause)

	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("compose: reading the findings: %w", err)
	}
	defer rows.Close()

	found, err := pgx.CollectRows(rows, scanLabelledException)
	if err != nil {
		return nil, err
	}
	return assurancepair.WithholdHidden(ctx, tx, found)
}

// findingPricedJoin renames a finding's amount and currency, as rendered, to
// the columns the deal conversion reads, as alias `fa`. Every statement that
// orders by findingRank joins it, so masked money ranks as the null its reader
// sees.
func findingPricedJoin(money findingMoney) string {
	return `CROSS JOIN LATERAL (SELECT ` + money.affected + ` AS amount_minor, ` + money.currency + ` AS currency,
	                           NULL::bigint AS amount_minor_base) fa`
}

// findingRank puts material findings first: high severity, then the larger
// amount in the base currency at today's rate. Amounts in different currencies
// compare as money, and one with no rate sorts after every priced one.
var findingRank = `CASE e.severity WHEN 'high' THEN 0 WHEN 'medium' THEN 1 ELSE 2 END,
	` + deals.BaseValueSQL("now()", installationBaseCurrencySQL, "fa") + ` DESC NULLS LAST,
	e.last_seen_at DESC`

// findingMoney is how a statement renders the columns of a finding that carry
// the deal's money: affected_minor, its currency, and the claim and observed
// slots.
type findingMoney struct{ affected, currency, claim, observed string }

// rawFindingMoney is the bare columns, for the system-principal bundler.
var rawFindingMoney = findingMoney{affected: "e.affected_minor", currency: "e.currency", claim: "e.claim", observed: "e.observed"}

// maskedFindingMoney renders those columns under the caller's masks over the
// deal joined as `d`. affected arrives rendered under the amount mask. The
// currency answers to the currency mask, which an amount mask also withholds.
// The slots carry money only on assurance.DealAmountTypes, so the dates and
// categories the other types quote stay readable.
func maskedFindingMoney(ctx context.Context, tx pgx.Tx, affected string, arg func(any) int) (findingMoney, error) {
	currency, err := auth.MaskedExpressionSQL(ctx, tx, tableDeal, "currency", "d", rawFindingMoney.currency, arg)
	if err != nil {
		return findingMoney{}, err
	}
	if affected == rawFindingMoney.affected {
		money := rawFindingMoney
		money.currency = currency
		return money, nil
	}
	moneyTypes := arg(assurance.DealAmountTypes())
	slots := []string{rawFindingMoney.claim, rawFindingMoney.observed}
	for i, column := range slots {
		masked, err := auth.MaskedExpressionSQL(ctx, tx, tableDeal, "amount_minor", "d", column, arg)
		if err != nil {
			return findingMoney{}, err
		}
		slots[i] = fmt.Sprintf("CASE WHEN e.type = ANY($%d) THEN %s ELSE %s END", moneyTypes, masked, column)
	}
	return findingMoney{affected: affected, currency: currency, claim: slots[0], observed: slots[1]}, nil
}

// exceptionSelect is the select list every read of a finding shares, aliased
// `e`. scanLabelledException binds its column order positionally, so every
// reader moves with it, or the scan reads a currency into a status.
func exceptionSelect(money findingMoney) string {
	return `e.id, e.type, e.subject_kind, e.subject_id, e.severity,
	       ` + money.affected + `, ` + money.currency + `, e.owner_id, e.status,
	       ` + money.claim + `, ` + money.observed + `, e.first_seen_at, e.last_seen_at`
}

// scanLabelledException reads one row of exceptionSelect followed by the
// subject's name and live owner. The live owner replaces the finding's own
// owner_id, which is the scan's snapshot.
//
// The nullable columns are read through pointers and folded in afterwards
// because assurance.Exception carries a plain string for the currency: SQL NULL
// there is "no money was named", which is a different fact from the empty
// string only in that nothing may print it as a currency.
func scanLabelledException(row pgx.CollectableRow) (assurance.Exception, error) {
	var out assurance.Exception
	var id, subjectID ids.UUID
	var snapshotOwner, liveOwner *ids.UUID
	var currency *string
	var firstSeen, lastSeen time.Time
	err := row.Scan(
		&id, &out.Type, &out.SubjectKind, &subjectID, &out.Severity,
		&out.AffectedMinor, &currency, &snapshotOwner, &out.Status,
		&out.Claim, &out.Observed, &firstSeen, &lastSeen,
		&out.SubjectLabel, &liveOwner,
	)
	out.ID = id
	out.SubjectID = subjectID
	out.FirstSeenAt = firstSeen
	out.LastSeenAt = lastSeen
	if currency != nil {
		out.Currency = *currency
	}
	out.OwnerID = liveOwner
	return out, err
}
