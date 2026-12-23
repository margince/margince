// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"encoding/json"
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	voiceapi "github.com/margince/margince/backend/internal/contracts/voice"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/providerwait"
)

// ClearVoiceCorpus implements (DELETE /voice-profiles/{id}/corpus).
func (h Handlers) ClearVoiceCorpus(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ voiceapi.ClearVoiceCorpusParams) {
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	cleared, err := h.voice.ClearCorpus(r.Context(), ids.UUID(id), ifVersion)
	if err != nil {
		writeVoiceErr(w, r, err)
		return
	}
	h.writeVoiceProfile(w, r, http.StatusOK, cleared)
}

// CreateVoiceBuild implements (POST /voice-profiles/{id}/builds).
func (h Handlers) CreateVoiceBuild(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ voiceapi.CreateVoiceBuildParams) {
	var req voiceapi.CreateVoiceBuildRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	build, err := h.voice.CreateBuild(r.Context(), ids.UUID(id), CreateVoiceBuildInput{Reason: string(req.Reason)})
	if err != nil {
		writeVoiceErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusAccepted, wireVoiceBuild(build))
}

// GetVoiceBuild implements (GET /voice-profiles/{id}/builds/{buildId}).
func (h Handlers) GetVoiceBuild(w http.ResponseWriter, r *http.Request, id commonapi.Id, buildID openapi_types.UUID) {
	build, err := h.voice.GetBuild(r.Context(), ids.UUID(id), ids.UUID(buildID))
	if err != nil {
		writeVoiceErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wireVoiceBuild(build))
}

// ListVoiceProfileVersions implements (GET /voice-profiles/{id}/versions).
func (h Handlers) ListVoiceProfileVersions(w http.ResponseWriter, r *http.Request, id commonapi.Id, params voiceapi.ListVoiceProfileVersionsParams) {
	page, err := h.voice.ListVersions(r.Context(), ids.UUID(id), params.Cursor, params.Limit)
	if err != nil {
		writeVoiceErr(w, r, err)
		return
	}
	data := make([]voiceapi.VoiceProfileVersion, 0, len(page.Items))
	for _, item := range page.Items {
		wire, err := wireVoiceVersion(item)
		if err != nil {
			writeVoiceErr(w, r, err)
			return
		}
		data = append(data, wire)
	}
	info := commonapi.PageInfo{HasMore: page.HasMore}
	if page.NextCursor != "" {
		info.NextCursor = &page.NextCursor
	}
	httperr.WriteJSON(w, http.StatusOK, struct {
		Data []voiceapi.VoiceProfileVersion `json:"data"`
		Page commonapi.PageInfo             `json:"page"`
	}{Data: data, Page: info})
}

// ApplyVoiceProfileVersion implements (POST /voice-profiles/{id}/versions/{profileVersion}/apply).
func (h Handlers) ApplyVoiceProfileVersion(w http.ResponseWriter, r *http.Request, id commonapi.Id, profileVersion commonapi.VoiceProfileVersionNumber, _ voiceapi.ApplyVoiceProfileVersionParams) {
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	version, err := h.voice.ApplyVersion(r.Context(), ids.UUID(id), profileVersion, ifVersion)
	h.writeVoiceVersion(w, r, version, err)
}

// RejectVoiceProfileVersion implements (POST /voice-profiles/{id}/versions/{profileVersion}/reject).
func (h Handlers) RejectVoiceProfileVersion(w http.ResponseWriter, r *http.Request, id commonapi.Id, profileVersion commonapi.VoiceProfileVersionNumber, _ voiceapi.RejectVoiceProfileVersionParams) {
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	version, err := h.voice.RejectVersion(r.Context(), ids.UUID(id), profileVersion, ifVersion)
	h.writeVoiceVersion(w, r, version, err)
}

// RollbackVoiceProfileVersion implements (POST /voice-profiles/{id}/versions/{profileVersion}/rollback).
func (h Handlers) RollbackVoiceProfileVersion(w http.ResponseWriter, r *http.Request, id commonapi.Id, profileVersion commonapi.VoiceProfileVersionNumber, _ voiceapi.RollbackVoiceProfileVersionParams) {
	version, err := h.voice.RollbackVersion(r.Context(), ids.UUID(id), profileVersion)
	if err != nil {
		writeVoiceErr(w, r, err)
		return
	}
	wire, err := wireVoiceVersion(version)
	if err != nil {
		writeVoiceErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusCreated, wire)
}

// ListVoiceProfileDeltas implements (GET /voice-profiles/{id}/deltas).
func (h Handlers) ListVoiceProfileDeltas(w http.ResponseWriter, r *http.Request, id commonapi.Id, params voiceapi.ListVoiceProfileDeltasParams) {
	page, err := h.voice.ListDeltas(r.Context(), ids.UUID(id), params.Cursor, params.Limit)
	if err != nil {
		writeVoiceErr(w, r, err)
		return
	}
	data := make([]voiceapi.VoiceProfileDelta, 0, len(page.Items))
	for _, item := range page.Items {
		data = append(data, wireVoiceDelta(item))
	}
	info := commonapi.PageInfo{HasMore: page.HasMore}
	if page.NextCursor != "" {
		info.NextCursor = &page.NextCursor
	}
	httperr.WriteJSON(w, http.StatusOK, struct {
		Data []voiceapi.VoiceProfileDelta `json:"data"`
		Page commonapi.PageInfo           `json:"page"`
	}{Data: data, Page: info})
}

// GetVoiceLearningSummary implements (GET /voice-profiles/{id}/learning-summary).
func (h Handlers) GetVoiceLearningSummary(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	summary, err := h.voice.LearningSummary(r.Context(), ids.UUID(id))
	if err != nil {
		writeVoiceErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wireLearningSummary(summary))
}

// RejectVoiceDraft implements (POST /voice-profiles/{id}/learning/drafts/reject).
func (h Handlers) RejectVoiceDraft(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ voiceapi.RejectVoiceDraftParams) {
	var req voiceapi.RejectVoiceDraftRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	summary, err := h.voice.RejectDraft(r.Context(), ids.UUID(id), req.DraftRef)
	if err != nil {
		writeVoiceErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wireLearningSummary(summary))
}

func (h Handlers) writeVoiceVersion(w http.ResponseWriter, r *http.Request, version VoiceProfileVersion, err error) {
	if err != nil {
		writeVoiceErr(w, r, err)
		return
	}
	wire, err := wireVoiceVersion(version)
	if err != nil {
		writeVoiceErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wire)
}

func wireVoiceBuild(build VoiceBuild) voiceapi.VoiceBuild {
	var stage *voiceapi.VoiceBuildStage
	if build.Stage != nil {
		value := voiceapi.VoiceBuildStage(*build.Stage)
		stage = &value
	}
	var statusCode *voiceapi.VoiceBuildStatusCode
	if build.StatusCode != nil {
		value := voiceapi.VoiceBuildStatusCode(*build.StatusCode)
		statusCode = &value
	}
	return voiceapi.VoiceBuild{
		Id: openapi_types.UUID(build.ID), ProfileId: openapi_types.UUID(build.ProfileID),
		Reason: voiceapi.VoiceBuildReason(build.Reason), Status: voiceapi.VoiceBuildStatus(build.Status),
		Stage: stage, SourceHash: build.SourceHash, SourceCount: build.SourceCount,
		ResultVersion:   build.ResultVersion,
		CandidateAction: voiceapi.VoiceBuildCandidateAction(build.CandidateAction),
		StatusCode:      statusCode, StatusDetail: build.StatusDetail, NextAttemptAt: build.NextAttemptAt,
		DeferralReason: providerwait.Reason(build.Status, build.StatusCode, build.StatusDetail),
		Version:        int(build.Version), CreatedAt: build.CreatedAt, StartedAt: build.StartedAt,
		CompletedAt: build.CompletedAt, UpdatedAt: build.UpdatedAt,
		ArchivedAt: build.ArchivedAt,
	}
}

func wireVoiceVersion(version VoiceProfileVersion) (voiceapi.VoiceProfileVersion, error) {
	raw, err := json.Marshal(version.Evaluation)
	if err != nil {
		return voiceapi.VoiceProfileVersion{}, err
	}
	var evaluation voiceapi.VoiceProfileEvaluation
	if err := json.Unmarshal(raw, &evaluation); err != nil {
		return voiceapi.VoiceProfileVersion{}, err
	}
	return voiceapi.VoiceProfileVersion{
		Id: openapi_types.UUID(version.ID), ProfileId: openapi_types.UUID(version.ProfileID),
		ProfileVersion: version.ProfileVersion, Status: voiceapi.VoiceProfileVersionStatus(version.Status),
		VoiceProfileMd: version.VoiceProfileMD, ProfileJson: version.ProfileJSON, StatsJson: version.StatsJSON,
		SourceHash: version.SourceHash, SourceCount: version.SourceCount,
		Reason: voiceapi.VoiceProfileVersionReason(version.Reason), PredecessorVersion: version.PredecessorVersion,
		ModelProvider: version.ModelProvider, ModelName: version.ModelName, BuilderVersion: version.BuilderVersion,
		ActivationPolicyVersion: version.ActivationPolicyVersion, Evaluation: evaluation,
		ReviewReasons: version.ReviewReasons, Source: version.Source, CapturedBy: &version.CapturedBy,
		Version: int(version.Version), CreatedAt: version.CreatedAt,
		UpdatedAt: version.UpdatedAt, ArchivedAt: version.ArchivedAt,
		ActivatedAt: version.ActivatedAt,
	}, nil
}

func wireVoiceDelta(delta VoiceProfileDelta) voiceapi.VoiceProfileDelta {
	return voiceapi.VoiceProfileDelta{
		Id: openapi_types.UUID(delta.ID), ProfileId: openapi_types.UUID(delta.ProfileID),
		FromVersion: delta.FromVersion, ToVersion: delta.ToVersion,
		Classification:    voiceapi.VoiceProfileDeltaClassification(delta.Classification),
		ActivationOutcome: voiceapi.VoiceProfileDeltaActivationOutcome(delta.ActivationOutcome),
		WordsAdded:        delta.WordsAdded, SourcesAdded: delta.SourcesAdded, SourcesExcluded: delta.SourcesExcluded,
		IdentityWordJaccard: float64To32(delta.IdentityWordJaccard),
		SignatureSetJaccard: float64To32(delta.SignatureSetJaccard),
		AvoidRulesAdded:     delta.AvoidRulesAdded, AvoidRulesRemoved: delta.AvoidRulesRemoved,
		RegisterRulesRemoved: delta.RegisterRulesRemoved, CreatedAt: delta.CreatedAt,
		UpdatedAt: delta.UpdatedAt, ArchivedAt: delta.ArchivedAt,
	}
}

func float64To32(value *float64) *float32 {
	if value == nil {
		return nil
	}
	converted := float32(*value)
	return &converted
}

// wireLearningSummary serves no transformations: nothing extracts an edit
// pattern from a sent draft, so there is none to report.
func wireLearningSummary(summary VoiceLearningSummary) voiceapi.VoiceLearningSummary {
	return voiceapi.VoiceLearningSummary{
		Drafted: summary.Drafted, Accepted: summary.Accepted, EditedSent: summary.EditedSent,
		Rejected: summary.Rejected, QualifyingSourceCount: summary.QualifyingSourceCount,
		QualifyingWords: summary.QualifyingWords, Transformations: []voiceapi.VoiceLearningTransformation{},
	}
}
