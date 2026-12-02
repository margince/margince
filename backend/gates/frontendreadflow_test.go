// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package gates

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// A path the literal or expression net finds is a read unless the census shows
// where its value ends. That is a Set, a comparison, a stdin option, the path a
// write is handed, or a declared function's parameter that reaches no read. An
// unknown call keeps the read, and so does a chain past the depth bound.

var (
	// absorbingCalls keep or compare a value; none hands a path on to a read.
	absorbingCalls = []string{"Set", "Map", "WeakSet", "WeakMap", "has", "add", "includes", "startsWith", "endsWith",
		"indexOf", "test", "localeCompare", "expect", "log", "warn", "error", "info", "debug", "set", "push", "delete"}
	// transparentCalls hand back a value built from what they are given.
	transparentCalls = []string{"concat", "slice", "replace", "replaceAll", "trim", "split", "toLowerCase", "toUpperCase",
		"padStart", "padEnd", "at", "flat", "sort", "toSorted", "reverse", "from", "values", "keys", "entries", "String"}
	// endingIterators take a callback and hand back no element of their list.
	endingIterators = []string{"forEach", "some", "every", "findIndex"}
	flowStatement   = []string{"return", "export", "throw", "yield"}
	flowConditions  = []string{"if", "while", "switch"}
)

// jsFunction is a function the tree declares: where its parameters open and the
// span of its body.
type jsFunction struct {
	file   string
	params int
	bare   bool
	body   tsSpan
}

// valueReachesRead reports whether the value spanning tokens start to end in a
// script can reach a read.
func (r *tsReader) valueReachesRead(file string, start, end int) bool {
	return r.flowReaches(file, start, end, 0, map[string]bool{})
}

func (r *tsReader) flowReaches(file string, start, end, depth int, seen map[string]bool) bool {
	parsed := r.files[file]
	tr := parsed.tree
	if depth > maxEvalDepth {
		return true
	}
	origin := start
	for {
		if reaches, settled := r.methodFlow(file, &end, depth, seen); settled {
			return reaches
		}
		p := tr.parent[start]
		switch {
		case p < 0 || parsed.isBlock(p):
			return r.statementReaches(file, start, depth, seen)
		case tr.is(p, "(") && slices.Contains(flowConditions, tr.word(p-1)):
			return false
		case tr.is(p, "(") && tr.word(p-1) == "for":
			return r.loopReaches(file, p, depth, seen)
		case tr.is(p, "("):
			if callee, first := parsed.calleeBefore(p); callee != "" {
				reaches, settled := r.callFlow(file, p, callee, start, origin, depth, seen)
				if settled {
					return reaches
				}
				start, end = first, tr.match[p]
				continue
			}
		}
		start, end = p, tr.match[p]
	}
}

// methodFlow follows a method called on the value at end, moving end past it.
func (r *tsReader) methodFlow(file string, end *int, depth int, seen map[string]bool) (reaches, settled bool) {
	parsed := r.files[file]
	tr := parsed.tree
	for tr.is(*end+1, ".") && tr.word(*end+2) != "" {
		method, open := tr.word(*end+2), *end+3
		if !tr.is(open, "(") {
			*end += 2
			continue
		}
		switch {
		case slices.Contains(absorbingCalls, method):
			return false, true
		case slices.Contains(jsIterators, method) || method == "reduce":
			if r.callbackReaches(file, open, depth, seen) {
				return true, true
			}
			if slices.Contains(endingIterators, method) {
				return false, true
			}
		case method == "join" || slices.Contains(transparentCalls, method):
		default:
			return true, true
		}
		*end = tr.match[open]
	}
	return false, false
}

// callFlow follows a value handed to a call: into a sink, a callee, or through.
func (r *tsReader) callFlow(file string, open int, callee string, at, origin, depth int, seen map[string]bool) (reaches, settled bool) {
	parsed := r.files[file]
	tr := parsed.tree
	parts := tr.split(open)
	position := slices.IndexFunc(parts, func(part tsSpan) bool { return at >= part.from && at < part.to })
	if sink, ok := r.sinkOf(file, callee); ok {
		last := len(parts) - 1
		if sink.kind == "process" && position == last && last > 0 && tr.is(parts[last].from, "{") {
			return parsed.entryKeyAt(parts[last].from, origin) == "cwd", true
		}
		return true, true
	}
	if writes, fromFS := r.writesPath(file, callee); position == 0 && writes && fromFS {
		return false, true
	}
	name := sinkName(callee)
	if eachTable.MatchString(callee) {
		return r.tableFlow(file, open, at, depth, seen), true
	}
	if slices.Contains(absorbingCalls, name) {
		return false, true
	}
	if _, known := r.pathFunction(file, callee); known || slices.Contains(urlWrappers, name) || name == "URL" ||
		slices.Contains(transparentCalls, name) || slices.Contains(jsIterators, name) || name == "join" {
		return false, false
	}
	if function, ok := r.declaredFunction(file, callee, 0); ok && position >= 0 {
		return r.paramReaches(function, position, depth+1, seen), true
	}
	return true, true
}

// tableFlow follows a value in an it.each table to the test callback it feeds.
func (r *tsReader) tableFlow(file string, open, at, depth int, seen map[string]bool) bool {
	parsed := r.files[file]
	tr := parsed.tree
	run := tr.match[open] + 1
	if !tr.is(run, "(") {
		return true
	}
	parts := tr.split(run)
	callback, ok := parsed.functionAt(file, parts[len(parts)-1].from)
	if !ok {
		return true
	}
	position := 0
	for _, row := range tr.split(open) {
		if at >= row.from && at < row.to && tr.is(row.from, "[") {
			position = max(0, slices.IndexFunc(tr.split(row.from), func(cell tsSpan) bool { return at >= cell.from && at < cell.to }))
		}
	}
	return r.paramReaches(callback, position, depth+1, seen)
}

// callbackReaches follows an iterator's callback: its first parameter holds each
// element of the list the value is.
func (r *tsReader) callbackReaches(file string, open, depth int, seen map[string]bool) bool {
	parts := r.files[file].tree.split(open)
	if len(parts) == 0 {
		return false
	}
	if callback, ok := r.files[file].functionAt(file, parts[0].from); ok {
		return r.paramReaches(callback, 0, depth+1, seen)
	}
	if function, ok := r.declaredFunction(file, strings.TrimSpace(r.files[file].text(parts[0].from, parts[0].to)), 0); ok {
		return r.paramReaches(function, 0, depth+1, seen)
	}
	return true
}

// loopReaches follows a for-of over the value to the name it binds.
func (r *tsReader) loopReaches(file string, open, depth int, seen map[string]bool) bool {
	parsed := r.files[file]
	tr := parsed.tree
	target := open + 2
	if !slices.Contains(jsDeclarers, tr.word(open+1)) || tr.word(target) == "" {
		return true
	}
	return r.nameReaches(file, tr.word(target), tsSpan{open, parsed.bodyEnd(tr.match[open]+1) + 1}, true, depth+1, seen)
}

// statementReaches follows a value that ends a statement. A returned or exported
// value leaves, a declared or assigned one is followed by name, and any other is kept.
func (r *tsReader) statementReaches(file string, at, depth int, seen map[string]bool) bool {
	parsed := r.files[file]
	tr := parsed.tree
	first := parsed.statementStart(at)
	switch {
	case slices.Contains(flowStatement, tr.word(first)):
		return true
	case slices.Contains(jsDeclarers, tr.word(first)) && tr.word(first+1) != "" && tr.is(first+2, "="):
		return r.nameReaches(file, tr.word(first+1), parsed.scopeAfter(first), true, depth+1, seen)
	case tr.word(first) != "" && tr.is(first+1, "="):
		return r.nameReaches(file, tr.word(first), parsed.scopeAfter(first), true, depth+1, seen)
	case tr.is(first-1, "=>"):
		return true
	}
	return true
}

// nameReaches follows each use of name within scope. A name with no use keeps
// the read when unused is set; a parameter no line uses reads nothing.
func (r *tsReader) nameReaches(file, name string, scope tsSpan, unused bool, depth int, seen map[string]bool) bool {
	key := fmt.Sprintf("%s\x00%s\x00%d", file, name, scope.from)
	if seen[key] {
		return false
	}
	seen[key] = true
	parsed := r.files[file]
	uses := parsed.usesOf(name, scope)
	if len(uses) == 0 {
		return unused
	}
	for _, use := range uses {
		if r.flowReaches(file, use, use, depth, seen) {
			return true
		}
	}
	return false
}

// paramReaches reports whether a function's parameter at position reaches a read.
func (r *tsReader) paramReaches(function jsFunction, position, depth int, seen map[string]bool) bool {
	if depth > maxEvalDepth {
		return true
	}
	name, ok := r.files[function.file].paramAt(function, position)
	if !ok {
		return true
	}
	return r.nameReaches(function.file, name, function.body, false, depth, seen)
}

// paramAt is the name a function binds at position: a rest parameter holds
// every position from its own.
func (f *jsFile) paramAt(function jsFunction, position int) (string, bool) {
	tr := f.tree
	if function.bare {
		return tr.word(function.params), position == 0
	}
	for index, part := range tr.split(function.params) {
		if tr.is(part.from, "...") && index <= position {
			return tr.word(part.from + 1), tr.word(part.from+1) != ""
		}
		if index == position {
			return tr.word(part.from), tr.word(part.from) != ""
		}
	}
	return "", false
}

// declaredFunction is the function a callee names: declared in the file, held
// by a constant, or imported from a module the census parsed.
func (r *tsReader) declaredFunction(file, callee string, depth int) (jsFunction, bool) {
	parsed := r.files[file]
	if parsed == nil || depth > maxEvalDepth {
		return jsFunction{}, false
	}
	tr := parsed.tree
	if receiver, method, dotted := strings.Cut(callee, "."); dotted {
		if imported, ok := r.importOf(file, receiver); ok && imported.original == "*" && imported.module != "" {
			return r.declaredFunction(imported.module, method, depth+1)
		}
		return jsFunction{}, false
	}
	if !jsIdentifier.MatchString(callee) {
		return jsFunction{}, false
	}
	for i := range tr.tokens {
		if tr.word(i) == "function" && tr.word(i+1) == callee && tr.is(i+2, "(") {
			open := parsed.bodyOpen(tr.match[i+2] + 1)
			return jsFunction{file, i + 2, false, tsSpan{open, parsed.bodyEnd(open)}}, open > 0
		}
	}
	if start, ok := parsed.initialiser(callee); ok {
		return parsed.functionAt(file, start)
	}
	if imported, ok := r.importOf(file, callee); ok && imported.module != "" && imported.original != "*" {
		return r.declaredFunction(imported.module, imported.original, depth+1)
	}
	return jsFunction{}, false
}

// functionAt reads the function expression or arrow that starts at token start.
func (f *jsFile) functionAt(file string, start int) (jsFunction, bool) {
	tr := f.tree
	if tr.word(start) == "async" {
		start++
	}
	if tr.word(start) == "function" {
		open := start + 1
		if tr.word(open) != "" {
			open++
		}
		if !tr.is(open, "(") {
			return jsFunction{}, false
		}
		body := f.bodyOpen(tr.match[open] + 1)
		return jsFunction{file, open, false, tsSpan{body, f.bodyEnd(body)}}, body > 0
	}
	for i, end := start, f.statementEnd(start); i < end; i++ {
		if !tr.is(i, "=>") {
			continue
		}
		open, bare := f.arrowParams(i)
		if open != start {
			return jsFunction{}, false
		}
		end := f.bodyEnd(i + 1)
		if !tr.is(i+1, "{") {
			end--
		}
		return jsFunction{file, open, bare, tsSpan{i + 1, end}}, true
	}
	return jsFunction{}, false
}

var templateName = regexp.MustCompile(`[A-Za-z_$][\w$]*`)

// usesOf returns the tokens in scope that read name: the name, not a property
// or a key, and a template whose substitutions name it.
func (f *jsFile) usesOf(name string, scope tsSpan) []int {
	tr := f.tree
	var uses []int
	for i := max(scope.from, 0); i <= min(scope.to, len(tr.tokens)-1); i++ {
		token := tr.tokens[i]
		switch {
		case token.kind == tkTemplate && token.computed:
			raw := f.text(i, i+1)
			for _, substitution := range strings.Split(raw, "${")[1:] {
				if slices.Contains(templateName.FindAllString(substitution, -1), name) {
					uses = append(uses, i)
					break
				}
			}
		case tr.word(i) == name && !tr.is(i-1, ".") && !tr.is(i-1, "?.") && !(tr.is(i+1, ":") && tr.is(tr.parent[i], "{")):
			if slices.Contains(jsDeclarers, tr.word(i-1)) {
				continue
			}
			uses = append(uses, i)
		}
	}
	return uses
}

// isBlock tells a brace that opens a block from one that opens an object.
func (f *jsFile) isBlock(open int) bool {
	tr := f.tree
	return tr.is(open, "{") && (open == 0 || tr.is(open-1, ")") || tr.is(open-1, "=>") || tr.is(open-1, "{") ||
		tr.is(open-1, "}") || tr.is(open-1, ";") || slices.Contains([]string{"else", "do", "try", "finally"}, tr.word(open-1)))
}

// statementStart is the first token of the statement that holds token at.
func (f *jsFile) statementStart(at int) int {
	tr := f.tree
	for j := at - 1; j >= 0; j-- {
		switch {
		case tr.is(j, ";") || tr.match[j] > j || tr.is(j, "}") && f.isBlock(tr.match[j]):
			return j + 1
		case tr.match[j] >= 0 && tr.match[j] < j:
			j = tr.match[j]
		case f.startsStatement(j + 1):
			return j + 1
		}
	}
	return 0
}

// scopeAfter is the rest of the block a statement at first sits in.
func (f *jsFile) scopeAfter(first int) tsSpan {
	tr := f.tree
	if block := tr.parent[first]; block >= 0 {
		return tsSpan{first, tr.match[block]}
	}
	return tsSpan{first, len(tr.tokens) - 1}
}

// entryKeyAt is the key of the object entry at open that holds token at.
func (f *jsFile) entryKeyAt(open, at int) string {
	for _, entry := range f.tree.entries(open) {
		if at >= entry.value.from && at < entry.value.to {
			return entry.key
		}
	}
	return ""
}

// expressionEnd is the last token of the call chain that starts at token at.
func (f *jsFile) expressionEnd(at int) int {
	tr := f.tree
	j := at
	for j < len(tr.tokens) {
		switch {
		case tr.match[j] > j:
			j = tr.match[j] + 1
		case tr.word(j) != "" || tr.is(j, ".") || tr.is(j, "?."):
			j++
		default:
			return max(at, j-1)
		}
	}
	return max(at, j-1)
}
