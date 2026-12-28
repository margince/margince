// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

import (
	"net/http"

	accessapi "github.com/margince/margince/backend/internal/contracts/access"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// ListRecordGrants implements GET /record-grants.
func (h Handlers) ListRecordGrants(w http.ResponseWriter, r *http.Request, params accessapi.ListRecordGrantsParams) {
	in := ListGrantsInput{}
	if params.RecordType != nil {
		v := string(*params.RecordType)
		in.RecordType = &v
	}
	if params.RecordId != nil {
		id := ids.UUID(*params.RecordId)
		in.RecordID = &id
	}
	if params.SubjectType != nil {
		v := string(*params.SubjectType)
		in.SubjectType = &v
	}
	if params.SubjectId != nil {
		id := ids.UUID(*params.SubjectId)
		in.SubjectID = &id
	}
	in.Cursor, in.Limit = params.Cursor, params.Limit
	grants, page, err := h.svc.ListRecordGrants(r.Context(), in)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	data := make([]accessapi.RecordGrant, 0, len(grants))
	for _, g := range grants {
		data = append(data, wireGrant(g))
	}
	wire := commonapi.PageInfo{HasMore: page.HasMore}
	if page.NextCursor != "" {
		wire.NextCursor = &page.NextCursor
	}
	httperr.WriteJSON(w, http.StatusOK, map[string]any{"data": data, "page": wire})
}

// CreateRecordGrant implements POST /record-grants.
func (h Handlers) CreateRecordGrant(w http.ResponseWriter, r *http.Request, _ accessapi.CreateRecordGrantParams) {
	var req accessapi.CreateRecordGrantRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	grant, err := h.svc.CreateRecordGrant(r.Context(), CreateGrantInput{
		RecordType:  string(req.RecordType),
		RecordID:    ids.UUID(req.RecordId),
		SubjectType: string(req.SubjectType),
		SubjectID:   ids.UUID(req.SubjectId),
		Access:      string(req.Access),
		Reason:      req.Reason,
		ExpiresAt:   req.ExpiresAt,
	})
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	out := wireGrant(grant)
	out.LimitedByRole = grant.LimitedByRole
	httperr.WriteJSON(w, http.StatusCreated, out)
}

// RevokeRecordGrant implements DELETE /record-grants/{id}.
func (h Handlers) RevokeRecordGrant(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ accessapi.RevokeRecordGrantParams) {
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	if err := h.svc.RevokeRecordGrant(r.Context(), ids.UUID(id), ifVersion); err != nil {
		httperr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
