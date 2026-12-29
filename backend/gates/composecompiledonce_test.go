// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind prohibition H2

package gates

import (
	"errors"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// TestComposeIsRecompiledOnlyForItsOwnTests holds each build of the module to
// one copy of internal/compose with test files: its own. Say compose imports a
// package that compiles test files of its own package. Go then compiles compose
// again for that package's test binary, about 20 s of CPU each time.
func TestComposeIsRecompiledOnlyForItsOwnTests(t *testing.T) {
	t.Parallel()
	for _, tags := range []string{"", "integration"} {
		variants := composeTestVariants(t, tags)
		if !slices.Contains(variants, composeImportPath+".test") {
			t.Fatalf("go list -tags=%q shows no compose built for its own tests, so this census reads nothing", tags)
		}
		for _, binary := range variants {
			if binary == composeImportPath+".test" {
				continue
			}
			t.Errorf("go list -tags=%q recompiles compose for %s. Leave that package's in-package test files out of "+
				"this build (//go:build !integration on a unit test), or move them to its external _test package", tags, binary)
		}
	}
}

// composeTestVariants lists the test binaries go builds a recompiled compose for.
func composeTestVariants(t *testing.T, tags string) []string {
	t.Helper()
	out, err := exec.Command("go", "list", "-tags="+tags, "-test", "-deps", "-f", "{{.ImportPath}}", "./...").Output()
	if err != nil {
		stderr := ""
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			stderr = string(exit.Stderr)
		}
		t.Fatalf("go list -tags=%q -test -deps ./...: %v\n%s", tags, err, stderr)
	}
	var variants []string
	for line := range strings.Lines(string(out)) {
		binary, ok := strings.CutPrefix(strings.TrimSpace(line), composeImportPath+" [")
		if ok {
			variants = append(variants, strings.TrimSuffix(binary, "]"))
		}
	}
	slices.Sort(variants)
	return slices.Compact(variants)
}
