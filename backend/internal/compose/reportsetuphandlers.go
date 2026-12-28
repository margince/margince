// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/modelfailure"
	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/platform/httperr"
)

// reportSetupHandlers serves the proposal both drawers ask for.
type reportSetupHandlers struct {
	svc *reportSetups
	// Proposed sales goals are asked on the same lane.
	goalProposalHandlers
}

// ProposeReportSetup implements POST /analytics/setup-proposal.
func (h reportSetupHandlers) ProposeReportSetup(w http.ResponseWriter, r *http.Request) {
	var body reportsapi.ReportSetupRequest
	if !httperr.Decode(w, r, &body) {
		return
	}
	out, err := h.svc.ProposeSetup(r.Context(), body)
	if err != nil {
		modelfailure.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// WithReportSetup binds the report_setup lane that reads a description into
// a proposal, and a seller's closed revenue into proposed sales goals.
// Unbound, both endpoints answer 409 ai_not_configured.
func WithReportSetup(brain completer) Option {
	return func(s *Server, _ *pgxpool.Pool) {
		goals := s.goalProposalHandlers
		s.goalProposalHandlers = goals.WithLane(brain)
		if s.reportSetupHandlers.svc != nil {
			s.reportSetupHandlers.svc = s.reportSetupHandlers.svc.withLane(brain)
		}
	}
}
