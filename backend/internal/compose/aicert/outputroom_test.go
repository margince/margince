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

func (c *sizedCase) SizeOutput(room func(input, want int) int) (int, error) {
	c.room = room(sizedInput, sizedWant)
	return c.room, nil
}

func TestTheLaneGivesACaseTheOutputItsRouteIsAdmitted(t *testing.T) {
	day := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	opus := ai.ModelRef{Provider: "anthropic", Model: "claude-opus-5-5"}
	rate, ok := seedRateFor(opus.Provider, opus.Model, day)
	if !ok {
		t.Fatal("the seeded rate sheet has no row for the route this test prices")
	}
	priced := &sizedCase{}
	took, err := sizeOutput(priced, []ai.ModelRef{opus}, day)
	if err != nil || took != priced.room || priced.room >= sizedWant || priced.room != ai.ReviewOutputRoom(rate, sizedInput, sizedWant) {
		t.Fatalf("the lane gave %d output tokens, want the room production admits on this rate", priced.room)
	}
	unpriced := &sizedCase{}
	if _, err := sizeOutput(unpriced, []ai.ModelRef{{Provider: "fake", Model: "candidate"}}, day); err != nil || unpriced.room != sizedWant {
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

// A replay gives its case the room the live run took, not what the served
// model alone allows. It then builds the request the journal holds.
func TestAReplayTakesTheOutputRoomItsLiveRunTook(t *testing.T) {
	recorder := &recordingCompleter{}
	evidence, err := recorder.evidence(runCalls{}, 9_000)
	if err != nil {
		t.Fatal(err)
	}
	line, err := json.Marshal(evidence)
	if err != nil {
		t.Fatal(err)
	}
	var read replayEvidence
	if err := json.Unmarshal(line, &read); err != nil {
		t.Fatal(err)
	}
	replayed, unsized := &sizedCase{}, &sizedCase{}
	if err := replayOutput(replayed, read.OutputRoom); err != nil || replayed.room != 9_000 {
		t.Fatalf("the replay took %d output tokens (%v), want the 9000 the live run took", replayed.room, err)
	}
	if err := replayOutput(unsized, 0); err != nil || unsized.room != sizedWant {
		t.Fatalf("a run journaled with no room replayed with %d, want the case's own budget", unsized.room)
	}
}
