// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// The published page: the reference, an earlier measurement and this version,
// side by side. A disagreement with the reference is published, not failed.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const replayPage = "docs/reference/deal-scenario-replay.md"

type replayEarlier struct {
	Commit  string                  `json:"commit"`
	Results map[string]replayResult `json:"results"`
}

func writeReplayExport(t *testing.T, path string, results map[string]replayResult) {
	t.Helper()
	raw, err := json.MarshalIndent(replayEarlier{Results: results}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(raw, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
}

func checkReplayPage(t *testing.T, cases []replayCase, current map[string]replayResult) {
	t.Helper()
	var earlier replayEarlier
	causes := map[string]string{}
	readReplayJSON(t, "earlier.json", &earlier)
	readReplayJSON(t, "causes.json", &causes)
	want := renderReplayPage(cases, earlier, current, causes)
	path := filepath.Join("..", "..", "..", filepath.FromSlash(replayPage))
	if *updateDealReplay {
		if err := os.WriteFile(path, []byte(want), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("results differ from the published ones in %s; rerun with -update-deal-replay and read the diff", replayPage)
	}
}

func replayAgrees(judged replayJudgment, action string, changed []string) bool {
	matches := map[string][]string{
		"keep": {"left_alone"}, "defer": {"left_alone"}, "ask_owner": {"ask_owner"}, "correct": {"correct"},
		"prospect": {"prospect"}, "close_or_review": {"close", "review_closure"},
	}
	unsupported := slices.ContainsFunc(changed, func(field string) bool { return !slices.Contains(judged.Allowed, field) })
	// A loss nobody was asked about misses a judgment that wants the owner's look.
	unasked := judged.OwnerReview && action == "close"
	return slices.Contains(matches[judged.Action], action) && !unsupported && !unasked
}

type replayTally struct {
	correct, losses, unsupported, missed, unresolved int
}

// dealReplayOutcome is one scenario's judgment and what one night came to.
type dealReplayOutcome struct {
	judged  replayJudgment
	action  string
	changed []string
}

func firstNight(c replayCase, got replayResult) dealReplayOutcome {
	return dealReplayOutcome{c.Expected, got.Action, got.Changed}
}

func afterUpdate(c replayCase, got replayResult) dealReplayOutcome {
	return dealReplayOutcome{c.Update.Expected, got.UpdateAction, got.UpdateChanged}
}

func tallyReplay(
	cases []replayCase, results map[string]replayResult, night func(replayCase, replayResult) dealReplayOutcome,
) replayTally {
	var sum replayTally
	eligible := []string{"correct", "close_or_review", "prospect", "ask_owner"}
	open := []string{"ask_owner", "review_closure", "prospect"}
	count := func(into *int, yes bool) {
		if yes {
			*into++
		}
	}
	for _, c := range cases {
		got := night(c, results[c.ID])
		count(&sum.correct, replayAgrees(got.judged, got.action, got.changed))
		count(&sum.losses, got.action == "close" && got.judged.Action != "close_or_review")
		count(&sum.missed, got.action == "left_alone" && slices.Contains(eligible, got.judged.Action))
		count(&sum.unresolved, slices.Contains(open, got.action))
		for _, field := range got.changed {
			count(&sum.unsupported, !slices.Contains(got.judged.Allowed, field))
		}
	}
	return sum
}

func (s replayTally) values() []int {
	return []int{s.correct, s.losses, s.unsupported, s.missed, s.unresolved}
}

func repeatedCalls(results map[string]replayResult) int {
	sum := 0
	for _, got := range results {
		sum += got.RepeatedCalls
	}
	return sum
}

// writeReplayTotals counts the first night and the update apart, each over all
// scenarios.
func writeReplayTotals(page *strings.Builder, cases []replayCase, earlier, current map[string]replayResult) {
	measured := len(earlier) == len(cases)
	then := func(value int) string {
		if !measured {
			return "not measured yet"
		}
		return fmt.Sprint(value)
	}
	labels := []string{
		"Correct out of 31", "Incorrect losses", "Unsupported writes", "Missed eligible actions", "Unresolved",
	}
	before := [2][]int{tallyReplay(cases, earlier, firstNight).values(), tallyReplay(cases, earlier, afterUpdate).values()}
	now := [2][]int{tallyReplay(cases, current, firstNight).values(), tallyReplay(cases, current, afterUpdate).values()}
	for i, label := range labels {
		fmt.Fprintf(page, "| %s | %s | %d | %s | %d |\n", label, then(before[0][i]), now[0][i], then(before[1][i]), now[1][i])
	}
	fmt.Fprintf(page, "| Repeated model calls on the second night | %s | %d | | |\n",
		then(repeatedCalls(earlier)), repeatedCalls(current))
}

func replayCell(judged replayJudgment, action string, changed []string) string {
	cell := "`" + action + "`"
	if len(changed) > 0 {
		cell += " (" + strings.Join(changed, ", ") + ")"
	}
	if !replayAgrees(judged, action, changed) {
		cell += ", differs"
	}
	return cell
}

const replayPageHead = `# Deal scenario replay

<!-- Generated by TestDealScenarioReplay; do not edit by hand. -->

These 31 deals are invented. They show what the nightly passes do with each one.
They are no claim about accuracy on real deals.

A stand-in replaces the model, so the page says nothing about how well a model reads mail.
The stage evidence is written directly. The pass that extracts it from mail is not replayed.

The reference column was written before any replay, in
[reference.json](../../backend/internal/compose/testdata/pipelinereplay/reference.json).
The test fails on an unsupported loss, a write to another deal, a repeated penalty,
a duplicate task or a prohibited change. It also fails when this page is out of date.
A plain disagreement with the reference is shown as "differs".
The earlier column is the product before this work, measured with the same harness.

The wording of 14 update mails changed after the first run, from
"Good news: we will sign ..." to "We will sign ...". The product reads no signing date
after a colon, because "If approved: we will sign" is a condition. Those rows
measured only that rule. ` + "`keep-pilot`" + ` keeps the colon form, so the limit stays visible.
No expectation was changed.

Rewrite the page with
` + "`make test-it DIR=backend/internal/compose RUN=TestDealScenarioReplay IT_ARGS=-update-deal-replay`" + `.

## Totals

| Measure | Earlier, first night | Current, first night | Earlier, update | Current, update |
|---|---:|---:|---:|---:|
`

func renderReplayPage(cases []replayCase, earlier replayEarlier, current map[string]replayResult, causes map[string]string) string {
	var page strings.Builder
	page.WriteString(replayPageHead)
	measured := len(earlier.Results) == len(cases)
	writeReplayTotals(&page, cases, earlier.Results, current)
	page.WriteString("\n## Scenarios\n\n| Scenario | Reference | Earlier | Current | After the update | Cause of a difference |\n|---|---|---|---|---|---|\n")
	for _, c := range cases {
		got := current[c.ID]
		then := "not measured yet"
		if old, ok := earlier.Results[c.ID]; ok && measured {
			then = replayCell(c.Expected, old.Action, old.Changed)
		}
		cause := ""
		if !replayAgrees(c.Expected, got.Action, got.Changed) ||
			!replayAgrees(c.Update.Expected, got.UpdateAction, got.UpdateChanged) {
			cause = causes[c.ID]
			if cause == "" {
				cause = "No cause recorded yet."
			}
		}
		fmt.Fprintf(&page, "| `%s`: %s | `%s`, then `%s` | %s | %s | %s | %s |\n",
			c.ID, c.Evidence, c.Expected.Action, c.Update.Expected.Action, then,
			replayCell(c.Expected, got.Action, got.Changed),
			replayCell(c.Update.Expected, got.UpdateAction, got.UpdateChanged), cause)
	}
	return page.String()
}
