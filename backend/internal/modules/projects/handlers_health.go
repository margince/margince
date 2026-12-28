// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package projects

import (
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	projectsapi "github.com/margince/margince/backend/internal/contracts/projects"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// ListProjectHealthAssessments answers a project's judgements, newest first.
func (h Handlers) ListProjectHealthAssessments(
	w http.ResponseWriter, r *http.Request,
	id commonapi.Id, params projectsapi.ListProjectHealthAssessmentsParams,
) {
	out, page, err := h.store.ListHealth(r.Context(), pathID[ids.ProjectKind](id), params.Limit, params.Cursor)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, projectsapi.ProjectHealthAssessmentListResponse{
		Data: out,
		Page: page.PageInfo(),
	})
}

// CreateProjectHealthAssessment records how a project is going.
func (h Handlers) CreateProjectHealthAssessment(
	w http.ResponseWriter, r *http.Request,
	id commonapi.Id, _ projectsapi.CreateProjectHealthAssessmentParams,
) {
	var req projectsapi.CreateProjectHealthAssessmentRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	out, err := h.store.RecordHealth(r.Context(), RecordHealthInput{
		ProjectID:    pathID[ids.ProjectKind](id),
		State:        req.State,
		Note:         req.Note,
		AssessedAt:   req.AssessedAt,
		SourceAuthor: req.SourceAuthor,
	})
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusCreated, out)
}

// CorrectProjectHealthAssessment replaces one reading, keeping when it was
// said. The effective time is not in the request at all: it comes from the row
// being corrected, so a correction cannot quietly move a judgement to another
// day.
func (h Handlers) CorrectProjectHealthAssessment(
	w http.ResponseWriter, r *http.Request,
	id commonapi.Id, assessmentID openapi_types.UUID,
	_ projectsapi.CorrectProjectHealthAssessmentParams,
) {
	var req projectsapi.CreateProjectHealthCorrectionRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	out, err := h.store.CorrectHealth(r.Context(), CorrectHealthInput{
		ProjectID:    pathID[ids.ProjectKind](id),
		AssessmentID: ids.UUID(assessmentID),
		State:        req.State,
		Note:         req.Note,
		SourceAuthor: req.SourceAuthor,
	})
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusCreated, out)
}

// UndoProjectHealthAssessment withdraws a reading the health job wrote. It
// takes no body: what stands afterwards is whatever stood before the AI's
// reading, which the server reads from the history.
func (h Handlers) UndoProjectHealthAssessment(
	w http.ResponseWriter, r *http.Request,
	id commonapi.Id, assessmentID openapi_types.UUID,
	_ projectsapi.UndoProjectHealthAssessmentParams,
) {
	out, err := h.store.UndoAIHealth(r.Context(), pathID[ids.ProjectKind](id), ids.UUID(assessmentID))
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusCreated, out)
}
