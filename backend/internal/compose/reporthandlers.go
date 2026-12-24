// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"errors"
	"io"
	"net/http"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/platform/httperr"
)

// reportHandlers shadows the generated RunReport/ExplainReport stubs over the
// engine.
type reportHandlers struct {
	engine *reportEngine
}

func (h reportHandlers) RunReport(w http.ResponseWriter, r *http.Request, report string) {
	var req reportRequest
	// The body is optional (a prebuilt report runs on its defaults);
	// anything present must decode strictly.
	// io.EOF and nothing else: DecodeOrRefusal passes an empty body through
	// unwrapped precisely so a caller whose body is optional can tell it from a
	// body that was wrong, and every other refusal it returns is already the
	// one this endpoint should write.
	if err := httperr.DecodeOrRefusal(w, r, &req); err != nil && !errors.Is(err, io.EOF) {
		httperr.Write(w, r, err)
		return
	}

	outcome, err := h.engine.Run(r.Context(), report, req)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}

	// Every aggregate row carries its own "Explain This Number" handle
	// (AC-R6): the plan's filters plus the row's group-key values. The
	// result-level handle explains the whole filtered set.
	rows := make([]map[string]any, len(outcome.Rows))
	copy(rows, outcome.Rows)
	for _, row := range rows {
		// The handle carries the instant this answer converted at and the
		// currency it converted to. Opening it tomorrow then reconciles to the
		// figure printed today, even where the base has changed since.
		row[reservedDerivationColumn] = pinRates(scopedDerivationURL(
			outcome.Report, outcome.Filters, outcome.GroupBy, outcome.Aggregates, row,
			outcome.GeneratedAt, outcome.BaseCurrency, outcome.Scope,
		), outcome.RatesAt)
	}
	// The whole-result handle pins the same frame its rows do: it explains the
	// same answer, over every row rather than one group's.
	resultURL := pinRates(scopedDerivationURL(
		outcome.Report, outcome.Filters, outcome.GroupBy, outcome.Aggregates, nil,
		outcome.GeneratedAt, outcome.BaseCurrency, outcome.Scope,
	), outcome.RatesAt)
	// The groups that matched, not the page: a full page is the top of a longer
	// answer and says so, the way the drill-through beside it already does.
	totalRows := outcome.TotalRows
	httperr.WriteJSON(w, http.StatusOK, reportsapi.ReportResult{
		Report:               outcome.Report,
		Plan:                 outcome.Plan,
		Columns:              outcome.Columns,
		Rows:                 rows,
		TotalRows:            &totalRows,
		ExcludedByPermission: outcome.ExcludedByPermission,
		PopulationNarrowed:   populationNarrowedWire(outcome.PopulationNarrowed),
		ScopeHoldsDeals:      outcome.ScopeHoldsDeals,
		GeneratedAt:          &outcome.GeneratedAt,
		DerivationUrl:        &resultURL,

		AsOf:                 outcome.GeneratedAt,
		Timezone:             outcome.Timezone,
		BaseCurrency:         outcome.BaseCurrency,
		FiscalYearStartMonth: outcome.FiscalYearStartMonth,
	})
}

// ExplainReport resolves a derivation handle: the plain-language
// definition plus the drill-through source rows behind one aggregate.
// The reserved `by`/`agg` keys and the free-form vocabulary predicates
// both live in the raw query string, so the parse owns the whole of it;
// the generated params struct is redundant here.
func (h reportHandlers) ExplainReport(w http.ResponseWriter, r *http.Request, report string, _ reportsapi.ExplainReportParams) {
	q, err := parseDerivationQuery(r.URL.Query())
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	outcome, err := h.engine.Derive(r.Context(), report, q)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	rows := make([]map[string]any, len(outcome.Rows))
	copy(rows, outcome.Rows)
	httperr.WriteJSON(w, http.StatusOK, reportsapi.ReportDerivation{
		Report:               outcome.Report,
		Definition:           outcome.Definition,
		Plan:                 outcome.Plan,
		Columns:              outcome.Columns,
		Rows:                 rows,
		Aggregates:           &outcome.Aggregates,
		TotalRows:            &outcome.TotalRows,
		ExcludedByPermission: outcome.ExcludedByPermission,
		PopulationNarrowed:   populationNarrowedWire(outcome.PopulationNarrowed),
		GeneratedAt:          &outcome.GeneratedAt,
		AsOf:                 &outcome.AsOf,
		AsOfPinned:           &outcome.AsOfPinned,
	})
}

// populationNarrowedWire is the envelope's narrowing reason, absent when
// nothing was narrowed. Every report and analytics envelope goes through it.
func populationNarrowedWire(reason string) *commonapi.PopulationNarrowed {
	if reason == "" {
		return nil
	}
	wire := commonapi.PopulationNarrowed(reason)
	return &wire
}
