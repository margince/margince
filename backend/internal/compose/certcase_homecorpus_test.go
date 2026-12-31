// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/margince/margince/backend/internal/shared/homereview"
)

// A rule on a fact the review cuts to fit its limits passes whatever the model
// answers. So every committed Home case names only facts the model is sent.
// This reads the corpus rather than refusing in Prepare, because the canary gate
// grows every fixture text and so cuts facts no real run loses.
func TestEveryHomeCaseNamesOnlyFactsTheModelIsSent(t *testing.T) {
	dir := filepath.Join("aicert", "corpus", "home_review")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("reading the Home corpus: %v", err)
	}
	lanes := map[bool]bool{}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".yaml") {
			continue
		}
		fixture, answer := homeCorpusCase(t, filepath.Join(dir, entry.Name()))
		review := prepareHomeScenario(t, fixture, answer)
		lanes[review.widget] = true
		if err := homeRulesSent(review); err != nil {
			t.Errorf("%s: %v", entry.Name(), err)
		}
	}
	if !lanes[true] || !lanes[false] {
		t.Fatal("the Home grade must cover both the widget prompt and the live review")
	}
}

// A review keeps a bounded number of calm leads, so a rule on a lead past that
// bound is one the model never reads.
func TestAHomeRuleOnALeadPastTheBoundIsNotSent(t *testing.T) {
	fixture := homeFixture()
	for i := range 25 {
		fixture.Facts = append(fixture.Facts, homereview.Fact{
			ID: fmt.Sprintf("calm-%d", i+1), Kind: "lead", Owner: "me",
			Summary: "A lead that got our first mail; first reply pending false; Home state waiting",
		})
	}
	err := homeRulesSent(prepareHomeScenario(t, fixtureJSON(t, fixture), json.RawMessage(`{"first":"timing","forbid":{"calm-25":["act"]}}`)))
	if err == nil || !strings.Contains(err.Error(), `"calm-25"`) {
		t.Fatalf("error = %v, want it to name the cut lead", err)
	}
	if err := homeRulesSent(prepareHomeScenario(t, fixtureJSON(t, fixture), json.RawMessage(`{"first":"timing","forbid":{"calm-24":["act"]}}`))); err != nil {
		t.Fatalf("a rule on a lead the review keeps was refused: %v", err)
	}
}

func homeCorpusCase(t *testing.T, path string) (fixture, answer json.RawMessage) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	var scenario struct {
		Fixture any `yaml:"fixture"`
		Expect  struct {
			Answer any `yaml:"answer"`
		} `yaml:"expect"`
	}
	if err := yaml.Unmarshal(raw, &scenario); err != nil {
		t.Fatalf("parsing %s: %v", path, err)
	}
	fixture, err = json.Marshal(scenario.Fixture)
	if err != nil {
		t.Fatalf("%s fixture: %v", path, err)
	}
	answer, err = json.Marshal(scenario.Expect.Answer)
	if err != nil {
		t.Fatalf("%s answer: %v", path, err)
	}
	return fixture, answer
}

func prepareHomeScenario(t *testing.T, fixture, answer json.RawMessage) *homeLoopCase {
	t.Helper()
	prepared, err := homeCases{}.Prepare(fixture, answer)
	if err != nil {
		t.Fatal(err)
	}
	loop, ok := prepared.(*homeLoopCase)
	if !ok {
		t.Fatalf("Prepare returned %T, want a Home case", prepared)
	}
	return loop
}

// homeRulesSent names the first fact the expected answer rules on that the
// prepared review leaves out of the model's request.
func homeRulesSent(loop *homeLoopCase) error {
	want, sent := loop.home, loop.job.Home.Empty().Labels.Facts
	named := slices.Concat(want.FirstAny, slices.Concat(want.Once...), slices.Collect(maps.Keys(want.Require)), slices.Collect(maps.Keys(want.Forbid)))
	if want.First != "" {
		named = append(named, want.First)
	}
	for _, matter := range want.OneOf {
		named = append(named, matter.Facts...)
	}
	for _, id := range named {
		if _, ok := sent[id]; !ok {
			return fmt.Errorf("the answer names %q, which the review cuts from the model's request", id)
		}
	}
	return nil
}
