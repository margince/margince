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

// ListArchivedActivities implements (GET /retention/archive).
func (h Handlers) ListArchivedActivities(w http.ResponseWriter, r *http.Request, params complianceapi.ListArchivedActivitiesParams) {
	f := ArchiveFilter{Before: params.Before, Cursor: params.Cursor, Limit: params.Limit}
	if params.ContactId != nil {
		contact := ids.UUID(*params.ContactId)
		f.ContactID = &contact
	}
	if params.CompanyId != nil {
		company := ids.UUID(*params.CompanyId)
		f.CompanyID = &company
	}
	page, err := h.eraser.ListArchivedActivities(r.Context(), f)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	data := make([]complianceapi.ArchivedActivity, 0, len(page.Records))
	for _, record := range page.Records {
		data = append(data, archivedActivityToWire(record))
	}
	resp := struct {
		Data []complianceapi.ArchivedActivity `json:"data"`
		Page commonapi.PageInfo               `json:"page"`
	}{Data: data, Page: commonapi.PageInfo{HasMore: page.HasMore}}
	if page.NextCursor != "" {
		resp.Page.NextCursor = &page.NextCursor
	}
	httperr.WriteJSON(w, http.StatusOK, resp)
}

// archivedActivityToWire states the party lists always, empty meaning the
// record is linked to no one.
func archivedActivityToWire(record ArchivedActivity) complianceapi.ArchivedActivity {
	out := complianceapi.ArchivedActivity{
		ActivityId:        openapi_types.UUID(record.ActivityID),
		Kind:              record.Kind,
		Subject:           record.Subject,
		OccurredAt:        record.OccurredAt,
		OccurredPrecision: commonapi.OccurredPrecision(record.Precision),
		ArchivedAt:        record.ArchivedAt,
		Contacts:          archivePartiesToWire(record.Contacts),
		Companies:         archivePartiesToWire(record.Companies),
	}
	if record.Kept != "" {
		kept := complianceapi.ArchiveKeptReason(record.Kept)
		out.Kept = &kept
	}
	return out
}

func archivePartiesToWire(parties []ArchiveParty) []complianceapi.ArchivedActivityParty {
	out := make([]complianceapi.ArchivedActivityParty, 0, len(parties))
	for _, party := range parties {
		out = append(out, complianceapi.ArchivedActivityParty{Id: openapi_types.UUID(party.ID), Name: party.Name})
	}
	return out
}

// DeleteArchivedActivities implements (POST /retention/archive/delete).
func (h Handlers) DeleteArchivedActivities(w http.ResponseWriter, r *http.Request, _ complianceapi.DeleteArchivedActivitiesParams) {
	var req complianceapi.ArchiveDeletionRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	activityIDs := make([]ids.UUID, 0, len(req.ActivityIds))
	for _, id := range req.ActivityIds {
		activityIDs = append(activityIDs, ids.UUID(id))
	}
	done, err := h.eraser.DeleteArchivedActivities(r.Context(), activityIDs)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	out := complianceapi.ArchiveDeletionResult{
		Deleted: make([]openapi_types.UUID, 0, len(done.Deleted)),
		Kept:    make([]complianceapi.ArchiveKeptActivity, 0, len(done.Kept)),
		Failed:  make([]openapi_types.UUID, 0, len(done.Failed)),
	}
	for _, id := range done.Failed {
		out.Failed = append(out.Failed, openapi_types.UUID(id))
	}
	for _, id := range done.Deleted {
		out.Deleted = append(out.Deleted, openapi_types.UUID(id))
	}
	for _, kept := range done.Kept {
		out.Kept = append(out.Kept, complianceapi.ArchiveKeptActivity{
			ActivityId: openapi_types.UUID(kept.ActivityID),
			Reason:     complianceapi.ArchiveKeptReason(kept.Reason),
		})
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}
