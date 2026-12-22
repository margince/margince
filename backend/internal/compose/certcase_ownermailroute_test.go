// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/ports/decision"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// scriptedMail answers every decision question with one choice per key and
// every review with one reply, the way a bound pair would.
type scriptedMail struct {
	choices   map[string]string
	review    string
	undecided bool
	failed    bool
}

func (m scriptedMail) DecideMail(_ context.Context, _ string, q decision.Request, _ *model.Subjects) (decision.Response, error) {
	if m.undecided {
		return decision.Response{}, ai.ErrMailUndecided
	}
	if m.failed {
		return decision.Response{}, ai.ErrMailDecisionFailed
	}
	out := decision.Response{Answers: map[string]decision.Answer{}, InputTokens: 10}
	for k := range q.Questions {
		out.Answers[k] = decision.Answer{Choice: m.choices[k], Confidence: .96}
	}
	return out, nil
}

func (m scriptedMail) Complete(context.Context, model.Request) (model.Response, error) {
	return model.Response{FinishReason: "stop", InputTokens: 10, Text: m.review}, nil
}

func routeCase(t *testing.T, site, body, want string) aitasks.RouteCase {
	t.Helper()
	for _, f := range ownerCases() {
		if f.site != site {
			continue
		}
		fixture, err := json.Marshal(map[string]string{"subject": "Release plan", "body": body})
		if err != nil {
			t.Fatal(err)
		}
		prepared, err := f.Prepare(fixture, json.RawMessage(`"`+want+`"`))
		if err != nil {
			t.Fatal(err)
		}
		route, ok := prepared.(aitasks.RouteCase)
		if !ok {
			t.Fatalf("the %s case runs no route", site)
		}
		return route
	}
	t.Fatalf("no site %s", site)
	return nil
}

// The route grades the stored answer, and says whether the decisions settled
// the mail or handed it to the review model.
func TestTheMailRouteGradesWhatTheReaderIsShown(t *testing.T) {
	c := routeCase(t, ownerAction, "Hi Sam,\n\nPlease approve the release plan by Friday.\n\nThanks,\nAda", mailActionYes)
	settled := map[string]string{"work": "yes", "action": "yes", "protection": "no", "private": "none", "restricted": "none", "clause": "s01"}
	open := map[string]string{"work": "unknown", "action": "unknown", "protection": "unknown", "private": "none", "restricted": "none", "clause": "none"}
	review := `{"Work":"yes","Protection":"no","Action":"yes","Topic":"business","Kind":"request","Clause":"Please approve the release plan by Friday."}`
	for name, tc := range map[string]struct {
		client scriptedMail
		want   aitasks.RouteRun
	}{
		"settled by the decisions": {scriptedMail{choices: settled}, aitasks.RouteRun{Outcome: aitasks.Outcome{Result: aitasks.OutcomeAccepted}, DecisionCalls: 2}},
		"handed to the review model": {
			scriptedMail{choices: open, review: review},
			aitasks.RouteRun{Outcome: aitasks.Outcome{Result: aitasks.OutcomeAccepted}, DecisionCalls: 2, ReviewCalls: 1, Reviewed: true},
		},
		"a decision the chain cannot read": {
			scriptedMail{choices: map[string]string{"work": "perhaps"}},
			aitasks.RouteRun{Outcome: aitasks.Outcome{Result: aitasks.OutcomeWrongAnswer, Detail: "expected yes, got abstain"}, DecisionCalls: 1, Undecided: true},
		},
		"no usable decision": {
			scriptedMail{undecided: true},
			aitasks.RouteRun{Outcome: aitasks.Outcome{Result: aitasks.OutcomeWrongAnswer, Detail: "expected yes, got abstain"}, DecisionCalls: 1, Undecided: true},
		},
	} {
		run, err := c.RunRoute(t.Context(), tc.client)
		if err != nil || run != tc.want {
			t.Errorf("%s: got %+v, %v; want %+v", name, run, err, tc.want)
		}
	}
}

// A provider outage says nothing about the chain, so it voids the run instead
// of counting as an abstention against every case that expects an answer.
func TestAFailedDecisionCallVoidsTheRouteRun(t *testing.T) {
	c := routeCase(t, ownerAction, "Hi Sam,\n\nPlease approve the release plan by Friday.\n\nThanks,\nAda", mailActionYes)
	if _, err := c.RunRoute(t.Context(), scriptedMail{failed: true}); !errors.Is(err, ai.ErrMailDecisionFailed) {
		t.Fatalf("graded a provider failure: %v", err)
	}
}
