// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind census H3

package gates

// Every actions/setup-go step turns its own cache off.
//
// setup-go saves the module and build caches as one entry, from the first job
// to miss. After a compile that entry is gigabytes no job reads, because
// go-build-cache and go-module-cache own both directories. The repository has
// 10 GB of cache, so it evicts the integration build cache, read once per run.

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

// setupGoSteps is the shape this gate needs: each step's action and inputs,
// in a workflow job or a composite action.
type setupGoSteps struct {
	Jobs map[string]struct {
		Steps []setupGoStep `yaml:"steps"`
	} `yaml:"jobs"`
	Runs struct {
		Steps []setupGoStep `yaml:"steps"`
	} `yaml:"runs"`
}

type setupGoStep struct {
	Uses string            `yaml:"uses"`
	With map[string]string `yaml:"with"`
}

func TestEverySetupGoStepLeavesTheCacheToTheRepositoryActions(t *testing.T) {
	t.Parallel()
	actions, err := gatekit.Glob(filepath.Join(actionDir, "*", "action.yml"))
	if err != nil {
		t.Fatalf("listing composite actions: %v", err)
	}
	seen := 0
	for _, path := range append(workflowFiles(t), actions...) {
		raw, err := gatekit.ReadFile(path) // #nosec G304 -- a repo-relative path from the globs above
		if err != nil {
			t.Fatalf("reading %s: %v", path, err)
		}
		var doc setupGoSteps
		if err := unmarshalYAML(raw, &doc); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		steps := doc.Runs.Steps
		for _, job := range doc.Jobs {
			steps = append(steps, job.Steps...)
		}
		for _, step := range steps {
			if !strings.HasPrefix(step.Uses, goToolchainAction) {
				continue
			}
			seen++
			if step.With["cache"] != "false" {
				t.Errorf("%s: a setup-go step without `cache: false` saves the build cache a second time, "+
					"and that entry evicts the integration build cache; set `cache: false` and restore "+
					"modules with ./.github/actions/go-module-cache", filepath.Base(path))
			}
		}
	}
	if seen == 0 {
		t.Fatal("no actions/setup-go step found; a gate reading none would pass on any tree")
	}
}
