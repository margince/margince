// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package gates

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

// plainTextForms are files of a kind no dedicated reader reads.
func plainTextForms() []formCase {
	return []formCase{
		{name: "an extensionless python script", reader: "frontend/scripts/tool",
			source: "#!/usr/bin/env python3\nopen('../docs/reference/copy.md').read()\n", read: copyMD},
		{name: "an awk program", reader: "frontend/scripts/lib/r.awk",
			source: "BEGIN { while ((getline line < \"../docs/reference/copy.md\") > 0) n++ }\n", read: copyMD},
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
		{name: "a for-of whose list shares its name", reader: script, exact: []string{copyMD},
			source: "const paths = [\"../docs/reference/copy.md\"];\nfor (const paths of paths) readFileSync(paths);"},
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
