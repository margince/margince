// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package gates

import (
	"os"
	"path"
	"path/filepath"
	"testing"
)

func shellForms() []formCase {
	const shell = "frontend/scripts/r.sh"
	return []formCase{
		{form: 8, name: "a bare file name in a script", reader: shell, source: "cat VERSION\n", read: "VERSION"},
		{form: 11, name: "a cd inside a script", reader: shell,
			source: "cd ../backend && cat internal/a/cases.json\n", read: "backend/internal/a/cases.json"},
		{form: 11, name: "a cd the census cannot place", reader: shell,
			source: "cd \"$ELSEWHERE\" && cat docs/reference/copy.md\n", refused: "cannot follow"},
		{form: 12, name: "git ls-files in a script", reader: shell, source: "git ls-files '*.md'\n", read: copyMD},
		{form: 12, name: "git grep in a script", reader: shell, source: "git grep -l foo\n", read: "."},
		{form: 35, name: "the source of mv", reader: shell,
			source: "mv ../docs/reference/copy.md ../docs/handbook/\n", read: copyMD},
		{form: 37, name: "a shortened --target-directory", reader: shell,
			source: "cp --target ../docs/handbook ../docs/reference/copy.md\n", exact: []string{copyMD}},
		{form: 40, name: "a copy with its output redirected", reader: shell,
			source: "cp ../docs/reference/copy.md ../docs/handbook/a.md > log\n", exact: []string{copyMD}},
		{form: 13, name: "a config path from the root", reader: "frontend/openapi.json",
			source: `{"input": "backend/internal/a/cases.json"}`, read: "backend/internal/a/cases.json"},
		{form: 13, name: "a config path under ${configDir}", reader: "frontend/tsconfig.json",
			source: `{"extends": "${configDir}/../docs/reference/copy.md"}`, read: copyMD},
		{form: 30, name: "srcset", reader: "frontend/r.html",
			source: `<img srcset="../docs/handbook/a.md 1x, ../docs/reference/copy.md 2x">`, read: copyMD},
		{form: 30, name: "a CSS module's composes", reader: "frontend/src/a/r.module.css",
			source: `.a { composes: b from "../../../docs/reference/copy.md"; }`, read: copyMD},
		{form: 30, name: "a Sass @use", reader: "frontend/src/a/r.scss",
			source: `@use "../../../docs/theme";`, read: "docs/_theme.scss"},
	}
}

// makeForm is a read form planted in a Makefile: files are the planted
// Makefiles and their includes, and start the target the lane makes.
type makeForm struct {
	formCase
	files map[string]string
	start makeCall
}

func walkPlantedMake(t *testing.T, files map[string]string, start makeCall) recipeWalk {
	t.Helper()
	root := t.TempDir()
	planted := plantedFiles()
	for file, body := range files {
		if err := os.MkdirAll(filepath.Join(root, path.Dir(file)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, file), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		planted = append(planted, file)
	}
	tree := newRepoTree(append(planted, "VERSION", "backend/tools/gen-composition/main.go"))
	return laneRecipes(t, root, tree, []makeCall{start})
}

func makeForms() []makeForm {
	const sub = "check:\n\tcat ../docs/reference/copy.md\n"
	const lint = "lint:\n\tcat docs/reference/copy.md\n"
	root := makeCall{".", "lint"}
	return []makeForm{
		{formCase{form: 1, name: "make -f", refused: "names a makefile"},
			map[string]string{"Makefile": "lint:\n\t$(MAKE) -f tools.mk lint\n", "tools.mk": lint}, root},
		{formCase{form: 1, name: "make --file=", refused: "names a makefile"},
			map[string]string{"Makefile": "lint:\n\t$(MAKE) --file=tools.mk lint\n", "tools.mk": lint}, root},
		{formCase{form: 1, name: "make -kf", refused: "names a makefile"},
			map[string]string{"Makefile": "lint:\n\tmake -kf tools.mk lint\n", "tools.mk": lint}, root},
		{formCase{form: 2, name: "--directory=", read: copyMD},
			map[string]string{"Makefile": "lint:\n\t$(MAKE) --directory=sub check\n", "sub/Makefile": sub}, root},
		{formCase{form: 2, name: "-C with its directory attached", read: copyMD},
			map[string]string{"Makefile": "lint:\n\t$(MAKE) -Csub check\n", "sub/Makefile": sub}, root},
		{formCase{form: 2, name: "a shortened --directory", read: copyMD},
			map[string]string{"Makefile": "lint:\n\t$(MAKE) --dir sub check\n", "sub/Makefile": sub}, root},
		{formCase{form: 3, name: "a nested include", read: copyMD},
			map[string]string{"Makefile": "include mk/a.mk\n", "mk/a.mk": "include mk/b.mk\n", "mk/b.mk": lint}, root},
		{formCase{form: 4, name: "sinclude", read: copyMD}, map[string]string{"Makefile": "sinclude x.mk\n", "x.mk": lint}, root},
		{formCase{form: 5, name: "an include through a function", refused: "cannot spell out"},
			map[string]string{"Makefile": "include $(wildcard mk/*.mk)\n" + lint, "mk/a.mk": ""}, root},
		{formCase{form: 6, name: "GNUmakefile", read: copyMD}, map[string]string{"GNUmakefile": lint}, root},
		{formCase{form: 6, name: "makefile", read: copyMD}, map[string]string{"makefile": lint}, root},
		{formCase{form: 7, name: ".DEFAULT", read: copyMD},
			map[string]string{"Makefile": ".DEFAULT: ; $(MAKE) -C sub $@\n", "sub/Makefile": "lint:\n\tcat ../docs/reference/copy.md\n"}, root},
		{formCase{form: 7, name: "a match-anything rule", read: copyMD},
			map[string]string{"Makefile": "%:\n\t@$(MAKE) -s -C sub $@\n", "sub/Makefile": "lint:\n\tcat ../docs/reference/copy.md\n"}, root},
		{formCase{form: 7, name: "a target no rule makes", refused: "no rule the census reads"},
			map[string]string{"Makefile": "lint:\n\t$(MAKE) missing\n"}, root},
		{formCase{form: 8, name: "a bare file name in a recipe", read: "VERSION"}, map[string]string{"Makefile": "lint:\n\tcat VERSION\n"}, root},
		{formCase{form: 33, name: "a cd to a directory the tree does not hold", refused: "cannot see into"},
			map[string]string{"Makefile": "lint:\n\tcd build/never && pnpm install\n"}, root},
		{formCase{form: 33, name: "a cd to a generated directory", read: "backend/tools/gen-composition"},
			map[string]string{"Makefile": "lint:\n\tcd build/composition-frontend/workspace && pnpm install\n"}, root},
		{formCase{form: 41, name: "a comment after an include", read: copyMD},
			map[string]string{"Makefile": "include present.mk # shared rules\n", "present.mk": lint}, root},
	}
}

type workflowForm struct {
	formCase
	step laneStep
}

func workflowForms() []workflowForm {
	return []workflowForm{
		{formCase{form: 9, name: "a path an action is handed", read: "backend/internal/a/one.go"},
			laneStep{Uses: "actions/upload-artifact@v4", With: map[string]string{"path": "backend/internal/a/one.go"}}},
		{formCase{form: 9, name: "hashFiles", read: "backend/go.sum"},
			laneStep{Uses: "actions/cache@v4", With: map[string]string{"key": "go-${{ hashFiles('backend/go.sum') }}"}}},
		{formCase{form: 10, name: "a run: block in another language", refused: "which the census reads only as shell"},
			laneStep{Run: `open("../docs/reference/copy.md")`, Shell: "python"}},
		{formCase{form: 8, name: "a bare file name in a run: line", read: "VERSION"}, laneStep{Run: "cat VERSION", WorkingDirectory: "."}},
		{formCase{form: 12, name: "a listing in a run: line", read: copyMD}, laneStep{Run: "git ls-files '*.md' | wc -l", WorkingDirectory: "."}},
		{formCase{form: 34, name: "a command substitution", read: copyMD},
			laneStep{Run: "v=$(cat ../docs/reference/copy.md | tr -cd '0-9.')", WorkingDirectory: "frontend"}},
		{formCase{form: 34, name: "a subshell a substitution seemed to close", refused: "opens a subshell"},
			laneStep{Run: "( cd backend && v=$(go version)", WorkingDirectory: "."}},
		{formCase{form: 34, name: "a case pattern", read: copyMD},
			laneStep{Run: "case \"$x\" in\n  *=success) cat ../docs/reference/copy.md ;;\nesac", WorkingDirectory: "frontend"}},
	}
}

func drainPlanted(t *testing.T, disk map[string]string, seeds ...string) laneCensus {
	t.Helper()
	queue := laneQueue{tree: formTree(), open: plantedDisk(disk), sources: map[string]string{}}
	for _, seed := range seeds {
		queue.enqueue(t, seed)
	}
	scripts := map[string]string{}
	for file, source := range queue.sources {
		if readerKindOf(file, source) == scriptReader {
			scripts[file] = source
		}
	}
	census := laneCensus{byKind: map[readerKind]int{}}
	ts, err := newTSReader(formTree(), scripts, plantedDisk(disk))
	if err != nil {
		census.refused = append(census.refused, err)
	}
	queue.drain(t, ts, &census)
	return census
}

// queueForm is a reader the census meets only as another reader's read.
type queueForm struct {
	form         int
	name         string
	disk         map[string]string
	seeds        []string
	reader, read string
}

func queueForms() []queueForm {
	const seed = "frontend/scripts/r.ts"
	const helper = "frontend/src/testing/docs.ts"
	return []queueForm{
		{42, "a script with no ending", map[string]string{
			seed:           rootFromScripts + `readFileSync(join(repoRoot, "scripts/tool"));`,
			"scripts/tool": "#!/usr/bin/env bash\ncat docs/reference/copy.md\n",
		}, []string{seed}, "scripts/tool", copyMD},
		{42, "a stylesheet", map[string]string{
			seed:             rootFromScripts + `readFileSync(join(repoRoot, "docs/theme.css"));`,
			"docs/theme.css": `@import "./reference/copy.md";`,
		}, []string{seed}, "docs/theme.css", copyMD},
		{44, "a helper a later script calls", map[string]string{
			helper:             "export function readDoc(name: string) {\n  return readFileSync(join(import.meta.dirname, \"../../../docs/reference\", name));\n}",
			seed:               rootFromScripts + `readFileSync(join(repoRoot, "scripts/late.mjs"));`,
			"scripts/late.mjs": "import { readDoc } from \"../frontend/src/testing/docs.ts\";\nreadDoc(\"copy.md\");",
		}, []string{helper, seed}, helper, copyMD},
		{2, "a vite config's literal", map[string]string{
			"frontend/vite.config.ts": `export default { publicDir: "../docs/handbook" };`,
		}, []string{"frontend/vite.config.ts"}, "frontend/vite.config.ts", "docs/handbook"},
	}
}
