// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/modules/initiatives"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// salesDecisionHandlers serves the decisions of a sales review.
type salesDecisionHandlers struct {
	decisions salesDecisions
}

// ListSalesDecisions implements GET /analytics/decisions.
func (h salesDecisionHandlers) ListSalesDecisions(w http.ResponseWriter, r *http.Request, params reportsapi.ListSalesDecisionsParams) {
	if params.ScopeId != nil && params.ScopeKind == nil {
		httperr.Write(w, r, httperr.Validation("scope_kind", "required", "Name the kind of scope scope_id belongs to."))
		return
	}
	filter := decisionFilter{selection: commonapi.ReportingSelection{
		PipelineId: params.PipelineId, ProductId: params.ProductId, InitiativeId: params.InitiativeId,
		Country: params.Country, Industry: params.Industry,
	}}
	if params.DealId != nil {
		id := ids.UUID(*params.DealId)
		filter.deal = &id
	}
	if params.Status != nil {
		value := string(*params.Status)
		filter.status = &value
	}
	if params.ScopeKind != nil {
		filter.selection.Scope = commonapi.ReportingScope{Kind: commonapi.ReportingScopeKind(*params.ScopeKind), Id: params.ScopeId}
	}
	out, err := h.decisions.List(r.Context(), filter)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, reportsapi.SalesDecisionListResponse{Data: out})
}

// RecordSalesDecision implements POST /analytics/decisions. The Idempotency-Key
// is the transport's; the open-decision match is the seam's own answer to a
// repeat.
func (h salesDecisionHandlers) RecordSalesDecision(w http.ResponseWriter, r *http.Request, _ reportsapi.RecordSalesDecisionParams) {
	var body reportsapi.SalesDecisionInput
	if !httperr.Decode(w, r, &body) {
		return
	}
	out, created, err := h.decisions.Record(r.Context(), body)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	httperr.WriteJSON(w, status, out)
}

// RecordSalesDecisionOutcome implements POST /analytics/decisions/{id}/outcome.
func (h salesDecisionHandlers) RecordSalesDecisionOutcome(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var body reportsapi.SalesDecisionOutcomeInput
	if !httperr.Decode(w, r, &body) {
		return
	}
	out, err := h.decisions.Outcome(r.Context(), ids.UUID(id), body.Result)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// wireSalesReview binds what a sales review records beside its figures: the
// initiatives it narrows to and the decisions it writes as tasks.
func (s *Server) wireSalesReview(pool *pgxpool.Pool) {
	s.initiativeHandlers = initiatives.NewHandlers(NewInitiativeStore(pool))
	decisions := newSalesDecisions(InstallationDB(pool))
	s.salesDecisionHandlers = salesDecisionHandlers{decisions: decisions}
	s.salesAssessmentHandlers = salesAssessmentHandlers{svc: newSalesAssessments(s.reportMetrics, decisions, InstallationDB(pool)), Reading: s.salesProgressReading, Assess: s.assessProgress}
	s.reportSetupHandlers = reportSetupHandlers{svc: newReportSetups(s.reportMetrics, s.dealsStore, pool), goalProposalHandlers: s.newGoalProposals()}
	s.accountCoverageHandlers = accountCoverageHandlers{svc: accountCoverage{db: InstallationDB(pool), now: time.Now}}
}
