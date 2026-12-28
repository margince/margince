// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aicert

import (
	"reflect"
	"testing"

	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/modules/ai"
)

// correctingCase is a site whose loop can ask for a correction, and asked for one.
type correctingCase struct{ withheldRecoveryCase }

func (correctingCase) CorrectionOutcome(aitasks.Trace) aitasks.Correction {
	return aitasks.Correction{Outcome: aitasks.CorrectionCorrected, Requested: map[string]int{"obligation": 2}}
}

func TestACorrectionTallyCountsOnlySitesThatCanAskForOne(t *testing.T) {
	t.Parallel()
	scored, err := scoreAnswer(t.Context(), correctingCase{}, aitasks.ScopeSingleTurn, aitasks.Trace{}, Scenario{}, ai.TaskHomeReview, runCalls{}, quietLogger())
	if err != nil {
		t.Fatal(err)
	}
	runs := []RunResult{
		scored.outcome.RunResult,
		{Correction: aitasks.CorrectionNone},
		{Correction: aitasks.CorrectionGaveUp, CorrectionRules: map[string]int{"obligation": 1, "record_label": 1}},
		{},
	}
	want := CorrectionTally{Runs: 3, Needed: 2, Corrected: 1, GaveUp: 1, ByRule: map[string]int{"obligation": 3, "record_label": 1}}
	if got := summarizeCorrections(runs); got == nil || !reflect.DeepEqual(*got, want) {
		t.Fatalf("tally=%+v, want %+v", got, want)
	}
	if summarizeCorrections([]RunResult{{}}) != nil {
		t.Fatal("a site with no correction turn invented a tally")
	}
}

func TestAMergedRecordCountsTheCorrectionsOfEveryRowItKeeps(t *testing.T) {
	t.Parallel()
	rows := []ScenarioRecord{
		{Corrections: &CorrectionTally{Runs: 3, Needed: 1, Corrected: 1, ByRule: map[string]int{"fact_label": 1}}},
		{},
		{Corrections: &CorrectionTally{Runs: 3, Needed: 2, GaveUp: 2, ByRule: map[string]int{"fact_label": 1, "obligation": 2}}},
	}
	want := CorrectionTally{Runs: 6, Needed: 3, Corrected: 1, GaveUp: 2, ByRule: map[string]int{"fact_label": 2, "obligation": 2}}
	if got := correctionsOver(rows); got == nil || !reflect.DeepEqual(*got, want) {
		t.Fatalf("merged=%+v, want %+v", got, want)
	}
}
