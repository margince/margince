// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The deep read's DB-less debug facade: the worker's crawl→extract→merge
// spine run in memory for the `worker siteread` subcommand, with every
// intermediate the production path keeps to itself — per-page findings,
// merge decisions, model-call telemetry — surfaced in one report. No
// dossier, no staging, no approvals: the report ends where stage()
// would begin, carrying the exact proposal payload staging would
// marshal. Tuning extraction quality needs this visibility; the SPA's
// dossier only shows what SURVIVED.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/margince/margince/backend/internal/compose/siterank"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/webread"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// SiteReadDebugOptions configures one debug read. Brain is
// caller-selected (a routed config, a direct model override, or the
// offline fake) — the facade never picks a model itself.
type SiteReadDebugOptions struct {
	SeedURL string
	Caps    CrawlCaps
	Brain   completer
	// FactBrain serves the page-parallel fact lane (nil ⇒ Brain).
	FactBrain completer
	// TriageBrain serves the domain-triage classification (nil ⇒ FactBrain,
	// then Brain). Its own lane on purpose: the classifier rides a cheap-first
	// ladder in production, and tuning its prompt against the profile lane's
	// premium-only binding would tune it against a model that never runs it.
	TriageBrain completer
	// IncludePageText carries each fetched page's reduced text into the
	// report (DebugPage.Text) — for the --dump-pages flag; off by default
	// because page text dwarfs everything else in the JSON.
	IncludePageText bool
	// Progress (may be nil) fires at phase boundaries — after the crawl
	// and after each corpus chunk — the CLI's live status line.
	Progress func(phase string, done, total int)
}

// SiteReadDebugReport is the whole run, machine-readable. Arrays follow
// the deterministic crawl/merge order, so two runs of the same site
// diff cleanly field by field.
type SiteReadDebugReport struct {
	SeedURL    string                     `json:"seed_url"`
	Caps       DebugCaps                  `json:"caps"`
	Crawl      DebugCrawl                 `json:"crawl"`
	Extraction DebugExtraction            `json:"extraction"`
	ModelCalls []DebugModelCall           `json:"model_calls"`
	Proposal   *contacts.DeepReadProposal `json:"proposal"`
	// Logo is what the visual-identity lane made of the seed page's
	// declarations for the WIDE slot, and LogoIcon for the square badge beside
	// it. The debug run resolves and normalizes exactly as the cold-start
	// worker does but stores nothing — it is DB-less and blob-less. An
	// enrichment read of an existing company stores the wide mark only,
	// on the terms resolveLogo states.
	Logo     DebugLogo `json:"logo"`
	LogoIcon DebugLogo `json:"logo_icon"`
	// ModelLaneError mirrors the worker's degraded-to-partial path: the
	// extraction error that stopped the model lane midway, empty when
	// every page got its passes.
	ModelLaneError string `json:"model_lane_error,omitempty"`
	// Warnings are debug-only quality signals (legal-page conflicts, a
	// legal name foreign to the domain) — advice for the human tuning
	// the read, never part of the production outcome.
	Warnings []string `json:"warnings,omitempty"`
	// ExtractionDurationMs is the parallel extraction's wall clock —
	// with the crawl duration, the read's whole latency story.
	ExtractionDurationMs int64 `json:"extraction_duration_ms"`
	// Triage is what the domain-triage classifier made of the landing page.
	// It is reported for EVERY debug run, including seeds that would never be
	// triaged in production, because tuning that prompt is the whole reason to
	// point this tool at a personal domain or a mailbox vendor.
	Triage DebugTriage `json:"triage"`
}

// DebugTriage is the seed-page classification and what it would have cost.
type DebugTriage struct {
	Kind       string  `json:"kind"`
	Confidence float64 `json:"confidence"`
	Reason     string  `json:"reason"`
	// Aborts reports whether this verdict would have stopped the crawl after
	// the landing page — the saving the classifier exists to buy.
	Aborts bool `json:"aborts"`
	// Error is the classification call's own failure, if it had one. A failed
	// classification is not a failed read: production falls through to the
	// full crawl, and so does this.
	Error string `json:"error,omitempty"`
}

// RunSiteReadDebug runs one full deep read in memory and reports every
// intermediate. Only a failed seed page fails the run — like the worker,
// a midway model-lane death degrades to a partial report.
func RunSiteReadDebug(ctx context.Context, opts SiteReadDebugOptions) (SiteReadDebugReport, error) {
	fetcher := webread.New()
	return siteReadDebugRun(ctx, opts, newSiteCrawler(fetcher, opts.Caps), fetcher, fetcher)
}

// siteReadDebugRun is the seam unit tests drive with an in-memory site;
// production enters through RunSiteReadDebug's real fetcher. A nil pageFetch
// or logoFetch leaves that lane out of the report, the way a test that is
// asserting about the model lanes does.
func siteReadDebugRun(ctx context.Context, opts SiteReadDebugOptions, crawler *siteCrawler, pageFetch PageFetcher, logoFetch assetFetcher) (SiteReadDebugReport, error) {
	if opts.Brain == nil {
		return SiteReadDebugReport{}, errors.New("siteread debug: no brain configured")
	}
	caps := opts.Caps.withDefaults()
	log := &callLog{}
	rec, recFacts, recTriage := recordingLanes(opts, log)
	var dropped []DebugDrop
	extract := evidenceExtractor{fetch: pageFetch, brain: rec, factBrain: recFacts, drops: func(sourceURL string, d droppedFinding) {
		dropped = append(dropped, DebugDrop{
			PageURL: sourceURL, Lane: d.Lane, Field: d.Field, Value: d.Value,
			EvidenceSnippet: d.EvidenceSnippet, Reason: d.Reason,
		})
	}}

	report := SiteReadDebugReport{
		SeedURL: opts.SeedURL,
		Caps:    DebugCaps{MaxPages: caps.MaxPages, MaxBytes: caps.MaxBytes, WallMs: caps.Wall.Milliseconds()},
	}

	start := time.Now()
	crawl, extraction, err := crawlAndExtract(ctx, crawler, extract, opts.SeedURL, func(phase string, pages []crawlPage) {
		if opts.Progress != nil {
			// The total is unknowable mid-crawl (pages stream in); done
			// alone is the honest signal.
			done := len(pages)
			opts.Progress(phase, done, done)
		}
	}, nil)
	if err != nil {
		return SiteReadDebugReport{}, err
	}
	// Crawl and extraction overlap: ExtractionDurationMs is the whole
	// overlapped run, Crawl.DurationMs the crawl's own share within it —
	// they no longer sum.
	report.ExtractionDurationMs = time.Since(start).Milliseconds()
	crawlMs := extraction.crawlMs
	if extraction.err != nil {
		report.ModelLaneError = extraction.err.Error()
	}
	report.Crawl = debugCrawl(crawl, crawl.Pages, opts.IncludePageText, crawlMs)
	if len(crawl.Pages) > 0 {
		report.Triage = debugTriage(ctx, recTriage, crawl.Pages[0])
	}
	if logoFetch != nil {
		logoSeed := crawl.SeedURL
		if logoSeed == "" {
			logoSeed = opts.SeedURL
		}
		marks := resolveCompanyMarks(ctx, logoFetch, logoSeed, crawl.SeedAssets)
		report.Logo = debugLogo(marks.Wide, marks.WideAttempts)
		report.LogoIcon = debugLogo(marks.Icon, marks.IconAttempts)
	}

	// Read the cause before the enrichment rewrites the census the gate judged.
	legalWarning := legalAbstentionOf(extraction.merged.entities, extraction.legalCensusIncomplete).warning()
	kinds := pageKindsOf(crawl.Pages)
	mergedFields, abstained, legalDrops := applyLegalGate(extraction.fields, extraction.merged.entities, kinds, extraction.legalCensusIncomplete)
	// What the census proved fills what the profile lane's excerpt missed.
	mergedFields = fillLegalTrioFromCensus(mergedFields, extraction.merged.entities, kinds, abstained)
	extraction.merged.entities = enrichLegalEntitiesFromProfile(extraction.merged.entities, mergedFields)
	extract.reportDrops(ctx, laneLegal, legalDrops)
	if legalWarning != "" {
		report.Warnings = append(report.Warnings, legalWarning)
	}
	report.Extraction = DebugExtraction{
		Fields:        debugFields(mergedFields),
		Facts:         debugFacts(extraction.merged.facts),
		Contacts:      debugContacts(extraction.merged.contacts),
		LegalEntities: debugLegalEntities(extraction.merged.entities),
		Dropped:       dropped,
	}
	report.ModelCalls = log.calls
	report.Proposal = debugProposal(opts.SeedURL, mergedFields, extraction.merged.facts)
	if warning := wrongCompanySignal(opts.SeedURL, mergedFields); warning != "" {
		report.Warnings = append(report.Warnings, warning)
	}
	return report, nil
}

// recordingLanes wraps each of the run's three model lanes in the report's
// per-call telemetry, applying the fall-through SiteReadDebugOptions
// documents: an unset fact lane borrows the profile brain, an unset triage
// lane borrows the fact lane's. All three share one call log, so the report
// lists the calls of the whole run in the order they returned.
func recordingLanes(opts SiteReadDebugOptions, log *callLog) (profile, facts, triage *recordingBrain) {
	profile = &recordingBrain{inner: opts.Brain, log: log}
	factInner := opts.FactBrain
	if factInner == nil {
		factInner = opts.Brain
	}
	facts = &recordingBrain{inner: factInner, log: log}
	triageInner := opts.TriageBrain
	if triageInner == nil {
		triageInner = factInner
	}
	triage = &recordingBrain{inner: triageInner, log: log}
	return profile, facts, triage
}

// debugTriage runs the domain-triage classifier over the landing page the crawl
// already read. It classifies AFTER the fact here rather than before, because a
// debug run wants the whole read regardless of the verdict — what it reports is
// what production WOULD have decided.
func debugTriage(ctx context.Context, brain completer, seed crawlPage) DebugTriage {
	// English rather than the installation's base language, because this probe
	// is deliberately DB-less (see SiteReadDebugBrain) and has no pool to read
	// the setting through. The report says what production WOULD have decided
	// about the KIND, which is an enum and identical either way; only the
	// reason sentence comes back in a different language than a production run
	// would have written it.
	req := triageRequest(seed, string(textlang.English))
	// The same validated call classifySeed makes. Without it a malformed reply
	// is retried in production and downgraded to `unclear` here, so the report
	// would show a verdict production never reached.
	resp, err := ai.Ask(ctx, brain, req, triageShapeValid)
	if err != nil {
		return DebugTriage{Kind: siteKindUnclear, Error: err.Error()}
	}
	verdict := gateTriageVerdict(resp.Text)
	return DebugTriage{
		Kind:       verdict.Kind,
		Confidence: float64(verdict.Confidence),
		Reason:     verdict.Reason,
		Aborts:     verdict.Aborts(),
	}
}

// recordingBrain decorates the injected brain with per-call telemetry
// for the debug report. Calls arrive from the concurrent fan-out, so
// the record is mutex-guarded and the page attribution is recovered
// from the request itself; production never sees this type.
type recordingBrain struct {
	inner completer
	log   *callLog
}

// callLog is the shared, mutex-guarded call record both lane recorders
// append to.
type callLog struct {
	mu    sync.Mutex
	calls []DebugModelCall
}

func (b *recordingBrain) Complete(ctx context.Context, req model.Request) (model.Response, error) {
	start := time.Now()
	resp, err := b.inner.Complete(ctx, req)
	b.record(req, resp, err, time.Since(start))
	return resp, err
}

// CompleteValidated keeps the structured-output pipeline reachable through the
// decorator: without it every caller's ai.Ask would miss on the recorder and
// silently downgrade the call it wraps to a bare one.
func (b *recordingBrain) CompleteValidated(ctx context.Context, req model.Request, validate ai.Validator) (model.Response, error) {
	start := time.Now()
	resp, err := ai.Ask(ctx, b.inner, req, validate)
	b.record(req, resp, err, time.Since(start))
	return resp, err
}

func (b *recordingBrain) record(req model.Request, resp model.Response, err error, dur time.Duration) {
	lane := extractionLane(req.System)
	page := pageOfRequest(req)
	if page == "" {
		page = lane // the profile call reads the whole excerpt corpus
	}
	call := DebugModelCall{
		PageURL:      page,
		Lane:         lane,
		LatencyMs:    dur.Milliseconds(),
		InputTokens:  resp.InputTokens,
		OutputTokens: resp.OutputTokens,
	}
	if err != nil {
		call.Error = err.Error()
	}
	b.log.mu.Lock()
	defer b.log.mu.Unlock()
	b.log.calls = append(b.log.calls, call)
}

// pageOfRequest recovers which page a call served from the request's
// own source label ("Page <url>:") — attribution that survives the
// concurrent fan-out, where a mutable shared label would not.
func pageOfRequest(req model.Request) string {
	if len(req.Messages) == 0 {
		return ""
	}
	rest, found := strings.CutPrefix(req.Messages[0].Content, "Page ")
	if !found {
		return ""
	}
	pageURL, _, found := strings.Cut(rest, ":\n")
	if !found {
		return ""
	}
	return pageURL
}

// SiteReadDebugBrain resolves the subcommand's model selection — exactly one of
// a direct provider:model override or the offline fake — into a Brain plus a
// banner naming what will serve the calls.
//
// There is no routing-FILE option, and this comment said there was: the binding
// is a stored setting now, `--ai-routing` is accepted and ignored, and the debug
// lanes take `--model` or `--ai-fake`. The override builds a one-tier routing config in process, so
// even a pinned model rides the full routed pipeline (structured-output
// retries, budget bands, secret stripping).
//
//nolint:ireturn // the completer seam is the point: three providers (routed, override, fake) behind the one interface every consumer takes.
func SiteReadDebugBrain(modelOverride string, fake bool) (profile, facts, triage completer, banner string, err error) {
	if modelOverride != "" == fake {
		return nil, nil, nil, "", errors.New("pick exactly one of --model, --ai-fake")
	}
	switch {
	case fake:
		client := ai.NewFakeClient()
		return client, client, client, "fake (offline; extraction yields nothing — crawl dry-run)", nil
	default:
		cfg, err := pinnedModelRouting(modelOverride, ai.TaskSiteExtract, ai.TaskSiteFactExtract, ai.TaskSiteTriage)
		if err != nil {
			return nil, nil, nil, "", err
		}
		router, err := ai.NewLocalRouter(cfg)
		if err != nil {
			return nil, nil, nil, "", err
		}
		// One pinned model serves every lane: each task's ladder falls
		// through to the one bound tier.
		lane := func(task ai.Task) completer { return routerBrain{router: router, task: task} }
		return lane(ai.TaskSiteExtract), lane(ai.TaskSiteFactExtract), lane(ai.TaskSiteTriage),
			"model override " + modelOverride, nil
	}
}

// extractionLane names which extraction a call served, recovered from
// the system prompt: the profile lane and the per-page fact lane are
// the deep read's two prompts; the company-fact prompt still serves the
// quick scrape. Each lane's prompt ends with that call's own fence rule,
// which names a per-call nonce, so the lane is recognised by its stable
// PREFIX — an equality test would match nothing.
func extractionLane(system string) string {
	switch {
	case strings.HasPrefix(system, siterank.System):
		return "url_rank"
	case strings.HasPrefix(system, triageSystem):
		return laneTriage
	case strings.HasPrefix(system, profileSystem):
		return laneProfile
	case strings.HasPrefix(system, "You extract company facts from ONE page"):
		return lanePageFacts
	case strings.HasPrefix(system, companyFactsSystem):
		return laneFields
	default:
		return "other"
	}
}

// TaskProbeCompleter is a debug-lane completer that also reports the route that
// served each call. The plain completer seam deliberately hides routing — a
// case must not be able to reason about which tier answered it — but a probe's
// whole job is to REPORT what happened, and "which model actually served this"
// is the first thing a surprising answer is explained by.
type TaskProbeCompleter func(ctx context.Context, req model.Request) (model.Response, ai.RouteInfo, error)

// TaskProbeBrain binds one task to the model that will answer it for the
// `worker aitask` probe, under the same rule SiteReadDebugBrain uses: exactly one
// of a direct provider:model override or the offline fake.
//
// It lives HERE, beside SiteReadDebugBrain, because this file is one of the two
// files that ARE the model-path assembly seam (backend/gates/arch_test.go's
// modelPathAssemblySeam). A probe that built its own router in cmd/ would be a
// third gate, and the invariant is that there are exactly two.
//
// DB-less like its sibling: the probe has no pool, so this is the local router
// — no metering, no budget store, no call tracing. That is what makes a probe
// free to run and is also why it is not a production path.
func TaskProbeBrain(modelSpec string, fake bool, task ai.Task) (TaskProbeCompleter, string, error) {
	selected := 0
	for _, on := range []bool{modelSpec != "", fake} {
		if on {
			selected++
		}
	}
	if selected != 1 {
		return nil, "", errors.New("pick exactly one of --model, --ai-fake")
	}

	if fake {
		client := ai.NewFakeClient()
		return func(ctx context.Context, req model.Request) (model.Response, ai.RouteInfo, error) {
			resp, err := client.Complete(ctx, req)
			return resp, ai.RouteInfo{Provider: string(ai.ProviderFake)}, err
		}, "fake (offline; the seam is driven, nothing is spent)", nil
	}

	cfg, banner, err := taskProbeRouting(modelSpec, task)
	if err != nil {
		return nil, "", err
	}
	// The result cache is disabled for the same reason the certification lane
	// disables it: a probe exists to report what a call DID, and a
	// cache-served repeat would report a call that never happened.
	router, err := ai.NewLocalRouter(cfg, ai.WithoutResultCache())
	if err != nil {
		return nil, "", err
	}
	return func(ctx context.Context, req model.Request) (model.Response, ai.RouteInfo, error) {
		return router.Complete(ctx, task, req)
	}, banner, nil
}

func taskProbeRouting(modelSpec string, task ai.Task) (ai.RoutingConfig, string, error) {
	cfg, err := pinnedModelRouting(modelSpec, task)
	if err != nil {
		return ai.RoutingConfig{}, "", err
	}
	return cfg, "model override " + modelSpec, nil
}

// parseModelSpec reads the `provider:model` spelling every debug lane's --model
// takes. One reader, so the chat lanes and the embed lane cannot come to
// disagree about what a model override looks like.
func parseModelSpec(modelSpec string) (ai.ProviderConfig, error) {
	provider, modelName, found := strings.Cut(modelSpec, ":")
	if !found || provider == "" || modelName == "" {
		return ai.ProviderConfig{}, fmt.Errorf("--model wants provider:model (e.g. anthropic:claude-sonnet-4-6), got %q", modelSpec)
	}
	// A broker or self-hosted provider has no fixed host, and the override has no
	// field to carry one, so it reads the host from <PROVIDER>_BASE_URL.
	host := config.FromOS(strings.ToUpper(provider) + "_BASE_URL")
	// NewLocalRouter runs no ValidateTierBinding, so without this an http host
	// would receive the provider's key in clear.
	if err := ai.ValidateBindingEndpoint("--model "+modelSpec, provider, host); err != nil {
		return ai.ProviderConfig{}, err
	}
	return ai.ProviderConfig{Provider: provider, Model: modelName, BaseURL: host}, nil
}

// pinnedModelRouting turns a provider:model override into a routing config
// binding the override to every tier the named tasks can actually ask for.
//
// Binding one fixed tier does not serve every task: a ladder names the tiers a
// task may use, and a task whose ladder omits that tier reaches no bound rung
// and fails with "no bound tier can serve". The two tasks this cost are the
// sender verdict and the confidentiality verdict — both pinned to
// [local_small] precisely because they read private mail, and both therefore
// the ones an operator most needs to probe when a verdict looks wrong.
//
// Both debug lanes in this file take the same override in the same spelling, so
// it is parsed and validated once: two copies would let `worker siteread` and
// `worker aitask` disagree about what `--model` means.
func pinnedModelRouting(modelSpec string, tasks ...ai.Task) (ai.RoutingConfig, error) {
	binding, err := parseModelSpec(modelSpec)
	if err != nil {
		return ai.RoutingConfig{}, err
	}
	tiers := map[ai.Tier]ai.ProviderConfig{}
	for _, task := range tasks {
		for _, tier := range ai.TaskLadder(task) {
			tiers[tier] = binding
		}
	}
	if len(tiers) == 0 {
		// A caller that named no task still gets a usable probe rather than a
		// router with nothing bound, which would fail on every tier alike.
		tiers[ai.TierCheapCloud] = binding
	}
	cfg := ai.RoutingConfig{
		Profile:    ai.ProfileCloudFrontier,
		Tiers:      tiers,
		Embeddings: ai.EmbeddingsConfig{ProviderConfig: ai.ProviderConfig{Provider: ai.ProviderFake}},
	}
	// Bound to the environment, or a cloud --model cannot run: with a nil lookup
	// cloudKey answers "" for every provider and SelectBrain fails closed with
	// "BYOK key required" — while the key sits in the environment, unread. The
	// retired routing file bound this on the way in (LoadRoutingFile called
	// WithKeys), which is why the gap survived: --model was one of three ways to
	// bind these lanes, and now it is the only one.
	return cfg.WithKeys(config.FromOS), nil
}
