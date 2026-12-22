// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package gates

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

var (
	configEscape = regexp.MustCompile(`(?:^|[\s"'=:(\[])((?:\.\./)+[\w@.*/-]*)`)
	// configNamedPath is a path a config names from its own directory or the root.
	configNamedPath = regexp.MustCompile(`(?:^|[\s"'=:(\[,])(\.?/?[\w@.-]+(?:/[\w@.*-]+)+)`)
	shellVarPath    = regexp.MustCompile(`\$\{?\w+\}?((?:/[\w.*-]+)+)`)
	commandPath     = regexp.MustCompile(`(?:^|[\s"'=(])((?:\./|(?:\.\./)+)?\w[\w.*-]*(?:/[\w.*-]+)+|\./\w[\w.*-]*)`)
	bareName        = regexp.MustCompile(`^\w[\w.-]*$`)
)

// bareFile marks a bare word in a command, which reads only as a tracked file.
// A bare directory name is more often a place to run in than a read.
const bareFile = "\x00file"

// A config's escapes are relative to its own directory. A path a frontend config
// names that is not under its directory is one a tool reads from the root.
// Workflows and actions are read as the jobs that run them, not as config.
func configReads(tree repoTree, file, source string) []string {
	if strings.HasPrefix(file, ".github/") {
		return nil
	}
	text := strings.ReplaceAll(withoutProse(file, gatekit.TSWithoutComments(source)), "${configDir}/", "")
	if path.Ext(file) != ".json" {
		var kept []string
		for line := range strings.SplitSeq(withoutProse(file, source), "\n") {
			if !strings.HasPrefix(strings.TrimSpace(line), "#") {
				kept = append(kept, line)
			}
		}
		text = strings.Join(kept, "\n")
	}
	found := map[string]bool{}
	for _, match := range configEscape.FindAllStringSubmatch(text, -1) {
		for _, read := range tree.resolveRead(match[1], []string{path.Dir(file)}) {
			found[read] = true
		}
	}
	if !laneReaderTree.MatchString(file) {
		return sortedKeys(found)
	}
	for _, match := range configNamedPath.FindAllStringSubmatch(text, -1) {
		rel := match[1]
		if _, beside := tree.tracked(path.Join(path.Dir(file), staticPrefix(rel))); beside || strings.HasPrefix(rel, "..") {
			continue
		}
		for _, read := range tree.resolveRead(rel, []string{"."}) {
			found[read] = true
		}
	}
	return sortedKeys(found)
}

// shellReads resolves each path a script names against every directory it may
// run from: its ancestors, and each directory a cd moves it to.
func shellReads(tree repoTree, file, source string) ([]string, []error) {
	anchors := ancestors(file)
	vars := shellVars{dir: path.Dir(file), values: map[string]string{}}
	var found []string
	var refused []error
	body, _ := shellBody(strings.Split(source, "\n"))
	for i, line := range body {
		vars.assign(line)
		for _, command := range simpleCommands(vars.expand(line)) {
			words := strings.Fields(strings.TrimLeft(strings.TrimSpace(command), "( "))
			if len(words) > 0 && words[0] == "cd" {
				moved, err := vars.cd(anchors, words)
				if err != nil {
					refused = append(refused, readRefusal{fmt.Sprintf("%s:%d", file, i+1), err.Error()})
				}
				anchors = moved
				continue
			}
			found = append(found, tree.listing(words, anchors)...)
			for _, rel := range commandPaths(command) {
				found = append(found, tree.resolveRead(rel, anchors)...)
			}
		}
	}
	return found, refused
}

// shellVars are the variables a script sets to a directory, as repository paths.
type shellVars struct {
	dir    string
	values map[string]string
}

var (
	shellAssignmentLine = regexp.MustCompile(`^(?:(?:local|export|readonly)\s+)?([A-Za-z_]\w*)=(.*)$`)
	cdAndPwd            = regexp.MustCompile(`\$\(\s*cd\s+"?([^"&)]*)"?\s*&&\s*pwd\s*\)`)
	scriptDirectory     = regexp.MustCompile(`\$\(\s*dirname\s+"?\$(?:0|\{0\}|\{BASH_SOURCE\[0\]\}|BASH_SOURCE)"?\s*\)`)
	repositoryTop       = regexp.MustCompile(`\$\(\s*git\s+rev-parse\s+--show-toplevel[^)]*\)`)
	shellReference      = regexp.MustCompile(`\$\{(\w+)(?::-([^}]*))?\}|\$(\w+)`)
)

func (v shellVars) assign(line string) {
	match := shellAssignmentLine.FindStringSubmatch(strings.TrimSpace(line))
	if match == nil {
		return
	}
	value := v.expand(strings.Trim(match[2], `"'`))
	if !strings.Contains(value, "$") {
		v.values[match[1]] = value
	}
}

// expand spells each reference it can as a repository path, and leaves the rest.
func (v shellVars) expand(text string) string {
	text = scriptDirectory.ReplaceAllString(text, v.dir)
	text = repositoryTop.ReplaceAllString(text, ".")
	for range 3 {
		text = shellReference.ReplaceAllStringFunc(text, func(ref string) string {
			match := shellReference.FindStringSubmatch(ref)
			if value, ok := v.values[match[1]+match[3]]; ok {
				return value
			}
			if match[2] != "" {
				return match[2]
			}
			return ref
		})
		text = cdAndPwd.ReplaceAllStringFunc(text, func(cd string) string {
			return path.Clean(cdAndPwd.FindStringSubmatch(cd)[1])
		})
	}
	return text
}

// cd keeps the directories a script may be in and adds the one it moves to.
// A cd inside a branch or a function may not run.
func (v shellVars) cd(anchors, words []string) ([]string, error) {
	target := strings.Trim(strings.Join(words[1:], " "), `"'`)
	if target == v.dir || slices.Contains(anchors, path.Clean(target)) {
		return anchors, nil
	}
	if _, err := cdTarget(".", []string{"cd", target}); err != nil {
		return anchors, err
	}
	moved := slices.Clone(anchors)
	for _, anchor := range anchors {
		if next := path.Join(anchor, target); !slices.Contains(moved, next) && !strings.HasPrefix(next, "..") {
			moved = append(moved, next)
		}
	}
	return moved, nil
}

var (
	caseOpen        = regexp.MustCompile(`^case\b.*\bin$`)
	heredocOpen     = regexp.MustCompile(`<<-?\s*(['"]?)(\w+)['"]?`)
	shellPrint      = []string{"echo", "printf", "true", "false", ":"}
	shellRunners    = []string{"bash", "sh", "source", "."}
	shellDeclarers  = []string{"local", "export", "readonly", "declare"}
	shellAssignment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
)

// shellBody is the lines a shell runs, one for one. A case pattern names the
// paths it matches, and a heredoc no shell runs is data: both are blanked.
func shellBody(lines []string) (body, heredocs []string) {
	body = make([]string, len(lines))
	depth, pattern, heredoc := 0, false, ""
	for i, line := range lines {
		text := strings.TrimSpace(line)
		switch {
		case heredoc != "":
			if text == heredoc {
				heredoc = ""
			} else {
				heredocs = append(heredocs, line)
			}
			continue
		case strings.HasPrefix(text, "#"):
			continue
		case caseOpen.MatchString(text):
			depth, pattern = depth+1, true
			continue
		case depth > 0 && strings.HasPrefix(text, "esac"):
			depth, pattern = depth-1, false
			continue
		case pattern:
			closing := strings.IndexByte(text, ')')
			if closing < 0 {
				continue
			}
			text, pattern = text[closing+1:], false
		}
		if depth > 0 && strings.HasSuffix(text, ";;") {
			text, pattern = strings.TrimSuffix(text, ";;"), true
		}
		if open := heredocOpen.FindStringSubmatchIndex(text); open != nil {
			if words := strings.Fields(text[:open[0]]); len(words) == 0 || !slices.Contains(shellRunners, words[0]) {
				heredoc = text[open[4]:open[5]]
			}
			text = text[:open[0]]
		}
		body[i] = text
	}
	return body, heredocs
}

// shellLiteralText is what a script names: the lines it runs and the heredocs
// it feeds a program, without comments or case patterns.
func shellLiteralText(source string) string {
	body, heredocs := shellBody(strings.Split(source, "\n"))
	return strings.Join(slices.Concat(body, heredocs), "\n")
}

// What echo and printf print and what a write command such as mkdir is handed are
// no reads. Neither are a copy's destination, an output redirection, nor the
// directory -C hands a command, which reads only what it then names.
func commandPaths(command string) []string {
	words := withoutOutputs(strings.Fields(command))
	var candidates []string
	for len(words) > 0 && (shellAssignment.MatchString(words[0]) || slices.Contains(shellDeclarers, words[0])) {
		if _, value, assigned := strings.Cut(words[0], "="); assigned {
			candidates = append(candidates, value)
		}
		words = words[1:]
	}
	if len(words) > 2 && slices.Contains(copyCommands, words[0]) {
		words = withoutIndices(words, copyDestination(words))
	}
	if len(words) > 0 && !slices.Contains(shellPrint, words[0]) && !writesOnly(words) {
		for i, word := range words {
			switch {
			case i > 0 && (words[i-1] == "-o" || words[i-1] == "-C"):
			case i > 0 && bareName.MatchString(strings.Trim(word, `"'`)):
				candidates = append(candidates, "./"+strings.Trim(word, `"'`)+bareFile)
			default:
				candidates = append(candidates, strings.TrimLeft(word, "<"))
			}
		}
	}
	var rels []string
	for _, word := range candidates {
		if name, bare := strings.CutSuffix(word, bareFile); bare {
			rels = append(rels, name+bareFile)
			continue
		}
		word = strings.Trim(word, "\"'")
		for _, match := range shellVarPath.FindAllStringSubmatch(word, -1) {
			rels = append(rels, strings.TrimPrefix(match[1], "/"))
		}
		for _, match := range commandPath.FindAllStringSubmatch(word, -1) {
			rels = append(rels, match[1])
		}
	}
	return rels
}

func withoutOutputs(words []string) []string {
	var kept []string
	for i := 0; i < len(words); i++ {
		word := strings.TrimLeft(words[i], "0123456789&")
		switch {
		case bareRedirection.MatchString(words[i]) && strings.Contains(words[i], ">"):
			i++
		case strings.HasPrefix(word, ">"):
		default:
			kept = append(kept, words[i])
		}
	}
	return kept
}

func commandLines(lines []string) []string {
	var joined []string
	pending := ""
	for _, line := range lines {
		if continued, ok := strings.CutSuffix(strings.TrimRight(line, " \t"), "\\"); ok {
			pending += continued + " "
			continue
		}
		joined = append(joined, pending+line)
		pending = ""
	}
	if pending != "" {
		joined = append(joined, pending)
	}
	return joined
}

// shellLine reads one command line run from cwd, and answers where it leaves the
// shell. A path is relative to the last cd, a subshell's cd ends with it, and
// $(CURDIR) is the Makefile's dir. A cd it cannot follow fails the census.
func shellLine(tree repoTree, dir, cwd, line string) (found []string, calls []makeCall, end string, err error) {
	var subshells []string
	line, substituted := commandSubstitutions(withoutComment(strings.TrimLeft(line, " \t@+-")))
	for _, command := range shellList(line) {
		text := strings.TrimSpace(command.text)
		opened := len(subshells)
		for strings.HasPrefix(text, "(") {
			subshells = append(subshells, cwd)
			text = strings.TrimSpace(text[1:])
		}
		closes := 0
		for strings.HasSuffix(text, ")") && strings.Count(text, ")") > strings.Count(text, "(") {
			text, closes = strings.TrimSpace(strings.TrimSuffix(text, ")")), closes+1
		}
		// Each $(…) this command holds runs where the command does, in a shell of its own.
		for range strings.Count(text, substitutionMark) {
			reads, made, _, err := shellLine(tree, dir, cwd, substituted[0])
			if err != nil {
				return nil, nil, cwd, err
			}
			found, calls, substituted = append(found, reads...), append(calls, made...), substituted[1:]
		}
		text = strings.ReplaceAll(curdir(dir, cwd, text), substitutionMark, "_")
		if err := conditionalCd(text, command.after, len(subshells) > opened); err != nil {
			return nil, nil, cwd, fmt.Errorf("%q: %w", line, err)
		}
		var reads []string
		var made []makeCall
		if cwd, reads, made, err = shellCommandReads(tree, cwd, text); err != nil {
			return nil, nil, cwd, fmt.Errorf("%q: %w", line, err)
		}
		found, calls = append(found, reads...), append(calls, made...)
		if closes > len(subshells) {
			return nil, nil, cwd, fmt.Errorf("%q closes a subshell it never opened, so the census cannot tell where the shell is", line)
		}
		for ; closes > 0; closes-- {
			cwd, subshells = subshells[len(subshells)-1], subshells[:len(subshells)-1]
		}
	}
	if len(subshells) > 0 {
		return nil, nil, cwd, fmt.Errorf("%q opens a subshell a later line closes, and the census reads a line at a time", line)
	}
	return found, calls, cwd, nil
}

// curdir spells $(CURDIR), the Makefile's directory, from the shell's cwd.
func curdir(dir, cwd, text string) string {
	if rel, err := filepath.Rel(cwd, dir); err == nil && rel == "." {
		return strings.ReplaceAll(text, "$(CURDIR)/", "")
	} else if err == nil {
		return strings.ReplaceAll(text, "$(CURDIR)", filepath.ToSlash(rel))
	}
	return text
}

// conditionalCd refuses a cd that may not run: one after &&, || or |, or one a
// keyword opens, whose branch or loop the census does not follow. A cd that
// opens a subshell holds only inside it, where it runs first.
func conditionalCd(text, after string, opensSubshell bool) error {
	words := strings.Fields(text)
	keyword := 0
	for keyword < len(words) && slices.Contains(shellKeywords, words[keyword]) {
		keyword++
	}
	if keyword == len(words) || words[keyword] != "cd" && words[keyword] != "pushd" {
		return nil
	}
	if keyword > 0 || (after != "" && after != ";" && !opensSubshell) {
		return fmt.Errorf("the census cannot tell whether %q runs, so it cannot place what the shell reads after it", strings.Join(words, " "))
	}
	return nil
}

// shellCommandReads reads one simple command from cwd, and answers where it
// leaves the shell.
func shellCommandReads(tree repoTree, cwd, text string) (string, []string, []makeCall, error) {
	words := strings.Fields(text)
	if len(words) > 0 && (words[0] == "pushd" || words[0] == "popd") {
		return cwd, nil, nil, errors.New("the census follows cd, not the directory stack")
	}
	if len(words) > 0 && words[0] == "cd" {
		next, err := cdTarget(cwd, words)
		if err != nil {
			return cwd, nil, nil, err
		}
		generator, err := tree.generatorOf(next)
		return next, generator, nil, err
	}
	var found []string
	for _, rel := range commandPaths(text) {
		found = append(found, tree.resolveRead(rel, []string{cwd})...)
	}
	found = append(found, tree.listing(words, []string{cwd})...)
	calls, err := makeCalls(cwd, text)
	return cwd, found, calls, err
}

// substitutionMark stands in a line for a $(…) lifted out of it.
const substitutionMark = "\x00"

// commandSubstitutions lifts each $(…) out of line, so its parentheses close no
// subshell, and answers the text of each in order. Quotes open nothing inside it.
func commandSubstitutions(line string) (string, []string) {
	var inner []string
	from := 0
	for {
		open := strings.Index(line[from:], "$(")
		if open < 0 {
			return line, inner
		}
		open += from
		if ref := makeReference.FindStringIndex(line[open:]); ref != nil && ref[0] == 0 {
			from = open + ref[1]
			continue
		}
		depth, end := 0, -1
		for i := open + 1; i < len(line) && end < 0; i++ {
			switch line[i] {
			case '(':
				depth++
			case ')':
				if depth--; depth == 0 {
					end = i
				}
			}
		}
		if end < 0 {
			return line, inner
		}
		inner = append(inner, strings.Trim(line[open+2:end], "()"))
		line = line[:open] + substitutionMark + line[end+1:]
		from = open + len(substitutionMark)
	}
}

// listing is what a listing command lists. A pattern with no directory before
// its wildcard matches at any depth, as a git pathspec does.
func (tree repoTree) listing(words, anchors []string) []string {
	specs, listing := listedPaths(words)
	if !listing {
		return nil
	}
	if len(specs) == 0 {
		specs = []string{"."}
	}
	var found []string
	for _, spec := range specs {
		spec = strings.Trim(spec, `"'`)
		if staticPrefix(spec) != "" || !strings.ContainsAny(spec, "*?[") {
			for _, anchor := range anchors {
				if joined := path.Join(anchor, spec); joined == "." {
					found = append(found, ".")
				}
			}
			found = append(found, tree.resolveRead(spec, anchors)...)
			continue
		}
		pattern := globPattern(spec)
		for _, file := range sortedKeys(tree.files) {
			for _, anchor := range anchors {
				rel, under := strings.CutPrefix(file, anchor+"/")
				if anchor == "." {
					rel, under = file, true
				}
				if under && pattern.MatchString(rel) && !insideFrontend(file) && !slices.Contains(found, file) {
					found = append(found, file)
				}
			}
		}
	}
	return found
}

// globPattern matches a pathspec or a hashFiles pattern: "**/" spans any
// directories, "*" and "?" any characters, and a "[…]" class one of its own.
func globPattern(spec string) *regexp.Regexp {
	var pattern strings.Builder
	for i := 0; i < len(spec); i++ {
		switch {
		case strings.HasPrefix(spec[i:], "**/"):
			pattern.WriteString("(?:.*/)?")
			i += 2
		case spec[i] == '*':
			pattern.WriteString(".*")
		case spec[i] == '?':
			pattern.WriteString(".")
		case spec[i] == '[':
			class, end := globClass(spec, i)
			pattern.WriteString(class)
			i = end
		default:
			pattern.WriteString(regexp.QuoteMeta(spec[i : i+1]))
		}
	}
	return regexp.MustCompile("^" + pattern.String() + "$")
}

// globClass reads the bracket class at open: a leading "!" or "^" negates it,
// and a "]" first in it is a member. One that never closes is a literal "[".
func globClass(spec string, open int) (class string, end int) {
	members := open + 1
	negated := members < len(spec) && (spec[members] == '!' || spec[members] == '^')
	if negated {
		members++
	}
	search := members
	if search < len(spec) && spec[search] == ']' {
		search++
	}
	closing := strings.IndexByte(spec[search:], ']')
	if closing < 0 {
		return regexp.QuoteMeta("["), open
	}
	end = search + closing
	var body strings.Builder
	for _, member := range spec[members:end] {
		if strings.ContainsRune(`\[]^`, member) {
			body.WriteByte('\\')
		}
		body.WriteRune(member)
	}
	class = "[" + body.String() + "]"
	if negated {
		class = "[^" + body.String() + "]"
	}
	if _, err := regexp.Compile(class); err != nil {
		return regexp.QuoteMeta(spec[open : end+1]), end
	}
	return class, end
}

func withoutComment(line string) string {
	var quote byte
	for i := 0; i < len(line); i++ {
		switch c := line[i]; {
		case quote == '"' && c == '\\':
			i++
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"':
			quote = c
		case c == '#' && (i == 0 || line[i-1] == ' ' || line[i-1] == '\t'):
			return line[:i]
		}
	}
	return line
}

// laneGeneratedTrees maps each untracked directory a recipe enters to the tracked
// generator that writes it. What the shell reads there, the generator wrote.
// gatekit:fixture each generated directory and the generator whose change is its read
var laneGeneratedTrees = map[string]string{
	"build/composition-frontend": "backend/tools/gen-composition",
}

// generatorOf is the read a cd into dir makes. The census cannot know what an
// untracked directory holds unless a generator is declared for it.
func (tree repoTree) generatorOf(dir string) ([]string, error) {
	if dir == "." || tree.dirs[dir] || strings.HasPrefix(dir, outsideRepository) {
		return nil, nil
	}
	for generated, generator := range laneGeneratedTrees {
		if dir == generated || strings.HasPrefix(dir, generated+"/") {
			return tree.resolveRead(generator, []string{"."}), nil
		}
	}
	return nil, fmt.Errorf("the census cannot see into %s, which the tree does not hold: name the generator that writes it in laneGeneratedTrees", dir)
}

// cdTarget refuses a cd the census cannot place: to home, back, an absolute path,
// or a name the shell expands.
func cdTarget(cwd string, words []string) (string, error) {
	if len(words) == 2 && slices.Contains(workspaceRoots, strings.Trim(words[1], `"`)) {
		return ".", nil
	}
	if len(words) != 2 || words[1] == "-" || strings.HasPrefix(words[1], "/") || strings.HasPrefix(words[1], "~") ||
		strings.ContainsAny(words[1], "$\"'`*?[") {
		return cwd, fmt.Errorf("the census cannot follow %q, so it cannot place what the shell reads after it", strings.Join(words, " "))
	}
	next := path.Join(cwd, words[1])
	if strings.HasPrefix(cwd, outsideRepository) && !strings.HasPrefix(next, outsideRepository) {
		next = outsideRepository
	}
	return next, nil
}

// workspaceRoots are the spellings of the checkout's root a workflow step may cd to.
var workspaceRoots = []string{"$GITHUB_WORKSPACE", "${GITHUB_WORKSPACE}"}
