// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package reporting

import (
	"net/http"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// CreateReportingReport decodes a definition before the service records its first revision.
func (h Handlers) CreateReportingReport(w http.ResponseWriter, r *http.Request, _ reportsapi.CreateReportingReportParams) {
	var body reportsapi.ReportingReportInput
	if !httperr.Decode(w, r, &body) {
		return
	}
	out, err := h.service.CreateReport(r.Context(), body)
	created(w, r, out, err)
}

// UpdateReportingReport requires the last observed version to prevent lost edits.
func (h Handlers) UpdateReportingReport(w http.ResponseWriter, r *http.Request, id commonapi.Id, params reportsapi.UpdateReportingReportParams) {
	var body reportsapi.ReportingReportInput
	if !httperr.Decode(w, r, &body) {
		return
	}
	version, ok := requiredVersion(w, r)
	if !ok {
		return
	}
	out, err := h.service.UpdateReport(r.Context(), ids.UUID(id), version, body)
	respond(w, r, out, err)
}

// CreateReportingTarget records an explicit scoped target through the service.
func (h Handlers) CreateReportingTarget(w http.ResponseWriter, r *http.Request) {
	var body reportsapi.ReportingTargetInput
	if !httperr.Decode(w, r, &body) {
		return
	}
	out, err := h.service.CreateTarget(r.Context(), body)
	created(w, r, out, err)
}

// UpdateReportingTarget requires the previous version for a reasoned target correction.
func (h Handlers) UpdateReportingTarget(w http.ResponseWriter, r *http.Request, id commonapi.Id, params reportsapi.UpdateReportingTargetParams) {
	var body reportsapi.ReportingTargetInput
	if !httperr.Decode(w, r, &body) {
		return
	}
	version, ok := requiredVersion(w, r)
	if !ok {
		return
	}
	out, err := h.service.UpdateTarget(r.Context(), ids.UUID(id), version, body)
	respond(w, r, out, err)
}

// PublishReportingFramework requires the current version before appending a stage framework.
func (h Handlers) PublishReportingFramework(w http.ResponseWriter, r *http.Request, params reportsapi.PublishReportingFrameworkParams) {
	var body commonapi.ReportingFrameworkInput
	if !httperr.Decode(w, r, &body) {
		return
	}
	version, ok := frameworkVersion(w, r)
	if !ok {
		return
	}
	out, err := h.service.PublishFramework(r.Context(), version, body)
	respond(w, r, out, err)
}

// CreateReportingSchedule binds a recurring capture to a saved report.
func (h Handlers) CreateReportingSchedule(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var body reportsapi.ReportingScheduleInput
	if !httperr.Decode(w, r, &body) {
		return
	}
	out, err := h.service.CreateSchedule(r.Context(), ids.UUID(id), body)
	created(w, r, out, err)
}

// UpdateReportingSchedule requires a version before changing publication timing.
func (h Handlers) UpdateReportingSchedule(w http.ResponseWriter, r *http.Request, id commonapi.Id, params reportsapi.UpdateReportingScheduleParams) {
	var body reportsapi.ReportingScheduleInput
	if !httperr.Decode(w, r, &body) {
		return
	}
	version, ok := requiredVersion(w, r)
	if !ok {
		return
	}
	out, err := h.service.UpdateSchedule(r.Context(), ids.UUID(id), version, body)
	respond(w, r, out, err)
}

// FreezeReportingEdition passes idempotency intent into the shared publication service.
func (h Handlers) FreezeReportingEdition(w http.ResponseWriter, r *http.Request, id commonapi.Id, params reportsapi.FreezeReportingEditionParams) {
	out, err := h.service.Freeze(r.Context(), ids.UUID(id), 0, params.IdempotencyKey)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	w.Header().Set("Location", "/v1/analytics/executions/"+out.Id.String())
	httperr.WriteJSON(w, http.StatusAccepted, out)
}

// PauseReportingSchedules pauses future captures without deleting history.
func (h Handlers) PauseReportingSchedules(w http.ResponseWriter, r *http.Request) {
	count, err := h.service.PauseAll(r.Context())
	respond(w, r, count, err)
}

// SaveReportingReportDraft stores the editor's next revision without publishing it.
func (h Handlers) SaveReportingReportDraft(w http.ResponseWriter, r *http.Request, id commonapi.Id, params reportsapi.SaveReportingReportDraftParams) {
	var body reportsapi.ReportingReportDraftInput
	if !httperr.Decode(w, r, &body) {
		return
	}
	version, ok := requiredVersion(w, r)
	if !ok {
		return
	}
	out, err := h.service.SaveReportDraft(r.Context(), ids.UUID(id), version, body)
	respond(w, r, out, err)
}

// DiscardReportingReportDraft drops the draft and keeps the published revision.
func (h Handlers) DiscardReportingReportDraft(w http.ResponseWriter, r *http.Request, id commonapi.Id, params reportsapi.DiscardReportingReportDraftParams) {
	version, ok := requiredVersion(w, r)
	if !ok {
		return
	}
	out, err := h.service.DiscardReportDraft(r.Context(), ids.UUID(id), version)
	respond(w, r, out, err)
}

// PublishReportingReportDraft makes the draft what every reader sees.
func (h Handlers) PublishReportingReportDraft(w http.ResponseWriter, r *http.Request, id commonapi.Id, params reportsapi.PublishReportingReportDraftParams) {
	version, ok := requiredVersion(w, r)
	if !ok {
		return
	}
	out, err := h.service.PublishReportDraft(r.Context(), ids.UUID(id), version)
	respond(w, r, out, err)
}

// ListReportingReportRevisions lists the revisions to an editor of the report.
func (h Handlers) ListReportingReportRevisions(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	out, err := h.service.ListReportRevisions(r.Context(), ids.UUID(id))
	respond(w, r, out, err)
}

// RestoreReportingReportRevision publishes a copy of an earlier revision.
func (h Handlers) RestoreReportingReportRevision(w http.ResponseWriter, r *http.Request, id commonapi.Id, revision int64, params reportsapi.RestoreReportingReportRevisionParams) {
	version, ok := requiredVersion(w, r)
	if !ok {
		return
	}
	out, err := h.service.RestoreReportRevision(r.Context(), ids.UUID(id), version, revision)
	respond(w, r, out, err)
}
