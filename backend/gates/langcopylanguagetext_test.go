// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The text census that the syntax scan of langcopylanguagetables_test.go
// answers to. It declares no Test function, so it owes no //gate:kind line.

package gates

import (
	"bytes"
	"cmp"
	"go/scanner"
	"go/token"
	"io/fs"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

// containerPrefix spells the map, slice, array and pointer types a language
// map may sit in, whose literals elide its type.
const containerPrefix = `(?:map\[[^\[\]]*\]|\[[^\[\]]*\]|\*)*`

// literalStart spells what comes before a literal: an assignment, a key, a
// return, a call argument or the first element of a composite literal. Any of
// them may take the literal's address.
const literalStart = `(?:[=:(,{]|return)\s*&?\s*`

// typeParams spells the type parameters of a generic type or its instance.
const typeParams = `(?:\[[^\]]*\])?`

// valueType spells a map's value type up to the { of a literal, so a
// conversion such as map[textlang.Lang]string(nil) is no literal.
const valueType = `(?:\*|\[[^\]]*\]|map\[[^\]]*\])*` +
	`(?:struct\s*\{[^{}]*\}|interface\s*\{[^{}]*\}|func\s*\([^()]*\)[\w.\s*\[\]]*?|[\w.]+` + typeParams + `)\s*\{`

var namedType = regexp.MustCompile(`^type\s+(\w+)\s+(?:=\s*)?(\w+)\s*$`)

// languageSpelling is how one directory's text spells a language-keyed map
// and the named types that hold one.
type languageSpelling struct {
	keyedMap  string
	mapTypes  []string
	instances languageInstances
}

// literal matches a literal of a language map or of a named type that holds
// one, or of a container whose elements are either. A generic type's literal
// is read by languageInstances.
func (s languageSpelling) literal() *regexp.Regexp {
	spelled := []string{s.keyedMap + valueType}
	for _, name := range s.mapTypes {
		spelled = append(spelled, name+`\{`)
	}
	return regexp.MustCompile(literalStart + containerPrefix + `(?:` + strings.Join(spelled, "|") + `)`)
}

// languageTexts reads each non-test Go file under root as plain text. It skips
// no directory, so a directory the syntax scan stops reading fails.
func languageTexts(t *testing.T, root string) map[string][]byte {
	t.Helper()
	texts := map[string][]byte{}
	err := gatekit.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return walkErr
		}
		text, err := gatekit.ReadFile(path)
		if err != nil {
			return err
		}
		texts[filepath.ToSlash(path)] = text
		return nil
	})
	if err != nil {
		t.Fatalf("reading the module as text for language-keyed literals: %v", err)
	}
	return texts
}

// spelledLiteral is where the text census reads a language-keyed literal:
// the byte offset where literalStart matches before it, and that offset's line.
type spelledLiteral struct {
	path         string
	offset, line int
}

// languageLiteralsIn is the census the syntax scan answers to. It holds one
// entry per literal, so a table the scan reads cannot stand in for its neighbour.
func languageLiteralsIn(texts map[string][]byte) []spelledLiteral {
	lexed := map[string]languageText{}
	for path, text := range texts {
		lexed[path] = lexLanguageText(text)
	}
	spellings, literals := languageSpellings(lexed), map[string]*regexp.Regexp{}
	var found []spelledLiteral
	for path, file := range lexed {
		dir := filepath.Dir(path)
		if literals[dir] == nil {
			literals[dir] = spellings[dir].literal()
		}
		// A map literal whose value type is a generic instance is read by both.
		offsets := map[int]bool{}
		for _, match := range literals[dir].FindAllIndex(file.code, -1) {
			offsets[match[0]] = true
		}
		for _, offset := range spellings[dir].instances.literals(string(file.code)) {
			offsets[offset] = true
		}
		for offset := range offsets {
			if !file.declaresTypeAt(offset) {
				line := bytes.Count(file.code[:offset], []byte("\n")) + 1
				found = append(found, spelledLiteral{path: path, offset: offset, line: line})
			}
		}
	}
	slices.SortFunc(found, func(a, b spelledLiteral) int {
		return cmp.Or(strings.Compare(a.path, b.path), cmp.Compare(a.offset, b.offset))
	})
	return found
}

// unreadLiterals answers the literals that lie in no declaration the syntax
// scan read as a table, by the byte ranges it read in each file.
func unreadLiterals(literals []spelledLiteral, tables map[string][][2]int) []spelledLiteral {
	var unread []spelledLiteral
	for _, literal := range literals {
		if !slices.ContainsFunc(tables[literal.path], func(span [2]int) bool { return within(span, literal.offset) }) {
			unread = append(unread, literal)
		}
	}
	return unread
}

func within(span [2]int, offset int) bool { return span[0] <= offset && offset < span[1] }

func languageSpellings(lexed map[string]languageText) map[string]languageSpelling {
	byDir := map[string][]languageText{}
	for path, file := range lexed {
		byDir[filepath.Dir(path)] = append(byDir[filepath.Dir(path)], file)
	}
	spellings := map[string]languageSpelling{}
	for dir, files := range byDir {
		spellings[dir] = spellingIn(files)
	}
	return spellings
}

// spellingIn reads every import alias of textlang and every name declared for
// textlang.Lang before the map types, since any file may hold either.
func spellingIn(files []languageText) languageSpelling {
	qualifiers, namedAs := []string{"textlang"}, map[string]string{}
	var declarations []string
	for _, file := range files {
		qualifiers = append(qualifiers, file.qualifiers...)
		for _, declaration := range file.typeDeclarations() {
			declarations = append(declarations, numberedParams(declaration))
		}
	}
	for _, declaration := range declarations {
		if named := namedType.FindStringSubmatch(declaration); named != nil {
			namedAs[named[1]] = named[2]
		}
	}
	declared := `^type\s+(\w+)\s+(?:=\s*)?`
	lang := `(?:` + strings.Join(qualifiers, "|") + `)\.Lang\b`
	key := `(?:` + strings.Join(append([]string{lang}, declaredAs(declarations, declared+lang, namedAs)...), "|") + `)`
	keyedMaps, anyArguments := []string{`map\[` + key + `\]`}, map[string]bool{}
	for _, name := range declaredAs(declarations, declared+containerPrefix+`map\[`+key+`\]`, namedAs) {
		keyedMaps, anyArguments[name] = append(keyedMaps, name+`\b`), true
	}
	instances := languageInstances{
		positions:    languagePositions(declarations),
		anyArguments: anyArguments,
		key:          regexp.MustCompile(`^\s*` + key + `\s*$`),
		languageMap:  regexp.MustCompile(`^\s*` + containerPrefix + `(?:` + strings.Join(keyedMaps, "|") + `)`),
	}
	instances.declaredFrom(declarations, namedAs)
	return languageSpelling{keyedMap: `map\[` + key + `\]`, mapTypes: slices.Sorted(maps.Keys(instances.anyArguments)), instances: instances}
}

var (
	genericHead     = regexp.MustCompile(`^type\s+\w+\[`)
	numberedType    = regexp.MustCompile(`(?s)^type\s+(\w+)\s+(?:=\s*)?(` + containerPrefix + `)(.*)$`)
	numberedKey     = regexp.MustCompile(`map\[\x00(\d+)\x00\]`)
	numberedParam   = regexp.MustCompile(`^\s*\x00(\d+)\x00\s*$`)
	genericInstance = regexp.MustCompile(`^(\w+)\[`)
	elementInstance = regexp.MustCompile(`^\s*` + containerPrefix + `(\w+)\[`)
)

// numberedParams drops a generic declaration's type parameter list and spells
// each parameter in the type as its position between NUL bytes. So no
// parameter reads as a package type of its name.
func numberedParams(declaration string) string {
	head := genericHead.FindStringIndex(declaration)
	if head == nil {
		return declaration
	}
	params, body, closed := typeList(declaration[head[1]:])
	if !closed {
		return declaration
	}
	for at, param := range params {
		if name := strings.Fields(param + " _")[0]; name != "_" {
			named := regexp.MustCompile(`(^|[^.\w])` + regexp.QuoteMeta(name) + `\b`)
			body = named.ReplaceAllString(body, "${1}\x00"+strconv.Itoa(at)+"\x00")
		}
	}
	return declaration[:head[1]-1] + body
}

// typeList splits a list of type parameters or arguments that starts just
// past its [. It splits at commas outside any bracket and answers the text
// after its ]. A constraint's own brackets and commas neither end nor split it.
func typeList(text string) (items []string, rest string, closed bool) {
	depth, start := 0, 0
	for i := 0; i < len(text); i++ {
		switch c := text[i]; {
		case c == '[' || c == '(' || c == '{':
			depth++
		case depth > 0 && (c == ']' || c == ')' || c == '}'):
			depth--
		case depth == 0 && (c == ',' || c == ']'):
			items, start = append(items, text[start:i]), i+1
			if c == ']' {
				return items, text[i+1:], true
			}
		}
	}
	return nil, text, false
}

// languagePosition is a type parameter that makes a generic type's literal
// language-keyed when given the language. It is a map's key, or the language
// map its elements are.
type languagePosition struct {
	at      int
	element bool
}

// forwardedInstance is a generic type declared as another one's instance, as
// in "type Box[K comparable] Table[K]", which takes Table's positions too.
type forwardedInstance struct {
	name, target string
	arguments    []string
}

// languageInstances reads the literal of a generic type's instance. A type
// declared as a language map holds it whatever its arguments, as anyArguments
// says. Any other holds it when an argument gives the language at a position.
type languageInstances struct {
	positions        map[string][]languagePosition
	anyArguments     map[string]bool
	key, languageMap *regexp.Regexp
	start            *regexp.Regexp
}

// declaredFrom adds each type declared as an instance that holds the language,
// or a container of one, and the names declared as those. It runs to a fixed
// point, since such a type may itself be generic and instantiated by another.
func (l *languageInstances) declaredFrom(declarations []string, namedAs map[string]string) {
	for grew := true; grew; {
		grew = false
		for _, declaration := range declarations {
			generic := numberedType.FindStringSubmatch(declaration)
			if generic == nil || l.anyArguments[generic[1]] {
				continue
			}
			if target := genericInstance.FindStringSubmatchIndex(generic[3]); target != nil {
				if rest, holds := l.holds(generic[3][target[2]:target[3]], generic[3][target[1]:]); holds && strings.TrimSpace(rest) == "" {
					l.anyArguments[generic[1]], grew = true, true
				}
			}
		}
		before := len(l.anyArguments)
		withNamedChains(l.anyArguments, namedAs)
		grew = grew || len(l.anyArguments) > before
	}
	var names []string
	for _, name := range slices.Sorted(maps.Keys(l.positions)) {
		names = append(names, regexp.QuoteMeta(name))
	}
	for _, name := range slices.Sorted(maps.Keys(l.anyArguments)) {
		names = append(names, regexp.QuoteMeta(name))
	}
	if len(names) > 0 {
		l.start = regexp.MustCompile(literalStart + containerPrefix + `(` + strings.Join(names, "|") + `)\[`)
	}
}

// holds reports whether text, just past the [ of an instance of name, gives an
// argument that holds the language, and answers the text after its ].
func (l languageInstances) holds(name, text string) (rest string, holds bool) {
	arguments, rest, closed := typeList(text)
	if !closed {
		return rest, false
	}
	if l.anyArguments[name] {
		return rest, true
	}
	for _, position := range l.positions[name] {
		if position.at < len(arguments) && l.argumentHolds(arguments[position.at], position.element) {
			return rest, true
		}
	}
	return rest, false
}

// argumentHolds reports whether one type argument gives the language. A key
// position takes the key itself. An element takes a language map, or an
// instance that holds the language, read the same way.
func (l languageInstances) argumentHolds(argument string, element bool) bool {
	if !element {
		return l.key.MatchString(argument)
	}
	if l.languageMap.MatchString(argument) {
		return true
	}
	instance := elementInstance.FindStringSubmatchIndex(argument)
	if instance == nil {
		return false
	}
	rest, holds := l.holds(argument[instance[2]:instance[3]], argument[instance[1]:])
	return holds && strings.TrimSpace(rest) == ""
}

// literals answers where each literal of an instance that holds the language
// starts in code: where literalStart matches before it.
func (l languageInstances) literals(code string) []int {
	if l.start == nil {
		return nil
	}
	var offsets []int
	for _, match := range l.start.FindAllStringSubmatchIndex(code, -1) {
		rest, holds := l.holds(code[match[2]:match[3]], code[match[1]:])
		if holds && strings.HasPrefix(rest, "{") {
			offsets = append(offsets, match[0])
		}
	}
	return offsets
}

// languagePositions runs to a fixed point, since a type may forward its
// parameter to one declared later or to another forwarding type.
func languagePositions(declarations []string) map[string][]languagePosition {
	positions, forwards := map[string][]languagePosition{}, []forwardedInstance{}
	// add reads at from the digits a pattern matched, which parse short of an
	// overflow no parameter list reaches.
	add := func(name, at string, element bool) bool {
		n, err := strconv.Atoi(at)
		position := languagePosition{n, element}
		if err != nil || slices.Contains(positions[name], position) {
			return false
		}
		positions[name] = append(positions[name], position)
		return true
	}
	for _, declaration := range declarations {
		generic := numberedType.FindStringSubmatch(declaration)
		if generic == nil {
			continue
		}
		for _, keyedBy := range numberedKey.FindAllStringSubmatch(generic[2], -1) {
			add(generic[1], keyedBy[1], false)
		}
		if element := numberedParam.FindStringSubmatch(generic[3]); element != nil && generic[2] != "" {
			add(generic[1], element[1], true)
		}
		if target := genericInstance.FindStringSubmatchIndex(generic[3]); target != nil {
			arguments, rest, closed := typeList(generic[3][target[1]:])
			if closed && strings.TrimSpace(rest) == "" {
				forwards = append(forwards, forwardedInstance{generic[1], generic[3][target[2]:target[3]], arguments})
			}
		}
	}
	for grew := true; grew; {
		grew = false
		for _, forward := range forwards {
			for _, position := range positions[forward.target] {
				if position.at >= len(forward.arguments) {
					continue
				}
				if param := numberedParam.FindStringSubmatch(forward.arguments[position.at]); param != nil {
					grew = add(forward.name, param[1], position.element) || grew
				}
			}
		}
	}
	return positions
}

// declaredAs answers the types a declaration matching pattern names, and each
// type declared as one of them.
func declaredAs(declarations []string, pattern string, namedAs map[string]string) []string {
	declaration, declared := regexp.MustCompile(pattern), map[string]bool{}
	for _, text := range declarations {
		if match := declaration.FindStringSubmatch(text); match != nil {
			declared[match[1]] = true
		}
	}
	withNamedChains(declared, namedAs)
	return slices.Sorted(maps.Keys(declared))
}

// languageText is one file's text with its comments and string contents
// blanked, which keeps every byte offset. It keeps the byte range of each type
// spec, grouped or not, and each name the file imports textlang under.
type languageText struct {
	code       []byte
	typeSpecs  [][2]int
	qualifiers []string
}

// typeDeclarations spells each type spec as a declaration of its own.
func (l languageText) typeDeclarations() []string {
	declarations := make([]string, len(l.typeSpecs))
	for i, spec := range l.typeSpecs {
		declarations[i] = "type " + string(l.code[spec[0]:spec[1]])
	}
	return declarations
}

// declaresTypeAt reports whether offset falls in a type spec, where a type
// alias spells "= map[" and declares no literal.
func (l languageText) declaresTypeAt(offset int) bool {
	return slices.ContainsFunc(l.typeSpecs, func(span [2]int) bool { return within(span, offset) })
}

// lexLanguageText reads tokens and not syntax, so the census stays a second
// reading of the file that shares no parse with the syntax scan.
func lexLanguageText(text []byte) languageText {
	file := token.NewFileSet().AddFile("", -1, len(text))
	var lexer scanner.Scanner
	lexer.Init(file, text, nil, scanner.ScanComments)
	lexed, specs, alias := languageText{code: bytes.Clone(text)}, typeSpecReader{}, ""
	for {
		pos, tok, lit := lexer.Scan()
		start := file.Offset(pos)
		switch tok {
		case token.EOF:
			return lexed
		case token.COMMENT:
			blankComment(lexed.code, start)
			continue
		case token.STRING:
			if path, err := strconv.Unquote(lit); err == nil && path == textlangImport && alias != "" {
				lexed.qualifiers = append(lexed.qualifiers, alias)
			}
			blankString(lexed.code, start, lit)
		case token.CHAR:
			blankString(lexed.code, start, lit)
		}
		if spec, ended := specs.read(tok, start); ended {
			lexed.typeSpecs = append(lexed.typeSpecs, spec)
		}
		alias = ""
		if tok == token.IDENT {
			alias = lit
		}
	}
}

// blankComment overwrites a comment. The lexer strips a comment's carriage
// returns, so its end is found in the text.
func blankComment(code []byte, start int) {
	end := len(code)
	if bytes.HasPrefix(code[start:], []byte("//")) {
		if newline := bytes.IndexByte(code[start:], '\n'); newline >= 0 {
			end = start + newline
		}
	} else if closing := bytes.Index(code[start+2:], []byte("*/")); closing >= 0 {
		end = start + 2 + closing + 2
	}
	blank(code[start:end])
}

// blankString overwrites what a string or rune literal holds and keeps its
// quotes. A raw string's carriage returns are stripped from lit too.
func blankString(code []byte, start int, lit string) {
	end := start + len(lit) - 1
	if code[start] == '`' {
		end = start + 1 + bytes.IndexByte(code[start+1:], '`')
	}
	blank(code[start+1 : end])
}

// blank overwrites text with spaces and keeps its newlines, so offsets and
// line numbers stay as they were.
func blank(text []byte) {
	for i := range text {
		if text[i] != '\n' {
			text[i] = ' '
		}
	}
}

// typeSpecReader follows a type declaration from its name to the semicolon or
// closing bracket at its own depth. Only a name or ( after the keyword starts
// one, so the type keyword of a type switch declares nothing.
type typeSpecReader struct {
	afterType, grouped, inSpec bool
	start, depth               int
}

func (r *typeSpecReader) read(tok token.Token, offset int) (spec [2]int, ended bool) {
	switch {
	case r.inSpec:
		return r.readSpec(tok, offset)
	case r.afterType:
		r.afterType, r.grouped = false, tok == token.LPAREN
		r.inSpec, r.start, r.depth = tok == token.IDENT, offset, 0
	case r.grouped:
		r.grouped = tok != token.RPAREN
		r.inSpec, r.start, r.depth = tok == token.IDENT, offset, 0
	case tok == token.TYPE:
		r.afterType = true
	}
	return spec, false
}

func (r *typeSpecReader) readSpec(tok token.Token, offset int) (spec [2]int, ended bool) {
	switch tok {
	case token.LPAREN, token.LBRACK, token.LBRACE:
		r.depth++
	case token.RPAREN, token.RBRACK, token.RBRACE:
		if r.depth > 0 {
			r.depth--
			return spec, false
		}
		// A group's ) ends it; any other closer belongs to the code around the spec.
		r.inSpec, r.grouped = false, false
		return [2]int{r.start, offset}, true
	case token.SEMICOLON:
		if r.depth == 0 {
			r.inSpec = false
			return [2]int{r.start, offset}, true
		}
	}
	return spec, false
}

// sourceTexts keys each non-test file as the census reads it.
func sourceTexts(files map[string]string) map[string][]byte {
	texts := map[string][]byte{}
	for name, text := range files {
		if !strings.HasSuffix(name, "_test.go") {
			texts["copy/"+name] = []byte(text)
		}
	}
	return texts
}
