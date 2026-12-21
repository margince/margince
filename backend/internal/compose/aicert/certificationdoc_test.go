// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aicert_test

// The certification document: what docs/reference/ai-certification.json holds,
// and what docs/reference/ai-certification.md is rendered from.
//
// The page reads the document rather than the trees for the reason mcp-info.md
// reads mcp-info.json: a reader who wants to ask a question this page does not
// answer — which model is fastest at a band we accept, what a provider costs us
// in stale records — gets the same numbers the page shows, and cannot be told
// something the page contradicts. Two renderers over one document can disagree
// about layout and about nothing else.
//
// A number this document leaves out is a number no analysis can recover, so it
// carries the measurements whole and leaves the judging to its readers. It
// holds no timestamp: a generated file that changes when nothing else did makes
// a drift gate fail for the passage of time, and teaches everyone to regenerate
// without reading.

import (
	"cmp"
	"encoding/json"
	"math"
	"path/filepath"
	"sort"
	"strings"

	"github.com/margince/margince/backend/internal/compose/aicert"
)

// aiCertDoc is the whole certification surface, in the order the page renders
// it: totals, then what each preset gives an operator, then one row per
// binding, then every shipped site, then the records no site claims.
type aiCertDoc struct {
	Totals aiCertTotals `json:"totals"`
	// Presets come first because that is the order a reader needs them in: an
	// operator picks a preset and inherits its models, so "how did this model
	// do" is a question they can only ask after this field has answered which
	// models are theirs.
	Presets []aiCertPreset `json:"presets"`
	// Families is the same records folded a second way, for a reader who starts
	// from "can I run Margince on Gemini" and has not yet chosen a preset.
	Families  []aiCertFamily    `json:"families"`
	Bindings  []aiCertBinding   `json:"bindings"`
	Sites     []aiCertSite      `json:"sites"`
	Unclaimed []aiCertUnclaimed `json:"unclaimed_records"`
	// Decisions lists the decision records: each a measurement of the decision lane
	// on one site, which no completion site above claims.
	Decisions []aiCertDecision `json:"decisions"`
	// Routes lists the route records: each one site's chain, run as the worker runs it.
	Routes []aiCertRoute `json:"routes"`
}

type aiCertTotals struct {
	Sites            int `json:"sites"`
	SitesBestCurrent int `json:"sites_best_current"`
	SitesBestPartial int `json:"sites_best_partial"`
	SitesBestStale   int `json:"sites_best_stale"`
	SitesAbsent      int `json:"sites_absent"`
	Scenarios        int `json:"scenarios"`
	Records          int `json:"records"`
	Bindings         int `json:"bindings"`
	// SelfJudged counts records graded by the model they measured or its family.
	SelfJudged int `json:"self_judged_records"`
}

// aiCertBindingRef is the whole of what a band speaks for. It is a struct
// rather than the page's "provider · model · env" string because a reader
// filtering by provider should not have to split one.
type aiCertBindingRef struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Env      string `json:"env"`
	// ThinkingLevel is part of the binding because it changes how the model
	// answers: a record run at one level is no measurement of another.
	ThinkingLevel string `json:"thinking_level,omitempty"`
}

// label is the binding as the page spells it, and the key a preset's rung is
// matched to a record on, so the two agree on the thinking level or not at all.
func (b aiCertBindingRef) label() string {
	return aicert.BindingLabel(b.Provider, b.Model, b.Env, b.ThinkingLevel)
}

// aiCertBinding is one binding folded over every site it measured.
type aiCertBinding struct {
	Binding      aiCertBindingRef `json:"binding"`
	Sites        int              `json:"sites"`
	SitesCurrent int              `json:"sites_current"`
	SitesPartial int              `json:"sites_partial"`
	SitesStale   int              `json:"sites_stale"`
	Runs         int              `json:"runs"`
	Passed       int              `json:"passed"`
	Reliability  *float64         `json:"reliability"`
	// ReliabilityInterval travels with every Reliability so a reader of the
	// JSON compares intervals, not points. Null when there were no runs.
	ReliabilityInterval *aicert.ReliabilityInterval `json:"reliability_interval"`
	// SlowestP95MS is the highest p95 of any record folded here, never a mean of
	// them: percentiles do not average, and a mean of p95s is a figure nothing
	// measured.
	SlowestP95MS *int64      `json:"slowest_p95_ms"`
	Bands        aiCertBands `json:"bands"`
}

type aiCertBands struct {
	Certified         int `json:"certified"`
	SupportedDegraded int `json:"supported_degraded"`
	NotSupported      int `json:"not_supported"`
	// TooFewRuns counts sites right on every case with too few runs to grade
	// alone (aicert.SiteTooFewRuns); a preset's task grade never reads it.
	TooFewRuns int `json:"too_few_runs"`
}

// aiCertSite is one shipped invocation site: what it is scored against, how
// every binding did on it, and which of those a reader should run today.
type aiCertSite struct {
	Task string `json:"task"`
	Site string `json:"site"`
	Key  string `json:"key"`
	// Scope is the most a run of this site can claim.
	Scope string `json:"scope"`
	// MissingContextScopes is the company context production prepends that no
	// certification run was served, because this lane has no database to
	// assemble it from. Empty for a task whose contract prepends none.
	MissingContextScopes []string `json:"missing_context_scopes"`
	BestState            string   `json:"best_state"`
	// Recommended is the strongest record that still describes what ships, or
	// null when every record here is stale or absent. Its band decides whether
	// it is a model to run or a gap to fill; this names it, and judges nothing.
	Recommended *aiCertPick      `json:"recommended"`
	Scenarios   []aiCertScenario `json:"scenarios"`
	Records     []aiCertRecord   `json:"records"`
}

type aiCertPick struct {
	Binding             aiCertBindingRef            `json:"binding"`
	Band                string                      `json:"band"`
	Runs                int                         `json:"runs"`
	Passed              int                         `json:"passed"`
	Reliability         *float64                    `json:"reliability"`
	ReliabilityInterval *aicert.ReliabilityInterval `json:"reliability_interval"`
	State               string                      `json:"state"`
}

type aiCertScenario struct {
	Name    string `json:"name"`
	Expects string `json:"expects"`
	// GradedBy says whether a judge scores the case's quality ("judge") or its
	// mechanical check grades it alone ("mechanical").
	GradedBy string `json:"graded_by"`
	// File is the case, as a path from the repository root, so a reader of the
	// JSON can open it without knowing where this page sits.
	File string `json:"file"`
}

// aiCertRecord is one binding's measurement of one site. The counts are what
// the site's own validator reported, not a pass/fail split.
type aiCertRecord struct {
	Binding aiCertBindingRef `json:"binding"`
	State   string           `json:"state"`
	Band    string           `json:"band"`
	// Judge is the model that scored the record's answers, empty where every
	// case was checked mechanically: two judges' scores are not one scale.
	Judge string `json:"judge,omitempty"`
	// ScenariosMeasured is null for a record written before per-scenario stamps,
	// which can only be judged whole. Zero would claim it measured nothing.
	ScenariosMeasured   *int                        `json:"scenarios_measured"`
	ScenariosTotal      int                         `json:"scenarios_total"`
	Runs                int                         `json:"runs"`
	Passed              int                         `json:"passed"`
	Reliability         *float64                    `json:"reliability"`
	ReliabilityInterval *aicert.ReliabilityInterval `json:"reliability_interval"`
	LatencyP50MS        *int64                      `json:"latency_p50_ms"`
	LatencyP95MS        *int64                      `json:"latency_p95_ms"`
	Reported            aiCertOutcomes              `json:"reported"`
	StaleReason         string                      `json:"stale_reason"`
	// StaleCause is the same finding a reader can filter on: which half of the
	// stamp moved, rather than a sentence they have to parse. A tool asking
	// "which records went stale because the PRODUCT changed" is asking about
	// prompt_changed, and the prose answer cannot be queried.
	StaleCause *staleCause `json:"stale_cause,omitempty"`
	// SiteThinking is the level this site ran at where the contract moved it
	// off the binding's own, which Binding alone does not say.
	SiteThinking string `json:"site_thinking,omitempty"`
}

// siteLabel is the binding as this site ran on it: a site the contract moved
// off the binding's thinking level is labelled with its own, as the report is.
func (r aiCertRecord) siteLabel() string {
	return aicert.BindingLabel(r.Binding.Provider, r.Binding.Model, r.Binding.Env, cmp.Or(r.SiteThinking, r.Binding.ThinkingLevel))
}

type aiCertOutcomes struct {
	Accepted    int `json:"accepted"`
	WrongAnswer int `json:"wrong_answer"`
	Invalid     int `json:"invalid"`
	Abstained   int `json:"abstained"`
}

type aiCertUnclaimed struct {
	Task    string           `json:"task"`
	Binding aiCertBindingRef `json:"binding"`
	Reason  string           `json:"reason"`
}

// unclaimedReason is why a committed record reaches no row: it is a field of
// the document, which the page renders, rather than prose in the renderer.
const unclaimedReason = "it names no scenario of any site its task ships, so no row above can attribute it"

// buildAICertDoc folds the three trees into the document both files are written
// from. The site order is the page's — tasks alphabetically, each task's sites
// as the census yielded them — so a reader diffing two regenerations sees what
// moved rather than where a map walk landed.
func buildAICertDoc(rows []aicert.ReadinessRow, unclaimed []aicert.Record,
	corpus []aicert.Scenario, records []aicert.Record, contextOwed map[string]bool,
) aiCertDoc {
	scenarios := scenariosBySite(corpus)
	tasks, byTask := aiCertTaskGroups(rows)
	doc := aiCertDoc{Bindings: foldAICertBindings(rows), Sites: []aiCertSite{}, Unclaimed: []aiCertUnclaimed{}}
	for _, task := range tasks {
		for _, siteKey := range siteKeysOf(byTask[task]) {
			doc.Sites = append(doc.Sites, buildAICertSite(siteKey, byTask[task], scenarios[siteKey], contextOwed[task]))
		}
	}
	for _, rec := range unclaimed {
		doc.Unclaimed = append(doc.Unclaimed, aiCertUnclaimed{
			Task: rec.Task, Binding: bindingRefOf(rec), Reason: unclaimedReason,
		})
	}
	doc.Totals = aiCertTotals{
		Sites: len(doc.Sites), Scenarios: len(corpus), Records: len(records), Bindings: len(doc.Bindings),
	}
	for _, rec := range records {
		if rec.SelfJudged {
			doc.Totals.SelfJudged++
		}
	}
	for _, site := range doc.Sites {
		switch site.BestState {
		case aicert.StatusCurrent:
			doc.Totals.SitesBestCurrent++
		case aicert.StatusPartial:
			doc.Totals.SitesBestPartial++
		case aicert.StatusStale:
			doc.Totals.SitesBestStale++
		default:
			doc.Totals.SitesAbsent++
		}
	}
	return doc
}

func buildAICertSite(siteKey string, taskRows []aicert.ReadinessRow, cases []aicert.Scenario, contextOwed bool) aiCertSite {
	var mine []aicert.ReadinessRow
	for _, row := range taskRows {
		if row.SiteKey() == siteKey {
			mine = append(mine, row)
		}
	}
	site := aiCertSite{
		Task: string(mine[0].Site.Task), Site: mine[0].Site.Variant, Key: siteKey,
		Scope: mine[0].Scope, MissingContextScopes: []string{},
		BestState: bestStateOf(mine), Scenarios: []aiCertScenario{}, Records: []aiCertRecord{},
	}
	for _, sc := range cases {
		site.Scenarios = append(site.Scenarios, aiCertScenario{
			Name: sc.Name, Expects: sc.Expect.Outcome, GradedBy: gradedByOf(sc), File: repoPathOf(sc),
		})
	}
	for _, row := range mine {
		if !row.Certified {
			continue
		}
		if contextOwed {
			site.MissingContextScopes = foldContextScopes(site.MissingContextScopes, row.Record)
		}
		site.Records = append(site.Records, buildAICertRecord(row, len(site.Scenarios)))
	}
	site.Recommended = pickAICertRecord(site.Records)
	return site
}

// buildAICertRecord takes the denominator from the site's corpus rather than
// from the record's own Standing: a record written before per-scenario stamps
// reports no counts at all, and publishing its zero would say the site ships no
// test cases three fields above the list of them.
func buildAICertRecord(row aicert.ReadinessRow, siteScenarios int) aiCertRecord {
	rec := aiCertRecord{
		Binding: bindingRefOf(row.Record), State: row.Status(), Band: row.Tally.Verdict, Judge: row.Record.JudgeServedModel,
		ScenariosTotal: siteScenarios, Runs: row.Tally.Runs, Passed: row.Tally.Passed,
		Reliability:         ratio(row.Tally.Passed, row.Tally.Runs),
		ReliabilityInterval: aicert.ReliabilityIntervalOf(row.Tally.Passed, row.Tally.Runs),
		LatencyP50MS:        measuredMS(row.Record.LatencyP50), LatencyP95MS: measuredMS(row.Record.LatencyP95),
		Reported: aiCertOutcomes{
			Accepted: row.Tally.ReportedAccepted, WrongAnswer: row.Tally.ReportedWrongAnswer,
			Invalid: row.Tally.ReportedInvalid, Abstained: row.Tally.ReportedAbstained,
		},
		StaleReason:  row.Standing.Reason(),
		StaleCause:   staleCauseOf(row.Standing),
		SiteThinking: row.Record.SiteThinking[row.Site.Variant],
	}
	if row.Standing.Total > 0 {
		measured := row.Standing.Measured
		rec.ScenariosMeasured = &measured
	}
	return rec
}

// foldContextScopes unions what a task's records say production prepends and
// their runs were not served. They agree whenever both read the same contract;
// an older record that disagrees is folded in rather than overwritten, because
// a scope that silently disappeared from both files is the one nobody would
// think to look for.
func foldContextScopes(held []string, rec aicert.Record) []string {
	if rec.ContextApplied {
		return held
	}
	seen := map[string]bool{}
	for _, scope := range held {
		seen[scope] = true
	}
	for _, scope := range rec.ContextScopes {
		if !seen[scope] {
			seen[scope] = true
			held = append(held, scope)
		}
	}
	return held
}

// pickAICertRecord is the strongest record that still describes what ships.
// Only a current or partial record is eligible — a stale one is a measurement
// of a product that no longer exists — and among those the order is band, then
// reliability, then speed: a band is the judgement a whole run reached about
// shipping, and a fast wrong answer is not a cheaper one.
func pickAICertRecord(records []aiCertRecord) *aiCertPick {
	var best *aiCertRecord
	for i, rec := range records {
		if rec.State != aicert.StatusCurrent && rec.State != aicert.StatusPartial {
			continue
		}
		if best == nil || beatsAICertRecord(rec, *best) {
			best = &records[i]
		}
	}
	if best == nil {
		return nil
	}
	return &aiCertPick{
		Binding: best.Binding, Band: best.Band, Runs: best.Runs, Passed: best.Passed,
		Reliability: best.Reliability, ReliabilityInterval: best.ReliabilityInterval, State: best.State,
	}
}

func beatsAICertRecord(rec, held aiCertRecord) bool {
	if aicert.VerdictRank(rec.Band) != aicert.VerdictRank(held.Band) {
		return aicert.VerdictRank(rec.Band) > aicert.VerdictRank(held.Band)
	}
	if reliabilityOrZero(rec.Reliability) != reliabilityOrZero(held.Reliability) {
		return reliabilityOrZero(rec.Reliability) > reliabilityOrZero(held.Reliability)
	}
	if slowness(rec.LatencyP95MS) != slowness(held.LatencyP95MS) {
		return slowness(rec.LatencyP95MS) < slowness(held.LatencyP95MS)
	}
	return rec.Binding.label() < held.Binding.label()
}

// bestStateOf is the strongest state any of a site's bindings reached, because
// "is this site certified" is asked of the site and answered by whichever
// binding answers it best.
func bestStateOf(rows []aicert.ReadinessRow) string {
	best := aicert.StatusAbsent
	for _, row := range rows {
		if aiCertStateRank(row.Status()) > aiCertStateRank(best) {
			best = row.Status()
		}
	}
	return best
}

// aiCertStateRank orders the states from the one that claims least to the one
// that claims most.
func aiCertStateRank(state string) int {
	switch state {
	case aicert.StatusCurrent:
		return 3
	case aicert.StatusPartial:
		return 2
	case aicert.StatusStale:
		return 1
	default:
		return 0
	}
}

// foldAICertBindings groups every certified row by binding, ordered so the
// document is a function of the trees and not of a map walk.
func foldAICertBindings(rows []aicert.ReadinessRow) []aiCertBinding {
	byKey := map[string]*aiCertBinding{}
	sites := map[string]map[string]bool{}
	var order []string
	for _, row := range rows {
		if !row.Certified {
			continue
		}
		ref := bindingRefOf(row.Record)
		key := ref.label()
		fold := byKey[key]
		if fold == nil {
			fold = &aiCertBinding{Binding: ref}
			byKey[key], sites[key] = fold, map[string]bool{}
			order = append(order, key)
		}
		sites[key][row.SiteKey()] = true
		countAICertSiteInto(fold, row)
	}
	out := make([]aiCertBinding, 0, len(order))
	sort.Strings(order)
	for _, key := range order {
		fold := byKey[key]
		fold.Sites = len(sites[key])
		fold.Reliability = ratio(fold.Passed, fold.Runs)
		fold.ReliabilityInterval = aicert.ReliabilityIntervalOf(fold.Passed, fold.Runs)
		out = append(out, *fold)
	}
	return out
}

func countAICertSiteInto(fold *aiCertBinding, row aicert.ReadinessRow) {
	switch row.Status() {
	case aicert.StatusCurrent:
		fold.SitesCurrent++
	case aicert.StatusPartial:
		fold.SitesPartial++
	case aicert.StatusStale:
		fold.SitesStale++
	}
	switch row.Tally.Verdict {
	case aicert.VerdictCertified:
		fold.Bands.Certified++
	case aicert.VerdictSupportedDegraded:
		fold.Bands.SupportedDegraded++
	case aicert.VerdictNotSupported:
		fold.Bands.NotSupported++
	case aicert.SiteTooFewRuns:
		fold.Bands.TooFewRuns++
	}
	fold.Runs += row.Tally.Runs
	fold.Passed += row.Tally.Passed
	if p95 := row.Record.LatencyP95; p95 > 0 && (fold.SlowestP95MS == nil || p95 > *fold.SlowestP95MS) {
		fold.SlowestP95MS = &p95
	}
}

func bindingRefOf(rec aicert.Record) aiCertBindingRef {
	return aiCertBindingRef{Provider: rec.Provider, Model: rec.ServedModel, Env: rec.EnvClass, ThinkingLevel: rec.ThinkingLevel}
}

// repoPathOf names a scenario file from the repository root. The loader reads
// it relative to this package, which is a path only this test can resolve.
func repoPathOf(sc aicert.Scenario) string {
	return "backend/internal/compose/aicert/" + filepath.ToSlash(sc.Path)
}

// ratio is a pass rate, or null when there is nothing to divide. Zero runs is
// not a reliability of zero, and a JSON zero would be read as one.
func ratio(passed, runs int) *float64 {
	if runs == 0 {
		return nil
	}
	rate := float64(passed) / float64(runs)
	return &rate
}

// measuredMS is a latency, or null when the record kept none.
func measuredMS(ms int64) *int64 {
	if ms <= 0 {
		return nil
	}
	return &ms
}

func reliabilityOrZero(rate *float64) float64 {
	if rate == nil {
		return 0
	}
	return *rate
}

// slowness orders records by p95 with an unmeasured one last, so a record that
// timed nothing never wins the recommendation for being infinitely fast.
func slowness(ms *int64) int64 {
	if ms == nil {
		return math.MaxInt64
	}
	return *ms
}

// marshalAICertDoc encodes the document as the committed sibling file: indented
// so a diff is readable line by line, and with HTML escaping off so a scenario
// name reads as itself.
func marshalAICertDoc(doc aiCertDoc) ([]byte, error) {
	var encoded strings.Builder
	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(doc); err != nil {
		return nil, err
	}
	return []byte(encoded.String()), nil
}

// staleCause is the structured half of a stale row: which of the three things a
// stamp covers moved, and the scenarios each one moved under.
//
// Published beside the prose because they answer different questions. The
// sentence tells a reader what happened; these fields let a script ask "which
// records went stale because the product changed rather than because somebody
// rewrote a test" — the question that would have caught a prompt rewrite
// silently moving a certified task to not_supported.
type staleCause struct {
	CaseChanged   []string `json:"case_changed,omitempty"`
	PromptChanged []string `json:"prompt_changed,omitempty"`
	GraderChanged []string `json:"grader_changed,omitempty"`
	// Unattributable names scenarios whose stamp this build cannot split — one
	// written before the three-part layout. Reported rather than dropped: a
	// cause list that silently omitted them would read as "nothing moved".
	Unattributable []string `json:"unattributable,omitempty"`
}

// staleCauseOf groups a standing's moved scenarios by what moved under them,
// or nil when the record is current or names no scenario at all.
func staleCauseOf(s aicert.Standing) *staleCause {
	if !s.Stale || len(s.Moved) == 0 {
		return nil
	}
	var out staleCause
	for _, name := range s.Moved {
		p := s.MovedParts[name]
		switch {
		case !p.Case && !p.Prompt && !p.Grader:
			out.Unattributable = append(out.Unattributable, name)
		default:
			if p.Case {
				out.CaseChanged = append(out.CaseChanged, name)
			}
			if p.Prompt {
				out.PromptChanged = append(out.PromptChanged, name)
			}
			if p.Grader {
				out.GraderChanged = append(out.GraderChanged, name)
			}
		}
	}
	return &out
}

// gradedByOf names what grades a case's quality, as the document spells it.
func gradedByOf(sc aicert.Scenario) string {
	if sc.Expect.Judged() {
		return "judge"
	}
	return "mechanical"
}
