// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package gates

import (
	"fmt"
	"path"
	"regexp"
	"strings"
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

// guessValues is each literal an argument the census cannot evaluate is built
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
			if span[0] > 0 && expr[span[0]-1] == '.' || seen[token] || len(seen) >= maxGuessNames {
				continue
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
	if binder, ok := f.binderAt(name, at); ok {
		return []tsSpan{binder.fallback}, false
	}
	if start, ok := f.initialiser(name); ok {
		spans = append(spans, tsSpan{start, f.statementEnd(start)})
	}
	assigned, compounded := f.assignments(name)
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

// scriptLiteralText is every string and template literal of a script, one per line.
func (r *tsReader) scriptLiteralText(file string) string {
	parsed := r.files[file]
	if parsed == nil {
		return ""
	}
	var literals []string
	for _, token := range parsed.tree.tokens {
		if token.kind == tkString || token.kind == tkTemplate {
			literals = append(literals, token.text)
		}
	}
	return strings.Join(literals, "\n")
}

// withoutTextComments drops each "#" or "//" comment line, and a "#" comment that
// ends a line outside quotes.
func withoutTextComments(source string) string {
	var kept []string
	for line := range strings.SplitSeq(source, "\n") {
		if trimmed := strings.TrimSpace(line); !strings.HasPrefix(trimmed, "#") && !strings.HasPrefix(trimmed, "//") {
			kept = append(kept, withoutComment(line))
		}
	}
	return strings.Join(kept, "\n")
}

var (
	// A description, a summary or a title holds prose by convention: no tool
	// resolves a path from one.
	proseYAMLMember = regexp.MustCompile(`^(\s*)(?:-\s+)?["']?(?:description|summary|title)["']?\s*:`)
	proseJSONMember = regexp.MustCompile(`"(?:description|summary|title)"\s*:\s*"(?:[^"\\]|\\.)*"`)
)

// withoutProse blanks the value of each prose member, with a YAML value's
// continuation lines, which sit deeper than its key.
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
			depth = len(proseYAMLMember.FindStringSubmatch(line)[1])
			continue
		}
		depth = -1
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}
