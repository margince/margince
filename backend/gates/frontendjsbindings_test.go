// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package gates

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

type jsFile struct {
	code  string
	tree  *tsTree
	calls []jsCall
	// binders holds each parameter, for-of name and destructured name by the name
	// it binds, with the tokens it is in scope over.
	binders map[string][]jsBinder
	// broken marks each token a line break comes before.
	broken []bool
	// declarations holds each const, let and var by the name it declares.
	declarations map[string][]jsDeclaration
}

// jsDeclaration is one const, let or var. at is its declarer token, target its
// name, init the token after its "=" or -1, and scope the block it holds the name over.
type jsDeclaration struct {
	at, target, init int
	scope            tsSpan
}

type jsCall struct {
	callee string
	// at is the token index of the call's "(".
	at int
}

type binderKind int

const (
	forOfBinder binderKind = iota
	functionBinder
	arrowBinder
	patternBinder
	// callbackBinder is a function expression's parameter, which callers the
	// census cannot name fill in.
	callbackBinder
)

// jsBinder is one place a name is bound. at is the binder's own token: "for",
// "function" or "=>"; target is the name; fallback is a default value's span.
type jsBinder struct {
	kind       binderKind
	at, target int
	from, to   int
	position   int
	fallback   tsSpan
	// source is what a for-of walks or a declaration assigns. keys is a
	// pattern's path into it: a property name, or "" for any element.
	source tsSpan
	keys   []string
}

var (
	jsDeclarers = []string{"const", "let", "var"}
	// jsStatements open a parenthesis without calling anything.
	jsStatements = []string{"if", "for", "while", "switch", "catch", "function", "return", "typeof", "await", "with"}
	jsIterators  = []string{"map", "flatMap", "forEach", "filter", "some", "every", "find", "findIndex"}
	eachTable    = regexp.MustCompile(`^(?:it|test|describe|bench)(?:\.(?:only|skip|concurrent|sequential))*\.each$`)
)

func parseJSFile(file, source string) (*jsFile, error) {
	ext := path.Ext(file)
	tokens, comments, err := tokenizeTS(source, ext == ".tsx" || ext == ".jsx")
	if err != nil {
		return nil, err
	}
	tree, err := buildTSTree(tokens)
	if err != nil {
		return nil, err
	}
	tree.comments = comments
	code := gatekit.TSWithoutComments(source)
	parsed := &jsFile{code: code, tree: tree, broken: make([]bool, len(tree.tokens))}
	for i := 1; i < len(tree.tokens); i++ {
		parsed.broken[i] = strings.Contains(code[parsed.start(i-1):parsed.start(i)], "\n")
	}
	for i := range tree.tokens {
		if !tree.is(i, "(") {
			continue
		}
		if callee, first := parsed.calleeBefore(i); callee != "" && !slices.Contains(jsStatements, tree.word(first)) && tree.word(first-1) != "function" {
			parsed.calls = append(parsed.calls, jsCall{callee, i})
		}
	}
	parsed.indexBinders()
	parsed.indexDeclarations()
	return parsed, nil
}

// A regular expression's token sits at its end, so raw moves it back.
func (f *jsFile) start(i int) int {
	if i >= len(f.tree.tokens) {
		return len(f.code)
	}
	token := f.tree.tokens[i]
	return token.pos - len(token.raw)
}

func (f *jsFile) text(from, to int) string {
	if from >= to {
		return ""
	}
	return f.code[f.start(from):f.start(to)]
}

func (f *jsFile) line(i int) int {
	return lineAt(f.code, f.start(i))
}

// calleeBefore keeps the receivers, as in path.posix.join.
func (f *jsFile) calleeBefore(i int) (string, int) {
	tr := f.tree
	first := i - 1
	if tr.word(first) == "" {
		return "", -1
	}
	for tr.is(first-1, ".") || tr.is(first-1, "?.") {
		switch receiver := first - 2; {
		case tr.word(receiver) != "":
			first = receiver
		case tr.is(receiver, ")") || tr.is(receiver, "]"):
			first = tr.match[receiver]
			if tr.word(first-1) != "" && !tr.is(first-2, ".") {
				first--
			}
		default:
			return "", -1
		}
	}
	return strings.TrimSpace(f.text(first, i)), first
}

func (f *jsFile) arg(open, position int) string {
	parts := f.tree.split(open)
	if position >= len(parts) {
		return ""
	}
	return f.text(parts[position].from, parts[position].to)
}

func (f *jsFile) args(open int) []string {
	var args []string
	for _, part := range f.tree.split(open) {
		args = append(args, f.text(part.from, part.to))
	}
	return args
}

// statementEnd is the token that ends the statement at from. That is a ";" or
// "," at its level, the bracket closing it, or a break before a new statement.
func (f *jsFile) statementEnd(from int) int {
	tr := f.tree
	for i := from; i < len(tr.tokens); i++ {
		switch {
		case i > from && f.startsStatement(i):
			return i
		case tr.match[i] > i:
			i = tr.match[i]
		case tr.is(i, ";") || tr.is(i, ",") || tr.match[i] >= 0 && tr.match[i] < i:
			return i
		}
	}
	return len(tr.tokens)
}

// startsStatement reports a line break that ends a statement with no ";". The
// token before it closes an operand, and the token after it cannot continue one.
func (f *jsFile) startsStatement(i int) bool {
	tr := f.tree
	if !f.broken[i] {
		return false
	}
	before := tr.tokens[i-1]
	closesOperand := before.kind == tkIdent && !isKeyword(before.text) || before.kind == tkString ||
		before.kind == tkTemplate || before.kind == tkNumber || tr.is(i-1, ")") || tr.is(i-1, "]") || tr.is(i-1, "}")
	return closesOperand && tr.tokens[i].kind == tkIdent && !slices.Contains([]string{"as", "satisfies", "in", "of", "instanceof"}, tr.tokens[i].text)
}

// declaration is the initialiser of the first const, let or var of that name.
func (f *jsFile) declaration(name string) (string, bool) {
	at, ok := f.initialiser(name)
	if !ok {
		return "", false
	}
	return f.text(at, f.statementEnd(at)), true
}

func (f *jsFile) initialiser(name string) (int, bool) {
	for _, declared := range f.declarations[name] {
		if declared.init >= 0 {
			return declared.init, true
		}
	}
	return -1, false
}

// assignedAfter is the token after a declarator's "=", or -1 when it has none.
func (f *jsFile) assignedAfter(from int) int {
	if end := f.declaratorEnd(from); f.tree.is(end, "=") {
		return end + 1
	}
	return -1
}

// declaratorEnd is the token that ends a declarator's target and type: its "=",
// the "," before the next declarator, or the end of the declaration. A comma
// between a type's <> arguments separates types, not declarators.
func (f *jsFile) declaratorEnd(from int) int {
	tr := f.tree
	angles := 0
	for j := from; j < len(tr.tokens); j++ {
		switch {
		case j > 0 && f.startsStatement(j):
			return j
		case tr.match[j] > j:
			j = tr.match[j]
		case tr.is(j, "<"):
			angles++
		case angles > 0 && (tr.is(j, ">") || tr.is(j, ">>") || tr.is(j, ">>>")):
			angles = max(0, angles-len(tr.tokens[j].text))
		case angles > 0 && tr.is(j, ","):
		case tr.is(j, "=") || tr.is(j, ";") || tr.is(j, ",") || tr.match[j] >= 0 || tr.word(j) == "of" || tr.word(j) == "in":
			return j
		}
	}
	return len(tr.tokens)
}

// declarators are the targets of the declaration at declarer, a name or a
// pattern each, as in `const a = x, { b } = y`.
func (f *jsFile) declarators(declarer int) []int {
	tr := f.tree
	var targets []int
	for target := declarer + 1; tr.word(target) != "" || tr.is(target, "{") || tr.is(target, "["); {
		end := f.declaratorEnd(f.afterTarget(target))
		if len(targets) > 0 && end != f.afterTarget(target) && !tr.is(f.afterTarget(target), ":") {
			break
		}
		targets = append(targets, target)
		if tr.is(end, "=") {
			end = f.statementEnd(end + 1)
		}
		if !tr.is(end, ",") {
			break
		}
		target = end + 1
	}
	return targets
}

// declarationAt is the innermost declaration of name whose block holds token at.
// A use at -1 sees only the file's own top level.
func (f *jsFile) declarationAt(name string, at int) (jsDeclaration, bool) {
	var found jsDeclaration
	ok := false
	for _, declared := range f.declarations[name] {
		if at >= declared.scope.from && at <= declared.scope.to && (!ok || declared.scope.from > found.scope.from) {
			found, ok = declared, true
		}
	}
	return found, ok
}

func (f *jsFile) indexDeclarations() {
	tr := f.tree
	f.declarations = map[string][]jsDeclaration{}
	for i := range tr.tokens {
		if !slices.Contains(jsDeclarers, tr.word(i)) {
			continue
		}
		scope := tsSpan{-1, len(tr.tokens)}
		switch block := tr.parent[i]; {
		case tr.word(i) == "var":
			scope = f.functionScope(block)
		case block >= 0 && tr.is(block, "(") && tr.word(block-1) == "for":
			scope = tsSpan{block, f.bodyEnd(tr.match[block] + 1)}
		case block >= 0:
			scope = tsSpan{block, tr.match[block]}
		}
		for _, target := range f.declarators(i) {
			if name := tr.word(target); name != "" && tr.word(target+1) != "of" && tr.word(target+1) != "in" {
				f.declarations[name] = append(f.declarations[name], jsDeclaration{at: i, target: target, init: f.assignedAfter(target + 1), scope: scope})
			}
		}
	}
}

// functionScope is the function body around block, or the whole file. A var
// holds its name there, past the if, loop or try block it sits in.
func (f *jsFile) functionScope(block int) tsSpan {
	tr := f.tree
	for ; block >= 0; block = tr.parent[block] {
		if tr.is(block, "{") && (tr.is(block-1, "=>") ||
			tr.is(block-1, ")") && !slices.Contains([]string{"if", "for", "while", "switch", "catch", "with"}, tr.word(tr.match[block-1]-1))) {
			return tsSpan{block, tr.match[block]}
		}
	}
	return tsSpan{-1, len(tr.tokens)}
}

// noDeclaration stands for a name no declaration in scope binds.
var noDeclaration = jsDeclaration{at: -1, target: -1, init: -1}

// bindingAt is what binds name at token at: the innermost binder, unless a
// declaration in a block inside the binder's scope holds at. A var in a
// function's body declares its parameter again, and hides nothing.
func (f *jsFile) bindingAt(name string, at int) (jsBinder, bool, jsDeclaration) {
	binder, scoped := f.binderAt(name, at)
	declared, ok := f.declarationAt(name, at)
	if !ok || scoped && (declared.scope.from <= binder.from || f.redeclares(declared, binder)) {
		return binder, scoped, noDeclaration
	}
	return jsBinder{}, false, declared
}

func (f *jsFile) redeclares(declared jsDeclaration, binder jsBinder) bool {
	return f.tree.word(declared.at) == "var" && declared.scope.to == binder.to && binder.source.to <= binder.source.from
}

// assignments are the values `name = value` gives the declaration owner, past
// writes a nearer binding takes. compounded reports a `name += value`, whose
// result the census cannot spell.
func (f *jsFile) assignments(name string, owner jsDeclaration) (values []int, compounded bool) {
	return f.writesTo(name, owner.target, func(i int) bool {
		_, scoped, written := f.bindingAt(name, i)
		return !scoped && written.target == owner.target
	})
}

// binderAssignments are the values `name = value` gives the name owner binds.
func (f *jsFile) binderAssignments(name string, owner jsBinder) (values []int, compounded bool) {
	return f.writesTo(name, owner.target, func(i int) bool {
		binder, scoped, _ := f.bindingAt(name, i)
		return scoped && binder.target == owner.target
	})
}

// writesTo reads each write to name at a token that owns accepts, past the
// binding's own name at target. A declaration again gives its initializer, past a type.
func (f *jsFile) writesTo(name string, target int, owns func(int) bool) (values []int, compounded bool) {
	tr := f.tree
	for i := range tr.tokens {
		if i == target || tr.word(i) != name || tr.is(i-1, ".") || tr.is(i-1, "?.") || !owns(i) {
			continue
		}
		again := slices.IndexFunc(f.declarations[name], func(declared jsDeclaration) bool { return declared.target == i })
		switch {
		case again >= 0:
			if init := f.declarations[name][again].init; init >= 0 {
				values = append(values, init)
			}
		case tr.is(i+1, "+=") || tr.is(i+1, "??=") || tr.is(i+1, "||="):
			compounded = true
		case tr.is(i+1, "="):
			values = append(values, i+2)
		}
	}
	return values, compounded
}

// declaredBefore is the name a "const x = " right before the callee of the call at
// open binds, past one await.
func (f *jsFile) declaredBefore(open int) (string, bool) {
	tr := f.tree
	first := open - 1
	if tr.word(first-1) == "await" {
		first--
	}
	if tr.is(first-1, "=") && tr.word(first-2) != "" && slices.Contains(jsDeclarers, tr.word(first-3)) {
		return tr.word(first - 2), true
	}
	return "", false
}

// specifiers is the module each import or export statement names.
func (f *jsFile) specifiers() []string {
	tr := f.tree
	var found []string
	for i := range tr.tokens {
		if word := tr.word(i); word != "import" && word != "export" || tr.is(i+1, "(") || tr.is(i-1, ".") {
			continue
		}
	clause:
		for j := i + 1; j < len(tr.tokens); j++ {
			switch {
			case tr.tokens[j].kind == tkString && (j == i+1 || tr.word(j-1) == "from"):
				found = append(found, tr.tokens[j].text)
				break clause
			case tr.is(j, "{"):
				j = tr.match[j]
				continue
			case tr.word(j) != "" || tr.is(j, "*") || tr.is(j, ","):
				continue
			}
			break clause
		}
	}
	return found
}

func (f *jsFile) regexSources() []string {
	var found []string
	for _, token := range f.tree.tokens {
		if token.raw != "" {
			found = append(found, token.raw[1:strings.LastIndexByte(token.raw, '/')])
		}
	}
	return found
}

// paramIndex answers -1 when name is not among the parameters.
func (f *jsFile) paramIndex(open int, name string) int {
	tr := f.tree
	for position, part := range tr.split(open) {
		first := part.from
		if tr.is(first, "...") {
			first++
		}
		if tr.word(first) == name {
			return position
		}
	}
	return -1
}

// evalName follows a name used at token at to what binds it there. That is the
// innermost parameter or for-of in scope, else a declaration or an import.
func (r *tsReader) evalName(file string, at int, name string, depth int) []pathValue {
	parsed := r.files[file]
	if parsed == nil {
		return nil
	}
	binder, scoped, declared := parsed.bindingAt(name, at)
	key := file + "\x00" + name
	switch {
	case scoped:
		key += "\x00" + itoaToken(binder.at)
	case declared.at >= 0:
		key += "\x00d" + itoaToken(declared.at)
	}
	if known, done := r.names[key]; done {
		r.opaque = append(r.opaque, known.opaque...)
		return known.values
	}
	if r.working[key] {
		r.cut++
		return nil
	}
	r.working[key] = true
	cut, marks := r.cut, len(r.opaque)
	var values []pathValue
	if scoped {
		values = r.binderValues(file, binder, name, depth)
	} else {
		values = r.bindings(file, name, declared, depth)
	}
	delete(r.working, key)
	if r.cut == cut {
		r.names[key] = nameValues{values, slices.Clone(r.opaque[marks:])}
	}
	return values
}

func (r *tsReader) bindings(file, name string, declared jsDeclaration, depth int) []pathValue {
	parsed := r.files[file]
	if declared.at >= 0 {
		var out []pathValue
		if declared.init >= 0 {
			out = r.eval(file, declared.init, parsed.text(declared.init, parsed.statementEnd(declared.init)), depth)
		}
		assigned, compounded := parsed.assignments(name, declared)
		if compounded {
			r.mark("a path built up across assignments")
		}
		for _, value := range assigned {
			out = append(out, r.eval(file, value, parsed.text(value, parsed.statementEnd(value)), depth)...)
		}
		return out[:min(len(out), maxPathValues)]
	}
	if imported, ok := r.importOf(file, name); ok && imported.module != "" && imported.original != "*" {
		return r.evalName(imported.module, -1, imported.original, depth+1)
	}
	return nil
}

// binderValues is what reaches a name a binder holds, its default value included.
func (r *tsReader) binderValues(file string, binder jsBinder, name string, depth int) []pathValue {
	parsed := r.files[file]
	tr := parsed.tree
	var out []pathValue
	switch binder.kind {
	case forOfBinder:
		out = r.eval(file, binder.from-1, parsed.text(binder.source.from, binder.source.to), depth)
	case functionBinder:
		out = r.callerValues(file, tr.word(binder.at+1), binder.position, depth)
	case arrowBinder:
		out = r.arrowValues(file, binder.at, name, depth)
	case patternBinder:
		out = r.patternValues(file, binder, depth)
	}
	if binder.fallback.to > binder.fallback.from {
		out = append(out, r.eval(file, binder.fallback.from, parsed.text(binder.fallback.from, binder.fallback.to), depth)...)
	}
	assigned, compounded := parsed.binderAssignments(name, binder)
	if compounded {
		r.mark("a path built up across assignments")
	}
	for _, value := range assigned {
		out = append(out, r.eval(file, value, parsed.text(value, parsed.statementEnd(value)), depth)...)
	}
	return out[:min(len(out), maxPathValues)]
}

// arrowParams is the token index of the arrow's first parameter token: its "("
// or its one bare name, past a return type.
func (f *jsFile) arrowParams(arrow int) (open int, bare bool) {
	tr := f.tree
	if tr.word(arrow-1) != "" && !tr.is(arrow-2, ":") {
		return arrow - 1, true
	}
	for i := arrow - 1; i >= 0 && i > arrow-12; i-- {
		if tr.is(i, ")") && (i == arrow-1 || tr.is(i+1, ":")) {
			return tr.match[i], false
		}
	}
	return -1, false
}

// arrowValues is what reaches the arrow's parameter name. It comes from the callers
// of the name the arrow is assigned to, the array an iteration walks, or a table.
func (r *tsReader) arrowValues(file string, arrow int, name string, depth int) []pathValue {
	parsed := r.files[file]
	tr := parsed.tree
	open, bare := parsed.arrowParams(arrow)
	position := -1
	switch {
	case open < 0:
		return nil
	case bare && tr.word(open) == name:
		position = 0
	case !bare:
		position = parsed.paramIndex(open, name)
	}
	if position < 0 {
		return nil
	}
	if name, assigned := parsed.arrowName(open); assigned {
		if name == "" {
			return nil
		}
		return r.callerValues(file, name, position, depth)
	}
	call := tr.parent[open]
	if !tr.is(call, "(") {
		return nil
	}
	if callee, _ := parsed.calleeBefore(call); callee != "" {
		dot := strings.LastIndexByte(callee, '.')
		if dot > 0 && position == 0 && slices.Contains(jsIterators, callee[dot+1:]) {
			return r.eval(file, call, callee[:dot], depth)
		}
		return nil
	}
	return r.tableValues(file, call, position, depth)
}

// tableValues reads the it.each table whose returned function is called at call.
func (r *tsReader) tableValues(file string, call, position, depth int) []pathValue {
	parsed := r.files[file]
	tr := parsed.tree
	if !tr.is(call-1, ")") {
		return nil
	}
	tableOpen := tr.match[call-1]
	if callee, _ := parsed.calleeBefore(tableOpen); !eachTable.MatchString(callee) {
		return nil
	}
	table := tr.split(tableOpen)
	if len(table) != 1 || !tr.is(table[0].from, "[") {
		return nil
	}
	var out []pathValue
	for _, row := range tr.split(table[0].from) {
		switch {
		case tr.is(row.from, "[") && tr.match[row.from] == row.to-1:
			if cells := tr.split(row.from); position < len(cells) {
				out = append(out, r.eval(file, cells[position].from, parsed.text(cells[position].from, cells[position].to), depth)...)
			}
		case position == 0:
			out = append(out, r.eval(file, row.from, parsed.text(row.from, row.to), depth)...)
		}
	}
	return out
}

// arrowName is the name an arrow whose parameters open at open is declared as.
// assigned is false for an arrow no "=" hands to a name.
func (f *jsFile) arrowName(open int) (name string, assigned bool) {
	tr := f.tree
	before := open - 1
	if tr.word(before) == "async" {
		before--
	}
	if !tr.is(before, "=") {
		return "", false
	}
	for i := before - 1; i > before-12 && i > 0; i-- {
		if slices.Contains(jsDeclarers, tr.word(i-1)) && tr.word(i) != "" {
			return tr.word(i), true
		}
	}
	return "", true
}

// callerValues is what the callers of function pass at position.
func (r *tsReader) callerValues(file, function string, position, depth int) []pathValue {
	var out []pathValue
	for _, argument := range r.passedArguments(file, function, position) {
		parsed := r.files[argument.file]
		out = append(out, r.eval(argument.file, argument.call, parsed.text(argument.span.from, argument.span.to), depth)...)
	}
	return out
}

// passedArgument is the argument one call hands a function.
type passedArgument struct {
	file string
	call int
	span tsSpan
}

// passedArguments are the arguments the callers of function hand it at
// position. They are in its own file and in each file that imports it.
func (r *tsReader) passedArguments(file, function string, position int) []passedArgument {
	var found []passedArgument
	for _, site := range r.callSites(file, function) {
		parsed := r.files[site.file]
		if parsed == nil {
			continue
		}
		for _, call := range parsed.calls {
			if parts := parsed.tree.split(call.at); call.callee == site.local && position < len(parts) {
				found = append(found, passedArgument{site.file, call.at, parts[position]})
			}
		}
	}
	return found
}

// returnValues is what a function or arrow of that name returns, in this file or
// the module it is imported from.
func (r *tsReader) returnValues(file, function string, depth int) []pathValue {
	if depth > maxEvalDepth {
		r.cut++
		return nil
	}
	parsed := r.files[file]
	if parsed == nil || !jsIdentifier.MatchString(function) {
		return nil
	}
	tr := parsed.tree
	body := -1
	for i := range tr.tokens {
		if tr.word(i) == "function" && tr.word(i+1) == function && tr.is(i+2, "(") {
			body = parsed.bodyOpen(tr.match[i+2] + 1)
			break
		}
	}
	if at, ok := parsed.initialiser(function); body < 0 && ok {
		for i := at; i < parsed.statementEnd(at); i++ {
			if !tr.is(i, "=>") {
				continue
			}
			if !tr.is(i+1, "{") {
				return r.eval(file, i+1, parsed.text(i+1, parsed.statementEnd(i+1)), depth+1)
			}
			body = i + 1
			break
		}
	}
	if body < 0 {
		if imported, ok := r.importOf(file, function); ok && imported.module != "" {
			return r.returnValues(imported.module, imported.original, depth+1)
		}
		return nil
	}
	var out []pathValue
	for i := body + 1; i < tr.match[body]; i++ {
		if tr.word(i) == "return" {
			out = append(out, r.eval(file, i+1, parsed.text(i+1, parsed.statementEnd(i+1)), depth+1)...)
		}
	}
	return out
}
