// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aicert

import (
	"encoding/json"
	"log/slog"
	"slices"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/modules/ai"
)

func TestACertificationRunGradesAWidgetAnswerByTheHomeRules(t *testing.T) {
	t.Parallel()
	census, err := compose.NewTaskCensus()
	if err != nil {
		t.Fatal(err)
	}
	corpus, err := LoadCorpus("corpus", census)
	if err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(corpus, func(sc Scenario) bool { return sc.Name == "widget_delivery_check" })
	if at < 0 {
		t.Fatal("the corpus holds no widget case")
	}
	sc := corpus[at]
	factory, bound := census.CaseFor(ai.TaskHomeReview, sc.Site)
	if !bound {
		t.Fatalf("no case is bound to %s", sc.Site)
	}
	prepared, err := factory.Prepare(json.RawMessage(sc.Fixture), json.RawMessage(sc.Expect.Answer))
	if err != nil {
		t.Fatal(err)
	}
	for action, want := range map[string]string{"routine": aitasks.OutcomeAccepted, "check": aitasks.OutcomeWrongAnswer} {
		answer := `{"first":"f1","decisions":[{"id":"f1","action":"act","why":"Confirm the sample date.","review":""},{"id":"f2","action":"` + action + `","why":"The invoice arrived.","review":""}]}`
		got, err := validateRun(t.Context(), prepared, aitasks.Trace{Output: answer}, sc, ai.TaskHomeReview, runCalls{}, slog.New(slog.DiscardHandler))
		if err != nil || got.outcome != want || got.recovery != nil {
			t.Errorf("invoice is %s: outcome %q, recovery %+v, want %q: %v", action, got.outcome, got.recovery, want, err)
		}
	}
}
