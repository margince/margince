// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind falsification H2

//go:build !integration

package gates

// Forms whose read turns on where or when it runs. That is the directory a
// command or a script runs from, or the order a Makefile or a list sets values.

import (
	"slices"
	"strings"
	"testing"
)

func placementForms() []formCase {
	const test = "frontend/src/a/r.test.ts"
	const script = "frontend/scripts/shards.mjs"
	const reads = "import { readFileSync } from \"node:fs\";\nreadFileSync(process.argv[2]);\n"
	const page = "join(import.meta.dirname, \"../../../docs/reference/copy.md\")"
	const runs = "jobs:\n  a:\n    steps:\n      - run: node frontend/scripts/shards.mjs VERSION\n"
	return []formCase{
		{name: "a destructured parameter of a function", reader: test, exact: []string{copyMD},
			source: "function load({ page }) {\n  return readFileSync(page);\n}\nload({ page: " + page + " });"},
		{name: "a destructured parameter of an arrow", reader: test, exact: []string{copyMD},
			source: "const load = (unused, { page }) => readFileSync(page);\nload(0, { page: " + page + " });"},
		{name: "a template segment with no text before its substitution", reader: test, exact: []string{copyMD},
			source: "const up = \"../../..\";\nreadFileSync(join(import.meta.dirname, `${up}`, \"docs\", \"reference\", \"copy.md\"));"},
		{name: "a spread the census cannot list, before another argument", reader: "frontend/scripts/r.ts", refused: "a spread the census cannot list",
			source: spawnImport + rootFromScripts + "execFileSync(\"cat\", [...flags(), join(repoRoot, \"docs/reference/copy.md\")]);"},
		{name: "a spread the census cannot list, as the last argument", reader: "frontend/scripts/r.ts", exact: []string{copyMD},
			source: spawnImport + rootFromScripts + "execFileSync(\"cat\", [join(repoRoot, \"docs/reference/copy.md\"), ...flags()]);"},
		{name: "a list a push changes after the read", reader: test, refused: "changes after the read",
			source: "const parts = [\"..\", \"..\", \"..\", \"docs\"];\nreaddirSync(join(import.meta.dirname, ...parts));\nparts.push(\"reference\");"},
		{name: "a script a caller runs after a cd, beside one it places", reader: script, source: reads, refused: "does not place",
			disk: map[string]string{".github/workflows/w.yml": runs + "      - run: cd frontend && node scripts/shards.mjs ../docs/reference/copy.md\n"}},
		{name: "a script a caller runs from a step's directory", reader: script, source: reads, refused: "does not place",
			disk: map[string]string{".github/workflows/w.yml": runs + "      - run: node scripts/shards.mjs ../docs/reference/copy.md\n        working-directory: frontend\n"}},
		{name: "a spawned script anchored only by its cwd, beside a caller it places", reader: script, source: reads, refused: "does not place",
			disk: map[string]string{".github/workflows/w.yml": runs},
			others: map[string]string{"frontend/scripts/parent.mjs": spawnImport + rootFromScripts +
				"execFileSync(\"node\", [\"frontend/scripts/shards.mjs\", \"docs/reference/copy.md\"], { cwd: repoRoot });"}},
	}
}

func evaluationOrderMakeForms() []makeForm {
	root := makeCall{".", "lint"}
	const recipe = "lint:\n\ttrue\n"
	return []makeForm{
		{formCase{name: "a := that a later assignment of its name does not reach", exact: []string{"Makefile", copyMD}},
			map[string]string{"Makefile": "D := docs/reference/copy.md\nX := $(shell cat $(D))\nD := VERSION\n" + recipe}, root},
		{formCase{name: "a $(file <) line that a later assignment does not reach", exact: []string{"Makefile", copyMD}},
			map[string]string{"Makefile": "D := docs/reference/copy.md\n$(file <$(D))\nD := VERSION\n" + recipe}, root},
		{formCase{name: "a name a later line sets is empty where a := expands it", exact: []string{"Makefile", "VERSION"}},
			map[string]string{"Makefile": "X := $(shell cat VERSION$(LATER))\nLATER := .md\n" + recipe}, root},
		{formCase{name: "a $(shell) that runs after its own cd", exact: []string{"Makefile", copyMD}},
			map[string]string{"Makefile": "X := $(shell cd docs && cat reference/copy.md)\n" + recipe}, root},
		{formCase{name: "a make a $(shell) runs", refused: "runs make inside $(shell)"},
			map[string]string{"Makefile": "X := $(shell $(MAKE) -C backend lint)\n" + recipe}, root},
	}
}

func conditionalShellForms() []workflowForm {
	return []workflowForm{
		{formCase{name: "a substitution after a cd runs where the cd left", read: "backend/internal/a/cases.json"},
			laneStep{Run: "cd backend && v=$(cat internal/a/cases.json)", WorkingDirectory: "."}},
		{formCase{name: "a cd inside a substitution holds only there", exact: []string{"backend/internal/a/cases.json", "docs/handbook/a.md"}},
			laneStep{Run: "v=$(cd backend && cat internal/a/cases.json) && cat docs/handbook/a.md", WorkingDirectory: "."}},
		{formCase{name: "a cd after &&", refused: "cannot tell whether"},
			laneStep{Run: "false && cd backend; cat internal/a/cases.json", WorkingDirectory: "."}},
		{formCase{name: "a cd after ||", refused: "cannot tell whether"},
			laneStep{Run: "test -d x || cd backend\ncat internal/a/cases.json", WorkingDirectory: "."}},
		{formCase{name: "a cd in a branch", refused: "cannot tell whether"},
			laneStep{Run: "if test -d backend; then cd backend; fi\ncat internal/a/cases.json", WorkingDirectory: "."}},
		{formCase{name: "a cd that opens a subshell after &&", exact: []string{"backend/internal/a/cases.json"}},
			laneStep{Run: "true && (cd backend && cat internal/a/cases.json)", WorkingDirectory: "."}},
	}
}

func TestACommandSubstitutionRunsTheMakeItHolds(t *testing.T) {
	t.Parallel()
	var jobs laneJobs
	jobs.walkSteps(t, formTree(), "job probe", []laneStep{{Run: "cd frontend && v=$(make -C ../backend lint)", WorkingDirectory: "."}}, ".")
	if len(jobs.refused) > 0 || !slices.Equal(jobs.makes, []makeCall{{"backend", "lint"}}) {
		t.Errorf("a make in a substitution made %v and refused %v, want backend lint", jobs.makes, jobs.refused)
	}
}

func TestALocalActionIsWalkedWithItsCallersInputs(t *testing.T) {
	t.Parallel()
	const forwarding = "inputs:\n  page: {}\nruns:\n  using: composite\n  steps:\n" +
		"    - uses: actions/upload-artifact@v4\n      with:\n        path: ${{ inputs.page }}\n"
	var action laneAction
	if err := unmarshalYAML([]byte(forwarding), &action); err != nil {
		t.Fatal(err)
	}
	var jobs laneJobs
	jobs.walkAction(t, formTree(), "job probe", ".github/actions/a/action.yml", action, map[string]string{"page": copyMD})
	if len(jobs.refused) > 0 || !slices.Contains(jobs.reads, laneRead{"job probe", copyMD}) {
		t.Errorf("an input a composite action forwards to an inner step read %v and refused %v, want %s", jobs.reads, jobs.refused, copyMD)
	}
	if err := unmarshalYAML([]byte("runs:\n  using: node24\n  main: index.cjs\n"), &action); err != nil {
		t.Fatal(err)
	}
	jobs = laneJobs{}
	jobs.walkAction(t, formTree(), "job probe", ".github/actions/a/action.yml", action, nil)
	if len(jobs.refused) != 1 || !strings.Contains(jobs.refused[0].Error(), "node24") {
		t.Errorf("a JavaScript action was refused %v, want one refusal naming node24", jobs.refused)
	}
}
