// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// Review snapshots pass through unchanged so transport cannot reshape detector evidence.

import (
	"encoding/json"
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// ListDedupeCandidates serves the confidence-sorted queue page (DH-EXT-1).
func (h Handlers) ListDedupeCandidates(w http.ResponseWriter, r *http.Request, params contactsapi.ListDedupeCandidatesParams) {
	in := DedupeQueueInput{}
	if params.Status != nil {
		in.Status = string(*params.Status)
	}
	if params.EntityType != nil {
		in.EntityType = string(*params.EntityType)
	}
	if params.RecordId != nil {
		recordID := ids.UUID(*params.RecordId)
		in.RecordID = &recordID
	}
	if params.Cursor != nil {
		in.Cursor = *params.Cursor
	}
	if params.Limit != nil {
		in.Limit = *params.Limit
	}
	rows, next, err := h.store.ListDedupeCandidates(r.Context(), in)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	resp := contactsapi.DedupeCandidateListResponse{Data: make([]contactsapi.DedupeCandidate, 0, len(rows))}
	for _, row := range rows {
		c, err := toContractDedupeCandidate(row)
		if err != nil {
			writeStoreErr(w, r, err)
			return
		}
		resp.Data = append(resp.Data, c)
	}
	// ALWAYS, and required on the wire: a continuation a client has to branch
	// around is one it can forget to read, and a queue that sometimes omits its
	// page is a queue that sometimes forgets to say it was cut.
	resp.Page = commonapi.PageInfo{HasMore: next != ""}
	if next != "" {
		resp.Page.NextCursor = &next
	}
	httperr.WriteJSON(w, http.StatusOK, resp)
}

// GetDedupeCandidate serves one pair with its full evidence (DH-EXT-1).
func (h Handlers) GetDedupeCandidate(w http.ResponseWriter, r *http.Request, id openapi_types.UUID) {
	row, err := h.store.GetDedupeCandidate(r.Context(), ids.UUID(id))
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	h.writeDedupeCandidate(w, r, row)
}

// DisposeDedupeCandidate decides one pair (DH-EXT-2).
func (h Handlers) DisposeDedupeCandidate(w http.ResponseWriter, r *http.Request, id openapi_types.UUID) {
	var req contactsapi.DedupeDispositionRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	var winner *ids.UUID
	if req.WinnerId != nil {
		u := ids.UUID(*req.WinnerId)
		winner = &u
	}
	row, err := h.store.DisposeDedupeCandidate(r.Context(), ids.UUID(id), string(req.Disposition), winner)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	h.writeDedupeCandidate(w, r, row)
}

// DismissDedupeCandidates dismisses a group of open pairs at once.
func (h Handlers) DismissDedupeCandidates(w http.ResponseWriter, r *http.Request) {
	var req contactsapi.DismissDedupeCandidatesRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	candidateIDs := make([]ids.UUID, len(req.CandidateIds))
	for i, id := range req.CandidateIds {
		candidateIDs[i] = ids.UUID(id)
	}
	if err := h.store.DismissDedupeCandidates(r.Context(), candidateIDs); err != nil {
		writeStoreErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// UndoDedupeDisposition re-opens a dismissed pair (DH-EXT-2).
func (h Handlers) UndoDedupeDisposition(w http.ResponseWriter, r *http.Request, id openapi_types.UUID) {
	row, err := h.store.UndoDedupeDisposition(r.Context(), ids.UUID(id))
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	h.writeDedupeCandidate(w, r, row)
}

func (h Handlers) writeDedupeCandidate(w http.ResponseWriter, r *http.Request, row DedupeCandidateRow) {
	c, err := toContractDedupeCandidate(row)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, c)
}

// toContractDedupeCandidate renders one row; the stored evidence jsonb IS
// the wire evidence — decoded into the contract's typed items, never
// recomputed.
func toContractDedupeCandidate(row DedupeCandidateRow) (contactsapi.DedupeCandidate, error) {
	c := contactsapi.DedupeCandidate{
		Id:         openapi_types.UUID(row.ID),
		EntityType: contactsapi.DedupeCandidateEntityType(row.EntityType),
		LeftId:     openapi_types.UUID(row.LeftID),
		RightId:    openapi_types.UUID(row.RightID),
		Confidence: float32(row.Confidence),
		Status:     contactsapi.DedupeCandidateStatus(row.Disposition),
		CreatedAt:  row.CreatedAt,
		DisposedAt: row.DisposedAt,
		CanDecide:  row.CanDecide,
		CanMerge:   row.CanMerge,
		KeepId:     (*openapi_types.UUID)(row.KeepID),
	}
	if row.DisposedBy != nil {
		u := openapi_types.UUID(*row.DisposedBy)
		c.DisposedBy = &u
	}
	if len(row.Evidence) > 0 {
		if err := json.Unmarshal(row.Evidence, &c.Evidence); err != nil {
			return contactsapi.DedupeCandidate{}, err
		}
	}
	return c, nil
}

// MergeContact relies on the admission gate before this transport runs.
// Relinking and consent checks belong to the store.
func (h Handlers) MergeContact(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ contactsapi.MergeContactParams) {
	var req contactsapi.MergeContactJSONBody
	if !httperr.Decode(w, r, &req) {
		return
	}
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	survivor, err := h.store.MergeContact(r.Context(), pathID[ids.ContactKind](id), ids.From[ids.ContactKind](ids.UUID(req.TargetId)), ifVersion)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, survivor)
}
