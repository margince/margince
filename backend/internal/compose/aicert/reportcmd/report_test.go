// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/aicert"
	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/modules/ai"
)

// rowFor returns the one rendered line naming site, so an assertion about a
// site's state cannot accidentally be satisfied by another site's row.
func rowFor(t *testing.T, out, site string) string {
	t.Helper()
	var found string
	for line := range strings.SplitSeq(out, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), site+" ") {
			continue
		}
		if found != "" {
			t.Fatalf("site %s has more than one row:\n%s", site, out)
		}
		found = line
	}
	if found == "" {
		t.Fatalf("no row for site %s in:\n%s", site, out)
	}
	return found
}

// scenarioRecordFor is one all-passing scenario row on a site, which is what a
// record needs to carry for the report to attribute it to that site at all.
// Three runs, three passes, three accepted replies: the verdict is not a
// parameter because those numbers leave it nothing else to be.
func scenarioRecordFor(site string) aicert.ScenarioRecord {
	return aicert.ScenarioRecord{
		Scenario: site + "_01", Site: site, Verdict: aicert.VerdictCertified,
		Runs: 3, Passed: 3, ReportedAccepted: 3,
	}
}

// The stamps a report is handed are opaque to it: main computes them from the
// corpus and the census (aicert.PromptVersion), and the report only ever asks
// whether a record carries the one its task computes. So these tests name them
// rather than compute them — the digest's own tests own what moves it.
const currentStamp = "p00000000000000000000000000000000"

// staleStamp is any other value: a record carrying it was scored against
// something this build no longer sends.
const staleStamp = "p11111111111111111111111111111111"

// The state a reader sees before the first paid run: every shipped site owes a
// record and none exists. It must read as "nothing has been measured", never as
// a table of zeroes — a zero count is a measurement, and there is none.
func TestReadinessReportCallsEverySiteAbsentWhenNothingIsCertified(t *testing.T) {
	sites := []aitasks.Site{
		{Task: ai.TaskRateExtract, Variant: "fx", Kind: ai.SiteKindOneShot},
		{Task: ai.TaskAgentLoop, Variant: "loop", Kind: ai.SiteKindAgentLoop},
	}

	out := renderReadiness(aicert.Census{Sites: sites}, nil, nil, nil, nil)

	for _, site := range []string{"rate_extract/fx", "agent_loop/loop"} {
		row := rowFor(t, out, site)
		if !strings.Contains(row, "absent") {
			t.Errorf("row for %s does not say the record is absent: %q", site, row)
		}
		if strings.Contains(row, "certified") || strings.Contains(row, " 0 ") {
			t.Errorf("row for %s reports a measurement nobody made: %q", site, row)
		}
	}
	if !strings.Contains(out, "make e2e-ai") {
		t.Errorf("the report does not say how to produce the missing records:\n%s", out)
	}
}

// Staleness and absence are different claims: a stale record asserts a verdict
// about prompts this build no longer sends, an absent one asserts nothing. A
// reader who cannot tell them apart cannot tell a lie from a gap.
func TestReadinessReportRendersStaleAndAbsentDistinctly(t *testing.T) {
	sites := []aitasks.Site{
		{Task: ai.TaskRateExtract, Variant: "fx", Kind: ai.SiteKindOneShot},
		{Task: ai.TaskBriefRanking, Variant: "rank", Kind: ai.SiteKindOneShot},
		{Task: ai.TaskAgentLoop, Variant: "loop", Kind: ai.SiteKindAgentLoop},
	}
	stamps := map[string]string{"rate_extract": currentStamp, "brief_ranking": currentStamp}
	records := []aicert.Record{
		{
			Task: "rate_extract", Provider: "anthropic", ServedModel: "claude-sonnet-4-6", EnvClass: "byok",
			PromptVersion: currentStamp,
			Verdict:       aicert.VerdictCertified, Runs: 3, Passed: 3,
			Scenarios: []aicert.ScenarioRecord{scenarioRecordFor("fx")},
		},
		{
			Task: "brief_ranking", Provider: "anthropic", ServedModel: "claude-sonnet-4-6", EnvClass: "byok",
			PromptVersion: staleStamp,
			Verdict:       aicert.VerdictCertified, Runs: 3, Passed: 3,
			Scenarios: []aicert.ScenarioRecord{scenarioRecordFor("rank")},
		},
	}

	out := renderReadiness(aicert.Census{Sites: sites}, stamps, nil, records, nil)

	fresh := rowFor(t, out, "rate_extract/fx")
	if !strings.Contains(fresh, "current") {
		t.Errorf("the row whose stamp matches this corpus is not marked current: %q", fresh)
	}
	if strings.Contains(fresh, "stale") || strings.Contains(fresh, "absent") {
		t.Errorf("a current record's row also claims another state: %q", fresh)
	}
	stale := rowFor(t, out, "brief_ranking/rank")
	if !strings.Contains(stale, "stale") {
		t.Errorf("a record stamped against a corpus that has since changed is not marked stale: %q", stale)
	}
	if strings.Contains(stale, "absent") {
		t.Errorf("a stale record's row reads as absent, collapsing a lie into a gap: %q", stale)
	}
	missing := rowFor(t, out, "agent_loop/loop")
	if !strings.Contains(missing, "absent") || strings.Contains(missing, "stale") {
		t.Errorf("the site with no record at all is not rendered as absent: %q", missing)
	}
	if !strings.Contains(out, "stale") || !strings.Contains(strings.ToLower(out), "no longer") {
		t.Errorf("the report never says what stale means:\n%s", out)
	}
}

// The verdict alone cannot be acted on: a refused reply and a well-formed wrong
// answer want opposite fixes. The counts the record now carries are what turn a
// band into a diagnosis, so the report must show all four.
func TestReadinessReportCarriesTheBandTheCountsAndTheBinding(t *testing.T) {
	sites := []aitasks.Site{{Task: ai.TaskRateExtract, Variant: "fx", Kind: ai.SiteKindOneShot}}
	records := []aicert.Record{{
		Task: "rate_extract", Provider: "ollama", ServedModel: "llama3.1:8b", EnvClass: "local",
		PromptVersion:  currentStamp,
		Verdict:        aicert.VerdictNotSupported,
		Runs:           9,
		Passed:         2,
		Reliability:    0.22,
		CertifiedScope: aitasks.ScopeFullInvocation,
		Scenarios: []aicert.ScenarioRecord{{
			Scenario: "fx_01", Site: "fx", Verdict: aicert.VerdictNotSupported,
			Runs: 9, Passed: 2,
			ReportedAccepted: 2, ReportedWrongAnswer: 3, ReportedInvalid: 4,
		}},
	}}

	out := renderReadiness(aicert.Census{Sites: sites}, map[string]string{"rate_extract": currentStamp}, nil, records, nil)

	row := rowFor(t, out, "rate_extract/fx")
	for _, want := range []string{
		aicert.VerdictNotSupported, "0.22 [0.10, 0.43]", "2", "3", "4", "0",
		"ollama", "llama3.1:8b", "local",
	} {
		if !strings.Contains(row, want) {
			t.Errorf("the row does not carry %q: %q", want, row)
		}
	}
	for _, want := range []string{"RUNS", "PASSED", "ACCEPTED", "WRONG_ANSWER", "INVALID", "ABSTAINED", "PROVIDER", "MODEL", "ENV"} {
		if !strings.Contains(out, want) {
			t.Errorf("the report has no %s column:\n%s", want, out)
		}
	}
	// The binding is part of the claim: a record certifies one deployment and
	// green-lights no other, and a release decision reads that off this report.
	if !strings.Contains(out, "provider") || !strings.Contains(out, "env") {
		t.Errorf("the report never names what a row's binding means:\n%s", out)
	}
}

// A reliability printed alone invites reading two records' difference as a
// change. The cell carries the Wilson interval the verdict itself reads.
func TestReadinessReportPrintsReliabilityWithTheVerdictsInterval(t *testing.T) {
	sites := []aitasks.Site{{Task: ai.TaskRateExtract, Variant: "fx", Kind: ai.SiteKindOneShot}}
	records := []aicert.Record{{
		Task: "rate_extract", Provider: "ollama", ServedModel: "llama3.1:8b", EnvClass: "local",
		PromptVersion: currentStamp, Verdict: aicert.VerdictNotSupported, Runs: 3, Passed: 2,
		CertifiedScope: aitasks.ScopeFullInvocation,
		Scenarios: []aicert.ScenarioRecord{{
			Scenario: "fx_01", Site: "fx", Verdict: aicert.VerdictNotSupported, Runs: 3, Passed: 2, ReportedAccepted: 2, ReportedWrongAnswer: 1,
		}},
	}}

	out := renderReadiness(aicert.Census{Sites: sites}, map[string]string{"rate_extract": currentStamp}, nil, records, nil)

	if row := rowFor(t, out, "rate_extract/fx"); !strings.Contains(row, "0.67 [0.32, 0.89]") {
		t.Errorf("the row does not print 2 of 3 as its point and interval 0.67 [0.32, 0.89]: %q", row)
	}
}

// A conversation site's certification covers one turn of it, and the report is
// where that stops being a comment in the code. It has to be legible with no
// record at all, because a site is shipped before it is certified.
func TestReadinessReportShowsTheScopeEachSiteCanClaim(t *testing.T) {
	sites := []aitasks.Site{
		{Task: ai.TaskRateExtract, Variant: "fx", Kind: ai.SiteKindOneShot},
		{Task: ai.TaskColdStart, Variant: "acts", Kind: ai.SiteKindMultiTurn},
	}

	out := renderReadiness(aicert.Census{Sites: sites}, nil, nil, nil, nil)

	if got := rowFor(t, out, "rate_extract/fx"); !strings.Contains(got, aitasks.ScopeFullInvocation) {
		t.Errorf("a one-shot site does not report full_invocation scope: %q", got)
	}
	if got := rowFor(t, out, "cold_start/acts"); !strings.Contains(got, aitasks.ScopeSingleTurn) {
		t.Errorf("the conversation site does not report that only one turn is certified: %q", got)
	}
}

// A one-shot site whose case reaches one of the calls the site makes claims less
// than its kind. The report reads the CASE's answer, or the shape of the site
// would keep saying full_invocation for a run that could never be one.
func TestReadinessReportShowsTheScopeACaseNarrowedItselfTo(t *testing.T) {
	site := aitasks.Site{Task: ai.TaskCaptureClassify, Variant: "classify", Kind: ai.SiteKindOneShot}
	census := aicert.Census{
		Sites:  []aitasks.Site{site},
		Scopes: map[string]string{"capture_classify/classify": aitasks.ScopeSingleCall},
	}

	out := renderReadiness(census, nil, nil, nil, nil)

	got := rowFor(t, out, "capture_classify/classify")
	if !strings.Contains(got, aitasks.ScopeSingleCall) {
		t.Errorf("the row reports %q, want the scope the case narrowed itself to (%q)", got, aitasks.ScopeSingleCall)
	}
	if strings.Contains(got, aitasks.ScopeFullInvocation) {
		t.Errorf("the row still claims the whole invocation on the strength of the site's kind: %q", got)
	}
}

// A record keeps one scope for its whole task, the narrowest any site reached.
// A measured row prints its own site's scope, as the page does.
func TestAMeasuredRowPrintsItsOwnSitesScopeNotItsTasksNarrowest(t *testing.T) {
	whole := aitasks.Site{Task: ai.TaskCaptureClassify, Variant: "deal_topic", Kind: ai.SiteKindOneShot}
	narrow := aitasks.Site{Task: ai.TaskCaptureClassify, Variant: "classify", Kind: ai.SiteKindOneShot}
	census := aicert.Census{
		Sites:  []aitasks.Site{whole, narrow},
		Scopes: map[string]string{"capture_classify/classify": aitasks.ScopeSingleCall},
	}
	rec := aicert.Record{
		Task: string(ai.TaskCaptureClassify), Provider: "gemini", ServedModel: "m", EnvClass: "cloud_frontier",
		PromptVersion: currentStamp, Verdict: aicert.VerdictCertified, CertifiedScope: aitasks.ScopeSingleCall,
		Scenarios: []aicert.ScenarioRecord{scenarioRecordFor("deal_topic"), scenarioRecordFor("classify")},
	}

	out := renderReadiness(census, map[string]string{string(ai.TaskCaptureClassify): currentStamp}, nil, []aicert.Record{rec}, nil)

	if got := rowFor(t, out, "capture_classify/deal_topic"); !strings.Contains(got, aitasks.ScopeFullInvocation) {
		t.Errorf("deal_topic prints its task's narrowest scope instead of its own: %q", got)
	}
	if got := rowFor(t, out, "capture_classify/classify"); !strings.Contains(got, aitasks.ScopeSingleCall) {
		t.Errorf("classify does not print its own one-call scope: %q", got)
	}
}

// A row one cell short of its header prints every later value under the wrong
// column name — a misreading that looks exactly like a correct table.
func TestEveryRowFillsEveryColumn(t *testing.T) {
	site := aitasks.Site{Task: ai.TaskRateExtract, Variant: "fx", Kind: ai.SiteKindOneShot}
	rows := map[string]aicert.ReadinessRow{
		"absent": {Site: site},
		"certified": {
			Site: site, Certified: true,
			Record: aicert.Record{Task: "rate_extract"},
			Tally:  aicert.SiteTally{Verdict: aicert.VerdictCertified, Runs: 3, Passed: 3},
		},
	}
	for state, row := range rows {
		if got := len(cells(row)); got != len(reportColumns) {
			t.Errorf("a %s row renders %d cells under %d column headers", state, got, len(reportColumns))
		}
	}
}

// A record whose task no shipped site claims is still a committed artifact. It
// must be named rather than dropped: a record nobody enumerates reads as no
// record at all, which is the same failure this whole report exists to remove.
func TestReadinessReportNamesRecordsNoShippedSiteClaims(t *testing.T) {
	sites := []aitasks.Site{{Task: ai.TaskRateExtract, Variant: "fx", Kind: ai.SiteKindOneShot}}
	records := []aicert.Record{{
		Task: "retired_task", Provider: "anthropic", ServedModel: "claude-sonnet-4-6", EnvClass: "byok",
		Verdict: aicert.VerdictCertified, Runs: 3,
	}}

	out := renderReadiness(aicert.Census{Sites: sites}, nil, nil, records, nil)

	if !strings.Contains(out, "retired_task") {
		t.Errorf("a record for a task this build no longer registers vanished from the report:\n%s", out)
	}
}

// One record covers a task, and cold_start ships four sites. Printing the
// task's pooled numbers on each site's row gives four identical rows wearing
// four labels — a reader cannot tell which site was measured how, which is the
// whole reason the row is the site.
func TestReadinessReportGivesEachSiteItsOwnNumbers(t *testing.T) {
	sites := []aitasks.Site{
		{Task: ai.TaskColdStart, Variant: "acts", Kind: ai.SiteKindOneShot},
		{Task: ai.TaskColdStart, Variant: "field_extract", Kind: ai.SiteKindOneShot},
	}
	records := []aicert.Record{{
		Task: "cold_start", Provider: "gemini", ServedModel: "gemini-2.5-flash", EnvClass: "byok",
		PromptVersion: currentStamp,
		Verdict:       aicert.VerdictNotSupported, Runs: 6, Passed: 3,
		Scenarios: []aicert.ScenarioRecord{
			{Scenario: "acts_01", Site: "acts", Verdict: aicert.VerdictCertified, Runs: 3, Passed: 3, ReportedAccepted: 3},
			{Scenario: "extract_01", Site: "field_extract", Verdict: aicert.VerdictNotSupported, Runs: 3, Passed: 0, ReportedInvalid: 3},
		},
	}}

	out := renderReadiness(aicert.Census{Sites: sites}, map[string]string{"cold_start": currentStamp}, nil, records, nil)

	acts := rowFor(t, out, "cold_start/acts")
	if !strings.Contains(acts, aicert.VerdictCertified) || !strings.Contains(acts, "1.00") {
		t.Errorf("the site whose scenarios all passed does not read that way: %q", acts)
	}
	extract := rowFor(t, out, "cold_start/field_extract")
	if !strings.Contains(extract, aicert.VerdictNotSupported) || !strings.Contains(extract, "0.00") {
		t.Errorf("the site whose scenarios all failed does not read that way: %q", extract)
	}
	if acts == extract {
		t.Errorf("both sites of one task render the identical row:\n%s", out)
	}
}

// A record whose task ships but whose scenarios name no site of it cannot be
// attributed to any row. It must still be named: a record nobody enumerates
// reads as no record at all.
func TestReadinessReportNamesARecordNoSiteRowCanCarry(t *testing.T) {
	sites := []aitasks.Site{{Task: ai.TaskRateExtract, Variant: "fx", Kind: ai.SiteKindOneShot}}
	records := []aicert.Record{{
		Task: "rate_extract", Provider: "anthropic", ServedModel: "claude-sonnet-4-6", EnvClass: "byok",
		PromptVersion: currentStamp, Verdict: aicert.VerdictCertified, Runs: 3, Passed: 3,
		Scenarios: []aicert.ScenarioRecord{scenarioRecordFor("a_site_that_moved")},
	}}

	out := renderReadiness(aicert.Census{Sites: sites}, map[string]string{"rate_extract": currentStamp}, nil, records, nil)

	if row := rowFor(t, out, "rate_extract/fx"); !strings.Contains(row, "absent") {
		t.Errorf("a site this record never measured is not reported as unmeasured: %q", row)
	}
	if !strings.Contains(out, "no row above can attribute it") {
		t.Errorf("the unattributable record vanished from the report:\n%s", out)
	}
}

// Every run in this lane is served the site's own prompt and nothing else,
// because assembling the company context reads a database no certification run
// has. For most tasks that is a difference of nothing — their contract prepends
// no context either. For the ones whose contract does, the certified prompt is
// short exactly what production always supplies, and no column of the table can
// say so: the report has to.
func TestReadinessReportNamesTheTasksCertifiedWithoutTheirCompanyContext(t *testing.T) {
	sites := []aitasks.Site{
		{Task: ai.TaskOfferDraft, Variant: "draft", Kind: ai.SiteKindOneShot},
		{Task: ai.TaskRateExtract, Variant: "fx", Kind: ai.SiteKindOneShot},
	}
	records := []aicert.Record{
		{
			Task: "offer_draft", Provider: "anthropic", ServedModel: "claude-sonnet-4-6", EnvClass: "byok",
			PromptVersion: currentStamp, Verdict: aicert.VerdictCertified, Runs: 3, Passed: 3,
			ContextScopes: []string{"offer", "positioning", "proof"},
			Scenarios:     []aicert.ScenarioRecord{scenarioRecordFor("draft")},
		},
		{
			Task: "rate_extract", Provider: "anthropic", ServedModel: "claude-sonnet-4-6", EnvClass: "byok",
			PromptVersion: currentStamp, Verdict: aicert.VerdictCertified, Runs: 3, Passed: 3,
			Scenarios: []aicert.ScenarioRecord{scenarioRecordFor("fx")},
		},
	}
	stamps := map[string]string{"offer_draft": currentStamp, "rate_extract": currentStamp}

	out := renderReadiness(aicert.Census{Sites: sites}, stamps, nil, records, map[string]bool{"offer_draft": true})

	if !strings.Contains(out, "offer_draft (offer, positioning, proof)") {
		t.Errorf("the report never says which reference data offer_draft was certified without:\n%s", out)
	}
	// The task that prepends nothing lost nothing, and listing it would bury the
	// one that did.
	if strings.Contains(out, "rate_extract (") {
		t.Errorf("a task whose contract prepends no company context is named as having gone without one:\n%s", out)
	}
}

// A contract may declare a conditional policy no call site asks for; production
// then sends that task no company context, so its records lost nothing.
func TestReadinessReportLeavesOutATaskNoSiteAsksContextFor(t *testing.T) {
	sites := []aitasks.Site{{Task: ai.TaskSummarize, Variant: "company_brief", Kind: ai.SiteKindOneShot}}
	records := []aicert.Record{{
		Task: "summarize", Provider: "anthropic", ServedModel: "claude-sonnet-4-6", EnvClass: "byok",
		PromptVersion: currentStamp, Verdict: aicert.VerdictCertified, Runs: 3, Passed: 3,
		ContextScopes: []string{"identity"},
		Scenarios:     []aicert.ScenarioRecord{scenarioRecordFor("company_brief")},
	}}
	stamps := map[string]string{"summarize": currentStamp}

	owed := renderReadiness(aicert.Census{Sites: sites}, stamps, nil, records, map[string]bool{"summarize": true})
	if !strings.Contains(owed, "summarize (identity)") {
		t.Fatalf("a task owed context and certified without it is not named, so this test proves nothing:\n%s", owed)
	}
	if out := renderReadiness(aicert.Census{Sites: sites}, stamps, nil, records, map[string]bool{}); strings.Contains(out, "summarize (") {
		t.Errorf("a task no site asks context for is named as having gone without it:\n%s", out)
	}
}

// A record whose measured scenarios are all still current, against a corpus that
// has since GROWN, is partial and not stale: it is wrong about nothing, and
// clearing it costs the new scenarios rather than the whole task. Before
// ScenarioRecord.Stamp there was no way to say that — the task stamp moved and
// every measurement beside the new case was discarded with it.
func TestAGrownCorpusLeavesTheMeasuredScenariosCurrent(t *testing.T) {
	sites := []aitasks.Site{{Task: ai.TaskRateExtract, Variant: "fx", Kind: ai.SiteKindOneShot}}
	rec := aicert.Record{
		Task: "rate_extract", Provider: "gemini", ServedModel: "gemini-3.5-flash", WireRule: ai.WireRule("gemini"),
		EnvClass: "eu_hosted", PromptVersion: "p-whatever-the-task-stamp-was",
		Runs: 3, Passed: 3, Verdict: "certified",
		Scenarios: []aicert.ScenarioRecord{
			{Scenario: "fx_basic", Site: "fx", Stamp: "s-fx-basic", Verdict: "certified", Runs: 3, Passed: 3, ReportedAccepted: 3},
		},
	}
	perScenario := map[string]map[string]string{"rate_extract/fx": {
		"fx_basic": "s-fx-basic", // unchanged: still measured
		"fx_added": "s-fx-added", // new: never measured
	}}
	out := renderReadiness(aicert.Census{Sites: sites},
		map[string]string{"rate_extract": "p-something-else-entirely"}, perScenario, []aicert.Record{rec}, nil)

	if !strings.Contains(out, "partial") {
		t.Errorf("a grown corpus should read partial, got:\n%s", out)
	}
	if strings.Contains(out, "stale") {
		t.Errorf("nothing the record measured changed, so it must not read stale:\n%s", out)
	}
	if !strings.Contains(out, "1/2") {
		t.Errorf("the row should say 1 of 2 scenarios are measured:\n%s", out)
	}
}

// The other direction: a scenario the record DID measure has changed, so the
// record describes a case this build no longer sends. That is stale however many
// of its siblings are still current — the claim is false, not merely partial.
func TestAChangedMeasuredScenarioIsStale(t *testing.T) {
	sites := []aitasks.Site{{Task: ai.TaskRateExtract, Variant: "fx", Kind: ai.SiteKindOneShot}}
	rec := aicert.Record{
		Task: "rate_extract", Provider: "gemini", ServedModel: "gemini-3.5-flash",
		EnvClass: "eu_hosted", PromptVersion: "p-old", Runs: 3, Passed: 3, Verdict: "certified",
		Scenarios: []aicert.ScenarioRecord{
			{Scenario: "fx_basic", Site: "fx", Stamp: "s-fx-basic-OLD", Verdict: "certified", Runs: 3, Passed: 3, ReportedAccepted: 3},
		},
	}
	perScenario := map[string]map[string]string{"rate_extract/fx": {"fx_basic": "s-fx-basic-NEW"}}
	out := renderReadiness(aicert.Census{Sites: sites},
		map[string]string{"rate_extract": "p-new"}, perScenario, []aicert.Record{rec}, nil)
	if !strings.Contains(out, "stale") {
		t.Errorf("a measured scenario that changed must read stale, got:\n%s", out)
	}
}

// A row is one SITE. Its scenario coverage must count that site's scenarios and
// nobody else's: a task can ship several sites (cold_start ships four), and
// counting the task's whole corpus against one site reports a fully current site
// as partial and prints a denominator that is not its own.
func TestSiteCoverageIgnoresASiblingSitesScenarios(t *testing.T) {
	sites := []aitasks.Site{{Task: ai.TaskRateExtract, Variant: "fx", Kind: ai.SiteKindOneShot}}
	rec := aicert.Record{
		Task: "rate_extract", Provider: "gemini", ServedModel: "gemini-3.5-flash",
		EnvClass: "eu_hosted", PromptVersion: "p-task", Runs: 3, Passed: 3, Verdict: "certified",
		Scenarios: []aicert.ScenarioRecord{
			{Scenario: "fx_basic", Site: "fx", Stamp: "s-fx", Verdict: "certified", Runs: 3, Passed: 3, ReportedAccepted: 3},
		},
	}
	// The fx site's own corpus is complete. `rates_json` is a DIFFERENT site of
	// the same task and says nothing about this row.
	perSite := map[string]map[string]string{
		"rate_extract/fx":         {"fx_basic": "s-fx"},
		"rate_extract/rates_json": {"rates_json_basic": "s-json"},
	}
	out := renderReadiness(aicert.Census{Sites: sites},
		map[string]string{"rate_extract": "p-task"}, perSite, []aicert.Record{rec}, nil)

	if strings.Contains(out, "partial") {
		t.Errorf("the fx site measured every fx scenario, so it is current — a sibling site's corpus must not make it partial:\n%s", out)
	}
	if !strings.Contains(out, "1/1") {
		t.Errorf("the fx row should count only its own single scenario:\n%s", out)
	}
}

// A record that predates per-scenario stamps can name no case, so its reason is
// the same sentence however many rows carry it. Listing all twenty-odd buries
// the rows that DO say which scenario moved — which are the only ones a reader
// can act on case by case.
func TestTheReportNamesTheScenariosItCanAndCountsTheRest(t *testing.T) {
	sites := []aitasks.Site{
		{Task: ai.TaskRateExtract, Variant: "fx", Kind: ai.SiteKindOneShot},
		{Task: ai.TaskBriefRanking, Variant: "rank", Kind: ai.SiteKindOneShot},
	}
	records := []aicert.Record{
		{
			Task: "rate_extract", Provider: "gemini", ServedModel: "gemini-3.5-flash", EnvClass: "eu_hosted",
			PromptVersion: staleStamp, Verdict: aicert.VerdictCertified, Runs: 3, Passed: 3,
			Scenarios: []aicert.ScenarioRecord{{
				Scenario: "fx_moved", Site: "fx", Stamp: "s-old",
				Verdict: aicert.VerdictCertified, Runs: 3, Passed: 3, ReportedAccepted: 3,
			}},
		},
		{
			Task: "brief_ranking", Provider: "gemini", ServedModel: "gemini-3.5-flash", EnvClass: "eu_hosted",
			PromptVersion: staleStamp, Verdict: aicert.VerdictCertified, Runs: 3, Passed: 3,
			Scenarios: []aicert.ScenarioRecord{scenarioRecordFor("rank")}, // no stamp: a legacy record
		},
	}
	stamps := map[string]string{"rate_extract": currentStamp, "brief_ranking": currentStamp}
	perScenario := map[string]map[string]string{"rate_extract/fx": {"fx_moved": "s-new"}}

	out := renderReadiness(aicert.Census{Sites: sites}, stamps, perScenario, records, nil)

	if !strings.Contains(out, "fx_moved") {
		t.Errorf("the report does not name the scenario it CAN name:\n%s", out)
	}
	if !strings.Contains(out, "1 of them predate per-scenario stamps") {
		t.Errorf("the report does not count the records that can name no case:\n%s", out)
	}
	// One line per unnameable record would be the same sentence repeated; the
	// count replaces them, so the sentence must appear once at most.
	if got := strings.Count(out, "predate per-scenario stamps"); got != 1 {
		t.Errorf("the unnameable records are spelled out %d times, want one counted line:\n%s", got, out)
	}
}

func TestTheReportKeepsRecoveryFirstStepAndCompletionRatesSeparate(t *testing.T) {
	t.Parallel()
	records := []aicert.Record{{Task: "agent_loop", ServedModel: "model", RanAt: "2026-09-24T04:00:00Z", Recovery: &aicert.RecoveryTally{Runs: 3, FirstStepCorrect: 1, Completed: 2, RunsWithRefusal: 2, RecoveredRuns: 1, TerminalRepeatedRuns: 1}}}
	report := renderReadiness(aicert.Census{}, nil, nil, records, nil)
	for _, want := range []string{"RECOVERY RECORD agent_loop/model", "first recovery step " + aicert.ReliabilityCell(1, 3), "mechanical completion " + aicert.ReliabilityCell(2, 3), "refusal observed 2/3; repaired 1; repeated terminal 1"} {
		if !strings.Contains(report, want) {
			t.Fatalf("missing %q in report: %s", want, report)
		}
	}
}

func TestTheReportSaysHowOftenAHomeReviewNeededACorrection(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		tally aicert.CorrectionTally
		want  string
	}{
		{aicert.CorrectionTally{Runs: 9, Needed: 2, Corrected: 1, GaveUp: 1}, "CORRECTION RECORD home_review/model @ 2026-12-24T04:00:00Z: correction needed 2/9; corrected 1; gave up 1\n"},
		{aicert.CorrectionTally{Runs: 9, Needed: 2, Corrected: 2, ByRule: map[string]int{"obligation": 3, "fact_label": 1}}, "correction needed 2/9; corrected 2; gave up 0; fact_label 1; obligation 3\n"},
		{aicert.CorrectionTally{Runs: 9}, "correction needed 0/9; corrected 0; gave up 0; no measured run recorded the correction prompt, so for these runs only the scripted tests cover it"},
	} {
		records := []aicert.Record{{Task: "home_review", ServedModel: "model", RanAt: "2026-12-24T04:00:00Z", Corrections: &tc.tally}}
		if report := renderReadiness(aicert.Census{}, nil, nil, records, nil); !strings.Contains(report, tc.want) {
			t.Fatalf("missing %q in report: %s", tc.want, report)
		}
	}
}
