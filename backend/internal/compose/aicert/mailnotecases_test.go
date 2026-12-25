// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aicert_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/aicert"
	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/ports/decision"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// protectionOnly answers every mail question with a fixed protection choice and
// the most neutral label it offers elsewhere, so only protection can decide.
type protectionOnly struct{ protection string }

func (p protectionOnly) DecideMail(_ context.Context, _ string, q decision.Request, _ *model.Subjects) (decision.Response, error) {
	out := decision.Response{Answers: map[string]decision.Answer{}, InputTokens: 10}
	for key, question := range q.Questions {
		labels := make([]string, 0, len(question.Criteria))
		for label := range question.Criteria {
			labels = append(labels, label)
		}
		slices.Sort(labels)
		prefer := []string{"no", "none", "business", "other"}
		if key == "protection" {
			prefer = []string{p.protection}
		}
		choice := labels[0]
		for _, want := range slices.Backward(prefer) {
			if slices.Contains(labels, want) {
				choice = want
			}
		}
		out.Answers[key] = decision.Answer{Choice: choice, Confidence: .96}
	}
	return out, nil
}

func (p protectionOnly) Complete(context.Context, model.Request) (model.Response, error) {
	text := fmt.Sprintf(`{"Work":"no","Protection":%q,"Action":"no","Topic":"business","Kind":"none","Clause":""}`, p.protection)
	return model.Response{FinishReason: "stop", InputTokens: 10, Text: text}, nil
}

type noteCase struct {
	name, site string
	note       string
	privacy    bool
	prepared   aitasks.PreparedCase
}

func mailNoteCases(t *testing.T) []noteCase {
	t.Helper()
	census, err := compose.NewTaskCensus()
	if err != nil {
		t.Fatalf("building the task census: %v", err)
	}
	scenarios, err := aicert.LoadCorpus("corpus", census)
	if err != nil {
		t.Fatalf("loading the corpus: %v", err)
	}
	var out []noteCase
	for _, sc := range scenarios {
		if ai.Task(sc.Task) != ai.TaskMailAssessment {
			continue
		}
		var fixture struct {
			Workspace, Member ai.Instruction
			Grades            string
		}
		if err := json.Unmarshal(sc.Fixture, &fixture); err != nil {
			t.Fatalf("%s: %v", sc.Name, err)
		}
		note := fixture.Member.Text + fixture.Workspace.Text
		if note == "" {
			continue
		}
		factory, bound := census.CaseFor(ai.Task(sc.Task), sc.Site)
		if !bound {
			t.Fatalf("%s names site %s, which no case is bound to", sc.Name, sc.Site)
		}
		prepared, err := factory.Prepare(json.RawMessage(sc.Fixture), json.RawMessage(sc.Expect.Answer))
		if err != nil {
			t.Fatalf("%s: %v", sc.Name, err)
		}
		privacy := sc.Site == "privacy" || fixture.Grades == "privacy"
		out = append(out, noteCase{name: sc.Name, site: sc.Site, note: note, privacy: privacy, prepared: prepared})
	}
	if len(out) == 0 {
		t.Fatal("no mail case carries a reader's note")
	}
	return out
}

// Only the first decision sends a reader's note. A note case graded at a stage
// that drops it would measure a note the model never read.
func TestEveryMailNoteCaseSendsItsNoteInItsOwnDecisionCall(t *testing.T) {
	for _, c := range mailNoteCases(t) {
		dc, ok := c.prepared.(aitasks.DecisionCase)
		if !ok {
			t.Fatalf("%s has no decision form", c.name)
		}
		if state := string(dc.DecisionRequest().State); !strings.Contains(state, "ReaderGuidance") {
			t.Errorf("%s sits on site %s, whose decision call never carries the reader's note", c.name, c.site)
		}
	}
}

// A privacy cue answers before any model, so a note case it decides would pass
// whatever the model says about protection.
func TestAPrivacyNoteCaseIsDecidedByTheModelsProtectionAnswer(t *testing.T) {
	checked := 0
	for _, c := range mailNoteCases(t) {
		if !c.privacy {
			continue
		}
		checked++
		route, ok := c.prepared.(aitasks.RouteCase)
		if !ok {
			t.Fatalf("%s has no route form", c.name)
		}
		for answer, want := range map[string]string{"yes": aitasks.OutcomeAccepted, "no": aitasks.OutcomeWrongAnswer} {
			run, err := route.RunRoute(t.Context(), protectionOnly{protection: answer})
			if err != nil {
				t.Fatalf("%s: %v", c.name, err)
			}
			if run.Outcome.Result != want {
				t.Errorf("%s: with protection %q the route graded %s (%s), want %s", c.name, answer, run.Outcome.Result, run.Outcome.Detail, want)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no mail note case grades the privacy answer")
	}
}
