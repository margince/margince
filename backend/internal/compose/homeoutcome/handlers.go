// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homeoutcome

import (
	"net/http"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/httperr"
)

// Handlers is the HTTP door onto the call outcome write and its undo.
type Handlers struct {
	outcomes Service
}

// NewHandlers binds the service to its HTTP door.
func NewHandlers(outcomes Service) Handlers { return Handlers{outcomes: outcomes} }

// RecordCallOutcome needs nothing of Idempotency-Key itself: the middleware
// claims the key and replays the first answer to a retry.
func (h Handlers) RecordCallOutcome(w http.ResponseWriter, r *http.Request, _ crmcontracts.RecordCallOutcomeParams) {
	var body crmcontracts.RecordCallOutcomeRequest
	if !httperr.Decode(w, r, &body) {
		return
	}
	out, err := h.outcomes.Record(r.Context(), callOutcomeInputOf(body))
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// UndoCallOutcome needs nothing of Idempotency-Key itself, as RecordCallOutcome.
func (h Handlers) UndoCallOutcome(w http.ResponseWriter, r *http.Request, _ crmcontracts.UndoCallOutcomeParams) {
	var body crmcontracts.UndoCallOutcomeRequest
	if !httperr.Decode(w, r, &body) {
		return
	}
	out, err := h.outcomes.Undo(r.Context(), body.Receipt)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}
