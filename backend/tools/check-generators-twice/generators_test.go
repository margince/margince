// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"bytes"
	"log"
	"reflect"
	"strings"
	"testing"
)

const driftRecipe = `gen: vocab ## Regenerate
	$(GOWORK_ROOT) $(GO) run ./tools/gen-composition $(COMPOSITION_FLAGS)
	$(GOWORK_ROOT) $(GO) generate ./internal/contracts

perfdoc: ## Pages
	@$(GOWORK_ROOT) $(GO) run ./tools/gen-perfdoc

extdoc-gen: ## Not in drift
	$(GOWORK_ROOT) $(GO) run ./tools/gen-extdoc

drift: ## Fail on drift
	@../scripts/keep-unchanged-mtimes.sh save ../.tmp/drift-mtimes
	$(MAKE) gen perfdoc
	git diff --exit-code
`

func TestTheMakeGeneratorLeavesPerfdocToDrift(t *testing.T) {
	g, targets, err := makeGenerator(driftRecipe)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(g.Argv, []string{"make", "gen"}) || g.Dir != "backend" {
		t.Errorf("generator = %s %v, want make gen in backend", g.Dir, g.Argv)
	}
	if tools := recipeTools(driftRecipe, targets); !reflect.DeepEqual(tools, []string{"gen-composition", "gen-perfdoc"}) {
		t.Errorf("tools = %v, want the two the drift targets run", tools)
	}
}

func TestADriftRecipeWithoutAMakeLineFailsTheCensus(t *testing.T) {
	if _, _, err := makeGenerator("drift:\n\tgit diff --exit-code\n"); err == nil {
		t.Error("a drift recipe that regenerates nothing passed the census")
	}
}

func TestEachFrontendScriptRunsOnceEvenWhenAnotherCallsIt(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{frontendPackage: `{"scripts": {
		"gen:api": "openapi-typescript a.yaml -o a.ts && pnpm gen:events",
		"gen:events": "openapi-typescript b.yaml -o b.ts",
		"gen:copy": "node scripts/copy.mjs",
		"build": "vite build"
	}}`, "frontend/scripts/copy.mjs": "writeFileSync(\"src/copy_gen.json\", copy);\n"})
	got, err := frontendGenerators(root)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, g := range got {
		names = append(names, g.Name)
	}
	if want := []string{"pnpm run gen:api", "pnpm run gen:copy"}; !reflect.DeepEqual(names, want) {
		t.Errorf("frontend generators = %v, want %v", names, want)
	}
}

func TestAToolNamesAnOutputByAnyTrailingPartOfItsPath(t *testing.T) {
	named := map[string]string{"manifest.generated.json": "gen-composition", "frontend/src/stub.gen.ts": "gen-composition", "../docs/reference/benchmark.md": "gen-perfdoc"}
	for output, want := range map[string]bool{
		"extensions/eu/manifest.generated.json": true,
		"frontend/src/stub.gen.ts":              true,
		"other/src/stub.gen.ts":                 false,
		"docs/reference/benchmark.md":           true,
	} {
		if _, got := namedBy(output, named); got != want {
			t.Errorf("namedBy(%s) = %v, want %v", output, got, want)
		}
	}
}

func TestTheReportLeavesThePerfdocPageToTheDriftGate(t *testing.T) {
	var report bytes.Buffer
	details(plan{verified: map[string]string{"docs/reference/benchmark.md": "gen-perfdoc"}}, log.New(&report, "", 0))
	if got := report.String(); !strings.Contains(got, "not checked here, make drift checks it: docs/reference/benchmark.md") {
		t.Errorf("the report reads %q; it must say this run did not check the page", got)
	}
}

func TestOnlyTheOutputsASkippedScriptNamesGoUnchecked(t *testing.T) {
	skipped := []generator{{ScriptText: "openapi-typescript a.yaml -o src/api/schema.d.ts\n" +
		`join(root, "src/i18n/essential", locale + "_gen.json")` + "\n" +
		`join(root, "../backend/internal/modules/agents/previewcatalog_gen.json")`}}
	rest, owned := splitBySkipped([]string{
		"frontend/src/api/schema.d.ts", "frontend/src/i18n/essential/de_gen.json",
		"backend/internal/modules/agents/previewcatalog_gen.json", "backend/internal/compose/new_gen.go",
		"backend/internal/modules/agents/new_gen.go", "backend/internal/modules/agents/previewcatalog_gen.js",
	}, skipped)
	want := []string{"backend/internal/compose/new_gen.go", "backend/internal/modules/agents/new_gen.go",
		"backend/internal/modules/agents/previewcatalog_gen.js"}
	if !reflect.DeepEqual(rest, want) {
		t.Errorf("still required = %v, want %v", rest, want)
	}
	if len(owned) != 3 {
		t.Errorf("not checked = %v, want the three the script names", owned)
	}
}

// A frontend that did not run is reported, and where the frontend is required
// that report is a failure: a skipped gate must not read as a passing one.
func TestASkippedFrontendFailsOnlyWhereItIsRequired(t *testing.T) {
	t.Parallel()
	var printed strings.Builder
	out := log.New(&printed, "", 0)
	if err := reportNotChecked([]string{"frontend/src/api/schema.d.ts"}, false, out); err != nil {
		t.Fatalf("not required: err = %v, want a report and no error", err)
	}
	if !strings.Contains(printed.String(), "NOT CHECKED") {
		t.Errorf("not required: printed %q, want the NOT CHECKED report", printed.String())
	}
	if err := reportNotChecked([]string{"frontend/src/api/schema.d.ts"}, true, out); err == nil {
		t.Error("required: a skipped frontend passed")
	}
	if err := reportNotChecked(nil, true, out); err != nil {
		t.Errorf("required, nothing skipped: err = %v, want none", err)
	}
}
