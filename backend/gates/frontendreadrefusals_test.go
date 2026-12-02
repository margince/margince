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

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

// readRefusal is a place a reader uses a form the census cannot read. Its reads
// there are unknown, so the census fails rather than judge a smaller set.
type readRefusal struct {
	where, form string
}

func (r readRefusal) Error() string {
	return fmt.Sprintf("%s: %s, a form the census cannot read", r.where, r.form)
}

var (
	jsLiteralOrName = regexp.MustCompile("\"(?:[^\"\\\\\\n]|\\\\.)*\"|'(?:[^'\\\\\\n]|\\\\.)*'|`[^`]*`|[A-Za-z_$][\\w$]*")
	maxGuessNames   = 64
)

// guessValues returns the literals an argument the census cannot evaluate is built
// from. One that names an outside path is a read the census cannot rule out.
func (r *tsReader) guessValues(file string, at int, expr string) []pathValue {
	parsed := r.files[file]
	seen := map[string]bool{}
	var out []pathValue
	var walk func(at int, expr string)
	walk = func(at int, expr string) {
		for _, span := range jsLiteralOrName.FindAllStringIndex(expr, -1) {
			token := expr[span[0]:span[1]]
			if text, ok := jsStringLiteral(token); ok {
				out = append(out, pathValue{path: text})
				if beside := path.Join(path.Dir(file), text); beside != "." {
					out = append(out, pathValue{beside, true})
				}
				continue
			}
			if span[0] > 0 && expr[span[0]-1] == '.' || seen[token] {
				continue
			}
			if len(seen) >= maxGuessNames {
				r.mark("more names behind an argument than the census follows")
				return
			}
			seen[token] = true
			bounds, compounded := parsed.boundTexts(token, at)
			if compounded {
				r.mark("a path built up across assignments")
			}
			for _, bound := range bounds {
				walk(bound.from, parsed.text(bound.from, bound.to))
			}
		}
	}
	walk(at, expr)
	return out
}

// boundTexts are the spans a name takes its value from at token at.
func (f *jsFile) boundTexts(name string, at int) (spans []tsSpan, compounded bool) {
	binder, scoped, declared := f.bindingAt(name, at)
	if scoped {
		return []tsSpan{binder.fallback}, false
	}
	if declared.init >= 0 {
		spans = append(spans, tsSpan{declared.init, f.statementEnd(declared.init)})
	}
	assigned, compounded := f.assignments(name, declared)
	for _, start := range assigned {
		spans = append(spans, tsSpan{start, f.statementEnd(start)})
	}
	return spans, compounded
}

// taggedSpawners are the modules whose tagged templates run a command.
var taggedSpawners = []string{"zx", "zx/core", "zx/globals", "execa", "child_process", "node:child_process"}

// templateRefusals are the reads a template hides from the call list: a command
// in a tagged template, and a read inside a substitution.
func (r *tsReader) templateRefusals(file string) []error {
	parsed := r.files[file]
	tr := parsed.tree
	var refused []error
	for i, token := range tr.tokens {
		if token.kind != tkTemplate {
			continue
		}
		where := fmt.Sprintf("%s:%d", file, parsed.line(i))
		if tag := tr.word(i - 1); tag != "" && !isKeyword(tag) {
			if _, spawns := r.importedFrom(file, tag, taggedSpawners); spawns || tag == "$" {
				refused = append(refused, readRefusal{where, "a command in a tagged template"})
			}
		}
		if token.computed && r.substitutionReads(file, parsed.text(i, i+1)) {
			refused = append(refused, readRefusal{where, "a read inside a template substitution"})
		}
	}
	return refused
}

// substitutionReads reports a template whose substitutions call a read: an fs
// function, an import or a subprocess. Text inside a nested string calls nothing.
func (r *tsReader) substitutionReads(file, template string) bool {
	inner := strings.TrimSpace(template)
	inner = strings.TrimSuffix(strings.TrimPrefix(inner, "`"), "`")
	for {
		_, rest, substituted := strings.Cut(inner, "${")
		if !substituted {
			return false
		}
		substitution, ok := tsBalanced("{" + rest)
		if !ok {
			return false
		}
		if parsed, err := parseJSFile(file, substitution); err == nil {
			for _, call := range parsed.calls {
				if _, reads := r.sinkOf(file, call.callee); reads {
					return true
				}
			}
		}
		inner = rest[len(substitution)+1:]
	}
}

// pathToken is a path a text may name: one with a "/", or a file name with an
// ending. A token that a URL, an absolute path or a variable opens is none.
var pathToken = regexp.MustCompile(`(?:^|[^\w@.$/:~-])((?:\.{1,2}/)*[\w@+-][\w@.+-]*(?:/[\w@.*+-]+)+/?|[\w@+-][\w@+-]*(?:\.[\w-]+)*\.[A-Za-z]\w*)`)

// literalReads are the outside paths a text names. A token names the first
// place it resolves from: its file's directory, frontend/, then the root.
func (tree repoTree) literalReads(file, text string) []string {
	var found []string
	for _, match := range pathToken.FindAllStringSubmatch(text, -1) {
		token := match[1]
		bare := !strings.Contains(strings.TrimSuffix(token, "/"), "/")
		for _, anchor := range []string{path.Dir(file), frontendTree, "."} {
			joined := path.Join(anchor, staticPrefix(token))
			if joined == "." || joined == ".." || strings.HasPrefix(joined, "../") || strings.HasPrefix(joined, ".git/") {
				continue
			}
			read, ok := tree.tracked(joined)
			if bare {
				read, ok = joined, tree.files[joined]
			}
			if ok {
				if !insideFrontend(read) {
					found = append(found, read)
				}
				break
			}
		}
	}
	return found
}

// scriptLiteralReads are the outside paths a script's string and template
// literals name, each where its value reaches a read.
func (r *tsReader) scriptLiteralReads(file string) []string {
	parsed := r.files[file]
	if parsed == nil {
		return nil
	}
	var found []string
	for i, token := range parsed.tree.tokens {
		if token.kind != tkString && token.kind != tkTemplate {
			continue
		}
		if reads := r.tree.literalReads(file, token.text); len(reads) > 0 && r.valueReachesRead(file, i, i) {
			found = append(found, reads...)
		}
	}
	return found
}

// hashCommentKinds are the endings of files whose syntax comments with "#".
var hashCommentKinds = []string{".yaml", ".yml", ".toml", ".conf", ".ini", ".cfg", ".env", ".npmrc", ".properties",
	".py", ".rb", ".pl", ".awk", ".gitignore", ".dockerignore", ".editorconfig"}

// commentFree drops the comments of a file whose kind has a comment syntax the
// census knows, and leaves any other text whole.
func commentFree(file, source string) string {
	switch {
	case slices.Contains(hashCommentKinds, path.Ext(file)) || strings.HasPrefix(path.Base(file), ".env") || strings.HasPrefix(source, "#!"):
		var kept []string
		for line := range strings.SplitSeq(source, "\n") {
			if !strings.HasPrefix(strings.TrimSpace(line), "#") {
				kept = append(kept, withoutComment(line))
			}
		}
		return strings.Join(kept, "\n")
	case path.Ext(file) == ".jsonc" || path.Ext(file) == ".json5":
		return gatekit.TSWithoutComments(source)
	}
	return source
}

var (
	// A description, a summary or a title holds prose by convention: no tool
	// resolves a path from one.
	proseYAMLMember = regexp.MustCompile(`^(\s*(?:-\s+)?)["']?(?:description|summary|title)["']?\s*:\s*(.*)$`)
	proseJSONMember = regexp.MustCompile(`"(?:description|summary|title)"\s*:\s*"(?:[^"\\]|\\.)*"`)
)

// withoutProse blanks the value of each prose member. A YAML block scalar or
// empty value goes on in the lines deeper than its key, which go too.
func withoutProse(file, text string) string {
	if path.Ext(file) == ".json" || path.Ext(file) == ".jsonc" {
		return proseJSONMember.ReplaceAllString(text, "")
	}
	var kept []string
	depth := -1
	for line := range strings.SplitSeq(text, "\n") {
		indent := len(line) - len(strings.TrimLeft(line, " "))
		switch {
		case depth >= 0 && (strings.TrimSpace(line) == "" || indent > depth):
			continue
		case proseYAMLMember.MatchString(line):
			member := proseYAMLMember.FindStringSubmatch(line)
			depth = -1
			if value := strings.TrimSpace(member[2]); value == "" || strings.HasPrefix(value, "|") || strings.HasPrefix(value, ">") {
				depth = len(member[1])
			}
			kept = append(kept, member[1])
			continue
		}
		depth = -1
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

// expressionReads are the outside paths a script spells from pieces: a join or
// resolve call, a list joined with "/", a + chain and a template. Each is a
// read whatever function it is handed to.
func (r *tsReader) expressionReads(file string) []string {
	parsed := r.files[file]
	if parsed == nil {
		return nil
	}
	tr := parsed.tree
	var found []string
	written := parsed.writtenSpans(r, file)
	spell := func(at int, expr string) {
		if parsed.onlyWritten(at, written) {
			return
		}
		var reads []string
		for _, value := range r.eval(file, at, expr, 0) {
			switch {
			case value.anchored && path.Clean(value.path) != ".":
				reads = append(reads, r.tree.resolveRead(value.path, []string{"."})...)
			case !value.anchored:
				reads = append(reads, r.tree.literalReads(file, value.path)...)
			}
		}
		if len(reads) > 0 && r.valueReachesRead(file, at, parsed.expressionEnd(at)) {
			found = append(found, reads...)
		}
	}
	for _, call := range parsed.calls {
		function, isPath := r.pathFunction(file, call.callee)
		if isPath && (function == "join" || function == "resolve") || strings.HasSuffix(call.callee, ".join") {
			_, first := parsed.calleeBefore(call.at)
			spell(first, parsed.text(first, tr.match[call.at]+1))
		}
	}
	for i, token := range tr.tokens {
		switch {
		case token.kind == tkTemplate && token.computed:
			raw := parsed.text(i, i+1)
			spell(i, raw[:strings.LastIndexByte(raw, '`')+1])
		case i > 0 && tr.is(i, "+") && (tr.tokens[i-1].kind == tkString || tr.tokens[min(i+1, len(tr.tokens)-1)].kind == tkString):
			from := parsed.operandStart(i)
			spell(from, parsed.text(from, parsed.statementEnd(i)))
		}
	}
	return found
}

// operandStart is the first token of the + chain that holds the "+" at i.
func (f *jsFile) operandStart(i int) int {
	tr := f.tree
	for j := i - 1; j >= 0; j-- {
		switch {
		case tr.match[j] >= 0 && tr.match[j] < j:
			j = tr.match[j]
		case tr.match[j] > j || slices.Contains([]string{",", ";", "=", ":", "?", "=>", "return"}, tr.tokens[j].text) && tr.tokens[j].kind != tkString:
			return j + 1
		}
	}
	return 0
}

// unboundArgument names a sink argument the census cannot follow: an unbound
// name, or a call of an undeclared function. A parameter's value is data.
func (f *jsFile) unboundArgument(r *tsReader, file string, at int, arg string) string {
	arg = strings.TrimSpace(arg)
	if jsIdentifier.MatchString(arg) && !f.binds(r, file, arg, at) {
		return "a name the file never binds"
	}
	if member := computedMember.FindStringSubmatch(arg); member != nil && f.literalHolder(r, file, member[1], at) {
		return "a computed property the census cannot follow"
	}
	match := jsCallee.FindStringSubmatch(arg)
	if match == nil || !jsIdentifier.MatchString(match[1]) {
		return ""
	}
	if _, end := callArgs(arg, len(match[0])-1); end != len(arg)-1 {
		return ""
	}
	if _, known := r.pathFunction(file, match[1]); known || match[1] == "URL" || slices.Contains(urlWrappers, match[1]) || f.binds(r, file, match[1], at) {
		return ""
	}
	return "a call the census cannot follow"
}

func (f *jsFile) binds(r *tsReader, file, name string, at int) bool {
	_, scoped, declared := f.bindingAt(name, at)
	_, imported := r.importOf(file, name)
	assigned, _ := f.assignments(name, declared)
	return scoped || declared.at >= 0 || imported || len(assigned) > 0 || f.functionNamed(name)
}

var computedMember = regexp.MustCompile(`^([\w$.]+)\[[^\]]+\]$`)

// literalHolder reports a receiver the file never binds, or binds to an object
// or list literal. A key into one names a value the census holds.
func (f *jsFile) literalHolder(r *tsReader, file, receiver string, at int) bool {
	if !jsIdentifier.MatchString(receiver) {
		return false
	}
	_, scoped, declared := f.bindingAt(receiver, at)
	if scoped {
		return false
	}
	if declared.init >= 0 {
		return f.tree.is(declared.init, "{") || f.tree.is(declared.init, "[")
	}
	return !f.binds(r, file, receiver, at)
}

// writtenSpans are the paths that fs writes make or remove.
func (f *jsFile) writtenSpans(r *tsReader, file string) []tsSpan {
	var spans []tsSpan
	for _, call := range f.calls {
		if position := r.writtenArgument(file, call); position >= 0 {
			if parts := f.tree.split(call.at); position < len(parts) {
				spans = append(spans, parts[position])
			}
		}
	}
	return spans
}

// writtenArgument is the position of the path an fs write makes or removes, or
// -1 for any other call, or for a callee fsBindingAt finds hidden.
func (r *tsReader) writtenArgument(file string, call jsCall) int {
	function, fromFS := r.moduleFunction(file, call.callee, fsModules)
	head, _, _ := strings.Cut(call.callee, ".")
	switch {
	case !fromFS || !slices.Contains(fsWrites, function) || !r.files[file].fsBindingAt(head, call.at):
		return -1
	case slices.Contains(fsLinks, function):
		return 1
	}
	return 0
}

// fsBindingAt reports that name at token at is what an fs import binds. That is
// the file's top-level binding, or a block's own require of fs. A parameter,
// local function or class of that name hides the import.
func (f *jsFile) fsBindingAt(name string, at int) bool {
	binder, scoped, declared := f.bindingAt(name, at)
	switch {
	case scoped:
		return binder.from == 0 || binder.source.to > binder.source.from && f.requiresFS(binder.source.from)
	case declared.at >= 0 && declared.scope.from >= 0:
		return f.requiresFS(declared.init)
	}
	return !f.localDeclaration(name, at)
}

// requiresFS reports an expression at token from that loads an fs module: a
// require of it, or an awaited import.
func (f *jsFile) requiresFS(from int) bool {
	tr := f.tree
	if tr.word(from) == "await" {
		from++
		if tr.word(from) != "import" {
			return false
		}
	} else if tr.word(from) != "require" {
		return false
	}
	return tr.is(from+1, "(") && from+2 < len(tr.tokens) && tr.tokens[from+2].kind == tkString && slices.Contains(fsModules, tr.tokens[from+2].text)
}

// localDeclaration reports a function or class of that name declared in a
// block that holds at.
func (f *jsFile) localDeclaration(name string, at int) bool {
	tr := f.tree
	for i := range tr.tokens {
		if (tr.word(i) == "function" || tr.word(i) == "class") && tr.word(i+1) == name {
			if block := tr.parent[i]; block >= 0 && at > block && at < tr.match[block] {
				return true
			}
		}
	}
	return false
}

// onlyWritten reports an expression at token at that only a write receives:
// inside a written argument, or a declaration whose every use is one.
func (f *jsFile) onlyWritten(at int, written []tsSpan) bool {
	tr := f.tree
	inside := func(i int) bool {
		return slices.ContainsFunc(written, func(span tsSpan) bool { return i >= span.from && i < span.to })
	}
	if inside(at) {
		return true
	}
	if !tr.is(at-1, "=") || tr.word(at-2) == "" || !slices.Contains(jsDeclarers, tr.word(at-3)) {
		return false
	}
	name, uses := tr.word(at-2), 0
	for i := range tr.tokens {
		if i == at-2 || tr.word(i) != name || tr.is(i-1, ".") {
			continue
		}
		if uses++; !inside(i) {
			return false
		}
	}
	return uses > 0
}

// cutShort is a join cut short at a segment the census cannot spell. A segment
// from a parameter or a call it knows is data, read where it is made.
func (r *tsReader) cutShort(file string, at int, segment string, values []pathValue) []pathValue {
	if r.files[file].unboundArgument(r, file, at, segment) != "" {
		r.mark("a path the census can spell only in part")
	}
	return partialValues(values)
}
