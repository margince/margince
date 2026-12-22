// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import "github.com/margince/margince/backend/internal/platform/config"

// providerDescriptor is every fact this package knows about one provider word.
// Each per-provider table the package reads (the accepted names, sovereign
// eligibility, egress lane, key variable, served-identity source, local
// endpoint default, carriage, public naming, default model, vendor hosting) is
// a projection of providerRegistry, so a provider cannot be known to one
// question and missing from the next. Adding a chat provider is adding one row
// here plus its construction recipe in selectBrainOn. A decision provider needs
// the row alone, since one decision client speaks every dialect of its wire.
//
// Held by: TestProviderFactsLiveOnlyInTheRegistry (backend/internal/modules/ai/providerregistry_census_test.go)
type providerDescriptor struct {
	name string
	// caps is what the adapter answers. A chat tier and the embeddings lane
	// bind only a capChat provider; the decisions lane binds only a
	// capDecision one, so a word cannot be accepted by a lane whose wire it
	// does not speak.
	caps capSet
	// local is same-host inference: sovereign-eligible, and on the operator
	// egress lane for that reason.
	local bool
	// egress is the one place a provider's reach is decided, read by both the
	// dialer and the write-time rule. The zero value is the strict lane.
	egress egressClass
	// key is the setting a BYOK key is read through; nil means the adapter
	// takes no key.
	key *config.Setting[string]
	// servedSource is how far the adapter's reported served model is trusted:
	// a Call.ServedIdentitySource label, or servedIdentityPerReply.
	servedSource string
	// defaultBaseURL is the endpoint an omitted base_url resolves to, for the
	// local adapters whose endpoint the sovereign rule checks.
	defaultBaseURL string
	// vendorHosted marks an adapter whose omitted base_url is the vendor's own
	// public API, which is what the routing preview calls cloud processing.
	vendorHosted bool
	// pathsUnderV1 marks an adapter that appends /v1/... to its host, so its
	// host is the root above that version segment (hostRoot).
	pathsUnderV1 bool
	// vendorBaseURL is that public API's address, the same constant the adapter
	// defaults to — so a lift can write out "the vendor directly" for a lane
	// whose provider now sits behind a gateway.
	vendorBaseURL string
	// public is whether the anonymous profile may name the adapter. The fake is
	// a development mechanism, not a provider identity.
	public bool
	// pricedBy is the provider whose price sheet prices a model this one's own
	// sheet does not: the same models behind another front door. Empty means
	// an unpriced model stays unpriced.
	pricedBy string
	// priceSource is where the price sync reads this provider's prices.
	priceSource priceSource
	// defaultModel is the model an omitted model resolves to, for the adapters
	// that have one.
	defaultModel string
	carriage     []string
	// wildcardReason is why this adapter's carriage keeps a wildcard; empty
	// means the adapter names its decoders.
	wildcardReason string
	// keyOptional marks an adapter that sends its key when one is held, and
	// calls without one otherwise. A self-hosted server needs none, so nothing
	// that asks whether a binding can be served demands the key.
	keyOptional bool
	// serviceAccountKey marks an adapter whose key credential is a Google
	// service-account JSON rather than an API key.
	serviceAccountKey bool
	// wireRule versions how the adapter translates a request for its decoder.
	// A record measured through another translation reads stale (WireRule).
	// It is empty for an adapter that declares none.
	wireRule string
	// measuredBy is the provider whose certification records grade this one:
	// an adapter sending the same request to the same weights through another
	// host. Empty means its own records.
	measuredBy string
	// defaultEndpoint is the full decision endpoint an omitted base_url resolves
	// to; empty means the binding must name one. A decision binding's base_url
	// is the whole URL, posted to as written.
	defaultEndpoint string
	// Endpoint ownership decides whether sovereign routing can use this adapter.
	localByEndpoint bool
	// thinkingFloor reports whether a binding's adapter maps a site's thinking
	// floor onto its wire (sitethinking.go); nil maps none.
	thinkingFloor func(ProviderConfig) bool
	// floorSkipsTools marks an adapter that sends no floor on a request
	// carrying tools, so an agent_loop site is never floored on it.
	floorSkipsTools bool
	// hostRequired marks an adapter with no default host: a lane binding it
	// cannot be served until the provider names one.
	hostRequired bool
	// customModelIDs marks an adapter whose model ids are names the customer
	// chose, so the vendor's own model list would offer ids no binding can use.
	customModelIDs bool
	// decisionDialect is which spelling of the decision wire the adapter
	// speaks; the zero value is Jev's.
	decisionDialect decisionDialect
}

// capSet is the set of wires an adapter answers on.
type capSet uint8

const (
	capChat capSet = 1 << iota
	capDecision
)

func (c capSet) has(want capSet) bool { return c&want != 0 }

// The decision-wire provider words. jev is TypeSafe's own hosted API; any
// other server answering the same wire — a broker, or an encoder on the
// operator's own host — is jev_compatible, at the endpoint the binding names.
const (
	providerJev           = "jev"
	providerJevCompatible = "jev_compatible"
	defaultJevEndpoint    = "https://api.typesafe.ai/v1/systemone"
)

// The Gemini Developer API serves these decision models.
const (
	providerGeminiDecision        = "gemini_decision"
	defaultGeminiDecisionEndpoint = "https://generativelanguage.googleapis.com/v1beta/decisions"
	geminiDecisionModel           = "gemini-decision-1"
	geminiDecisionTwo             = "gemini-decision-2"
	geminiHelium                  = "gemini-helium"
	claudeSonnet55                = "claude-sonnet-5-5"
	geminiHydrogen                = "gemini-4-hydrogen"
	gemini31ProPreview            = "gemini-3.1-pro-preview"
	gemini38Flash                 = "gemini-3.8-flash"
)

// providerRegistry's row order is the order knownProviders reports, which
// SelectBrain's refusal message and the config schema's enum both show.
var providerRegistry = []providerDescriptor{
	{
		// The fake opens no socket, so its egress class is inert; it still
		// declares one because every provider answers every question.
		priceSource: priceSource{kind: priceNotPublished},
		name:        ProviderFake, caps: capChat, local: true, egress: egressPublicOnly,
		servedSource: servedIdentitySourceResponse, carriage: carriesImagesAndPDF,
		wildcardReason: "stands in for whichever binding named it, so it claims the wire's shape rather than a decoder",
	},
	{
		priceSource: modelsDevSource("anthropic"),
		name:        providerAnthropic, caps: capChat, egress: egressPublicOnly, key: AnthropicKey, pathsUnderV1: true,
		servedSource: servedIdentitySourceResponse, vendorHosted: true, vendorBaseURL: defaultAnthropicBaseURL, public: true,
		carriage: anthropicCarries, thinkingFloor: anthropicTakesThinkingFloor, floorSkipsTools: true,
	},
	{
		priceSource: priceSource{kind: priceNotPublished},
		name:        providerOllama, caps: capChat, local: true, egress: egressOperatorEndpoint,
		servedSource: servedIdentitySourceResponse, defaultBaseURL: defaultOllamaBaseURL,
		public: true, defaultModel: defaultOllamaModel, carriage: carriesImages,
		wildcardReason: "serves whichever vision model the operator pulled",
		thinkingFloor:  ollamaTakesThinkingFloor,
	},
	{
		// vllm and openai_compatible are ONE adapter, and it has no document
		// part: openAICompatMessages builds `image_url` parts and nothing else,
		// so no client either word selects carries a PDF in any configuration.
		// The wire's shape is not the ambition of the wire's vendor: it is what
		// this adapter can put on it.
		priceSource: priceSource{kind: priceNotPublished},
		name:        providerVLLM, caps: capChat, local: true, egress: egressOperatorEndpoint,
		servedSource: servedIdentitySourceEcho, defaultBaseURL: defaultVLLMBaseURL, pathsUnderV1: true,
		public: true, defaultModel: defaultVLLMModel, carriage: carriesImages,
		wildcardReason: "serves whichever model the operator loaded",
	},
	{
		// The one BYOK provider on the operator lane, and the only row whose
		// egress does not follow from local. `openai_compatible` is the adapter
		// for "any vendor on the OpenAI wire", and a self-hosted gateway on the
		// operator's own network is a documented one — so a private address is
		// a binding this lane must serve, and the key travelling there travels
		// to the operator's own infrastructure.
		// TestEveryLocalProviderTakesTheOperatorLane names it and
		// jev_compatible as the only exceptions, so a future adapter cannot
		// join them quietly. Its key
		// variable is namespaced because it has no vendor convention.
		priceSource: priceSource{kind: priceFromBroker},
		name:        providerOpenAICompatible, caps: capChat, egress: egressOperatorEndpoint,
		key: OpenAICompatibleKey, servedSource: servedIdentitySourceEcho, pathsUnderV1: true,
		public: true, carriage: carriesImages, hostRequired: true,
		wildcardReason: "serves whichever vendor the operator pointed base_url at",
		thinkingFloor:  openRouterTakesThinkingFloor, floorSkipsTools: true,
	},
	{
		priceSource: modelsDevSource("openai"),
		name:        providerOpenAI, caps: capChat, egress: egressPublicOnly, key: OpenAIKey, pathsUnderV1: true,
		servedSource: servedIdentitySourceResponse, vendorHosted: true, vendorBaseURL: defaultOpenAIBaseURL, public: true,
		carriage: openAICarries, thinkingFloor: openaiTakesThinkingFloor,
	},
	{
		priceSource: modelsDevSource("google"),
		name:        providerGemini, caps: capChat, egress: egressPublicOnly, key: GeminiKey,
		servedSource: servedIdentitySourceResponse, vendorHosted: true, vendorBaseURL: defaultGeminiBaseURL, public: true,
		carriage: geminiCarries, thinkingFloor: geminiTakesThinkingFloor, wireRule: geminiWireRule,
	},
	{
		// The Gemini wire served by Vertex AI. Its key is a service-account
		// JSON, and its host is derived from the binding's location.
		priceSource: modelsDevSource("google-vertex"),
		name:        providerGeminiVertex, caps: capChat, egress: egressPublicOnly, key: GeminiVertexKey,
		serviceAccountKey: true, measuredBy: providerGemini, pricedBy: providerGemini,
		servedSource: servedIdentitySourceResponse, vendorHosted: true, public: true,
		carriage: geminiCarries, thinkingFloor: geminiTakesThinkingFloor, wireRule: geminiWireRule,
	},
	{
		// Azure OpenAI is the OpenAI-compatible adapter in its Azure mode.
		// The host is the customer's own resource and the model is a
		// deployment name. The binding's location is the Azure region where the
		// data is processed. A vendor cloud, so never local and always https.
		priceSource: priceSource{kind: priceNotPublished},
		name:        providerAzureOpenAI, caps: capChat, egress: egressPublicOnly, key: AzureOpenAIKey,
		servedSource: servedIdentitySourceEcho, public: true, pricedBy: providerOpenAI,
		carriage: carriesImages, hostRequired: true, customModelIDs: true,
		wildcardReason: "serves whichever model the deployment holds",
	},
	{
		// TypeSafe's own API: a vendor cloud, so never local and never pinned
		// to an EU host.
		priceSource: priceSource{kind: priceNotPublished},
		name:        providerJev, caps: capDecision, egress: egressPublicOnly, key: JevKey,
		servedSource: servedIdentitySourceResponse, vendorHosted: true, defaultEndpoint: defaultJevEndpoint,
	},
	{
		// Any server on the Jev wire. The operator lane for the reason
		// openai_compatible takes it: a self-hosted encoder on the operator's
		// own network is a binding this lane must serve. Such a server needs no
		// key, so the key is sent when held and never demanded. A broker names
		// the dated snapshot it served and a bare server may hand the request
		// back, so its served identity is graded per reply.
		priceSource: priceSource{kind: priceFromBroker},
		name:        providerJevCompatible, caps: capDecision, egress: egressOperatorEndpoint,
		key: JevCompatibleKey, keyOptional: true, servedSource: servedIdentityPerReply,
		localByEndpoint: true,
	},
	{
		// Google's Decisions API, sent the gemini row's key. Google hosts it in
		// no EU region, so it is a vendor cloud like jev. Its answer names no
		// model, so a reply is graded as the configured one.
		priceSource: modelsDevSource("google"),
		name:        providerGeminiDecision, caps: capDecision, egress: egressPublicOnly, key: GeminiKey,
		servedSource: servedIdentitySourceResponse, vendorHosted: true,
		defaultEndpoint: defaultGeminiDecisionEndpoint, decisionDialect: dialectGemini,
	},
}

// providerByName answers for a provider word that may not be one this build
// knows; the zero descriptor is the strict answer to every question.
func providerByName(name string) (providerDescriptor, bool) {
	for _, d := range providerRegistry {
		if d.name == name {
			return d, true
		}
	}
	return providerDescriptor{}, false
}

func providerIsVendorHosted(name string) bool {
	d, _ := providerByName(name)
	return d.vendorHosted
}

// MeasuredBy is the provider whose certification records grade a binding on
// provider: provider itself, unless the registry names another.
func MeasuredBy(provider string) string {
	if d, _ := providerByName(provider); d.measuredBy != "" {
		return d.measuredBy
	}
	return provider
}

func providerDefaultModel(name string) string {
	d, _ := providerByName(name)
	return d.defaultModel
}

// projectProviders builds one per-provider table from the registry, keeping
// only the rows keep accepts.
func projectProviders[V any](value func(providerDescriptor) V, keep func(providerDescriptor) bool) map[string]V {
	out := make(map[string]V, len(providerRegistry))
	for _, d := range providerRegistry {
		if keep(d) {
			out[d.name] = value(d)
		}
	}
	return out
}

func everyProvider(providerDescriptor) bool { return true }

func speaksChat(d providerDescriptor) bool { return d.caps.has(capChat) }

func providerNames() []string { return providerNamesWhere(everyProvider) }

// providerNamesWhere is the registry's names, in its order, for the rows keep
// accepts.
func providerNamesWhere(keep func(providerDescriptor) bool) []string {
	out := make([]string, 0, len(providerRegistry))
	for _, d := range providerRegistry {
		if keep(d) {
			out = append(out, d.name)
		}
	}
	return out
}

// DecisionProviders lists the provider words the decisions lane accepts, in
// registry order. Exported for the config schema's enum and the routing
// form, which offer exactly these; a fresh slice, so no caller can reorder
// the source.
func DecisionProviders() []string {
	return providerNamesWhere(func(d providerDescriptor) bool { return d.caps.has(capDecision) })
}
