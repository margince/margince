// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package signals

// Handlers is the signals module's transport surface. Wire concerns only
// — decode, validate, map store errors to the sentinel registry; the
// store owns the transactional write shape and the row-scope gates.

import (
	"net/http"
	"time"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	signalsapi "github.com/margince/margince/backend/internal/contracts/signals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

type Handlers struct {
	store *Store
}

// NewHandlers wires the transport over the store. strength is the §4
// relationship-strength seam (implemented by the contacts module, injected
// by the composition layer — never a sibling import).
// NewHandlers builds the module's HTTP surface over a workspace-bound handle.
func NewHandlers(db *database.DB, strength StrengthSource, words SummaryWords) Handlers {
	return Handlers{store: NewStore(db, strength).WithSummaryWords(words)}
}

// ListSignals implements GET /signals.
func (h Handlers) ListSignals(w http.ResponseWriter, r *http.Request, params signalsapi.ListSignalsParams) {
	in := ListSignalsInput{
		Cursor:          params.Cursor,
		Limit:           params.Limit,
		Status:          (*string)(params.Status),
		Kind:            (*string)(params.Kind),
		ResolutionState: (*string)(params.ResolutionState),
		IncludeArchived: params.IncludeArchived != nil && *params.IncludeArchived,
	}
	if params.CompanyId != nil {
		companyID := ids.UUID(*params.CompanyId)
		in.CompanyID = &companyID
	}
	signals, page, err := h.store.ListSignals(r.Context(), in)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, signalsapi.SignalListResponse{Data: signals, Page: pageInfo(page)})
}

// CreateSignal implements POST /signals.
func (h Handlers) CreateSignal(w http.ResponseWriter, r *http.Request, _ signalsapi.CreateSignalParams) {
	var req signalsapi.CreateSignalRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	source, err := httperr.RequireNonBlank("source", req.Source)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	in := CreateSignalInput{
		Kind:       string(req.Kind),
		RawRef:     req.RawRef,
		Summary:    req.Summary,
		DetectedAt: req.DetectedAt,
		Source:     source,
	}
	if req.SourceChannel != nil {
		in.SourceChannel = string(*req.SourceChannel)
	}
	if req.Severity != nil {
		in.Severity = string(*req.Severity)
	}
	if req.EntityType != nil {
		entityType := string(*req.EntityType)
		in.EntityType = &entityType
	}
	if req.EntityId != nil {
		entityID := ids.UUID(*req.EntityId)
		in.EntityID = &entityID
	}
	if req.Evidence != nil {
		in.Evidence = *req.Evidence
	}
	sig, err := h.store.CreateSignal(r.Context(), in)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	w.Header().Set("Location", "/v1/signals/"+sig.Id.String())
	httperr.WriteJSON(w, http.StatusCreated, sig)
}

// GetSignal implements GET /signals/{id}.
func (h Handlers) GetSignal(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	sig, err := h.store.GetSignal(r.Context(), pathID[ids.SignalKind](id), storekit.IncludeArchived)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, sig)
}

// updateInput carries every field of the request to the store. An edit of
// the kind or the evidence travels the way a status change does.
func updateInput(req signalsapi.UpdateSignalRequest, ifVersion *int64) UpdateSignalInput {
	return UpdateSignalInput{
		Status:    (*string)(req.Status),
		Note:      req.Note,
		Severity:  (*string)(req.Severity),
		Kind:      (*string)(req.Kind),
		Evidence:  req.Evidence,
		IfVersion: ifVersion,
	}
}

// UpdateSignal implements PATCH /signals/{id}.
func (h Handlers) UpdateSignal(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ signalsapi.UpdateSignalParams) {
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	var req signalsapi.UpdateSignalRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	sig, err := h.store.UpdateSignal(r.Context(), pathID[ids.SignalKind](id), updateInput(req, ifVersion))
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, sig)
}

// ArchiveSignal implements DELETE /signals/{id}.
func (h Handlers) ArchiveSignal(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	sig, err := h.store.ArchiveSignal(r.Context(), pathID[ids.SignalKind](id))
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, sig)
}

// ResolveSignal implements POST /signals/{id}/resolve.
func (h Handlers) ResolveSignal(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ signalsapi.ResolveSignalParams) {
	sig, err := h.store.Resolve(r.Context(), pathID[ids.SignalKind](id))
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, sig)
}

// GetSignalWarmth implements GET /signals/{id}/warmth.
func (h Handlers) GetSignalWarmth(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	warmth, err := h.store.Warmth(r.Context(), pathID[ids.SignalKind](id), time.Now().UTC())
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, warmth)
}

// GetSignalIntroPath implements GET /signals/{id}/intro-path.
func (h Handlers) GetSignalIntroPath(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	path, err := h.store.IntroPath(r.Context(), pathID[ids.SignalKind](id), time.Now().UTC())
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, path)
}

// pathID asserts a contract path id as entity K's id — the widening point
// between the wire and the typed store surface (the route already names the
// entity, so the assertion lives here, not in the store).
func pathID[K ids.EntityKind](id commonapi.Id) ids.ID[K] {
	return ids.From[K](ids.UUID(id))
}

func pageInfo(p storekit.Page) commonapi.PageInfo {
	info := commonapi.PageInfo{HasMore: p.HasMore}
	if p.NextCursor != "" {
		info.NextCursor = &p.NextCursor
	}
	return info
}
