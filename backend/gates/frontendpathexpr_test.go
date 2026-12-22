// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package gates

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// maxPathValues bounds the values one path expression can take, so a join over
// several lists cannot grow without end.
const maxPathValues = 64

const maxEvalDepth = 10

// pathValue is one value of a path expression: a repository path when anchored,
// otherwise a relative path whose directory is not known.
type pathValue struct {
	path     string
	anchored bool
}

// jsImport is one name a file brings in. original is "*" for a namespace and
// "default" for a default import; module is the tracked file it names.
type jsImport struct {
	file, local, original, specifier, module string
	// reexport is an export from statement: the name passes through this file to
	// its importers. A local of "*" re-exports every name the module exports.
	reexport bool
}

type tsReader struct {
	tree      repoTree
	files     map[string]*jsFile
	imports   map[string][]jsImport
	importers map[string][]jsImport
	names     map[string]nameValues
	working   map[string]bool
	// cut counts evaluations a cycle or the depth bound stopped short. A name worked
	// out across one is not kept, so no result depends on the order of files.
	cut int
	// spawned counts the reads subprocess calls make, by reader, for the
	// subprocess floor.
	spawned map[string]int
	// opaque holds each form an evaluation met that the census cannot place.
	opaque []string
	// callers holds the texts that may run a script, read once.
	callers []callerText
	// spawnedWords holds every subprocess command, for spawnedFrom scripts.
	spawnedWords [][][]pathValue
	spawnedFrom  int
	load         func(file string) (string, error)
	unread       map[string]error
}

var (
	jsIdentifier = regexp.MustCompile(`^[A-Za-z_$][\w$]*$`)
	jsMember     = regexp.MustCompile(`^([A-Za-z_$][\w$]*)\.([A-Za-z_$][\w$]*)$`)
	jsCallee     = regexp.MustCompile(`^(?:new\s+)?([\w$.]+)\s*\(`)
	arrayFill    = regexp.MustCompile(`^(?:new\s+)?Array\(\s*(\d+)\s*\)\.fill\(([\s\S]+)\)$`)
)

var pathModules = []string{"path", "node:path", "path/posix", "node:path/posix", "url", "node:url"}

func newTSReader(tree repoTree, sources map[string]string, load func(string) (string, error)) (*tsReader, error) {
	r := &tsReader{tree: tree, files: map[string]*jsFile{}, imports: map[string][]jsImport{},
		importers: map[string][]jsImport{}, names: map[string]nameValues{}, working: map[string]bool{},
		unread: map[string]error{}, spawned: map[string]int{}}
	r.load = func(file string) (string, error) {
		if source, ok := sources[file]; ok {
			return source, nil
		}
		if load == nil {
			return "", errors.New("no source to load it from")
		}
		return load(file)
	}
	var failed []string
	for _, file := range sortedKeys(sources) {
		if r.files[file] != nil {
			continue
		}
		if err := r.add(file, sources[file]); err != nil {
			failed = append(failed, fmt.Sprintf("%s: %v", file, err))
		}
	}
	if len(failed) > 0 {
		return r, fmt.Errorf("the census cannot read %d source(s), so it cannot see their reads:\n\t%s", len(failed), strings.Join(failed, "\n\t"))
	}
	return r, nil
}

// add keeps each name already worked out as it was.
func (r *tsReader) add(file, source string) error {
	parsed, err := parseJSFile(file, source)
	if err != nil {
		return err
	}
	r.files[file] = parsed
	var failed []error
	stated := parsed.specifiers()
	for _, specifier := range stated {
		if module, _ := r.module(file, specifier); module == "" && strings.HasPrefix(specifier, ".") {
			failed = append(failed, fmt.Errorf("imports %q, which names no tracked module", specifier))
		}
	}
	bind := func(local, original, specifier string, reexport bool) {
		// The pattern also matches import text inside a string, which imports nothing.
		if module, _ := r.module(file, specifier); slices.Contains(stated, specifier) && (module != "" || !strings.HasPrefix(specifier, ".")) {
			r.addImport(jsImport{file, local, original, specifier, module, reexport})
		}
	}
	for _, imported := range parsed.importClauses() {
		bind(imported.local, imported.original, imported.from, false)
	}
	for _, exported := range parsed.reexports() {
		bind(exported.local, exported.original, exported.from, true)
	}
	for _, call := range parsed.calls {
		specifier, literal := jsStringLiteral(strings.TrimSpace(parsed.arg(call.at, 0)))
		if call.callee != "require" && call.callee != "import" || !literal {
			continue
		}
		module, _ := r.module(file, specifier)
		if module == "" && strings.HasPrefix(specifier, ".") {
			if call.callee == "require" {
				failed = append(failed, fmt.Errorf("requires %q, which names no tracked module", specifier))
			}
			continue
		}
		// An import binds the module only once awaited; until then it is a promise.
		if local, ok := parsed.declaredBefore(call.at); ok && (call.callee == "require" || parsed.tree.word(call.at-2) == "await") {
			r.addImport(jsImport{file, local, "*", specifier, module, false})
		}
		r.bindPatternImports(file, call.at, specifier, module)
	}
	return errors.Join(append(failed, r.loadImported(file))...)
}

// loadImported reads each script file imports before any name in it is worked
// out. A module it cannot read fails the census instead of holding no paths.
func (r *tsReader) loadImported(file string) error {
	var failed []error
	for _, imported := range r.imports[file] {
		module := imported.module
		if module == "" || r.files[module] != nil || r.unread[module] != nil || readerKinds[path.Ext(module)] != scriptReader {
			continue
		}
		source, err := r.load(module)
		if err == nil {
			err = r.add(module, source)
		}
		if err != nil {
			r.unread[module] = err
			failed = append(failed, fmt.Errorf("cannot load %s, which it imports: %w", module, err))
		}
	}
	return errors.Join(failed...)
}

func (r *tsReader) addImport(imported jsImport) {
	r.imports[imported.file] = append(r.imports[imported.file], imported)
	if imported.module != "" {
		r.importers[imported.module] = append(r.importers[imported.module], imported)
	}
}

// bindPatternImports binds the names a destructuring declaration takes from a
// require or an await import, as named imports.
func (r *tsReader) bindPatternImports(file string, at int, specifier, module string) {
	tr := r.files[file].tree
	assign := at - 2
	if tr.word(assign) == "await" {
		assign--
	}
	if !tr.is(assign, "=") || !tr.is(assign-1, "}") || !slices.Contains(jsDeclarers, tr.word(tr.match[assign-1]-1)) {
		return
	}
	for _, part := range tr.split(tr.match[assign-1]) {
		original, local := tr.word(part.from), tr.word(part.from)
		if tr.is(part.from+1, ":") {
			local = tr.word(part.from + 2)
		}
		if original != "" && local != "" {
			r.addImport(jsImport{file, local, original, specifier, module, false})
		}
	}
}

// importOf is the import that binds local in file, or the re-export of every
// name that passes it through from a module that declares it.
func (r *tsReader) importOf(file, local string) (jsImport, bool) {
	for _, imported := range r.imports[file] {
		if imported.local == local {
			return imported, true
		}
	}
	for _, imported := range r.imports[file] {
		if imported.local == "*" && imported.module != "" && r.declares(imported.module, local, 0) {
			return jsImport{file, local, local, imported.specifier, imported.module, true}, true
		}
	}
	return jsImport{}, false
}

// declares reports a module that declares name, or passes it through.
func (r *tsReader) declares(module, name string, depth int) bool {
	parsed := r.files[module]
	if parsed == nil || depth > maxEvalDepth {
		return false
	}
	if _, ok := parsed.initialiser(name); ok || parsed.functionNamed(name) {
		return true
	}
	for _, imported := range r.imports[module] {
		if imported.reexport && (imported.local == name || imported.local == "*" && r.declares(imported.module, name, depth+1)) {
			return true
		}
	}
	return false
}

// importedFrom matches a namespace or default binding as well as a named export.
func (r *tsReader) importedFrom(file, local string, specifiers []string) (original string, ok bool) {
	imported, found := r.importOf(file, local)
	if !found || !slices.Contains(specifiers, imported.specifier) {
		return "", false
	}
	return imported.original, true
}

// pathFunction names the node:path or node:url function a callee is: bare as
// imported, or on the module however it was bound (path.posix.join, nodePath.join).
func (r *tsReader) pathFunction(file, callee string) (string, bool) {
	known := []string{"join", "resolve", "dirname", "normalize", "fileURLToPath"}
	segments := strings.Split(callee, ".")
	method := segments[len(segments)-1]
	if !slices.Contains(known, method) {
		if original, ok := r.importedFrom(file, callee, pathModules); ok && slices.Contains(known, original) {
			return original, true
		}
		return "", false
	}
	if len(segments) == 1 {
		original, imported := r.importedFrom(file, callee, pathModules)
		return method, !imported || original == method
	}
	receiver := segments[0]
	_, aliased := r.importedFrom(file, receiver, pathModules)
	if !aliased && !slices.Contains([]string{"path", "posix", "win32", "url"}, receiver) {
		return "", false
	}
	for _, middle := range segments[1 : len(segments)-1] {
		if middle != "posix" && middle != "win32" {
			return "", false
		}
	}
	return method, true
}

func (r *tsReader) eval(file string, at int, expr string, depth int) []pathValue {
	expr = strings.TrimSpace(expr)
	for _, unwrap := range []string{".pathname", ".href", ".toString()"} {
		expr = strings.TrimSuffix(expr, unwrap)
	}
	if depth > maxEvalDepth {
		r.cut++
		return nil
	}
	if expr == "" {
		return nil
	}
	switch expr {
	case "import.meta.dirname", "__dirname":
		return []pathValue{{path.Dir(file), true}}
	case "import.meta.url", "import.meta.filename", "__filename":
		return []pathValue{{file, true}}
	case "process.cwd()":
		return []pathValue{{defaultCwds[0], true}, {defaultCwds[1], true}}
	}
	if input := processArgument.FindStringSubmatch(expr); input != nil {
		return r.callerArguments(file, input)
	}
	if processInput.MatchString(expr) {
		r.mark("a path from the environment or the command line")
		return nil
	}
	if operands := tsSplitTopLevel(expr, '+'); len(operands) > 1 {
		return r.concat(file, at, operands, depth+1)
	}
	if len(expr) > 1 && expr[0] == '`' && expr[len(expr)-1] == '`' && strings.Contains(expr, "${") {
		if values := r.evalTemplate(file, at, expr[1:len(expr)-1], depth+1); len(values) > 0 {
			return values
		}
	}
	if text, ok := jsStringLiteral(expr); ok {
		if text == "" {
			return nil
		}
		return []pathValue{{path: text}}
	}
	if joined := slashJoin.FindStringSubmatch(expr); joined != nil {
		if elements, end := callArgs(joined[1], 0); end == len(joined[1])-1 {
			return r.evalJoin(file, at, elements, depth+1)
		}
	}
	if strings.HasPrefix(expr, "[") {
		elements, end := callArgs(expr, 0)
		if end != len(expr)-1 {
			return nil
		}
		return r.union(file, at, elements, depth+1)
	}
	if jsIdentifier.MatchString(expr) {
		return r.evalName(file, at, expr, depth)
	}
	if member := jsMember.FindStringSubmatch(expr); member != nil {
		return r.evalMember(file, at, member[1], member[2], depth+1)
	}
	if repeat := stringRepeat.FindStringSubmatch(expr); repeat != nil {
		return r.evalRepeat(file, at, repeat[1], repeat[2], depth+1)
	}
	match := jsCallee.FindStringSubmatch(expr)
	if match == nil {
		return nil
	}
	args, end := callArgs(expr, len(match[0])-1)
	if end != len(expr)-1 {
		return nil
	}
	return r.evalCall(file, at, match[1], args, depth+1)
}

var (
	processInput = regexp.MustCompile(`^process\s*\.\s*(?:env|argv)\b`)
	// slashJoin is a list joined with "/", which spells a path as join does.
	slashJoin    = regexp.MustCompile(`^(\[[\s\S]*\])\.join\(\s*(["'])/["']\s*\)$`)
	stringRepeat = regexp.MustCompile(`^([\s\S]+)\.repeat\(([^()]*)\)$`)
)

// evalMember reads a namespace import's export, or a property of an object
// literal the file declares.
func (r *tsReader) evalMember(file string, at int, receiver, property string, depth int) []pathValue {
	parsed := r.files[file]
	binder, scoped, declared := parsed.bindingAt(receiver, at)
	if scoped {
		if binder.source.to > binder.source.from {
			return r.spanValues(file, binder.source, append(slices.Clone(binder.keys), property), depth)
		}
		if imported, ok := r.importOf(file, receiver); ok && imported.original == "*" {
			r.mark("a parameter that shadows an imported namespace")
		}
		return nil
	}
	if parsed.tree.word(declared.init) == "require" && parsed.tree.is(declared.init+1, "(") {
		// The module is the one this declaration requires, not an outer import it shadows.
		specifier, literal := jsStringLiteral(strings.TrimSpace(parsed.arg(declared.init+1, 0)))
		if !literal {
			r.mark("a member of a module a require names at run time")
		}
		if module, _ := r.module(file, specifier); literal && module != "" {
			return r.evalName(module, -1, property, depth)
		}
		return nil
	}
	if imported, ok := r.importOf(file, receiver); ok && declared.at < 0 && imported.original == "*" && imported.module != "" {
		return r.evalName(imported.module, -1, property, depth)
	}
	if declared.init < 0 || !parsed.tree.is(declared.init, "{") {
		return nil
	}
	for _, entry := range parsed.tree.entries(declared.init) {
		if entry.key == property {
			return r.eval(file, entry.value.from, parsed.text(entry.value.from, entry.value.to), depth)
		}
	}
	return nil
}

// A count the census cannot spell leaves the depth of the path unknown. A path
// repeated once keeps its anchor; an anchored one repeated more names no place.
func (r *tsReader) evalRepeat(file string, at int, text, count string, depth int) []pathValue {
	times, err := strconv.Atoi(strings.TrimSpace(count))
	if err != nil || times < 0 || times > maxPathValues {
		r.mark("a path repeated a number of times computed at run time")
		return nil
	}
	var out []pathValue
	for _, value := range r.eval(file, at, text, depth) {
		if value.anchored && times > 1 {
			r.mark("an anchored path repeated more than once")
			return nil
		}
		out = append(out, pathValue{strings.Repeat(value.path, times), value.anchored && times == 1})
	}
	return out
}

func (r *tsReader) union(file string, at int, exprs []string, depth int) []pathValue {
	var out []pathValue
	for _, expr := range exprs {
		out = append(out, r.eval(file, at, expr, depth)...)
	}
	return out[:min(len(out), maxPathValues)]
}

// spell crosses each value with each piece, as a template literal or a + chain does.
func spell(values []pathValue, parts []pathValue) []pathValue {
	var next []pathValue
	for _, value := range values {
		for _, part := range parts {
			if value.path == "" && !value.anchored {
				next = append(next, part)
			} else {
				next = append(next, pathValue{value.path + part.path, value.anchored})
			}
		}
	}
	return next[:min(len(next), maxPathValues)]
}

func (r *tsReader) concat(file string, at int, operands []string, depth int) []pathValue {
	values := []pathValue{{}}
	for _, operand := range operands {
		parts := r.eval(file, at, operand, depth)
		if len(parts) == 0 {
			return nil
		}
		values = spell(values, parts)
	}
	return values
}

// A substitution that cannot be evaluated leaves the template with no value.
func (r *tsReader) evalTemplate(file string, at int, inner string, depth int) []pathValue {
	values := []pathValue{{}}
	for inner != "" {
		literal, rest, substituted := strings.Cut(inner, "${")
		values = spell(values, []pathValue{{path: literal}})
		if !substituted {
			break
		}
		substitution, ok := tsBalanced("{" + rest)
		if !ok {
			return nil
		}
		parts := r.eval(file, at, substitution, depth)
		if len(parts) == 0 {
			return nil
		}
		values = spell(values, parts)
		inner = rest[len(substitution)+1:]
	}
	return values
}

// urlWrappers hand back the path they are given, as a URL or a string.
var urlWrappers = []string{"pathToFileURL", "String", "fileURLToPath"}

func (r *tsReader) evalCall(file string, at int, callee string, args []string, depth int) []pathValue {
	var out []pathValue
	if callee == "URL" {
		if len(args) < 2 {
			return r.eval(file, at, firstArg(args), depth)
		}
		for _, base := range r.eval(file, at, args[1], depth) {
			for _, rel := range r.eval(file, at, args[0], depth) {
				if base.anchored {
					out = append(out, pathValue{path.Join(path.Dir(base.path), rel.path), true})
				}
			}
		}
		return out
	}
	switch sinkName(callee) {
	case "tmpdir", "homedir":
		return []pathValue{{outsideRepository, true}}
	case "mkdtempSync", "mkdtemp":
		return r.eval(file, at, firstArg(args), depth)
	}
	if callee == "import" || callee == "require" {
		return withoutQueries(r.eval(file, at, firstArg(args), depth))
	}
	if slices.Contains(urlWrappers, sinkName(callee)) {
		return r.eval(file, at, firstArg(args), depth)
	}
	function, ok := r.pathFunction(file, callee)
	if !ok {
		return r.returnValues(file, callee, depth)
	}
	switch function {
	case "join", "resolve":
		return r.evalJoin(file, at, args, depth)
	case "dirname":
		for _, value := range r.eval(file, at, firstArg(args), depth) {
			if value.anchored {
				out = append(out, pathValue{path.Dir(value.path), true})
			}
		}
		return out
	default:
		return r.eval(file, at, firstArg(args), depth)
	}
}

// evalJoin folds join and resolve over every value each argument can take. An
// argument it cannot evaluate ends the path, and a first one leaves none.
func (r *tsReader) evalJoin(file string, at int, args []string, depth int) []pathValue {
	values := []pathValue{{}}
	for i, arg := range args {
		segments := []string{arg}
		if spread, ok := strings.CutPrefix(strings.TrimSpace(arg), "..."); ok {
			if segments, ok = r.spreadElements(file, at, spread, depth); ok && len(segments) == 0 {
				continue
			} else if !ok {
				segments = nil
			}
		}
		if len(segments) == 0 && i == 0 {
			return nil
		}
		if len(segments) == 0 {
			return r.cutShort(file, at, arg, values)
		}
		for _, segment := range segments {
			if text, ok := jsStringLiteral(strings.TrimSpace(segment)); ok && text == "" && !strings.Contains(segment, "${") {
				continue
			}
			parts := r.eval(file, at, segment, depth)
			if len(parts) == 0 && i == 0 {
				return nil
			}
			if len(parts) == 0 {
				return r.cutShort(file, at, segment, values)
			}
			var next []pathValue
			for _, value := range values {
				for _, part := range parts {
					if !part.anchored {
						part = pathValue{path.Join(value.path, part.path), value.anchored}
					}
					next = append(next, part)
				}
			}
			values = next[:min(len(next), maxPathValues)]
		}
	}
	return joinedValues(values)
}

func joinedValues(values []pathValue) []pathValue {
	var out []pathValue
	for _, value := range values {
		if value.anchored || value.path != "" && value.path != "." {
			out = append(out, value)
		}
	}
	return out
}

// partialValues is a join cut short at an argument it cannot evaluate. The
// repository root drops out: a path built on it from such a name names nothing.
func partialValues(values []pathValue) []pathValue {
	var out []pathValue
	for _, value := range joinedValues(values) {
		if path.Clean(value.path) != "." {
			out = append(out, value)
		}
	}
	return out
}

// spreadElements lists what a spread hands a call. A list it cannot spell fails
// closed: its count is unknown, so the path past it is too.
func (r *tsReader) spreadElements(file string, at int, expr string, depth int) ([]string, bool) {
	expr = strings.TrimSpace(expr)
	if fill := arrayFill.FindStringSubmatch(expr); fill != nil {
		count, err := strconv.Atoi(fill[1])
		if err != nil || count > maxPathValues {
			return nil, false
		}
		return slices.Repeat([]string{fill[2]}, count), true
	}
	if strings.HasPrefix(expr, "Array(") || strings.HasPrefix(expr, "new Array(") {
		r.mark("a path repeated a number of times computed at run time")
		return nil, false
	}
	if strings.HasPrefix(expr, "[") {
		elements, end := callArgs(expr, 0)
		return elements, end == len(expr)-1
	}
	parsed := r.files[file]
	if !jsIdentifier.MatchString(expr) || depth >= maxEvalDepth || parsed == nil {
		return nil, false
	}
	_, scoped, declared := parsed.bindingAt(expr, at)
	if scoped || declared.init < 0 {
		return nil, false
	}
	initialiser := parsed.text(declared.init, parsed.statementEnd(declared.init))
	elements, ok := r.spreadElements(file, declared.init, initialiser, depth+1)
	for _, call := range parsed.calls {
		changes := call.callee == expr+".push" || call.callee == expr+".unshift"
		switch {
		case changes && call.at >= at:
			r.mark("a list a call changes after the read, which may run before it")
			return nil, false
		case call.callee == expr+".push":
			elements = append(elements, parsed.args(call.at)...)
		case call.callee == expr+".unshift":
			elements = append(parsed.args(call.at), elements...)
		}
	}
	return elements, ok
}

func firstArg(args []string) string {
	if len(args) == 0 {
		return ""
	}
	return args[0]
}

func (r *tsReader) module(file, specifier string) (string, bool) {
	if !strings.HasPrefix(specifier, ".") {
		return "", false
	}
	return r.tree.trackedModule(path.Join(path.Dir(file), stripQuery(specifier)))
}

func stripQuery(specifier string) string {
	before, _, _ := strings.Cut(specifier, "?")
	return before
}

// A template literal that cannot be spelled reads as the directory before its
// first substitution.
func jsStringLiteral(expr string) (string, bool) {
	if len(expr) < 2 || !strings.ContainsRune("\"'`", rune(expr[0])) || expr[len(expr)-1] != expr[0] {
		return "", false
	}
	inner := expr[1 : len(expr)-1]
	if strings.ContainsRune(inner, rune(expr[0])) {
		return "", false
	}
	if before, _, templated := strings.Cut(inner, "${"); templated {
		return before[:max(strings.LastIndex(before, "/"), 0)], true
	}
	return inner, true
}

// callArgs answers -1 for the end when no bracket closes the one at open.
func callArgs(code string, open int) ([]string, int) {
	inner, ok := tsBalanced(code[open:])
	if !ok {
		return nil, -1
	}
	var args []string
	for _, item := range tsSplitTopLevel(inner, ',') {
		if strings.TrimSpace(item) != "" {
			args = append(args, item)
		}
	}
	return args, open + len(inner) + 1
}
