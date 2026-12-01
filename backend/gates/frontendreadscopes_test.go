// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package gates

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
)

// nameValues is a name worked out once, with the forms it met that the census
// cannot place. A later use of the name then refuses as the first did.
type nameValues struct {
	values []pathValue
	opaque []string
}

func itoaToken(i int) string { return strconv.Itoa(i) }

// binderAt is the innermost binder of name whose scope holds token at.
func (f *jsFile) binderAt(name string, at int) (jsBinder, bool) {
	var found jsBinder
	ok := false
	for _, binder := range f.binders[name] {
		if at >= binder.from && at <= binder.to && (!ok || binder.from >= found.from) {
			found, ok = binder, true
		}
	}
	return found, ok
}

func (f *jsFile) indexBinders() {
	tr := f.tree
	f.binders = map[string][]jsBinder{}
	for i := range tr.tokens {
		switch {
		case tr.word(i) == "for" && tr.is(i+1, "(") && slices.Contains(jsDeclarers, tr.word(i+2)) && tr.word(i+4) == "of":
			f.bindTarget(i+3, jsBinder{kind: forOfBinder, at: i, from: i, to: f.bodyEnd(tr.match[i+1] + 1)})
		case tr.word(i) == "function" && tr.word(i+1) != "" && tr.is(i+2, "("):
			f.bindParams(i+2, jsBinder{kind: functionBinder, at: i, from: i + 2, to: f.bodyEnd(f.bodyOpen(tr.match[i+2] + 1))})
		case tr.word(i) == "function" && tr.is(i+1, "("):
			f.bindParams(i+1, jsBinder{kind: callbackBinder, at: i, from: i + 1, to: f.bodyEnd(f.bodyOpen(tr.match[i+1] + 1))})
		case tr.is(i, "=>"):
			open, bare := f.arrowParams(i)
			scope := jsBinder{kind: arrowBinder, at: i, from: open, to: f.bodyEnd(i + 1)}
			switch {
			case open < 0:
			case bare:
				f.bind(tr.word(open), scope)
			default:
				f.bindParams(open, scope)
			}
		case slices.Contains(jsDeclarers, tr.word(i)) && (tr.is(i+1, "{") || tr.is(i+1, "[")) && tr.is(tr.match[i+1]+1, "="):
			scope := jsBinder{kind: patternBinder, at: i, from: 0, to: len(tr.tokens)}
			if block := tr.parent[i]; block >= 0 {
				scope.from, scope.to = block, tr.match[block]
			}
			f.bindPattern(i+1, scope)
		}
	}
}

func (f *jsFile) bind(name string, binder jsBinder) {
	if name != "" {
		f.binders[name] = append(f.binders[name], binder)
	}
}

func (f *jsFile) bindParams(open int, scope jsBinder) {
	tr := f.tree
	for position, part := range tr.split(open) {
		first := part.from
		if tr.is(first, "...") {
			first++
		}
		binder := scope
		binder.position = position
		if eq := f.topLevel(first+1, part.to, "="); eq > 0 {
			binder.fallback = tsSpan{eq + 1, part.to}
		}
		if tr.is(first, "{") || tr.is(first, "[") {
			binder.kind = patternBinder
			f.bindPattern(first, binder)
			continue
		}
		f.bind(tr.word(first), binder)
	}
}

func (f *jsFile) bindTarget(target int, scope jsBinder) {
	if f.tree.is(target, "{") || f.tree.is(target, "[") {
		scope.kind = patternBinder
		f.bindPattern(target, scope)
		return
	}
	f.bind(f.tree.word(target), scope)
}

// bindPattern binds each name a destructuring pattern holds: `name`,
// `key: name`, either with `= default`, and nested patterns.
func (f *jsFile) bindPattern(open int, scope jsBinder) {
	tr := f.tree
	for _, part := range tr.split(open) {
		target := part.from
		if tr.is(target, "...") {
			target++
		} else if tr.is(open, "{") && tr.is(target+1, ":") {
			target += 2
		}
		binder := scope
		binder.kind, binder.fallback = patternBinder, tsSpan{}
		if tr.is(target+1, "=") {
			binder.fallback = tsSpan{target + 2, part.to}
		}
		if tr.is(target, "{") || tr.is(target, "[") {
			f.bindPattern(target, binder)
			continue
		}
		f.bind(tr.word(target), binder)
	}
}

func (f *jsFile) topLevel(from, to int, text string) int {
	tr := f.tree
	for i := from; i < to; i++ {
		switch {
		case tr.match[i] > i:
			i = tr.match[i]
		case tr.is(i, text):
			return i
		}
	}
	return -1
}

// bodyOpen is the "{" a function's body opens with, past a return type.
func (f *jsFile) bodyOpen(from int) int {
	for i := from; i < len(f.tree.tokens); i++ {
		switch {
		case f.tree.is(i, "{"):
			return i
		case f.tree.is(i, ";"):
			return -1
		}
	}
	return -1
}

func (f *jsFile) bodyEnd(open int) int {
	switch {
	case open < 0 || open >= len(f.tree.tokens):
		return -1
	case f.tree.is(open, "{"):
		return f.tree.match[open]
	}
	return f.statementEnd(open)
}

// mark notes a form an evaluation met that the census cannot place. The sink
// whose argument met it refuses its reader.
func (r *tsReader) mark(form string) {
	r.opaque = append(r.opaque, form)
}

// patternValues is what a destructuring declaration gives name: any element of
// a list, or the property of an object the census can spell. A parameter's
// pattern holds what its callers pass, which no pattern here names.
func (r *tsReader) patternValues(file string, binder jsBinder, name string, depth int) []pathValue {
	parsed := r.files[file]
	tr := parsed.tree
	open := binder.at + 1
	if !slices.Contains(jsDeclarers, tr.word(binder.at)) || !tr.is(open, "{") && !tr.is(open, "[") || !tr.is(tr.match[open]+1, "=") {
		return nil
	}
	source := tr.match[open] + 2
	if tr.is(open, "[") {
		return r.eval(file, source, parsed.text(source, parsed.statementEnd(source)), depth)
	}
	key := name
	for _, part := range tr.split(open) {
		if tr.is(part.from+1, ":") && tr.word(part.from+2) == name {
			key = tr.word(part.from)
		}
	}
	if tr.is(source, "{") {
		for _, entry := range tr.entries(source) {
			if entry.key == key {
				return r.eval(file, entry.value.from, parsed.text(entry.value.from, entry.value.to), depth)
			}
		}
		return nil
	}
	return r.evalMember(file, source, tr.word(source), key, depth)
}

// reexports are the names an export from statement passes through. A plain
// export * re-exports under the local "*"; export * as ns binds ns to the module.
func (f *jsFile) reexports() []tsBoundImport {
	tr := f.tree
	var found []tsBoundImport
	for i := range tr.tokens {
		if tr.word(i) != "export" {
			continue
		}
		clause := i + 1
		if tr.word(clause) == "type" {
			clause++
		}
		switch {
		case tr.is(clause, "{") && tr.word(tr.match[clause]+1) == "from" && tr.tokens[min(tr.match[clause]+2, len(tr.tokens)-1)].kind == tkString:
			from := tr.tokens[tr.match[clause]+2].text
			for spec := range strings.SplitSeq(f.text(clause+1, tr.match[clause]), ",") {
				fields := strings.Fields(strings.TrimPrefix(strings.TrimSpace(spec), "type "))
				switch {
				case len(fields) == 1:
					found = append(found, tsBoundImport{fields[0], fields[0], from})
				case len(fields) == 3 && fields[1] == "as":
					found = append(found, tsBoundImport{fields[2], fields[0], from})
				}
			}
		case tr.is(clause, "*"):
			local, at := "*", clause+1
			if tr.word(at) == "as" {
				local, at = tr.word(at+1), at+2
			}
			if tr.word(at) == "from" && at+1 < len(tr.tokens) && tr.tokens[at+1].kind == tkString {
				found = append(found, tsBoundImport{local, "*", tr.tokens[at+1].text})
			}
		}
	}
	return found
}

func (f *jsFile) functionNamed(name string) bool {
	tr := f.tree
	for i := range tr.tokens {
		if tr.word(i) == "function" && tr.word(i+1) == name {
			return true
		}
	}
	return false
}

// callSites are the names function is called by: in its own file, in each file
// that imports it, and through each file that re-exports it.
func (r *tsReader) callSites(file, function string) []jsImport {
	sites := []jsImport{{file: file, local: function}}
	type passage struct{ file, name string }
	queue := []passage{{file, function}}
	seen := map[passage]bool{}
	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]
		if seen[next] {
			continue
		}
		seen[next] = true
		for _, imported := range r.importers[next.file] {
			switch {
			case imported.reexport && (imported.original == next.name || imported.local == "*"):
				queue = append(queue, passage{imported.file, cmp.Or(strings.Trim(imported.local, "*"), next.name)})
			case imported.original == next.name:
				sites = append(sites, imported)
			case imported.original == "*":
				sites = append(sites, jsImport{file: imported.file, local: imported.local + "." + next.name})
			}
		}
	}
	return sites
}

// importClauses are the names each import statement binds, read from the tokens.
// A regular expression over the whole text costs more than the parse itself.
func (f *jsFile) importClauses() []tsBoundImport {
	tr := f.tree
	var found []tsBoundImport
	for i := range tr.tokens {
		if tr.word(i) != "import" || tr.is(i+1, "(") || tr.is(i+1, ".") || tr.is(i-1, ".") {
			continue
		}
		from := i + 1
		for from < len(tr.tokens) && tr.word(from) != "from" && !tr.is(from, ";") && tr.tokens[from].kind != tkString {
			if tr.match[from] > from {
				from = tr.match[from]
			}
			from++
		}
		if tr.word(from) != "from" || from+1 >= len(tr.tokens) || tr.tokens[from+1].kind != tkString {
			continue
		}
		found = append(found, tsImports("import "+f.text(i+1, from)+" from \""+tr.tokens[from+1].text+"\"")...)
	}
	return found
}
