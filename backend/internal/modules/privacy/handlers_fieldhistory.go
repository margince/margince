// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package privacy

import (
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	complianceapi "github.com/margince/margince/backend/internal/contracts/compliance"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// GetFieldHistory implements (GET /field-history).
func (h Handlers) GetFieldHistory(w http.ResponseWriter, r *http.Request, params complianceapi.GetFieldHistoryParams) {
	f := FieldHistoryFilter{
		EntityType: string(params.EntityType),
		EntityID:   ids.UUID(params.EntityId),
		Field:      params.Field,
		Cursor:     params.Cursor,
		Limit:      params.Limit,
	}
	if params.ActorType != nil {
		at := string(*params.ActorType)
		f.ActorType = &at
	}

	page, err := ListFieldHistory(r.Context(), h.db, f)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}

	auditIDs := make([]ids.UUID, 0, len(page.Entries))
	for _, e := range page.Entries {
		auditIDs = append(auditIDs, e.ID)
	}
	answers := h.undoabilityFor(r.Context(), f.EntityType, ids.UUID(params.EntityId), auditIDs)
	data := make([]complianceapi.FieldHistoryEntry, 0, len(page.Entries))
	for _, e := range page.Entries {
		wire := fieldHistoryEntryToWire(e)
		answer, judged := answers[e.ID]
		wire.Undoable = undoabilityToWire(answer, judged)
		data = append(data, wire)
	}
	resp := complianceapi.FieldHistoryListResponse{
		Data: data,
		Page: commonapi.PageInfo{HasMore: page.HasMore},
	}
	if page.NextCursor != "" {
		resp.Page.NextCursor = &page.NextCursor
	}
	httperr.WriteJSON(w, http.StatusOK, resp)
}

// fieldHistoryEntryToWire mirrors auditEntryToWire's conversion style: uuid
// ids pass through openapi_types.UUID, a nullable uuid only sets the
// pointer when present, and the jsonb-shaped evidence stays absent (never
// an empty object) when the store recorded none.
func fieldHistoryEntryToWire(e FieldHistoryEntry) complianceapi.FieldHistoryEntry {
	out := complianceapi.FieldHistoryEntry{
		Id:         openapi_types.UUID(e.ID),
		EntityType: complianceapi.FieldHistoryEntryEntityType(e.EntityType),
		EntityId:   openapi_types.UUID(e.EntityID),
		Field:      e.Field,
		OldValue:   e.OldValue,
		NewValue:   e.NewValue,
		ChangedAt:  e.ChangedAt,
		ActorType:  complianceapi.FieldHistoryEntryActorType(e.ActorType),
		ActorId:    e.ActorID,
		// Nil passes through as nil rather than as an empty string: a member
		// who is gone has no name, and "" would render as one that is blank
		// instead of one that is absent.
		ActorName:      e.ActorName,
		OnBehalfOfName: e.OnBehalfOfName,
		AgentClient:    e.AgentClient,
	}
	if e.PassportID != nil {
		id := openapi_types.UUID(*e.PassportID)
		out.PassportId = &id
	}
	if e.UndidAuditLogID != nil {
		undid := openapi_types.UUID(*e.UndidAuditLogID)
		out.UndidAuditLogId = &undid
	}
	if e.Evidence != nil {
		evidence := e.Evidence
		out.Evidence = &evidence
	}
	return out
}
