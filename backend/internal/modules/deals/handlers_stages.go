// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"net/http"
	"slices"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	pipelinesapi "github.com/margince/margince/backend/internal/contracts/pipelines"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/platform/labeltranslation"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// UpdatePipeline implements PATCH /pipelines/{id}.
func (h Handlers) UpdatePipeline(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ pipelinesapi.UpdatePipelineParams) {
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	var req pipelinesapi.UpdatePipelineRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	pipeline, err := h.store.UpdatePipeline(r.Context(), pathID[ids.PipelineKind](id), UpdatePipelineInput{
		Name: req.Name, IsDefault: req.IsDefault, Position: req.Position, IfVersion: ifVersion,
		BillingAskedFromStageID: idArg[ids.StageKind](req.BillingAskedFromStageId), BillingStageSet: req.BillingAskedFromStageId != nil || slices.Contains(httperr.ClearedFields(r), "billing_asked_from_stage_id"),
		DealNameTemplate: req.DealNameTemplate, DealNameTemplateSet: req.DealNameTemplate != nil || slices.Contains(httperr.ClearedFields(r), dealNameTemplateField),
	})
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, pipeline)
}

// ListStages implements GET /stages.
func (h Handlers) ListStages(w http.ResponseWriter, r *http.Request, params pipelinesapi.ListStagesParams) {
	pipelineID := idArg[ids.PipelineKind](params.PipelineId)
	archived := storekit.LiveOnly
	if params.IncludeArchived != nil && *params.IncludeArchived {
		archived = storekit.IncludeArchived
	}
	stages, err := h.store.ListStages(r.Context(), pipelineID, archived)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	if stages == nil {
		stages = []commonapi.Stage{}
	}
	httperr.WriteJSON(w, http.StatusOK, pipelinesapi.StageListResponse{Data: stages, Page: commonapi.PageInfo{}})
}

// CreateStage implements POST /stages.
func (h Handlers) CreateStage(w http.ResponseWriter, r *http.Request, _ pipelinesapi.CreateStageParams) {
	var req pipelinesapi.CreateStageRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	in, err := stageCreateInput(req)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	stage, err := h.store.CreateStage(r.Context(), in)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusCreated, stage)
}

// GetStage implements GET /stages/{id}.
func (h Handlers) GetStage(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	stage, err := h.store.GetStage(r.Context(), pathID[ids.StageKind](id))
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, stage)
}

// UpdateStage implements PATCH /stages/{id}.
func (h Handlers) UpdateStage(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ pipelinesapi.UpdateStageParams) {
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	var req pipelinesapi.UpdateStageRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	in := UpdateStageInput{
		Name:           req.Name,
		Position:       req.Position,
		WinProbability: req.WinProbability,
		IfVersion:      ifVersion,
	}
	if req.NameTranslations != nil {
		in.NameTranslations = labeltranslation.FromWire(req.NameTranslations)
	}
	if req.Semantic != nil {
		semantic := string(*req.Semantic)
		in.Semantic = &semantic
	}
	stage, err := h.store.UpdateStage(r.Context(), pathID[ids.StageKind](id), in)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, stage)
}

// ArchiveStage removes a stage from its pipeline. Both refusals carry
// their own verdict — StageOccupiedError and TerminalStageError are
// MessageFaults — so nothing is mapped by hand here: the sentinel choke
// point renders them, and the datasource seam reads the same verdict.
func (h Handlers) ArchiveStage(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ pipelinesapi.ArchiveStageParams) {
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	if err := h.store.ArchiveStage(r.Context(), pathID[ids.StageKind](id), ifVersion); err != nil {
		writeStoreErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ArchivePipeline retires a pipeline. The single refusal — the default cannot
// be retired while it is the default — carries its own verdict as a
// values.ParseError, so nothing is mapped by hand here.
func (h Handlers) ArchivePipeline(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ pipelinesapi.ArchivePipelineParams) {
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	if err := h.store.ArchivePipeline(r.Context(), pathID[ids.PipelineKind](id), ifVersion); err != nil {
		writeStoreErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// RestorePipeline puts a retired pipeline back in use, and answers the
// pipeline so a caller sees the state it is in rather than having to re-read.
func (h Handlers) RestorePipeline(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	pipeline, err := h.store.RestorePipeline(r.Context(), pathID[ids.PipelineKind](id))
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, pipeline)
}
