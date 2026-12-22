// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package gates

import (
	"cmp"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

type laneStep struct {
	Uses             string            `yaml:"uses"`
	Run              string            `yaml:"run"`
	Shell            string            `yaml:"shell"`
	WorkingDirectory string            `yaml:"working-directory"`
	With             map[string]string `yaml:"with"`
}

type laneDefaults struct {
	Run struct {
		WorkingDirectory string `yaml:"working-directory"`
		Shell            string `yaml:"shell"`
	} `yaml:"run"`
}

type laneWorkflowFile struct {
	Defaults laneDefaults `yaml:"defaults"`
	Jobs     map[string]struct {
		Uses     string       `yaml:"uses"`
		Defaults laneDefaults `yaml:"defaults"`
		Steps    []laneStep   `yaml:"steps"`
	} `yaml:"jobs"`
}

type laneAction struct {
	Inputs map[string]struct {
		Default string `yaml:"default"`
	} `yaml:"inputs"`
	Runs struct {
		Using string     `yaml:"using"`
		Steps []laneStep `yaml:"steps"`
	} `yaml:"runs"`
}

// laneJobs is what the frontend-scoped jobs read as CI. That is the workflow files
// that hold them, each local action they use, and the paths their steps run.
type laneJobs struct {
	reads   []laneRead
	makes   []makeCall
	runs    []string
	refused []error
}

func readLaneJobs(t *testing.T, tree repoTree, lanes []filteredLane) laneJobs {
	t.Helper()
	var jobs laneJobs
	caller := strings.TrimPrefix(classifierWorkflow, "../")
	for _, lane := range lanes {
		jobs.walkJob(t, tree, caller, lane.name, ".")
	}
	return jobs
}

func readYAMLFile[T laneWorkflowFile | laneAction](t *testing.T, file string) T {
	t.Helper()
	var parsed T
	body, err := gatekit.ReadFile(filepath.Join(repoRoot, file))
	if err != nil {
		t.Fatalf("reading %s: %v", file, err)
	}
	if err := unmarshalYAML(body, &parsed); err != nil {
		t.Fatalf("parsing %s: %v", file, err)
	}
	return parsed
}

func (jobs *laneJobs) walkJob(t *testing.T, tree repoTree, file, name, workdir string) {
	t.Helper()
	workflow := readYAMLFile[laneWorkflowFile](t, file)
	jobs.reads = append(jobs.reads, laneRead{"job " + name, file})
	job, found := workflow.Jobs[name]
	if !found {
		jobs.refused = append(jobs.refused, fmt.Errorf("%s holds no job %q, so the census cannot read what it runs", file, name))
		return
	}
	if called, ok := strings.CutPrefix(job.Uses, "./"); ok {
		lane := readYAMLFile[laneWorkflowFile](t, called)
		for inner := range lane.Jobs {
			jobs.walkJob(t, tree, called, inner, ".")
		}
		return
	}
	dir := cmp.Or(job.Defaults.Run.WorkingDirectory, workflow.Defaults.Run.WorkingDirectory, workdir)
	shell := cmp.Or(job.Defaults.Run.Shell, workflow.Defaults.Run.Shell)
	steps := slices.Clone(job.Steps)
	for i := range steps {
		steps[i].Shell = cmp.Or(steps[i].Shell, shell)
	}
	jobs.walkSteps(t, tree, "job "+name, steps, dir)
}

var (
	// runShells are the shells a run: block may name for the census to read it.
	runShells = regexp.MustCompile(`^(?:bash|sh)\b`)
	// workflowExpression is a value Actions fills in before the shell runs.
	workflowExpression = regexp.MustCompile(`\$\{\{[^}]*\}\}`)
	hashedPattern      = regexp.MustCompile(`'([^']*)'|"([^"]*)"`)
)

func (jobs *laneJobs) walkSteps(t *testing.T, tree repoTree, reader string, steps []laneStep, dir string) {
	t.Helper()
	for _, step := range steps {
		if action, ok := strings.CutPrefix(step.Uses, "./"); ok {
			jobs.reads = append(jobs.reads, laneRead{reader, action})
			metadata := ""
			for _, name := range []string{"action.yml", "action.yaml"} {
				if candidate := path.Join(action, name); metadata == "" && tree.files[candidate] {
					metadata = candidate
				}
			}
			if metadata == "" {
				jobs.refused = append(jobs.refused, fmt.Errorf("%s uses %s, which holds no action.yml or action.yaml to read", reader, action))
			} else {
				jobs.walkAction(t, tree, reader, metadata, readYAMLFile[laneAction](t, metadata), step.With)
			}
		}
		for _, read := range stepInputReads(tree, step.With) {
			jobs.reads = append(jobs.reads, laneRead{reader, read})
		}
		if step.Run != "" && step.Shell != "" && !runShells.MatchString(step.Shell) {
			jobs.refused = append(jobs.refused, fmt.Errorf("%s: a run: block in %q, which the census reads only as shell", reader, step.Shell))
			continue
		}
		jobs.walkRun(tree, reader, step, dir)
	}
}

// walkAction walks the steps of a composite action. Any other action runs a
// program the census does not read, so it is refused.
func (jobs *laneJobs) walkAction(t *testing.T, tree repoTree, reader, metadata string, action laneAction, with map[string]string) {
	t.Helper()
	if action.Runs.Using != "composite" {
		jobs.refused = append(jobs.refused, fmt.Errorf("%s uses %s, a %q action whose program the census does not read", reader, metadata, action.Runs.Using))
		return
	}
	jobs.walkSteps(t, tree, reader, withInputs(action, with), ".")
}

// One run: block is one shell, so a cd holds until the step ends.
func (jobs *laneJobs) walkRun(tree repoTree, reader string, step laneStep, dir string) {
	workdir := cmp.Or(step.WorkingDirectory, dir)
	if runner := runnerDirectory.FindStringIndex(workdir); runner != nil {
		workdir = path.Join(outsideRepository, workdir[runner[1]:])
		if !strings.HasPrefix(workdir, outsideRepository) {
			workdir = outsideRepository
		}
	}
	if strings.Contains(workdir, "${{") {
		jobs.refused = append(jobs.refused, fmt.Errorf("%s: a working directory %q the census cannot spell", reader, workdir))
		return
	}
	cwd := workdir
	for _, read := range workflowExpressionReads(tree, step.Run, workdir) {
		jobs.reads = append(jobs.reads, laneRead{reader, read})
	}
	run := workflowExpression.ReplaceAllString(workspaceExpression.ReplaceAllString(step.Run, "$$GITHUB_WORKSPACE"), "_")
	for _, rooted := range workspacePath.FindAllStringSubmatch(run, -1) {
		for _, read := range tree.resolveRead(strings.TrimPrefix(rooted[1], "/"), []string{"."}) {
			jobs.reads = append(jobs.reads, laneRead{reader, read})
		}
	}
	body, _ := shellBody(strings.Split(run, "\n"))
	for _, line := range commandLines(body) {
		jobs.runs = append(jobs.runs, line)
		var reads []string
		var calls []makeCall
		var err error
		if reads, calls, cwd, err = shellLine(tree, workdir, cwd, line); err != nil {
			jobs.refused = append(jobs.refused, fmt.Errorf("%s: %w", reader, err))
			return
		}
		for _, read := range reads {
			jobs.reads = append(jobs.reads, laneRead{reader, read})
		}
		jobs.makes = append(jobs.makes, calls...)
	}
}

// stepInputReads are the paths a step's inputs name: a path an action reads or
// writes, and each pattern a hashFiles expression hashes. They resolve against
// the workspace root.
func stepInputReads(tree repoTree, with map[string]string) []string {
	var found []string
	for _, key := range sortedKeys(with) {
		value := with[key]
		found = append(found, workflowExpressionReads(tree, value, ".")...)
		for _, word := range strings.Fields(workflowExpression.ReplaceAllString(value, "")) {
			found = append(found, tree.resolveRead(strings.TrimPrefix(word, "!"), []string{"."})...)
		}
	}
	return found
}

// workflowExpressionReads are the paths the string literals of each ${{ }}
// expression name, a hashFiles pattern among them, from dir or the root.
func workflowExpressionReads(tree repoTree, text, dir string) []string {
	var found []string
	for _, expression := range workflowExpression.FindAllString(text, -1) {
		for _, quoted := range hashedPattern.FindAllStringSubmatch(expression, -1) {
			pattern := strings.TrimPrefix(quoted[1]+quoted[2], "!")
			if staticPrefix(pattern) == "" && strings.ContainsAny(pattern, "*?[") {
				found = append(found, tree.listing([]string{"git", "ls-files", pattern}, []string{"."})...)
				continue
			}
			found = append(found, tree.resolveRead(pattern, []string{dir, "."})...)
		}
	}
	return found
}

var (
	// workspacePath is a path from the checkout's root, wherever the step runs.
	workspacePath       = regexp.MustCompile(`\$\{?GITHUB_WORKSPACE\}?((?:/[\w.*-]+)+)`)
	workspaceExpression = regexp.MustCompile(`\$\{\{\s*github\.workspace\s*\}\}`)
	actionInput         = regexp.MustCompile(`\$\{\{\s*inputs\.([\w-]+)\s*\}\}`)
	// runnerDirectory is a directory the runner sets outside the checkout. A
	// relative path there names nothing of the tree.
	runnerDirectory = regexp.MustCompile(`^\$\{\{\s*runner\.(?:temp|tool_cache)\s*\}\}`)
)

// withInputs spells each ${{ inputs.X }} of a composite action's steps as its
// caller passes it, or as the action's default.
func withInputs(action laneAction, with map[string]string) []laneStep {
	spell := func(text string) string {
		return actionInput.ReplaceAllStringFunc(text, func(ref string) string {
			name := actionInput.FindStringSubmatch(ref)[1]
			if value, passed := with[name]; passed {
				return value
			}
			if input, declared := action.Inputs[name]; declared {
				return input.Default
			}
			return ref
		})
	}
	steps := slices.Clone(action.Runs.Steps)
	for i := range steps {
		steps[i].WorkingDirectory = spell(steps[i].WorkingDirectory)
		steps[i].Run = spell(steps[i].Run)
		forwarded := make(map[string]string, len(steps[i].With))
		for name, value := range steps[i].With {
			forwarded[name] = spell(value)
		}
		steps[i].With = forwarded
	}
	return steps
}
