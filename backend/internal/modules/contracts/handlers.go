// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contracts

// The contract HTTP surface.

import (
	"errors"
	"net/http"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contractsapi "github.com/margince/margince/backend/internal/contracts/contracts"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Handlers is this module's transport.
type Handlers struct {
	store *Store
}

// NewHandlers builds the contract handler set.
func NewHandlers(db *database.DB, freezeRate FreezeRateFunc, timezone TimezoneFunc) Handlers {
	return Handlers{store: NewStore(db, freezeRate, timezone)}
}

// WithFieldCatalog wires the workspace custom-field catalog into the
// transport's store. Compose injects modules/customfields' Service here;
// without it the seam stays nil and every read and write runs
// core-columns-only, which is a silent no-op rather than an error.
func (h Handlers) WithFieldCatalog(catalog storekit.FieldCatalog) Handlers {
	h.store = h.store.WithFieldCatalog(catalog)
	return h
}

// pathID converts a contract path parameter into its typed id.
func pathID(id commonapi.Id) ids.ContractID {
	return ids.ContractID{UUID: ids.UUID(id)}
}

// writeStoreErr maps this module's typed refusals onto the wire, falling
// through to the shared sentinel registry.
func writeStoreErr(w http.ResponseWriter, r *http.Request, err error) {
	if transition, ok := errors.AsType[*InvalidStatusTransitionError](err); ok {
		httperr.Write(w, r, httperr.Validation("status", "invalid_status_transition", transition.Error()))
		return
	}
	if crossCompany, ok := errors.AsType[*CrossCompanyLinkError](err); ok {
		httperr.Write(w, r, httperr.Validation(crossCompany.Field, "cross_company_link", crossCompany.Error()))
		return
	}
	if check, ok := errors.AsType[*ContractCheckError](err); ok {
		field := check.Field
		if field == "" {
			field = "contract"
		}
		httperr.Write(w, r, httperr.Validation(field, "contract_terms_contradict", check.Reason))
		return
	}
	httperr.Write(w, r, err)
}

// ListCompanyContracts serves one account's agreements.
func (h Handlers) ListCompanyContracts(w http.ResponseWriter, r *http.Request, id commonapi.Id, params contractsapi.ListCompanyContractsParams) {
	in := ListContractsInput{
		CompanyID: ids.CompanyID{UUID: ids.UUID(id)},
		Cursor:    params.Cursor,
		Limit:     params.Limit,
	}
	if params.Status != nil {
		status := string(*params.Status)
		in.Status = &status
	}
	if params.UnderContractOnly != nil {
		in.UnderContractOnly = *params.UnderContractOnly
	}

	page, err := h.store.ListCompanyContracts(r.Context(), in)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, page)
}

// CreateContract records an agreement.
func (h Handlers) CreateContract(w http.ResponseWriter, r *http.Request, _ contractsapi.CreateContractParams) {
	var req contractsapi.CreateContractRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	in, err := createInput(req)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	contract, err := h.store.CreateContract(r.Context(), in)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	w.Header().Set("Location", "/v1/contracts/"+contract.Id.String())
	httperr.WriteJSON(w, http.StatusCreated, contract)
}

// GetContract serves one agreement.
func (h Handlers) GetContract(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	contract, err := h.store.GetContract(r.Context(), pathID(id))
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, contract)
}

// UpdateContract patches an agreement's recorded terms.
func (h Handlers) UpdateContract(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ contractsapi.UpdateContractParams) {
	var req contractsapi.UpdateContractRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	contract, err := h.store.UpdateContract(r.Context(), pathID(id), req, httperr.ClearedFields(r), ifVersion)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, contract)
}

// ArchiveContract soft-deletes an agreement.
func (h Handlers) ArchiveContract(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if err := h.store.ArchiveContract(r.Context(), pathID(id)); err != nil {
		writeStoreErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ChangeContractStatus asserts a new status.
func (h Handlers) ChangeContractStatus(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ contractsapi.ChangeContractStatusParams) {
	var req contractsapi.ChangeContractStatusRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	contract, err := h.store.ChangeStatus(r.Context(), pathID(id), string(req.Status), ifVersion)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, contract)
}

// CancelContract records notice and when it takes effect.
func (h Handlers) CancelContract(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ contractsapi.CancelContractParams) {
	var req contractsapi.CancelContractRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	contract, err := h.store.Cancel(r.Context(), pathID(id),
		req.CancellationNoticeOn.Time, req.CancellationEffectiveOn.Time, ifVersion)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, contract)
}

// RenewContract creates the successor and supersedes this agreement.
func (h Handlers) RenewContract(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ contractsapi.RenewContractParams) {
	var req contractsapi.RenewContractRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	successor, err := h.store.Renew(r.Context(), pathID(id), renewInput(req), ifVersion)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	w.Header().Set("Location", "/v1/contracts/"+successor.Id.String())
	httperr.WriteJSON(w, http.StatusCreated, successor)
}

// createInput maps the wire body onto the store's input. Source is stamped
// here rather than taken from the body: how a record arrived is the server's
// observation, not the caller's claim.
func createInput(req contractsapi.CreateContractRequest) (CreateContractInput, error) {
	// An absent company_id decodes to the zero UUID with no error, which
	// would reach the lookup and answer "no such company" for a company the
	// caller never named. Refuse it by name instead.
	if err := httperr.RequireBodyID("company_id", ids.UUID(req.CompanyId)); err != nil {
		return CreateContractInput{}, err
	}
	in := CreateContractInput{
		CompanyID:      ids.CompanyID{UUID: ids.UUID(req.CompanyId)},
		ContractNumber: req.ContractNumber,
		Title:          req.Title,
		ValueMinor:     req.ValueMinor,
		ArrMinor:       req.ArrMinor,
		Currency:       req.Currency,
		ValueBasis:     BasisTotal,
		Source:         "manual",
	}
	if req.ValueBasis != nil {
		in.ValueBasis = string(*req.ValueBasis)
	}
	bindLinks(&in, req.DealId, req.ProjectId)
	if req.AutoRenew != nil {
		in.AutoRenew = *req.AutoRenew
	}
	in.NoticePeriodDays = req.NoticePeriodDays
	in.PaymentTermDays = req.PaymentTermDays
	in.CustomFields = req.AdditionalProperties
	in.StartsOn = timePtr(req.StartsOn)
	in.EndsOn = timePtr(req.EndsOn)
	in.RenewalOn = timePtr(req.RenewalOn)
	in.SignedOn = timePtr(req.SignedOn)
	return in, nil
}

// renewInput maps a renewal body onto a create. The counterparty is absent
// here on purpose — the store takes it from the predecessor, so a renewal can
// never quietly move an agreement to a different company.
func renewInput(req contractsapi.RenewContractRequest) CreateContractInput {
	in := CreateContractInput{
		ContractNumber: req.ContractNumber,
		Title:          req.Title,
		ValueMinor:     req.ValueMinor,
		ArrMinor:       req.ArrMinor,
		Currency:       req.Currency,
		ValueBasis:     string(req.ValueBasis),
		Source:         "renewal",
	}
	// The work this term came out of, and it is the SUCCESSOR's rather than the
	// predecessor's. A renewal is usually won by its own opportunity, so
	// inheriting the old deal would attribute the new term to the one that won
	// the old — and leaving it unset attaches the agreement to nothing at all,
	// which is what put a renewed contract's PDF out of reach of every deal
	// room. createContractTx checks both against the counterparty the successor
	// inherits, so neither can name another company's record.
	bindLinks(&in, req.DealId, req.ProjectId)
	if req.AutoRenew != nil {
		in.AutoRenew = *req.AutoRenew
	}
	in.NoticePeriodDays = req.NoticePeriodDays
	in.PaymentTermDays = req.PaymentTermDays
	in.CustomFields = req.AdditionalProperties
	in.StartsOn = timePtr(req.StartsOn)
	in.EndsOn = timePtr(req.EndsOn)
	in.RenewalOn = timePtr(req.RenewalOn)
	in.SignedOn = timePtr(req.SignedOn)
	return in
}

// bindLinks puts a request's optional deal and project onto the store input.
//
// One spelling for the create and the renewal alike: they are the same question
// — which work this agreement came out of — and the store checks both the same
// way (visible to the caller, and belonging to the contract's own counterparty).
// Written twice, a change to how a link is bound would reach one door and not
// the other, and the doors would disagree about the same field.
func bindLinks(in *CreateContractInput, dealID, projectID *openapi_types.UUID) {
	if dealID != nil {
		in.DealID = &ids.DealID{UUID: ids.UUID(*dealID)}
	}
	if projectID != nil {
		in.ProjectID = &ids.ProjectID{UUID: ids.UUID(*projectID)}
	}
}

// timePtr converts a wire date into the store's time value.
func timePtr(d *openapi_types.Date) *time.Time {
	if d == nil {
		return nil
	}
	t := d.Time
	return &t
}
