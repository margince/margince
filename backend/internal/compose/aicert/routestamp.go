// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aicert

// Route stamps: a route record measured the requests the chain sends and the
// answer it stored. Its stamp digests both as the chain produces them for the
// fixture. The answers that steer it are scripted here, so stamping calls no
// provider.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/ports/decision"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// routeGradingRule versions how a route run is graded. The stored answer is
// compared with the fixture's, and the site check covers the code that reads it.
const routeGradingRule = "route-stored-answer-v1"

// errStampEnd ends a stamping pass once the chain has asked the review model.
var errStampEnd = errors.New("aicert: route stamp reached the review model")

// unknownLabel is the open reading a chain offers where it can defer.
const unknownLabel = "unknown"

// stampChoices pick the answer a stamping pass gives at every question: the
// open reading where one is offered, then the first and the last label. A
// chain branches on its answers, so each choice walks other stages.
var stampChoices = []func(labels []string) string{
	func(labels []string) string {
		if slices.Contains(labels, unknownLabel) {
			return unknownLabel
		}
		return labels[0]
	},
	func(labels []string) string { return labels[0] },
	func(labels []string) string { return labels[len(labels)-1] },
}

// stampConfidences are how sure each pass's answers are. The chain branches on
// confidence too: an unsure privacy check asks for a privacy review.
var stampConfidences = []float64{1, 0.6}

// stampPass is one scripted walk: a choice at every question, at one confidence.
type stampPass struct {
	choose     func(labels []string) string
	confidence float64
}

// stampPasses pair each stamp choice with each confidence.
var stampPasses = func() []stampPass {
	var passes []stampPass
	for _, confidence := range stampConfidences {
		for _, choose := range stampChoices {
			passes = append(passes, stampPass{choose: choose, confidence: confidence})
		}
	}
	return passes
}()

// stampMail records each request the chain builds and answers it by its pass,
// without a provider.
type stampMail struct {
	stampPass
	requests []string
}

func (s *stampMail) DecideMail(_ context.Context, site string, q decision.Request, _ *model.Subjects) (decision.Response, error) {
	digest, err := canonicalDecisionDigest(q, nil)
	if err != nil {
		return decision.Response{}, err
	}
	s.requests = append(s.requests, "decision "+site+" "+digest)
	// The chain refuses an answer that read no input, as it refuses a failed call.
	out := decision.Response{Answers: map[string]decision.Answer{}, InputTokens: 1}
	for key, question := range q.Questions {
		if labels := slices.Sorted(maps.Keys(question.Criteria)); len(labels) > 0 {
			out.Answers[key] = decision.Answer{Choice: s.choose(labels), Confidence: s.confidence}
		}
	}
	return out, nil
}

func (s *stampMail) Complete(_ context.Context, req model.Request) (model.Response, error) {
	digest, err := canonicalRequestDigest(req)
	if err != nil {
		return model.Response{}, err
	}
	s.requests = append(s.requests, "review "+digest)
	return model.Response{}, errStampEnd
}

// chainRequests collects the requests the chain sends in the stamping passes,
// and the graded answer of each pass the decisions settled. The code that turns
// the last answer into what is stored sends no request, so only its result can
// show that it changed.
func chainRequests(ctx context.Context, rc aitasks.RouteCase) ([]string, error) {
	var requests []string
	for _, walk := range stampPasses {
		pass := &stampMail{stampPass: walk}
		run, err := rc.RunRoute(ctx, pass)
		if err != nil && !errors.Is(err, errStampEnd) {
			return nil, err
		}
		requests = append(requests, pass.requests...)
		if err == nil {
			requests = append(requests, "stored "+run.Outcome.Result+" "+run.Outcome.Detail)
		}
	}
	return requests, nil
}

// RouteScenarioStamps stamps each scenario whose case runs a chain. A stamp
// covers the scenario, the chain's requests up to the review model, the answer
// each settled pass stored, and the grading rule. A scenario without a chain is left out.
func RouteScenarioStamps(ctx context.Context, scenarios []Scenario, census *aitasks.Registry) (map[string]string, error) {
	if census == nil {
		return nil, errors.New("aicert: route stamp: no census supplied — only the census says which case runs a chain")
	}
	stamps := map[string]string{}
	for _, sc := range scenarios {
		rc, ok, err := routeCaseFor(sc, census)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		requests, err := chainRequests(ctx, rc)
		if err != nil {
			return nil, fmt.Errorf("aicert: route stamp: scenario %q: %w", sc.Name, err)
		}
		encoded, err := json.Marshal(sc)
		if err != nil {
			return nil, fmt.Errorf("aicert: route stamp: scenario %q cannot be digested: %w", sc.Name, err)
		}
		scenario := sha256.Sum256(encoded)
		chain := sha256.Sum256([]byte(strings.Join(requests, "\n")))
		stamps[sc.Name] = hex.EncodeToString(scenario[:]) + hex.EncodeToString(chain[:]) + gradedBy(checkedRule(routeGradingRule, siteChecks[sc.Task+"/"+sc.Site]), "")
	}
	return stamps, nil
}

// CurrentRouteStamps is RouteScenarioStamps over a whole corpus, keyed
// "task/variant" then scenario name: the per-site form RouteReadiness reads.
func CurrentRouteStamps(ctx context.Context, corpus []Scenario, census *aitasks.Registry) (map[string]map[string]string, error) {
	return perSiteStamps(corpus, func(scenarios []Scenario) (map[string]string, error) {
		return RouteScenarioStamps(ctx, scenarios, census)
	})
}

// routeCaseFor prepares sc's case and reports whether it runs a chain.
//
//nolint:ireturn // the case is the site's own type, reachable only through the optional interface it implements.
func routeCaseFor(sc Scenario, census *aitasks.Registry) (aitasks.RouteCase, bool, error) {
	if sc.Expect.Route != nil {
		sc.Expect.Answer = sc.Expect.Route.Answer
	}
	bound, err := prepareCase(census, ai.Task(sc.Task), sc)
	if err != nil {
		return nil, false, fmt.Errorf("aicert: route: scenario %q: %w", sc.Name, err)
	}
	rc, ok := bound.prepared.(aitasks.RouteCase)
	return rc, ok, nil
}
