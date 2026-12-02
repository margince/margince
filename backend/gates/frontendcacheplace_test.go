// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind parity H2

package gates

// The frontend cache's writer and its readers all run in a container, or all on the runner.
//
// ESLint keys each entry of the compiler lint's cache by the file's absolute
// path. A job in the CI image checks out at another path than a bare runner.
// A writer in the other place saves an entry no reader hits, and the lint runs
// cold with every check green. So a container must be the pinned CI image. A
// lane that takes the image as an input is judged by the callers that fill it.

import (
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

const (
	frontendCacheKeyAction = "./.github/actions/frontend-cache-key"
	localWorkflowUses      = "./.github/workflows/"
	// The two spellings of the pinned CI image: a workflow's own ci-image job
	// output, and a reusable lane's input. Its caller fills that with the output.
	pinnedImageOutput = "${{ needs.ci-image.outputs.pinned-image }}"
	pinnedImageInput  = "${{ inputs.ci-image }}"
	ciImageSucceeded  = "needs.ci-image.result == 'success'"
)

// runsPastFailure finds a status check that lets a job run after a need failed.
var runsPastFailure = regexp.MustCompile(`\b(always|cancelled|failure)\(\)`)

type cacheKeyWorkflowJob struct {
	If        string            `yaml:"if"`
	Uses      string            `yaml:"uses"`
	With      map[string]string `yaml:"with"`
	Container yaml.Node         `yaml:"container"`
	Steps     []struct {
		Uses string `yaml:"uses"`
	} `yaml:"steps"`
}

type cacheKeyWorkflow struct {
	On   yaml.Node                      `yaml:"on"`
	Jobs map[string]cacheKeyWorkflowJob `yaml:"jobs"`
}

// cacheKeyJob is a job that spells the frontend cache key, and what it does with the entry.
type cacheKeyJob struct {
	file, name, container, condition string
	inContainer, saves, restores     bool
}

func (j cacheKeyJob) label() string { return j.file + ": " + j.name }

func parseCacheKeyWorkflows(corpus map[string][]byte) (map[string]cacheKeyWorkflow, error) {
	workflows := make(map[string]cacheKeyWorkflow, len(corpus))
	for file, raw := range corpus {
		var wf cacheKeyWorkflow
		if err := unmarshalYAML(raw, &wf); err != nil {
			return nil, fmt.Errorf("parsing %s: %w", file, err)
		}
		workflows[file] = wf
	}
	return workflows, nil
}

func frontendCacheKeyJobs(workflows map[string]cacheKeyWorkflow) []cacheKeyJob {
	var jobs []cacheKeyJob
	for _, file := range slices.Sorted(maps.Keys(workflows)) {
		for _, name := range slices.Sorted(maps.Keys(workflows[file].Jobs)) {
			job := workflows[file].Jobs[name]
			found := cacheKeyJob{
				file: file, name: name, container: job.Container.Value,
				condition: job.If, inContainer: !job.Container.IsZero(),
			}
			spellsKey := false
			for _, step := range job.Steps {
				spellsKey = spellsKey || step.Uses == frontendCacheKeyAction
				found.saves = found.saves || strings.HasPrefix(step.Uses, "actions/cache/save@")
				found.restores = found.restores || strings.HasPrefix(step.Uses, "actions/cache/restore@")
			}
			if spellsKey {
				jobs = append(jobs, found)
			}
		}
	}
	return jobs
}

// cacheKeyPlaceFindings fails a census with no writer or no reader. It also
// fails a container other than the pinned CI image, and a split between places.
func cacheKeyPlaceFindings(workflows map[string]cacheKeyWorkflow) []string {
	jobs := frontendCacheKeyJobs(workflows)
	var findings []string
	if !slices.ContainsFunc(jobs, func(j cacheKeyJob) bool { return j.saves }) {
		findings = append(findings, "no job saves the frontend cache through "+frontendCacheKeyAction+"; this gate read no writer")
	}
	if !slices.ContainsFunc(jobs, func(j cacheKeyJob) bool { return j.restores }) {
		findings = append(findings, "no job restores the frontend cache through "+frontendCacheKeyAction+"; this gate read no reader")
	}
	var inContainer, onRunner []string
	for _, job := range jobs {
		switch {
		case !job.inContainer:
			onRunner = append(onRunner, job.label())
			continue
		case job.container == pinnedImageOutput:
			findings = append(findings, writerConditionFindings(job)...)
		case job.container == pinnedImageInput:
			findings = append(findings, laneCallerFindings(workflows, job)...)
		default:
			findings = append(findings, fmt.Sprintf("%s runs in container %q, not the pinned CI image; name it as the frontend lane does", job.label(), job.container))
		}
		inContainer = append(inContainer, job.label())
	}
	if len(inContainer) > 0 && len(onRunner) > 0 {
		findings = append(findings, fmt.Sprintf(
			"the frontend cache is written and read in two places, so ESLint's absolute paths never match: in a container %v, on the runner %v; give every one of these jobs the pinned CI image, or none",
			inContainer, onRunner))
	}
	slices.Sort(findings)
	return slices.Compact(findings)
}

// writerConditionFindings fails a writer that still runs when the image lookup
// failed: it would save on the runner the newest entry the image's readers restore.
func writerConditionFindings(job cacheKeyJob) []string {
	if !job.saves || !runsPastFailure.MatchString(job.condition) || strings.Contains(job.condition, ciImageSucceeded) {
		return nil
	}
	return []string{fmt.Sprintf("%s saves the frontend cache under if %q, which runs it on the runner after a failed ci-image; drop the status check or require %s",
		job.label(), job.condition, ciImageSucceeded)}
}

// laneCallerFindings follows a lane that takes the image as an input to every
// job that calls it, since the caller decides where the lane runs.
func laneCallerFindings(workflows map[string]cacheKeyWorkflow, job cacheKeyJob) []string {
	var findings []string
	on := workflows[job.file].On
	if mappingValue(mappingValue(mappingValue(&on, "workflow_call"), "inputs"), "ci-image") == nil {
		findings = append(findings, fmt.Sprintf("%s declares no workflow_call input ci-image, so %s is empty and its jobs run on the runner", job.file, pinnedImageInput))
	}
	callers := 0
	for _, file := range slices.Sorted(maps.Keys(workflows)) {
		for _, name := range slices.Sorted(maps.Keys(workflows[file].Jobs)) {
			caller := workflows[file].Jobs[name]
			if caller.Uses != localWorkflowUses+filepath.Base(job.file) {
				continue
			}
			callers++
			if got := caller.With["ci-image"]; got != pinnedImageOutput {
				findings = append(findings, fmt.Sprintf("%s: %s calls %s with ci-image %q, not %s, so the lane runs on the runner while the cache is written in the image",
					file, name, job.file, got, pinnedImageOutput))
			}
		}
	}
	if callers == 0 {
		findings = append(findings, fmt.Sprintf("no workflow calls %s, so nothing fills its ci-image input", job.file))
	}
	return findings
}

func TestFrontendCacheWriterAndReadersRunInOnePlace(t *testing.T) {
	t.Parallel()
	corpus := map[string][]byte{}
	for _, file := range workflowFiles(t) {
		raw, err := gatekit.ReadFile(file) // #nosec G304 -- a repo-relative workflow path from the glob
		if err != nil {
			t.Fatalf("reading %s: %v", file, err)
		}
		corpus[file] = raw
	}
	workflows, err := parseCacheKeyWorkflows(corpus)
	if err != nil {
		t.Fatal(err)
	}
	for _, finding := range cacheKeyPlaceFindings(workflows) {
		t.Error(finding)
	}
}

const plantedWarm = `jobs:
  warm:
    needs: [ci-image]
    if: github.ref == 'refs/heads/main'
    container: ${{ needs.ci-image.outputs.pinned-image }}
    steps:
      - uses: ./.github/actions/frontend-cache-key
      - uses: actions/cache/save@v6
  unrelated:
    steps:
      - uses: actions/cache/save@v6
`

const plantedLane = `on:
  workflow_call:
    inputs:
      ci-image:
        type: string
jobs:
  fe-quality:
    container: ${{ inputs.ci-image }}
    steps:
      - uses: ./.github/actions/frontend-cache-key
      - uses: actions/cache/restore@v6
`

const plantedCaller = `jobs:
  frontend:
    needs: [ci-image]
    uses: ./.github/workflows/lane.yml
    with:
      ci-image: ${{ needs.ci-image.outputs.pinned-image }}
`

func TestTheFrontendCacheGateFailsEveryWayTheTwoPlacesSplit(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, file, old, replacement string
		want                         []string
	}{
		{"both sides in the pinned image", "", "", "", nil},
		{"writer on the runner", "warm.yml", "    container: ${{ needs.ci-image.outputs.pinned-image }}\n", "", []string{"two places"}},
		{"writer in another image", "warm.yml", "${{ needs.ci-image.outputs.pinned-image }}", "node:24", []string{"not the pinned CI image"}},
		{"writer past a failed lookup", "warm.yml", "github.ref == 'refs/heads/main'", "${{ !cancelled() }}", []string{"after a failed ci-image"}},
		{"caller passes nothing", "caller.yml", "    with:\n      ci-image: ${{ needs.ci-image.outputs.pinned-image }}\n", "", []string{`ci-image ""`}},
		{"caller passes another value", "caller.yml", "needs.ci-image.outputs.pinned-image", "inputs.image", []string{`ci-image "${{ inputs.image }}"`}},
		{"lane with no caller", "caller.yml", "lane.yml", "other.yml", []string{"no workflow calls lane.yml"}},
		{"lane that is not reusable", "lane.yml", "workflow_call:\n    inputs:\n      ci-image:\n        type: string", "push", []string{"declares no workflow_call input"}},
	}
	for _, c := range cases {
		corpus := map[string]string{"warm.yml": plantedWarm, "lane.yml": plantedLane, "caller.yml": plantedCaller}
		if c.file != "" {
			if !strings.Contains(corpus[c.file], c.old) {
				t.Fatalf("%s: the planted %s holds no %q", c.name, c.file, c.old)
			}
			corpus[c.file] = strings.Replace(corpus[c.file], c.old, c.replacement, 1)
		}
		raw := map[string][]byte{}
		for file, text := range corpus {
			raw[file] = []byte(text)
		}
		workflows, err := parseCacheKeyWorkflows(raw)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		findings := cacheKeyPlaceFindings(workflows)
		if len(findings) != len(c.want) {
			t.Errorf("%s: findings %q, want %d", c.name, findings, len(c.want))
			continue
		}
		for _, want := range c.want {
			if !slices.ContainsFunc(findings, func(f string) bool { return strings.Contains(f, want) }) {
				t.Errorf("%s: findings %q, want one about %q", c.name, findings, want)
			}
		}
	}
	if findings := cacheKeyPlaceFindings(nil); len(findings) != 2 {
		t.Errorf("no workflow at all: findings %q, want a missing writer and a missing reader", findings)
	}
}
