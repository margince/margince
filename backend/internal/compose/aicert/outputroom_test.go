// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aicert

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/modules/ai"
)

// sizedCase is a case that, like the Home review, takes the output room it is
// offered for a fixed input and budget.
type sizedCase struct {
	aitasks.PreparedCase
	room int
}

const sizedInput, sizedWant = 147_456, 16_384

func (c *sizedCase) SizeOutput(room func(input, want int) int) { c.room = room(sizedInput, sizedWant) }

func TestTheLaneGivesACaseTheOutputItsRouteIsAdmitted(t *testing.T) {
	day := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	opus := ai.ModelRef{Provider: "anthropic", Model: "claude-opus-5-5"}
	rate, ok := seedRateFor(opus.Provider, opus.Model, day)
	if !ok {
		t.Fatal("the seeded rate sheet has no row for the route this test prices")
	}
	priced := &sizedCase{}
	sizeOutput(priced, []ai.ModelRef{opus}, day)
	if priced.room >= sizedWant || priced.room != ai.ReviewOutputRoom(rate, sizedInput, sizedWant) {
		t.Fatalf("the lane gave %d output tokens, want the room production admits on this rate", priced.room)
	}
	unpriced := &sizedCase{}
	sizeOutput(unpriced, []ai.ModelRef{{Provider: "fake", Model: "candidate"}}, day)
	if unpriced.room != sizedWant {
		t.Fatalf("an unpriced route cut the budget to %d", unpriced.room)
	}
}

// sizedCases hands out one sizedCase, kept so the test can read what the lane
// offered it.
type sizedCases struct{ prepared *sizedCase }

func (sizedCases) Site() aitasks.Site { return retriedSite() }

func (c sizedCases) Prepare(json.RawMessage, json.RawMessage) (aitasks.PreparedCase, error) {
	return c.prepared, nil
}

func TestACertificationRunSizesItsCaseBeforeRunningIt(t *testing.T) {
	cases := sizedCases{prepared: &sizedCase{PreparedCase: retriedCase{}}}
	census := aitasks.NewRegistry()
	census.Register(retriedSite())
	census.BindCase(retriedSite(), cases)
	sc := testScenarioOnSite("basic", retriedVariant, wideBands)
	if _, err := certifyTask(t.Context(), ai.TaskSummarize, []Scenario{sc}, census,
		ai.ProviderConfig{Provider: ai.ProviderFake, Model: "candidate"},
		ai.ProviderConfig{Provider: ai.ProviderFake, Model: "judge"}, ai.ProfileEUHosted, 1, quietLogger(), &certifyHooks{
			candidateOpts: []ai.LocalOption{ai.WithFakeClient(ai.NewFakeClient().Script("the widget is blue"))},
			judgeOpts:     []ai.LocalOption{ai.WithFakeClient(ai.NewFakeClient().Script(opinionsOf(90, 1)...))},
			maxRuns:       1,
		}); err != nil {
		t.Fatalf("certifyTask: %v", err)
	}
	if cases.prepared.room != sizedWant {
		t.Fatalf("the run never offered its case an output room (got %d)", cases.prepared.room)
	}
}
