// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/modelfailure"
	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/modules/reporting"
	"github.com/margince/margince/backend/internal/platform/httperr"
)

// salesAssessmentHandlers serves the Sales review's assessment.
type salesAssessmentHandlers struct {
	svc *salesAssessments
	// The summary of a Progress reading is written on the same lane.
	progressSummaryHandlers
}

// AssessSalesReview implements POST /analytics/assessment.
func (h salesAssessmentHandlers) AssessSalesReview(w http.ResponseWriter, r *http.Request) {
	var body reportsapi.SalesAssessmentRequest
	if !httperr.Decode(w, r, &body) {
		return
	}
	refresh := body.Refresh != nil && *body.Refresh
	var receipt *reporting.EvidenceExpectation
	if body.Receipt != nil {
		receipt = &reporting.EvidenceExpectation{Key: body.Receipt.Key, At: body.Receipt.At, FrameworkRevision: body.Receipt.FrameworkRevision}
	}
	out, err := h.svc.AssessView(r.Context(), body.Selection, refresh, body.View, receipt)
	if err != nil {
		modelfailure.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// WithSalesAssessment binds the report_interpret lane that writes the Sales
// review's assessment. Unbound, the panel shows the deterministic summary.
func WithSalesAssessment(brain completer, routingVersion func() string) Option {
	return func(s *Server, _ *pgxpool.Pool) {
		if s.salesAssessmentHandlers.svc != nil {
			s.salesAssessmentHandlers.svc = s.salesAssessmentHandlers.svc.withLane(brain, routingVersion)
		}
	}
}
