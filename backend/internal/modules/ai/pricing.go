// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"time"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
)

// Lane is what a model is FOR: the chat tiers, or the embeddings lane. It rides
// the price sheet because the priced row is the one that must exist for a model
// to be offered at all, and the routing form has nothing else to tell a chat
// model from an embedder — a zero output price is every local chat row too.
//
// A property of the MODEL rather than of the effective-dated row: a re-price
// never re-files what a model is for, which is why a write that omits it
// inherits (RateStore.writeModelRate).
type Lane string

// The lanes a bound model can serve. The chat tiers and the embeddings lane
// bind separately because retrieval has to keep working when the chat budget
// is exhausted, and the model is a different one even on one vendor; the
// decisions lane (LaneDecisions, decide.go) is a third wire altogether.
const (
	LaneChat       Lane = "chat"
	LaneEmbeddings Lane = "embeddings"
)

// ModelRate is one (provider, model, day) price line — the fx_rate-style
// as-of-date price sheet a call's usage is priced against (ADR-0067).
// Rates are micro-USD per million tokens (1 unit = 1e-6 USD / 1e6 tokens)
// so the whole pricer stays integer arithmetic end to end.
type ModelRate struct {
	Provider, ModelID                                   string
	InputPerMTokMicroUSD, OutputPerMTokMicroUSD         int64
	CacheReadPerMTokMicroUSD, CacheWritePerMTokMicroUSD int64
	EffectiveDate                                       time.Time
	Lane                                                Lane
	// LongContext is the second price band of a model that charges more for a
	// call whose prompt passes a size. Nil for a model with one flat price.
	LongContext *ContextBand
}

// ContextBand is the price of a call whose prompt is longer than AboveTokens.
// Above the line the vendor bills every token of the call at the band. So
// PriceCall swaps all four prices, not only the price of the excess. The
// prompt size is Usage.TokensIn, which counts cached tokens too.
type ContextBand struct {
	AboveTokens                                         int
	InputPerMTokMicroUSD, OutputPerMTokMicroUSD         int64
	CacheReadPerMTokMicroUSD, CacheWritePerMTokMicroUSD int64
}

// forPrompt answers the prices a call with a prompt of tokensIn pays: the
// band's above its line, the row's own everywhere else.
func (r ModelRate) forPrompt(tokensIn int) ModelRate {
	b := r.LongContext
	if b == nil || tokensIn <= b.AboveTokens {
		return r
	}
	r.InputPerMTokMicroUSD, r.OutputPerMTokMicroUSD = b.InputPerMTokMicroUSD, b.OutputPerMTokMicroUSD
	r.CacheReadPerMTokMicroUSD, r.CacheWritePerMTokMicroUSD = b.CacheReadPerMTokMicroUSD, b.CacheWritePerMTokMicroUSD
	return r
}

// PriceCall returns the micro-USD estimate for one call's normalized
// usage under rate r — THE money computation this package owns; nothing
// upstream of it (router, meter, adapters) knows a price exists
// (design decision 4, price-on-read).
//
// TokensIn is cache-inclusive (model.Response's pinned contract): it
// already counts both CachedTokens (a cache READ) and CacheWriteTokens
// (a cache CREATE). The plain "uncached" bucket is what's left after
// subtracting both, floored at 0 so a caller that reports CachedTokens
// (or CacheWriteTokens) larger than TokensIn — a defensive case, not a
// contract violation this package should trust blindly — never prices a
// negative number of tokens.
//
// The four buckets (uncached-in, cache-read, cache-write, out) each price
// at their own per-MTok rate, sum in micro-USD·tokens, then divide by
// 1e6 once at the end. Integer division truncates toward zero; at
// micro-USD grain (1e-6 USD) that is sub-cent noise per call and is
// intentional — CostReport performs the identical division so a
// row-by-row sum of PriceCall never drifts from the aggregate SQL.
//
// A cache bucket whose price is 0 prices at the input rate (cacheRate).
//
// A row with a long-context band prices a call whose prompt is above the
// band's line at the band's four prices (ModelRate.forPrompt).
func PriceCall(u Usage, r ModelRate) int64 {
	r = r.forPrompt(u.TokensIn)
	uncached := int64(uncachedTokensIn(u.TokensIn, u.CachedTokens, u.CacheWriteTokens))
	total := uncached*r.InputPerMTokMicroUSD +
		int64(u.CachedTokens)*cacheRate(r.CacheReadPerMTokMicroUSD, r.InputPerMTokMicroUSD) +
		int64(u.CacheWriteTokens)*cacheRate(r.CacheWritePerMTokMicroUSD, r.InputPerMTokMicroUSD) +
		int64(u.TokensOut)*r.OutputPerMTokMicroUSD
	return total / 1_000_000
}

// PriceCalls prices `calls` calls whose usage sums to u. The band line is per
// call, so a sum is never held against it. The band is chosen once from the
// mean prompt, and the whole sum is priced at it.
func PriceCalls(u Usage, calls int64, r ModelRate) int64 {
	if calls > 0 {
		r = r.forPrompt(int(int64(u.TokensIn) / calls))
	}
	r.LongContext = nil
	return PriceCall(u, r)
}

// cacheRate is what one cached-token bucket costs per MTok. A cache price of 0
// on a row is a vendor publishing no separate cache price — no discount on a
// cached read, no surcharge on a cache write — so those tokens cost what any
// prompt token costs. Reading the 0 literally would bill a cached token as free,
// and every adapter now reports its cache buckets, so on a row like
// mistral-medium-3-5 the cost report would fall as the cache warmed.
//
// A free model is unaffected: its input rate is 0 as well. CostReport spells
// the same rule in SQL (COALESCE(NULLIF(cache, 0), input)), and
// TestCostReportPricesAZeroCachePriceAtTheInputRate holds the two together.
func cacheRate(cache, input int64) int64 {
	if cache == 0 {
		return input
	}
	return cache
}

// DayCost is one (calendar day, task, tier) computed cost line
// (CostReport's grouping grain — matching AIRT-WIRE-1's own day × task ×
// tier wire grain exactly, so the usage merge attaches each line to its
// one matching row instead of broadcasting a shared total across every
// tier a task ran on): the priced total for that day/task/tier's calls
// plus how many of them had no matching rate row and so contributed
// nothing to it — unpriced is always a visible count, never a silent 0
// (global constraint: cost is transparency, never a gate).
type DayCost struct {
	Day           time.Time
	Task          Task
	Tier          Tier
	CostMicroUSD  int64
	UnpricedCalls int64
}

// SeedModelRates is the source-constant seed price sheet: the cloud
// providers' published per-MTok sheet prices for the models this repo's
// example routing config (config/ai-routing.example.yaml) binds, plus
// explicit all-zero rows for the local/offline providers so a local
// deployment's cost reads as an honest 0, never "no data" (a call with
// no rate row is UNPRICED, which is a materially different signal from
// FREE — see CostReport).
//
// This is operator-editable seed data, not a live price feed: it is the
// starting price sheet a fresh workspace is seeded with (see
// SeedWorkspaceDefaultsTx), not something this package refreshes from a
// vendor API. An operator who changes provider pricing, adds a model, or
// disagrees with a starting number edits the ai_model_rate table (a new
// effective-dated row, fx_rate-style) — SeedModelRates itself only ever
// changes when a NEW deployment needs a NEW starting point.
//
// effective is the day every seeded row's effective_date carries — the
// caller's "as of" anchor (typically the day the seed runs).
func SeedModelRates(effective time.Time) []ModelRate {
	day := storekit.AsDate(effective)
	rates := vendorSheetRates(day)
	rates = append(rates, brokerSheetRates(day)...)
	return append(rates, localZeroRates(day)...)
}

// rateOn is one price line effective on day, in micro-USD per million
// tokens for each of the four billed buckets.
func rateOn(day time.Time, provider, model string, in, out, cacheRead, cacheWrite int64) ModelRate {
	return ModelRate{
		Provider: provider, ModelID: model,
		InputPerMTokMicroUSD: in, OutputPerMTokMicroUSD: out,
		CacheReadPerMTokMicroUSD: cacheRead, CacheWritePerMTokMicroUSD: cacheWrite,
		EffectiveDate: day, Lane: LaneChat,
	}
}

// withLongContext gives r a second price band for calls whose prompt is longer
// than above tokens, in micro-USD per million tokens like rateOn's.
func withLongContext(r ModelRate, above int, in, out, cacheRead, cacheWrite int64) ModelRate {
	r.LongContext = &ContextBand{
		AboveTokens:          above,
		InputPerMTokMicroUSD: in, OutputPerMTokMicroUSD: out,
		CacheReadPerMTokMicroUSD: cacheRead, CacheWritePerMTokMicroUSD: cacheWrite,
	}
	return r
}

// embedOn is rateOn for the embeddings lane. A separate constructor rather than
// a lane argument on every call: the chat rows outnumber the embedding rows six
// to one, and a positional lane on each of them is a column of noise in which
// the one row that differs stops standing out.
//
// Embeddings have no output and no cache, so those buckets are not offered.
func embedOn(day time.Time, provider, model string, in int64) ModelRate {
	r := rateOn(day, provider, model, in, 0, 0, 0)
	r.Lane = LaneEmbeddings
	return r
}

// decideOn is rateOn for the decisions lane. A decision bills its input alone:
// the lane records no output tokens, so no output or cache price is offered.
func decideOn(day time.Time, provider, model string, in int64) ModelRate {
	r := rateOn(day, provider, model, in, 0, 0, 0)
	r.Lane = LaneDecisions
	return r
}

// vendorSheetRates are the cloud vendors' own published per-MTok sheet
// prices, read from each vendor's native pricing page for the models
// config/ai-routing.example.yaml binds directly on that vendor's API.
func vendorSheetRates(day time.Time) []ModelRate {
	return []ModelRate{
		// Anthropic (native Messages API sheet prices, verified 2026-07-20;
		// sonnet-4-6 reconfirmed unchanged 2026-09-24 at $3/$15, $0.30 cache
		// read, $3.75 five-minute cache write, one flat rate across its 1M
		// window): cache read = 0.1x input, cache write = 1.25x input, matching
		// Anthropic's published prompt-caching multipliers across the family.
		rateOn(day, providerAnthropic, "claude-opus-4-8", 5_000_000, 25_000_000, 500_000, 6_250_000),
		rateOn(day, providerAnthropic, "claude-sonnet-4-6", 3_000_000, 15_000_000, 300_000, 3_750_000),
		// claude-haiku-4-5-20251001 is the exact dated snapshot id
		// config/ai-routing.example.yaml's commented cheap_cloud binding
		// uses — Anthropic prices per model family regardless of snapshot
		// date, so the undated family's sheet price applies verbatim.
		rateOn(day, providerAnthropic, "claude-haiku-4-5-20251001", 1_000_000, 5_000_000, 100_000, 1_250_000),
		// The 5.5 family, per Anthropic's pricing page: Haiku bills a prompt over 100k at the upper band.
		rateOn(day, providerAnthropic, "claude-opus-5-5", 4_000_000, 20_000_000, 200_000, 5_000_000),
		rateOn(day, providerAnthropic, claudeSonnet55, 2_000_000, 10_000_000, 100_000, 2_500_000),
		withLongContext(rateOn(day, providerAnthropic, "claude-haiku-5-5", 100_000, 500_000, 10_000, 125_000),
			100_000, 500_000, 2_500_000, 50_000, 625_000),

		// Gemini: cache read = 0.1x input; Gemini's implicit context caching
		// carries no separate write charge. Prices are
		// config/ai-routing.example.yaml's default bindings — premium
		// (gemini-3.6-flash), cheap_cloud (gemini-3.1-flash-lite) and frontier
		// (gemini-3.1-pro-preview). Both Flash rows are flat: their rate does
		// not vary with prompt size, so what is seeded is what a call of any
		// length pays. This CORRECTS the 2026-07-20 note that had them carrying
		// a >200k tier — that is Pro's pricing shape, ascribed to the Flash rows
		// in error; reconfirmed against the live sheet 2026-08-12.
		rateOn(day, providerGemini, "gemini-3.5-flash", 1_500_000, 9_000_000, 150_000, 0),
		// 3.6-flash is priced at half the 3.5 rate through 2026-12-31 and at the 3.5
		// rate from 2027-01-01; the step is an effective-dated row an operator adds.
		rateOn(day, providerGemini, "gemini-3.6-flash", 750_000, 3_750_000, 75_000, 0),
		geminiStandardRate(day, gemini38Flash),
		rateOn(day, providerGemini, "gemini-3.1-flash-lite", 250_000, 1_500_000, 25_000, 0),
		rateOn(day, providerGemini, "gemini-3.5-flash-lite", 300_000, 2_500_000, 30_000, 0),
		// gemini-3.1-pro-preview is the example file's frontier binding. It is
		// the only Gemini model here whose rate varies with prompt size
		// (verified 2026-08-12). It costs $2.00/$12.00 per MTok up to 200k
		// prompt tokens and $4.00/$18.00 above, cache read at 0.1x input.
		// Above 200k every token pays the higher band.
		withLongContext(rateOn(day, providerGemini, gemini31ProPreview, 2_000_000, 12_000_000, 200_000, 0),
			200_000, 4_000_000, 18_000_000, 400_000, 0),

		// OpenAI: config/ai-routing.example.yaml's commented cheap_cloud
		// binding names "gpt-5-mini", which no longer appears on OpenAI's
		// current published price sheet (verified 2026-07-20) — priced here
		// at the closest current same-family sheet entry, gpt-5.4-mini
		// ($0.75 / $4.50 per MTok, cached input $0.075/MTok, no separate
		// cache-write charge). NEEDS OPERATOR CONFIRMATION: an operator who
		// actually binds gpt-5-mini (or a newer gpt-5.x-mini) should verify
		// against https://developers.openai.com/api/docs/pricing and correct
		// this row (or add the exact model id they bind) before relying on
		// the reported cost.
		rateOn(day, providerOpenAI, "gpt-5-mini", 750_000, 4_500_000, 75_000, 0),

		// Gemini embeddings: config/ai-routing.example.yaml's default
		// embeddings binding (`{ provider: gemini, model:
		// gemini-embedding-001 }`). Embeddings have no output and no cache
		// — only the input rate is nonzero. NEEDS OPERATOR CONFIRMATION:
		// gemini-embedding-001 is priced here at $0.15/MTok input (verified
		// 2026-07-20 against https://ai.google.dev/gemini-api/docs/pricing);
		// an operator relying on this cost should reconfirm against the
		// live sheet the same way the gpt-5-mini row above asks for.
		embedOn(day, providerGemini, "gemini-embedding-001", 150_000),

		// Gemini on Vertex AI: the same models at the gemini rows' rates. NEEDS
		// OPERATOR CONFIRMATION against the Vertex sheet for the bound location.
		rateOn(day, providerGeminiVertex, "gemini-3.5-flash", 1_500_000, 9_000_000, 150_000, 0),
		rateOn(day, providerGeminiVertex, "gemini-3.6-flash", 750_000, 3_750_000, 75_000, 0),
		rateOn(day, providerGeminiVertex, gemini38Flash, 750_000, 3_750_000, 75_000, 0),
		rateOn(day, providerGeminiVertex, "gemini-3.1-flash-lite", 250_000, 1_500_000, 25_000, 0),
		rateOn(day, providerGeminiVertex, "gemini-3.5-flash-lite", 300_000, 2_500_000, 30_000, 0),
		withLongContext(rateOn(day, providerGeminiVertex, gemini31ProPreview, 2_000_000, 12_000_000, 200_000, 0),
			200_000, 4_000_000, 18_000_000, 400_000, 0),
		embedOn(day, providerGeminiVertex, "gemini-embedding-001", 150_000),
		// TypeSafe's own API serves the model the broker resells as
		// typesafe/jev-1.13, seeded at the broker's rate (below) as the owner
		// set it 2026-09-25. jev-latest names whichever release is current, so
		// it carries the same row until a release is priced apart.
		decideOn(day, providerJev, "jev-1.13.0", 42_000),
		decideOn(day, providerJev, "jev-latest", 42_000),
		// Google's Decisions API page, read 2026-11-14: $0.10 per MTok input, output free.
		decideOn(day, providerGeminiDecision, geminiDecisionModel, 100_000),
		// Google standard tier, read 2026-12-18, https://aistudio.google.com/docs/pricing. Output includes thinking.
		decideOn(day, providerGeminiDecision, geminiDecisionTwo, 100_000),
		geminiStandardRate(day, geminiHydrogen),
		geminiStandardRate(day, geminiHelium),
	}
}

// Google standard pricing applies on the effective day. Keep future rates
// out of as-of lookups, including evaluation runs on historical inputs.
func geminiStandardRate(day time.Time, id string) ModelRate {
	if id == gemini38Flash {
		if day.Before(flashStandardDay) {
			return rateOn(day, providerGemini, id, 750_000, 3_750_000, 75_000, 0)
		}
		return rateOn(day, providerGemini, id, 1_500_000, 7_500_000, 150_000, 0)
	}
	var write int64
	if !day.Before(geminiWriteDay) {
		write = 1_875_000
	}
	return rateOn(day, providerGemini, id, 1_500_000, 7_500_000, 75_000, write)
}

var (
	flashStandardDay = time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	geminiWriteDay   = time.Date(2027, 1, 12, 0, 0, 0, 0, time.UTC)
)

// brokerSheetRates price the models reached through the generic
// openai_compatible adapter (config/ai-routing.openrouter.example.yaml).
// Read from OpenRouter's own catalog — https://openrouter.ai/api/v1/models,
// per-token prices scaled by 1e12 — on 2026-07-31. Every model the example
// names is here, the commented jurisdiction alternates included: the file
// presents them as one-line swaps, and a swap must not silently turn the
// cost report UNPRICED. Only the two Anthropic rows publish a cache-WRITE
// price; that column is 0 for every other entry, which is the vendor
// declining to charge separately for the write rather than a gap here.
//
// These rows are keyed on the GENERIC provider name, because that is what a
// call on this adapter reports. An operator who points openai_compatible at
// a different broker serving the same model id inherits OpenRouter's price
// and should correct the row the same fx_rate-style way they'd correct any
// other.
func brokerSheetRates(day time.Time) []ModelRate {
	return []ModelRate{
		rateOn(day, providerOpenAICompatible, "mistralai/ministral-8b-2512", 150_000, 150_000, 15_000, 0),
		rateOn(day, providerOpenAICompatible, "mistralai/ministral-14b-2512", 200_000, 200_000, 20_000, 0),
		rateOn(day, providerOpenAICompatible, "mistralai/mistral-small-3.2-24b-instruct", 100_000, 300_000, 10_000, 0),
		rateOn(day, providerOpenAICompatible, "mistralai/mistral-large-2512", 500_000, 1_500_000, 50_000, 0),
		// Read 2026-09-23, after the block above: mistral-large-2512 had lost
		// every upstream endpoint by then and these two are what the presets
		// bind in its place. medium-3-5's cache column is 0 because Mistral
		// publishes no cached-input price, so a cached token it reports prices
		// at the input rate: no discount, rather than an unpriced one.
		rateOn(day, providerOpenAICompatible, "mistralai/mistral-small-2603", 150_000, 600_000, 15_000, 0),
		rateOn(day, providerOpenAICompatible, "mistralai/mistral-medium-3-5", 1_500_000, 7_500_000, 0, 0),
		// Read 2026-12-01 from the broker's catalog: the default endpoint's price,
		// which the EU endpoint bills about 10% above.
		rateOn(day, providerOpenAICompatible, "mistralai/mistral-large-4-0", 700_000, 2_100_000, 70_000, 0),
		rateOn(day, providerOpenAICompatible, "deepseek/deepseek-v4-flash", 140_000, 280_000, 28_000, 0),
		// Read 2026-12-05 from the broker's catalog: the endpoint that served the
		// certification, one of several hosts at different prices.
		rateOn(day, providerOpenAICompatible, "deepseek/deepseek-v4.1-flash", 103_000, 600_000, 8_000, 0),
		rateOn(day, providerOpenAICompatible, "z-ai/glm-5.2", 966_000, 3_036_000, 179_400, 0),
		rateOn(day, providerOpenAICompatible, "nvidia/nemotron-3-ultra-550b-a55b", 600_000, 3_600_000, 200_000, 0),
		rateOn(day, providerOpenAICompatible, "openai/gpt-oss-20b", 30_000, 130_000, 30_000, 0),
		// Gemma 4, each row one broker endpoint's prices. The 26B row is the
		// endpoint that also lists a cache-read price. The 31B endpoint lists
		// none, so 0 there is "no cache discount".
		rateOn(day, providerOpenAICompatible, "google/gemma-4-26b-a4b-it", 67_500, 225_000, 37_500, 0),
		rateOn(day, providerOpenAICompatible, "google/gemma-4-31b-it", 200_000, 400_000, 0, 0),
		// gpt-oss-120b publishes no cached-input price, unlike its 20b
		// sibling; 0 here is "no cache discount", and the uncached input rate
		// is what a call actually pays.
		rateOn(day, providerOpenAICompatible, "openai/gpt-oss-120b", 37_000, 170_000, 0, 0),
		// Anthropic reached through the broker rather than its native adapter.
		// The ids differ from the native rows above — the broker spells a vendor
		// prefix and a dotted version where the native API takes a dated snapshot
		// — so these are separate rows rather than duplicates: a call on this
		// adapter reports the broker's id, and an id with no row prices as a
		// visible unpriced count instead of a dollar figure.
		//
		// Sonnet is 4.6, read from the catalog 2026-09-24. It replaced a
		// 4.5 row nothing bound. The catalog prices 4.5 at double above 200k
		// prompt tokens, where 4.6 is flat across its window.
		// Read 2026-10-12 from the broker's catalog, for the GPT-6 family that
		// config/presets/openrouter_openai.yaml binds. Unlike the Mistral rows,
		// OpenAI publishes a cache-write price, so that column is nonzero.
		rateOn(day, providerOpenAICompatible, "openai/gpt-6-luna", 100_000, 500_000, 10_000, 125_000),
		rateOn(day, providerOpenAICompatible, "openai/gpt-6-sol", 2_000_000, 10_000_000, 200_000, 2_500_000),
		rateOn(day, providerOpenAICompatible, "openai/gpt-6.1-sol", 2_000_000, 10_000_000, 100_000, 2_500_000),
		// Read 2026-12-01 from the broker's catalog; it lists no cache-write price.
		rateOn(day, providerOpenAICompatible, "openai/gpt-5.4-mini", 750_000, 4_500_000, 75_000, 0),
		rateOn(day, providerOpenAICompatible, "anthropic/claude-haiku-4.5", 1_000_000, 5_000_000, 100_000, 1_250_000),
		rateOn(day, providerOpenAICompatible, "anthropic/claude-sonnet-4.6", 3_000_000, 15_000_000, 300_000, 3_750_000),
		// Embedding lanes have no output and no cache — only input is nonzero.
		embedOn(day, providerOpenAICompatible, "mistralai/mistral-embed-2312", 100_000),
		embedOn(day, providerOpenAICompatible, "baai/bge-m3", 10_000),
		// The spelling the grounding-floor registry measured, priced like the one above.
		embedOn(day, providerOpenAICompatible, "BAAI/bge-m3", 10_000),
		embedOn(day, providerOpenAICompatible, "openai/text-embedding-3-small", 20_000),
		embedOn(day, providerOpenAICompatible, "openai/text-embedding-3-large", 130_000),
		// Read 2026-09-25 from the decisions endpoint's own usage.cost: one call
		// of 425 input tokens cost $0.00001785, which is $0.042 per million
		// input tokens exactly. Keyed on the configured id, which is what a
		// decision row names; the endpoint serves a dated snapshot of it. A
		// self-hosted jev_compatible model is seeded no rate: the operator sets
		// one, or it shows unpriced.
		decideOn(day, providerJevCompatible, "typesafe/jev-1.13", 42_000),
	}
}

// localZeroRates are the local/offline providers' explicit zero rows, so a
// local deployment prices as an honest 0, never "unpriced". Keyed on each
// provider's own unbound-tier default model id (selectbrain.go) — an
// operator who binds a different local model adds their own zero row the
// same fx_rate-style way they'd correct any other price.
func localZeroRates(day time.Time) []ModelRate {
	return []ModelRate{
		rateOn(day, providerOllama, defaultOllamaModel, 0, 0, 0, 0),
		rateOn(day, providerVLLM, defaultVLLMModel, 0, 0, 0, 0),
		// bge-m3 is the local embedding model config/ai-routing.example.yaml
		// names for a fully-local embedder (`{ provider: ollama, model:
		// bge-m3 }`, ADR-0012's local-embed alternative) — a distinct model
		// id from defaultOllamaModel above (that one is the unbound CHAT
		// tier's default, gemma3, which is not an embedding model), so it
		// needs its own explicit zero row.
		embedOn(day, providerOllama, "bge-m3", 0),
		// The offline fake provider carries no model id of its own — a
		// binding that omits `model:` (the common case: `{provider: fake}`)
		// resolves to model_id "" (routeMeta.model = cfg.Model, unmodified).
		rateOn(day, ProviderFake, "", 0, 0, 0, 0),
	}
}

// uncachedTokensIn answers the plain prompt bucket: TokensIn is cache-inclusive
// (model.Response's pinned contract), already counting both a cache READ and a
// cache CREATE, so the bucket that prices at the ordinary input rate is what is
// left after subtracting both.
//
// It is a function rather than a line inside PriceCall because the exposition
// splits tokens into the same four disjoint classes, and the two must agree:
// a metrics split that used TokensIn whole would double-count cached input in
// sum by (direction) — silently, since both halves are plausible numbers.
//
// Floored at 0 so a provider reporting cached tokens above TokensIn — a
// defensive case, not a contract violation this package should trust blindly —
// never prices, or counts, a negative number of tokens.
func uncachedTokensIn(tokensIn, cached, cacheWrite int) int {
	uncached := tokensIn - cached - cacheWrite
	if uncached < 0 {
		return 0
	}
	return uncached
}
