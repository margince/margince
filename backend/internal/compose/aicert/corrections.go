// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aicert

import "github.com/margince/margince/backend/internal/compose/aitasks"

// CorrectionTally counts the validated runs of a site whose loop can ask for a
// correction. Needed is how many left a decision refused; each of those ended
// Corrected or GaveUp. Needed at zero says no measured run did. ByRule counts,
// by rule, each refusal that asked for another reply.
type CorrectionTally struct {
	Runs      int            `json:"runs"`
	Needed    int            `json:"needed"`
	Corrected int            `json:"corrected"`
	GaveUp    int            `json:"gave_up"`
	ByRule    map[string]int `json:"by_rule,omitempty"`
}

func (t *CorrectionTally) addRules(rules map[string]int) {
	for rule, n := range rules {
		if t.ByRule == nil {
			t.ByRule = map[string]int{}
		}
		t.ByRule[rule] += n
	}
}

func summarizeCorrections(results []RunResult) *CorrectionTally {
	var tally *CorrectionTally
	for _, run := range results {
		if run.Correction == "" {
			continue
		}
		if tally == nil {
			tally = &CorrectionTally{}
		}
		tally.Runs++
		tally.addRules(run.CorrectionRules)
		switch run.Correction {
		case aitasks.CorrectionCorrected:
			tally.Needed++
			tally.Corrected++
		case aitasks.CorrectionGaveUp:
			tally.Needed++
			tally.GaveUp++
		}
	}
	return tally
}

// correctionsOver folds the rows of a record, so a record merged from a
// filtered run counts every row it keeps.
func correctionsOver(rows []ScenarioRecord) *CorrectionTally {
	var tally *CorrectionTally
	for _, row := range rows {
		if row.Corrections == nil {
			continue
		}
		if tally == nil {
			tally = &CorrectionTally{}
		}
		tally.Runs += row.Corrections.Runs
		tally.Needed += row.Corrections.Needed
		tally.Corrected += row.Corrections.Corrected
		tally.GaveUp += row.Corrections.GaveUp
		tally.addRules(row.Corrections.ByRule)
	}
	return tally
}
