// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package gates

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

var (
	includeLine = regexp.MustCompile(`(?m)^ *(-|s)?include\s+(.+)$`)
	// fallbackRule is a match-anything rule or .DEFAULT, which make runs for a
	// target no rule names. Its recipe is inline after ";" or on tab lines.
	fallbackRule = regexp.MustCompile(`(?m)^(?:%|\.DEFAULT)\s*:[^;\n]*(?:;(.*))?\n((?:\t.*\n?)*)`)
	// makefileNames are the names make looks for in a directory, in its order.
	makefileNames = []string{"GNUmakefile", "makefile", "Makefile"}
)

// makefile is one directory's Makefile with the files it includes folded in.
type makefile struct {
	files   []string
	targets map[string]*recipeTarget
	vars    map[string]string
	// fallback is the recipe make runs for a target no rule names.
	fallback []string
	// expanded holds every variable in any form, for make's own functions.
	expanded map[string]string
	// defaultGoal is the target a make call that names none makes.
	defaultGoal string
	// topLevel holds the lines outside a recipe, which make expands as it loads.
	topLevel []string
}

func loadMakefile(t *testing.T, root string, tree repoTree, dir string) (makefile, error) {
	t.Helper()
	main := ""
	for _, name := range makefileNames {
		if candidate := path.Join(dir, name); main == "" && tree.files[candidate] {
			main = candidate
		}
	}
	if main == "" {
		return makefile{}, fmt.Errorf("make runs in %s, which holds no Makefile", dir)
	}
	loaded := makefile{targets: map[string]*recipeTarget{}}
	reading := &makeReading{root: root, dir: dir, exists: func(file string) bool { return tree.files[file] }}
	if err := reading.read(main); err != nil {
		return loaded, err
	}
	files := reading.files
	loaded.vars = readLiteralVars(reading.text.String())
	loaded.topLevel, loaded.expanded = makeText(reading.text.String())
	for _, file := range files {
		targets, _ := parseRecipes(t, filepath.Join(root, file))
		for name, target := range targets {
			if loaded.targets[name] == nil {
				loaded.targets[name] = &recipeTarget{}
			}
			loaded.targets[name].pulls = append(loaded.targets[name].pulls, target.pulls...)
			loaded.targets[name].recipes = append(loaded.targets[name].recipes, target.recipes...)
		}
		body, err := gatekit.ReadText(filepath.Join(root, file))
		if err != nil {
			return loaded, err
		}
		for _, rule := range fallbackRule.FindAllStringSubmatch(body, -1) {
			if inline := strings.TrimSpace(rule[1]); inline != "" {
				loaded.fallback = append(loaded.fallback, inline)
			}
			if tabbed := strings.TrimRight(rule[2], "\n"); tabbed != "" {
				loaded.fallback = append(loaded.fallback, strings.Split(tabbed, "\n")...)
			}
		}
	}
	loaded.files = files
	goal, err := defaultGoal(root, files)
	loaded.defaultGoal = goal
	return loaded, err
}

// makeReading is a Makefile read as make reads it. Each include line gives way
// to the files it includes, the order make sets variables in. files holds each
// file once; active is the chain of includes being read.
type makeReading struct {
	root, dir     string
	exists        func(string) bool
	files, active []string
	text          strings.Builder
}

// read takes in file and, in place of each include line, the files it names,
// each time it names them. A define body is text, not an include, and a continued
// line joins the next into one logical line, as make reads it.
func (m *makeReading) read(file string) error {
	if slices.Contains(m.active, file) {
		return fmt.Errorf("%s includes itself through %s, a loop the census does not follow", file, strings.Join(m.active, " > "))
	}
	m.active = append(m.active, file)
	defer func() { m.active = m.active[:len(m.active)-1] }()
	if !slices.Contains(m.files, file) {
		m.files = append(m.files, file)
	}
	body, err := gatekit.ReadText(filepath.Join(m.root, file))
	if err != nil {
		return err
	}
	defines := 0
	var held []string
	for line := range strings.SplitSeq(body, "\n") {
		held = append(held, line)
		if defines == 0 && (len(line)-len(strings.TrimRight(line, `\`)))%2 == 1 {
			continue
		}
		literal := defines > 0
		defines = defineDepth(defines, held[0])
		physical := held
		held = nil
		if err := m.take(file, physical, literal); err != nil {
			return err
		}
	}
	return m.take(file, held, defines > 0)
}

// take reads one logical line: its text, or the files its include names.
func (m *makeReading) take(file string, physical []string, literal bool) error {
	logical := logicalLine(physical)
	if literal || !includeLine.MatchString(logical) {
		for _, line := range physical {
			m.text.WriteString(line + "\n")
		}
		return nil
	}
	included, err := makefileIncludes(m.dir, file, logical, m.exists)
	if err != nil {
		return err
	}
	for _, next := range included {
		if err := m.read(next); err != nil {
			return err
		}
	}
	return nil
}

// logicalLine joins continued lines the way make does: each backslash-newline
// and the indent after it become one space.
func logicalLine(physical []string) string {
	parts := make([]string, len(physical))
	for i, line := range physical {
		if i < len(physical)-1 {
			line = strings.TrimSuffix(line, `\`)
		}
		if i > 0 {
			line = strings.TrimLeft(line, " \t")
		}
		parts[i] = line
	}
	return strings.Join(parts, " ")
}

type makeCall struct {
	dir, target string
}

// GNU Make skips an absent -include or sinclude file and fails on an absent plain
// include. A comment ends the list of names.
func makefileIncludes(dir, file, body string, exists func(string) bool) ([]string, error) {
	var files []string
	for _, include := range includeLine.FindAllStringSubmatch(body, -1) {
		names, _, _ := strings.Cut(include[2], "#")
		for _, word := range strings.Fields(names) {
			included := path.Join(dir, word)
			switch {
			case strings.ContainsAny(word, "$*?["):
				return nil, fmt.Errorf("%s includes %s, a name the census cannot spell out to tell absent from present", file, word)
			case exists(included):
				files = append(files, included)
			case include[1] == "":
				return nil, fmt.Errorf("%s includes %s, which is not in the tree", file, included)
			}
		}
	}
	return files, nil
}

// makeCalls reads both make and $(MAKE), and -C moves the directory a call runs in.
func makeCalls(dir, line string) ([]makeCall, error) {
	var calls []makeCall
	for _, command := range simpleCommands(strings.TrimLeft(line, " \t@+-")) {
		words := strings.Fields(strings.Trim(strings.TrimSpace(command), "()"))
		for len(words) > 0 && (environmentAssignment.MatchString(words[0]) || slices.Contains(shellKeywords, words[0])) {
			words = words[1:]
		}
		if len(words) == 0 || words[0] != "make" && words[0] != "$(MAKE)" {
			continue
		}
		spelled, err := makeOptions(words[1:])
		if err != nil {
			return nil, err
		}
		for _, sub := range subMakes("$(MAKE) " + strings.Join(spelled, " ")) {
			targets := sub.targets
			if len(targets) == 0 {
				targets = []string{""}
			}
			for _, target := range targets {
				calls = append(calls, makeCall{path.Join(dir, sub.dir), target})
			}
		}
	}
	return calls, nil
}

// makeOptions spells the directory of a make call as one -C, whichever way it is
// written, and drops each option's argument, which names no target. A makefile
// named with -f is one the census does not load, so it refuses the call.
func makeOptions(words []string) ([]string, error) {
	var dirs, kept []string
	for i := 0; i < len(words); i++ {
		word := words[i]
		name, value, attached := strings.Cut(strings.TrimPrefix(word, "--"), "=")
		switch {
		case word == "--":
			kept = append(kept, words[i+1:]...)
			i = len(words)
		case strings.HasPrefix(word, "--") && longMakeOption(name, "file", "makefile"):
			return nil, fmt.Errorf("make %s names a makefile the census does not load", word)
		case strings.HasPrefix(word, "--") && longMakeOption(name, "directory"):
			if !attached && i+1 < len(words) {
				i, value = i+1, words[i+1]
			}
			dirs = append(dirs, value)
		case strings.HasPrefix(word, "--") && longMakeOption(name, "include-dir", "old-file", "assume-old", "new-file", "assume-new", "what-if") && !attached:
			i++
		case strings.HasPrefix(word, "-") && !strings.HasPrefix(word, "--") && len(word) > 1:
			cluster, takes := makeCluster(word[1:])
			if takes == 'f' {
				return nil, fmt.Errorf("make %s names a makefile the census does not load", word)
			}
			argument := ""
			if takes != 0 {
				argument = word[strings.IndexByte(word, takes)+1:]
				if argument == "" && i+1 < len(words) {
					i, argument = i+1, words[i+1]
				}
			}
			if takes == 'C' {
				dirs = append(dirs, argument)
			}
			if cluster != "" {
				kept = append(kept, "-"+cluster)
			}
		default:
			kept = append(kept, word)
		}
	}
	if len(dirs) > 0 {
		kept = append([]string{"-C", path.Join(dirs...)}, kept...)
	}
	return kept, nil
}

// makeCluster is a short-option cluster up to the first option that takes an
// argument, and that option.
func makeCluster(cluster string) (flags string, takes byte) {
	if i := strings.IndexAny(cluster, "CfIoW"); i >= 0 {
		return cluster[:i], cluster[i]
	}
	return cluster, 0
}

// longMakeOption reports a long option make takes for one of names: getopt
// accepts any start of the name.
func longMakeOption(given string, names ...string) bool {
	for _, name := range names {
		if len(given) >= 2 && strings.HasPrefix(name, given) {
			return true
		}
	}
	return false
}

// reads names each read by the target whose recipe reads it, and lines holds each
// recipe line walked. subMakes counts the reads of recipes outside the root Makefile.
type recipeWalk struct {
	reads    []laneRead
	lines    []string
	subMakes int
	refused  []error
}

// laneRecipes walks the targets the frontend-scoped jobs make, through their
// prerequisites, $(MAKE) delegations and $(MAKE) -C into another Makefile.
func laneRecipes(t *testing.T, root string, tree repoTree, starts []makeCall) recipeWalk {
	t.Helper()
	makefiles := map[string]makefile{}
	var walked recipeWalk
	seen := map[string]bool{}
	var walk func(dir, name string)
	walk = func(dir, name string) {
		key := dir + "\x00" + name
		if seen[key] {
			return
		}
		seen[key] = true
		if _, loaded := makefiles[dir]; !loaded {
			loaded, err := loadMakefile(t, root, tree, dir)
			if err != nil {
				walked.refused = append(walked.refused, err)
			}
			makefiles[dir] = loaded
			for _, file := range loaded.files {
				walked.reads = append(walked.reads, laneRead{"make", file})
			}
			for _, line := range loaded.topLevel {
				reads, err := makeFunctionReads(tree, dir, line, loaded.expanded)
				if err != nil {
					walked.refused = append(walked.refused, fmt.Errorf("the Makefile in %s: %w", dir, err))
				}
				for _, read := range reads {
					walked.reads = append(walked.reads, laneRead{"make -C " + dir, read})
				}
			}
		}
		if name == "" {
			if name = makefiles[dir].defaultGoal; name == "" {
				walked.refused = append(walked.refused, fmt.Errorf("make in %s names no target and the Makefile there declares none", dir))
				return
			}
			walk(dir, name)
			return
		}
		reader := "make " + name
		if dir != "." {
			reader = "make -C " + dir + " " + name
		}
		recipes := makefiles[dir].fallback
		if target := makefiles[dir].targets[name]; target != nil {
			for _, pulled := range target.pulls {
				if strings.HasPrefix(pulled, "#") {
					break
				}
				walk(dir, pulled)
			}
			recipes = target.recipes
		} else if len(recipes) == 0 {
			walked.walkFile(tree, reader, path.Join(dir, name))
			return
		}
		for _, recipe := range commandLines(recipes) {
			command := strings.ReplaceAll(expandRefs(recipe, makefiles[dir].vars), "$@", name)
			walked.lines = append(walked.lines, command)
			functionReads, err := makeFunctionReads(tree, dir, recipe, makefiles[dir].expanded)
			if err != nil {
				walked.refused = append(walked.refused, fmt.Errorf("%s: %w", reader, err))
			}
			for _, read := range functionReads {
				walked.reads = append(walked.reads, laneRead{reader, read})
			}
			reads, calls, _, err := shellLine(tree, dir, dir, command)
			if err != nil {
				walked.refused = append(walked.refused, fmt.Errorf("%s: %w", reader, err))
			}
			for _, read := range reads {
				walked.reads = append(walked.reads, laneRead{reader, read})
				if dir != "." {
					walked.subMakes++
				}
			}
			for _, call := range calls {
				walk(call.dir, call.target)
			}
		}
	}
	for _, start := range starts {
		walk(start.dir, start.target)
	}
	return walked
}

// walkFile is a target no rule names: make reads it as a file the tree holds, or
// fails on it.
func (walked *recipeWalk) walkFile(tree repoTree, reader, file string) {
	if found := tree.resolveRead(file, []string{"."}); len(found) > 0 {
		walked.reads = append(walked.reads, laneRead{reader, found[0]})
		return
	}
	if !tree.files[file] && !tree.dirs[file] {
		walked.refused = append(walked.refused, fmt.Errorf("%s: no rule the census reads makes %s", reader, file))
	}
}

var (
	laneMakeAssignment = regexp.MustCompile(`^(?:(?:override|export|private)\s+)*([A-Za-z_][\w.-]*)\s*(:{1,3}=|\?=|\+=|!=|=)\s*(.*)$`)
	// targetVariable sets a variable for one target, after its colon.
	targetVariable = regexp.MustCompile(`^[^\t#=:]+:\s*(?:(?:override|export|private)\s+)*([A-Za-z_][\w.-]*)\s*(:{1,3}=|\?=|\+=|!=)\s*(.*)$`)
	makeVariableAt = regexp.MustCompile(`\$[({]([A-Za-z_][\w.-]*)[)}]`)
)

// makeText is the lines make expands as it loads a Makefile, and every variable
// it sets. A deferred assignment (=, ?=) expands only where it is used; any other
// line expands against the variables set above it.
func makeText(body string) (lines []string, vars map[string]string) {
	vars = map[string]string{}
	depth, define, value := 0, "", []string{}
	for _, line := range commandLines(strings.Split(body, "\n")) {
		next := defineDepth(depth, line)
		switch {
		case depth > 0 && next == 0:
			vars[define] = strings.Join(value, "\n")
		case depth > 0:
			value = append(value, line)
		case next > 0:
			define, value = defineOpens.FindStringSubmatch(line)[1], nil
		case strings.HasPrefix(line, "\t") || strings.HasPrefix(strings.TrimSpace(line), "#"):
		default:
			match := laneMakeAssignment.FindStringSubmatch(line)
			if match == nil {
				match = targetVariable.FindStringSubmatch(line)
			}
			switch {
			case match == nil:
				lines = append(lines, expandNow(line, vars))
			case !slices.Contains([]string{"=", "?=", "+="}, match[2]):
				setMakeVariable(vars, match[1], match[2], expandNow(match[3], vars))
				lines = append(lines, vars[match[1]])
			default:
				setMakeVariable(vars, match[1], match[2], match[3])
			}
		}
		depth = next
	}
	resolve := func(text string) string {
		return unsetBefore.ReplaceAllStringFunc(text, func(ref string) string {
			name := unsetBefore.FindStringSubmatch(ref)[1]
			if _, set := vars[name]; !set {
				return "$(" + name + ")"
			}
			return ""
		})
	}
	for i, line := range lines {
		lines[i] = resolve(line)
	}
	for name, value := range vars {
		vars[name] = resolve(value)
	}
	return lines, vars
}

// unsetBefore marks a reference to a name not set where make expands it. That
// is empty if a later line sets the name, and the environment's value if none does.
var unsetBefore = regexp.MustCompile("\x00([A-Za-z_][\\w.-]*)\x00")

func expandNow(text string, vars map[string]string) string {
	return makeVariableAt.ReplaceAllStringFunc(expandMake(text, vars), func(ref string) string {
		return "\x00" + makeVariableAt.FindStringSubmatch(ref)[1] + "\x00"
	})
}

func setMakeVariable(vars map[string]string, name, op, value string) {
	switch op {
	case "!=":
		vars[name] = "$(shell " + value + ")"
	case "+=":
		vars[name] = strings.TrimSpace(vars[name] + " " + value)
	case "?=":
		if _, set := vars[name]; !set {
			vars[name] = value
		}
	default:
		vars[name] = value
	}
}

// expandMake spells each variable reference and $(call) it can, a few levels deep.
func expandMake(text string, vars map[string]string) string {
	for range 8 {
		next := makeVariableAt.ReplaceAllStringFunc(text, func(ref string) string {
			if value, ok := vars[makeVariableAt.FindStringSubmatch(ref)[1]]; ok {
				return value
			}
			return ref
		})
		for _, call := range makeCallsOf(next, "call") {
			args := tsSplitTopLevel(call.args, ',')
			body, ok := vars[strings.TrimSpace(args[0])]
			if !ok {
				continue
			}
			for i, arg := range args[1:] {
				body = strings.ReplaceAll(body, fmt.Sprintf("$(%d)", i+1), arg)
			}
			next = strings.Replace(next, call.text, body, 1)
		}
		if next == text {
			return text
		}
		text = next
	}
	return text
}

type makeFunction struct {
	text, args string
}

// makeCallsOf finds each $(name …) in text, its parentheses balanced.
func makeCallsOf(text, name string) []makeFunction {
	var found []makeFunction
	for _, brackets := range []string{"()", "{}"} {
		opener := "$" + brackets[:1] + name + " "
		for from := 0; ; {
			open := strings.Index(text[from:], opener)
			if open < 0 {
				break
			}
			open += from
			depth, end := 0, -1
			for i := open + 1; i < len(text) && end < 0; i++ {
				switch text[i] {
				case brackets[0]:
					depth++
				case brackets[1]:
					if depth--; depth == 0 {
						end = i
					}
				}
			}
			if end < 0 {
				break
			}
			found = append(found, makeFunction{text[open : end+1], text[open+len(opener) : end]})
			from = end
		}
	}
	return found
}

// makeFunctionReads are the paths $(shell), $(file <) and $(wildcard) read in
// text. An $(eval), or a $(call) of a name the Makefile does not set, is refused.
func makeFunctionReads(tree repoTree, dir, text string, vars map[string]string) ([]string, error) {
	text = expandMake(text, vars)
	if len(makeCallsOf(text, "eval")) > 0 || len(makeCallsOf(text, "call")) > 0 {
		return nil, fmt.Errorf("%q expands through $(eval) or $(call), which the census cannot spell", strings.TrimSpace(text))
	}
	var found []string
	for _, shell := range makeCallsOf(text, "shell") {
		reads, calls, _, err := shellLine(tree, dir, dir, shell.args)
		if err != nil {
			return nil, err
		}
		if len(calls) > 0 {
			return nil, fmt.Errorf("%q runs make inside $(shell), which the census does not walk", shell.text)
		}
		found = append(found, reads...)
		found = append(found, tree.literalReads(path.Join(dir, "Makefile"), shell.args)...)
	}
	for _, file := range makeCallsOf(text, "file") {
		found = append(found, tree.resolveRead(strings.TrimSpace(strings.TrimLeft(file.args, "<")), []string{dir})...)
	}
	for _, wildcard := range makeCallsOf(text, "wildcard") {
		for _, pattern := range strings.Fields(wildcard.args) {
			found = append(found, tree.resolveRead(pattern, []string{dir})...)
		}
	}
	return found, nil
}

var goalSetting = regexp.MustCompile(`(?m)^\.DEFAULT_GOAL\s*:?=\s*(\S+)`)

// defaultGoal is .DEFAULT_GOAL, else the first rule's first target in the order
// make reads the files.
func defaultGoal(root string, files []string) (string, error) {
	first := ""
	for _, file := range files {
		body, err := gatekit.ReadFile(filepath.Join(root, file))
		if err != nil {
			return "", err
		}
		if set := goalSetting.FindSubmatch(body); set != nil {
			return string(set[1]), nil
		}
		for line := range strings.SplitSeq(string(body), "\n") {
			if rule := makeRuleLine.FindStringSubmatch(line); rule != nil && first == "" {
				first = strings.Fields(rule[1])[0]
			}
		}
	}
	return first, nil
}
