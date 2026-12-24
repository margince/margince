// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aicert

import (
	"testing"

	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/modules/ai"
)

// correctingCase is a site whose loop can ask for a correction, and asked for one.
type correctingCase struct{ withheldRecoveryCase }

func (correctingCase) CorrectionOutcome(aitasks.Trace) string { return aitasks.CorrectionCorrected }

func TestACorrectionTallyCountsOnlySitesThatCanAskForOne(t *testing.T) {
	t.Parallel()
	scored, err := scoreAnswer(t.Context(), correctingCase{}, aitasks.ScopeSingleTurn, aitasks.Trace{}, Scenario{}, ai.TaskHomeReview, runCalls{}, quietLogger())
	if err != nil {
		t.Fatal(err)
	}
	runs := []RunResult{
		scored.outcome.RunResult,
		{Correction: aitasks.CorrectionNone},
		{Correction: aitasks.CorrectionGaveUp},
		{},
	}
	want := CorrectionTally{Runs: 3, Needed: 2, Corrected: 1, GaveUp: 1}
	if got := summarizeCorrections(runs); got == nil || *got != want {
		t.Fatalf("tally=%+v, want %+v", got, want)
	}
	if summarizeCorrections([]RunResult{{}}) != nil {
		t.Fatal("a site with no correction turn invented a tally")
	}
}

func TestAMergedRecordCountsTheCorrectionsOfEveryRowItKeeps(t *testing.T) {
	t.Parallel()
	rows := []ScenarioRecord{
		{Corrections: &CorrectionTally{Runs: 3, Needed: 1, Corrected: 1}},
		{},
		{Corrections: &CorrectionTally{Runs: 3, Needed: 2, GaveUp: 2}},
	}
	want := CorrectionTally{Runs: 6, Needed: 3, Corrected: 1, GaveUp: 2}
	if got := correctionsOver(rows); got == nil || *got != want {
		t.Fatalf("merged=%+v, want %+v", got, want)
	}
}
