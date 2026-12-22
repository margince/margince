// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"context"
	"maps"
	"sync"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/decision"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// localOpts collects the LocalOption knobs NewLocalRouter assembles a
// Router from. monthlyBudget defaults to DefaultMonthlyTokens so a caller
// that names no budget still gets a static single-seat ceiling, never an
// unbounded one.
type localOpts struct {
	company         ids.WorkspaceID
	callStore       CallRecorder
	cacheOff        bool
	unlimited       bool
	monthlyBudget   int64
	fakeClient      *FakeClient
	capturePayloads bool
	captureWhole    bool
	harness         harnessClient
	fakeDecider     decision.Client
	restrictions    model.SubjectRestrictions
}

// harnessClient is WithHarnessClient's pairing: the provider name a binding
// carries, and the caller's client that serves it.
type harnessClient struct {
	provider string
	client   model.Client
}

// LocalOption configures the DB-less router NewLocalRouter builds — the
// composition seam every DB-less caller (the worker's siteread debug
// tool, the aicert lane) assembles a Router through instead of hand-rolling
// one.
type LocalOption func(*localOpts)

// WithCompany names the company a DB-less router serves, so a caller that
// drops its cached answers by company can name the same one. The default is a
// fresh company per router.
func WithCompany(company ids.WorkspaceID) LocalOption {
	return func(o *localOpts) { o.company = company }
}

// WithCallStore installs a CallRecorder so a DB-less caller can still
// observe every completion terminal (an in-memory store for a cert run
// or a test), instead of the default nil recorder that traces nothing.
func WithCallStore(cs CallRecorder) LocalOption {
	return func(o *localOpts) { o.callStore = cs }
}

// WithoutResultCache disables the §6 result cache entirely. The cert lane
// and a scripted-repeat test both need every identical request to reach
// the model again — a cache hit would silently collapse two distinct
// scripted responses into one.
func WithoutResultCache() LocalOption {
	return func(o *localOpts) { o.cacheOff = true }
}

// WithoutInteractiveLimits sends every task at CallCeiling with no walk bound.
// The interactive limits come from what the cert lane measures. A run cut at
// its limit would record the limit, and a slower model could never raise it.
func WithoutInteractiveLimits() LocalOption {
	return func(o *localOpts) { o.unlimited = true }
}

// WithMonthlyBudget overrides the static token ceiling the in-memory
// meter is judged against (default DefaultMonthlyTokens). The budget is
// static for the life of the Router — it cannot degrade mid-run when set
// generously — but a small value proves the budget-band guardrail (§1.3)
// is genuinely live over this DB-less path, not merely wired and idle.
func WithMonthlyBudget(tokens int64) LocalOption {
	return func(o *localOpts) { o.monthlyBudget = tokens }
}

// WithFakeClient replaces every fake-provider client NewLocalRouter would
// otherwise build fresh (each tier bound to ProviderFake, and the
// embedder when its lane is bound to ProviderFake) with the caller's own
// *FakeClient. Building fresh fakes from cfg.buildClients gives the
// caller no handle on the instance actually serving calls; this option is
// how a scripted test (or a cert run) gets one to script and to inspect
// afterward via Calls().
func WithFakeClient(c *FakeClient) LocalOption {
	return func(o *localOpts) { o.fakeClient = c }
}

// WithHarnessClient serves every binding whose provider is provider with the
// caller's own client, for a provider this package has no adapter for: the cert
// lane's CLI judge. gates/harnesstransport_test.go fails any non-test caller
// outside internal/compose/aicert, since every binary can reach this router.
func WithHarnessClient(provider string, c model.Client) LocalOption {
	return func(o *localOpts) { o.harness = harnessClient{provider: provider, client: c} }
}

// WithPayloadCapture makes each recorded Call carry its post-stripper request
// and response, for the aicert trace. It keeps the whole text: a trace audits a
// grade, and the ai_call_payload row caps would cut a long answer.
func WithPayloadCapture() LocalOption {
	return func(o *localOpts) { o.capturePayloads, o.captureWhole = true, true }
}

// WithFakeDecider stands client in for the decisions lane's own, so a test or
// an offline certification run scripts the decision model the way
// WithFakeClient scripts the chat tiers. It answers only where the config
// binds a lane: the lane's provider and model still name every trace row.
func WithFakeDecider(client decision.Client) LocalOption {
	return func(o *localOpts) { o.fakeDecider = client }
}

// localDecisionLane is the lane a DB-less router serves: the config's own, or
// the injected fake under the config's binding.
func localDecisionLane(cfg RoutingConfig, fake decision.Client) (decisionLanes, error) {
	if fake == nil {
		return cfg.buildDecisionLanes()
	}
	faked := func(lane *DecisionsConfig, tier DecisionTier) *decisionLane {
		if lane == nil {
			return nil
		}
		return &decisionLane{client: fake, meta: lane.routeMeta(), tier: decisionLaneTier(tier)}
	}
	return decisionLanes{standard: faked(cfg.Decisions, DecisionTierDefault), premium: faked(cfg.PremiumDecisions, DecisionTierPremium)}, nil
}

// sharedFakeCarriage is what ONE injected fake can honestly claim while standing
// in for several bindings: the intersection of what each of them declared.
//
// The same conservative direction Router.AttachmentMIMEs takes over a ladder,
// and for the same reason — it is the only answer a single Caps() can give
// truthfully for several tiers at once.
func sharedFakeCarriage(inputs [][]string) []string {
	carriage := narrowedCarriage(carriesImagesAndPDF, inputs[0])
	for _, input := range inputs[1:] {
		carriage = model.IntersectMIMEs(carriage, narrowedCarriage(carriesImagesAndPDF, input))
	}
	return carriage
}

// NewLocalRouter builds a Router over an in-memory meter and no
// Postgres — the DB-less path for dev tooling (the worker's siteread
// debug subcommand) and the aicert lane. Calls ride the full routing,
// budget-band, retry and secret-stripping pipeline; only the spend
// record lives in process memory instead of ai_usage, and by default no
// ai_call rows are traced (WithCallStore installs a recorder) and the
// result cache runs (WithoutResultCache turns it off).
func NewLocalRouter(cfg RoutingConfig, opts ...LocalOption) (*Router, error) {
	// A DB-less caller builds its config by struct literal, so it never passes
	// through finalize; without this a broker binding reached here with none of
	// the upstream preferences production would send for the same binding.
	cfg.Tiers = maps.Clone(cfg.Tiers)
	cfg.applyUpstreamDefaults()
	o := localOpts{monthlyBudget: int64(DefaultMonthlyTokens), company: ids.New[ids.WorkspaceKind]()}
	for _, opt := range opts {
		opt(&o)
	}
	clients, embedder, err := o.harness.clientsFor(cfg)
	if err != nil {
		return nil, err
	}
	if o.fakeClient != nil {
		// Swap in the caller's fake for every slot cfg.buildClients would
		// otherwise have filled with an untracked fresh one — matched by
		// binding, not by client identity, since buildClients never hands
		// back which Client instance it built.
		var fakeInputs [][]string
		anyDeclared := false
		fold := func(input []string) {
			fakeInputs = append(fakeInputs, input)
			anyDeclared = anyDeclared || input != nil
		}
		for tier, binding := range cfg.Tiers {
			if binding.Provider != ProviderFake {
				continue
			}
			clients[tier] = o.fakeClient
			fold(binding.Input)
		}
		if cfg.Embeddings.Provider == ProviderFake {
			embedder = o.fakeClient
			fold(cfg.Embeddings.Input)
		}
		// Only when a binding actually declared something: with nothing declared
		// the fold would land on the fake's own default and quietly undo a
		// caller's CarryingNothing().
		if anyDeclared {
			// The config's narrowing has to reach the injected client too, or the
			// one path that swaps the client is the one path where a declaration
			// does nothing.
			o.fakeClient.carrying(sharedFakeCarriage(fakeInputs))
		}
	}
	meta := embedInclusiveMeta(cfg)
	// o.callStore: the DB-less debug path traces no ai_call rows by
	// default (the router skips tracing when calls == nil), captures no
	// payloads (WithPayloadCapture opts in), and logs through slog.Default;
	// WithCallStore opts a caller into tracing.
	router := assembleRouter(clients, embedder, cfg.Profile, &memoryMeter{company: o.company}, StaticBudget(o.monthlyBudget), o.callStore, meta, o.capturePayloads, nil)
	router.cacheOff = o.cacheOff
	router.unlimited = o.unlimited
	router.captureWhole = o.captureWhole
	decisions, err := localDecisionLane(cfg, o.fakeDecider)
	if err != nil {
		return nil, err
	}
	router.install(router.binding().withConfig(cfg, decisions))
	router.restrictions = o.restrictions
	return router, nil
}

// clientsFor is cfg.buildClients with every binding on h's provider served by
// h's client. SelectBrain has no adapter for that provider, so those slots are
// built as fakes and then swapped, the way WithFakeClient swaps its own.
//
//nolint:ireturn // the embed lane's client is whichever adapter or harness client the binding names
func (h harnessClient) clientsFor(cfg RoutingConfig) (map[Tier]model.Client, model.Client, error) {
	if h.client == nil {
		return cfg.buildClients()
	}
	buildable := cfg
	buildable.Tiers = maps.Clone(cfg.Tiers)
	for tier, binding := range buildable.Tiers {
		if binding.Provider == h.provider {
			buildable.Tiers[tier] = ProviderConfig{Provider: ProviderFake}
		}
	}
	if cfg.Embeddings.Provider == h.provider {
		buildable.Embeddings = EmbeddingsConfig{Provider: ProviderFake}
	}
	clients, embedder, err := buildable.buildClients()
	if err != nil {
		return nil, nil, err
	}
	for tier, binding := range cfg.Tiers {
		if binding.Provider == h.provider {
			clients[tier] = h.client
		}
	}
	if cfg.Embeddings.Provider == h.provider {
		embedder = h.client
	}
	return clients, embedder, nil
}

// memoryMeter accumulates spend for the life of one process: enough for
// the budget bands to behave honestly during a debug run, gone at exit.
type memoryMeter struct {
	mu     sync.Mutex
	tokens int64
	// company is the synthetic company a DB-less run serves, fixed for the life
	// of the process.
	company ids.WorkspaceID
}

func (m *memoryMeter) Workspace(context.Context) (ids.WorkspaceID, error) {
	return m.company, nil
}

func (m *memoryMeter) Record(_ context.Context, u Usage) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tokens += int64(u.TokensIn + u.TokensOut)
	return nil
}

func (m *memoryMeter) MonthTokens(context.Context) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.tokens, nil
}

// WithRestrictionCheck sets the restriction check a DB-less router asks, and
// with it the rule that an honouring task's request declares its subjects.
// Without it the router asks nothing: the certification lane reads corpus
// data, which names no contact.
func WithRestrictionCheck(check model.SubjectRestrictions) LocalOption {
	return func(o *localOpts) { o.restrictions = check }
}

// NoRestrictionData is a check that holds no stops: it admits every subject and
// still refuses an honouring request that declares none.
type NoRestrictionData struct{}

// AnyRestricted reports that no subject is restricted.
func (NoRestrictionData) AnyRestricted(context.Context, model.Subjects) (bool, error) {
	return false, nil
}
