// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"context"
	"fmt"
	"slices"

	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// ModelRef is a bound (provider, model) pair — the identity a rate is keyed
// on. The cost pre-flight estimator prices an observed served slice against
// one of these.
type ModelRef struct{ Provider, Model string }

// embedInclusiveMeta builds the tier→binding map every Router carries. The
// completion tiers come straight from cfg.Tiers; the embed lane is folded in
// under TierEmbedLane from cfg.Embeddings — it is not a completion tier (it is
// absent from knownTiers/cfg.Tiers), yet its identity must be resolvable so the
// embed trace can stamp its provider/model (Router.Embed) and the cost
// estimator can price embeddings against the model that runs them.
func embedInclusiveMeta(cfg RoutingConfig) map[Tier]routeMeta {
	meta := make(map[Tier]routeMeta, len(cfg.Tiers)+1)
	for tier, binding := range cfg.Tiers {
		meta[tier] = routeMeta{provider: binding.Provider, model: binding.Model, baseURL: binding.BaseURL}
	}
	if cfg.Embeddings.Model != "" {
		meta[TierEmbedLane] = routeMeta{provider: cfg.Embeddings.Provider, model: cfg.Embeddings.Model, baseURL: cfg.Embeddings.BaseURL}
	}
	// The decisions lane likewise, under TierDecideLane, so the decision trace
	// and the rate lookup name the model that answered.
	if cfg.Decisions != nil {
		meta[TierDecideLane] = cfg.Decisions.routeMeta()
	}
	if cfg.PremiumDecisions != nil {
		meta[TierDecidePremiumLane] = cfg.PremiumDecisions.routeMeta()
	}
	return meta
}

// BoundLadder returns task's currently-bound rungs in ladder order, skipping
// any tier the routing config leaves unbound. The result is empty when nothing
// is bound — a caller MUST treat that as "unpriced" and never index [0]
// blindly.
//
// A pre-flight estimate answers "what does the standing configuration charge",
// so this reads the bindings as configured and deliberately does NOT apply the
// transient budget/economy degradation the live router bends an individual
// call through — otherwise the same preview would quote different figures as
// the month's spend drifted across budget bands.
func (r *Router) BoundLadder(task Task) []ModelRef {
	b := r.bindingFor(task)
	tiers, _ := b.ladder(task)
	if task == TaskEmbeddings {
		// Embeddings run the embed lane, which is not a completion tier and so
		// is absent from taskLadders; its binding lives under TierEmbedLane.
		tiers = []Tier{TierEmbedLane}
	}
	ladder := make([]ModelRef, 0, len(tiers))
	for _, tier := range tiers {
		if ref, ok := b.modelForTier(tier); ok {
			ladder = append(ladder, ref)
		}
	}
	return ladder
}

// AttachmentMIMEs reports what a caller may hand task as a document part: the
// media types every bound rung that might SERVE it declares it carries. Empty
// means this task cannot be given a document at all under the standing
// configuration.
//
// ServableTiers and NOT taskLadders, for the reason PromptWindow walks it: this
// is a safety bound on what goes on the wire, so it has to cover every rung the
// call might land on, and the ladder is not that set. document_extract's ladder
// names premium alone while the degrade closure reaches cheap_cloud and
// local_small — so read off the ladder, a caller is told a PDF is fine, the
// month turns, and the document is refused on a rung it never asked about.
func (r *Router) AttachmentMIMEs(task Task) []string {
	return r.bindingFor(task).carriageOver(ServableTiers(task))
}

// AttachmentMIMEsFor is AttachmentMIMEs for a call made under ctx. A call
// pinned to one rung of the task's ladder is served from that rung and the
// rungs it degrades to. So only their carriage bounds it. A pin the ladder
// lacks fails the call in Complete, and is answered here as an unpinned call.
func (r *Router) AttachmentMIMEsFor(ctx context.Context, task Task) []string {
	pin := Tier(tierPinOf(ctx))
	if pin == "" || !slices.Contains(taskLadders[task], pin) {
		return r.AttachmentMIMEs(task)
	}
	return r.bindingFor(task).carriageOver(servableFrom([]Tier{pin}))
}

// carriageOver is the intersection of what every bound tier of tiers declares
// it carries. The budget guardrail can demote a call to a lower rung mid-month.
// A caller that trusted the top rung would then fail on a call it judged safe.
// An unbound tier is skipped, as in BoundLadder: nothing there can serve.
func (b *binding) carriageOver(tiers []Tier) []string {
	var carried []string
	// An explicit flag, not "is carried still nil": a first rung that declares
	// NOTHING is the case the nil test gets wrong. It leaves carried nil, the
	// next rung is then taken as the starting set rather than intersected with
	// an empty one, and the task advertises carriage its leading rung refuses.
	var started bool
	for _, tier := range tiers {
		client, bound := b.clients[tier]
		if !bound {
			continue
		}
		declared := client.Caps().AttachmentMIMEs
		if !started {
			carried, started = declared, true
			continue
		}
		carried = model.IntersectMIMEs(carried, declared)
	}
	return carried
}

// PromptWindow is the largest prompt a caller may assemble for task, in tokens,
// or 0 when no rung this task might land on declares a limit worth planning
// around.
//
// The MINIMUM over the bound ladder, not the leading rung's, and for the reason
// AttachmentMIMEs takes the intersection: a call walks its ladder, the budget
// guardrail can demote it to a lower rung mid-month, and a caller that sized a
// prompt against the top rung would be right until the month it was not — and
// would then overflow on the one call it had already decided was safe.
//
// A rung declaring 0 contributes NOTHING rather than forcing the answer to
// zero. Zero means "no limit worth planning around", so a cloud rung sitting
// beside a local one must not erase the local rung's real constraint; a ladder
// where every rung says 0 still answers 0, which is the right answer.
//
// It walks ServableTiers and NOT taskLadders, which is what separates it and
// AttachmentMIMEs from BoundLadder. BoundLadder prices the standing
// configuration, a question about how the installation is configured. These two
// are safety bounds on what actually goes on the wire, so they have to cover
// every rung the call might land on, and the ladder is not that set: the budget
// guardrail degrades cheap_cloud to local_small, and the sovereign profile
// remaps cloud rungs to local ones. Either can serve an agent-loop call on a
// tier taskLadders never names, and a window read off the ladder alone then
// answers "no limit" for a run a local model with a real one is about to
// serve.
func (r *Router) PromptWindow(task Task) int {
	smallest := 0
	b := r.bindingFor(task)
	for _, tier := range ServableTiers(task) {
		client, bound := b.clients[tier]
		if !bound {
			continue
		}
		declared := client.Caps().PromptWindow
		if declared <= 0 {
			continue
		}
		if smallest == 0 || declared < smallest {
			smallest = declared
		}
	}
	return smallest
}

// CurrentModelForTier returns the model currently bound to tier; ok=false when
// that tier is unbound (no routeMeta entry, or an entry whose model is empty).
func (r *Router) CurrentModelForTier(tier Tier) (ModelRef, bool) {
	return r.binding().modelForTier(tier)
}

// ModelForTaskTier reprices a historical call under the route that would serve
// the same task now. The tier alone cannot identify a private mail model.
func (r *Router) ModelForTaskTier(task Task, tier Tier) (ModelRef, bool) {
	b := r.bindingFor(task)
	// A decision row prices at the lane that answers its task now, whichever
	// decision tier stamped it. With none, the task asks no decision model now.
	if tier == TierDecideLane || tier == TierDecidePremiumLane {
		if b.decisions == nil {
			return ModelRef{}, false
		}
		tier = b.decisions.tier
	}
	return b.modelForTier(tier)
}

func (b *binding) modelForTier(tier Tier) (ModelRef, bool) {
	m, ok := b.routeMeta[tier]
	// An empty model id counts as unbound DELIBERATELY: the offline `fake` provider
	// legitimately binds {provider: fake} with no model id, and there is no model
	// rate to price such a lane against — so it degrades to the estimator's
	// floor/unpriced path, which is the acceptable dev/cert posture. Treating a
	// genuinely-unpriceable binding as "bound" would be worse: it would quote a
	// confident cost the deployment cannot actually charge. BoundLadder inherits
	// this — an all-fake ladder resolves empty, i.e. unpriced.
	if !ok || m.model == "" {
		return ModelRef{}, false
	}
	return ModelRef{Provider: m.provider, Model: m.model}, true
}

// TaskOrder is the order this Router's binding walks task's rungs in now,
// before any budget band bends a call.
func (r *Router) TaskOrder(task Task) []Tier {
	order, _ := r.bindingFor(task).ladder(task)
	return order
}

// BoundModels is the (provider, model) every lane serves under the binding
// this Router holds now, the embed and decision lanes included. It is keyed by
// the tier its calls are recorded under. Unlike CurrentModelForTier it keeps a
// lane with no model id: the question is which calls that lane made, not what
// they cost.
func (r *Router) BoundModels() map[Tier]ModelRef {
	return r.binding().boundModels()
}

// buildClients turns validated bindings into live Clients via
// SelectBrain. Construction errors (missing BYOK key, unknown provider)
// surface here — still startup, still loud.
//
//nolint:ireturn // the embedder is whichever adapter the embeddings lane names; the port interface IS its type
func (cfg RoutingConfig) buildClients() (map[Tier]model.Client, model.Client, error) {
	clients := make(map[Tier]model.Client, len(cfg.Tiers))
	for tier, binding := range cfg.Tiers {
		client, err := SelectBrain(binding, cfg.keys)
		if err != nil {
			return nil, nil, fmt.Errorf("ai: tier %s: %w", tier, err)
		}
		clients[tier] = trackClient(client, binding.Provider, sharedProviderHealth)
	}
	embedder, err := SelectBrain(cfg.Embeddings.ProviderConfig, cfg.keys)
	if err != nil {
		return nil, nil, fmt.Errorf("ai: embeddings lane: %w", err)
	}
	return clients, trackClient(embedder, cfg.Embeddings.Provider, sharedProviderHealth), nil
}
