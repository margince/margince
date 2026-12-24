// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package initiatives

import (
	"encoding/json"
	"net/http"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"

	"github.com/margince/margince/backend/internal/platform/httperr"
)

// Handlers is the HTTP transport over the store.
type Handlers struct{ store *Store }

// NewHandlers binds the transport to the store.
func NewHandlers(store *Store) Handlers { return Handlers{store: store} }

// ListSalesInitiatives implements GET /analytics/initiatives.
func (h Handlers) ListSalesInitiatives(w http.ResponseWriter, r *http.Request, params reportsapi.ListSalesInitiativesParams) {
	var status *string
	if params.Status != nil {
		value := string(*params.Status)
		status = &value
	}
	out, err := h.store.List(r.Context(), status)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, reportsapi.SalesInitiativeListResponse{Data: out})
}

// CreateSalesInitiative implements POST /analytics/initiatives.
func (h Handlers) CreateSalesInitiative(w http.ResponseWriter, r *http.Request) {
	var body reportsapi.SalesInitiativeInput
	if !httperr.Decode(w, r, &body) {
		return
	}
	definition, err := definitionOf(body)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	out, err := h.store.Create(r.Context(), definition)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusCreated, out)
}

// GetSalesInitiative implements GET /analytics/initiatives/{id}.
func (h Handlers) GetSalesInitiative(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	out, err := h.store.Get(r.Context(), ids.UUID(id))
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// UpdateSalesInitiative implements PATCH /analytics/initiatives/{id}.
func (h Handlers) UpdateSalesInitiative(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ reportsapi.UpdateSalesInitiativeParams) {
	version, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	var body reportsapi.SalesInitiativeInput
	if !httperr.Decode(w, r, &body) {
		return
	}
	definition, err := definitionOf(body)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	out, err := h.store.Update(r.Context(), ids.UUID(id), definition, version)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// LaunchSalesInitiative implements POST /analytics/initiatives/{id}/launch.
func (h Handlers) LaunchSalesInitiative(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ reportsapi.LaunchSalesInitiativeParams) {
	version, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	out, err := h.store.Launch(r.Context(), ids.UUID(id), version)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// ListSalesInitiativeMembers implements GET /analytics/initiatives/{id}/members.
func (h Handlers) ListSalesInitiativeMembers(w http.ResponseWriter, r *http.Request, id commonapi.Id, params reportsapi.ListSalesInitiativeMembersParams) {
	var recordType *string
	if params.RecordType != nil {
		value := string(*params.RecordType)
		recordType = &value
	}
	out, err := h.store.Members(r.Context(), ids.UUID(id), recordType)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// ReplaceSalesInitiativeMembers implements PUT /analytics/initiatives/{id}/members.
func (h Handlers) ReplaceSalesInitiativeMembers(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var body reportsapi.SalesInitiativeMembersInput
	if !httperr.Decode(w, r, &body) {
		return
	}
	out, err := h.store.ReplaceMembers(r.Context(), ids.UUID(id), body.Picked, body.Excluded)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

func definitionOf(body reportsapi.SalesInitiativeInput) (Definition, error) {
	out := Definition{Name: body.Name, Description: body.Description, Objective: string(body.ObjectiveMetric), Target: body.TargetValue, Deadline: body.Deadline.Time, IncludeFuture: body.IncludeFuture, Reason: body.Reason}
	if body.OwnerId != nil {
		owner := ids.UUID(*body.OwnerId)
		out.OwnerID = &owner
	}
	var err error
	if out.LeadRule, err = predicateOf("lead_rule", body.LeadRule); err != nil {
		return out, err
	}
	out.DealRule, err = predicateOf("deal_rule", body.DealRule)
	return out, err
}

// predicateOf reads a rule as the predicate engine's tree. An empty object is
// no rule at all, which the editor sends for "no conditions".
func predicateOf(field string, rule *reportsapi.SalesInitiativeRule) (*storekit.Predicate, error) {
	if rule == nil || len(*rule) == 0 {
		return nil, nil
	}
	raw, err := json.Marshal(rule)
	if err != nil {
		return nil, err
	}
	var predicate storekit.Predicate
	if err := json.Unmarshal(raw, &predicate); err != nil {
		return nil, httperr.Validation(field, "invalid", "the rule is not a filter tree")
	}
	return &predicate, nil
}
