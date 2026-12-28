// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/editaccess"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// ownershipRequestHandlers is the HTTP door onto a colleague's request to be
// handed a contact or company, or for edit access, and onto an owner's offer.
type ownershipRequestHandlers struct {
	transfers ownershipTransfers
	editaccess.Handlers
}

// RequestOwnershipTransfer needs nothing of Idempotency-Key itself: the
// middleware claims the key and replays the first answer to a retry.
func (h ownershipRequestHandlers) RequestOwnershipTransfer(
	w http.ResponseWriter, r *http.Request, recordType string, id commonapi.Id, _ identityapi.RequestOwnershipTransferParams,
) {
	var body identityapi.OwnershipRequestInput
	if r.ContentLength != 0 && !httperr.Decode(w, r, &body) {
		return
	}
	note := ""
	if body.Note != nil {
		note = *body.Note
	}
	out, created, err := h.transfers.Request(r.Context(), recordType, ids.UUID(id), note)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	httperr.WriteJSON(w, status, wireOwnershipRequest(out))
}

func (h ownershipRequestHandlers) GetOwnershipRequest(w http.ResponseWriter, r *http.Request, recordType string, id commonapi.Id, _ identityapi.GetOwnershipRequestParams) {
	out, err := h.transfers.Own(r.Context(), recordType, ids.UUID(id), transferAsked)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wireOwnershipRequest(out))
}

func (h ownershipRequestHandlers) WithdrawOwnershipRequest(w http.ResponseWriter, r *http.Request, recordType string, id commonapi.Id) {
	if err := h.transfers.Withdraw(r.Context(), recordType, ids.UUID(id), transferAsked); err != nil {
		httperr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func wireOwnershipRequest(view ownershipRequestView) identityapi.OwnershipRequest {
	return identityapi.OwnershipRequest{
		ApprovalId: openapi_types.UUID(view.ApprovalID.UUID),
		RecordType: identityapi.OwnershipRequestRecordType(view.Transfer.RecordType),
		RecordId:   openapi_types.UUID(view.Transfer.RecordID),
		OwnerId:    openapi_types.UUID(view.Transfer.FromID),
		Status:     identityapi.OwnershipRequestStatus("pending"),
		ExpiresAt:  view.ExpiresAt,
	}
}

// OfferOwnershipTransfer needs nothing of Idempotency-Key itself, as
// RequestOwnershipTransfer.
func (h ownershipRequestHandlers) OfferOwnershipTransfer(
	w http.ResponseWriter, r *http.Request, recordType string, id commonapi.Id, _ identityapi.OfferOwnershipTransferParams,
) {
	var body identityapi.OwnershipOfferInput
	if !httperr.Decode(w, r, &body) {
		return
	}
	note := ""
	if body.Note != nil {
		note = *body.Note
	}
	out, created, err := h.transfers.Offer(r.Context(), recordType, ids.UUID(id), ids.UUID(body.ToId), note)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	httperr.WriteJSON(w, status, wireOwnershipOffer(out))
}

func (h ownershipRequestHandlers) GetOwnershipOffer(w http.ResponseWriter, r *http.Request, recordType string, id commonapi.Id, _ identityapi.GetOwnershipOfferParams) {
	out, err := h.transfers.Own(r.Context(), recordType, ids.UUID(id), transferOffered)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wireOwnershipOffer(out))
}

func (h ownershipRequestHandlers) WithdrawOwnershipOffer(w http.ResponseWriter, r *http.Request, recordType string, id commonapi.Id) {
	if err := h.transfers.Withdraw(r.Context(), recordType, ids.UUID(id), transferOffered); err != nil {
		httperr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func wireOwnershipOffer(view ownershipRequestView) identityapi.OwnershipOffer {
	return identityapi.OwnershipOffer{
		ApprovalId: openapi_types.UUID(view.ApprovalID.UUID),
		RecordType: identityapi.OwnershipOfferRecordType(view.Transfer.RecordType),
		RecordId:   openapi_types.UUID(view.Transfer.RecordID),
		ToId:       openapi_types.UUID(view.Transfer.ToID),
		Status:     identityapi.OwnershipOfferStatus("pending"),
		ExpiresAt:  view.ExpiresAt,
	}
}

func (h ownershipRequestHandlers) ListOwnershipOfferCandidates(w http.ResponseWriter, r *http.Request, recordType string, id commonapi.Id) {
	candidates, err := h.transfers.OfferCandidates(r.Context(), recordType, ids.UUID(id))
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	out := identityapi.OwnershipOfferCandidates{Data: make([]identityapi.OwnershipOfferCandidate, len(candidates))}
	for i, candidate := range candidates {
		out.Data[i] = identityapi.OwnershipOfferCandidate{Id: openapi_types.UUID(candidate.ID), DisplayName: candidate.DisplayName}
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}
