// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind parity H2

package gates

// A local `make check` leaves out the frontend lane when the change touches no
// path of ci.yml's `frontend` filter. scripts/ci-scope-touched.sh reads that
// filter with awk, so it must read the list the YAML holds, for every scope.

import (
	"maps"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

const scopeReader = "../scripts/ci-scope-touched.sh"

func TestTheLocalScopeReaderReadsEachFilterAsTheWorkflowDoes(t *testing.T) {
	t.Parallel()
	raw, err := gatekit.ReadFile(aggregateWorkflow) // #nosec G304 -- a fixed repo-relative path
	if err != nil {
		t.Fatalf("reading %s: %v", aggregateWorkflow, err)
	}
	var wf scopedWorkflow
	if err := unmarshalYAML(raw, &wf); err != nil {
		t.Fatalf("%s: %v", aggregateWorkflow, err)
	}
	filters := scopeFilters(t, wf)
	if _, ok := filters["frontend"]; !ok {
		t.Fatal("ci.yml declares no `frontend` scope, and a local check reads that one")
	}
	read := 0
	for _, scope := range slices.Sorted(maps.Keys(filters)) {
		globs, plain := plainGlobs(filters[scope])
		if !plain {
			continue
		}
		read++
		out, err := exec.Command("bash", scopeReader, "--list", scope).Output() // #nosec G204 -- a fixed script and a scope name from ci.yml
		if err != nil {
			t.Errorf("%s --list %s: %v", scopeReader, scope, err)
			continue
		}
		if got := strings.Fields(string(out)); !slices.Equal(got, globs) {
			t.Errorf("%s reads the %q filter as %v, and ci.yml lists %v", scopeReader, scope, got, globs)
		}
	}
	if read == 0 {
		t.Fatal("no filter of plain globs was compared, so this gate checked nothing")
	}
}

// plainGlobs is a scope's list when every entry is a glob; an alias decodes as
// a nested list, which the script refuses rather than expands.
func plainGlobs(items []any) ([]string, bool) {
	globs := make([]string, 0, len(items))
	for _, item := range items {
		glob, ok := item.(string)
		if !ok {
			return nil, false
		}
		globs = append(globs, glob)
	}
	return globs, true
}
