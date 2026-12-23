// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

// The voice-profile transport slice (B-E07.4/.5a): compose embeds
// Handlers so the generated stubs are shadowed. The store gates each
// mutation on the `voice_profile` RBAC object and the row-scope clause.

import (
	"context"
	"errors"
	"net/http"
	"strings"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Handlers is the ai module's HTTP surface: the voice-profile slice and
// the AIRT-WIRE-1 usage read (the model runtime itself has no direct
// transport). The BudgetPolicy is compose-injected — the seat-derived
// pool joins identity's tables, which this module never reaches.
type Handlers struct {
	// locks reports the settings a boot source sets on each settings response;
	// nil leaves the field out.
	locks  func(ctx context.Context, surface []config.Any) *[]crmcontracts.SettingLock
	voice  *VoiceStore
	meter  *Meter
	budget BudgetPolicy
	calls  *CallReadStore
	// feedback is the correction ledger: what a human has already decided
	// about a claim the system derives.
	feedback        *FeedbackStore
	capturePayloads bool
	// rates is the ADR-0067 price sheet the usage read prices ai_call
	// against at read time (price-on-read) — same pool, and the same
	// workspace-bound path as every other tenant read.
	rates *RateStore
	// providerKeys is the sealed BYOK credentials. Nil on a role that composed
	// no vault, which is why the routes answer 503 rather than panicking.
	providerKeys *ProviderKeyStore
	// publicProfile is the minimal anonymous login-presence view. NewHandlers
	// starts unconfigured; the API composition root replaces it with a read of
	// the binding the model path serves.
	publicProfile func() PublicProfile
	// priceSync is the engine behind the refresh route and /ai/price-sync. Nil on a
	// role that composed none, which answers 501.
	priceSync *PriceSync
	// providers is the process's record of which providers are answering, the
	// same book the Router reads when it refuses a call.
	providers *providerBook
	// boundModels is what each lane serves now, read on every health request
	// so a rebind moves the rows with it. Nil on a role that resolved no model
	// path, where every attempt stays on its tier.
	boundModels    func() map[Tier][]ModelRef
	boundProviders func() []string
	// ladderOf is the order the router walks a task's rungs in now. Nil on a
	// role that resolved no model path, which reads the contract's order.
	ladderOf func(Task) []Tier
	// routing is the stored routing settings the call flow grades a switched
	// model against. Nil on a role that composed none, where no step is graded.
	routing func(context.Context) (RoutingConfig, error)
	// instructions is each member's own decision instructions for a task.
	instructions *InstructionStore
}

// NewHandlers wires the module's stores onto one pool; budget is the
// compose-injected seat-derived policy the usage read prices against.
// rates is the ADR-0067 price sheet the usage read prices ai_call
// against at read time (price-on-read) — the same pool, and the same
// workspace-bound path as every other tenant read.
func NewHandlers(db *database.DB, budget BudgetPolicy) Handlers {
	return Handlers{
		voice: NewVoiceStore(db), meter: NewMeter(db), budget: budget,
		calls: NewCallReadStore(db), rates: NewRateStore(db),
		feedback:      NewFeedbackStore(db),
		instructions:  NewInstructionStore(db),
		providers:     sharedProviderHealth,
		publicProfile: func() PublicProfile { return NewPublicProfile("unconfigured", RoutingConfig{}) },
	}
}

// ListVoiceProfiles implements (GET /voice-profiles).
func (h Handlers) ListVoiceProfiles(w http.ResponseWriter, r *http.Request) {
	page, err := h.voice.ListProfiles(r.Context(), nil, nil)
	if err != nil {
		writeVoiceErr(w, r, err)
		return
	}
	data := make([]crmcontracts.VoiceProfile, 0, len(page.Items))
	for _, p := range page.Items {
		wire, err := h.wireVoiceProfile(r.Context(), p)
		if err != nil {
			writeVoiceErr(w, r, err)
			return
		}
		data = append(data, wire)
	}
	resp := struct {
		Data []crmcontracts.VoiceProfile `json:"data"`
	}{Data: data}
	httperr.WriteJSON(w, http.StatusOK, resp)
}

// CreateVoiceProfile implements (POST /voice-profiles).
func (h Handlers) CreateVoiceProfile(w http.ResponseWriter, r *http.Request, _ crmcontracts.CreateVoiceProfileParams) {
	var req crmcontracts.CreateVoiceProfileRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	in := CreateVoiceProfileInput{}
	if req.PersonalityMd != nil {
		in.PersonalityMD = *req.PersonalityMd
	}
	created, err := h.voice.CreateProfile(r.Context(), in)
	if err != nil {
		writeVoiceErr(w, r, err)
		return
	}
	h.writeVoiceProfile(w, r, http.StatusCreated, created)
}

// GetVoiceProfile implements (GET /voice-profiles/{id}).
func (h Handlers) GetVoiceProfile(w http.ResponseWriter, r *http.Request, id crmcontracts.Id) {
	p, err := h.voice.GetProfile(r.Context(), ids.UUID(id))
	if err != nil {
		writeVoiceErr(w, r, err)
		return
	}
	h.writeVoiceProfile(w, r, http.StatusOK, p)
}

// UpdateVoiceProfile implements (PATCH /voice-profiles/{id}): the
// human-authored personality_md only, under If-Match.
func (h Handlers) UpdateVoiceProfile(w http.ResponseWriter, r *http.Request, id crmcontracts.Id, _ crmcontracts.UpdateVoiceProfileParams) {
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	var req crmcontracts.UpdateVoiceProfileRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	updated, err := h.voice.UpdateProfile(r.Context(), ids.UUID(id), UpdateVoiceProfileInput{
		PersonalityMD: req.PersonalityMd, AutoLearningEnabled: req.AutoLearningEnabled, IfVersion: ifVersion,
	})
	if err != nil {
		writeVoiceErr(w, r, err)
		return
	}
	h.writeVoiceProfile(w, r, http.StatusOK, updated)
}

// DeleteVoiceProfile implements (DELETE /voice-profiles/{id}): soft archive.
func (h Handlers) DeleteVoiceProfile(w http.ResponseWriter, r *http.Request, id crmcontracts.Id, _ crmcontracts.DeleteVoiceProfileParams) {
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	archived, err := h.voice.ArchiveProfile(r.Context(), ids.UUID(id), ifVersion)
	if err != nil {
		writeVoiceErr(w, r, err)
		return
	}
	h.writeVoiceProfile(w, r, http.StatusOK, archived)
}

// ListVoiceCorpusSources implements (GET /voice-profiles/{id}/sources):
// the manifest + the live word/register meter.
func (h Handlers) ListVoiceCorpusSources(w http.ResponseWriter, r *http.Request, id crmcontracts.Id) {
	sources, summary, err := h.voice.ListSources(r.Context(), ids.UUID(id))
	if err != nil {
		writeVoiceErr(w, r, err)
		return
	}
	data := make([]crmcontracts.VoiceCorpusSource, 0, len(sources))
	for _, src := range sources {
		data = append(data, wireVoiceSource(src))
	}
	httperr.WriteJSON(w, http.StatusOK, struct {
		Data    []crmcontracts.VoiceCorpusSource `json:"data"`
		Summary crmcontracts.VoiceCorpusSummary  `json:"summary"`
		Page    crmcontracts.PageInfo            `json:"page"`
	}{Data: data, Summary: wireCorpusSummary(summary), Page: crmcontracts.PageInfo{HasMore: false}})
}

// LearnVoiceFromSentMail implements (POST /voice-profiles/{id}/sources/sent-mail).
func (h Handlers) LearnVoiceFromSentMail(w http.ResponseWriter, r *http.Request, id crmcontracts.Id, _ crmcontracts.LearnVoiceFromSentMailParams) {
	learned, err := h.voice.LearnFromSentMail(r.Context(), ids.UUID(id))
	if err != nil {
		writeVoiceErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, crmcontracts.VoiceSentMailLearned{
		Read:           learned.Read,
		Added:          learned.Added,
		AlreadyPresent: learned.AlreadyPresent,
		NoOwnWords:     learned.NoOwnWords,
		Summary:        wireCorpusSummary(learned.Summary),
	})
}

// IngestVoiceCorpusSource implements (POST /voice-profiles/{id}/sources).
func (h Handlers) IngestVoiceCorpusSource(w http.ResponseWriter, r *http.Request, id crmcontracts.Id, _ crmcontracts.IngestVoiceCorpusSourceParams) {
	var req crmcontracts.IngestVoiceCorpusSourceRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	// source_ref is required and non-empty on the wire, so it is refused here
	// before the store's content-keyed default can answer for a missing one.
	sourceRef := strings.TrimSpace(req.SourceRef)
	if sourceRef == "" {
		writeVoiceErr(w, r, &CorpusIngestError{Field: voiceKeySourceRef, Reason: voiceValidationNotEmpty})
		return
	}
	in := IngestSourceInput{
		Kind:        string(req.Kind),
		SourceLabel: req.SourceLabel,
		Register:    string(req.Register),
		SourceRef:   sourceRef,
		Format:      string(req.Format),
	}
	if req.Content != nil {
		in.Content = *req.Content
	}
	if req.Weight != nil {
		weight := float64(*req.Weight)
		in.Weight = &weight
	}
	if req.SpeakerLabel != nil {
		in.SpeakerLabel = *req.SpeakerLabel
	}
	in.OccurredAt = req.OccurredAt
	source, summary, stats, err := h.voice.IngestSource(r.Context(), ids.UUID(id), in)
	if err != nil {
		writeVoiceErr(w, r, err)
		return
	}
	wire := wireSourceWithSummary(source, summary)
	wireStats := wireIngestStats(stats)
	wire.IngestStats = &wireStats
	httperr.WriteJSON(w, http.StatusCreated, wire)
}

// PreviewVoiceCorpusSource implements (POST /voice-profiles/{id}/sources/preview):
// the dry-run "who speaks in this file?" answer the speaker question rests
// on — pure inspection, nothing stored.
func (h Handlers) PreviewVoiceCorpusSource(w http.ResponseWriter, r *http.Request, id crmcontracts.Id) {
	var req crmcontracts.VoiceCorpusPreviewRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	content := ""
	if req.Content != nil {
		content = *req.Content
	}
	preview, err := h.voice.PreviewSource(r.Context(), ids.UUID(id), string(req.Format), content)
	if err != nil {
		writeVoiceErr(w, r, err)
		return
	}
	speakers := make([]struct {
		Label string `json:"label"`
		Turns int    `json:"turns" minimum:"0"`
		Words int    `json:"words" minimum:"0"`
	}, 0, len(preview.Speakers))
	for _, speaker := range preview.Speakers {
		speakers = append(speakers, struct {
			Label string `json:"label"`
			Turns int    `json:"turns" minimum:"0"`
			Words int    `json:"words" minimum:"0"`
		}{Label: speaker.Label, Turns: speaker.Turns, Words: speaker.Words})
	}
	httperr.WriteJSON(w, http.StatusOK, crmcontracts.VoiceCorpusPreviewResult{
		DetectedFormat:         crmcontracts.VoiceCorpusPreviewResultDetectedFormat(preview.DetectedFormat),
		TotalWords:             preview.TotalWords,
		Speakers:               speakers,
		UnattributedWords:      preview.UnattributedWords,
		IngestibleAsTranscript: preview.IngestibleAsTranscript,
	})
}

// UpdateVoiceCorpusSource implements (PATCH /voice-profiles/{id}/sources/{sourceId}).
func (h Handlers) UpdateVoiceCorpusSource(w http.ResponseWriter, r *http.Request, id crmcontracts.Id, sourceID openapi_types.UUID, _ crmcontracts.UpdateVoiceCorpusSourceParams) {
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	var req crmcontracts.UpdateVoiceCorpusSourceRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	in := UpdateSourceInput{Included: req.Included, IfVersion: ifVersion}
	if req.Weight != nil {
		weight := float64(*req.Weight)
		in.Weight = &weight
	}
	source, summary, err := h.voice.UpdateSource(r.Context(), ids.UUID(id), ids.UUID(sourceID), in)
	if err != nil {
		writeVoiceErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wireSourceWithSummary(source, summary))
}

// DeleteVoiceCorpusSource implements (DELETE /voice-profiles/{id}/sources/{sourceId}).
func (h Handlers) DeleteVoiceCorpusSource(w http.ResponseWriter, r *http.Request, id crmcontracts.Id, sourceID openapi_types.UUID, _ crmcontracts.DeleteVoiceCorpusSourceParams) {
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	removed, err := h.voice.DeleteSource(r.Context(), ids.UUID(id), ids.UUID(sourceID), ifVersion)
	if err != nil {
		writeVoiceErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wireVoiceSource(removed))
}

func writeVoiceErr(w http.ResponseWriter, r *http.Request, err error) {
	if ingest, ok := errors.AsType[*CorpusIngestError](err); ok {
		code := ingest.Code
		if code == "" {
			code = "invalid"
		}
		httperr.Write(w, r, httperr.Validation(ingest.Field, code, ingest.Reason))
		return
	}
	httperr.Write(w, r, err)
}

func (h Handlers) wireVoiceProfile(ctx context.Context, p VoiceProfile) (crmcontracts.VoiceProfile, error) {
	view, err := h.voice.ProfileView(ctx, p.ID)
	if err != nil {
		return crmcontracts.VoiceProfile{}, err
	}
	summary := view.Summary
	remaining := FirstBuildWordsRemaining(summary.TotalWords)
	version := int(p.Version)
	profileVersion := p.ProfileVersion
	voiceProfileMD := p.VoiceProfileMD
	maturity := crmcontracts.VoiceProfileMaturity(summary.Maturity)
	qualityBand := crmcontracts.VoiceProfileQualityBand(summary.QualityBand)
	wire := crmcontracts.VoiceProfile{
		Id:                       openapi_types.UUID(p.ID),
		Status:                   crmcontracts.VoiceProfileStatus(p.Status),
		VoiceProfileMd:           &voiceProfileMD,
		ProfileVersion:           &profileVersion,
		PersonalityMd:            p.PersonalityMD,
		AutoLearningEnabled:      p.AutoLearningEnabled,
		ActiveSourceHash:         p.ActiveSourceHash,
		CandidateVersion:         view.CandidateVersion,
		FirstBuildWordsRemaining: &remaining,
		LastBuiltAt:              p.LastBuiltAt,
		Maturity:                 &maturity,
		QualityBand:              &qualityBand,
		Source:                   p.Source,
		CapturedBy:               &p.CapturedBy,
		Version:                  version,
		CreatedAt:                p.CreatedAt,
		UpdatedAt:                p.UpdatedAt,
		ArchivedAt:               p.ArchivedAt,
	}
	if view.LatestBuild != nil {
		latest := wireVoiceBuild(*view.LatestBuild)
		wire.LatestBuild = &latest
	}
	if p.OwnerID != nil {
		owner := openapi_types.UUID(p.OwnerID.UUID)
		wire.OwnerId = &owner
	}
	return wire, nil
}

func (h Handlers) writeVoiceProfile(w http.ResponseWriter, r *http.Request, status int, p VoiceProfile) {
	wire, err := h.wireVoiceProfile(r.Context(), p)
	if err != nil {
		writeVoiceErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, status, wire)
}

func wireVoiceSource(s VoiceCorpusSource) crmcontracts.VoiceCorpusSource {
	return crmcontracts.VoiceCorpusSource{
		Id:               openapi_types.UUID(s.ID),
		Kind:             crmcontracts.VoiceCorpusSourceKind(s.Kind),
		Register:         crmcontracts.VoiceCorpusSourceRegister(s.Register),
		Weight:           float32(s.Weight),
		SourceLabel:      s.SourceLabel,
		SourceRef:        s.SourceRef,
		WordCount:        s.WordCount,
		Origin:           crmcontracts.VoiceCorpusSourceOrigin(s.Origin),
		Included:         !s.Excluded,
		ExclusionReason:  s.ExclusionReason,
		ExtractorVersion: s.ExtractorVersion,
		OccurredAt:       s.OccurredAt,
		RetentionUntil:   s.RetentionUntil,
		ContentErasedAt:  s.ContentErasedAt,
		Source:           s.Source,
		CapturedBy:       &s.CapturedBy,
		Version:          int(s.Version),
		CreatedAt:        s.CreatedAt,
		UpdatedAt:        s.UpdatedAt,
		ArchivedAt:       s.ArchivedAt,
	}
}

func wireCorpusSummary(sum CorpusSummary) crmcontracts.VoiceCorpusSummary {
	return crmcontracts.VoiceCorpusSummary{
		TotalWords:    sum.TotalWords,
		TargetWords:   crmcontracts.VoiceCorpusSummaryTargetWords(sum.TargetWords),
		QualityBand:   crmcontracts.VoiceCorpusSummaryQualityBand(sum.QualityBand),
		Maturity:      crmcontracts.VoiceCorpusSummaryMaturity(sum.Maturity),
		RegisterWords: sum.RegisterWords,
		SourceCount:   sum.SourceCount,
	}
}

// sourceWithSummary is the ingest/patch response pair: the touched
// manifest row plus the refreshed meter, so the funnel updates its bar
// without a second round trip.
type sourceWithSummary struct {
	Source      crmcontracts.VoiceCorpusSource  `json:"source"`
	Summary     crmcontracts.VoiceCorpusSummary `json:"summary"`
	IngestStats *crmcontracts.VoiceIngestStats  `json:"ingest_stats,omitempty"`
}

func wireSourceWithSummary(source VoiceCorpusSource, summary CorpusSummary) sourceWithSummary {
	return sourceWithSummary{Source: wireVoiceSource(source), Summary: wireCorpusSummary(summary)}
}

func wireIngestStats(stats CorpusIngestStats) crmcontracts.VoiceIngestStats {
	speakers := stats.SpeakersSeen
	if speakers == nil {
		speakers = []string{}
	}
	return crmcontracts.VoiceIngestStats{
		InputWords:     stats.InputWords,
		KeptWords:      stats.KeptWords,
		KeptTurns:      stats.KeptTurns,
		DiscardedTurns: stats.DiscardedTurns,
		SpeakersSeen:   speakers,
	}
}
