// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// The replay runs each invented scenario three times: once, again on the same
// evidence, and once after a buyer update. Regenerate the published page with
//
//	make test-it DIR=backend/internal/compose RUN=TestDealScenarioReplay IT_ARGS=-update-deal-replay

import (
	"flag"
	"slices"
	"sync"
	"testing"
	"time"
)

var (
	updateDealReplay = flag.Bool("update-deal-replay", false, "rewrite the published replay page")
	exportDealReplay = flag.String("export-deal-replay", "", "write this version's results to a file")
)

// replayResult is what one scenario came to, in the reference file's words.
type replayResult struct {
	Action        string   `json:"action"`
	Changed       []string `json:"changed"`
	RepeatedCalls int      `json:"repeated_calls"`
	UpdateAction  string   `json:"update_action"`
	UpdateChanged []string `json:"update_changed"`
}

func TestDealScenarioReplay(t *testing.T) {
	t.Parallel()
	cases := loadReplayCases(t)
	var mu sync.Mutex
	results := map[string]replayResult{}
	t.Run("cases", func(t *testing.T) {
		for _, c := range cases {
			t.Run(c.ID, func(t *testing.T) {
				t.Parallel()
				result := replayScenario(t, c)
				mu.Lock()
				defer mu.Unlock()
				results[c.ID] = result
			})
		}
	})
	if len(results) != len(cases) {
		t.Fatalf("%d of %d scenarios finished, so nothing is published", len(results), len(cases))
	}
	if *exportDealReplay != "" {
		writeReplayExport(t, *exportDealReplay, results)
		return
	}
	checkReplayPage(t, cases, results)
}

func replayScenario(t *testing.T, c replayCase) replayResult {
	t.Helper()
	r := seedReplay(t, c)
	first := r.now.Add(time.Minute)

	r.propose(c.Model)
	r.topics = replayTopics(c.Facts.AboutOther)
	start, beside := r.observe(r.deal), r.observe(r.bystander)
	r.night(first)
	r.trace("night1")
	one := r.observe(r.deal)
	result := replayResult{Action: classify(start, one), Changed: replayChanged(start, one)}
	r.refuseProhibited(c.Expected, result.Changed)
	r.refuseOtherDeal(beside)

	calls := r.lane.calls + r.topics.calls
	r.night(first.Add(24 * time.Hour))
	r.trace("night2")
	two := r.observe(r.deal)
	result.RepeatedCalls = r.lane.calls + r.topics.calls - calls
	r.refuseNewOnSameEvidence(one, two)
	r.refuseOtherDeal(beside)

	r.arrive(c.Update.Event, first.Add(24*time.Hour+30*time.Minute))
	r.seedLedger(c.Update.Model)
	r.propose(c.Update.Model)
	r.topics = replayTopics(false)
	r.night(first.Add(25 * time.Hour))
	r.trace("night3")
	three := r.observe(r.deal)
	result.UpdateAction, result.UpdateChanged = classify(two, three), replayChanged(two, three)
	r.refuseProhibited(c.Update.Expected, result.UpdateChanged)
	r.refuseOtherDeal(beside)
	r.refuseHarm(three)
	return result
}

// replayTopics judges whether each quoted passage is about the deal it changes.
func replayTopics(aboutOther bool) *quoteTopic {
	if aboutOther {
		return &quoteTopic{own: dealTopicNotAbout, rest: dealTopicAbout, confidence: 0.95}
	}
	return &quoteTopic{own: dealTopicAbout, rest: dealTopicNotAbout, confidence: 0.95}
}

func (r *replayRun) refuseProhibited(judged replayJudgment, changed []string) {
	r.t.Helper()
	for _, field := range changed {
		if slices.Contains(judged.Prohibited, field) {
			r.t.Errorf("changed %s, which the reference prohibits: %s", field, judged.Reason)
		}
	}
}

func (r *replayRun) refuseNewOnSameEvidence(one, two replayState) {
	r.t.Helper()
	if changed := replayChanged(one, two); len(changed) > 0 {
		r.t.Errorf("the same evidence changed %v on a second night", changed)
	}
	if two.Questions > one.Questions {
		r.t.Errorf("the same evidence raised %d more close-date questions", two.Questions-one.Questions)
	}
	for _, task := range two.Tasks {
		if !slices.Contains(one.Tasks, task) {
			r.t.Errorf("the same evidence filed a new task %q", task)
		}
	}
}

// arrive logs the buyer's update as mail captured after the second night.
func (r *replayRun) arrive(event replayEvent, at time.Time) {
	r.t.Helper()
	r.seen = at
	r.log(event, at)
	r.e.WsExec(r.t, `UPDATE activity SET created_at = $2 WHERE id = $1`, r.mails[event.Key], at)
}

// refuseOtherDeal fails on a write to the other deal, after whichever night.
func (r *replayRun) refuseOtherDeal(beside replayState) {
	r.t.Helper()
	after := r.observe(r.bystander)
	if changed := replayChanged(beside, after); len(changed) > 0 || after.Questions > beside.Questions {
		r.t.Errorf("wrote to the other deal: %v", changed)
	}
	if len(after.Tasks) > len(beside.Tasks) {
		r.t.Errorf("filed tasks on the other deal: %v", after.Tasks)
	}
}

// refuseHarm fails on a repeated penalty or a duplicate task, whatever the
// reference expected.
func (r *replayRun) refuseHarm(last replayState) {
	r.t.Helper()
	if n := r.repeatedPenalties(); n > 0 {
		r.t.Errorf("%d messages moved the win chance twice", n)
	}
	sorted := slices.Sorted(slices.Values(last.Tasks))
	if len(slices.Compact(sorted)) != len(last.Tasks) {
		r.t.Errorf("duplicate tasks: %v", last.Tasks)
	}
}
