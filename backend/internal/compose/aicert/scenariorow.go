// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aicert

// A committed scenario row read by today's verdict rule.

// CaseVerdict is this row's standing against the per-case gates of the verdict
// rule. It is recomputed from the row's scores and bands, so an older row is
// read by today's gates. A row without bands keeps its stored verdict.
func (sc ScenarioRecord) CaseVerdict() string {
	if sc.legacy() {
		return sc.Verdict
	}
	return caseVerdict(rowCase(sc))
}

// CaseJudgeBand is CaseVerdict's judge-score half, read the same way.
func (sc ScenarioRecord) CaseJudgeBand() string {
	if sc.legacy() {
		return sc.JudgeBand
	}
	return caseJudgeBand(rowCase(sc))
}

// legacy says the row predates rows keeping what the rule regrades them from.
func (sc ScenarioRecord) legacy() bool { return sc.Bands == nil && !sc.JudgeNone }
