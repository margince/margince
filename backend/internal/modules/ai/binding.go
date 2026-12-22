// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

// What a Router serves, and how that is replaced without restarting.
//
// Split from router.go because it answers a different question. router.go is
// how a call is routed; this is what it is routed AGAINST, and the two have
// different lifetimes now that the second can change under the first.

import (
	"slices"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// binding is everything about a Router that comes from the routing config: the
// set that must change together or not at all.
//
// It is separate from the Router because it is REPLACEABLE. Everything left on
// the Router — the meter, the budget, the call store, the metrics collector —
// is this process's, and survives a change of which models are bound; a rebind
// that reset those would lose a workspace's spend against its budget and
// restart the process-wide counters /metrics reports.
//
// Held immutably behind an atomic pointer, and never mutated in place. A call
// loads it ONCE and serves itself from that snapshot, so it cannot mix a tier
// resolved under the old binding with the config hash of the new one — which
// would file the call under a configuration that never served it.
type binding struct {
	clients        map[Tier]model.Client
	embedder       model.Client
	profile        Profile
	routeMeta      map[Tier]routeMeta
	configSnapshot ConfigSnapshot
	// configHash is the ai_call_config dimension key. Empty on a Router
	// assembled without a RoutingConfig (most unit tests via assembleRouter),
	// which makes flush skip EnsureConfig and leave every attempt's ConfigHash
	// nil — the behaviour that predates this struct.
	configHash string
	// embedDims is the configured embeddings width. Zero on a Router assembled
	// without a RoutingConfig: Embed then leaves a caller-unset Dimensions at
	// 0 and each adapter's own provider default still applies.
	embedDims     int
	embedProvider string
	// credentialVersion is a digest of the provider credentials this Router's
	// clients were built WITH, and it is separate from configSnapshot on
	// purpose: rotating a key must rebind the clients but must NOT move
	// RoutingConfigHash, which is a brief cache key. Folding the credential
	// into that digest would regenerate every stored brief in the installation
	// through paid models on every key rotation.
	credentialVersion string
	// tierRouting is each broker tier's resolved routing, and sent memoizes
	// the per-attempt snapshots built from it (snapshotFor). Both nil on a
	// Router assembled without a RoutingConfig, which records configSnapshot.
	tierRouting map[Tier]*OpenRouterRouting
	sent        *sentSnapshots
	// decisions is the decisions lane a task is asked on, nil when its tier
	// binds none. Decide is then CompleteStructured.
	// decisionLanes holds both tiers and decisionTiers each task's choice;
	// bindingFor picks a task's lane from them.
	decisions     *decisionLane
	decisionLanes decisionLanes
	decisionTiers map[Task]DecisionTier
	mailSnapshot  ConfigSnapshot
	mail          *mailClients
	mailErr       error
	// public is the anonymous profile of this binding's models and providers.
	public PublicProfile
	// Resolve model-specific defaults once per binding.
	ladders      map[Task][]Tier
	homeThinking string
	// generation identifies THIS binding among the ones this Router has
	// served, and it is what the result cache scopes its entries to. It is
	// deliberately not derived from the config: rebinding to an identical
	// config still rebuilds every client, and two runs of the same config
	// are still two different sets of provider connections.
	generation uint64
}

// ladder is task's rungs under this binding, and false for no task.
func (b *binding) ladder(task Task) ([]Tier, bool) {
	if _, known := taskLadders[task]; !known {
		return nil, false
	}
	return RoutingConfig{TaskLadders: b.ladders}.Ladder(task), true
}

// binding returns the configuration this call must serve itself from. Load it
// once and pass the value down: a second load mid-call can straddle a rebind.
func (r *Router) binding() *binding {
	if b := r.bound.Load(); b != nil {
		return b
	}
	// A Router assembled without a RoutingConfig (assembleRouter directly, most
	// unit tests) has no binding. The zero value reproduces exactly what those
	// tests saw before the field existed rather than nil-panicking on them.
	return &binding{}
}

// withConfig returns the binding with everything it carries from the config
// stamped on: the decisions lane, the ai_call_config dimension row and the
// embed width — the one place that keeps them in sync, since the snapshot's
// provider_params must name the SAME width Embed defaults an unset request to.
// Pure: EnsureConfig plants the row lazily, once per flush.
// Takes the CONFIG rather than the values it needs, so a further thing the
// binding must carry from it cannot be added at one construction site and
// forgotten at the other two. credentialVersion was exactly that: three sites
// stamped the snapshot, and a version threaded through only one of them left
// the boot-built Router unable to notice a rotated key. The lane is the one
// value taken separately, because building it can fail and the DB-less router
// may stand a fake in for it; every site must still hand one over.
func (b binding) withConfig(cfg RoutingConfig, decisions decisionLanes) binding {
	b.decisions, b.decisionLanes = decisions.standard, decisions
	b.decisionTiers = make(map[Task]DecisionTier, len(DecisionTasks()))
	for _, task := range DecisionTasks() {
		b.decisionTiers[task] = cfg.DecisionTierOf(task)
	}
	plan, planErr := cfg.mailPlanOrReason()
	b.mail, b.mailErr = plan.bindMail(cfg.keys)
	if planErr != nil {
		b.mailErr = planErr
	}
	if b.mail != nil {
		b.mail.review = trackClient(b.mail.review, plan.Tiers[b.mail.reviewTier].Provider, sharedProviderHealth)
	}
	b.ladders = make(map[Task][]Tier, len(taskLadders))
	for task := range taskLadders {
		b.ladders[task] = cfg.Ladder(task)
	}
	home, _ := boundPlan(cfg, TaskHomeReview, BandNormal)
	b.homeThinking = TaskDefaults(TaskHomeReview, plannedModels(home)).Thinking
	// ParseRouting defaults 0→defaultEmbedDimensions, but a programmatic
	// RoutingConfig built without it (a hand-assembled test fixture) reaches
	// construction with Dimensions still 0 — default here too so a bound embed
	// lane never stamps its identity as "@0" or asks a provider for width 0.
	embedDims := cfg.Embeddings.Dimensions
	if embedDims == 0 {
		embedDims = defaultEmbedDimensions
	}
	b.embedDims, b.embedProvider = embedDims, cfg.Embeddings.Provider
	b.configSnapshot = newConfigSnapshot(cfg.sourceHash, embedDims)
	b.mailSnapshot = newConfigSnapshot(digestJSON(plan), embedDims)
	b.configHash = b.configSnapshot.Hash
	b.tierRouting, b.sent = brokerRouting(cfg), &sentSnapshots{}
	b.credentialVersion = cfg.credentialVersion
	b.public = NewPublicProfile("configured", cfg)
	return b
}

// Rebind swaps which models this Router serves, without restarting the
// process. Everything not derived from the routing config — the meter, the
// budget, the call store, the process-wide metrics — is kept, so a rebind
// loses neither a workspace's spend against its budget nor the counters
// /metrics reports.
//
// The result cache is dropped, and that is not housekeeping: every entry in it
// was produced by the binding being replaced, and serving one afterwards would
// attribute a previous model's words to the one now bound. It is the same
// reason the routing version is folded into the brief fingerprints.
//
// A call already in flight finishes on the binding it loaded. That is the
// correct outcome rather than a compromise: a call is atomic in its own
// configuration, so it lands in the meter under the config that actually
// served it.
func (r *Router) Rebind(cfg RoutingConfig) error {
	clients, embedder, err := cfg.buildClients()
	if err != nil {
		return err
	}
	decisions, err := cfg.buildDecisionLanes()
	if err != nil {
		return err
	}
	next := binding{
		clients: clients, embedder: embedder,
		profile: cfg.Profile, routeMeta: embedInclusiveMeta(cfg),
	}.withConfig(cfg, decisions)
	replaced := r.binding().providers()
	r.install(next)
	r.cache.clear()
	// The providers being left count too: one removed from routing while
	// blocked would otherwise stay reported until the process restarts.
	for _, provider := range append(next.providers(), replaced...) {
		sharedProviderHealth.forget(provider)
	}
	return nil
}

// install publishes a binding, stamping it with the generation that scopes the
// result cache. Every assembly path goes through it, so none can publish a
// binding sharing a generation with the one it replaces — which would let an
// answer the old binding produced be read back under the new one.
//
// Held by: TestOnlyOneFunctionPublishesARouterBinding (backend/gates/onebindingpublisher_test.go)
func (r *Router) install(next binding) {
	next.generation = r.generations.Add(1)
	r.bound.Store(&next)
}

// CredentialVersion is a digest of the provider credentials this Router's
// clients hold. A caller compares it against the stored one to decide whether it
// has fallen behind on a KEY, which RoutingVersion cannot answer: a rotation
// changes no tier, no model and no base URL, so the routing digest is identical
// before and after and a watcher comparing only that would keep calling the
// vendor with a credential an admin has revoked.
//
// Empty on a Router assembled without one, which is every unit fixture and an
// installation whose keys come from the environment alone.
func (r *Router) CredentialVersion() string { return r.binding().credentialVersion }

// Bound reports whether the Router serves a stored or declared binding. An
// unbound one refuses every call and is what an installation without AI holds.
func (r *Router) Bound() bool {
	return r.binding().public.State != crmcontracts.AssistantProfileStateUnconfigured
}

// Unbind returns the Router to serving nothing, as when the stored binding is
// removed. The provider it named is not called again, and a call
// is refused as on a role that booted with none.
func (r *Router) Unbind() {
	replaced := r.binding().providers()
	r.install(binding{public: NewPublicProfile("unconfigured", RoutingConfig{})})
	r.cache.clear()
	for _, provider := range replaced {
		sharedProviderHealth.forget(provider)
	}
}

// ServesOnlyFake reports whether every bound lane is the offline fake, the
// dev binding a stored one never replaces by being absent.
func (r *Router) ServesOnlyFake() bool {
	for _, provider := range r.binding().providers() {
		if provider != ProviderFake {
			return false
		}
	}
	return true
}

// refuseUnbound is the answer every model call gets before a binding exists:
// the 409 ai_not_configured. It rides httperr, so a surface that returns the
// error as it came says the same.
func (r *Router) refuseUnbound() error {
	if r.Bound() {
		return nil
	}
	return httperr.ErrNotConfigured
}

// ConfiguredProfile is the public profile of the binding served now, so the
// profile reads follow a rebind the way the lanes do.
func (r *Router) ConfiguredProfile() PublicProfile { return r.binding().public }

// RoutingVersion is the digest of the ROUTING CONFIG this Router is serving —
// the value a caller compares against the stored one to decide whether it has
// fallen behind. Empty on a Router assembled without a RoutingConfig, which is
// the same "no deployment binding to name" a parsed config reports.
//
// Deliberately NOT configHash, which is the ai_call_config dimension key and
// folds in the task-contract hash and provider params as well. The two are
// different values, and comparing a stored routing digest against a snapshot
// hash never matches — so a caller polling for change would rebind on every
// tick and drop every cached completion each time.
func (r *Router) RoutingVersion() string { return r.binding().configSnapshot.RoutingConfigHash }

// providers names every provider this binding's tiers are bound to.
func (b *binding) providers() []string {
	lanes := b.healthModels()
	// An embedder can use the provider's default without a priceable model ID.
	if b.embedProvider != "" && len(lanes[TierEmbedLane]) == 0 {
		lanes[TierEmbedLane] = []ModelRef{{Provider: b.embedProvider}}
	}
	return laneProviders(lanes)
}

func (b *binding) healthModels() map[Tier][]ModelRef {
	lanes := make(map[Tier][]ModelRef, len(b.routeMeta))
	for tier, ref := range b.boundModels() {
		lanes[tier] = []ModelRef{ref}
	}
	if b.mail != nil {
		for tier, meta := range b.mail.meta {
			ref := ModelRef{Provider: meta.provider, Model: meta.model}
			if !slices.Contains(lanes[tier], ref) {
				lanes[tier] = append(lanes[tier], ref)
			}
		}
	}
	return lanes
}

// boundModels maps each lane's tier to the (provider, model) it serves.
func (b *binding) boundModels() map[Tier]ModelRef {
	out := make(map[Tier]ModelRef, len(b.routeMeta))
	for tier, m := range b.routeMeta {
		out[tier] = ModelRef{Provider: m.provider, Model: m.model}
	}
	return out
}

// laneProviders names each provider the lanes bind once, in name order, and
// never nil. A lane bound to no provider names none.
func laneProviders(lanes map[Tier][]ModelRef) []string {
	seen := map[string]bool{}
	for _, refs := range lanes {
		for _, ref := range refs {
			if ref.Provider != "" {
				seen[ref.Provider] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for provider := range seen {
		out = append(out, provider)
	}
	slices.Sort(out)
	return out
}
