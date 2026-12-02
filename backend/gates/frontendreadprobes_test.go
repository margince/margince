// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package gates

import (
	"strconv"
	"strings"
)

// probeForms are readers whose read reaches no sink the census knows. The
// literal net or a plain-text reader reads each one.
func probeForms() []formCase {
	const script = "frontend/scripts/r.ts"
	const config = "frontend/vite.config.ts"
	return []formCase{
		{name: "a sink passed through promisify", reader: script, exact: []string{copyMD},
			source: "import { readFile } from \"node:fs\";\nimport { promisify } from \"node:util\";\n" + rootFromScripts +
				"const read = promisify(readFile);\nconst parts = [\"docs\", \"reference\", \"copy.md\"];\nawait read(join(repoRoot, ...parts));"},
		{name: "a sink held in a constant", reader: script, exact: []string{copyMD},
			source: rootFromScripts + "const read = readFileSync;\nconst parts = [\"docs\", \"reference\", \"copy.md\"];\nread(join(repoRoot, ...parts));"},
		{name: "a sink destructured from require", reader: script, exact: []string{copyMD},
			source: "const { readFileSync: read } = require(\"node:fs\");\n" + rootFromScripts +
				"const parts = [\"docs\", \"reference\", \"copy.md\"];\nread(join(repoRoot, ...parts));"},
		{name: "a sink destructured from an await import", reader: script, exact: []string{copyMD},
			source: "const { readFileSync: read } = await import(\"node:fs\");\n" + rootFromScripts +
				"const parts = [\"docs\", \"reference\", \"copy.md\"];\nread(join(repoRoot, ...parts));"},
		{name: "a sink taken from a list", reader: script, read: copyMD,
			source: `[readFileSync][0]("../docs/reference/copy.md");`},
		{name: "sh -c in argv", reader: script, read: copyMD,
			source: spawnImport + `spawn("sh", ["-c", "cat ../docs/reference/copy.md"]);`},
		{name: "bash -c in argv", reader: script, read: copyMD,
			source: spawnImport + `execFileSync("bash", ["-c", "wc -l ../docs/reference/copy.md"]);`},
		{name: "node -e in argv", reader: script, read: copyMD,
			source: spawnImport + `spawnSync("node", ["-e", "require('fs').readFileSync('../docs/reference/copy.md')"]);`},
		{name: "a substitution in an execSync command", reader: script, read: copyMD,
			source: spawnImport + `execSync("echo $(cat ../docs/reference/copy.md)");`},
		{name: "a glob's cwd", reader: script, read: "docs/reference",
			source: `globSync("*.md", { cwd: "../docs/reference" });`},
		{name: "fg.stream's cwd", reader: script, read: "docs/reference",
			source: `fg.stream("*.md", { cwd: "../docs/reference" });`},
		{name: "a vite publicDir", reader: config, read: "docs/handbook",
			source: `export default { publicDir: "../docs/handbook" };`},
		{name: "a vite alias", reader: config, read: "docs/reference",
			source: `export default { resolve: { alias: { "@docs": "../docs/reference" } } };`},
		{name: "a vite server.fs.allow", reader: config, read: "docs/handbook",
			source: `export default { server: { fs: { allow: ["../docs/handbook"] } } };`},
		{name: "a vitest include outside frontend/", reader: config, read: "docs/reference",
			source: `export default { test: { include: ["../docs/reference/*.md"] } };`},
		{name: "a path literal no call reads", reader: "frontend/src/a/r.ts", read: copyMD,
			source: `const page = "../../../docs/reference/copy.md";`},
		{name: "x=$(<file) in a script", reader: "frontend/scripts/r.sh", read: copyMD,
			source: "x=$(<../docs/reference/copy.md)\n"},
		{name: "a heredoc fed to node", reader: "frontend/scripts/r.sh", read: copyMD,
			source: "node <<'EOF'\nrequire(\"fs\").readFileSync(\"../docs/reference/copy.md\");\nEOF\n"},
	}
}

// plainTextForms are files of a kind no dedicated reader reads. A program
// among them is refused as well as read.
func plainTextForms() []formCase {
	return []formCase{
		{name: "an extensionless python script", reader: "frontend/scripts/tool",
			source: "#!/usr/bin/env python3\nopen('../docs/reference/copy.md').read()\n", read: copyMD, refused: "cannot parse"},
		{name: "an awk program", reader: "frontend/scripts/lib/r.awk",
			source: "BEGIN { while ((getline line < \"../docs/reference/copy.md\") > 0) n++ }\n", read: copyMD, refused: "cannot parse"},
		{name: "a TOML file", reader: "frontend/r.toml", source: "[tool]\npath = \"../docs/reference/copy.md\"\n", read: copyMD},
		{name: "a JSONC file", reader: "frontend/r.jsonc", source: "// a comment\n{\"page\": \"../docs/reference/copy.md\"}\n", read: copyMD},
		{name: "a .env file", reader: "frontend/.env", source: "DOCS=../docs/handbook\n", read: "docs/handbook"},
		{name: "an .npmrc file", reader: "frontend/.npmrc", source: "globalconfig=../docs/reference/copy.md\n", read: copyMD},
		{name: "a Vue component", reader: "frontend/src/a/r.vue",
			source: "<script>import page from \"../../../docs/reference/copy.md\";</script>\n", read: copyMD},
		{name: "an SVG", reader: "frontend/src/a/r.svg",
			source: "<svg><image href=\"../../../docs/reference/copy.md\"/></svg>\n", read: copyMD},
	}
}

// makeProbes are reads make itself makes as it loads a Makefile, outside a recipe.
func makeProbes() []makeForm {
	root := makeCall{".", "lint"}
	const lint = "lint:\n\ttrue\n"
	return []makeForm{
		{formCase{name: "a top-level $(shell)", read: copyMD},
			map[string]string{"Makefile": "PAGE := $(shell cat docs/reference/copy.md)\n" + lint}, root},
		{formCase{name: "$(file <)", read: copyMD},
			map[string]string{"Makefile": "PAGE := $(file < docs/reference/copy.md)\n" + lint}, root},
		{formCase{name: "$(wildcard)", read: "docs/handbook"},
			map[string]string{"Makefile": "PAGES := $(wildcard docs/handbook/*.md)\n" + lint}, root},
		{formCase{name: "a target-specific variable", read: copyMD},
			map[string]string{"Makefile": "lint: PAGE := $(shell cat docs/reference/copy.md)\n" + lint}, root},
		{formCase{name: "a define called", read: copyMD},
			map[string]string{"Makefile": "define read-page\n$(shell cat $(1))\nendef\nPAGE := $(call read-page,docs/reference/copy.md)\n" + lint}, root},
		{formCase{name: "an exported variable", read: copyMD},
			map[string]string{"Makefile": "export PAGE := $(shell cat docs/reference/copy.md)\n" + lint}, root},
		{formCase{name: "a deferred variable a recipe uses", read: copyMD},
			map[string]string{"Makefile": "PAGE = $(shell cat docs/reference/copy.md)\nlint:\n\techo $(PAGE)\n"}, root},
		{formCase{name: "!=", read: copyMD},
			map[string]string{"Makefile": "PAGE != cat docs/reference/copy.md\n" + lint}, root},
		{formCase{name: "$(eval)", refused: "$(eval)"},
			map[string]string{"Makefile": "$(eval PAGE := x)\n" + lint}, root},
		{formCase{name: "a deferred variable no recipe uses", exact: []string{"Makefile"}},
			map[string]string{"Makefile": "PAGES = $(wildcard docs/handbook/*.md)\n" + lint}, root},
		{formCase{name: "a $(call) of nothing the Makefile sets", refused: "$(call)"},
			map[string]string{"Makefile": "PAGE := $(call nowhere,docs/reference/copy.md)\n" + lint}, root},
	}
}

// kindForms draw the line by what a file is. A document and a comment read
// nothing, and a prose member of a config names no path.
func kindForms() []formCase {
	none := []string{}
	return []formCase{
		{name: "a Markdown link", reader: "frontend/notes.md", net: true, exact: none,
			source: "See [the copy](../docs/reference/copy.md).\n"},
		{name: "an MDX import", reader: "frontend/src/a/r.mdx", read: copyMD,
			source: "import page from \"../../../docs/reference/copy.md\";\n"},
		{name: "a comment line in plain text", reader: "frontend/nginx.conf", net: true, exact: none,
			source: "# see ../docs/reference/copy.md\nlisten 80;\n"},
		{name: "a comment ending a plain-text line", reader: "frontend/nginx.conf", net: true, exact: none,
			source: "listen 80; # see ../docs/reference/copy.md\n"},
		{name: "a path before a trailing comment", reader: "frontend/r.toml", read: copyMD,
			source: "page = \"../docs/reference/copy.md\" # the copy\n"},
		{name: "a # inside a quoted path", reader: "frontend/r.toml", read: copyMD,
			source: "page = \"a #b ../docs/reference/copy.md\"\n"},
		{name: "a YAML description", reader: "frontend/r.yaml", net: true, exact: none,
			source: "description: see ../docs/reference/copy.md\n"},
		{name: "a YAML description in a block", reader: "frontend/r.yaml", net: true, exact: none,
			source: "paths:\n  description: |\n    see ../docs/reference/copy.md\n  other: 1\n"},
		{name: "a YAML member other than prose", reader: "frontend/r.yaml", read: copyMD,
			source: "description: the copy\nsource: ../docs/reference/copy.md\n"},
		{name: "a JSON description", reader: "frontend/r.json", net: true, exact: none,
			source: `{"description": "see backend/internal/a/cases.json", "name": "x"}`},
		{name: "a JSON member other than prose", reader: "frontend/r.json", read: "backend/internal/a/cases.json",
			source: `{"title": "x", "input": "backend/internal/a/cases.json"}`},
		{name: "a key after a prose member of a list item", reader: "frontend/r.yaml", read: copyMD,
			source: "steps:\n  - title: x\n    run: cat ../docs/reference/copy.md\n"},
		{name: "an escaped quote before a #", reader: "frontend/r.toml", read: copyMD,
			source: "page = \"a \\\" # ../docs/reference/copy.md\"\n"},
	}
}

// spelledForms are paths a script builds from pieces and hands to a function the
// census does not know.
func spelledForms() []formCase {
	const script = "frontend/scripts/r.ts"
	return []formCase{
		{name: "a join handed to an unknown function", reader: script, read: copyMD,
			source: `load(join("..", "docs", "reference", "copy.md"));`},
		{name: "a list joined with a slash", reader: script, read: copyMD,
			source: `load(["..", "docs", "reference", "copy.md"].join("/"));`},
		{name: "a + chain", reader: script, read: copyMD,
			source: `load("../do" + "cs/reference/copy.md");`},
		{name: "a template with a literal part", reader: script, read: copyMD,
			source: "const part = \"docs\";\nload(`../${part}/reference/copy.md`);"},
	}
}

// callerForms read a script's arguments and environment from the callers that
// run it.
func callerForms() []formCase {
	const script = "frontend/scripts/shards.mjs"
	const reads = "import { readFileSync } from \"node:fs\";\nreadFileSync(process.argv[2]);\n"
	workflow := func(run string) map[string]string {
		return map[string]string{".github/workflows/w.yml": "jobs:\n  a:\n    steps:\n      - run: " + run + "\n"}
	}
	return []formCase{
		{name: "a workflow passing a tracked path", reader: script, source: reads, read: copyMD,
			disk: workflow("node frontend/scripts/shards.mjs docs/reference/copy.md")},
		{name: "a workflow passing a runner directory", reader: script, source: reads, net: true, exact: []string{},
			disk: workflow(`node frontend/scripts/shards.mjs "$RUNNER_TEMP/shards"`)},
		{name: "a test passing a temporary directory", reader: script, source: reads, net: true, exact: []string{},
			others: map[string]string{"frontend/scripts/shards.test.mjs": "import { spawnSync } from \"node:child_process\";\n" +
				"const dir = mkdtempSync(join(tmpdir(), \"shards-\"));\nspawnSync(process.execPath, [join(import.meta.dirname, \"shards.mjs\"), dir]);"}},
		{name: "a caller passing what the census cannot spell", reader: script, source: reads, refused: "cannot spell",
			disk: workflow(`node frontend/scripts/shards.mjs "$SOMEWHERE"`)},
		{name: "a script no caller runs", reader: script, source: reads, refused: "no caller runs"},
		{name: "an environment variable a caller sets", reader: script, read: copyMD,
			source: "import { readFileSync } from \"node:fs\";\nreadFileSync(process.env.PAGE);\n",
			disk:   workflow("PAGE=docs/reference/copy.md node frontend/scripts/shards.mjs")},
		{name: "a launcher a command only echoes", reader: script, source: reads, refused: "no caller runs",
			disk: workflow("echo node frontend/scripts/shards.mjs docs/reference/copy.md")},
		{name: "a script path an option of the launcher takes", reader: script, source: reads, refused: "launcher option",
			disk: workflow("node --require frontend/scripts/shards.mjs frontend/scripts/other.mjs docs/reference/copy.md")},
		{name: "a launcher after the command builtin", reader: script, source: reads, read: copyMD,
			disk: workflow("command node frontend/scripts/shards.mjs docs/reference/copy.md")},
		{name: "a launcher nohup runs", reader: script, source: reads, read: copyMD,
			disk: workflow("nohup node frontend/scripts/shards.mjs docs/reference/copy.md")},
		{name: "a script path a spawned echo prints", reader: script, source: reads, refused: "no caller runs",
			others: map[string]string{"frontend/scripts/shards.test.mjs": "import { spawnSync } from \"node:child_process\";\n" +
				"spawnSync(\"echo\", [join(import.meta.dirname, \"shards.mjs\"), \"VERSION\"]);"}},
		{name: "a spawned script word that may name another path", reader: script, source: reads, refused: "may name another path",
			others: map[string]string{"frontend/scripts/shards.test.mjs": "import { spawnSync } from \"node:child_process\";\n" +
				"let target = join(import.meta.dirname, \"shards.mjs\");\nif (process.env.X) target = join(import.meta.dirname, \"other.mjs\");\n" +
				"spawnSync(\"node\", [target, join(import.meta.dirname, \"../../VERSION\")]);"}},
		{name: "a script a spawned node runs", reader: script, source: reads, exact: []string{"VERSION"},
			others: map[string]string{"frontend/scripts/shards.test.mjs": "import { spawnSync } from \"node:child_process\";\n" +
				"spawnSync(\"node\", [\"--no-warnings\", join(import.meta.dirname, \"shards.mjs\"), join(import.meta.dirname, \"../../VERSION\")]);"}},
		{name: "a script process.execPath runs past an option", reader: script, source: reads, exact: []string{"VERSION"},
			others: map[string]string{"frontend/scripts/shards.test.mjs": "import { spawnSync } from \"node:child_process\";\n" +
				"spawnSync(process.execPath, [\"--no-warnings\", join(import.meta.dirname, \"shards.mjs\"), join(import.meta.dirname, \"../../VERSION\")]);"}},
		{name: "a script after node's option terminator", reader: script, source: reads, read: copyMD,
			disk: workflow("node -- frontend/scripts/shards.mjs docs/reference/copy.md")},
		{name: "a script path after node's inline code", reader: script, source: reads, exact: []string{copyMD},
			disk: map[string]string{".github/workflows/w.yml": "jobs:\n  a:\n    steps:\n" +
				"      - run: node --eval=0 frontend/scripts/shards.mjs VERSION\n" +
				"      - run: node -p 1 frontend/scripts/shards.mjs VERSION\n" +
				"      - run: node frontend/scripts/shards.mjs docs/reference/copy.md\n"}},
		{name: "a launcher run by another launcher", reader: script, source: reads, read: copyMD,
			disk: workflow("env PAGE=x npx tsx frontend/scripts/shards.mjs docs/reference/copy.md")},
	}
}

// reviewForms are shapes a review found the census misread.
func reviewForms() []formCase {
	const test = "frontend/src/a/r.test.ts"
	const script = "frontend/scripts/r.ts"
	const helper = "frontend/src/testing/docs.ts"
	return []formCase{
		{name: "a nested object destructured", reader: test, exact: []string{copyMD},
			source: "const source = { outer: { inner: join(import.meta.dirname, \"../../../docs/reference/copy.md\") } };\n" +
				"const { outer: { inner } } = source;\nreadFileSync(inner);"},
		{name: "a destructured for-of", reader: test, exact: []string{copyMD},
			source: "const entries = [{ page: join(import.meta.dirname, \"../../../docs/reference/copy.md\") }];\n" +
				"for (const { page } of entries) readFileSync(page);"},
		{name: "a name the file never binds", reader: script, refused: "never binds", source: "readFileSync(somewhere);"},
		{name: "a call the census cannot follow", reader: script, refused: "cannot follow", source: "readFileSync(getPath());"},
		{name: "a negative repeat count", reader: test, refused: "computed at run time",
			source: `readFileSync(join(import.meta.dirname, "../".repeat(-1), "docs/reference/copy.md"));`},
		{name: "a call through export * as", reader: helper, read: copyMD,
			source: "export function readDoc(name: string) {\n  return readFileSync(join(import.meta.dirname, \"../../../docs/reference\", name));\n}",
			others: map[string]string{"frontend/src/testing/barrel.ts": `export * as docs from "./docs";`,
				test: "import { docs } from \"../testing/barrel\";\ndocs.readDoc(\"copy.md\");"}},
		{name: "a function with an object return type", reader: test, exact: []string{copyMD},
			source: "function load(dir = join(import.meta.dirname, \"../../../docs/reference\")): { text: string } {\n" +
				"  return { text: readFileSync(join(dir, \"copy.md\")) };\n}\nload();"},
		{name: "an arrow with an object return type", reader: test, exact: []string{copyMD},
			source: "const load = (dir: string): { text: string } => ({ text: readFileSync(join(dir, \"copy.md\")) });\n" +
				"load(join(import.meta.dirname, \"../../../docs/reference\"));"},
		{name: "a script opening with a unary +", reader: script, read: copyMD, source: "+\"../docs/reference/copy.md\";\n"},
		{name: "a # in a file of no known syntax", reader: "frontend/r.txt", read: copyMD, source: "# ../docs/reference/copy.md\n"},
		{name: "a # comment in a .conf file", reader: "frontend/r.conf", net: true, exact: []string{},
			source: "# ../docs/reference/copy.md\n"},
		{name: "a for-of over a named list", reader: script, exact: []string{copyMD},
			source: "const paths = [\"../docs/reference/copy.md\"];\nfor (const page of paths) readFileSync(page);"},
	}
}

func reviewMakeForms() []makeForm {
	root := makeCall{".", "lint"}
	return []makeForm{
		{formCase{name: "?= keeps a value already set", read: copyMD},
			map[string]string{"Makefile": "PAGE = $(shell cat docs/reference/copy.md)\nPAGE ?= nothing\nlint:\n\techo $(PAGE)\n"}, root},
		{formCase{name: "$(MAKE) after a shell keyword", read: copyMD},
			map[string]string{"Makefile": "lint:\n\tif $(MAKE) -C sub check; then true; fi\n", "sub/Makefile": "check:\n\tcat ../docs/reference/copy.md\n"}, root},
	}
}

func reviewWorkflowForms() []workflowForm {
	return []workflowForm{
		{formCase{name: "a path inside an expression in an input", read: "backend/go.mod"},
			laneStep{Uses: "actions/setup-go@v5", With: map[string]string{"go-version-file": "${{ inputs.ci-image == '' && 'backend/go.mod' || '' }}"}}},
		{formCase{name: "a path inside an expression in a run: line", read: copyMD},
			laneStep{Run: "cat ${{ inputs.x && 'docs/reference/copy.md' || '' }}", WorkingDirectory: "."}},
	}
}

// secondReviewForms are more shapes a review found the census misread.
func secondReviewForms() []formCase {
	const script = "frontend/scripts/r.ts"
	const shards = "frontend/scripts/shards.mjs"
	const parts = "const parts = [\"docs\", \"reference\", \"copy.md\"];\n"
	workflow := func(run string) map[string]string {
		return map[string]string{".github/workflows/w.yml": "jobs:\n  a:\n    steps:\n      - run: " + run + "\n"}
	}
	return []formCase{
		{name: "argv[0], the executable", reader: shards, net: true, exact: []string{},
			source: "import { readFileSync } from \"node:fs\";\nreadFileSync(process.argv[0]);\n",
			disk:   map[string]string{"Makefile": "x:\n\tfrontend/scripts/shards.mjs docs/reference/copy.md\n"}},
		{name: "argv[2] of a script run as the command", reader: shards, read: copyMD,
			source: "import { readFileSync } from \"node:fs\";\nreadFileSync(process.argv[2]);\n",
			disk:   workflow("frontend/scripts/shards.mjs docs/reference/copy.md")},
		{name: "a quoted caller argument holding a space", reader: shards, read: "docs/a b.md",
			source: "import { readFileSync } from \"node:fs\";\nreadFileSync(process.argv[2]);\n",
			disk:   map[string]string{"docs/a b.md": "", ".github/workflows/w.yml": "jobs:\n  a:\n    steps:\n      - run: node frontend/scripts/shards.mjs \"docs/a b.md\"\n"}},
		{name: "a caller command with an open quote", reader: shards, refused: "cannot split",
			source: "import { readFileSync } from \"node:fs\";\nreadFileSync(process.argv[2]);\n",
			disk:   workflow("node frontend/scripts/shards.mjs \"docs/a")},
		{name: "fs.promises bound by name", reader: script, exact: []string{copyMD},
			source: "import { promises as io } from \"node:fs\";\n" + rootFromScripts + parts + "await io.access(join(repoRoot, ...parts));"},
		{name: "unshift prepends", reader: script, exact: []string{copyMD},
			source: rootFromScripts + "const parts = [\"copy.md\"];\nparts.unshift(\"reference\");\nparts.unshift(\"docs\");\nreadFileSync(join(repoRoot, ...parts));"},
		{name: "a ? in a listing pattern", reader: "frontend/scripts/r.sh", exact: []string{copyMD},
			source: "git ls-files '*cop?.md'\n"},
		{name: "a quoted bare file name", reader: "frontend/scripts/r.sh", exact: []string{"VERSION"}, source: "cat \"VERSION\"\n"},
		{name: "a computed key into a literal", reader: script, refused: "computed property",
			source: "const config = { page: \"../docs/reference/copy.md\" };\nreadFileSync(config[key]);"},
		{name: "a computed key into a literal a generic type annotates", reader: script, refused: "computed property",
			source: "const config: Record<string, string> = { page: \"../docs/reference/copy.md\" };\nreadFileSync(config[key]);"},
		{name: "a computed key into a literal a nested generic type annotates", reader: script, refused: "computed property",
			source: "const config: Map<string, Array<string>> = { page: \"../docs/reference/copy.md\" };\nreadFileSync(config[key]);"},
		{name: "a computed key into data", reader: script, exact: []string{},
			source: "const html = files.filter((f) => f.endsWith(\".html\"));\nreadFileSync(html[0]);"},
		{name: "more names behind an argument than the census follows", reader: script, refused: "more names",
			source: "readFileSync(" + manyNames(70) + ");"},
		{name: "a join cut short at a computed key", reader: "frontend/src/a/r.test.ts", refused: "only in part",
			source: "const parts = [\"docs\"];\nreadFileSync(join(import.meta.dirname, parts[i], \"copy.md\"));"},
		{name: "a parameter that shadows a namespace import", reader: "frontend/src/a/r.test.ts", refused: "shadows an imported namespace",
			source: "import * as paths from \"../testing/paths\";\nfunction load(paths) {\n  return readFileSync(paths.page);\n}\nload({ page: \"x\" });",
			others: map[string]string{"frontend/src/testing/paths.ts": pathsModule}},
	}
}

// manyNames is a + chain of n names no file binds.
func manyNames(n int) string {
	names := make([]string, n)
	for i := range names {
		names[i] = "n" + strconv.Itoa(i)
	}
	return strings.Join(names, " + ")
}

func secondReviewMakeForms() []makeForm {
	root := makeCall{".", "lint"}
	return []makeForm{
		{formCase{name: "an include after leading spaces", read: copyMD},
			map[string]string{"Makefile": "  include x.mk\n", "x.mk": "lint:\n\tcat docs/reference/copy.md\n"}, root},
		{formCase{name: "a ${shell} in braces", read: copyMD},
			map[string]string{"Makefile": "PAGE := ${shell cat docs/reference/copy.md}\nlint:\n\ttrue\n"}, root},
		{formCase{name: "make -C with no target", read: copyMD},
			map[string]string{"Makefile": "lint:\n\t$(MAKE) -C sub\n", "sub/Makefile": "check:\n\tcat ../docs/reference/copy.md\n"}, root},
	}
}

func secondReviewWorkflowForms() []workflowForm {
	return []workflowForm{
		{formCase{name: "a root hashFiles glob", read: "backend/go.sum"},
			laneStep{Uses: "actions/cache@v4", With: map[string]string{"key": "go-${{ hashFiles('**/go.sum') }}"}}},
		{formCase{name: "a working directory from a matrix", refused: "cannot spell"},
			laneStep{Run: "cat ../docs/reference/copy.md", WorkingDirectory: "${{ matrix.dir }}"}},
	}
}

// calleeForms follow a path handed to a function the tree declares, to whether
// its parameter reaches a read.
func calleeForms() []formCase {
	const script = "frontend/scripts/r.ts"
	const root = "const root = join(import.meta.dirname, \"../..\");\n"
	const load = "export function load(p: string) {\n  return readFileSync(join(root, p));\n}\n"
	return []formCase{
		{name: "a path a declared function keeps in a Set", reader: script, net: true, exact: []string{},
			source: root + "function reach(paths: string[]) {\n  return new Set(paths.map((p) => join(root, p))).size;\n}\nreach([\"docs/reference/copy.md\"]);"},
		{name: "a path a declared function reads", reader: script, read: copyMD,
			source: root + load + "load(\"docs/reference/copy.md\");"},
		{name: "a path an imported function reads", reader: script, read: copyMD,
			source: "import { load } from \"../src/x\";\nload(\"docs/reference/copy.md\");",
			others: map[string]string{"frontend/src/x.ts": "const root = join(import.meta.dirname, \"../..\");\n" + load}},
		{name: "a path an undeclared function takes", reader: script, read: copyMD,
			source: "unknownFunction(\"docs/reference/copy.md\");"},
		{name: "a path a callee returns to a read", reader: script, read: copyMD,
			source: "function same(p: string) {\n  return p;\n}\nreadFileSync(same(\"../docs/reference/copy.md\"));"},
	}
}

// negatedClassForms list with a bracket class that excludes what it names.
func negatedClassForms() []formCase {
	listed := []string{"b.md", "docs/handbook/a.md", copyMD}
	disk := map[string]string{"a.md": "", "b.md": ""}
	return []formCase{
		{name: "a [!a] class in a listing", reader: "frontend/scripts/r.sh", exact: listed, disk: disk, source: "git ls-files '[!a]*.md'\n"},
		{name: "a [^a] class in a listing", reader: "frontend/scripts/r.sh", exact: listed, disk: disk, source: "git ls-files '[^a]*.md'\n"},
	}
}

// thirdReviewForms are the last shapes a review found the census misread.
func thirdReviewForms() []formCase {
	const shards = "frontend/scripts/shards.mjs"
	caller := map[string]string{".github/workflows/w.yml": "jobs:\n  a:\n    steps:\n      - run: node frontend/scripts/shards.mjs docs/reference/copy.md\n"}
	argv := func(index string) string {
		return "import { readFileSync } from \"node:fs\";\nreadFileSync(process.argv[" + index + "]);\n"
	}
	return []formCase{
		{name: "an argument index past every caller's words", reader: shards, net: true, exact: []string{},
			source: argv("9223372036854775807"), disk: caller},
		{name: "an argument index too large to spell", reader: shards, refused: "argument index",
			source: argv("99999999999999999999"), disk: caller},
		{name: "a join of literal segments under a prefix", reader: "frontend/src/a/r.test.ts", exact: []string{copyMD},
			source: "const here = join(import.meta.dirname, \"../../../docs\");\nreadFileSync(join(here, \"reference\", \"copy.md\"));"},
	}
}

func runnerDirectoryForms() []workflowForm {
	const temp = "${{ runner.temp }}"
	return []workflowForm{
		{formCase{name: "a cd from the runner's directory to the workspace", read: "backend/go.mod"},
			laneStep{Run: "cd \"$GITHUB_WORKSPACE\"\ncat backend/go.mod", WorkingDirectory: temp}},
		{formCase{name: "a cd to the workspace expression", read: "backend/go.mod"},
			laneStep{Run: "cd ${{ github.workspace }}\ncat backend/go.mod", WorkingDirectory: temp}},
		{formCase{name: "a relative read in the runner's directory", exact: []string{}},
			laneStep{Run: "cat VERSION", WorkingDirectory: temp}},
		{formCase{name: "a climb out of the runner's directory", exact: []string{}},
			laneStep{Run: "cat VERSION", WorkingDirectory: temp + "/.."}},
		{formCase{name: "a workspace expression path from the runner's directory", read: "backend/go.mod"},
			laneStep{Run: "cat ${{ github.workspace }}/backend/go.mod", WorkingDirectory: temp}},
		{formCase{name: "a $GITHUB_WORKSPACE path from the runner's directory", read: "backend/go.mod"},
			laneStep{Run: "cat $GITHUB_WORKSPACE/backend/go.mod", WorkingDirectory: temp}},
		{formCase{name: "a ${GITHUB_WORKSPACE} path from the runner's directory", read: "backend/go.mod"},
			laneStep{Run: "cat \"${GITHUB_WORKSPACE}/backend/go.mod\"", WorkingDirectory: temp}},
		{formCase{name: "an expression after the runner's directory", refused: "cannot spell"},
			laneStep{Run: "cat VERSION", WorkingDirectory: temp + "/${{ matrix.dir }}"}},
	}
}

// scopeForms resolve a name at the place it is used: a block's own declaration,
// parameter or loop binder hides an outer one of that name.
func scopeForms() []formCase {
	const test = "frontend/src/a/r.test.ts"
	const outer = "join(import.meta.dirname, \"../../../docs/handbook/a.md\")"
	const inner = "join(import.meta.dirname, \"../../../docs/reference/copy.md\")"
	return []formCase{
		{name: "a destructured object a block declares again", reader: test, exact: []string{copyMD},
			source: "const config = { page: " + outer + " };\nfunction load() {\n  const config = { page: " + inner + " };\n" +
				"  const { page } = config;\n  return readFileSync(page);\n}\nload();"},
		{name: "a member of an object a block declares again", reader: test, exact: []string{copyMD},
			source: "const config = { page: " + outer + " };\nfunction load() {\n  const config = { page: " + inner + " };\n" +
				"  return readFileSync(config.page);\n}\nload();"},
		{name: "a name a block declares again", reader: test, exact: []string{copyMD},
			source: "const page = " + outer + ";\nfunction load() {\n  const page = " + inner + ";\n  return readFileSync(page);\n}\nload();"},
		{name: "a write to a parameter of the same name", reader: test, exact: []string{copyMD},
			source: "let page = " + inner + ";\nfunction reset(page) {\n  page = " + outer + ";\n  return page;\n}\nreadFileSync(page);"},
		{name: "a write to a loop binder of the same name", reader: test, exact: []string{copyMD},
			source: "let page = " + inner + ";\nfor (let page of [\"x\"]) page = " + outer + ";\nreadFileSync(page);"},
		{name: "an assignment in a condition's parentheses", reader: test, exact: []string{copyMD},
			source: "let page = \"\";\nif ((page = " + inner + ")) readFileSync(page);"},
		{name: "an assignment in a for statement's head", reader: test, exact: []string{copyMD},
			source: "let page = \"\";\nfor (page = " + inner + "; ready; ) readFileSync(page);"},
		{name: "a var a block declares, used after it", reader: test, exact: []string{copyMD},
			source: "if (ready) {\n  var page = " + inner + ";\n}\nreadFileSync(page);"},
		{name: "a var loop pattern over the outer name it shadows", reader: test, exact: []string{copyMD},
			source: "var page = [{ page: " + inner + " }];\nfor (var { page } of page) readFileSync(page);"},
		{name: "a member of a var loop pattern's shadowed source", reader: test, exact: []string{copyMD},
			source: "var config = [{ config: { page: " + inner + " } }];\nfor (var { config } of config) readFileSync(config.page);"},
		{name: "a name a later declarator of a declaration binds", reader: test, exact: []string{copyMD},
			source: "const base = join(import.meta.dirname, \"../../../docs\"), page = join(base, \"reference\", \"copy.md\");\nreadFileSync(page);"},
		{name: "a var declared again with a value", reader: test, exact: []string{copyMD},
			source: "var page;\nvar page = " + inner + ";\nreadFileSync(page);"},
		{name: "a parameter a var in its body declares again", reader: test, exact: []string{copyMD},
			source: "function load(page) {\n  var page;\n  return readFileSync(page);\n}\nload(" + inner + ");"},
		{name: "a parameter a var in its body sets again", reader: test, exact: []string{copyMD},
			source: "function load(page) {\n  var page = " + inner + ";\n  return readFileSync(page);\n}\nload(\"\");"},
		{name: "a var declared twice in one statement", reader: test, exact: []string{copyMD},
			source: "var page, page = " + inner + ";\nreadFileSync(page);"},
		{name: "a var declared again with a type and a value", reader: test, exact: []string{copyMD},
			source: "var page: string;\nvar page: string = " + inner + ";\nreadFileSync(page);"},
		{name: "a var declared twice with types in one statement", reader: test, exact: []string{copyMD},
			source: "var page: string, page: string = " + inner + ";\nreadFileSync(page);"},
		{name: "a parameter a typed var in its body sets again", reader: test, exact: []string{copyMD},
			source: "function load(page: string) {\n  var page: string = " + inner + ";\n  return readFileSync(page);\n}\nload(\"\");"},
		{name: "a var pattern a block declares, used after it", reader: test, exact: []string{copyMD},
			source: "if (ready) {\n  var unused = 0, { page } = { page: " + inner + " };\n}\nreadFileSync(page);"},
		{name: "a parameter a var declares again, then sets", reader: test, exact: []string{copyMD},
			source: "function load(page) {\n  var page;\n  page = " + inner + ";\n  return readFileSync(page);\n}\nload(\"\");"},
		{name: "a parameter its body sets", reader: test, exact: []string{copyMD},
			source: "function load(page) {\n  page = " + inner + ";\n  return readFileSync(page);\n}\nload(\"\");"},
		{name: "a parameter its body builds up", reader: test, refused: "built up across assignments",
			source: "function load(page) {\n  page += \"/copy.md\";\n  return readFileSync(page);\n}\nload(" + inner + ");"},
		{name: "a member of a module a const requires", reader: test, exact: []string{copyMD},
			others: map[string]string{"frontend/src/a/paths.ts": "export const page = " + inner + ";"},
			source: "const paths = require(\"./paths\");\nreadFileSync(paths.page);"},
		{name: "a member of a required module that shadows a namespace import", reader: test, exact: []string{copyMD},
			others: map[string]string{
				"frontend/src/a/outer.ts": "export const page = \"\";",
				"frontend/src/a/inner.ts": "export const page = " + inner + ";",
			},
			source: "import * as paths from \"./outer\";\n{\n  const paths = require(\"./inner\");\n  readFileSync(paths.page);\n}"},
		{name: "a pattern a later declarator of a declaration binds", reader: test, exact: []string{copyMD},
			source: "const base = \"\", { page } = { page: " + inner + " };\nreadFileSync(page);"},
	}
}

// fourthReviewForms are shapes a fourth review found the census misread.
func fourthReviewForms() []formCase {
	const test = "frontend/src/a/r.test.ts"
	const helper = "frontend/src/testing/docs.ts"
	const shards = "frontend/scripts/shards.mjs"
	return []formCase{
		{name: "a call through a namespace import of an export * as", reader: helper, read: copyMD,
			source: "export function readDoc(name: string) {\n  return readFileSync(join(import.meta.dirname, \"../../../docs/reference\", name));\n}",
			others: map[string]string{"frontend/src/testing/barrel.ts": `export * as docs from "./docs";`,
				test: "import * as api from \"../testing/barrel\";\napi.docs.readDoc(\"copy.md\");"}},
		{name: "a script path a caller only echoes", reader: shards, refused: "no caller runs",
			source: "import { readFileSync } from \"node:fs\";\nreadFileSync(process.argv[2]);\n",
			disk:   map[string]string{".github/workflows/w.yml": "jobs:\n  a:\n    steps:\n      - run: echo frontend/scripts/shards.mjs docs/reference/copy.md\n"}},
		{name: "a script a launcher runs past its options", reader: shards, read: copyMD,
			source: "import { readFileSync } from \"node:fs\";\nreadFileSync(process.argv[2]);\n",
			disk:   map[string]string{".github/workflows/w.yml": "jobs:\n  a:\n    steps:\n      - run: node --no-warnings frontend/scripts/shards.mjs docs/reference/copy.md\n"}},
		{name: "a script a launcher may run past an option's value", reader: shards, refused: "launcher option",
			source: "import { readFileSync } from \"node:fs\";\nreadFileSync(process.argv[2]);\n",
			disk: map[string]string{".github/workflows/w.yml": "jobs:\n  a:\n    steps:\n      - run: node frontend/scripts/shards.mjs VERSION\n" +
				"      - run: node --env-file .env frontend/scripts/shards.mjs docs/reference/copy.md\n"}},
		{name: "a path handed to a write-named call no fs import names", reader: test, read: copyMD,
			others: map[string]string{"frontend/src/a/cache.ts": "export const cache = new Map<string, string>();"},
			source: "import { cache } from \"./cache\";\ncache.write(join(import.meta.dirname, \"../../../docs/reference/copy.md\"));"},
		{name: "a Python script", reader: "frontend/scripts/r.py", refused: "cannot parse",
			source: "import os\nopen(os.path.join('..', 'docs', 'reference', 'copy.md'))\n"},
		{name: "an awk program that opens no file", reader: "frontend/scripts/lib/r.awk", net: true, exact: []string{},
			source: "{ n++ }\nEND { print n }\n"},
		{name: "a path only a write is handed", reader: "frontend/scripts/r.ts", net: true, exact: []string{},
			source: "import { writeFileSync } from \"node:fs\";\n" + rootFromScripts +
				"const out = join(repoRoot, \"docs/reference/copy.md\");\nwriteFileSync(out, text);"},
		{name: "a parameter that shadows an fs write", reader: test, read: copyMD,
			source: "import { readFileSync, writeFileSync as save } from \"node:fs\";\nfunction inspect(save) {\n" +
				"  const page = join(import.meta.dirname, \"../../../docs/reference/copy.md\");\n  save(page);\n}\ninspect(readFileSync);"},
		{name: "a local function that shadows an fs write", reader: test, read: copyMD,
			others: map[string]string{"frontend/src/a/cache.ts": "export const cache = new Map<string, string>();"},
			source: "import { writeFileSync } from \"node:fs\";\nimport { cache } from \"./cache\";\nfunction run() {\n" +
				"  function writeFileSync(p) {\n    return cache.load(p);\n  }\n" +
				"  writeFileSync(join(import.meta.dirname, \"../../..\", \"docs\", \"reference\", \"copy.md\"));\n}\nrun();"},
		{name: "a local class that shadows an fs write", reader: test, read: copyMD,
			source: "import { writeFileSync } from \"node:fs\";\nfunction run() {\n  class writeFileSync {}\n" +
				"  new writeFileSync(join(import.meta.dirname, \"../../..\", \"docs\", \"reference\", \"copy.md\"));\n}\nrun();"},
		{name: "a write through fs a block requires", reader: "frontend/scripts/r.ts", net: true, exact: []string{},
			source: rootFromScripts + "function save(text) {\n  const fs = require(\"node:fs\");\n" +
				"  fs.writeFileSync(join(repoRoot, \"docs\", \"reference\", \"copy.md\"), text);\n}\nsave(\"x\");"},
		{name: "a write a block destructures from a require of fs", reader: "frontend/scripts/r.ts", net: true, exact: []string{},
			source: rootFromScripts + "function save(text) {\n  const { writeFileSync } = require(\"node:fs\");\n" +
				"  writeFileSync(join(repoRoot, \"docs\", \"reference\", \"copy.md\"), text);\n}\nsave(\"x\");"},
		{name: "a read through fs an await import binds", reader: "frontend/scripts/r.ts", exact: []string{copyMD},
			source: "const fs = await import(\"node:fs\");\n" + rootFromScripts +
				"fs.readFileSync(join(repoRoot, \"docs\", \"reference\", \"copy.md\"));"},
		{name: "a write through fs an await import binds", reader: "frontend/scripts/r.ts", net: true, exact: []string{},
			source: "const fs = await import(\"node:fs\");\n" + rootFromScripts +
				"fs.writeFileSync(join(repoRoot, \"docs\", \"reference\", \"copy.md\"), \"x\");"},
		{name: "a write through fs a block awaits an import of", reader: "frontend/scripts/r.ts", net: true, exact: []string{},
			source: rootFromScripts + "async function save(text) {\n  const fs = await import(\"node:fs\");\n" +
				"  fs.writeFileSync(join(repoRoot, \"docs\", \"reference\", \"copy.md\"), text);\n}\nawait save(\"x\");"},
		{name: "a member of a module a require names at run time", reader: test, refused: "require names at run time",
			others: map[string]string{"frontend/src/a/paths.ts": "export const page = join(import.meta.dirname, \"../../../docs/reference/copy.md\");"},
			source: "const name = \"./paths\";\nconst paths = require(name);\nreadFileSync(paths.page);"},
		{name: "a namespace re-exported past the depth the census follows", reader: helper, refused: "re-exported deeper",
			source: "export function readDoc(name: string) {\n  return readFileSync(join(import.meta.dirname, \"../../../docs/reference\", name));\n}",
			others: namespaceChain(12)},
		{name: "pieces handed to a write-named call no fs import names", reader: test, read: copyMD,
			others: map[string]string{"frontend/src/a/cache.ts": "export const cache = new Map<string, string>();"},
			source: "import { cache } from \"./cache\";\ncache.write(join(import.meta.dirname, \"../../..\", \"docs\", \"reference\", \"copy.md\"));"},
		{name: "an awk program that sets its own input files", reader: "frontend/scripts/lib/r.awk", refused: "cannot parse",
			source: "BEGIN { ARGV[1] = \"VER\" \"SION\"; ARGC = 2 }\n{ n++ }\n"},
		{name: "the link a symlink makes", reader: "frontend/scripts/r.ts", net: true, exact: []string{},
			source: "import { symlinkSync } from \"node:fs\";\n" + rootFromScripts +
				"symlinkSync(target, join(repoRoot, \"docs/reference/copy.md\"));"},
		{name: "the file a symlink points at", reader: "frontend/scripts/r.ts", read: copyMD,
			source: "import { symlinkSync } from \"node:fs\";\n" + rootFromScripts +
				"symlinkSync(join(repoRoot, \"docs/reference/copy.md\"), link);"},
		{name: "a call through a namespace re-exported by name", reader: helper, read: copyMD,
			source: "export function readDoc(name: string) {\n  return readFileSync(join(import.meta.dirname, \"../../../docs/reference\", name));\n}",
			others: map[string]string{"frontend/src/testing/barrel.ts": `export * as docs from "./docs";`,
				"frontend/src/testing/index.ts": `export { docs as pages } from "./barrel";`,
				test:                            "import { pages } from \"../testing/index\";\npages.readDoc(\"copy.md\");"}},
		{name: "a call through a namespace a second barrel re-exports", reader: helper, read: copyMD,
			source: "export function readDoc(name: string) {\n  return readFileSync(join(import.meta.dirname, \"../../../docs/reference\", name));\n}",
			others: map[string]string{"frontend/src/testing/barrel.ts": `export * as docs from "./docs";`,
				"frontend/src/testing/index.ts": `export * from "./barrel";`,
				test:                            "import * as api from \"../testing/index\";\napi.docs.readDoc(\"copy.md\");"}},
		{name: "an awk program that reads only its input with getline", reader: "frontend/scripts/lib/r.awk", net: true, exact: []string{},
			source: "/^#/ { while ((getline line) > 0) n++ }\nEND { print n }\n"},
		{name: "an awk program that pipes a command into getline", reader: "frontend/scripts/lib/r.awk", refused: "cannot parse",
			source: "BEGIN { \"ls\" | getline first }\n"},
		{name: "an awk getline into an indexed name, fed by <", reader: "frontend/scripts/lib/r.awk", refused: "cannot parse",
			source: "BEGIN { getline lines[length(\"x\")] < (\"VER\" \"SION\") }\n"},
		{name: "an awk getline into a field, fed by <", reader: "frontend/scripts/lib/r.awk", refused: "cannot parse",
			source: "BEGIN { getline $(1) < \"VERSION\" }\n"},
		{name: "an awk getline into a name, tested", reader: "frontend/scripts/lib/r.awk", net: true, exact: []string{},
			source: "{ if ((getline line) < 0) exit 1; n++ }\n"},
		{name: "an anchored path repeated once", reader: test, exact: []string{"."},
			source: `readdirSync(join(import.meta.dirname, "../../..").repeat(1));`},
		{name: "an anchored path repeated twice", reader: test, refused: "anchored path repeated",
			source: `readFileSync(join(import.meta.dirname, "../../../docs/").repeat(2));`},
	}
}

func thirdReviewMakeForms() []makeForm {
	root := makeCall{".", "lint"}
	const shell = "PAGE = $(shell cat docs/reference/copy.md)\n"
	const recipe = "lint:\n\techo $(PAGE)\n"
	return []makeForm{
		{formCase{name: "an included ?= keeps a value already set", read: copyMD},
			map[string]string{"Makefile": shell + "include x.mk\n" + recipe, "x.mk": "PAGE ?= nothing\n"}, root},
		{formCase{name: "an included += appends to a value already set", read: copyMD},
			map[string]string{"Makefile": shell + "include x.mk\n" + recipe, "x.mk": "PAGE += more\n"}, root},
		{formCase{name: "an assignment after an include overrides it", read: copyMD},
			map[string]string{"Makefile": "include x.mk\n" + shell + recipe, "x.mk": "PAGE = nothing\n"}, root},
		{formCase{name: "an included literal ?= keeps a value already set", read: copyMD},
			map[string]string{"Makefile": "PAGE := docs/reference/copy.md\ninclude x.mk\nlint:\n\tcat $(PAGE)\n", "x.mk": "PAGE ?= VERSION\n"}, root},
		{formCase{name: "an include line in a define body", read: copyMD},
			map[string]string{"Makefile": "PAGE := docs/reference/copy.md\ndefine body\ninclude x.mk\nendef\nlint:\n\tcat $(PAGE)\n", "x.mk": "PAGE := VERSION\n"}, root},
		{formCase{name: "an include line a continued assignment holds", read: copyMD},
			map[string]string{"Makefile": "PAGE := docs/reference/copy.md\nWORDS := a \\\ninclude x.mk\nlint:\n\tcat $(PAGE)\n", "x.mk": "PAGE := VERSION\n"}, root},
		{formCase{name: "an include whose name is on a continued line", read: copyMD},
			map[string]string{"Makefile": "PAGE := VERSION\ninclude \\\n  x.mk\nlint:\n\tcat $(PAGE)\n", "x.mk": "PAGE := docs/reference/copy.md\n"}, root},
		{formCase{name: "an include after a define ends", read: copyMD},
			map[string]string{"Makefile": "PAGE := VERSION\ndefine body\nx\nendef\ninclude x.mk\nlint:\n\tcat $(PAGE)\n", "x.mk": "PAGE := docs/reference/copy.md\n"}, root},
		{formCase{name: "a tab-indented endef inside a define body", read: copyMD},
			map[string]string{"Makefile": "PAGE := docs/reference/copy.md\ndefine body\n\tendef\ninclude x.mk\nendef\nlint:\n\tcat $(PAGE)\n", "x.mk": "PAGE := VERSION\n"}, root},
		{formCase{name: "a tab-indented endef before an assignment in a define body", read: copyMD},
			map[string]string{"Makefile": "PAGE := docs/reference/copy.md\ndefine body\n\tendef\nPAGE := VERSION\nendef\nlint:\n\tcat $(PAGE)\n"}, root},
		{formCase{name: "a $(shell) line after a tab-indented endef in a define body", exact: []string{"Makefile"}},
			map[string]string{"Makefile": "define body\n\tendef\n$(shell cat docs/reference/copy.md)\nendef\nlint:\n\ttrue\n"}, root},
		{formCase{name: "an assignment in an override define body", read: copyMD},
			map[string]string{"Makefile": "PAGE := docs/reference/copy.md\noverride define body\nPAGE := VERSION\nendef\nlint:\n\tcat $(PAGE)\n"}, root},
		{formCase{name: "a tab-indented define in a recipe", read: copyMD},
			map[string]string{"Makefile": "PAGE := VERSION\nlint:\n\tcat $(PAGE)\n\tdefine body\ninclude x.mk\n", "x.mk": "PAGE := docs/reference/copy.md\n"}, root},
		{formCase{name: "a file included twice sets its value again", read: copyMD},
			map[string]string{"Makefile": "include x.mk\nPAGE := VERSION\ninclude x.mk\nlint:\n\tcat $(PAGE)\n", "x.mk": "PAGE := docs/reference/copy.md\n"}, root},
		{formCase{name: "a file that includes itself", refused: "includes itself"},
			map[string]string{"Makefile": "include x.mk\nlint:\n\ttrue\n", "x.mk": "include x.mk\n"}, root},
	}
}

// namespaceChain is a test that calls readDoc through n barrels, each passing on
// the one before as a namespace.
func namespaceChain(n int) map[string]string {
	files := map[string]string{"frontend/src/testing/b0.ts": `export * as docs from "./docs";`}
	call := "docs.readDoc"
	for i := 1; i <= n; i++ {
		files["frontend/src/testing/b"+strconv.Itoa(i)+".ts"] = "export * as n" + strconv.Itoa(i) + " from \"./b" + strconv.Itoa(i-1) + "\";"
		call = "n" + strconv.Itoa(i) + "." + call
	}
	files["frontend/src/a/r.test.ts"] = "import * as api from \"../testing/b" + strconv.Itoa(n) + "\";\napi." + call + "(\"copy.md\");"
	return files
}
