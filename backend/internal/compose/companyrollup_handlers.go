// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The HTTP transport for GET /companies/{id}/hierarchy-rollup
// (RD-T04): binds the query default, calls the gated aggregate read in
// companyrollupread.go, and maps its result (and its one typed failure) onto
// the generated wire shape. No aggregation logic lives here — this file
// is pure edge + shape translation.

import (
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// companyRollupHandlers shadows the generated GetCompanyHierarchyRollup
// stub over the gated read.
type companyRollupHandlers struct {
	pool *pgxpool.Pool
	// now is the read's clock (newServer defaults it to time.Now); the HTTP
	// surface never overrides it, but threading it as a real field — rather
	// than the read calling time.Now() internally — keeps the handler's
	// dependency honest and matches the house shape (deals.CloseDateCorrector,
	// approvals.Service).
	now func() time.Time
}

// GetCompanyHierarchyRollup implements (GET
// /companies/{id}/hierarchy-rollup). An absent scope defaults to the
// contract's "tree"; a value outside the enum was refused before this ran. An
// absent period is the fiscal quarter under way.
func (h companyRollupHandlers) GetCompanyHierarchyRollup(w http.ResponseWriter, r *http.Request, id commonapi.Id, params companiesapi.GetCompanyHierarchyRollupParams) {
	scope := companyRollupScopeTree
	if params.Scope != nil {
		scope = string(*params.Scope)
	}

	period, err := NewCompanyRollupPeriod(params.PeriodYear, params.PeriodQuarter, params.PeriodMonth)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	result, err := CompanyHierarchyRollup(r.Context(), h.pool, ids.UUID(id), scope, period, h.now)
	if err != nil {
		// This branch survives its MessageFault twin only because it adds the
		// machine-readable details a fault cannot carry. Detail is the error's OWN
		// text, never a re-worded copy — that is what keeps both surfaces saying
		// the same thing about the same condition.
		if fxErr, ok := errors.AsType[*FXRateUnavailableError](err); ok {
			asOf := fxErr.AsOf.Format(time.DateOnly)
			httperr.Write(w, r, &httperr.DetailedError{
				Status: http.StatusUnprocessableEntity,
				Code:   "fx_rate_unavailable",
				Detail: fxErr.Error(),
				Details: map[string]any{
					"currency": fxErr.Currency, //nolint:goconst // a details-map key, coincidentally the same text as a SQL column/report-field name elsewhere in this package — not the same concept
					"as_of":    asOf,
				},
			})
			return
		}
		httperr.Write(w, r, err)
		return
	}

	httperr.WriteJSON(w, http.StatusOK, companyRollupToWire(result))
}

// companyRollupToWire renders the computed result onto the contract's
// CompanyHierarchyRollup: both money figures carry the read's
// resolved base currency, and restricted_excluded is always a real
// (possibly empty) array — CompanyRollupResult never leaves it nil.
func companyRollupToWire(result CompanyRollupResult) companiesapi.CompanyHierarchyRollup {
	// The generated schema left restricted_excluded's item shape unnamed
	// (see api_gen.go), so its field spelling — Id, not ID — is dictated
	// by the wire contract this literal must match, not by house style.
	restricted := make([]struct {
		DisplayName string             `json:"display_name"`
		Id          openapi_types.UUID `json:"id"` //nolint:staticcheck // matches the generated CompanyHierarchyRollup.RestrictedExcluded item shape
	}, len(result.RestrictedExcluded))
	for i, n := range result.RestrictedExcluded {
		restricted[i] = struct {
			DisplayName string             `json:"display_name"`
			Id          openapi_types.UUID `json:"id"` //nolint:staticcheck // matches the generated CompanyHierarchyRollup.RestrictedExcluded item shape
		}{DisplayName: n.DisplayName, Id: openapi_types.UUID(n.ID)}
	}

	won := result.ClosedWonPeriod
	return companiesapi.CompanyHierarchyRollup{
		RootId:            openapi_types.UUID(result.RootID),
		Scope:             companiesapi.CompanyHierarchyRollupScope(result.Scope),
		WeightedPipeline:  companyRollupMoney(result.WeightedPipelineMinor, result.BaseCurrency),
		PipelineStateAt:   result.PipelineStateAt,
		ClosedWon:         commonapi.Money{AmountMinor: result.ClosedWonMinor, Currency: &result.BaseCurrency},
		ClosedWonCoverage: wonCoverageWire(result.ClosedWonCoverage),
		ClosedWonPeriod: companiesapi.CompanyRollupWonPeriod{
			Grain: companiesapi.CompanyRollupWonPeriodGrain(won.Grain), Label: won.Label,
			StartAt: won.Start, EndAt: won.End, Anchor: companiesapi.CompanyRollupWonPeriodAnchorClosedAt,
			Chosen: won.Chosen, Previous: won.Previous, Next: won.Next,
		},
		ActivityCount30d:       result.ActivityCount30d,
		ActivityWindow:         commonapi.ReportingWindow{StartAt: result.ActivityWindowStart, EndAt: result.ComputedAt},
		AggregatedAccountCount: result.AggregatedAccountCount,
		RestrictedExcluded:     restricted,
		ComputedAt:             result.ComputedAt,
		CurrentPeriods: companiesapi.CompanyRollupPeriodLabels{
			PeriodYear:    result.CurrentPeriods[fieldPeriodYear],
			PeriodQuarter: result.CurrentPeriods[fieldPeriodQuarter],
			PeriodMonth:   result.CurrentPeriods[fieldPeriodMonth],
		},
	}
}

// companyRollupMoney renders one rollup figure as the wire Money shape — both
// fields always present, since every rollup measure is a real computed
// total in the workspace base currency, never a client-nullable input.
func companyRollupMoney(minor int64, currency string) commonapi.Money {
	amount := minor
	cur := currency
	return commonapi.Money{AmountMinor: &amount, Currency: &cur}
}

// wonCoverageWire is a coverage the read took, absent when the read took none.
func wonCoverageWire(coverage commonapi.ReportRowCoverage) *commonapi.ReportRowCoverage {
	if coverage.Aggregates == nil {
		return nil
	}
	return &coverage
}
