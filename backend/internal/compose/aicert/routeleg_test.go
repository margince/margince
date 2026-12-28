// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aicert

// The route leg over a stand-in chain: the widget decision first, the review
// model only when the decision leaves the subject open.

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/ports/decision"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// errNoDecision is the scripted client's answer when a decision is unusable.
var errNoDecision = errors.New("no usable decision")

// chainedWidgetCases binds the stand-in chain to a site.
type chainedWidgetCases struct{ decidingWidgetCases }

func (c chainedWidgetCases) Prepare(fixture, expected json.RawMessage) (aitasks.PreparedCase, error) {
	prepared, err := c.decidingWidgetCases.Prepare(fixture, expected)
	if err != nil {
		return nil, err
	}
	deciding, ok := prepared.(decidingWidgetCase)
	if !ok {
		return nil, errNotAWidget
	}
	return chainedWidgetCase{deciding}, nil
}

// chainedWidgetCase asks the widget decision and, when it answers "unknown",
// the review model, whose reply names the subject.
type chainedWidgetCase struct{ decidingWidgetCase }

// DecisionRequest offers the open reading the chain defers on.
func (c chainedWidgetCase) DecisionRequest() decision.Request {
	q := c.decidingWidgetCase.DecisionRequest()
	q.Questions["kind"].Criteria[unknownLabel] = "the subject cannot be told"
	return q
}

func (c chainedWidgetCase) RunRoute(ctx context.Context, client aitasks.MailClient) (aitasks.RouteRun, error) {
	answer, err := client.DecideMail(ctx, c.variant, c.DecisionRequest(), nil)
	if errors.Is(err, errNoDecision) {
		return aitasks.RouteRun{Outcome: c.EvaluateDecision(decision.Answer{}), DecisionCalls: 1, Undecided: true}, nil
	}
	if err != nil {
		return aitasks.RouteRun{}, err
	}
	if got := answer.Answers["kind"]; got.Choice != unknownLabel {
		return aitasks.RouteRun{Outcome: c.EvaluateDecision(got), DecisionCalls: 1}, nil
	}
	resp, err := client.Complete(ctx, model.Request{System: c.form.system, Messages: []model.Message{{Role: "user", Content: c.subject}}})
	if err != nil {
		return aitasks.RouteRun{}, err
	}
	return aitasks.RouteRun{Outcome: c.EvaluateDecision(decision.Answer{Choice: resp.Text}), DecisionCalls: 1, ReviewCalls: 1, Reviewed: true}, nil
}

// scriptedChain answers each run's decision with the next scripted choice; an
// empty choice is an unusable decision. The review model always names a widget.
type scriptedChain struct {
	mu      sync.Mutex
	choices []string
}

func (s *scriptedChain) DecideMail(context.Context, string, decision.Request, *model.Subjects) (decision.Response, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	choice := s.choices[0]
	s.choices = s.choices[1:]
	if choice == "" {
		return decision.Response{}, errNoDecision
	}
	return decision.Response{Answers: map[string]decision.Answer{"kind": {Choice: choice, Confidence: 0.9}}}, nil
}

func (s *scriptedChain) Complete(context.Context, model.Request) (model.Response, error) {
	return model.Response{Text: labelWidget}, nil
}

func chainedCensus(t *testing.T, form widgetForm) *aitasks.Registry {
	t.Helper()
	site := aitasks.Site{Task: ai.TaskSiteTriage, Variant: widgetVariant, Kind: ai.SiteKindOneShot}
	r := aitasks.NewRegistry()
	r.Register(site)
	r.BindCase(site, chainedWidgetCases{decidingWidgetCases{site: site, form: form}})
	return r
}

// Four runs end four ways: settled right, settled wrong, reviewed and left open.
// Each is counted where it ended, and the wrong one fails the site.
// The record is written under its own name beside the LLM record.
func TestTheRouteLegCountsWhereEachRunEnded(t *testing.T) {
	task := ai.TaskSiteTriage
	sc := decidingScenario("basic", task)
	cfg := RunnerConfig{
		Census: chainedCensus(t, defaultWidgetForm()), RecordDir: t.TempDir(),
		Routing: &ai.RoutingConfig{Profile: ai.ProfileCloudFrontier, Decisions: &jevLane},
	}
	llm := Record{Scenarios: []ScenarioRecord{{Scenario: sc.Name, Runs: 4}}}
	hooks := &certifyHooks{routeClient: &scriptedChain{choices: []string{labelWidget, labelGadget, unknownLabel, ""}}}
	candidate := ai.ProviderConfig{Provider: ai.ProviderFake, Model: "candidate"}

	records, err := certifyRouteFor(t.Context(), cfg, task, []Scenario{sc}, candidate, llm, hooks, quietLogger())
	if err != nil || len(records) != 1 {
		t.Fatalf("certifyRouteFor: %d records, %v; want one", len(records), err)
	}
	rec := records[0]
	want := RouteStats{
		ReviewProvider: candidate.Provider, ReviewModel: candidate.Model,
		Settled: 2, SettledWrong: 1, Reviewed: 1, Undecided: 1,
		FallbackRate: 0.25, MeanDecisionCalls: 1, MeanReviewCalls: 0.25,
	}
	if !reflect.DeepEqual(*rec.Route, want) {
		t.Errorf("route stats = %+v, want %+v", *rec.Route, want)
	}
	if rec.Kind != KindRoute || rec.Site != widgetVariant || rec.Model != jevLane.Model || rec.Runs != 4 || rec.Passed != 2 {
		t.Errorf("record = %s/%s %s runs %d passed %d", rec.Kind, rec.Site, rec.Model, rec.Runs, rec.Passed)
	}
	if rec.ReportedAccepted != 2 || rec.ReportedWrongAnswer != 2 || rec.ReportedInvalid != 0 || rec.ReportedAbstained != 0 {
		t.Errorf("reported = %d accepted, %d wrong, %d invalid, %d abstained; want the four runs as 2 accepted and 2 wrong",
			rec.ReportedAccepted, rec.ReportedWrongAnswer, rec.ReportedInvalid, rec.ReportedAbstained)
	}
	if rec.Verdict != VerdictNotSupported {
		t.Errorf("verdict = %s, want %s: half the runs stored a wrong answer", rec.Verdict, VerdictNotSupported)
	}
	if len(rec.Scenarios) != 1 || rec.Scenarios[0].Route == nil || rec.Scenarios[0].Stamp == "" {
		t.Errorf("scenario rows = %+v, want one stamped row with its own stats", rec.Scenarios)
	}
	loaded, err := LoadRecords(cfg.RecordDir)
	if err != nil || len(loaded) != 1 || !strings.HasPrefix(filepath.Base(recordPath(cfg.RecordDir, loaded[0])), "route_") {
		t.Fatalf("written records = %+v, %v; want the route record under its own name", loaded, err)
	}
	if report, changed := (RestampBasis{}).RestampAll(loaded); len(report) != 0 || len(changed) != 0 {
		t.Errorf("a re-stamp read the route record as a completion: %v", report)
	}
}

// The stamp follows every request the chain sends: the decision's question and
// the review model's prompt. A case without a chain gets none.
func TestTheRouteStampFollowsBothHalvesOfTheChain(t *testing.T) {
	task := ai.TaskSiteTriage
	sc := decidingScenario("basic", task)
	stamp := func(census *aitasks.Registry) string {
		t.Helper()
		stamps, err := RouteScenarioStamps(t.Context(), []Scenario{sc}, census)
		if err != nil {
			t.Fatal(err)
		}
		return stamps[sc.Name]
	}
	base := stamp(chainedCensus(t, defaultWidgetForm()))
	criterion, system := defaultWidgetForm(), defaultWidgetForm()
	criterion.criterion = "the subject is any widget"
	system.system = "Name the subject."
	if base == "" || stamp(chainedCensus(t, criterion)) == base || stamp(chainedCensus(t, system)) == base {
		t.Error("the route stamp did not follow a change to one half of the chain")
	}
	if got := stamp(decidingCensus(t, task, defaultWidgetForm())); got != "" {
		t.Errorf("a case without a chain was stamped %q", got)
	}
}

// A route record is current while the chain asks what it measured, and stale
// once a decision question moves under it.
func TestARouteRecordGoesStaleWhenItsChainMoves(t *testing.T) {
	task := ai.TaskSiteTriage
	sc := decidingScenario("basic", task)
	census := chainedCensus(t, defaultWidgetForm())
	cfg := RunnerConfig{Census: census, RecordDir: t.TempDir(), Routing: &ai.RoutingConfig{Profile: ai.ProfileCloudFrontier, Decisions: &jevLane}}
	llm := Record{Scenarios: []ScenarioRecord{{Scenario: sc.Name, Runs: 1}}}
	hooks := &certifyHooks{routeClient: &scriptedChain{choices: []string{labelWidget}}}
	records, err := certifyRouteFor(t.Context(), cfg, task, []Scenario{sc}, ai.ProviderConfig{Provider: ai.ProviderFake, Model: "candidate"}, llm, hooks, quietLogger())
	if err != nil {
		t.Fatal(err)
	}
	statusUnder := func(census *aitasks.Registry) string {
		t.Helper()
		stamps, err := CurrentRouteStamps(t.Context(), []Scenario{sc}, census)
		if err != nil {
			t.Fatal(err)
		}
		rows := RouteReadiness(stamps, records)
		if len(rows) != 1 {
			t.Fatalf("got %d route rows, want one", len(rows))
		}
		return rows[0].Status()
	}
	moved := defaultWidgetForm()
	moved.criterion = "the subject is any widget"
	if got := statusUnder(census); got != StatusCurrent {
		t.Errorf("status under the chain it measured = %s, want %s", got, StatusCurrent)
	}
	if got := statusUnder(chainedCensus(t, moved)); got != StatusStale {
		t.Errorf("status after the question moved = %s, want %s", got, StatusStale)
	}
}

// A chain rule can store something other than the model's answer. The route
// leg holds such a case to what the chain stores; every other leg keeps Answer.
func TestTheRouteLegHoldsACaseToItsRouteAnswer(t *testing.T) {
	task := ai.TaskSiteTriage
	sc := decidingScenario("held_open", task)
	sc.Expect.Route = &RouteExpectation{Answer: JSONValue(`"` + labelGadget + `"`), Reason: "the chain stores a gadget"}
	census := chainedCensus(t, defaultWidgetForm())
	cfg := RunnerConfig{Census: census, RecordDir: t.TempDir(), Routing: &ai.RoutingConfig{Profile: ai.ProfileCloudFrontier, Decisions: &jevLane}}
	llm := Record{Scenarios: []ScenarioRecord{{Scenario: sc.Name, Runs: 3}}}
	hooks := &certifyHooks{routeClient: &scriptedChain{choices: []string{labelGadget, labelGadget, labelWidget}}}
	candidate := ai.ProviderConfig{Provider: ai.ProviderFake, Model: "candidate"}

	records, err := certifyRouteFor(t.Context(), cfg, task, []Scenario{sc}, candidate, llm, hooks, quietLogger())
	if err != nil || len(records) != 1 {
		t.Fatalf("certifyRouteFor: %d records, %v; want one", len(records), err)
	}
	if rec := records[0]; rec.Passed != 2 || rec.Route.SettledWrong != 1 {
		t.Errorf("passed %d, settled wrong %d; want both gadget runs passed and the widget run wrong", rec.Passed, rec.Route.SettledWrong)
	}
	bound, err := prepareCase(census, task, sc)
	if err != nil {
		t.Fatal(err)
	}
	if deciding, ok := bound.prepared.(chainedWidgetCase); !ok || deciding.want != containsWidget {
		t.Errorf("the case outside the route = %+v, want it held to expect.answer", bound.prepared)
	}
}

// A route block loads only with an answer that differs, a reason, and a site
// whose case runs the route.
func TestARouteExpectationNeedsAReasonAndARoute(t *testing.T) {
	chained := chainedCensus(t, defaultWidgetForm())
	gadget := JSONValue(`"` + labelGadget + `"`)
	for _, tc := range []struct {
		name    string
		route   RouteExpectation
		census  *aitasks.Registry
		wantErr string
	}{
		{name: "a differing answer with a reason loads", route: RouteExpectation{Answer: gadget, Reason: "kept open"}, census: chained},
		{name: "no reason", route: RouteExpectation{Answer: gadget}, census: chained, wantErr: "needs an answer and a reason"},
		{name: "the same answer", route: RouteExpectation{Answer: JSONValue(`"` + containsWidget + `"`), Reason: "x"}, census: chained, wantErr: "equals expect.answer"},
		{name: "a site with no route", route: RouteExpectation{Answer: gadget, Reason: "x"}, census: decidingCensus(t, ai.TaskSiteTriage, defaultWidgetForm()), wantErr: "runs no route"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sc := decidingScenario("held_open", ai.TaskSiteTriage)
			sc.Expect.Judge, sc.Expect.JudgeNoneReason, sc.Expect.Rubric, sc.Expect.Bands = judgeNone, "the check reads it all", "", Bands{}
			sc.Expect.Route = &tc.route
			err := validateScenario(sc, "one.yaml", tc.census)
			switch {
			case tc.wantErr == "" && err != nil:
				t.Fatalf("validateScenario: %v", err)
			case tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)):
				t.Fatalf("validateScenario error = %v, want one naming %q", err, tc.wantErr)
			}
		})
	}
}

// A route run's tokens are every call it made, both models together, and its
// latency is read per call. A leg with no runs reports no usage.
func TestRouteUsageCountsEveryCallOfARun(t *testing.T) {
	calls := []ai.Call{{LatencyMS: 300, TokensIn: 10, TokensOut: 1}, {LatencyMS: 100, TokensIn: 20, TokensOut: 2}, {LatencyMS: 200, TokensIn: 30, TokensOut: 3}}
	rec := routeUsage(calls, 2)
	if rec.LatencyP50 != 200 || rec.LatencyP95 != 300 || rec.MeanTokensIn != 30 || rec.MeanTokensOut != 3 || rec.MeanTokens != 33 {
		t.Errorf("usage = p50 %d p95 %d tokens %d+%d=%d; want 200, 300 and 30+3=33 per run",
			rec.LatencyP50, rec.LatencyP95, rec.MeanTokensIn, rec.MeanTokensOut, rec.MeanTokens)
	}
	if empty := routeUsage(calls, 0); empty.MeanTokens != 0 || empty.LatencyP50 != 0 || empty.RanAt == "" {
		t.Errorf("a leg with no runs = %+v, want a dated record with no usage", empty)
	}
}

// A route run passes only within the scenario's caps, counted over every call
// of the run. A run that called no model spent nothing and meets them.
func TestARouteRunOverItsCapsFails(t *testing.T) {
	sc := decidingScenario("capped", ai.TaskSiteTriage)
	sc.Expect.Caps = Caps{MaxTokens: 10}
	right := aitasks.RouteRun{Outcome: aitasks.Outcome{Result: sc.Expect.Outcome}}
	runs := []aitasks.RouteRun{right, right, right}
	calls := [][]ai.Call{
		{{TokensOut: 4}, {TokensOut: 5}},
		{{TokensOut: 6}, {TokensOut: 5}},
		nil,
	}
	_, results := foldRouteRuns(sc, runs, calls)
	got := []bool{results[0].HardPass, results[1].HardPass, results[2].HardPass}
	if !slices.Equal(got, []bool{true, false, true}) {
		t.Errorf("passes = %v, want 9 tokens within the cap of 10, 11 over it, and no call within it", got)
	}
}

// Without a test hook, the chain's decision half goes through the leg's own
// router. The guards production holds apply: it asks no model for a non-mail task.
func TestTheRouteClientSendsDecisionsThroughTheLegRouter(t *testing.T) {
	task := ai.TaskSiteTriage
	census := chainedCensus(t, defaultWidgetForm())
	decider := &scriptedDecider{replies: []decision.Response{answer(labelGadget, 0.97, "jev")}}
	leg := decisionLeg{
		task: task, census: census, candidate: ai.ProviderConfig{Provider: ai.ProviderFake, Model: "candidate"},
		lane: jevLane, profile: ai.ProfileCloudFrontier,
		hooks: &certifyHooks{decisionOpts: []ai.LocalOption{ai.WithFakeDecider(decider)}},
	}
	client, rec, err := leg.routeClient()
	if err != nil || rec == nil {
		t.Fatalf("routeClient: %v (recorder %v)", err, rec)
	}
	if _, routed := client.(routeClient); !routed {
		t.Fatalf("client = %T, want the leg's router", client)
	}
	rc, ok, err := routeCaseFor(decidingScenario("basic", task), census)
	if err != nil || !ok {
		t.Fatalf("routeCaseFor: %v %v", ok, err)
	}
	_, err = rc.RunRoute(t.Context(), client)
	if err == nil || !strings.Contains(err.Error(), "invalid mail decision") || decider.called() != 0 {
		t.Errorf("err = %v, lane asked %d times; want the router to refuse a non-mail task before any call", err, decider.called())
	}
}

// STALE_ONLY skips the answering rung only while its route records hold. One
// written for this review model is current; none, or another model's, is not.
func TestARouteRecordHoldsOnlyItsOwnReviewModel(t *testing.T) {
	task := ai.TaskSiteTriage
	sc := decidingScenario("basic", task)
	cfg := RunnerConfig{
		Census: chainedCensus(t, defaultWidgetForm()), RecordDir: t.TempDir(),
		Routing: &ai.RoutingConfig{Profile: ai.ProfileCloudFrontier, Decisions: &jevLane},
	}
	candidate := ai.ProviderConfig{Provider: ai.ProviderFake, Model: "candidate"}
	llm := Record{Scenarios: []ScenarioRecord{{Scenario: sc.Name, Runs: 1}}}
	hooks := &certifyHooks{routeClient: &scriptedChain{choices: []string{labelWidget}}}
	records, err := certifyRouteFor(t.Context(), cfg, task, []Scenario{sc}, candidate, llm, hooks, quietLogger())
	if err != nil || len(records) != 1 {
		t.Fatalf("certifyRouteFor: %d records, %v", len(records), err)
	}
	for name, tc := range map[string]struct {
		records []Record
		review  ai.ProviderConfig
		want    bool
	}{
		"its own review model": {records, candidate, true},
		"another review model": {records, ai.ProviderConfig{Provider: ai.ProviderFake, Model: "other"}, false},
		"no route record":      {nil, candidate, false},
	} {
		held, err := routesCurrent(t.Context(), cfg, task, []Scenario{sc}, tc.records, tc.review)
		if err != nil || held != tc.want {
			t.Errorf("%s: held = %v (%v), want %v", name, held, err, tc.want)
		}
	}
}
