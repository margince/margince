// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind census H3

package gates

// Every save of the Go build cache runs on the default branch only.
//
// A branch reads its own entries and then the default branch's, so a pull
// request into develop restores main's entry. A develop copy is one more
// entry of over a gigabyte under the 10 GB limit, and it evicts the
// integration build cache.

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

const (
	cacheSaveAction  = "actions/cache/save@"
	goBuildCachePath = "~/.cache/go-build"
	defaultBranchRef = "github.ref == format('refs/heads/{0}', github.event.repository.default_branch)"
)

type buildCacheSaves struct {
	Jobs map[string]struct {
		If    string `yaml:"if"`
		Steps []struct {
			Name string            `yaml:"name"`
			Uses string            `yaml:"uses"`
			If   string            `yaml:"if"`
			With map[string]string `yaml:"with"`
		} `yaml:"steps"`
	} `yaml:"jobs"`
}

// onDefaultBranchOnly holds for a condition that names the default branch
// and no other.
func onDefaultBranchOnly(condition string) bool {
	return strings.Contains(condition, defaultBranchRef) && !strings.Contains(condition, "refs/heads/develop")
}

func TestEveryGoBuildCacheSaveRunsOnTheDefaultBranchOnly(t *testing.T) {
	t.Parallel()
	seen := 0
	for _, path := range workflowFiles(t) {
		raw, err := gatekit.ReadFile(path) // #nosec G304 -- a repo-relative path from workflowFiles
		if err != nil {
			t.Fatalf("reading %s: %v", path, err)
		}
		var doc buildCacheSaves
		if err := unmarshalYAML(raw, &doc); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		for jobName, job := range doc.Jobs {
			for _, step := range job.Steps {
				if !strings.HasPrefix(step.Uses, cacheSaveAction) || step.With["path"] != goBuildCachePath {
					continue
				}
				seen++
				if !onDefaultBranchOnly(step.If) && !onDefaultBranchOnly(job.If) {
					t.Errorf("%s: job %s, step %q saves the Go build cache off the default branch; "+
						"add `%s` to its `if:`, since other branches read main's entry",
						filepath.Base(path), jobName, step.Name, defaultBranchRef)
				}
			}
		}
	}
	if seen == 0 {
		t.Fatal("no save of the Go build cache found; a gate reading none would pass on any tree")
	}
}
