// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package gates

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// formCase is a read form planted for the census: it reads read, or refuses with
// refused, and either holds when both are set. exact is all its sinks may read.
type formCase struct {
	form           int
	name           string
	reader, source string
	others         map[string]string
	read, refused  string
	exact          []string
	// net holds exact to every read, the literal net's included.
	net bool
	// disk holds tracked files the census reads but does not parse as scripts.
	disk map[string]string
}

func formTree() repoTree {
	return newRepoTree(plantedFormFiles())
}

func plantedFormFiles() []string {
	return append(plantedFiles(),
		"VERSION",
		"backend/go.sum",
		"backend/go.mod",
		"backend/tools/gen-composition/main.go",
		"docs/theme.css",
		"docs/_theme.scss",
		"e2e/y.ts",
		"frontend/e2e/x.ts",
		"frontend/src/testing/barrel.ts",
		"scripts/late.mjs",
		"scripts/tool",
		"frontend/vite.config.ts",
	)
}

const pathsModule = `export const repoRoot = join(import.meta.dirname, "..", "..", "..");`

func checkForm(t *testing.T, c formCase, reads []string, refused []error) {
	t.Helper()
	label := fmt.Sprintf("form %d, %s", c.form, c.name)
	var refusal error
	for _, err := range refused {
		if c.refused != "" && strings.Contains(err.Error(), c.refused) {
			refusal = err
		}
	}
	switch {
	case refusal != nil && c.reader != "" && !strings.Contains(refusal.Error(), c.reader):
		t.Errorf("%s: the refusal %q does not name the reader %s", label, refusal, c.reader)
	case refusal != nil:
	case c.read == "" && c.exact == nil:
		t.Errorf("%s: the census passed %s with reads %v and refusals %v, want a refusal naming %q", label, c.reader, reads, refused, c.refused)
	case len(refused) > 0:
		t.Errorf("%s: the census refused %s: %v", label, c.reader, refused)
	case c.exact != nil && !slices.Equal(sortedUnique(reads), c.exact):
		t.Errorf("%s: the census read %v from %s, want exactly %v", label, sortedUnique(reads), c.reader, c.exact)
	case c.read != "" && !slices.Contains(reads, c.read):
		t.Errorf("%s: the census read %v from %s, want %s among them", label, reads, c.reader, c.read)
	}
}

func readPlanted(c formCase) ([]string, []error) {
	sources := map[string]string{"frontend/census/tree.ts": plantedCensusTree}
	if readerKindOf(c.reader, c.source) == scriptReader {
		sources[c.reader] = c.source
	}
	for file, source := range c.others {
		sources[file] = source
	}
	files := plantedFormFiles()
	for file := range c.disk {
		files = append(files, file)
	}
	for file := range c.others {
		files = append(files, file)
	}
	ts, err := newTSReader(newRepoTree(files), sources, plantedDisk(c.disk))
	if err != nil {
		return nil, []error{err}
	}
	if c.exact != nil && !c.net {
		return sinkReadsOf(ts, c.reader, c.source)
	}
	return readsOf(ts, c.reader, c.source)
}

const copyMD = "docs/reference/copy.md"

func wrapperForms() []formCase {
	const test = "frontend/src/a/r.test.ts"
	const script = "frontend/scripts/r.ts"
	return []formCase{
		{form: 14, name: "a read inside a template substitution", reader: script,
			source: "const page = `${readFileSync(\"../docs/reference/copy.md\", \"utf8\")}`;", refused: "inside a template substitution"},
		{form: 15, name: "pathToFileURL", reader: test,
			source: `readFileSync(pathToFileURL(join(import.meta.dirname, "../../../docs/reference/copy.md")));`, read: copyMD},
		{form: 15, name: "a URL turned back into a string", reader: test,
			source: `readFileSync(new URL("../../../docs/reference/copy.md", import.meta.url).toString());`, read: copyMD},
		{form: 15, name: "String of a URL", reader: test,
			source: "const url = new URL(\"../../../docs/reference/copy.md\", import.meta.url);\nreadFileSync(String(url));", read: copyMD},
		{form: 16, name: "require.resolve", reader: test,
			source: `const page = require.resolve("../../../docs/reference/copy.md");`, read: copyMD},
		{form: 16, name: "import.meta.resolve", reader: test,
			source: `import.meta.resolve("../../../docs/reference/copy.md");`, read: copyMD},
		{form: 17, name: "openSync", reader: script,
			source: "import { openSync } from \"node:fs\";\nopenSync(\"../docs/reference/copy.md\", \"r\");", read: copyMD},
		{form: 17, name: "accessSync", reader: script,
			source: "import { accessSync } from \"node:fs\";\naccessSync(\"../docs/reference/copy.md\");", read: copyMD},
		{form: 17, name: "realpathSync", reader: script,
			source: "import { realpathSync as real } from \"node:fs\";\nreal(\"../docs/reference/copy.md\");", read: copyMD},
		{form: 17, name: "fs.watch", reader: script,
			source: "import fs from \"node:fs\";\nfs.watch(\"../docs/handbook\");", read: "docs/handbook"},
		{form: 17, name: "stat from fs/promises", reader: script,
			source: "import { stat } from \"node:fs/promises\";\nawait stat(\"../docs/reference/copy.md\");", read: copyMD},
		{form: 17, name: "a write is no read", reader: script,
			source: "import { writeFileSync } from \"node:fs\";\nwriteFileSync(\"../docs/reference/copy.md\", text);", exact: []string{}},
	}
}

func locationForms() []formCase {
	const test = "frontend/src/a/r.test.ts"
	const script = "frontend/scripts/r.ts"
	return []formCase{
		{form: 18, name: "process.cwd()", reader: script,
			source: `readFileSync(join(process.cwd(), "../docs/reference/copy.md"));`, read: copyMD},
		{form: 19, name: "process.chdir", reader: script,
			source: "process.chdir(\"..\");\nreadFileSync(\"docs/reference/copy.md\");", refused: "change of the working directory"},
		{form: 20, name: "an environment variable", reader: script,
			source: `readFileSync(join(process.env.REPO_ROOT, "docs/reference/copy.md"));`, refused: "no caller runs"},
		{form: 20, name: "a command from the environment, run in a directory", reader: script,
			source: spawnImport + rootFromScripts + `execSync(process.env.CMD, { cwd: repoRoot });`, refused: "no caller runs"},
		{form: 21, name: "a repeat count computed at run time", reader: test,
			source: `readFileSync(join(import.meta.dirname, "../".repeat(depth), "docs/reference/copy.md"));`, refused: "computed at run time"},
		{form: 21, name: "a literal repeat count", reader: test,
			source: `readFileSync(join(import.meta.dirname, "../".repeat(3), "docs/reference/copy.md"));`, read: copyMD},
		{form: 21, name: "Array(depth).fill", reader: test,
			source: `readFileSync(join(import.meta.dirname, ...Array(depth).fill(".."), "docs/reference/copy.md"));`, refused: "computed at run time"},
		{form: 45, name: "an empty segment in a join", reader: script,
			source: rootFromScripts + `readFileSync(join(repoRoot, "", "docs/reference/copy.md"));`, read: copyMD},
		{form: 38, name: "an initialiser with no semicolon", reader: test,
			source: "const here = dirname(fileURLToPath(import.meta.url))\nreadFileSync(join(here, \"../../../docs/reference/copy.md\"))\n", read: copyMD},
		{form: 39, name: "an alias chain longer than the depth bound", reader: test,
			source: aliasChain(12, `join(import.meta.dirname, "../../../docs/reference/copy.md")`) + "readFileSync(p0);", read: copyMD},
		{form: 48, name: "a constraint holding a quoted >", reader: "frontend/src/a/r.test.tsx",
			source:  "const pick = <T extends \"a>b\">(value: T) => value;\nreadFileSync(join(import.meta.dirname, \"../../../docs/reference/copy.md\"));",
			refused: "JSX element <T> never closes"},
	}
}

func aliasChain(length int, value string) string {
	var chain strings.Builder
	for i := range length - 1 {
		fmt.Fprintf(&chain, "const p%d = p%d;\n", i, i+1)
	}
	fmt.Fprintf(&chain, "const p%d = %s;\n", length-1, value)
	return chain.String()
}

func bindingForms() []formCase {
	const test = "frontend/src/a/r.test.ts"
	const script = "frontend/scripts/r.ts"
	return []formCase{
		{form: 22, name: "a property of a local object", reader: test,
			source: "const paths = { docs: join(import.meta.dirname, \"../../../docs/reference/copy.md\") };\nreadFileSync(paths.docs);", read: copyMD},
		{form: 23, name: "an object destructured", reader: test,
			source: "const config = { root: join(import.meta.dirname, \"../../..\") };\nconst { root } = config;\nreadFileSync(join(root, \"docs/reference/copy.md\"));", read: copyMD},
		{form: 23, name: "a list destructured", reader: test,
			source: "const [dir] = [join(import.meta.dirname, \"../../../docs\")];\nreadFileSync(join(dir, \"reference/copy.md\"));", read: copyMD},
		{form: 24, name: "a reassigned let", reader: test,
			source: "let page = \"a.md\";\npage = join(import.meta.dirname, \"../../../docs/reference/copy.md\");\nreadFileSync(page);", read: copyMD},
		{form: 24, name: "a let built up with +=", reader: test,
			source: "let page = join(import.meta.dirname, \"../../..\");\npage += \"/docs/reference/copy.md\";\nreadFileSync(page);", refused: "built up across assignments"},
		{form: 25, name: "a default parameter", reader: test,
			source: "function load(dir = join(import.meta.dirname, \"../../../docs/reference\")) {\n  return readFileSync(join(dir, \"copy.md\"));\n}\nload();", read: copyMD},
		{form: 31, name: "a parameter bound in its own function only", reader: script,
			source: rootFromScripts + "[\"docs/handbook\"].map((dir) => dir.length);\nfunction walk(dir: string) {\n  return readdirSync(join(repoRoot, dir));\n}\nwalk(\"docs/reference\");",
			exact:  []string{"docs/reference"}},
		{form: 31, name: "a callback's parameter takes no other arrow's values", reader: script,
			source: rootFromScripts + "const roots = [\"docs/handbook\"].map((dir) => join(repoRoot, dir));\nplan((dir) => readdirSync(dir));",
			exact:  []string{}},
		{form: 32, name: "a root read beside a frontend/ path of the same name", reader: script,
			source: `readdirSync("e2e");`, read: "e2e"},
	}
}

func spawnForms() []formCase {
	const script = "frontend/scripts/r.ts"
	return []formCase{
		{form: 26, name: "a zx command", reader: script,
			source: "import { $ } from \"zx\";\nawait $`cat ../docs/reference/copy.md`;", refused: "tagged template"},
		{form: 27, name: "an execa template", reader: script,
			source: "import { execa } from \"execa\";\nawait execa`git ls-files docs/handbook`;", refused: "tagged template"},
		{form: 27, name: "execaCommand", reader: script,
			source: "import { execaCommand } from \"execa\";\nexecaCommand(\"cat ../docs/reference/copy.md\");", read: copyMD},
		{form: 28, name: "fork", reader: script,
			source: "import { fork } from \"node:child_process\";\nfork(\"../scripts/check.sh\");", read: "scripts/check.sh"},
		{form: 28, name: "a Worker", reader: script,
			source: `new Worker(new URL("../../scripts/check.sh", import.meta.url));`, read: "scripts/check.sh"},
		{form: 29, name: "an argument list built with push", reader: script,
			source: spawnImport + rootFromScripts + "const args: string[] = [];\nargs.push(\"docs/handbook\");\nexecFileSync(\"git\", [\"ls-files\", ...args], { cwd: repoRoot });",
			read:   "docs/handbook"},
		{form: 46, name: "a renamed child_process import", reader: script,
			source: "import { execFileSync as run } from \"node:child_process\";\n" + rootFromScripts + `run("cat", [join(repoRoot, "docs/reference/copy.md")]);`, read: copyMD},
		{form: 47, name: "a path handed to a command the census cannot spell, in a cwd", reader: script,
			source: spawnImport + "const frontendRoot = join(import.meta.dirname, \"..\");\nexecFileSync(process.execPath, [\"../docs/reference/copy.md\"], { cwd: frontendRoot });", read: copyMD},
	}
}

func moduleForms() []formCase {
	const test = "frontend/src/a/r.test.ts"
	const barrel = "frontend/src/testing/barrel.ts"
	return []formCase{
		{form: 36, name: "a name re-exported by name", reader: test,
			source: "import { repoRoot } from \"../testing/barrel\";\nreadFileSync(join(repoRoot, \"docs/reference/copy.md\"));",
			others: map[string]string{barrel: `export { repoRoot } from "./paths";`, "frontend/src/testing/paths.ts": pathsModule}, read: copyMD},
		{form: 36, name: "a name re-exported by export *", reader: test,
			source: "import { repoRoot } from \"../testing/barrel\";\nreadFileSync(join(repoRoot, \"docs/reference/copy.md\"));",
			others: map[string]string{barrel: `export * from "./paths";`, "frontend/src/testing/paths.ts": pathsModule}, read: copyMD},
		{form: 36, name: "a helper called through a barrel", reader: "frontend/src/testing/docs.ts",
			source: "export function readDoc(name: string) {\n  return readFileSync(join(import.meta.dirname, \"../../../docs/reference\", name));\n}",
			others: map[string]string{barrel: `export { readDoc } from "./docs";`, test: "import { readDoc } from \"../testing/barrel\";\nreadDoc(\"copy.md\");"}, read: copyMD},
		{form: 36, name: "a side-effect import of no module", reader: test,
			source: `import "./missing";`, refused: "names no tracked module"},
		{form: 36, name: "an export from no module", reader: test,
			source: `export {} from "./missing";`, refused: "names no tracked module"},
	}
}
