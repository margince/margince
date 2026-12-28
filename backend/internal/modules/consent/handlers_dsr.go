// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package consent

import (
	"errors"
	"log/slog"
	"net/http"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	complianceapi "github.com/margince/margince/backend/internal/contracts/compliance"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// ListDataSubjectRequests implements GET /data-subject-requests.
func (h Handlers) ListDataSubjectRequests(w http.ResponseWriter, r *http.Request, params complianceapi.ListDataSubjectRequestsParams) {
	cursor := ""
	if params.Cursor != nil {
		cursor = *params.Cursor
	}
	status := ""
	if params.Status != nil {
		if !params.Status.Valid() {
			writeConsentErr(w, r, &ValidationError{Field: fieldStatus, Reason: "not a queue state"})
			return
		}
		status = string(*params.Status)
	}
	requests, page, err := h.store.ListDSRs(r.Context(), params.Limit, cursor, status)
	if err != nil {
		writeConsentErr(w, r, err)
		return
	}
	subjects := h.dsrSubjectLabels(r.Context(), requests...)
	data := make([]complianceapi.DataSubjectRequest, 0, len(requests))
	for _, d := range requests {
		data = append(data, wireDSR(d, subjects))
	}
	info := commonapi.PageInfo{HasMore: page.HasMore}
	if page.NextCursor != "" {
		info.NextCursor = &page.NextCursor
	}
	httperr.WriteJSON(w, http.StatusOK, map[string]any{keyData: data, keyPage: info})
}

// CreateDataSubjectRequest implements POST /data-subject-requests.
func (h Handlers) CreateDataSubjectRequest(w http.ResponseWriter, r *http.Request, _ complianceapi.CreateDataSubjectRequestParams) {
	var req complianceapi.CreateDataSubjectRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	in := CreateDSRInput{
		Kind:       string(req.Kind),
		SubjectRef: req.SubjectRef,
		ReceivedAt: req.ReceivedAt,
		DueAt:      req.DueAt,
		AssigneeID: idArg[ids.UserKind](req.AssigneeId),
	}
	created, err := h.store.CreateDSR(r.Context(), in)
	if err != nil {
		writeConsentErr(w, r, err)
		return
	}
	h.writeDSR(w, r, http.StatusCreated, created)
}

// GetDataSubjectRequestDeadline answers the deadline the request form shows
// before filing, from the resolver the filing itself uses.
func (h Handlers) GetDataSubjectRequestDeadline(w http.ResponseWriter, r *http.Request, params complianceapi.GetDataSubjectRequestDeadlineParams) {
	due, rule, err := h.store.RequestDeadline(r.Context(), string(params.Kind), params.ReceivedAt)
	if err != nil {
		writeConsentErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, complianceapi.RequestDeadline{DueAt: due, Rule: rule})
}

// writeDSR answers one request, its subject named under the queue's own rule.
func (h Handlers) writeDSR(w http.ResponseWriter, r *http.Request, status int, d dsrRow) {
	if closedDSRStatus(d.Status) {
		current, err := h.store.GetDSR(r.Context(), d.ID)
		if err != nil {
			writeConsentErr(w, r, err)
			return
		}
		d = current
	}
	httperr.WriteJSON(w, status, wireDSR(d, h.dsrSubjectLabels(r.Context(), d)))
}

// UpdateDataSubjectRequest implements PATCH /data-subject-requests/{id}.
func (h Handlers) UpdateDataSubjectRequest(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var req complianceapi.UpdateDataSubjectRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	// Neither field is nullable, so a null there is refused rather than read as absent.
	for _, field := range []string{fieldStatus, fieldDispute} {
		if err := httperr.RefuseNull(r, field); err != nil {
			writeConsentErr(w, r, err)
			return
		}
	}
	in := updateDSRInput(r, req)
	// Fulfilling an erasure request EXECUTES the irreversible scrub, so it
	// cannot ride the plain UpdateDSR path: the erase and the status flip must
	// be serialized against every other officer touching this row, or a
	// concurrent reject/fulfil could interleave and leave a subject erased on a
	// request the queue still shows open. FulfilErasure owns that serialization
	// — it locks the request FOR UPDATE and holds the lock across the erase,
	// refuses a subject_ref that names no contact, and only then finalizes.
	if in.Status != nil && *in.Status == "fulfilled" {
		current, err := h.store.GetDSR(r.Context(), ids.UUID(id))
		if err != nil {
			writeConsentErr(w, r, err)
			return
		}
		if current.Kind == dsrKindErasure {
			if h.eraser == nil {
				// Fail closed: fulfilling an erasure on a surface with no
				// erase path wired would certify a deletion that never
				// happened.
				writeConsentErr(w, r, errors.New("consent: erasure fulfillment has no erase path wired"))
				return
			}
			updated, err := h.store.FulfilErasure(r.Context(), ids.UUID(id), in, h.eraser.EraseContactCounted)
			if err != nil {
				writeConsentErr(w, r, err)
				return
			}
			h.writeDSR(w, r, http.StatusOK, updated)
			return
		}
		if current.Kind == dsrKindRestriction {
			updated, err := h.store.FulfilRestriction(r.Context(), ids.UUID(id), in)
			if err != nil {
				writeConsentErr(w, r, err)
				return
			}
			h.writeDSR(w, r, http.StatusOK, updated)
			return
		}
	}
	updated, err := h.store.UpdateDSR(r.Context(), ids.UUID(id), in)
	if err != nil {
		writeConsentErr(w, r, err)
		return
	}
	h.writeDSR(w, r, http.StatusOK, updated)
}

// updateDSRInput reads the patch body, where a field sent as null clears the
// assignee or the resolution.
func updateDSRInput(r *http.Request, req complianceapi.UpdateDataSubjectRequest) UpdateDSRInput {
	in := UpdateDSRInput{
		Resolution: req.Resolution, AssigneeID: idArg[ids.UserKind](req.AssigneeId),
		DisputeOpen: req.DisputeOpen, Proof: proofStatementOf(req), ExpectedUpdatedAt: req.ExpectedUpdatedAt,
	}
	for _, cleared := range httperr.ClearedFields(r) {
		switch cleared {
		case fieldAssigneeID:
			in.ClearAssignee = true
		case fieldResolution:
			in.ClearResolution = true
		}
	}
	if req.Status != nil {
		status := string(*req.Status)
		in.Status = &status
	}
	return in
}

// DownloadDataSubjectPackage answers an Art. 15 access request with the package
// it asks for.
//
// The queue could record an access request and mark it fulfilled with no product
// path that produced anything, so "fulfilled" meant an officer had said so. This
// is the path: it assembles what the installation holds about the subject and
// hands it back, as the file an officer forwards.
//
// It does NOT change the request's status. Producing the export and deciding the
// request is answered are two acts by the same contact, and collapsing them would
// close a request on a download that might have failed to reach anybody — the
// officer marks it fulfilled through the existing PATCH once they have sent it.
func (h Handlers) DownloadDataSubjectPackage(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if h.assembler == nil {
		// Fail closed rather than answer an empty package: a role composed
		// without the assembler cannot produce an Art. 15 export, and an empty
		// one would read as "we hold nothing about this contact".
		httperr.ServiceUnavailable(w, r,
			"this installation cannot assemble a subject-access package here")
		return
	}
	// GetDSR takes the queue's own gate — the privacy_request grant and a human
	// principal (requireDSRAdmin) — so reaching the request is already what
	// reaching any request takes.
	//
	// That gate is the narrow one and it has to stay in front. AssembleSAR
	// admits any unbounded human holding contact.delete, which the seeded
	// defaults give to ops and management as well as admin, so calling it
	// without reading the request first would make the export reachable by
	// roles the queue that owns this workflow refuses.
	request, err := h.store.GetDSR(r.Context(), ids.UUID(id))
	if err != nil {
		writeConsentErr(w, r, err)
		return
	}
	// An access request, not an erasure or a rectification. The other two kinds
	// have their own paths and answering them with a package would export a
	// subject's whole record to close a request that asked for something else.
	if request.Kind != dsrKindAccess {
		writeConsentErr(w, r, &ValidationError{
			Field:  fieldKind,
			Reason: "only an access request has a package to download",
		})
		return
	}
	// The same refusal the erasure path gives, for the same reason: subject_ref
	// is free text until somebody resolves it to a contact, and a request naming
	// nobody has nothing to assemble.
	contactID, parseErr := ids.Parse(request.SubjectRef)
	if parseErr != nil {
		writeConsentErr(w, r, &ValidationError{
			Field:  fieldSubjectRef,
			Reason: "an access request must name a contact id before its package can be assembled",
		})
		return
	}
	// A request opened before a merge still names the retired record. The
	// package belongs to the survivor, which carries every record merged into it.
	subject, err := h.store.survivingContact(r.Context(), contactID)
	if err != nil {
		writeConsentErr(w, r, err)
		return
	}
	body, err := h.assembler.AssemblePackage(r.Context(), subject)
	if err != nil {
		writeConsentErr(w, r, err)
		return
	}
	// Served as a download rather than an inline body: this is a file an officer
	// forwards to the subject, and naming it after the request is what ties the
	// copy they sent to the row that recorded it. Through httperr.Download, which
	// is the one spelling of a download's headers.
	httperr.Download{
		ContentType: "application/json",
		Filename:    "subject-access-" + request.ID.String() + ".json",
		Size:        int64(len(body)),
	}.WriteHeaders(w)
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(body); err != nil {
		// The status and headers are already on the wire, so this cannot become
		// an error response. Logged rather than swallowed: a truncated export an
		// officer forwards as complete is the failure worth knowing about.
		slog.ErrorContext(r.Context(), "subject-access package was not fully written",
			"request", request.ID.String(), "error", err)
	}
}
