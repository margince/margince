// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// Transport for the disqualification reasons. The whole list is the page: an
// installation holds a handful.

import (
	"net/http"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	leadsapi "github.com/margince/margince/backend/internal/contracts/leads"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func (h Handlers) ListLeadDisqualifyReasons(w http.ResponseWriter, r *http.Request) {
	out, err := h.store.ListLeadDisqualifyReasons(r.Context())
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, leadsapi.LeadDisqualifyReasonListResponse{Data: out})
}

// CreateLeadDisqualifyReason implements POST /lead-disqualify-reasons.
func (h Handlers) CreateLeadDisqualifyReason(w http.ResponseWriter, r *http.Request, _ leadsapi.CreateLeadDisqualifyReasonParams) {
	var req leadsapi.CreateLeadDisqualifyReasonRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	in := CreateLeadDisqualifyReasonInput{Label: req.Label}
	if req.SortOrder != nil {
		in.SortOrder = *req.SortOrder
	}
	out, err := h.store.CreateLeadDisqualifyReason(r.Context(), in)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	w.Header().Set("Location", "/v1/lead-disqualify-reasons/"+out.Id.String())
	httperr.WriteJSON(w, http.StatusCreated, out)
}

// UpdateLeadDisqualifyReason implements PATCH /lead-disqualify-reasons/{id}.
func (h Handlers) UpdateLeadDisqualifyReason(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ leadsapi.UpdateLeadDisqualifyReasonParams) {
	var req leadsapi.UpdateLeadDisqualifyReasonRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	out, err := h.store.UpdateLeadDisqualifyReason(r.Context(), ids.UUID(id),
		UpdateLeadDisqualifyReasonInput{Label: req.Label, SortOrder: req.SortOrder, Active: req.Active})
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// DeleteLeadDisqualifyReason implements DELETE /lead-disqualify-reasons/{id}.
func (h Handlers) DeleteLeadDisqualifyReason(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if err := h.store.DeleteLeadDisqualifyReason(r.Context(), ids.UUID(id)); err != nil {
		writeStoreErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
