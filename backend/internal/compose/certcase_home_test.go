// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/compose/sellerday"
	"github.com/margince/margince/backend/internal/shared/homereview"
)

type homeTestFixture struct {
	Widget    bool              `json:"widget,omitempty"`
	Clock     string            `json:"clock"`
	Prior     []string          `json:"prior,omitempty"`
	Dismissed map[string]string `json:"dismissed,omitempty"`
	Facts     []homereview.Fact `json:"facts"`
}

// homeFixture is a buyer question, a deal where a partner wrote to that buyer,
// and an unrelated task. The model sees them as f1, f2 and f3.
func homeFixture(prior ...string) homeTestFixture {
	return homeTestFixture{
		Clock: "2026-06-17T10:30:00+02:00",
		Prior: prior,
		Facts: []homereview.Fact{
			{ID: "timing", Kind: "email", Owner: "me", Obligation: true, Summary: "The buyer asks whether the start can move."},
			{ID: "northwind", Kind: "deal", Owner: "me", Summary: "Your deal: the partner proposed a July workshop to the buyer."},
			{ID: "renewal", Kind: "task", Owner: "me", Obligation: true, Due: "2026-06-19", Summary: "Send the renewal quote."},
		},
	}
}

var homeWant = homeExpectation{
	First:   "timing",
	Require: map[string][]string{"northwind": {"check"}},
	Forbid:  map[string][]string{"renewal": {"act"}},
}

func homeReply(t *testing.T, first string, decisions ...[2]string) string {
	t.Helper()
	type decision struct {
		ID     string `json:"id"`
		Action string `json:"action"`
		Why    string `json:"why"`
		Review string `json:"review"`
	}
	out := struct {
		Final struct {
			First     string     `json:"first"`
			Decisions []decision `json:"decisions"`
		} `json:"final"`
	}{}
	out.Final.First = first
	out.Final.Decisions = []decision{}
	for _, d := range decisions {
		out.Final.Decisions = append(out.Final.Decisions, decision{ID: d[0], Action: d[1], Why: "Grounded in the visible facts."})
	}
	body, err := json.Marshal(out)
	if err != nil {
		t.Fatalf("encoding the reply: %v", err)
	}
	return string(body)
}

func runHomeScript(t *testing.T, fixture homeTestFixture, want homeExpectation, replies ...string) (aitasks.Outcome, *agentLoopScript) {
	t.Helper()
	prepared, err := homeCases{}.Prepare(fixtureJSON(t, fixture), fixtureJSON(t, want))
	if err != nil {
		t.Fatalf("preparing the case: %v", err)
	}
	script := &agentLoopScript{replies: replies}
	trace, err := prepared.Run(context.Background(), script)
	if err != nil {
		t.Fatalf("running the case: %v", err)
	}
	return prepared.Evaluate(trace), script
}

// An update sends the earlier order as PriorOrder, in the labels of this run,
// and a fresh review of the same moment sends none.
func TestHomeCaseSendsThePriorOrderOnlyForAnUpdate(t *testing.T) {
	right := homeReply(t, "f1", [2]string{"f1", "act"}, [2]string{"f2", "check"}, [2]string{"f3", "routine"})
	for name, tc := range map[string]struct {
		prior []string
		want  string
	}{
		"update": {prior: []string{"timing", "renewal", "northwind"}, want: `"PriorOrder":["f1","f3","f2"]`},
		"fresh":  {want: `"PriorOrder":null`},
	} {
		t.Run(name, func(t *testing.T) {
			outcome, script := runHomeScript(t, homeFixture(tc.prior...), homeWant, right)
			if outcome.Result != aitasks.OutcomeAccepted {
				t.Fatalf("Result = %q (%s), want accepted", outcome.Result, outcome.Detail)
			}
			body, err := json.Marshal(script.requests[0].Messages)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(strings.ReplaceAll(string(body), `\"`, `"`), tc.want) {
				t.Errorf("the first request does not carry %s", tc.want)
			}
		})
	}
}

// A "Not right" answer reaches the model in the words the scheduler writes.
func TestHomeCaseCarriesTheReadersDismissalOnItsDeal(t *testing.T) {
	fixture := homeFixture()
	fixture.Dismissed = map[string]string{"northwind": "too_early"}
	right := homeReply(t, "f1", [2]string{"f1", "act"}, [2]string{"f2", "check"}, [2]string{"f3", "routine"})
	outcome, script := runHomeScript(t, fixture, homeWant, right)
	if outcome.Result != aitasks.OutcomeAccepted {
		t.Fatalf("Result = %q (%s), want accepted", outcome.Result, outcome.Detail)
	}
	body, err := json.Marshal(script.requests[0].Messages)
	if err != nil {
		t.Fatal(err)
	}
	want := fixture.Facts[1].Summary + sellerday.DismissedNote("too_early")
	if !strings.Contains(strings.ReplaceAll(string(body), `\"`, `"`), want) {
		t.Errorf("the first request does not carry %q", want)
	}
}

// The validator decides invalid; the expectation decides wrong_answer, and the
// detail names each rule the reply broke so a prompt change can be aimed.
func TestHomeCaseGradesTheFirstActionAndEachActionRule(t *testing.T) {
	for name, tc := range map[string]struct {
		reply, result, detail string
	}{
		"wrong first": {
			reply:  homeReply(t, "f3", [2]string{"f3", "act"}, [2]string{"f1", "act"}, [2]string{"f2", "check"}),
			result: aitasks.OutcomeWrongAnswer, detail: "first is renewal, want timing",
		},
		"partner check made routine": {
			reply:  homeReply(t, "f1", [2]string{"f1", "act"}, [2]string{"f2", "routine"}, [2]string{"f3", "routine"}),
			result: aitasks.OutcomeWrongAnswer, detail: "northwind is routine, want one of check",
		},
		"forbidden action": {
			reply:  homeReply(t, "f1", [2]string{"f1", "act"}, [2]string{"f2", "check"}, [2]string{"f3", "act"}),
			result: aitasks.OutcomeWrongAnswer, detail: "renewal is act, which it must never be",
		},
		"deal left out": {
			reply:  homeReply(t, "f1", [2]string{"f1", "act"}, [2]string{"f3", "routine"}),
			result: aitasks.OutcomeInvalid, detail: "facts left unassessed, so it would not publish: northwind",
		},
		"obligation dropped": {
			reply:  homeReply(t, "f1", [2]string{"f1", "act"}, [2]string{"f2", "check"}),
			result: aitasks.OutcomeInvalid, detail: "keep every personal obligation in decisions",
		},
	} {
		t.Run(name, func(t *testing.T) {
			outcome, _ := runHomeScript(t, homeFixture(), homeWant, tc.reply)
			if outcome.Result != tc.result {
				t.Fatalf("Result = %q (%s), want %q", outcome.Result, outcome.Detail, tc.result)
			}
			if !strings.Contains(outcome.Detail, tc.detail) {
				t.Errorf("Detail = %q, want it to name %q", outcome.Detail, tc.detail)
			}
		})
	}
}

// An expectation no reply can meet is refused before a paid run measures it.
func TestHomeCaseRefusesAnUnreachableExpectation(t *testing.T) {
	for name, tc := range map[string]struct {
		fixture homeTestFixture
		want    string
		detail  string
	}{
		"prior names no fact":     {fixture: homeFixture("timing", "closed"), want: `{"first":"timing"}`, detail: `prior names "closed"`},
		"first names no fact":     {fixture: homeFixture(), want: `{"first":"closed"}`, detail: `first names "closed"`},
		"rule names no fact":      {fixture: homeFixture(), want: `{"first":"timing","forbid":{"closed":["act"]}}`, detail: `names "closed"`},
		"action outside schema":   {fixture: homeFixture(), want: `{"first":"timing","require":{"northwind":["call"]}}`, detail: `"call" is not a Home action`},
		"required and forbidden":  {fixture: homeFixture(), want: `{"first":"timing","require":{"northwind":["check"]},"forbid":{"northwind":["check"]}}`, detail: "both required and forbidden"},
		"unknown expectation key": {fixture: homeFixture(), want: `{"first":"timing","order":["timing"]}`, detail: "supply the expected first fact"},
		"dismissal on a task":     {fixture: dismissed("renewal", "too_early"), want: `{"first":"timing"}`, detail: `"renewal", which is not a deal fact`},
		"dismissal reason":        {fixture: dismissed("northwind", "busy"), want: `{"first":"timing"}`, detail: `"busy" is not a Not right reason`},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := homeCases{}.Prepare(fixtureJSON(t, tc.fixture), json.RawMessage(tc.want))
			if err == nil || !strings.Contains(err.Error(), tc.detail) {
				t.Fatalf("Prepare error = %v, want it to name %q", err, tc.detail)
			}
		})
	}
}

func dismissed(id, reason string) homeTestFixture {
	fixture := homeFixture()
	fixture.Dismissed = map[string]string{id: reason}
	return fixture
}

// One matter can stand in a mail and its deal. Either may carry the action and
// lead the day, but the seller must not be sent twice for it.
func TestHomeCaseGradesOneMatterAcrossItsFacts(t *testing.T) {
	want := homeExpectation{
		FirstAny: []string{"timing", "northwind"},
		OneOf:    []homeMatter{{Facts: []string{"timing", "northwind"}, Actions: []string{"act"}}},
		Once:     [][]string{{"timing", "northwind"}},
	}
	for _, c := range []struct {
		name, first, timing, northwind, result, says string
	}{
		{"the mail carries it", "f1", "act", "routine", aitasks.OutcomeAccepted, ""},
		{"the deal carries it", "f2", "routine", "act", aitasks.OutcomeAccepted, ""},
		{"neither carries it", "f1", "check", "routine", aitasks.OutcomeWrongAnswer, "none of timing, northwind is act"},
		{"both carry it", "f1", "act", "act", aitasks.OutcomeWrongAnswer, "more than once"},
		{"another fact leads", "f3", "act", "routine", aitasks.OutcomeWrongAnswer, "want timing or northwind"},
	} {
		// The validator wants the leading decision listed first.
		replies := [][2]string{{"f1", c.timing}, {"f2", c.northwind}, {"f3", "act"}}
		at := slices.IndexFunc(replies, func(r [2]string) bool { return r[0] == c.first })
		replies[0], replies[at] = replies[at], replies[0]
		got, _ := runHomeScript(t, homeFixture(), want, homeReply(t, c.first, replies...))
		if got.Result != c.result || !strings.Contains(got.Detail, c.says) {
			t.Errorf("%s: %s, %s", c.name, got.Result, got.Detail)
		}
	}
}

func TestHomeCorrectsTwoDecisionsInOneReply(t *testing.T) {
	t.Parallel()
	initial := homeReply(t, "f1", [2]string{"f1", "act"}, [2]string{"f2", "skip"}, [2]string{"f3", "skip"})
	patch := homeReply(t, "f1", [2]string{"f3", "routine"}, [2]string{"f2", "check"})
	result, script := runHomeScript(t, homeFixture(), homeWant, initial, patch)
	if result.Result != aitasks.OutcomeAccepted || len(script.requests) != 2 {
		t.Fatalf("correction: %+v, %d calls", result, len(script.requests))
	}
	second := script.requests[1]
	feedback := second.Messages[len(second.Messages)-1].Content
	if !strings.Contains(feedback, "f2:") || !strings.Contains(feedback, "f3:") || strings.Contains(feedback, "f1:") || strings.Contains(string(second.ResponseSchema), "read_record") {
		t.Fatalf("unexpected correction: %s", feedback)
	}
}

func TestHomeDoesNotSpendACorrectionOnAnAllowedGap(t *testing.T) {
	t.Parallel()
	reply := homeReply(t, "f1", [2]string{"f1", "act"}, [2]string{"f3", "routine"})
	result, script := runHomeScript(t, homeFixture(), homeWant, reply)
	if len(script.requests) != 1 || result.Result != aitasks.OutcomeInvalid || !strings.Contains(result.Detail, "northwind") {
		t.Fatalf("the grader must still report the gap after one call: %d %+v", len(script.requests), result)
	}
}

func TestHomeRecordsHowEachRunEndedItsCorrection(t *testing.T) {
	t.Parallel()
	right := homeReply(t, "f1", [2]string{"f1", "act"}, [2]string{"f2", "check"}, [2]string{"f3", "routine"})
	refused := homeReply(t, "f1", [2]string{"f1", "act"}, [2]string{"f2", "skip"}, [2]string{"f3", "skip"})
	patch := homeReply(t, "f1", [2]string{"f3", "routine"}, [2]string{"f2", "check"})
	for name, tc := range map[string]struct {
		replies   []string
		want      string
		result    string
		requested map[string]int
	}{
		"accepted at once":        {[]string{right}, aitasks.CorrectionNone, aitasks.OutcomeAccepted, nil},
		"patched in one reply":    {[]string{refused, patch}, aitasks.CorrectionCorrected, aitasks.OutcomeAccepted, map[string]int{"deal_brief": 1, "obligation": 1}},
		"refused a second time":   {[]string{refused, refused}, aitasks.CorrectionGaveUp, aitasks.OutcomeInvalid, map[string]int{"deal_brief": 1, "obligation": 1}},
		"retried a broken reply":  {[]string{"not a step", right}, aitasks.CorrectionNone, aitasks.OutcomeAccepted, map[string]int{"format": 1}},
		"stopped before the fix":  {[]string{refused}, aitasks.CorrectionGaveUp, aitasks.OutcomeInvalid, map[string]int{"deal_brief": 1, "obligation": 1}},
		"refused on its last try": {[]string{"not a step", refused}, aitasks.CorrectionGaveUp, aitasks.OutcomeInvalid, map[string]int{"format": 1}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			prepared, err := homeCases{}.Prepare(fixtureJSON(t, homeFixture()), fixtureJSON(t, homeWant))
			if err != nil {
				t.Fatalf("preparing the case: %v", err)
			}
			trace, err := prepared.Run(t.Context(), &agentLoopScript{replies: tc.replies})
			if err != nil {
				t.Fatalf("running the case: %v", err)
			}
			home, ok := prepared.(*homeLoopCase)
			if !ok {
				t.Fatalf("the Home case is %T", prepared)
			}
			got, outcome := home.CorrectionOutcome(trace), prepared.Evaluate(trace)
			if got.Outcome != tc.want || outcome.Result != tc.result {
				t.Fatalf("correction %q, outcome %q; want %q, %q (%s)", got.Outcome, outcome.Result, tc.want, tc.result, outcome.Detail)
			}
			if !maps.Equal(got.Requested, tc.requested) {
				t.Fatalf("requested by rule %v, want %v", got.Requested, tc.requested)
			}
		})
	}
}

func TestOnlyAHomeRunReportsACorrection(t *testing.T) {
	t.Parallel()
	var loop aitasks.PreparedCase = &agentLoopCase{}
	if _, reports := loop.(interface {
		CorrectionOutcome(aitasks.Trace) aitasks.Correction
	}); reports {
		t.Fatal("an agent loop run with no Home review reports a correction")
	}
}

func TestComparisonGradesIndependentAnswersAgainstHomeRules(t *testing.T) {
	fixture := homeFixture("timing")
	fixture.Widget = true
	prepared, err := homeCases{}.Prepare(fixtureJSON(t, fixture), fixtureJSON(t, homeWant))
	if err != nil {
		t.Fatal(err)
	}
	for action, want := range map[string]string{"check": aitasks.OutcomeAccepted, "routine": aitasks.OutcomeWrongAnswer} {
		reply := homeReply(t, "f1", [2]string{"f1", "act"}, [2]string{"f2", action}, [2]string{"f3", "routine"})
		var answer struct {
			Final json.RawMessage `json:"final"`
		}
		if err := json.Unmarshal([]byte(reply), &answer); err != nil {
			t.Fatal(err)
		}
		script := &agentLoopScript{replies: []string{string(answer.Final)}}
		trace, err := prepared.Run(t.Context(), script)
		if err != nil || len(script.requests) != 1 || !strings.Contains(script.requests[0].Messages[0].Content, `"PriorOrder":null`) {
			t.Fatalf("candidate needs one independent call: %v", err)
		}
		if got := prepared.Evaluate(trace); got.Result != want {
			t.Fatalf("partner action %s: %+v, want %s", action, got, want)
		}
	}
}
