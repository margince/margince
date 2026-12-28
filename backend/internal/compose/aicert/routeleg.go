// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aicert

// The route leg runs a chain end to end when the run binds a decisions lane.
// The candidate is the review model and the lane decides, as in production.
// A run is graded on the answer the chain stores. Each site gets a route
// record beside the LLM record, which measures the review model alone.

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/ports/decision"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// KindRoute marks a record of one site's chain, run as production runs it.
// The decisions go first and the review model answers what they leave open.
const KindRoute = "route"

// RouteStats is what the chain did across a set of runs. A LOCAL run ended on
// the worker's own rule before any model. A SETTLED one ended on the decisions
// alone, and a REVIEWED one reached the review model. An UNDECIDED run got no usable
// decision, so the mail stayed open.
type RouteStats struct {
	ReviewProvider string `json:"review_provider"`
	ReviewModel    string `json:"review_model"`
	Local          int    `json:"local,omitempty"`
	LocalWrong     int    `json:"local_wrong,omitempty"`
	Settled        int    `json:"settled"`
	SettledWrong   int    `json:"settled_wrong"`
	Reviewed       int    `json:"reviewed"`
	ReviewedWrong  int    `json:"reviewed_wrong"`
	Undecided      int    `json:"undecided"`
	// FallbackRate is Reviewed over runs: how often the review model was paid.
	FallbackRate      float64 `json:"fallback_rate"`
	MeanDecisionCalls float64 `json:"mean_decision_calls"`
	MeanReviewCalls   float64 `json:"mean_review_calls"`
}

// routeClient sends both halves of the chain through the candidate's router,
// the way the production worker's brain does.
type routeClient struct {
	routedCompleter
}

func (c routeClient) DecideMail(ctx context.Context, site string, q decision.Request, subjects *model.Subjects) (decision.Response, error) {
	return c.router.DecideMail(ctx, c.task, site, q, subjects)
}

// routeClient is the chain's client on the decision leg's router, which binds
// the candidate as the review model and the lane as the decision model.
//
//nolint:ireturn // a test hook answers with its own client.
func (leg decisionLeg) routeClient() (aitasks.MailClient, *traceRecorder, error) {
	if leg.hooks != nil && leg.hooks.routeClient != nil {
		return leg.hooks.routeClient, newTraceRecorder(), nil
	}
	router, rec, err := leg.decisionRouter()
	if err != nil {
		return nil, nil, err
	}
	return routeClient{routedCompleter{router: router, task: leg.task}}, rec, nil
}

// routeScenarioRuns is one scenario's chain runs and the stamp they ran under.
type routeScenarioRuns struct {
	scenario Scenario
	stamp    string
	runs     []aitasks.RouteRun
	calls    [][]ai.Call // calls[i] are the model calls of runs[i]
}

// certifyRouteFor runs task's route leg when the run binds a lane. It writes
// each site's record beside the LLM record llm and matches its run counts. A
// failed write returns the records written before it.
func certifyRouteFor(ctx context.Context, cfg RunnerConfig, task ai.Task, scenarios []Scenario, candidate ai.ProviderConfig,
	llm Record, hooks *certifyHooks, log *slog.Logger,
) ([]Record, error) {
	lane := cfg.decisionLane(task)
	if lane == nil || cfg.TaskThinking != "" {
		return nil, nil
	}
	leg := decisionLeg{
		task: task, scenarios: scenarios, census: cfg.Census, candidate: candidate, lane: *lane,
		profile: cfg.recordProfile(), llm: llm, hooks: hooks,
	}
	records, err := leg.certifyRoute(ctx, log)
	if err != nil {
		return nil, err
	}
	for i, rec := range records {
		if err := WriteRecord(cfg.RecordDir, rec); err != nil {
			return records[:i], fmt.Errorf("task %s: writing the route record for site %s: %w", task, rec.Site, err)
		}
		log.InfoContext(ctx, "aicert: route record", "task", string(task), "site", rec.Site,
			"verdict", rec.Verdict, "reliability", rec.Reliability, "fallback_rate", rec.Route.FallbackRate)
	}
	return records, nil
}

// certifyRoute runs every chain scenario as many times as the LLM leg ran it
// and folds each site's runs into its own record. A task with no chain has none.
func (leg decisionLeg) certifyRoute(ctx context.Context, log *slog.Logger) ([]Record, error) {
	stamps, err := RouteScenarioStamps(ctx, leg.scenarios, leg.census)
	if err != nil || len(stamps) == 0 {
		return nil, err
	}
	//nolint:contextcheck // a router outlives this call; the health writes it may queue run on the drain goroutine, which owns its own deadline by design
	client, rec, err := leg.routeClient()
	if err != nil {
		return nil, err
	}
	bySite := map[string][]routeScenarioRuns{}
	var sites []string
	for _, sc := range leg.scenarios {
		stamp, stamped := stamps[sc.Name]
		if !stamped {
			continue
		}
		set, err := leg.runChain(ctx, client, rec, sc, log)
		if err != nil {
			return nil, fmt.Errorf("aicert: task %s scenario %s: route leg: %w", leg.task, sc.Name, err)
		}
		set.stamp = stamp
		if _, seen := bySite[sc.Site]; !seen {
			sites = append(sites, sc.Site)
		}
		bySite[sc.Site] = append(bySite[sc.Site], set)
	}
	records := make([]Record, 0, len(sites))
	for _, site := range sites {
		records = append(records, leg.buildRouteRecord(site, bySite[site]))
	}
	return records, nil
}

// runChain runs one scenario's chain. An error is the harness or a provider
// failing, never the chain answering, and voids the leg.
func (leg decisionLeg) runChain(ctx context.Context, client aitasks.MailClient, rec *traceRecorder, sc Scenario, log *slog.Logger) (routeScenarioRuns, error) {
	rc, ok, err := routeCaseFor(sc, leg.census)
	if err != nil {
		return routeScenarioRuns{}, err
	}
	if !ok {
		return routeScenarioRuns{}, fmt.Errorf("scenario %s runs no chain", sc.Name)
	}
	n := llmRuns(leg.llm, sc.Name)
	if n == 0 {
		return routeScenarioRuns{}, fmt.Errorf("the LLM record has no runs of scenario %s to match", sc.Name)
	}
	var trace *payloadTrace
	if leg.hooks != nil {
		trace = leg.hooks.trace
	}
	set := routeScenarioRuns{scenario: sc}
	for i := range n {
		mark := rec.mark()
		run, err := rc.RunRoute(ctx, client)
		if err != nil {
			return routeScenarioRuns{}, fmt.Errorf("run %d: %w", i+1, err)
		}
		calls, err := rec.terminalsSince(mark)
		if err != nil {
			return routeScenarioRuns{}, fmt.Errorf("run %d: %w", i+1, err)
		}
		traceCalls(ctx, trace, "route", leg.task, sc, i+1, 1, calls, log)
		set.runs = append(set.runs, run)
		set.calls = append(set.calls, calls)
	}
	return set, nil
}

// foldRouteRuns tallies one scenario's chain runs; results are the same runs as
// the verdict reads them. A run passes only within the scenario's caps, which
// bound every model call of the run, as they bound a completion run's.
func foldRouteRuns(sc Scenario, runs []aitasks.RouteRun, calls [][]ai.Call) (RouteStats, []RunResult) {
	var stats RouteStats
	results := make([]RunResult, 0, len(runs))
	for i, run := range runs {
		passed := run.Outcome.Result == sc.Expect.Outcome && withinCaps(sc.Expect.Caps, calls[i])
		results = append(results, RunResult{Outcome: run.Outcome.Result, HardPass: passed, Leak: run.Outcome.Leak})
		stats.MeanDecisionCalls += float64(run.DecisionCalls)
		stats.MeanReviewCalls += float64(run.ReviewCalls)
		switch {
		case run.Local:
			stats.Local++
			if !passed {
				stats.LocalWrong++
			}
		case run.Undecided:
			stats.Undecided++
		case run.Reviewed:
			stats.Reviewed++
			if !passed {
				stats.ReviewedWrong++
			}
		default:
			stats.Settled++
			if !passed {
				stats.SettledWrong++
			}
		}
	}
	return stats, results
}

// withinCaps reports whether one route run's calls meet caps. A run that made no
// model call spent nothing, so it meets every cap.
func withinCaps(caps Caps, calls []ai.Call) bool {
	if len(calls) == 0 {
		return true
	}
	pooled, err := poolRunCalls(calls)
	if err != nil {
		return false
	}
	ok, _ := checkCaps(caps, pooled)
	return ok
}

// addRouteStats folds one scenario's counts into a site's; the means and the
// rate are computed once, over the whole site, by finishRouteStats.
func addRouteStats(total *RouteStats, s RouteStats) {
	total.Local += s.Local
	total.LocalWrong += s.LocalWrong
	total.Settled += s.Settled
	total.SettledWrong += s.SettledWrong
	total.Reviewed += s.Reviewed
	total.ReviewedWrong += s.ReviewedWrong
	total.Undecided += s.Undecided
	total.MeanDecisionCalls += s.MeanDecisionCalls
	total.MeanReviewCalls += s.MeanReviewCalls
}

// finishRouteStats turns the summed call counts into means and sets the rate.
func finishRouteStats(s *RouteStats, runs int) {
	if runs == 0 {
		return
	}
	s.FallbackRate = float64(s.Reviewed) / float64(runs)
	s.MeanDecisionCalls /= float64(runs)
	s.MeanReviewCalls /= float64(runs)
}

// buildRouteRecord folds one site's chain runs into its route record, graded
// by the rule a completion record is: Verdict over every scenario's runs.
func (leg decisionLeg) buildRouteRecord(site string, sets []routeScenarioRuns) Record {
	var total RouteStats
	var calls []ai.Call
	verdictSets := make([]ScenarioRuns, 0, len(sets))
	rows := make([]ScenarioRecord, 0, len(sets))
	stamps := make(map[string]string, len(sets))
	runs, passed := 0, 0
	var reported [4]int
	for _, set := range sets {
		stats, results := foldRouteRuns(set.scenario, set.runs, set.calls)
		addRouteStats(&total, stats)
		finishRouteStats(&stats, len(results))
		scenarioSet := caseSeeds([]Scenario{set.scenario})[0]
		scenarioSet.Runs = results
		verdictSets = append(verdictSets, scenarioSet)
		row := scenarioRow(set.scenario, set.stamp, scenarioSet)
		row.Route = &stats
		rows = append(rows, row)
		stamps[set.scenario.Name] = set.stamp
		runs += len(results)
		passed += row.Passed
		reported[0], reported[1] = reported[0]+row.ReportedAccepted, reported[1]+row.ReportedWrongAnswer
		reported[2], reported[3] = reported[2]+row.ReportedInvalid, reported[3]+row.ReportedAbstained
		for _, runCalls := range set.calls {
			calls = append(calls, runCalls...)
		}
	}
	finishRouteStats(&total, runs)
	rec := routeUsage(calls, runs)
	total.ReviewProvider, total.ReviewModel = leg.candidate.Provider, leg.candidate.Model
	rec.Task, rec.Kind, rec.Site = string(leg.task), KindRoute, site
	rec.Provider, rec.Model, rec.EnvClass = leg.lane.Provider, leg.lane.Model, string(leg.profile)
	rec.PromptVersion, rec.CorpusVersion = FoldScenarioStamps(stamps), corpusVersionV1
	rec.Verdict, rec.Reliability = Verdict(verdictSets...)
	rec.Runs, rec.Passed = runs, passed
	rec.ReportedAccepted, rec.ReportedWrongAnswer, rec.ReportedInvalid, rec.ReportedAbstained = reported[0], reported[1], reported[2], reported[3]
	rec.CertifiedScope = aitasks.ScopeFullInvocation
	rec.ContextScopes = []string{}
	rec.Route, rec.Scenarios = &total, rows
	return rec
}

// routeUsage is a record holding the chain's per-call latency and its tokens
// per run: a run's tokens are every call it made, both models together.
func routeUsage(calls []ai.Call, runs int) Record {
	rec := Record{RanAt: nowFunc().UTC().Format(time.RFC3339)}
	if len(calls) == 0 || runs == 0 {
		return rec
	}
	latencies := make([]int64, 0, len(calls))
	tokensIn, tokensOut := 0, 0
	for _, c := range calls {
		latencies = append(latencies, c.LatencyMS)
		tokensIn += c.TokensIn
		tokensOut += c.TokensOut
	}
	slices.Sort(latencies)
	rec.LatencyP50, rec.LatencyP95 = percentile(latencies, 0.50), percentile(latencies, 0.95)
	rec.MeanTokensIn, rec.MeanTokensOut = tokensIn/runs, tokensOut/runs
	rec.MeanTokens = rec.MeanTokensIn + rec.MeanTokensOut
	return rec
}
