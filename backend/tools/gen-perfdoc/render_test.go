// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the golden pages under testdata/")

// fixtureRecords is a daily record carrying every stored verdict, beside a
// record written before verdicts were stored.
func fixtureRecords(t *testing.T) map[string]record {
	t.Helper()
	records, err := loadRecords(filepath.Join("testdata", "records"))
	if err != nil {
		t.Fatalf("loading the fixture records: %v", err)
	}
	return records
}

func assertGolden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o600); err != nil {
			t.Fatalf("writing %s: %v", path, err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s (run with -update to create it): %v", path, err)
	}
	if got != string(want) {
		t.Errorf("%s differs from the render; run with -update and review the diff.\n--- got ---\n%s", path, got)
	}
}

func TestTheBudgetsPageMatchesItsGolden(t *testing.T) {
	assertGolden(t, "performance-budgets.golden.md", render(fixtureRecords(t)))
}

func TestTheBudgetsTableListsTheDailyBudgetsWithTheWorstStoredVerdict(t *testing.T) {
	page := render(fixtureRecords(t))
	for _, want := range []string{
		"| `PERF-8` | Worklist and Home, as the screen calls them | < 1 s | 3100 ms | over budget (#4912) | 2026-10-07 |",
		"| `PERF-2` | List/table view (50 rows, filtered) | < 150 ms server | 7.0 ms | within budget | 2026-10-07 |",
		"| `PERF-9` | Analytics screen | < 300 ms |  | no data | 2026-10-07 |",
		"| `LOAD-1` | A cheap request while the team starts at once | < 150 ms | 240 ms | over budget (#7068) | 2026-10-07 |",
		"| `PERF-10` | Search on screen and similarity by mail or record | < 1 s | 420 ms | within budget | 2026-10-07 |",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the budgets table lacks the row\n%s", want)
		}
	}
}

func TestADailyRowIsListedPerSeatWithItsOwnVerdict(t *testing.T) {
	page := render(fixtureRecords(t))
	_, section, found := strings.Cut(page, "## Daily use (`make bench-daily`)")
	if !found {
		t.Fatal("the page has no daily-use section")
	}
	for _, want := range []string{
		"| `worklist` | rep | 2900 ms | 3100 ms | 1000 ms | 30 | over budget (#4912) |",
		"| `palette_search` | manager | 180 ms | 420 ms | 1000 ms | 30 | within budget |",
		"| `home_digest` | rep |  |  | 1000 ms | 0 | no data | answers 501 until a mail connector is configured |",
		"| `analytics_evaluate` | rep |  |  | 300 ms | 12 | no data | 12 samples, under the floor of 30: no p95 is claimed |",
		"| `app_shell_notices` | rep | 5.0 ms | 7.0 ms | 150 ms | 30 | within budget | empty on the seeded corpus |",
		"| `worklist_first_load` | rep | 5200 ms | 5200 ms | 1000 ms | 1 | not gated |",
		"pool wait 1250 ms in all, 48.0 ms worst half-second mean, over 3200 acquires on a pool of 16",
	} {
		if !strings.Contains(section, want) {
			t.Errorf("the daily-use section lacks\n%s", want)
		}
	}
}

func TestAnEntryThatCouldGoIsListedUnderDailyUseAlone(t *testing.T) {
	records := fixtureRecords(t)
	want := "- flow contact_360 is at or under 80% of its budget for every seat: remove the row for #7085"
	_, section, _ := strings.Cut(render(records), "## Daily use (`make bench-daily`)")
	section, _, _ = strings.Cut(section, "## Machines")
	if !strings.Contains(section, "### Known-issue entries that could be removed\n\n"+want+"\n") {
		t.Errorf("the daily-use section lacks the advisory\n%s", want)
	}
	if strings.Contains(renderPlain(records), "#7085") {
		t.Error("an advisory is for engineers and never reaches the plain page")
	}
}

func TestADailyRecordWithoutAdvisoriesHasNoAdvisoryHeading(t *testing.T) {
	daily := fixtureRecords(t)[dailyTarget]
	daily.Advisories = nil
	if strings.Contains(render(map[string]record{dailyTarget: daily}), "could be removed") {
		t.Error("a run with nothing to remove must not print the heading")
	}
}

func TestADevelopmentRecordBesideThePublishedOnesIsNeverRead(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "dev"), 0o750); err != nil {
		t.Fatal(err)
	}
	trial := `{"target": "bench-daily", "measured_on": "2026-10-07", "budgets": [], "corpus": {"scale": 0.05}}`
	if err := os.WriteFile(filepath.Join(dir, "dev", "bench-daily.json"), []byte(trial), 0o600); err != nil {
		t.Fatal(err)
	}
	records, err := loadRecords(dir)
	if err != nil || len(records) != 0 {
		t.Fatalf("got %v, %v; a development run's record under dev/ must never reach the pages", records, err)
	}
}

func TestARecordWithoutStoredVerdictsRendersAsBefore(t *testing.T) {
	page := render(fixtureRecords(t))
	want := "| `PERF-4` | Save/mutation | < 150 ms server | 151 ms | **OVER BUDGET** | 2026-08-15 |"
	if !strings.Contains(page, want) {
		t.Errorf("an old record's breach must still be computed from its numbers; want\n%s", want)
	}
}

func TestTheHeaderNamesEveryTargetAndTheWeeklyJob(t *testing.T) {
	page := render(fixtureRecords(t))
	header, _, found := strings.Cut(page, "## The budgets")
	if !found {
		t.Fatal("the page has no budgets table")
	}
	for _, target := range []string{"bench-perf", "bench-record", "bench-capture", "bench-mobile", "bench-daily", "bench-perf-check", "bench-mobile-check"} {
		if !strings.Contains(header, "`make "+target+"`") && !strings.Contains(header, "`"+target+"`") {
			t.Errorf("the header does not name %s", target)
		}
	}
	if strings.Contains(header, "runs in CI") || strings.Contains(page, "—") {
		t.Error("the header must not claim nothing runs in CI, and the page carries no em dash")
	}
}

func TestTheSummaryRanksByVerdictThenBySpeed(t *testing.T) {
	listedSlow := measurement{ID: "PERF-8", P95Ms: 3100, BudgetMs: 1000, Verdict: storedOverKnown, KnownIssue: 4912}
	unlistedLessSlow := measurement{ID: "PERF-8", P95Ms: 1200, BudgetMs: 1000, Verdict: storedOver}
	firstLoad := measurement{ID: "PERF-8", P95Ms: 9000, BudgetMs: 1000, Samples: 1, Verdict: storedNotGated}
	records := map[string]record{dailyTarget: {Target: dailyTarget, Budgets: []measurement{listedSlow, unlistedLessSlow, firstLoad}}}
	got, ok := findMeasurement(records, published[budgetIndex(t, "PERF-8")])
	if !ok || got.value.P95Ms != 1200 {
		t.Fatalf("got %+v; an unlisted breach outranks a slower listed one, and an ungated row never wins", got.value)
	}
}

func TestAStoredPassNeverHidesACaveat(t *testing.T) {
	m := measurement{P95Ms: 10, BudgetMs: 1000, Verdict: storedWithin, Caveat: "development scale 0.05"}
	if got := verdict(m); got != "inconclusive: development scale 0.05" {
		t.Fatalf("got %q; a development-scale pass proves nothing", got)
	}
}

func TestAnUnknownStoredVerdictIsRefused(t *testing.T) {
	if err := validStoredVerdict(measurement{Name: "worklist", Verdict: "fine"}); err == nil {
		t.Error("an unknown verdict must be refused, or it renders as a pass")
	}
	if err := validStoredVerdict(measurement{Name: "worklist", Verdict: storedOverKnown}); err == nil {
		t.Error("a listed breach without its issue number must be refused")
	}
}

func budgetIndex(t *testing.T, id string) int {
	t.Helper()
	for i, b := range published {
		if b.id == id {
			return i
		}
	}
	t.Fatalf("%s is not a published budget", id)
	return -1
}

func TestTheStrictHomeSectionCountsFailuresAndNamesEachReason(t *testing.T) {
	page := render(fixtureRecords(t))
	for _, want := range []string{
		"## Strict Home acceptance",
		"**Failed** on 2 of 3 rows.",
		"| R02 | `worklist` | rep | 2899 ms | 750 ms | 30 | **FAILED**: p95 2899 ms, over 750 ms |",
		"| R05 | `home_brief` | rep | 26.0 ms | 200 ms | 30 | pass |",
		"| R06 | `admin_rail_embed_reindex_identities` | admin |  | 100 ms | 0 | **FAILED**: no data |",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
}
