// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"errors"
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// onboardingStateHandlers is the compose-owned orchestration edge: identity
// owns the per-user state row, while contacts owns the anchor whose existence
// decides creator/member routing and whose minimum gates creator advancement.
type onboardingStateHandlers struct {
	state     *identity.OnboardingStore
	company   *contacts.Store
	assistant *onboardingCompanyAssistant
	// proposal serves GET /onboarding/company/proposal — deterministic,
	// so it is wired unconditionally in newServer, not by an AI option.
	proposal *onboardingProposalEngine
}

func (h onboardingStateHandlers) GetOnboardingState(w http.ResponseWriter, r *http.Request, _ identityapi.GetOnboardingStateParams) {
	state, err := h.state.Get(r.Context())
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, onboardingStateResponse(state))
}

func (h onboardingStateHandlers) PutOnboardingState(
	w http.ResponseWriter,
	r *http.Request,
	_ identityapi.PutOnboardingStateParams,
) {
	var req identityapi.PutOnboardingStateRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	// The state is replaced whole, so a null source_mode clears the choice; a
	// body that omits it is a mistake, not a clear.
	if err := httperr.RequireSent(r, "source_mode", "send source_mode: website, manual, or null before one is chosen"); err != nil {
		httperr.Write(w, r, err)
		return
	}
	in := identity.PutOnboardingStateInput{
		ExpectedVersion:  int64(req.ExpectedVersion),
		Step:             string(req.Step),
		CompanyDraft:     onboardingDraftInput(req.CompanyDraft),
		SelectedFactKeys: copyOnboardingFactKeys(req.SelectedFactKeys),
		VoiceSkipped:     req.VoiceSkipped,
		ConnectSkipped:   req.ConnectSkipped,
	}
	if req.SourceMode != nil {
		mode := string(*req.SourceMode)
		in.SourceMode = &mode
	}
	if req.WebsiteUrl != nil {
		website := *req.WebsiteUrl
		in.WebsiteURL = &website
	}
	if req.SiteReadId != nil {
		readID := ids.UUID(*req.SiteReadId)
		in.SiteReadID = &readID
	}

	state, err := h.state.Put(r.Context(), in, h.company.OnboardingCompanyState)
	if err != nil {
		if invalid, ok := errors.AsType[*identity.InvalidOnboardingStateError](err); ok {
			httperr.Write(w, r, httperr.Validation(invalid.Field, "invalid", invalid.Reason))
			return
		}
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, onboardingStateResponse(state))
}

func copyOnboardingFactKeys(keys []string) []string {
	copied := make([]string, len(keys))
	copy(copied, keys)
	return copied
}

func onboardingDraftInput(in commonapi.OnboardingCompanyDraft) identity.OnboardingCompanyDraft {
	return identity.OnboardingCompanyDraft{
		DisplayName: in.DisplayName, OfferSummary: in.OfferSummary, ICP: in.Icp,
		ValueProposition: in.ValueProposition, USP: in.Usp, CustomerPains: in.CustomerPains,
		DesiredOutcomes: in.DesiredOutcomes, BuyingCenter: in.BuyingCenter,
		BuyingIntents: in.BuyingIntents, CommonObjections: in.CommonObjections,
		SalesMotion: in.SalesMotion, LegalName: in.LegalName,
		RegisteredAddress: in.RegisteredAddress, RegisterVAT: in.RegisterVat,
		LegalForm: in.LegalForm, RegisterCourt: in.RegisterCourt, RegisterNumber: in.RegisterNumber,
		Industry: in.Industry, History: in.History,
	}
}

func onboardingStateResponse(state identity.OnboardingState) identityapi.OnboardingState {
	path := identityapi.OnboardingStatePath(state.Path)
	version := int(state.Version)
	createdAt, updatedAt := state.CreatedAt, state.UpdatedAt
	out := identityapi.OnboardingState{
		Path: &path, Step: identityapi.OnboardingStateStep(state.Step),
		CompanyDraft:     onboardingDraftResponse(state.CompanyDraft),
		SelectedFactKeys: copyOnboardingFactKeys(state.SelectedFactKeys),
		VoiceSkipped:     state.VoiceSkipped, ConnectSkipped: state.ConnectSkipped,
		Version: &version, CompletedAt: state.CompletedAt, CreatedAt: &createdAt, UpdatedAt: &updatedAt,
	}
	if state.SourceMode != nil {
		mode := identityapi.OnboardingStateSourceMode(*state.SourceMode)
		out.SourceMode = &mode
	}
	if state.WebsiteURL != nil {
		website := *state.WebsiteURL
		out.WebsiteUrl = &website
	}
	if state.SiteReadID != nil {
		readID := openapi_types.UUID(*state.SiteReadID)
		out.SiteReadId = &readID
	}
	return out
}

func onboardingDraftResponse(in identity.OnboardingCompanyDraft) commonapi.OnboardingCompanyDraft {
	return commonapi.OnboardingCompanyDraft{
		DisplayName: in.DisplayName, OfferSummary: in.OfferSummary, Icp: in.ICP,
		ValueProposition: in.ValueProposition, Usp: in.USP, CustomerPains: in.CustomerPains,
		DesiredOutcomes: in.DesiredOutcomes, BuyingCenter: in.BuyingCenter,
		BuyingIntents: in.BuyingIntents, CommonObjections: in.CommonObjections,
		SalesMotion: in.SalesMotion, LegalName: in.LegalName,
		RegisteredAddress: in.RegisteredAddress, RegisterVat: in.RegisterVAT,
		LegalForm: in.LegalForm, RegisterCourt: in.RegisterCourt, RegisterNumber: in.RegisterNumber,
		Industry: in.Industry, History: in.History,
	}
}
