// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind census H3

package gates

// CI splits the backend gate's fan-out over two jobs: deterministic-gates runs
// `make check-backend CHECK_LEGS="…"` and backend-lint runs `make check-static`.
// Either may be a matrix whose entries each pass their share of the legs.
// A leg that neither names still passes `ci`, because nothing ran it. This test
// holds the two jobs to the full CHECK_LEGS list a local `make check` runs.

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

const (
	backendMakefile = "Makefile"
	testLegsJob     = "deterministic-gates"
	staticLegsJob   = "backend-lint"

	mainHealthWorkflow = workflowDir + "/main-health.yml"
	mainHealthGatesJob = "gates"
)

// makeCommand is one `make <target>` shell command: group 1 the target, group 2
// its arguments up to the end of that command.
var makeCommand = regexp.MustCompile(`\bmake\s+(check-backend|check-static)(?:[ \t]+([^\n;&|]*))?(?:[\n;&|]|$)`)

// commandLineVar is a make variable assigned on the command line, in each
// spelling a shell passes it: double-quoted, single-quoted or bare.
var commandLineVar = regexp.MustCompile(`\b([A-Z_]+)=(?:"([^"]*)"|'([^']*)'|([^\s'"$]*))(?:\s|$)`)

var matrixRef = regexp.MustCompile(`^\$\{\{\s*matrix\.([a-z_-]+)\s*\}\}$`)

type stepRuns struct {
	Jobs map[string]struct {
		Needs stringList `yaml:"needs"`
		Steps []struct {
			workflowStep `yaml:",inline"`
			If           string `yaml:"if"`
		} `yaml:"steps"`
		Strategy struct {
			Matrix struct {
				Include []map[string]string `yaml:"include"`
			} `yaml:"matrix"`
		} `yaml:"strategy"`
	} `yaml:"jobs"`
}

func TestTheTwoBackendJobsRunEveryCheckLeg(t *testing.T) {
	t.Parallel()
	all, static := backendCheckLegs(t)

	raw, err := gatekit.ReadFile(aggregateWorkflow) // #nosec G304 -- a fixed repo-relative path
	if err != nil {
		t.Fatalf("reading %s: %v", aggregateWorkflow, err)
	}
	var wf stepRuns
	if err := unmarshalYAML(raw, &wf); err != nil {
		t.Fatalf("%s: %v", aggregateWorkflow, err)
	}
	testLegs, ok := legsRunBy(t, wf, testLegsJob, "check-backend", "CHECK_LEGS", all)
	if !ok {
		t.Fatalf("job %q has no `make check-backend` step, so this test cannot tell which legs it runs", testLegsJob)
	}
	staticRan, ok := legsRunBy(t, wf, staticLegsJob, "check-static", "STATIC_LEGS", static)
	if !ok {
		t.Fatalf("job %q has no `make check-static` step, so nothing in CI runs the legs %v", staticLegsJob, static)
	}

	for _, job := range []string{testLegsJob, staticLegsJob} {
		if !slices.Contains(wf.Jobs[aggregateJob].Needs, job) {
			t.Errorf("job %q is not in %q's needs, so the required check passes whatever its legs report", job, aggregateJob)
		}
	}

	ran := append(slices.Clone(testLegs), staticRan...)
	lintParts := legParts(t, wf, staticLegsJob, "check-static", "STATIC_LEGS", lintBaseLeg, lintBasePartVar)
	gatesParts := legParts(t, wf, testLegsJob, "check-backend", "CHECK_LEGS", gatesLeg, gatesPartsVar)
	for _, leg := range all {
		count := countOf(ran, leg)
		switch {
		case count == 0:
			t.Errorf("CHECK_LEGS leg %q runs in a local `make check` but in neither %s (CHECK_LEGS=%q) nor %s (%v). "+
				"Add it to one of them, or `ci` passes without it.", leg, testLegsJob, strings.Join(testLegs, " "), staticLegsJob, staticRan)
		case leg == lintBaseLeg:
			checkLintBaseParts(t, aggregateWorkflow, staticLegsJob, lintParts, count)
		case leg == gatesLeg:
			checkGatesParts(t, aggregateWorkflow, testLegsJob, gatesParts)
		case count > 1:
			t.Errorf("CHECK_LEGS leg %q runs on %d runners of %s and %s (%v); one run decides it, so the others only spend runner time",
				leg, count, testLegsJob, staticLegsJob, ran)
		}
	}
}

// These legs may run on several runners, each passing its own part variable.
const (
	lintBaseLeg     = "lint-base"
	lintBasePartVar = "LINT_BASE_PART"
	gatesLeg        = "test-uncached"
	gatesPartsVar   = "GATES_PARTS"
)

// legParts answers the partVar of each matrix entry of job whose legs hold leg,
// "" for an entry that passes none.
func legParts(t *testing.T, wf stepRuns, job, target, legsVar, leg, partVar string) []string {
	t.Helper()
	include := wf.Jobs[job].Strategy.Matrix.Include
	for _, step := range wf.Jobs[job].Steps {
		legs, legsSet, found, err := legsOverride(step.Run, target, legsVar)
		if err != nil {
			t.Fatalf("job %q: %v", job, err)
		}
		if !found {
			continue
		}
		part, partSet, _, err := legsOverride(step.Run, target, partVar)
		if err != nil {
			t.Fatalf("job %q: %v", job, err)
		}
		legsKey, partKey := matrixRef.FindStringSubmatch(legs), matrixRef.FindStringSubmatch(part)
		if !legsSet || legsKey == nil {
			return []string{""}
		}
		var parts []string
		for _, entry := range include {
			if !slices.Contains(strings.Fields(entry[legsKey[1]]), leg) {
				continue
			}
			switch {
			case !partSet:
				parts = append(parts, "")
			case partKey == nil:
				parts = append(parts, part)
			default:
				parts = append(parts, entry[partKey[1]])
			}
		}
		return parts
	}
	t.Fatalf("job %q has no `make %s` step", job, target)
	return nil
}

// checkLintBaseParts fails unless the runners that run lint-base take either
// the whole of it once, or each part 1/n to n/n once.
func checkLintBaseParts(t *testing.T, path, job string, parts []string, runners int) {
	t.Helper()
	if len(parts) != runners {
		t.Errorf("%s job %q: lint-base runs on %d runners, but %d of them pass a LINT_BASE_PART (%q)", path, job, runners, len(parts), parts)
		return
	}
	if slices.Equal(parts, []string{""}) {
		return
	}
	want := make([]string, len(parts))
	for i := range want {
		want[i] = fmt.Sprintf("%d/%d", i+1, len(parts))
	}
	got := slices.Sorted(slices.Values(parts))
	if !slices.Equal(got, want) {
		t.Errorf("%s job %q: the runners of lint-base pass LINT_BASE_PART %q, want each of %q once, "+
			"or a part of the tree is linted on no runner or on two", path, job, got, want)
	}
}

// checkGatesParts fails unless the runners of test-uncached together run every
// gate once: `all`, or each of `heavy` and `rest`.
func checkGatesParts(t *testing.T, path, job string, parts []string) {
	t.Helper()
	if err := gatesPartsFault(parts); err != nil {
		t.Errorf("%s job %q: %v", path, job, err)
	}
}

func gatesPartsFault(parts []string) error {
	var ran []string
	for i, value := range parts {
		named := strings.Fields(value)
		if len(named) == 0 {
			return fmt.Errorf("runner %d of %s passes no %s, so it runs no gate", i+1, gatesLeg, gatesPartsVar)
		}
		ran = append(ran, named...)
	}
	slices.Sort(ran)
	if slices.Equal(ran, []string{"all"}) || slices.Equal(ran, []string{"heavy", "rest"}) {
		return nil
	}
	return fmt.Errorf("the runners of %s pass %s %q, want `all` once or `heavy` and `rest` once each, "+
		"or a gate runs nowhere or twice", gatesLeg, gatesPartsVar, ran)
}

func TestGatesPartsFaultNamesAMissingOrRepeatedPart(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		parts []string
		fault bool
	}{
		{"one runner for all", []string{"all"}, false},
		{"one runner for both parts", []string{"heavy rest"}, false},
		{"a runner for each part", []string{"rest", "heavy"}, false},
		{"rest runs nowhere", []string{"heavy"}, true},
		{"heavy runs twice", []string{"heavy", "heavy", "rest"}, true},
		{"all beside a part", []string{"all", "rest"}, true},
		{"a runner without a part", []string{"heavy", "rest", ""}, true},
		{"no runner", nil, true},
	}
	for _, tc := range cases {
		if err := gatesPartsFault(tc.parts); (err != nil) != tc.fault {
			t.Errorf("%s: gatesPartsFault(%q) = %v, want a fault: %v", tc.name, tc.parts, err, tc.fault)
		}
	}
}

// mainOnlyGeneratorGates run in main-health and on no pull request runner.
// generators-twice takes most of the solo leg, which the integration lane waits
// for, while drift on every pull request already fails a stale generated file.
var mainOnlyGeneratorGates = []string{"generators-twice"}

// drift and generators-twice run after a leg's tests, on whichever runners
// CHECK_GENERATOR_GATES names. On no runner a gate is skipped; on two it runs
// twice. main-health runs every gate; a pull request all but the main-only ones.
func TestEachGeneratorGateRunsOnOneRunner(t *testing.T) {
	t.Parallel()
	body, err := gatekit.ReadFile(backendMakefile)
	if err != nil {
		t.Fatalf("reading %s: %v", backendMakefile, err)
	}
	gates := strings.Fields(readLiteralVars(string(body))["GENERATOR_GATES"])
	if len(gates) == 0 {
		t.Fatalf("%s sets no literal GENERATOR_GATES, so this test has no gate to look for", backendMakefile)
	}
	for _, gate := range mainOnlyGeneratorGates {
		if !slices.Contains(gates, gate) {
			t.Errorf("main-only generator gate %s is not in GENERATOR_GATES %v", gate, gates)
		}
	}
	for _, workflow := range []struct {
		path, job string
		mainOnly  bool
	}{
		{aggregateWorkflow, testLegsJob, false},
		{mainHealthWorkflow, mainHealthGatesJob, true},
	} {
		ran := generatorGatesRunBy(t, readStepRuns(t, workflow.path), workflow.job, gates)
		for _, gate := range gates {
			want := 1
			if !workflow.mainOnly && slices.Contains(mainOnlyGeneratorGates, gate) {
				want = 0
			}
			if count := countOf(ran, gate); count != want {
				t.Errorf("%s job %q runs %s on %d runners (%v), want %d: name it in that many matrix entries' CHECK_GENERATOR_GATES",
					workflow.path, workflow.job, gate, count, ran, want)
			}
		}
	}
}

// generatorGatesRunBy answers the generator gates each runner of job runs, all
// in one list. An entry may run none, so an empty value is an answer here.
func generatorGatesRunBy(t *testing.T, wf stepRuns, job string, defaults []string) []string {
	t.Helper()
	include := wf.Jobs[job].Strategy.Matrix.Include
	runners := max(len(include), 1)
	for _, step := range wf.Jobs[job].Steps {
		value, set, found, err := legsOverride(step.Run, "check-backend", "CHECK_GENERATOR_GATES")
		if err != nil {
			t.Fatalf("job %q: %v", job, err)
		}
		if !found {
			continue
		}
		key := matrixRef.FindStringSubmatch(value)
		var ran []string
		for i := range runners {
			switch {
			case !set:
				ran = append(ran, defaults...)
			case key == nil:
				ran = append(ran, strings.Fields(value)...)
			default:
				entry, declared := include[i][key[1]]
				if !declared {
					t.Errorf("job %q matrix include entry %d does not set %s; set it, empty for none", job, i, key[1])
				}
				ran = append(ran, strings.Fields(entry)...)
			}
		}
		return ran
	}
	t.Fatalf("job %q has no `make check-backend` step, so this test cannot tell where the generator gates run", job)
	return nil
}

func countOf(list []string, want string) int {
	count := 0
	for _, item := range list {
		if item == want {
			count++
		}
	}
	return count
}

// CHECK_TREE_GATES=off drops the root script gates, the `go build ./...` and
// composition reproducibility from a check-backend leg. Off in every leg,
// they run nowhere.
func TestOneBackendLegRunsTheTreeGates(t *testing.T) {
	t.Parallel()
	raw, err := gatekit.ReadFile(aggregateWorkflow) // #nosec G304 -- a fixed repo-relative path
	if err != nil {
		t.Fatalf("reading %s: %v", aggregateWorkflow, err)
	}
	var wf stepRuns
	if err := unmarshalYAML(raw, &wf); err != nil {
		t.Fatalf("%s: %v", aggregateWorkflow, err)
	}
	values, ok := legsRunBy(t, wf, testLegsJob, "check-backend", "CHECK_TREE_GATES", []string{"on"})
	if !ok {
		t.Fatalf("job %q has no `make check-backend` step, so this test cannot tell where the tree gates run", testLegsJob)
	}
	if !slices.ContainsFunc(values, func(v string) bool { return v != "off" }) {
		t.Errorf("every %s leg passes CHECK_TREE_GATES=off (%v), so the root script gates, the build and "+
			"composition reproducibility run in no leg of CI", testLegsJob, values)
	}
}

// main-health runs the no-database gate against main's tip. On one runner the
// legs share its cores, and the slow packages run past their test timeouts.
// So its matrix splits the legs as ci.yml's two backend jobs do. A leg it left
// out, or a step it skipped by `if:`, would leave main unchecked and green.
func TestMainHealthSplitsTheCheckLegsAsCIDoes(t *testing.T) {
	t.Parallel()
	ci := readStepRuns(t, aggregateWorkflow)
	want := append(legPartitions(t, ci, aggregateWorkflow, testLegsJob, "check-backend", "CHECK_LEGS"),
		legPartitions(t, ci, aggregateWorkflow, staticLegsJob, "check-static", "STATIC_LEGS")...)
	health := readStepRuns(t, mainHealthWorkflow)
	got := legPartitions(t, health, mainHealthWorkflow, mainHealthGatesJob, "check-backend", "CHECK_LEGS")
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("%s job %q runs the legs on runners %q; ci.yml runs them on %q. Give main-health one matrix "+
			"entry per ci.yml runner, or its legs share a runner and time out again.", mainHealthWorkflow, mainHealthGatesJob, got, want)
	}
	checkGatesParts(t, mainHealthWorkflow, mainHealthGatesJob,
		legParts(t, health, mainHealthGatesJob, "check-backend", "CHECK_LEGS", gatesLeg, gatesPartsVar))
	healthParts := legParts(t, health, mainHealthGatesJob, "check-backend", "CHECK_LEGS", lintBaseLeg, lintBasePartVar)
	checkLintBaseParts(t, mainHealthWorkflow, mainHealthGatesJob, healthParts, len(healthParts))
	if ciParts := legParts(t, ci, staticLegsJob, "check-static", "STATIC_LEGS", lintBaseLeg, lintBasePartVar); !slices.Equal(slices.Sorted(slices.Values(healthParts)), slices.Sorted(slices.Values(ciParts))) {
		t.Errorf("%s splits lint-base into parts %q; ci.yml into %q", mainHealthWorkflow, healthParts, ciParts)
	}
	trees, _ := legsRunBy(t, health, mainHealthGatesJob, "check-backend", "CHECK_TREE_GATES", []string{"on"})
	if !slices.ContainsFunc(trees, func(v string) bool { return v != "off" }) {
		t.Errorf("every leg of %s job %q passes CHECK_TREE_GATES=off (%v), so main's health check runs no build "+
			"or composition check", mainHealthWorkflow, mainHealthGatesJob, trees)
	}
}

func readStepRuns(t *testing.T, path string) stepRuns {
	t.Helper()
	raw, err := gatekit.ReadFile(path) // #nosec G304 -- a fixed repo-relative path
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	var wf stepRuns
	if err := unmarshalYAML(raw, &wf); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return wf
}

// legPartitions answers the legs of each runner a job's `make <target>` step
// runs on, one sorted, space-joined entry per matrix include entry. The step
// must take its legs from the matrix and run on every entry.
func legPartitions(t *testing.T, wf stepRuns, path, job, target, variable string) []string {
	t.Helper()
	for _, step := range wf.Jobs[job].Steps {
		value, set, found, err := legsOverride(step.Run, target, variable)
		if err != nil {
			t.Fatalf("%s job %q: %v", path, job, err)
		}
		if !found {
			continue
		}
		key := matrixRef.FindStringSubmatch(value)
		if !set || key == nil {
			t.Fatalf("%s job %q runs `make %s` without %s from its matrix, so every leg shares one runner", path, job, target, variable)
		}
		if step.If != "" {
			t.Fatalf("%s job %q runs `make %s` only if %q, so a matrix entry can skip its legs", path, job, target, step.If)
		}
		var runners []string
		for i, entry := range wf.Jobs[job].Strategy.Matrix.Include {
			legs := strings.Fields(entry[key[1]])
			if len(legs) == 0 {
				t.Errorf("%s job %q matrix include entry %d sets no %s, so that runner checks nothing", path, job, i, key[1])
			}
			slices.Sort(legs)
			runners = append(runners, strings.Join(legs, " "))
		}
		return runners
	}
	t.Fatalf("%s job %q has no `make %s` step", path, job, target)
	return nil
}

// backendCheckLegs reads CHECK_LEGS and the legs check-static runs, both
// expanded through the Makefile's literal variables.
func backendCheckLegs(t *testing.T) (all, static []string) {
	t.Helper()
	body, err := gatekit.ReadText(backendMakefile)
	if err != nil {
		t.Fatalf("reading %s: %v", backendMakefile, err)
	}
	vars := readLiteralVars(body)
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		if match := makeAssignment.FindStringSubmatch(line); match != nil && match[1] == "CHECK_LEGS" {
			all = expandTokens(strings.Fields(match[3]), vars)
		}
		if strings.HasPrefix(line, "check-static:") && i+1 < len(lines) {
			static, _ = parseRecipe(t, lines[i+1], vars)
		}
	}
	if len(all) == 0 || len(static) == 0 {
		t.Fatalf("%s: read CHECK_LEGS=%v and check-static legs=%v; an empty side would pass this test without checking anything", backendMakefile, all, static)
	}
	for _, leg := range append(slices.Clone(all), static...) {
		if strings.ContainsAny(leg, "$()") {
			t.Fatalf("%s: leg %q is still a variable reference after expansion, so its legs are unknown", backendMakefile, leg)
		}
	}
	return all, static
}

// legsRunBy answers the legs a job's `make <target>` step runs. With no
// variable assigned, those are the Makefile's own list. Otherwise they are the
// literal value, or a matrix value unioned over every matrix entry.
func legsRunBy(t *testing.T, wf stepRuns, job, target, variable string, defaults []string) ([]string, bool) {
	t.Helper()
	for _, step := range wf.Jobs[job].Steps {
		value, set, found, err := legsOverride(step.Run, target, variable)
		if err != nil {
			t.Fatalf("job %q: %v", job, err)
		}
		if !found {
			continue
		}
		if !set {
			return defaults, true
		}
		return matrixLegs(t, wf, job, value), true
	}
	return nil, false
}

// legsOverride reads the value the `make <target>` command in run assigns to
// variable. A mention it cannot read is an error, never "no override", because
// the default list is every leg and would pass this gate.
func legsOverride(run, target, variable string) (value string, set, found bool, err error) {
	for _, command := range makeCommand.FindAllStringSubmatch(strings.ReplaceAll(run, "\\\n", " "), -1) {
		if command[1] != target {
			continue
		}
		args := command[2]
		for _, assignment := range commandLineVar.FindAllStringSubmatch(args, -1) {
			if assignment[1] == variable {
				return assignment[2] + assignment[3] + assignment[4], true, true, nil
			}
		}
		if strings.Contains(args, variable) {
			return "", false, true, fmt.Errorf("`make %s %s` passes %s in a shape this gate cannot read; "+
				"quote the value, or pass it bare with no $", target, args, variable)
		}
		return "", false, true, nil
	}
	return "", false, false, nil
}

// matrixLegs reads a legs override: literal, or a matrix value unioned over
// every include entry, each of which must set it.
func matrixLegs(t *testing.T, wf stepRuns, job, override string) []string {
	t.Helper()
	key := matrixRef.FindStringSubmatch(override)
	if key == nil {
		return strings.Fields(override)
	}
	include := wf.Jobs[job].Strategy.Matrix.Include
	if len(include) == 0 {
		t.Fatalf("job %q passes its legs from matrix.%s, but has no matrix include entries", job, key[1])
	}
	var ran []string
	for i, entry := range include {
		legs := strings.Fields(entry[key[1]])
		if len(legs) == 0 {
			t.Errorf("job %q matrix include entry %d sets no %s, so that leg runs no check target", job, i, key[1])
		}
		ran = append(ran, legs...)
	}
	return ran
}

func TestLegsOverrideReadsEveryShellSpellingOfTheVariable(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, run, value string
		set, found       bool
	}{
		{"double-quoted matrix value", `make check-static STATIC_LEGS="${{ matrix.legs }}"`, "${{ matrix.legs }}", true, true},
		{"single-quoted matrix value", `make check-static STATIC_LEGS='${{ matrix.legs }}'`, "${{ matrix.legs }}", true, true},
		{"single-quoted list", `make check-static STATIC_LEGS='lint-strict vet'`, "lint-strict vet", true, true},
		{"bare leg", `make check-static STATIC_LEGS=lint-strict`, "lint-strict", true, true},
		{"empty double quotes", `make check-static STATIC_LEGS=""`, "", true, true},
		{"empty single quotes", `make check-static STATIC_LEGS=''`, "", true, true},
		{"bare empty", `make check-static STATIC_LEGS=`, "", true, true},
		{"extra whitespace", "make   check-static \t STATIC_LEGS='vet'  ", "vet", true, true},
		{"after another variable", `make check-static GOFLAGS=-v STATIC_LEGS='vet'`, "vet", true, true},
		{"continued line", "make check-static \\\n  STATIC_LEGS='vet' 2>&1 | tee log", "vet", true, true},
		{"no override", `make check-static 2>&1 | tee log`, "", false, true},
		{"override on a later command", "make check-static\necho STATIC_LEGS='vet'", "", false, true},
		{"other target only", `make check-backend STATIC_LEGS='vet'`, "", false, false},
		{"longer target name", `make check-static-extra STATIC_LEGS='vet'`, "", false, false},
	}
	for _, tc := range cases {
		value, set, found, err := legsOverride(tc.run, "check-static", "STATIC_LEGS")
		if err != nil || value != tc.value || set != tc.set || found != tc.found {
			t.Errorf("%s: legsOverride(%q) = (%q, set %v, found %v, %v), want (%q, set %v, found %v, nil)",
				tc.name, tc.run, value, set, found, err, tc.value, tc.set, tc.found)
		}
	}
}

func TestLegsOverrideRefusesAnAssignmentItCannotRead(t *testing.T) {
	t.Parallel()
	for _, run := range []string{
		`make check-static STATIC_LEGS=${{ matrix.legs }}`,
		`make check-static STATIC_LEGS=$LEGS`,
		`make check-static STATIC_LEGS="unclosed`,
	} {
		if _, _, _, err := legsOverride(run, "check-static", "STATIC_LEGS"); err == nil {
			t.Errorf("legsOverride(%q) read an assignment it cannot parse as no override", run)
		}
	}
}
