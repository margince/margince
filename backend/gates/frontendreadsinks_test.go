// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package gates

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
)

var (
	fsReads = []string{"readFileSync", "readFile", "existsSync", "statSync", "lstatSync", "createReadStream", "readdirSync", "readdir", "opendirSync", "globSync", "globbySync", "glob", "globby", "fastGlob", "fg"}
	// fsWrites take the path they write or remove first, or second for fsLinks,
	// whose first is the target. Any other function of an fs module reads it.
	fsWrites = []string{"writeFileSync", "writeFile", "appendFileSync", "appendFile", "mkdirSync", "mkdir", "mkdtempSync", "mkdtemp",
		"rmSync", "rm", "rmdirSync", "rmdir", "unlinkSync", "unlink", "symlinkSync", "symlink", "chmodSync", "chmod",
		"utimesSync", "utimes", "truncateSync", "truncate", "createWriteStream", "writeSync", "write", "closeSync", "close"}
	fsLinks      = []string{"symlinkSync", "symlink"}
	fsModules    = []string{"fs", "node:fs", "fs/promises", "node:fs/promises"}
	moduleCalls  = []string{"import", "require", "mock", "importActual", "require.resolve", "import.meta.resolve", "Worker"}
	processCalls = []string{"execFileSync", "execFile", "spawnSync", "spawn", "execSync", "exec", "execaSync", "execa", "execaCommand", "execaCommandSync", "fork"}
	// commandStrings take one string a shell splits into words.
	commandStrings = []string{"execSync", "exec", "execaCommand", "execaCommandSync"}
	// writeCommands make or remove the paths they are handed; they read none.
	writeCommands = []string{"mkdir", "rm", "rmdir", "touch", "ln", "chmod"}
	// copyCommands read each path they are handed but the destination.
	copyCommands = []string{"cp", "install", "mv"}
)

// sinkName is the function a call reaches: fs.readFileSync and readFileSync are
// both readFileSync, fg.sync is fg.
func sinkName(callee string) string {
	segments := strings.Split(callee, ".")
	last := segments[len(segments)-1]
	if last == "sync" && len(segments) > 1 {
		return segments[len(segments)-2]
	}
	return last
}

var processModules = []string{"child_process", "node:child_process", "execa"}

// A relative fs path resolves against the process's directory. That is frontend/
// under vitest and pnpm, and the repository root under make.
var defaultCwds = []string{frontendTree, "."}

type scriptSink struct {
	kind, function string
}

// sinkOf names the read a call makes, whatever name an import or an alias gave
// its function.
func (r *tsReader) sinkOf(file, callee string) (scriptSink, bool) {
	if sink, ok := r.directSink(file, callee); ok {
		return sink, true
	}
	parsed := r.files[file]
	for range 3 {
		alias, ok := "", false
		if parsed != nil && jsIdentifier.MatchString(callee) {
			alias, ok = parsed.declaration(callee)
		}
		if !ok {
			return scriptSink{}, false
		}
		callee = strings.TrimSpace(alias)
		if inner := promisified.FindStringSubmatch(callee); inner != nil {
			callee = inner[1]
		}
		if sink, ok := r.directSink(file, callee); ok {
			return sink, true
		}
	}
	return scriptSink{}, false
}

var promisified = regexp.MustCompile(`^(?:util\.)?promisify\(\s*([\w$.]+)\s*\)$`)

func (r *tsReader) directSink(file, callee string) (scriptSink, bool) {
	name := sinkName(callee)
	if function, ok := r.moduleFunction(file, callee, processModules); ok && slices.Contains(processCalls, function) {
		return scriptSink{"process", function}, true
	}
	function, fromFS := r.moduleFunction(file, callee, fsModules)
	switch {
	case slices.Contains(moduleCalls, callee) || slices.Contains(moduleCalls, name) && !fromFS:
		return scriptSink{"module", name}, true
	case strings.HasSuffix(callee, "meta.glob"):
		return scriptSink{"glob", name}, true
	case callee == "process.chdir":
		return scriptSink{"chdir", name}, true
	case fromFS && !slices.Contains(fsWrites, function) || !fromFS && slices.Contains(fsReads, name):
		return scriptSink{"fs", function}, true
	}
	return scriptSink{}, false
}

// moduleFunction is the export of modules that callee calls. The export may be
// imported by name, renamed, or reached through a namespace or default binding.
func (r *tsReader) moduleFunction(file, callee string, modules []string) (string, bool) {
	receiver, method, dotted := strings.Cut(callee, ".")
	if !dotted {
		original, ok := r.importedFrom(file, callee, modules)
		return original, ok && original != "*" && original != "default"
	}
	original, ok := r.importedFrom(file, receiver, modules)
	return sinkName(method), ok && (original == "*" || original == "default" || original == "promises") && method != ""
}

// scriptReads are the paths a TypeScript or JavaScript reader hands to an fs
// call, an import, a glob or a subprocess. "." stands for the whole repository.
// refused names each call whose reads the census cannot place.
func (r *tsReader) scriptReads(file string) (reads []string, refused []error) {
	parsed := r.files[file]
	if parsed == nil {
		return nil, nil
	}
	found := map[string]bool{}
	place := func(values []pathValue, anchors []string) {
		for _, value := range values {
			switch {
			case value.anchored && path.Clean(value.path) == ".":
				found["."] = true
			case value.anchored:
				for _, read := range r.tree.resolveRead(value.path, []string{"."}) {
					found[read] = true
				}
			default:
				for _, read := range r.tree.resolveRead(value.path, anchors) {
					found[read] = true
				}
			}
		}
	}
	here := []string{path.Dir(file)}
	for _, specifier := range parsed.specifiers() {
		place([]pathValue{{path: stripQuery(specifier)}}, here)
	}
	spawned := 0
	for _, call := range parsed.calls {
		sink, ok := r.sinkOf(file, call.callee)
		if !ok {
			continue
		}
		args := parsed.args(call.at)
		marks, before := len(r.opaque), len(found)
		var unplaced bool
		switch sink.kind {
		case "chdir":
			r.mark("a change of the working directory, which moves every relative read after it")
		case "module", "glob":
			values := withoutQueries(r.eval(file, call.at, firstArg(args), 0))
			if call.callee == "Worker" {
				place(values, defaultCwds)
			} else {
				place(values, here)
			}
			unplaced = len(values) == 0
		case "fs":
			anchors := defaultCwds
			if len(args) > 1 {
				if cwds := r.cwdValues(file, call.at, args[1]); len(cwds) > 0 {
					anchors = cwds
				}
			}
			values := r.eval(file, call.at, firstArg(args), 0)
			place(values, anchors)
			unplaced = len(values) == 0
		case "process":
			r.processReads(file, call.at, sink.function, args, place)
			spawned += len(found) - before
		}
		if unplaced {
			place(r.guessValues(file, call.at, firstArg(args)), defaultCwds)
			if form := parsed.unboundArgument(r, file, call.at, firstArg(args)); form != "" {
				r.mark(form)
			}
		}
		if len(r.opaque) > marks {
			refused = append(refused, readRefusal{fmt.Sprintf("%s:%d", file, parsed.line(call.at)), r.opaque[marks]})
		}
	}
	r.spawned[file] = spawned
	refused = append(refused, r.templateRefusals(file)...)
	return sortedKeys(found), refused
}

func withoutQueries(values []pathValue) []pathValue {
	out := make([]pathValue, len(values))
	for i, value := range values {
		out[i] = pathValue{stripQuery(value.path), value.anchored}
	}
	return out
}

func (r *tsReader) cwdValues(file string, at int, options string) []string {
	body, ok := tsBalanced(strings.TrimSpace(options))
	if !ok || !strings.HasPrefix(strings.TrimSpace(options), "{") {
		return nil
	}
	var cwds []string
	for _, value := range r.eval(file, at, tsLiteralEntries(body)["cwd"], 0) {
		if value.anchored {
			cwds = append(cwds, path.Clean(value.path))
		}
	}
	return cwds
}

// processReads places what a subprocess reads. A listing reads what it lists;
// any other command reads the directory it runs in and each path it is handed.
func (r *tsReader) processReads(file string, at int, callee string, args []string, place func([]pathValue, []string)) {
	commands, tail, options := r.processCommands(file, at, callee, args)
	cwds := r.cwdValues(file, at, options)
	anchors := cwds
	if len(anchors) == 0 {
		anchors = defaultCwds
	}
	if len(commands) == 0 {
		// A command the census cannot spell still runs in its directory on its arguments.
		for _, arg := range tail {
			place(arg, anchors)
		}
		for _, cwd := range cwds {
			place([]pathValue{{cwd, true}}, nil)
		}
	}
	for _, command := range commands {
		words := make([]string, len(command))
		for i, arg := range command {
			if len(arg) == 1 && (i == 0 || !arg[0].anchored) {
				words[i] = arg[0].path
			}
		}
		if writesOnly(words) {
			continue
		}
		if command[0][0].anchored || callee == "fork" {
			place(command[0], anchors)
		}
		if slices.Contains(copyCommands, words[0]) && len(words) > 2 {
			drop := copyDestination(words)
			command, words = withoutIndices(command, drop), withoutIndices(words, drop)
		}
		for i, arg := range command[1:] {
			if words[i+1] == "" {
				place(arg, anchors)
			}
		}
		listed, listing := listedPaths(words)
		for _, cwd := range cwds {
			if !listing || len(listed) == 0 {
				place([]pathValue{{cwd, true}}, nil)
			}
		}
		for _, word := range listed {
			place([]pathValue{{path: word}}, anchors)
		}
	}
}

// processCommands is each command a call can run, one per value its command takes.
// A loop may hand one call several.
func (r *tsReader) processCommands(file string, at int, callee string, args []string) (commands [][][]pathValue, tail [][]pathValue, options string) {
	rest := args[min(1, len(args)):]
	if slices.Contains(commandStrings, callee) {
		for _, value := range r.eval(file, at, firstArg(args), 0) {
			var command [][]pathValue
			for _, word := range strings.Fields(value.path) {
				command = append(command, []pathValue{{path: word}})
			}
			if len(command) > 0 {
				commands = append(commands, command)
			}
		}
		return commands, nil, firstArg(rest)
	}
	if len(rest) > 0 && strings.HasPrefix(strings.TrimSpace(rest[0]), "[") {
		elements, _ := callArgs(strings.TrimSpace(rest[0]), 0)
		for i, element := range elements {
			values, listed := r.argumentValues(file, at, element)
			if !listed && i < len(elements)-1 {
				r.mark("a spread the census cannot list, so each argument after it may sit elsewhere")
			}
			tail = append(tail, values...)
		}
		rest = rest[1:]
	}
	for _, value := range r.eval(file, at, firstArg(args), 0) {
		commands = append(commands, append([][]pathValue{{value}}, tail...))
	}
	return commands, tail, firstArg(rest)
}

// argumentValues is each argument an element of a list hands a command. listed
// is false for a spread whose count of arguments the census cannot tell.
func (r *tsReader) argumentValues(file string, at int, element string) (values [][]pathValue, listed bool) {
	spread, isSpread := strings.CutPrefix(strings.TrimSpace(element), "...")
	if !isSpread {
		return [][]pathValue{r.eval(file, at, element, 0)}, true
	}
	elements, ok := r.spreadElements(file, at, spread, 0)
	if !ok {
		return nil, false
	}
	for _, item := range elements {
		values = append(values, r.eval(file, at, item, 0))
	}
	return values, true
}

// A cluster ending in t takes the next word as its directory. A t with more after
// it holds the directory itself, as getopt reads -tdir. getopt also takes any
// unambiguous start of a long option, as --target for --target-directory.
var (
	targetOption   = regexp.MustCompile(`^-[A-Za-z]*t$`)
	attachedTarget = regexp.MustCompile(`^-[A-Za-z]*t.`)
)

func longTarget(word string) (name string, attached bool) {
	name, _, attached = strings.Cut(word, "=")
	if len(name) < len("--t") || !strings.HasPrefix("--target-directory", name) {
		return "", false
	}
	return name, attached
}

// copyDestination is the index of each word a copy writes: the directory -t names,
// or else its last word.
func copyDestination(words []string) []int {
	for i, word := range words {
		long, attached := longTarget(word)
		switch {
		case (targetOption.MatchString(word) || long != "" && !attached) && i+1 < len(words):
			return []int{i, i + 1}
		case attachedTarget.MatchString(word) || attached:
			return []int{i}
		}
	}
	return []int{len(words) - 1}
}

// writesOnly reports a command that makes or removes paths, as install -d makes
// directories.
func writesOnly(words []string) bool {
	return slices.Contains(writeCommands, words[0]) ||
		words[0] == "install" && (slices.Contains(words, "-d") || slices.Contains(words, "--directory"))
}

func withoutIndices[T any](items []T, drop []int) []T {
	var kept []T
	for i, item := range items {
		if !slices.Contains(drop, i) {
			kept = append(kept, item)
		}
	}
	return kept
}

// listedPaths is the pathspecs a listing command names; listing is false for any
// other command, whose path-shaped arguments are its reads instead.
func listedPaths(words []string) (paths []string, listing bool) {
	if len(words) == 0 {
		return nil, false
	}
	command, rest := words[0], words[1:]
	switch {
	case command == "git" && len(rest) > 0 && (rest[0] == "ls-files" || rest[0] == "grep"):
		afterDashes := false
		for _, word := range rest[1:] {
			switch {
			case word == "--":
				afterDashes = true
			case afterDashes || rest[0] == "ls-files" && word != "" && !strings.HasPrefix(word, "-"):
				paths = append(paths, word)
			}
		}
		return paths, true
	case command == "find":
		for _, word := range rest {
			if word == "" || strings.HasPrefix(word, "-") || strings.HasPrefix(word, "(") || word == "!" {
				break
			}
			paths = append(paths, word)
		}
		return paths, true
	}
	for i, word := range rest {
		if strings.Contains(word, "/") && !strings.HasPrefix(word, "-") && (i == 0 || rest[i-1] != "-o") {
			paths = append(paths, word)
		}
	}
	return paths, false
}

var (
	markupPath = regexp.MustCompile(`(?:@import\s+(?:url\()?|url\(|\b(?:src|href)\s*=\s*)\s*["']?([^"')\s;>]+)`)
	// markupSources are a srcset list, a CSS module's composes, and a Sass @use
	// or @forward. Each names several paths, or a module of styles.
	markupSources = regexp.MustCompile(`\bsrcset\s*=\s*["']([^"']+)["']|\bcomposes\s*:[^;]*?\bfrom\s+["']([^"']+)["']|@(?:use|forward)\s+["']([^"']+)["']`)
)

// markupReads are the escapes a stylesheet, page or MDX file names, relative to
// its own directory. A Sass module may drop its file's ending and its "_".
func markupReads(tree repoTree, file, source string) []string {
	var rels []string
	for _, match := range markupPath.FindAllStringSubmatch(source, -1) {
		rels = append(rels, match[1])
	}
	for _, match := range markupSources.FindAllStringSubmatch(source, -1) {
		for candidate := range strings.SplitSeq(match[1], ",") {
			if fields := strings.Fields(candidate); len(fields) > 0 {
				rels = append(rels, fields[0])
			}
		}
		rels = append(rels, match[2])
		if module := match[3]; module != "" {
			rels = append(rels, module, module+".scss", path.Join(path.Dir(module), "_"+path.Base(module)+".scss"), module+".css")
		}
	}
	if path.Ext(file) == ".mdx" {
		for _, imported := range tsImports(source) {
			rels = append(rels, imported.from)
		}
	}
	var found []string
	for _, rel := range rels {
		if !strings.HasPrefix(rel, ".") {
			continue
		}
		found = append(found, tree.resolveRead(stripQuery(rel), []string{path.Dir(file)})...)
	}
	return found
}
