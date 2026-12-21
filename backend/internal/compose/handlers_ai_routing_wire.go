// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"cmp"
	"encoding/json"
	"net/http"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/platform/httperr"
)

// routingToWire and routingFromWire carry a binding's broker preferences. The
// pointer is the meaning: nil is "the product default" and an empty struct is
// "no preferences", so neither direction may turn one into the other.
//
// Both go through JSON because the contract type IS OpenRouter's request
// shape, whose sort and thresholds are each a string-or-object union.
func routingToWire(r *ai.OpenRouterRouting) (*crmcontracts.AiOpenRouterRouting, error) {
	if r == nil {
		return nil, nil //nolint:nilnil // nil is "the product default", a value
	}
	raw, err := r.RequestJSON()
	if err != nil {
		return nil, err
	}
	var out crmcontracts.AiOpenRouterRouting
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// routingFromWire reads the routing value at path. raw is the value exactly as
// the client sent it, so a key the contract type would drop is refused by its
// path; without it the decoded contract value is read.
func routingFromWire(path string, r *crmcontracts.AiOpenRouterRouting, raw json.RawMessage) (*ai.OpenRouterRouting, error) {
	if r == nil {
		return nil, nil //nolint:nilnil // nil is "the product default", a value
	}
	if raw == nil {
		var err error
		if raw, err = json.Marshal(r); err != nil {
			return nil, err
		}
	}
	return ai.DecodeRouting(path, raw)
}

// sentRouting is each lane's routing value as the client wrote it, keyed by
// its path in the document, read from the body Decode kept.
func sentRouting(r *http.Request) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	if raw, ok := httperr.PresentField(r, "tiers"); ok {
		var tiers map[string]struct {
			Routing json.RawMessage `json:"routing"`
		}
		if json.Unmarshal(raw, &tiers) == nil {
			for name, tier := range tiers {
				if tier.Routing != nil {
					out[ai.TierRoutingPath(ai.Tier(name))] = tier.Routing
				}
			}
		}
	}
	if raw, ok := httperr.PresentField(r, "embeddings"); ok {
		var lane struct {
			Routing json.RawMessage `json:"routing"`
		}
		if json.Unmarshal(raw, &lane) == nil && lane.Routing != nil {
			out[ai.EmbeddingsRoutingPath] = lane.Routing
		}
	}
	return out
}

// decisionsToWire and decisionsFromWire carry a decision lane. The pointer is
// the meaning, as with routing: nil is "no decision model". Its tasks then go
// to their LLM ladders, so neither direction may invent a lane.
func decisionsToWire(d *ai.DecisionsConfig, host func(provider string) string) *crmcontracts.AiDecisionsBinding {
	if d == nil {
		return nil
	}
	return &crmcontracts.AiDecisionsBinding{Provider: d.Provider, Model: d.Model, BaseUrl: optionalString(cmp.Or(d.BaseURL, host(d.Provider)))}
}

func decisionsFromWire(d *crmcontracts.AiDecisionsBinding) *ai.DecisionsConfig {
	if d == nil {
		return nil
	}
	out := &ai.DecisionsConfig{Provider: d.Provider, Model: d.Model}
	if d.BaseUrl != nil {
		out.BaseURL = *d.BaseUrl
	}
	return out
}

// taskDecisionsToWire and taskDecisionsFromWire carry the tier each task's
// decision is asked on; nil in either direction is "every task on its contract tier".
func taskDecisionsToWire(tiers map[ai.Task]ai.DecisionTier) *map[string]string {
	if len(tiers) == 0 {
		return nil
	}
	out := make(map[string]string, len(tiers))
	for task, tier := range tiers {
		out[string(task)] = string(tier)
	}
	return &out
}

func taskDecisionsFromWire(tiers *map[string]string) map[ai.Task]ai.DecisionTier {
	if tiers == nil || len(*tiers) == 0 {
		return nil
	}
	out := make(map[ai.Task]ai.DecisionTier, len(*tiers))
	for task, tier := range *tiers {
		out[ai.Task(task)] = ai.DecisionTier(tier)
	}
	return out
}

// mailReviewToWire and mailReviewFromWire carry mail assessment's review
// model; nil is "no review model", under which mail assessment does not run.
func mailReviewToWire(review *ai.ProviderConfig, host func(provider string) string) *crmcontracts.AiMailReviewBinding {
	if review == nil {
		return nil
	}
	return &crmcontracts.AiMailReviewBinding{
		Provider: review.Provider, Model: review.Model, BaseUrl: optionalString(cmp.Or(review.BaseURL, host(review.Provider))),
	}
}

func mailReviewFromWire(review *crmcontracts.AiMailReviewBinding) *ai.ProviderConfig {
	if review == nil {
		return nil
	}
	out := &ai.ProviderConfig{Provider: review.Provider, Model: review.Model}
	if review.BaseUrl != nil {
		out.BaseURL = *review.BaseUrl
	}
	return out
}
