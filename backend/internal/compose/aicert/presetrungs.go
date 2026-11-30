// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aicert

// A preset's certification, rung by rung: for every task, the record behind the
// model that answers and the one behind the model a failed call falls to. A
// missing fallback record is a gap a buyer meets on the first failed call, so it
// is reported exactly like a missing first-rung record.

import (
	"context"
	"slices"

	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/modules/ai"
)

// The fallback states that name no record: the next rung binds the model that
// just failed, or the ladder binds no next rung at all.
const (
	RungSameModel = "same model"
	RungNone      = "none"
)

// PresetRungState is one task's first rung and fallback under one preset, with
// the readiness state of the record that grades each.
type PresetRungState struct {
	Task          ai.Task
	FirstTier     ai.Tier
	FirstModel    string
	FirstState    string
	FirstVerdict  string
	FallbackTier  ai.Tier
	FallbackModel string
	FallbackState string
	// FallbackVerdict is empty when the fallback is the same model or absent,
	// which the state already says.
	FallbackVerdict string
}

// PresetReadiness is every task the corpus certifies, with its scenarios and
// its readiness rows. Stamping a task builds each scenario's request, so a
// caller reading several presets stamps once and reads every preset from it.
type PresetReadiness struct {
	tasks     []ai.Task
	scenarios map[ai.Task][]Scenario
	rows      map[ai.Task][]ReadinessRow
}

// ReadPresetReadiness stamps each task of corpus once and reads its rows
// against records.
func ReadPresetReadiness(ctx context.Context, corpus []Scenario, census *aitasks.Registry, records []Record) (PresetReadiness, error) {
	readiness := PresetReadiness{scenarios: map[ai.Task][]Scenario{}, rows: map[ai.Task][]ReadinessRow{}}
	for _, sc := range corpus {
		readiness.scenarios[ai.Task(sc.Task)] = append(readiness.scenarios[ai.Task(sc.Task)], sc)
	}
	for task := range readiness.scenarios {
		readiness.tasks = append(readiness.tasks, task)
	}
	slices.Sort(readiness.tasks)
	for _, task := range readiness.tasks {
		rows, err := readinessOf(ctx, census, task, readiness.scenarios[task], records)
		if err != nil {
			return PresetReadiness{}, err
		}
		readiness.rows[task] = rows
	}
	return readiness, nil
}

// PresetRungs is routing's first rung and fallback for every task the corpus
// certifies, each with the state `make e2e-ai-report` gives its record.
func PresetRungs(routing ai.RoutingConfig, readiness PresetReadiness) []PresetRungState {
	var states []PresetRungState
	for _, task := range readiness.tasks {
		if len(boundLadder(routing, task)) == 0 {
			continue
		}
		states = append(states, presetRungState(routing, task, readiness.scenarios[task], readiness.rows[task]))
	}
	return states
}

// presetRungState reads task's two leading rungs under routing against rows.
func presetRungState(routing ai.RoutingConfig, task ai.Task, scenarios []Scenario, rows []ReadinessRow) PresetRungState {
	rungs := boundLadder(routing, task)
	first := rungs[0]
	firstState, firstVerdict := RungGrade(rows, scenarios, first.Binding, routing.Profile, task)
	state := PresetRungState{
		Task: task, FirstTier: first.Tier, FirstModel: first.Binding.Model,
		FirstState: firstState, FirstVerdict: firstVerdict, FallbackState: RungNone,
	}
	if len(rungs) < 2 {
		return state
	}
	next := rungs[1]
	state.FallbackTier, state.FallbackModel = next.Tier, next.Binding.Model
	if sameModel(first.Binding, next.Binding) {
		state.FallbackState = RungSameModel
		return state
	}
	state.FallbackState, state.FallbackVerdict = RungGrade(rows, scenarios, next.Binding, routing.Profile, task)
	return state
}

// RungGrade is the state and verdict of the record grading binding on task. The
// report, the certification page and the product's grade table all read it.
// rows are task's readiness rows and scenarios its corpus.
func RungGrade(rows []ReadinessRow, scenarios []Scenario, binding ai.ProviderConfig, profile ai.Profile, task ai.Task) (state, verdict string) {
	return rungState(rows, scenarios, binding, profile, task), rungVerdict(rows, scenarios, binding, profile, task)
}

// rungVerdict is the worst verdict across the sites task's scenarios run on of
// the record that grades binding.
//
// Worst rather than best, for the reason rungState takes the worst state. A
// model certified on one site and not supported on another is not one to bind
// a task to. A site no record measured counts as not supported, since an
// absent record is not evidence that the model copes.
func rungVerdict(rows []ReadinessRow, scenarios []Scenario, binding ai.ProviderConfig, profile ai.Profile, task ai.Task) string {
	worst := VerdictCertified
	for _, site := range scenarioSites(scenarios) {
		verdict := VerdictNotSupported
		for _, row := range rows {
			if row.Certified && recordMeasures(row.Record, binding, profile, task) && row.Site.Variant == site {
				verdict = row.Record.Verdict
				break
			}
		}
		if VerdictRank(verdict) < VerdictRank(worst) {
			worst = verdict
		}
	}
	return worst
}

// statusRank orders the states worst first, so a record current on one site
// and stale on another reads stale: the rung is only as current as its worst site.
var statusRank = map[string]int{StatusAbsent: 0, StatusStale: 1, StatusPartial: 2, StatusCurrent: 3}

// rungState is the worst state across the sites task's scenarios run on of the
// record that grades binding; a site no such record measured is absent.
func rungState(rows []ReadinessRow, scenarios []Scenario, binding ai.ProviderConfig, profile ai.Profile, task ai.Task) string {
	worst := StatusCurrent
	for _, site := range scenarioSites(scenarios) {
		status := StatusAbsent
		for _, row := range rows {
			if row.Site.Variant == site && row.Certified && recordMeasures(row.Record, binding, profile, task) {
				status = row.Status()
				break
			}
		}
		if statusRank[status] < statusRank[worst] {
			worst = status
		}
	}
	return worst
}
