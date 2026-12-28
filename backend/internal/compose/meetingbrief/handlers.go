// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

// The HTTP transport for the pre-meeting brief. Wire concerns only: bind the
// path id, refuse the mode this read cannot honestly serve, and hand the result
// to the sentinel error mapping.

import (
	"net/http"

	"github.com/margince/margince/backend/internal/compose/modelfailure"
	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Handlers shadows the generated meeting-brief stub.
type Handlers struct {
	svc *Service
}

// NewHandlers binds the transport to a ready service.
func NewHandlers(svc *Service) Handlers {
	return Handlers{svc: svc}
}

// GetMeetingBrief implements GET /activities/{id}/meeting-brief.
func (h Handlers) GetMeetingBrief(w http.ResponseWriter, r *http.Request, id commonapi.Id, params activitiesapi.GetMeetingBriefParams) {
	var requested *ids.ProjectID
	if params.ProjectId != nil {
		project := ids.From[ids.ProjectKind](ids.UUID(*params.ProjectId))
		requested = &project
	}
	ctx := r.Context()
	if params.WithoutModel != nil && *params.WithoutModel {
		ctx = WithoutModel(ctx)
	}
	brief, err := h.svc.GetScoped(ctx, ids.UUID(id), requested)
	if err != nil {
		modelfailure.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, brief)
}
