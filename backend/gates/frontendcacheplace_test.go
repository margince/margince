// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind parity H2

package gates

// The frontend cache's writer and its readers all run in a container, or all on the runner.
//
// ESLint keys each entry of the compiler lint's cache by the file's absolute
// path. A job in the CI image checks out at another path than a bare runner.
// A writer in the other place saves an entry no reader hits, and the lint runs
// cold with every check green. A container must be the pinned CI image, so
// both sides check out at the image's path.

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

const frontendCacheKeyAction = "./.github/actions/frontend-cache-key"

// ciImageContainer is how a job names the pinned CI image: from its own
// workflow's ci-image job, or from its caller's ci-image input.
var ciImageContainer = regexp.MustCompile(`^\$\{\{ (needs\.ci-image\.outputs\.pinned-image|inputs\.ci-image) \}\}$`)

type cacheKeyWorkflow struct {
	Jobs map[string]struct {
		Container yaml.Node `yaml:"container"`
		Steps     []struct {
			Uses string `yaml:"uses"`
		} `yaml:"steps"`
	} `yaml:"jobs"`
}

// cacheKeyJob is a job that spells the frontend cache key, and what it does with the entry.
type cacheKeyJob struct {
	name        string
	inContainer bool
	container   string
	saves       bool
	restores    bool
}

func frontendCacheKeyJobs(file string, raw []byte) ([]cacheKeyJob, error) {
	var wf cacheKeyWorkflow
	if err := unmarshalYAML(raw, &wf); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", file, err)
	}
	var jobs []cacheKeyJob
	for name, job := range wf.Jobs {
		found := cacheKeyJob{name: file + ": " + name, inContainer: !job.Container.IsZero(), container: job.Container.Value}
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
	return jobs, nil
}

// cacheKeyPlaceFindings fails a census with no writer or no reader. It also
// fails a split: some of the jobs in a container, some on the runner.
func cacheKeyPlaceFindings(jobs []cacheKeyJob) []string {
	var findings []string
	if !slices.ContainsFunc(jobs, func(j cacheKeyJob) bool { return j.saves }) {
		findings = append(findings, "no job saves the frontend cache through "+frontendCacheKeyAction+"; this gate read no writer")
	}
	if !slices.ContainsFunc(jobs, func(j cacheKeyJob) bool { return j.restores }) {
		findings = append(findings, "no job restores the frontend cache through "+frontendCacheKeyAction+"; this gate read no reader")
	}
	var inContainer, onRunner []string
	for _, job := range jobs {
		if job.inContainer && !ciImageContainer.MatchString(job.container) {
			findings = append(findings, fmt.Sprintf("%s runs in container %q, not the pinned CI image; name it as the frontend lane does", job.name, job.container))
		}
		if job.inContainer {
			inContainer = append(inContainer, job.name)
		} else {
			onRunner = append(onRunner, job.name)
		}
	}
	if len(inContainer) > 0 && len(onRunner) > 0 {
		slices.Sort(inContainer)
		slices.Sort(onRunner)
		findings = append(findings, fmt.Sprintf(
			"the frontend cache is written and read in two places, so ESLint's absolute paths never match: in a container %v, on the runner %v; give every one of these jobs the container expression the frontend lane uses, or none",
			inContainer, onRunner))
	}
	return findings
}

func TestFrontendCacheWriterAndReadersRunInOnePlace(t *testing.T) {
	t.Parallel()
	var jobs []cacheKeyJob
	for _, file := range workflowFiles(t) {
		raw, err := gatekit.ReadFile(file) // #nosec G304 -- a repo-relative workflow path from the glob
		if err != nil {
			t.Fatalf("reading %s: %v", file, err)
		}
		found, err := frontendCacheKeyJobs(file, raw)
		if err != nil {
			t.Fatal(err)
		}
		jobs = append(jobs, found...)
	}
	for _, finding := range cacheKeyPlaceFindings(jobs) {
		t.Error(finding)
	}
}

func TestAWriterOnTheRunnerAndAReaderInTheImageIsASplit(t *testing.T) {
	t.Parallel()
	const reader = `
  lane:
    container: ${{ inputs.ci-image }}
    steps:
      - uses: ./.github/actions/frontend-cache-key
      - uses: actions/cache/restore@v6
  unrelated:
    steps:
      - uses: actions/cache/save@v6
`
	cases := []struct {
		name      string
		container string
		want      []string
	}{
		{"writer on the runner", "", []string{"two places"}},
		{"writer in the pinned image", "    container: ${{ needs.ci-image.outputs.pinned-image }}\n", nil},
		{"writer in another image", "    container: node:24\n", []string{"not the pinned CI image"}},
	}
	for _, c := range cases {
		workflow := "jobs:\n  warm:\n" + c.container + "    steps:\n" +
			"      - uses: ./.github/actions/frontend-cache-key\n      - uses: actions/cache/save@v6" + reader
		jobs, err := frontendCacheKeyJobs("planted.yml", []byte(workflow))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		findings := cacheKeyPlaceFindings(jobs)
		if len(findings) != len(c.want) {
			t.Errorf("%s: findings %q, want %d", c.name, findings, len(c.want))
			continue
		}
		for i, want := range c.want {
			if !strings.Contains(findings[i], want) {
				t.Errorf("%s: finding %q, want one about %q", c.name, findings[i], want)
			}
		}
	}
	if findings := cacheKeyPlaceFindings(nil); len(findings) != 2 {
		t.Errorf("no job at all: findings %q, want a missing writer and a missing reader", findings)
	}
}
