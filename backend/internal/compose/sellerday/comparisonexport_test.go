// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func liveCost(micros int64, took time.Duration) ReviewCost {
	return ReviewCost{Usage: TrialUsage{Known: true, Calls: 1, Micros: micros, InputTokens: 50}, Duration: took}
}

// observeRevision publishes the live answer for one fact revision and waits for the candidate.
func observeRevision(t *testing.T, trial *Comparison, input homereview.Input, live homereview.Result, revision string, prior bool, cost ReviewCost) ids.UUID {
	t.Helper()
	input.Revision, live.Revision = revision, revision
	input.Prior = nil
	if prior {
		input.Prior = &live
	}
	key := trial.observe(input, !prior, live, trial.plan.Start, cost, nil, func(context.Context) error { return nil })
	trial.Wait()
	return key
}

func judgeWait(owner context.Context, t *testing.T, trial *Comparison, key ids.UUID) {
	t.Helper()
	pair, err := trial.Compare(owner, key, expectedWait())
	if err != nil {
		t.Fatal(err)
	}
	var scores [2]Judgment
	for i, answer := range pair {
		scores[i] = Judgment{Invented: true}
		if answer.Decisions[0].Action == "wait" {
			scores[i] = Judgment{Action: true, Recipient: true, Date: true, Evidence: true}
		}
	}
	if err := trial.Judge(owner, key, [][2]Judgment{scores}); err != nil {
		t.Fatal(err)
	}
}

func TestComparisonReportsFreshStartsApart(t *testing.T) {
	plan, input, live := comparisonCase(t)
	plan.BudgetMicros = 300
	trial, err := NewComparison(plan, func() time.Time { return plan.Start }, func(context.Context, TrialPrompt) (TrialReply, error) { return validTrial(), nil })
	if err != nil {
		t.Fatal(err)
	}
	owner := principal.WithActor(t.Context(), principal.Principal{Type: principal.PrincipalHuman, UserID: plan.Reviewer})
	observeRevision(t, trial, input, live, "updated", true, liveCost(10, time.Second))
	fresh := observeRevision(t, trial, input, live, "fresh", false, liveCost(20, 2*time.Second))
	input.Partial = true
	if !observeRevision(t, trial, input, live, "partial", false, liveCost(5, time.Second)).IsZero() {
		t.Fatal("a partial portfolio became a case")
	}
	judgeWait(owner, t, trial, fresh)

	report, err := trial.Report(owner)
	if err != nil {
		t.Fatal(err)
	}
	all, first := report.CaseTotals, report.FreshStart
	if all.Eligible != 3 || all.Excluded != 1 || all.Matched != 2 || all.Judged != 1 || all.Unresolved != 1 || all.CandidateCost.Usage.InputTokens != 200 || report.Baseline.Usage.Micros != 35 {
		t.Fatalf("the totals of every case changed: %+v", report)
	}
	if first.Eligible != 2 || first.Excluded != 1 || first.Matched != 1 || first.Judged != 1 || first.Improved != 1 || first.Unresolved != 0 {
		t.Fatalf("fresh-start counts: %+v", first)
	}
	if first.LiveCost.Usage.Micros != 20 || first.LiveCost.Duration != 2*time.Second || first.CandidateCost.Usage.Micros != 30 || first.CandidateCost.Usage.InputTokens != 100 {
		t.Fatalf("fresh-start costs: live %+v candidate %+v", first.LiveCost, first.CandidateCost)
	}
	for name, cost := range map[string]ReviewCost{"live": all.LiveCost, "candidate": all.CandidateCost, "fresh live": first.LiveCost, "fresh candidate": first.CandidateCost} {
		if cost.RequestsPerHundredLines != 100 {
			t.Errorf("%s: one request for each line reads as %v per hundred lines", name, cost.RequestsPerHundredLines)
		}
	}
	if first.CandidateCost.MicrosPerSupportedAction == nil || *first.CandidateCost.MicrosPerSupportedAction != 30 {
		t.Errorf("fresh-start cost per supported action: %+v", first.CandidateCost)
	}
	if saved := savedComparison(t, plan).LastObserved.FreshStart; saved.Judged != 1 || saved.Eligible != 2 {
		t.Fatalf("the saved totals lost the fresh starts: %+v", saved)
	}
}

func TestComparisonExportNamesBothAnswersWithoutReviewerNotes(t *testing.T) {
	plan, input, live := comparisonCase(t)
	plan.BudgetMicros = 300
	trial, err := NewComparison(plan, func() time.Time { return plan.Start }, func(context.Context, TrialPrompt) (TrialReply, error) { return validTrial(), nil })
	if err != nil {
		t.Fatal(err)
	}
	owner := principal.WithActor(t.Context(), principal.Principal{Type: principal.PrincipalHuman, UserID: plan.Reviewer})
	if _, _, err := trial.Export(principal.WithActor(t.Context(), principal.Principal{Type: principal.PrincipalAgent, UserID: plan.Reviewer})); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("an agent exported record text: %v", err)
	}
	key := observeRevision(t, trial, input, live, "fresh", false, liveCost(20, time.Second))
	judgeWait(owner, t, trial, key)

	report, cases, err := trial.Export(owner)
	if err != nil {
		t.Fatal(err)
	}
	exported := readExport(t, cases)
	if len(exported) != 1 {
		t.Fatalf("exported %d cases", len(exported))
	}
	got := exported[0]
	if got.ID != key || !got.FreshStart || got.Failed || got.Withheld || got.RequestEvidence != got.Evidence || !strings.Contains(got.Evidence, "Buyer requested Friday") {
		t.Fatalf("case header: %+v", got)
	}
	if len(got.Live.Decisions) != 1 || got.Live.Decisions[0].Why != "private live answer" || got.Live.Decisions[0].ID != "f1" {
		t.Fatalf("live answer: %+v", got.Live)
	}
	if len(got.Candidate.Decisions) != 1 || got.Candidate.Decisions[0].Action != "wait" || got.Candidate.Decisions[0].Why != "Buyer requested Friday." {
		t.Fatalf("candidate answer: %+v", got.Candidate)
	}
	if got.LiveCost.Requests != 1 || got.CandidateCost.Requests != 1 || got.LiveCost.Usage.Micros != 20 || got.CandidateCost.Usage.InputTokens != 100 || got.CandidateCost.Usage.Micros != 30 {
		t.Fatalf("costs: %+v %+v", got.LiveCost, got.CandidateCost)
	}
	for _, path := range []string{report, cases} {
		raw := privateFile(t, path)
		if strings.Contains(string(raw), expectedWait()[0].Expected) {
			t.Fatalf("%s holds the reviewer's reference", path)
		}
	}
	var summary ComparisonSummary
	if err := json.Unmarshal(privateFile(t, report), &summary); err != nil || summary.FreshStart.Judged != 1 {
		t.Fatalf("report %+v: %v", summary, err)
	}
}

func TestAFailedCaseStillReportsItsRequestRate(t *testing.T) {
	item := comparisonCaseRecord{lines: 2, baseline: liveCost(20, time.Second), usage: TrialUsage{Known: true, Calls: 1}}
	if got := item.export(); !got.Failed || got.LiveCost.RequestsPerHundredLines != 50 || got.CandidateCost.RequestsPerHundredLines != 50 {
		t.Fatalf("a paid case reads as free: %+v", got)
	}
}

func TestComparisonExportWithholdsACaseTheReaderLostAccessTo(t *testing.T) {
	plan, input, live := comparisonCase(t)
	trial, err := NewComparison(plan, func() time.Time { return plan.Start }, func(context.Context, TrialPrompt) (TrialReply, error) { return validTrial(), nil })
	if err != nil {
		t.Fatal(err)
	}
	// The input keeps an earlier answer, so only the flag from the live review marks the start fresh.
	revoked := false
	trial.observe(input, true, live, plan.Start, liveCost(20, time.Second), nil, func(context.Context) error {
		if revoked {
			return errors.New("revoked")
		}
		return nil
	})
	trial.Wait()
	revoked = true
	_, cases, err := trial.Export(principal.WithActor(t.Context(), principal.Principal{Type: principal.PrincipalHuman, UserID: plan.Reviewer}))
	if err != nil {
		t.Fatal(err)
	}
	exported := readExport(t, cases)
	if len(exported) != 1 || !exported[0].Withheld || !exported[0].FreshStart || exported[0].Evidence != "" || exported[0].RequestEvidence != "" || exported[0].Live.Decisions != nil || exported[0].CandidateCost.Usage.Micros != 30 {
		t.Fatalf("a revoked case kept its text or lost its counts: %+v", exported)
	}
	if strings.Contains(string(privateFile(t, cases)), "Friday") {
		t.Fatal("the export kept record text the reader can no longer read")
	}
}

func TestComparisonExportWaitsForTheRunningCase(t *testing.T) {
	plan, input, live := comparisonCase(t)
	release := make(chan struct{})
	trial, err := NewComparison(plan, func() time.Time { return plan.Start }, func(context.Context, TrialPrompt) (TrialReply, error) {
		<-release
		return validTrial(), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	owner := principal.WithActor(t.Context(), principal.Principal{Type: principal.PrincipalHuman, UserID: plan.Reviewer})
	trial.observe(input, true, live, plan.Start, liveCost(20, time.Second), nil, func(context.Context) error { return nil })
	if _, _, err := trial.Export(owner); !errors.Is(err, apperrors.ErrConflict) || !strings.Contains(err.Error(), "still running") {
		t.Fatalf("exported while the candidate ran: %v", err)
	}
	close(release)
	trial.Wait()
	_, cases, err := trial.Export(owner)
	if err != nil {
		t.Fatal(err)
	}
	if exported := readExport(t, cases); len(exported) != 1 || exported[0].CandidateCost.Usage.Micros != 30 {
		t.Fatalf("the finished case: %+v", exported)
	}
}

func TestComparisonCountsABudgetStopAsAFreshExclusion(t *testing.T) {
	plan, input, live := comparisonCase(t)
	trial, err := NewComparison(plan, func() time.Time { return plan.Start }, func(context.Context, TrialPrompt) (TrialReply, error) { return validTrial(), nil })
	if err != nil {
		t.Fatal(err)
	}
	if !trial.observe(input, true, live, plan.Start, liveCost(plan.BudgetMicros+1, time.Second), nil, func(context.Context) error { return nil }).IsZero() {
		t.Fatal("a live review past the budget became a case")
	}
	trial.Wait()
	report, err := trial.Report(principal.WithActor(t.Context(), principal.Principal{Type: principal.PrincipalHuman, UserID: plan.Reviewer}))
	if err != nil {
		t.Fatal(err)
	}
	if report.Excluded != 1 || report.FreshStart.Excluded != 1 || trial.Observed() != 1 {
		t.Fatalf("excluded %d, fresh %d, observed %d", report.Excluded, report.FreshStart.Excluded, trial.Observed())
	}
}

func readExport(t *testing.T, path string) []CaseExport {
	t.Helper()
	var out []CaseExport
	if err := json.Unmarshal(privateFile(t, path), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func privateFile(t *testing.T, path string) []byte {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("private export %s: %v %v", path, info, err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
