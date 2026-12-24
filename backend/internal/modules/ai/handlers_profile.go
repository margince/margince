// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"net/http"
	"slices"

	aiapi "github.com/margince/margince/backend/internal/contracts/ai"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// PublicProfile is the deliberately small pre-auth view of the process's AI
// posture. It describes the bound configuration, never provider health.
type PublicProfile struct {
	State            aiapi.AssistantProfileState
	InferenceMode    aiapi.AssistantProfileInferenceMode
	Providers        []aiapi.AssistantProfileProviders
	ConfiguredModels []aiapi.AssistantConfiguredModel
}

// NewPublicProfile derives the anonymous view from the same validated routing
// config the process used to construct its model path. Fake is a development
// mechanism, not a provider identity, so it never crosses this boundary.
func NewPublicProfile(runtimeState string, cfg RoutingConfig) PublicProfile {
	switch runtimeState {
	case "fake":
		return PublicProfile{
			State:            aiapi.AssistantProfileStateDevelopment,
			InferenceMode:    aiapi.AssistantProfileInferenceModeDevelopment,
			Providers:        []aiapi.AssistantProfileProviders{},
			ConfiguredModels: []aiapi.AssistantConfiguredModel{},
		}
	case "configured":
		providers := publicProviders(cfg)
		return PublicProfile{
			State:            aiapi.AssistantProfileStateConfigured,
			InferenceMode:    publicInferenceMode(providers),
			Providers:        providers,
			ConfiguredModels: publicConfiguredModels(cfg),
		}
	default:
		return PublicProfile{
			State:            aiapi.AssistantProfileStateUnconfigured,
			InferenceMode:    aiapi.AssistantProfileInferenceModeNone,
			Providers:        []aiapi.AssistantProfileProviders{},
			ConfiguredModels: []aiapi.AssistantConfiguredModel{},
		}
	}
}

func publicConfiguredModels(cfg RoutingConfig) []aiapi.AssistantConfiguredModel {
	tiers := make([]Tier, 0, len(cfg.Tiers))
	for tier := range cfg.Tiers {
		tiers = append(tiers, tier)
	}
	slices.Sort(tiers)
	models := make([]aiapi.AssistantConfiguredModel, 0, len(tiers))
	for _, tier := range tiers {
		binding := cfg.Tiers[tier]
		provider, ok := publicProvider(binding.Provider)
		if !ok {
			continue
		}
		modelID := binding.Model
		if fallback := providerDefaultModel(binding.Provider); fallback != "" {
			modelID = defaulted(modelID, fallback)
		}
		models = append(models, aiapi.AssistantConfiguredModel{
			Tier:     aiapi.AssistantConfiguredModelTier(tier),
			Provider: aiapi.AssistantConfiguredModelProvider(provider),
			Model:    modelID,
		})
	}
	return models
}

func publicProviders(cfg RoutingConfig) []aiapi.AssistantProfileProviders {
	set := make(map[aiapi.AssistantProfileProviders]struct{}, len(cfg.Tiers)+1)
	for _, binding := range cfg.Tiers {
		if provider, ok := publicProvider(binding.Provider); ok {
			set[provider] = struct{}{}
		}
	}
	if provider, ok := publicProvider(cfg.Embeddings.Provider); ok {
		set[provider] = struct{}{}
	}
	providers := make([]aiapi.AssistantProfileProviders, 0, len(set))
	for provider := range set {
		providers = append(providers, provider)
	}
	slices.Sort(providers)
	return providers
}

func publicProvider(provider string) (aiapi.AssistantProfileProviders, bool) {
	d, ok := providerByName(provider)
	if !ok || !d.public {
		return "", false
	}
	return aiapi.AssistantProfileProviders(d.name), true
}

func publicInferenceMode(providers []aiapi.AssistantProfileProviders) aiapi.AssistantProfileInferenceMode {
	if len(providers) == 0 {
		return aiapi.AssistantProfileInferenceModeDevelopment
	}
	local, cloud := false, false
	for _, provider := range providers {
		if ProviderIsLocal(string(provider)) {
			local = true
		} else {
			cloud = true
		}
	}
	switch {
	case local && cloud:
		return aiapi.AssistantProfileInferenceModeHybrid
	case local:
		return aiapi.AssistantProfileInferenceModeLocal
	default:
		return aiapi.AssistantProfileInferenceModeCloud
	}
}

// WithPublicProfile binds the view to the transport surface. It is read per
// request, so a rebind reaches it.
func (h Handlers) WithPublicProfile(profile func() PublicProfile) Handlers {
	h.publicProfile = profile
	return h
}

// GetAssistantProfile implements (GET /assistant/profile).
func (h Handlers) GetAssistantProfile(w http.ResponseWriter, _ *http.Request) {
	profile := h.publicProfile()
	httperr.WriteJSON(w, http.StatusOK, aiapi.AssistantProfile{
		Name: aiapi.AssistantProfileNameMargince, Kind: aiapi.AssistantProfileKindAi,
		State: profile.State, InferenceMode: profile.InferenceMode,
		Providers: profile.Providers,
	})
}

// GetAiProfile implements (GET /ai/profile). The detailed deployment posture
// shares the operational-config grant used by AI calls and usage; the public
// assistant profile remains the deliberately smaller anonymous surface.
func (h Handlers) GetAiProfile(w http.ResponseWriter, r *http.Request) {
	if err := auth.Require(r.Context(), "automation", principal.ActionUpdate); err != nil {
		httperr.Write(w, r, err)
		return
	}
	profile := h.publicProfile()
	httperr.WriteJSON(w, http.StatusOK, aiapi.AiProfile{
		Name: aiapi.AiProfileNameMargince, Kind: aiapi.AiProfileKindAi,
		State:            aiapi.AiProfileState(profile.State),
		InferenceMode:    aiapi.AiProfileInferenceMode(profile.InferenceMode),
		Providers:        makeAiProfileProviders(profile.Providers),
		ConfiguredModels: profile.ConfiguredModels,
	})
}

func makeAiProfileProviders(in []aiapi.AssistantProfileProviders) []aiapi.AiProfileProviders {
	out := make([]aiapi.AiProfileProviders, len(in))
	for i, provider := range in {
		out[i] = aiapi.AiProfileProviders(provider)
	}
	return out
}
