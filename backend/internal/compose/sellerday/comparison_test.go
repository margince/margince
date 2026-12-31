// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/promptlang"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

func comparisonCase(t *testing.T) (ComparisonPlan, homereview.Input, homereview.Result) {
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	plan := ComparisonPlan{Directory: t.TempDir(), Role: "rep", ID: ids.NewV7(), Start: now, End: now.Add(72 * time.Hour), Reader: ids.NewV7(), Reviewer: ids.NewV7(), BudgetMicros: 120, MaxCallMicros: 100, Limit: 10, Minimum: 1}
	if err := os.Chmod(plan.Directory, 0o700); err != nil {
		t.Fatal(err)
	}
	live := homereview.Result{Day: now.Format(time.DateOnly), Reader: plan.Reader.String(), Revision: "one", At: now, Decisions: []homereview.Decision{{ID: "open", Action: "act", Why: "private live answer"}}}
	in := homereview.Input{Reader: live.Reader, Day: live.Day, Revision: live.Revision, Prior: &live, Facts: []homereview.Fact{{ID: "open", Kind: "deal", Summary: "Buyer requested Friday.", Record: "0198f3a1-7c42-7e0b-9d51-2a6f4b8c2d00", WaitingUntil: "2026-06-19"}}}
	return plan, in, live
}

func expectedWait() []ReferenceAction {
	return []ReferenceAction{{Fact: "f1", Expected: "Wait until Friday", Evidence: "Buyer requested Friday", Required: true}}
}

func validTrial() TrialReply {
	return TrialReply{Answer: `{"first":"","decisions":[{"id":"f1","action":"wait","why":"Buyer requested Friday.","review":"2026-06-19"}]}`, Usage: TrialUsage{Calls: 1, Micros: 30, Known: true, InputTokens: 100, OutputTokens: 20}}
}

func TestComparisonKeepsLiveAnswersOutOfTheCandidate(t *testing.T) {
	plan, input, live := comparisonCase(t)
	now := plan.Start
	input.Language = "de"
	called := make(chan TrialPrompt, 1)
	trial, err := NewComparison(plan, func() time.Time { return now }, func(_ context.Context, p TrialPrompt) (TrialReply, error) {
		called <- p
		return validTrial(), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	valid := func(context.Context) error { return nil }
	key := trial.observe(input, false, live, now, ReviewCost{Usage: TrialUsage{Known: true}}, nil, valid)
	trial.Wait()
	select {
	case prompt := <-called:
		if !strings.Contains(CandidateRequest(prompt).System, promptlang.Rule(input.Language)) {
			t.Fatal("missing reader language in the candidate instructions")
		}
		if strings.Contains(prompt.Evidence, "private live answer") || !strings.Contains(prompt.Evidence, "Buyer requested Friday") || prompt.MaxMicros != 100 {
			t.Fatal("wrong evidence or budget")
		}
	default:
		t.Fatal("no independent call")
	}
	if key.IsZero() || !trial.observe(input, false, live, now, ReviewCost{Usage: TrialUsage{Known: true}}, nil, valid).IsZero() {
		t.Fatal("repeated evidence ran twice")
	}
	if _, err := trial.answers(t.Context(), key); err == nil {
		t.Fatal("answers available before independent judgment")
	}
	if err := trial.reference(t.Context(), key, expectedWait()); err != nil {
		t.Fatal(err)
	}
	pair, err := trial.answers(t.Context(), key)
	if err != nil || pair[0].Decisions[0].Action == pair[1].Decisions[0].Action {
		t.Fatalf("missing independent pair: %+v %v", pair, err)
	}
	if live.Decisions[0].Why != "private live answer" {
		t.Fatal("live result changed")
	}
	if summary := trial.summary(); summary.SpentMicros != 30 || summary.Matched != 1 {
		t.Fatalf("%+v", summary)
	}
	input.Revision = "next"
	live.Revision = "next"
	if !trial.observe(input, false, live, now, ReviewCost{Usage: TrialUsage{Known: true}}, nil, valid).IsZero() {
		t.Fatal("accepted beyond maximum spend")
	}
	trial.Wait()
}

func TestComparisonFailuresNeverPublish(t *testing.T) {
	for _, failure := range []string{"late", "panic", "stop", "revoke", "invalid"} {
		t.Run(failure, func(t *testing.T) {
			plan, input, live := comparisonCase(t)
			now := plan.Start
			var revoked bool
			var trial *Comparison
			var err error
			trial, err = NewComparison(plan, func() time.Time { return now }, func(ctx context.Context, p TrialPrompt) (TrialReply, error) {
				switch failure {
				case "panic":
					panic("provider")
				case "late":
					now = plan.End
				case "stop":
					trial.Stop()
				case "revoke":
					revoked = true
				case "invalid":
					return TrialReply{}, errors.New("unmetered")
				}
				return validTrial(), nil
			})
			if err != nil {
				t.Fatal(err)
			}
			key := trial.observe(input, false, live, now, ReviewCost{Usage: TrialUsage{Known: true}}, nil, func(context.Context) error {
				if revoked {
					return errors.New("lost access")
				}
				return nil
			})
			trial.Wait()
			report := trial.summary()
			if key.IsZero() || report.Matched != 0 || report.SpentMicros < 30 || live.Decisions[0].Action != "act" {
				t.Fatalf("unsafe publication or accounting: %+v", report)
			}
		})
	}
}

func TestComparisonRequiresIndependentOwnerDecision(t *testing.T) {
	plan, input, live := comparisonCase(t)
	now := plan.Start
	trial, err := NewComparison(plan, func() time.Time { return now }, func(context.Context, TrialPrompt) (TrialReply, error) { return validTrial(), nil })
	if err != nil {
		t.Fatal(err)
	}
	owner := principal.WithActor(t.Context(), principal.Principal{Type: principal.PrincipalHuman, UserID: plan.Reviewer})
	other := principal.WithActor(t.Context(), principal.Principal{Type: principal.PrincipalAgent, UserID: plan.Reviewer})
	revoked := false
	key := trial.observe(input, false, live, now, ReviewCost{Usage: TrialUsage{Known: true, Calls: 2}}, nil, func(context.Context) error {
		if revoked {
			return errors.New("revoked")
		}
		return nil
	})
	trial.Wait()
	if _, err := trial.Examples(other); err == nil {
		t.Fatal("agent got owner evidence")
	}
	examples, err := trial.Examples(owner)
	if err != nil || len(examples) != 1 || examples[0].ID != key || strings.Contains(examples[0].Evidence, "private live answer") {
		t.Fatalf("blind evidence: %+v %v", examples, err)
	}
	pair, err := trial.Compare(owner, key, expectedWait())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := trial.Compare(owner, key, expectedWait()); err == nil {
		t.Fatal("changed the reference after seeing answers")
	}
	var scores [2]Judgment
	for i, answer := range pair {
		if answer.Decisions[0].Action == "wait" {
			scores[i] = Judgment{Action: true, Recipient: true, Date: true, Evidence: true}
		} else {
			scores[i] = Judgment{Invented: true}
		}
	}
	if err := trial.Judge(owner, key, [][2]Judgment{scores}); err != nil {
		t.Fatal(err)
	}
	if err := trial.Judge(owner, key, [][2]Judgment{scores}); err == nil {
		t.Fatal("second judgment accepted")
	}
	if trial.summary().MeetsReaderTarget {
		t.Fatal("ended early")
	}
	now = plan.End
	report, err := trial.Report(owner)
	if err != nil || !report.MeetsReaderTarget || report.Improved != 1 || report.Live.Invented != 1 || report.Candidate.Supported != 1 {
		t.Fatalf("%+v %v", report, err)
	}
	assertSavedScores(t, plan, key)
	revoked = true
	if _, err := trial.Compare(owner, key, nil); err == nil {
		t.Fatal("read after revocation")
	}
}

func TestAFactTheEvidenceLeavesOutIsNeverScored(t *testing.T) {
	plan, input, live := comparisonCase(t)
	input.Facts, live.Decisions = nil, nil
	for i := range 25 {
		id := fmt.Sprintf("lead:%d", i)
		input.Facts = append(input.Facts, homereview.Fact{ID: id, Kind: leadKind, Owner: "me", Summary: "A lead that got our first mail."})
		live.Decisions = append(live.Decisions, homereview.Decision{ID: id, Action: "routine"})
	}
	trial, err := NewComparison(plan, func() time.Time { return plan.Start }, func(context.Context, TrialPrompt) (TrialReply, error) {
		t.Error("paid for a case the reviewer cannot score")
		return validTrial(), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	key := trial.observe(input, false, live, plan.Start, ReviewCost{Usage: TrialUsage{Known: true}}, nil, func(context.Context) error { return nil })
	trial.Wait()
	if report := trial.summary(); key.IsZero() || report.Failed != 1 || report.Matched != 0 || trial.cases[key].evidence != "" {
		t.Fatalf("an incomplete case became scorable: %+v", report)
	}
}

func TestStoppedComparisonCancelsAnOutstandingCall(t *testing.T) {
	plan, input, live := comparisonCase(t)
	started, cancelled := make(chan struct{}), make(chan struct{})
	trial, err := NewComparison(plan, func() time.Time { return plan.Start }, func(ctx context.Context, _ TrialPrompt) (TrialReply, error) {
		close(started)
		<-ctx.Done()
		close(cancelled)
		return validTrial(), ctx.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	valid := func(context.Context) error { return nil }
	if key := trial.observe(input, false, live, plan.Start, ReviewCost{Usage: TrialUsage{Known: true}}, nil, valid); key.IsZero() {
		t.Fatal("window closed")
	}
	<-started
	saved := savedComparison(t, plan)
	trial.Stop()
	select {
	case <-cancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("the outstanding call kept running after Stop")
	}
	trial.Wait()
	if report := trial.summary(); saved.LastObserved.UnknownCosts != 1 || report.Matched != 0 || report.SpentMicros != 30 || report.MeetsReaderTarget {
		t.Fatalf("%+v", report)
	}
}

func TestComparisonPricesEveryAttemptOnceAndStopsOnMissingCosts(t *testing.T) {
	plan, input, live := comparisonCase(t)
	trial, err := NewComparison(plan, func() time.Time { return plan.Start }, func(context.Context, TrialPrompt) (TrialReply, error) { return validTrial(), nil })
	if err != nil {
		t.Fatal(err)
	}
	_, meter := trial.measure(t.Context(), plan.Reader)
	price := func(ai.Call) (ai.ModelRate, bool) {
		return ai.ModelRate{Provider: "fixture", ModelID: "trial", InputPerMTokMicroUSD: 1000000, OutputPerMTokMicroUSD: 2000000}, true
	}
	call := ai.Call{LogicalCallID: ids.NewV7(), Attempt: 1, Provider: "fixture", ModelID: "trial", TokensIn: 4, TokensOut: 2, CachedTokens: 1}
	retry := call
	retry.Attempt++
	refused := ai.Call{LogicalCallID: ids.NewV7(), Attempt: 1, UnbilledRefusal: ai.UnbilledRefusal(model.Response{}, ai.ErrProviderQuota)}
	unsent := ai.Call{LogicalCallID: ids.NewV7(), Attempt: 1, Undispatched: true}
	meter.record([]ai.Call{refused, call, retry, call, unsent}, price)
	cost := meter.cost(plan.Start.Add(time.Second))
	if cost.Usage.Calls != 3 || cost.Usage.Micros != 16 || cost.Usage.Retries != 1 || cost.Usage.CachedTokens != 2 {
		t.Fatalf("meter %+v", cost)
	}
	valid := func(context.Context) error { return nil }
	trial.observe(input, false, live, plan.Start, cost, nil, valid)
	trial.Wait()
	if report := trial.summary(); report.SpentMicros != 46 || report.Baseline.Usage.Micros != 16 || report.CandidateCost.Usage.Micros != 30 || report.LiveP95 != time.Second {
		t.Fatalf("report %+v", report)
	}
	input.Revision = "new"
	live.Revision = input.Revision
	trial.observe(input, false, live, plan.Start, ReviewCost{}, nil, valid)
	trial.Wait()
	if saved := savedComparison(t, plan); saved.LastObserved.UnknownCosts != 1 || saved.LastObserved.SpentMicros != 46 {
		t.Fatalf("missing unknown charge: %+v", saved)
	}
	if report := trial.summary(); report.UnknownCosts != 1 || report.MicrosPerHundredLines != nil || report.MeetsReaderTarget || !trial.stopped {
		t.Fatalf("unknown live usage %+v", report)
	}
}

func TestComparisonDistinguishesReuseFromUnmeteredCalls(t *testing.T) {
	plan, _, _ := comparisonCase(t)
	c, err := NewComparison(plan, func() time.Time { return plan.Start }, func(context.Context, TrialPrompt) (TrialReply, error) { return validTrial(), nil })
	if err != nil {
		t.Fatal(err)
	}
	ctx, meter := c.measure(t.Context(), plan.Reader)
	if reuse := meter.cost(plan.Start); !reuse.Usage.Known || reuse.Usage.Micros != 0 {
		t.Fatalf("reuse %+v", reuse)
	}
	LiveReviewDispatched(ctx)
	if meter.cost(plan.Start).Usage.Known {
		t.Fatal("unmetered dispatch was free")
	}
}

func TestComparisonWindowCannotRestartItsAllowance(t *testing.T) {
	plan, _, _ := comparisonCase(t)
	now := func() time.Time { return plan.Start }
	model := func(context.Context, TrialPrompt) (TrialReply, error) { return validTrial(), nil }
	first, err := NewComparison(plan, now, model)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewComparison(plan, now, model); !errors.Is(err, os.ErrExist) {
		t.Fatalf("parallel: %v", err)
	}
	first.Stop()
	if _, err := NewComparison(plan, now, model); !errors.Is(err, os.ErrExist) {
		t.Fatalf("restart: %v", err)
	}
}

func TestComparisonReservesLiveRetriesBeforeDispatch(t *testing.T) {
	plan, input, live := comparisonCase(t)
	rate := ai.ModelRate{Provider: "fixture", ModelID: "trial", InputPerMTokMicroUSD: 1000000, OutputPerMTokMicroUSD: 1000000}
	req := model.Request{System: "Check", MaxTokens: 50}
	plan.MaxCallMicros = ai.HomeReservation(rate, req)
	plan.BudgetMicros = 2 * plan.MaxCallMicros
	now := plan.Start
	trial, err := NewComparison(plan, func() time.Time { return now }, func(context.Context, TrialPrompt) (TrialReply, error) { return validTrial(), nil })
	if err != nil {
		t.Fatal(err)
	}
	defer trial.Stop()
	recorder := TrialRecorder{Rate: func(ai.Call) (ai.ModelRate, bool) { return rate, true }}
	reserve := func(ctx context.Context) error {
		return recorder.ReserveComparison(ctx, rate.Provider, rate.ModelID, req)
	}
	if !errors.Is(reserve(t.Context()), ai.ErrBudgetDeferred) {
		t.Fatal("unbound request allowed")
	}
	ctx, meter := trial.measure(t.Context(), plan.Reader)
	other, _ := trial.measure(t.Context(), plan.Reader)
	for range 2 {
		if err := reserve(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if !errors.Is(reserve(other), ai.ErrBudgetDeferred) {
		t.Fatal("simultaneous request consumed the same budget")
	}
	call := ai.Call{LogicalCallID: ids.NewV7(), Attempt: 1, Provider: rate.Provider, ModelID: rate.ModelID, TokensIn: 5, TokensOut: 1}
	retry := call
	retry.Attempt++
	meter.record([]ai.Call{call, retry}, recorder.Rate)
	now = plan.End
	if !trial.observe(input, false, live, plan.Start, meter.cost(now), nil, nil).IsZero() {
		t.Fatal("late reply triggered another call")
	}
	trial.Wait()
	if saved := savedComparison(t, plan); saved.LastObserved.SpentMicros != 12 {
		t.Fatalf("missing late charge: %+v", saved)
	}
	if report := trial.summary(); report.SpentMicros != 12 || report.Baseline.Usage.Retries != 1 || report.Matched != 0 || trial.pending != 0 {
		t.Fatalf("late usage %+v", report)
	}
	if !errors.Is(reserve(ctx), ai.ErrBudgetDeferred) {
		t.Fatal("expired request allowed")
	}
}

func TestComparisonCountsMalformedCandidateAsMissing(t *testing.T) {
	plan, input, live := comparisonCase(t)
	now := plan.Start
	trial, err := NewComparison(plan, func() time.Time { return now }, func(context.Context, TrialPrompt) (TrialReply, error) {
		reply := validTrial()
		reply.Answer = "invalid"
		return reply, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer trial.Stop()
	owner := principal.WithActor(t.Context(), principal.Principal{Type: principal.PrincipalHuman, UserID: plan.Reviewer})
	key := trial.observe(input, false, live, now, ReviewCost{Usage: TrialUsage{Known: true}}, nil, func(context.Context) error { return nil })
	trial.Wait()
	examples, err := trial.Examples(owner)
	if err != nil || len(examples) != 1 || examples[0].ID != key {
		t.Fatalf("failed attempt was lost: %+v %v", examples, err)
	}
	pair, err := trial.Compare(owner, key, expectedWait())
	if err != nil || len(pair[0].Decisions)+len(pair[1].Decisions) != 1 {
		t.Fatalf("want one absent answer: %+v %v", pair, err)
	}
	good := Judgment{Action: true, Recipient: true, Date: true, Evidence: true}
	if err := trial.Judge(owner, key, [][2]Judgment{{good, good}}); err != nil {
		t.Fatal(err)
	}
	now = plan.End
	report, err := trial.Report(owner)
	if err != nil || report.MeetsReaderTarget || report.Failed != 1 || report.Matched != 0 || report.Unresolved != 0 || report.Candidate.Missing != 1 || report.Worse != 1 || report.Required != 1 {
		t.Fatalf("missing advice %+v %v", report, err)
	}
}

func TestMoreCorrectAnswersCannotOffsetADroppedObligation(t *testing.T) {
	required := ReferenceAction{Required: true}
	right := Judgment{Action: true, Recipient: true, Date: true, Evidence: true}
	missed := Judgment{Missing: true}
	var report ComparisonSummary
	report.countActions(&comparisonCaseRecord{
		reference: []ReferenceAction{required, required, required},
		scores:    [][2]Judgment{{missed, right}, {missed, right}, {right, missed}},
	})
	if report.Improved != 2 || report.Worse != 1 || report.Candidate.Missing != 1 || report.betterAdvice() {
		t.Fatalf("a better average hid a lost obligation: %+v", report)
	}
}

func TestComparisonSeparatesChangedSourcesAndFirstCallCosts(t *testing.T) {
	plan, input, live := comparisonCase(t)
	now := plan.Start
	trial, err := NewComparison(plan, func() time.Time { return now }, func(context.Context, TrialPrompt) (TrialReply, error) {
		now = now.Add(3 * time.Second)
		return validTrial(), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	check := func(context.Context) error { return nil }
	cost := ReviewCost{Duration: time.Second, Usage: TrialUsage{Known: true, Calls: 1, Micros: 4}}
	live.Revision = "stale"
	if !trial.observe(input, false, live, now, cost, nil, check).IsZero() {
		t.Fatal("matched different revisions")
	}
	trial.Wait()
	input.Revision, live.Revision = "next", "next"
	cost.Duration = 2 * time.Second
	trial.observe(input, false, live, now, cost, nil, check)
	trial.Wait()
	report := trial.summary()
	if report.RevisionMismatches != 1 || report.Eligible != 2 || report.Excluded != 1 || report.Matched != 1 {
		t.Fatalf("source coverage: %+v", report)
	}
	if report.FirstLive != time.Second || report.FirstCandidate != 3*time.Second || report.LiveP50 != 2*time.Second {
		t.Fatalf("first and matched durations: %+v", report)
	}
	if report.MicrosPerHundredLines == nil || *report.MicrosPerHundredLines != 1900 {
		t.Fatalf("expected 38 microdollars across two lines: %+v", report)
	}
}

func TestReferenceIncludesWorkMissingFromHome(t *testing.T) {
	plan, input, live := comparisonCase(t)
	live.Decisions = nil
	trial, err := NewComparison(plan, func() time.Time { return plan.Start }, func(context.Context, TrialPrompt) (TrialReply, error) { return validTrial(), nil })
	if err != nil {
		t.Fatal(err)
	}
	key := trial.observe(input, false, live, plan.Start, ReviewCost{Usage: TrialUsage{Known: true}}, nil, func(context.Context) error { return nil })
	trial.Wait()
	if err := trial.reference(t.Context(), key, expectedWait()); err != nil {
		t.Fatal(err)
	}
	correct := Judgment{Action: true, Recipient: true, Date: true, Evidence: true}
	if err := trial.recordScores(t.Context(), key, [][2]Judgment{{correct, correct}}); err != nil {
		t.Fatal(err)
	}
	if got := trial.summary(); got.Live.Missing != 1 || got.Live.Supported != 0 || got.Improved != 1 {
		t.Fatalf("omitted action: %+v", got)
	}
}

// qualifiedTrial judges one case in favour of the candidate, then ends the window.
func qualifiedTrial(ctx context.Context, t *testing.T, role string, shared ComparisonPlan) *Comparison {
	t.Helper()
	plan, input, live := comparisonCase(t)
	plan.Role, plan.Reviewer, plan.Start, plan.End = role, shared.Reviewer, shared.Start, shared.End
	now := plan.Start
	trial, err := NewComparison(plan, func() time.Time { return now }, func(context.Context, TrialPrompt) (TrialReply, error) { return validTrial(), nil })
	if err != nil {
		t.Fatal(err)
	}
	live.Decisions = nil
	key := trial.observe(input, false, live, now, ReviewCost{Usage: TrialUsage{Known: true, Calls: 2}}, nil, func(context.Context) error { return nil })
	trial.Wait()
	if _, err := trial.Compare(ctx, key, expectedWait()); err != nil {
		t.Fatal(err)
	}
	right := Judgment{Action: true, Recipient: true, Date: true, Evidence: true}
	if err := trial.Judge(ctx, key, [][2]Judgment{{right, right}}); err != nil {
		t.Fatal(err)
	}
	now = plan.End
	return trial
}

func TestComparisonNeedsBothRolesInTheSameWindow(t *testing.T) {
	plan, _, _ := comparisonCase(t)
	ctx := principal.WithActor(t.Context(), principal.Principal{Type: principal.PrincipalHuman, UserID: plan.Reviewer})
	seller, manager := qualifiedTrial(ctx, t, "rep", plan), qualifiedTrial(ctx, t, managerRole, plan)
	for _, alone := range []*Comparison{seller, manager} {
		report, err := ReportComparison(ctx, alone)
		if err != nil || !report.Readers[alone.plan.Reader].MeetsReaderTarget || report.ReadyForDecision {
			t.Fatalf("one role alone: %+v %v", report, err)
		}
	}
	if both, err := ReportComparison(ctx, seller, manager); err != nil || !both.ReadyForDecision {
		t.Fatalf("both roles: %+v %v", both, err)
	}
	if _, err := ReportComparison(ctx, seller, seller); err == nil {
		t.Fatal("duplicate reader counted twice")
	}
	shorter := plan
	shorter.End = plan.End.Add(-time.Hour)
	if _, err := ReportComparison(ctx, seller, qualifiedTrial(ctx, t, managerRole, shorter)); err == nil {
		t.Fatal("combined two different windows")
	}
}

func TestTrialCitesTheDocumentsTheModelSees(t *testing.T) {
	plan, input, _ := comparisonCase(t)
	deal := &input.Facts[0]
	for range 40 {
		deal.Documents = append(deal.Documents, homereview.DealDocument{Version: ids.NewV7(), Name: "Offer.pdf"})
	}
	input.Prior = nil
	review, err := homereview.Prepare(input, plan.Start)
	if err != nil {
		t.Fatal(err)
	}
	sources, err := trialEvidence(*deal, []string{"deal:" + deal.Record})
	if err != nil {
		t.Fatalf("a long document history: %v", err)
	}
	if shown := strings.Count(review.Evidence, "Offer.pdf"); shown == 0 || len(sources) != 1+shown {
		t.Fatalf("the model saw %d documents, the trial cites %d sources", shown, len(sources))
	}
}

func TestBlindAnswersHideFieldsOnlyTheLiveReviewFills(t *testing.T) {
	record := ids.NewV7().String()
	lead := homereview.Decision{ID: "lead:a", Engagement: "networking", Happened: "Casey wrote.", NextStep: "Send the quote.", LeadIntent: "buyer", Evidence: record, SuggestDeal: true}
	deal := homereview.Decision{ID: "deal:b", Action: "check", Why: "Confirm the date.", Evidence: record}
	got := blindDecisions([]homereview.Decision{lead, deal}, map[string]string{"lead:a": "f1", "deal:b": "f2"})
	lead.ID, lead.SuggestDeal = "f1", false
	deal.ID, deal.Evidence = "f2", ""
	if got[0] != lead || got[1] != deal {
		t.Fatalf("blind answers %+v", got)
	}
}

func TestALongHistoryKeepsTheSubjectAndTheCitedRecord(t *testing.T) {
	deal := ids.NewV7()
	fact := homereview.Fact{ID: "deal:" + deal.String()}
	refs := []string{fact.ID, "contact:" + ids.NewV7().String(), "project:" + ids.NewV7().String()}
	for range 8 {
		fact.Documents = append(fact.Documents, homereview.DealDocument{Version: ids.NewV7()})
	}
	var oldest string
	for range 24 {
		oldest = ids.NewV7().String()
		refs = append(refs, "history:"+oldest)
	}
	sources, err := trialEvidence(fact, refs)
	if err != nil || len(sources) != 34 {
		t.Fatalf("%d sources: %v", len(sources), err)
	}
	cited := citedSources(sources, oldest)
	if len(cited) != 32 || cited[0].ID != deal || cited[1].ID.String() != oldest {
		t.Fatalf("saved line cites %d sources, first %+v", len(cited), cited[:2])
	}
	if slices.ContainsFunc(cited, func(s AdviceSource) bool { return s.Kind == contactEvidence }) {
		t.Fatal("a contact took the place of a document or message")
	}
	if len(sources) != 34 || sources[1].Kind != attachmentEvidence {
		t.Fatal("one decision changed the evidence of the next")
	}
}

func TestASkipWithoutAReasonIsNoFailedLine(t *testing.T) {
	skip := homereview.Decision{ID: "mail:a", Action: "skip"}
	widgets := trialWidgets{lines: map[string]AdviceProposal{skip.ID: {}}}
	if got, err := widgets.readBack(t.Context(), skip, time.Time{}); err != nil || got != skip {
		t.Fatalf("skip %+v: %v", got, err)
	}
}

func assertSavedScores(t *testing.T, plan ComparisonPlan, key ids.UUID) {
	t.Helper()
	saved := savedComparison(t, plan)
	summary := saved.LastObserved
	if saved.Window != plan.ID || summary.MeetsReaderTarget || summary.Judged != 1 || summary.Improved != 1 || summary.SpentMicros != 30 || len(saved.Scores[key]) != 1 || !saved.Scores[key][0][1].supported() {
		t.Fatalf("lost scores or reopened approval: %+v", saved)
	}
}

func savedComparison(t *testing.T, plan ComparisonPlan) comparisonProgress {
	t.Helper()
	path := filepath.Join(plan.Directory, plan.ID.String()+".progress.json")
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("private progress file: %v %v", info, err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved comparisonProgress
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{"Friday", "private live answer", plan.Reader.String(), plan.Reviewer.String()} {
		if strings.Contains(string(raw), private) {
			t.Fatal("saved sensitive content")
		}
	}
	return saved
}

func TestComparisonStopsOnStorageFailure(t *testing.T) {
	plan, input, live := comparisonCase(t)
	now := func() time.Time { return plan.Start }
	model := func(context.Context, TrialPrompt) (TrialReply, error) { return validTrial(), nil }
	if err := os.Chmod(plan.Directory, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := NewComparison(plan, now, model); err == nil {
		t.Fatal("accepted shared directory")
	}
	if err := os.Chmod(plan.Directory, 0o700); err != nil {
		t.Fatal(err)
	}
	trial, err := NewComparison(plan, now, model)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(plan.Directory, plan.ID.String()+".pending"), 0o700); err != nil {
		t.Fatal(err)
	}
	trial.observe(input, false, live, now(), ReviewCost{Usage: TrialUsage{Known: true}}, nil, func(context.Context) error { return nil })
	trial.Wait()
	owner := principal.WithActor(t.Context(), principal.Principal{Type: principal.PrincipalHuman, UserID: plan.Reviewer})
	if _, err := trial.Report(owner); !errors.Is(err, os.ErrExist) {
		t.Fatalf("missing storage error: %v", err)
	}
	if _, meter := trial.measure(t.Context(), plan.Reader); meter != nil {
		t.Fatal("continued spending")
	}
	if _, err := NewComparison(plan, now, model); !errors.Is(err, os.ErrExist) {
		t.Fatalf("claim lost: %v", err)
	}
}

func TestComparisonKeepsEarlierProgressWhenScoreCannotBeSaved(t *testing.T) {
	plan, input, live := comparisonCase(t)
	trial, err := NewComparison(plan, func() time.Time { return plan.Start }, func(context.Context, TrialPrompt) (TrialReply, error) { return validTrial(), nil })
	if err != nil {
		t.Fatal(err)
	}
	owner := principal.WithActor(t.Context(), principal.Principal{Type: principal.PrincipalHuman, UserID: plan.Reviewer})
	key := trial.observe(input, false, live, plan.Start, ReviewCost{Usage: TrialUsage{Known: true}}, nil, func(context.Context) error { return nil })
	trial.Wait()
	if _, err := trial.Compare(owner, key, expectedWait()); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(plan.Directory, plan.ID.String()+".pending"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := trial.Judge(owner, key, [][2]Judgment{{}}); !errors.Is(err, os.ErrExist) || !strings.Contains(err.Error(), "recorded in memory") {
		t.Fatalf("unclear save error: %v", err)
	}
	report, err := trial.Report(owner)
	if !errors.Is(err, os.ErrExist) || report.Judged != 1 || savedComparison(t, plan).LastObserved.Judged != 0 {
		t.Fatalf("lost previous progress or current score: %+v %v", report, err)
	}
}

func TestCandidateRequestsStructuredHomeAnswer(t *testing.T) {
	for _, leads := range []bool{false, true} {
		req := CandidateRequest(TrialPrompt{Language: "en", HasLeads: leads})
		var schema struct {
			Properties map[string]json.RawMessage
		}
		if err := json.Unmarshal(req.ResponseSchema, &schema); err != nil {
			t.Fatalf("missing Home response format: %v", err)
		}
		decisions := string(schema.Properties["decisions"])
		if schema.Properties["first"] == nil || !strings.Contains(decisions, `"action"`) || strings.Contains(decisions, `"lead_intent"`) != leads {
			t.Fatalf("unexpected Home answer with leads=%t: %s", leads, req.ResponseSchema)
		}
	}
}

func TestCandidateAnswerRequiresOneWholeDocument(t *testing.T) {
	answer := validTrial().Answer
	fenced := "```json\n" + answer + "\n```"
	for _, raw := range []string{answer, fenced, "\r\n```\r\n" + answer + "\r\n```"} {
		if got := string(CandidateAnswer(raw)); got != answer {
			t.Fatalf("lost the answer: %s", got)
		}
	}
	for _, raw := range []string{fenced + fenced, "I refuse " + fenced, fenced + " is unsafe", answer + fenced, "no action"} {
		if json.Valid(CandidateAnswer(raw)) {
			t.Fatal("extracted a decision from ambiguous text")
		}
	}
}

func TestComparisonRequiresFewerRequestsAtFullCoverage(t *testing.T) {
	plan, _, _ := comparisonCase(t)
	ctx := principal.WithActor(t.Context(), principal.Principal{Type: principal.PrincipalHuman, UserID: plan.Reviewer})
	trial := qualifiedTrial(ctx, t, "rep", plan)
	for _, tc := range []struct {
		name        string
		calls, hits int
		pass        bool
	}{
		{"equal", 1, 0, false}, {"cache is not a request", 1, 1, false}, {"fewer", 2, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			trial.baseline.Usage.Calls = tc.calls
			trial.baseline.Usage.Hits = tc.hits
			report := trial.summary()
			if report.CandidateCost.RequestsPerHundredLines != 100 || report.Baseline.RequestsPerHundredLines != float64(tc.calls-tc.hits)*100 || report.CandidateCost.MicrosPerSupportedAction == nil || *report.CandidateCost.MicrosPerSupportedAction != 30 || report.Baseline.MicrosPerSupportedAction != nil {
				t.Fatalf("bad denominators: %+v", report)
			}
			if got := report.MeetsReaderTarget; got != tc.pass {
				t.Fatalf("ready = %v, want %v", got, tc.pass)
			}
		})
	}
}

func TestMissingPriceStopsBeforeDispatchAndKeepsTheDenominator(t *testing.T) {
	plan, input, live := comparisonCase(t)
	trial, err := NewComparison(plan, func() time.Time { return plan.Start }, func(context.Context, TrialPrompt) (TrialReply, error) { panic("unexpected candidate request") })
	if err != nil {
		t.Fatal(err)
	}
	ctx, meter := trial.measure(t.Context(), plan.Reader)
	if err := (TrialRecorder{}).ReserveComparison(ctx, "fixture", "unknown", model.Request{}); !errors.Is(err, ai.ErrBudgetDeferred) {
		t.Fatal(err)
	}
	trial.observe(input, false, live, plan.Start, meter.cost(plan.Start), nil, nil)
	trial.Wait()
	r := trial.summaryLocked()
	if !trial.stopped || r.Baseline.Usage.PricingFailures != 1 || r.Baseline.Requests != 0 || r.EligibleLines != len(input.Facts) || r.Excluded != 1 || r.MeetsReaderTarget {
		t.Fatalf("lost refusal: %+v", r)
	}
}

func TestTrialOnlyUsesTheTitleForIndependentTasks(t *testing.T) {
	t.Parallel()
	chore := homereview.Fact{ID: "chore", Kind: "task", Owner: "me", Obligation: true, Due: "2027-02-01"}
	sent, linked := chore, chore
	sent.ID, sent.SourceActivity = "sent", "outbound"
	linked.ID = "linked"
	in := homereview.Input{Day: "2027-01-01", Facts: []homereview.Fact{chore, sent, linked}, TaskTitles: map[string]string{"chore": "File receipts", "sent": "Send quote", "linked": "Review offer"}, Dependencies: map[string][]string{"linked": {"deal:offer"}}}
	pending, ready := (&trialWidgets{}).questions(in)
	if len(ready) != 1 || ready[0].Action != "routine" || ready[0].ID != "chore" || len(pending.Facts) != 2 || pending.Facts[0].ID != "sent" || pending.Facts[1].ID != "linked" {
		t.Fatalf("pending %+v, ready %+v", pending.Facts, ready)
	}
}

func TestTrialCountsNeitherMissingPricesNorBudgetStopsAsReuse(t *testing.T) {
	t.Parallel()
	for _, usage := range []TrialUsage{{Known: true, PricingFailures: 1}, {Known: true, BudgetRefusals: 1}} {
		if usage.zeroRequest() {
			t.Fatalf("refusal counted as reuse: %+v", usage)
		}
	}
}

func TestTrialRechecksARealBoundaryButKeepsTheSamePromiseAcrossMidnight(t *testing.T) {
	t.Parallel()
	judged := time.Date(2027, 1, 1, 23, 59, 0, 0, time.UTC)
	now := judged.Add(2 * time.Minute)
	d := homereview.Decision{JudgedDay: "2027-01-01", Why: "Call tomorrow"}
	if !d.DatedWording("2027-01-02") || d.DatedWording("2027-01-01") {
		t.Fatal("relative wording crossed midnight")
	}
	for _, f := range []homereview.Fact{{Due: "2027-01-02"}, {Due: "2027-01-02T00:00:00Z"}, {WaitingUntil: "2027-01-02"}} {
		if !d.NeedsJudgment(f, judged, now) {
			t.Fatalf("missed boundary: %+v", f)
		}
	}
	f := homereview.Fact{Due: "2027-01-10"}
	if d.NeedsJudgment(f, judged, now) {
		t.Fatal("midnight alone requested a review")
	}
	d.Review = "2027-01-02"
	if !d.NeedsJudgment(f, judged, now) {
		t.Fatal("due review lost")
	}
}
