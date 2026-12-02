// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind census H2

//go:build !integration

package gates

// The frontend lane runs on a change to every path outside frontend/ it reads.
//
// A reader in a form the census cannot read fails it. Passing would judge a
// smaller census than the lane reads.

import (
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

const frontendTree = "frontend"

type laneRead struct {
	reader, path string
}

type repoTree struct {
	files, dirs map[string]bool
}

func newRepoTree(files []string) repoTree {
	tree := repoTree{files: map[string]bool{}, dirs: map[string]bool{}}
	for _, file := range files {
		tree.files[file] = true
		for dir := path.Dir(file); dir != "."; dir = path.Dir(dir) {
			tree.dirs[dir] = true
		}
	}
	return tree
}

// An import may name x.js for x.ts, or x.mjs for x.mts, as TypeScript resolves it.
func (tree repoTree) trackedModule(base string) (string, bool) {
	for _, candidate := range []string{base, strings.TrimSuffix(base, ".js") + ".ts", strings.TrimSuffix(base, ".mjs") + ".mts",
		base + ".ts", base + ".tsx", base + ".d.ts", base + ".mts", base + ".js", base + ".mjs", base + ".json",
		base + "/index.ts", base + "/index.tsx"} {
		if tree.files[candidate] {
			return candidate, true
		}
	}
	return "", false
}

func (tree repoTree) tracked(p string) (string, bool) {
	if tree.dirs[p] {
		return p, true
	}
	return tree.trackedModule(p)
}

func insideFrontend(p string) bool {
	return p == frontendTree || strings.HasPrefix(p, frontendTree+"/")
}

// A glob reads as the directory it walks.
func staticPrefix(p string) string {
	segments := strings.Split(p, "/")
	for i, segment := range segments {
		if strings.ContainsAny(segment, "*?{[") {
			return strings.Join(segments[:i], "/")
		}
	}
	return p
}

// resolveRead answers each tracked path outside frontend/ that rel names from one
// of anchors. A reading inside frontend/ hides none: the reader may run from any.
func (tree repoTree) resolveRead(rel string, anchors []string) []string {
	rel, fileOnly := strings.CutSuffix(rel, bareFile)
	rel = staticPrefix(rel)
	var outside []string
	for _, anchor := range anchors {
		joined := path.Join(anchor, rel)
		if joined == "." || joined == ".git" || joined == ".." || strings.HasPrefix(joined, "../") || strings.HasPrefix(joined, ".git/") ||
			strings.HasPrefix(anchor, outsideRepository) && !strings.HasPrefix(joined, outsideRepository) {
			continue
		}
		found, ok := tree.tracked(joined)
		if fileOnly {
			found, ok = joined, tree.files[joined]
		}
		if ok && !insideFrontend(found) && !slices.Contains(outside, found) {
			outside = append(outside, found)
		}
	}
	return outside
}

func ancestors(reader string) []string {
	var dirs []string
	for dir := path.Dir(reader); ; dir = path.Dir(dir) {
		dirs = append(dirs, dir)
		if dir == "." {
			return dirs
		}
	}
}

type readerKind string

const (
	notAReader      readerKind = ""
	scriptReader    readerKind = "TypeScript and JavaScript"
	configReader    readerKind = "JSON and YAML config"
	shellReader     readerKind = "shell"
	markupReader    readerKind = "stylesheet, HTML and MDX"
	recipeReader    readerKind = "Makefile recipe"
	subMakeReads    readerKind = "sub-Makefile recipe"
	subprocessReads readerKind = "subprocess"
	workflowReads   readerKind = "workflow and action"
	// plainReader is any other text file in the lane's trees. Every path-shaped
	// token in it counts, since no tool that reads it is known; a program fails.
	plainReader readerKind = "plain text"
)

var readerKinds = map[string]readerKind{
	".ts": scriptReader, ".tsx": scriptReader, ".mts": scriptReader, ".cts": scriptReader,
	".js": scriptReader, ".jsx": scriptReader, ".mjs": scriptReader, ".cjs": scriptReader,
	".json": configReader, ".yaml": configReader, ".yml": configReader,
	".sh":  shellReader,
	".css": markupReader, ".scss": markupReader, ".sass": markupReader, ".less": markupReader,
	".html": markupReader, ".mdx": markupReader,
}

// readerKindOf reads a file with no ending by its shebang. A text file of no
// known kind in the lane's trees is plain text; a NUL byte marks one binary.
// Markdown is a document no tool runs, so its links are no reads.
func readerKindOf(file, source string) readerKind {
	if path.Ext(file) == ".md" {
		return notAReader
	}
	kind := readerKinds[path.Ext(file)]
	if kind == notAReader && path.Ext(file) == "" {
		kind = shebangKind(source)
	}
	if kind == notAReader && laneReaderTree.MatchString(file) && !strings.ContainsRune(source, 0) {
		return plainReader
	}
	return kind
}

// programEndings name languages the census has no reader for. Plain text sees
// a path such a program spells out, and misses one it builds from pieces.
var programEndings = []string{".py", ".rb", ".pl", ".pm", ".php", ".lua", ".tcl", ".ps1", ".bat", ".cmd", ".fish", ".zsh", ".awk"}

// awkOpens is how an awk program opens a file, runs a command or names its own
// input files, past a getline fed by <. One without it reads only the input its
// caller's line names.
var (
	awkOpens   = regexp.MustCompile(`\|&?\s*getline\b|\bsystem\s*\(|\bprintf?\b[^\n;]*\||\bARG[VC]\b`)
	awkGetline = regexp.MustCompile(`\bgetline\b`)
	awkName    = regexp.MustCompile(`^[A-Za-z_]\w*`)
)

func awkOpensFile(program string) bool {
	if awkOpens.MatchString(program) {
		return true
	}
	for _, found := range awkGetline.FindAllStringIndex(program, -1) {
		if !awkReadsInput(program[found[1]:]) {
			return true
		}
	}
	return false
}

// awkReadsInput reports a getline, given the text after it, that reads its
// caller's input. Its destination is none, a name, an indexed name or a field,
// with no "<" after it. A destination it cannot read counts as an open.
func awkReadsInput(rest string) bool {
	rest = strings.TrimLeft(rest, " \t")
	field := strings.HasPrefix(rest, "$")
	if field {
		rest = strings.TrimLeft(rest[1:], " \t")
	}
	switch name := awkName.FindString(rest); {
	case name != "":
		rest = rest[len(name):]
		if !field && strings.HasPrefix(rest, "[") {
			rest = afterBalanced(rest)
		}
	case field && strings.HasPrefix(rest, "("):
		rest = afterBalanced(rest)
	case field:
		rest = strings.TrimLeft(rest, "0123456789")
	}
	rest = strings.TrimLeft(rest, " \t")
	return rest == "" || strings.ContainsRune(")};\n>&|=!,", rune(rest[0]))
}

// afterBalanced is the text after the bracket text opens with closes, or "<"
// when it never does, so a reader takes it as an open.
func afterBalanced(text string) string {
	depth, quoted := 0, false
	for i := 0; i < len(text); i++ {
		switch c := text[i]; {
		case quoted && c == '\\':
			i++
		case c == '"':
			quoted = !quoted
		case quoted:
		case c == '(' || c == '[':
			depth++
		case c == ')' || c == ']':
			if depth--; depth == 0 {
				return text[i+1:]
			}
		}
	}
	return "<"
}

// programRefusals refuses a plain-text reader that is a program: one with a
// program's ending, or a shebang no dedicated reader takes.
func programRefusals(file, source string) []error {
	shebang, _, _ := strings.Cut(source, "\n")
	isAwk := path.Ext(file) == ".awk" || (strings.HasPrefix(shebang, "#!") && strings.Contains(shebang, "awk"))
	switch {
	case isAwk && !awkOpensFile(commentFree(file, source)):
		return nil
	case !isAwk && !slices.Contains(programEndings, path.Ext(file)) && !strings.HasPrefix(shebang, "#!"):
		return nil
	}
	return []error{readRefusal{file, "a program in a language the census cannot parse"}}
}

func shebangKind(source string) readerKind {
	shebang, _, _ := strings.Cut(source, "\n")
	switch {
	case !strings.HasPrefix(shebang, "#!"):
		return notAReader
	case strings.Contains(shebang, "node") || strings.Contains(shebang, "tsx") || strings.Contains(shebang, "deno"):
		return scriptReader
	case strings.Contains(shebang, "sh"):
		return shellReader
	}
	return notAReader
}

// readsOf answers a reader's reads, and each place it uses a form the census
// cannot read. A literal naming an outside path is a read wherever it sits.
func readsOf(ts *tsReader, file, source string) ([]string, []error) {
	reads, refused := sinkReadsOf(ts, file, source)
	named := literalNetReads(ts, file, source)
	all := slices.Concat(reads, named)
	for _, read := range named {
		// A directory named only as the base of a deeper read is part of that
		// path, not a listing. The sinks report what they list.
		if !ts.tree.dirs[read] || !slices.ContainsFunc(all, func(deeper string) bool { return strings.HasPrefix(deeper, read+"/") }) {
			reads = append(reads, read)
		}
	}
	return sortedUnique(reads), refused
}

func sortedUnique(items []string) []string {
	sorted := slices.Clone(items)
	slices.Sort(sorted)
	return slices.Compact(sorted)
}

// sinkReadsOf is what a reader hands the calls, commands and references that read.
func sinkReadsOf(ts *tsReader, file, source string) ([]string, []error) {
	switch readerKindOf(file, source) {
	case scriptReader:
		return ts.scriptReads(file)
	case configReader:
		return configReads(ts.tree, file, source), nil
	case shellReader:
		return shellReads(ts.tree, file, source)
	case markupReader:
		return markupReads(ts.tree, file, source), nil
	case plainReader:
		return nil, programRefusals(file, source)
	}
	return nil, nil
}

// literalNetReads returns the outside paths a reader's text names, minus comments.
// A workflow is read as the jobs the lane runs from it, not as its text.
func literalNetReads(ts *tsReader, file, source string) []string {
	switch kind := readerKindOf(file, source); {
	case kind == scriptReader:
		return append(ts.scriptLiteralReads(file), ts.expressionReads(file)...)
	case kind == configReader && !strings.HasPrefix(file, ".github/"):
		return ts.tree.literalReads(file, withoutProse(file, commentFree(file, source)))
	case kind == shellReader:
		return ts.tree.literalReads(file, shellLiteralText(source))
	case kind == markupReader:
		return ts.tree.literalReads(file, markupComment.ReplaceAllString(source, ""))
	case kind == plainReader:
		return ts.tree.literalReads(file, commentFree(file, source))
	}
	return nil
}

// markupComment is a stylesheet's or a page's comment, which names no read.
var markupComment = regexp.MustCompile(`(?s)/\*.*?\*/|<!--.*?-->`)

var frontendGuard = regexp.MustCompile(`outputs\s*(?:\.\s*frontend\b|\[\s*['"]frontend['"]\s*\])`)

// A spelling of the scope that filteredLanes does not parse fails here: the
// census would lose the job.
func frontendLanes(t *testing.T, workflow workflowFile) []filteredLane {
	t.Helper()
	lanes, unparsed, gated := frontendGatedJobs(t, workflow, filterScopes(t, workflow))
	if gated == 0 {
		t.Fatalf("no job in %s runs on the %q scope; this census would judge no lane", classifierWorkflow, frontendTree)
	}
	for _, name := range unparsed {
		t.Fatalf("the %s job in %s runs on the %q scope in a condition filteredLanes does not read: "+
			"spell it needs.changes.outputs.%s, or teach the reader the new spelling", name, classifierWorkflow, frontendTree, frontendTree)
	}
	return lanes
}

// gated counts the jobs whose condition names the frontend scope. unparsed is each
// of them that spells the scope in a way filteredLanes misses.
func frontendGatedJobs(t *testing.T, workflow workflowFile, scopes map[string][]string) (lanes []filteredLane, unparsed []string, gated int) {
	t.Helper()
	parsed := map[string]bool{}
	for _, lane := range filteredLanes(t, workflow, scopes) {
		if slices.Contains(lane.scopes, frontendTree) {
			lanes = append(lanes, lane)
			parsed[lane.name] = true
		}
	}
	for name, job := range workflow.Jobs {
		if frontendGuard.MatchString(job.If) {
			gated++
			if !parsed[name] {
				unparsed = append(unparsed, name)
			}
		}
	}
	slices.Sort(unparsed)
	return lanes, unparsed, gated
}

func TestAFrontendGuardInAnotherSpellingIsNotDropped(t *testing.T) {
	t.Parallel()
	var workflow workflowFile
	source := "jobs:\n" +
		"  dotted:\n    if: needs.changes.outputs.frontend == 'true'\n    steps: [{run: make fe-lint}]\n" +
		"  indexed:\n    if: needs.changes.outputs['frontend'] == 'true'\n    steps: [{run: make fe-unit}]\n"
	if err := unmarshalYAML([]byte(source), &workflow); err != nil {
		t.Fatalf("parsing the planted workflow: %v", err)
	}
	lanes, unparsed, gated := frontendGatedJobs(t, workflow, map[string][]string{frontendTree: {"frontend/**"}})
	if gated != 2 || len(lanes) != 1 || !slices.Equal(unparsed, []string{"indexed"}) {
		t.Errorf("two jobs on the frontend scope, one spelled with an index: read %d gated, %d lane(s), unparsed %v; want 2, 1, [indexed]",
			gated, len(lanes), unparsed)
	}
}

// wholeTreeReader is a reader that lists the whole repository. Each regular
// expression in it is named: keeps holds those that narrow the listing, and others
// says why each of the rest does not. A reader the lane never runs that way says
// why in unread.
type wholeTreeReader struct {
	keeps  []string
	others map[string]string
	unread string
}

var wholeTreeReaders = map[string]wholeTreeReader{
	"frontend/scripts/tsconfig-roots.test.ts": {
		keeps: []string{`(^|\/)(Makefile|[^/]+\.mk)$`, `^(frontend|extensions\/(.+\/)?frontend)\/`},
		others: map[string]string{
			`\.(ts|tsx|mts|cts)$`:                    "it narrows only paths the frontend expression kept",
			`(^|\/)tsconfig[^/]*\.json$`:             "it narrows only paths the frontend expression kept",
			`(\.d\.ts|\.tsx)$`:                       "it narrows only paths the frontend expression kept",
			`^[@-]*cd\s+(\S+)\s*&&`:                  "it reads a recipe line, not the listing",
			`\btsc(?=[ \t]|$)((?:[ \t]+[^\s&|;]+)*)`: "it reads a recipe line, not the listing",
			`\bpnpm\s+(?:run\s+)?([\w:-]+)`:          "it reads a recipe line, not the listing",
			`\s+`:                                    "it splits a command into words",
		},
	},
	"frontend/scripts/move-modules.ts": {unread: "its git grep runs from the command line alone; move-modules.test.ts imports planMoves and rewriteImports, which list nothing"},
}

// narrowWholeTree replaces each read of "." with the tracked files its reader
// keeps. laneText is what the lane runs as commands, which names no unread reader.
func narrowWholeTree(t *testing.T, tree repoTree, ts *tsReader, laneText string, reads []laneRead) []laneRead {
	t.Helper()
	var narrowed []laneRead
	listers := map[string]bool{}
	for _, read := range reads {
		declared, ok := wholeTreeReaders[read.reader]
		if read.path != "." || !ok {
			narrowed = append(narrowed, read)
			continue
		}
		listers[read.reader] = true
		if declared.unread != "" && strings.Contains(laneText, path.Base(read.reader)) {
			t.Errorf("wholeTreeReaders says the lane never runs %s, and a lane command names it", read.reader)
		}
		if declared.unread == "" {
			for _, problem := range wholeTreeProblems(read.reader, ts.files[read.reader].regexSources(), declared) {
				t.Error(problem)
			}
		}
		for _, expression := range declared.keeps {
			kept := regexp.MustCompile(expression)
			for file := range tree.files {
				if kept.MatchString(file) && !insideFrontend(file) {
					narrowed = append(narrowed, laneRead{read.reader, file})
				}
			}
		}
	}
	for reader := range wholeTreeReaders {
		if !listers[reader] {
			t.Errorf("wholeTreeReaders names %s, which no longer lists the whole repository: remove it", reader)
		}
	}
	return narrowed
}

// An undeclared regular expression and a stale declaration are both problems.
func wholeTreeProblems(reader string, found []string, declared wholeTreeReader) []string {
	var problems []string
	named := slices.Concat(declared.keeps, slices.Collect(maps.Keys(declared.others)))
	for _, expression := range found {
		if !slices.Contains(named, expression) {
			problems = append(problems, fmt.Sprintf("%s holds /%s/, which wholeTreeReaders does not name: put it in keeps when it narrows the listing, or in others with why it does not", reader, expression))
		}
	}
	for _, expression := range named {
		if !slices.Contains(found, expression) {
			problems = append(problems, fmt.Sprintf("wholeTreeReaders names /%s/ for %s, which no longer holds it", expression, reader))
		}
	}
	slices.Sort(problems)
	return problems
}

func TestAWholeTreeReaderNamesEachOfItsExpressions(t *testing.T) {
	t.Parallel()
	declared := wholeTreeReader{keeps: []string{"kept"}, others: map[string]string{"gone": "why"}}
	problems := wholeTreeProblems("r.ts", []string{"kept", "unnamed"}, declared)
	if len(problems) != 2 || !strings.Contains(problems[0], "/unnamed/") || !strings.Contains(problems[1], "/gone/") {
		t.Errorf("an unnamed expression and a stale one read %q, want both reported", problems)
	}
}

var laneReaderTree = regexp.MustCompile(`^(frontend|extensions/(.+/)?frontend)/`)

// laneCensus holds the outside reads of the lane, the count by reader kind, and
// each place a reader uses a form the census cannot read.
type laneCensus struct {
	tree    repoTree
	reads   []laneRead
	byKind  map[readerKind]int
	refused []error
}

func frontendLaneReads(t *testing.T, workflow workflowFile) laneCensus {
	t.Helper()
	var paths []string
	for _, file := range trackedFiles(t) {
		if !file.symlink {
			paths = append(paths, file.path)
		}
	}
	tree := newRepoTree(paths)
	lanes := frontendLanes(t, workflow)
	jobs := readLaneJobs(t, tree, lanes)
	recipes := laneRecipes(t, repoRoot, tree, jobs.makes)
	census := laneCensus{tree: tree, byKind: map[readerKind]int{
		workflowReads: len(jobs.reads), recipeReader: len(recipes.reads), subMakeReads: recipes.subMakes,
	}, refused: slices.Concat(jobs.refused, recipes.refused)}
	census.reads = slices.Concat(jobs.reads, recipes.reads)
	queue := laneQueue{tree: tree, open: openTracked, sources: map[string]string{}}
	for _, file := range paths {
		if laneReaderTree.MatchString(file) {
			queue.enqueue(t, file)
		}
	}
	for _, lane := range lanes {
		for _, input := range lane.inputs {
			queue.enqueue(t, input)
		}
	}
	for _, read := range census.reads {
		queue.enqueue(t, read.path)
	}
	scripts := map[string]string{}
	for file, source := range queue.sources {
		if readerKindOf(file, source) == scriptReader {
			scripts[file] = source
		}
	}
	ts, err := newTSReader(tree, scripts, openTracked)
	if err != nil {
		census.refused = append(census.refused, err)
	}
	laneText := slices.Concat(recipes.lines, jobs.runs, queue.drain(t, ts, &census))
	for generated, generator := range laneGeneratedTrees {
		if !tree.dirs[generator] && !tree.files[generator] || !strings.Contains(strings.Join(laneText, "\n"), generated) {
			t.Errorf("laneGeneratedTrees names %s, written by %s: no lane command reaches it, or the tree holds no such generator. Remove it.", generated, generator)
		}
	}
	for _, count := range ts.spawned {
		census.byKind[subprocessReads] += count
	}
	census.reads = narrowWholeTree(t, tree, ts, strings.Join(laneText, "\n"), census.reads)
	slices.SortFunc(census.reads, func(a, b laneRead) int {
		return strings.Compare(a.reader+"\x00"+a.path, b.reader+"\x00"+b.path)
	})
	census.reads = slices.Compact(census.reads)
	return census
}

func openTracked(file string) (string, error) {
	body, err := gatekit.ReadFile(filepath.Join(repoRoot, file))
	return string(body), err
}

// laneQueue holds the readers the census has yet to read, and each one's source.
type laneQueue struct {
	tree    repoTree
	open    func(file string) (string, error)
	sources map[string]string
	files   []string
}

func (q *laneQueue) enqueue(t *testing.T, file string) {
	t.Helper()
	if _, read := q.sources[file]; read || !q.tree.files[file] ||
		readerKinds[path.Ext(file)] == notAReader && path.Ext(file) != "" && !laneReaderTree.MatchString(file) {
		return
	}
	source, err := q.open(file)
	if err != nil {
		t.Fatalf("reading %s: %v", file, err)
	}
	if readerKindOf(file, source) != notAReader {
		q.sources[file] = source
		q.files = append(q.files, file)
	}
}

type scriptCensus struct {
	reads   []string
	refused []error
}

// drain reads each queued reader and answers the shell text the lane runs. A
// script is read again when a later importer fills its parameters.
func (q *laneQueue) drain(t *testing.T, ts *tsReader, census *laneCensus) (shellText []string) {
	t.Helper()
	scripts := map[string]scriptCensus{}
	var fresh []string
	for {
		for len(q.files) > 0 {
			file := q.files[0]
			q.files = q.files[1:]
			kind := readerKindOf(file, q.sources[file])
			if kind == scriptReader {
				if _, added := ts.files[file]; !added {
					if err := ts.add(file, q.sources[file]); err != nil {
						census.refused = append(census.refused, fmt.Errorf("the census cannot read %s, so it cannot see its reads: %w", file, err))
					}
				}
				fresh = append(fresh, file)
				continue
			}
			if kind == shellReader {
				shellText = append(shellText, q.sources[file])
			}
			reads, refused := readsOf(ts, file, q.sources[file])
			census.refused = append(census.refused, refused...)
			for _, read := range reads {
				census.reads = append(census.reads, laneRead{file, read})
				census.byKind[kind]++
				q.enqueue(t, read)
			}
		}
		if len(fresh) == 0 {
			break
		}
		ts.names = map[string]nameValues{}
		for _, file := range ts.importClosure(fresh) {
			if _, reader := q.sources[file]; reader {
				reads, refused := readsOf(ts, file, q.sources[file])
				scripts[file] = scriptCensus{reads, refused}
				for _, read := range reads {
					q.enqueue(t, read)
				}
			}
		}
		fresh = nil
	}
	for _, file := range sortedKeys(scripts) {
		census.refused = append(census.refused, scripts[file].refused...)
		for _, read := range scripts[file].reads {
			census.reads = append(census.reads, laneRead{file, read})
			census.byKind[scriptReader]++
		}
	}
	return shellText
}

func (r *tsReader) importClosure(files []string) []string {
	seen := map[string]bool{}
	queue := slices.Clone(files)
	for len(queue) > 0 {
		file := queue[0]
		queue = queue[1:]
		if seen[file] {
			continue
		}
		seen[file] = true
		for _, imported := range r.imports[file] {
			if imported.module != "" {
				queue = append(queue, imported.module)
			}
		}
	}
	return sortedKeys(seen)
}

// unseenChild stands for a file a directory read lists that the tree does not
// hold yet: a scope that covers the directory's subtree claims it.
const unseenChild = "/a-file-added-later/x.new"

func uncoveredReads(tree repoTree, reads []laneRead, scope []string) []laneRead {
	var missing []laneRead
	for _, read := range reads {
		claimed := scopeClaims(read.path, scope)
		if tree.dirs[read.path] {
			claimed = scopeClaims(read.path+unseenChild, scope)
		}
		if !claimed {
			missing = append(missing, read)
		}
	}
	return missing
}

// readFloors sits under each kind's count on today's tree, so a kind of reader
// the census stopped seeing fails rather than shrinking the sum.
var readFloors = map[readerKind]int{
	scriptReader: 40, configReader: 2, shellReader: 8, recipeReader: 9, subMakeReads: 1, subprocessReads: 4, workflowReads: 10,
}

func TestTheFrontendLaneRunsOnAChangeToEveryPathItReads(t *testing.T) {
	t.Parallel()
	workflow := readWorkflow(t, classifierWorkflow)
	scope := filterScopes(t, workflow)[frontendTree]
	if len(scope) == 0 {
		t.Fatalf("%s declares no %q paths-filter scope; this census has nothing to judge against", classifierWorkflow, frontendTree)
	}
	census := frontendLaneReads(t, workflow)
	for _, refusal := range census.refused {
		t.Errorf("%v.\nThe census cannot tell what the reader reads there, so a change to that path could skip the frontend lane.\n"+
			"Spell the read in a form the census reads, or teach the census the form.", refusal)
	}
	for kind, floor := range readFloors {
		if census.byKind[kind] < floor {
			t.Errorf("the census found %d outside read(s) by %s readers and expects at least %d: it has stopped recognising them",
				census.byKind[kind], kind, floor)
		}
	}
	for _, read := range uncoveredReads(census.tree, census.reads, scope) {
		if read.path == "." {
			t.Errorf("%s lists the whole repository. Name the regular expressions it keeps from the listing in wholeTreeReaders.", read.reader)
			continue
		}
		t.Errorf("%s reads %s, which the %q filter in %s does not cover.\n"+
			"A pull request that changes only that path skips the frontend lane, so the reader can break and merge green.\n"+
			"Add the path, or the tree it sits in, to the %q scope.", read.reader, read.path, frontendTree, classifierWorkflow, frontendTree)
	}
}

// A planted reader of a path the scope leaves out is reported, and adding the
// path to the scope clears it.
func TestAReadTheFrontendScopeMissesIsReported(t *testing.T) {
	t.Parallel()
	const reader = "frontend/src/i18n/r.test.ts"
	source := `readFileSync(resolve(import.meta.dirname, "../../../docs/reference/copy.md"));`
	ts, err := newTSReader(plantedTree(), map[string]string{reader: source}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var reads []laneRead
	found, refused := readsOf(ts, reader, source)
	for _, read := range found {
		reads = append(reads, laneRead{reader, read})
	}
	if len(refused) > 0 {
		t.Fatalf("the planted reader was refused: %v", refused)
	}
	scope := []string{"frontend/**", "backend/api/**"}
	if missing := uncoveredReads(plantedTree(), reads, scope); len(missing) != 1 || missing[0].path != "docs/reference/copy.md" {
		t.Fatalf("a read of docs/reference/copy.md against %v reported %v, want that one read", scope, missing)
	}
	if missing := uncoveredReads(plantedTree(), reads, append(scope, "docs/reference/*.md")); len(missing) != 0 {
		t.Errorf("a scope covering docs/reference/*.md still reports %v", missing)
	}
}
