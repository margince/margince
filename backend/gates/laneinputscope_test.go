// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind census H3

package gates

// A path-filtered lane runs on a change to the scripts it executes.
//
// CI classifies a pull request with dorny/paths-filter and gates each lane on
// one of the resulting scopes. That is a real saving and it has one failure
// mode: a scope that omits a file the lane runs means an edit to that file
// alone skips the only lane that would have executed it. The lane reports
// SKIPPED, the aggregate is content, and the edit ships never once run.
//
// It has already happened. `live-boot` is the README quickstart run literally —
// `make seed-dev` then `make verify-boot` — and the `e2e` scope named
// backend/, frontend/, the dev compose stack, extensions/, fixtures/ and
// composition/ but neither `scripts/**` nor the Makefile that reaches them. A
// change to the dev seeder and to the boot proof, which is to say a change to
// precisely what that lane does, classified as touching nothing the lane cares
// about. The `frontend` scope had the same hole around
// check-contract-frontend-drift.sh.
//
// So the obligation is derived from what the lanes RUN rather than kept as a
// list beside them: every root script a filtered job reaches — directly, or
// through a make target and its prerequisites — must be matched by that job's
// own scope. A script added to a lane's recipe next month arrives here as a
// failure instead of as a lane that quietly stopped covering it.
//
// A script's own dependencies count too: a helper it `source`s is followed,
// transitively, so an edit to the helper alone still runs the lane.

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

const (
	// The classifier and the lanes it gates live in the merge gate; the
	// Makefile it invokes is the root one, which is where every `make <target>`
	// in a workflow resolves.
	classifierWorkflow = workflowDir + "/ci.yml"
	rootMakefile       = "../Makefile"
	// The step that does the classifying, identified by the action it uses
	// rather than by its name or position.
	pathsFilterAction = "dorny/paths-filter"
	// The path every filtered job needs the moment it says `make` at all: the
	// Makefile is what decides which commands the lane runs.
	makefilePath = "Makefile"
)

// A job's guard names the scopes it runs under, e.g.
// `needs.changes.outputs.e2e == 'true' && …`.
var scopeGuard = regexp.MustCompile(`needs\.changes\.outputs\.(\w+)`)

// A repository script as a command names it: `./scripts/x.sh`,
// `bash scripts/x.sh`, `node scripts/x.mjs`, `frontend/scripts/x.sh`.
var scriptReference = regexp.MustCompile(`(?:frontend/)?scripts/[\w.-]+\.(?:sh|mjs|js|ts)`)

// The helper a script line sources: `source "$DIR/lib-x.sh"`,
// `. "$root/scripts/lib-x.sh"`. Every helper lives in scripts/.
var sourcedHelper = regexp.MustCompile(`(?m)^\s*(?:source|\.)\s+[^\n#]*?([\w.-]+\.sh)\b`)

// `make check-fe`, `make db-up && make migrate`.
var makeInvocation = regexp.MustCompile(`\bmake\s+([a-z][a-z0-9-]*)`)

// `SHELL := /bin/bash` after a target's colon: an assignment scoped to that
// target, which names no prerequisite.
var targetSpecificAssignment = regexp.MustCompile(`^[A-Z][A-Z0-9_]*\s*[:?+]?=`)

// A `NAME=value` word set for the duration of one recipe command.
var environmentAssignment = regexp.MustCompile(`^[A-Z][A-Z0-9_]*=\S*$`)

// Words that open a simple command without being its program:
// `if $(MAKE) x; then`, `do $(MAKE) y`, `! $(MAKE) z`, `( $(MAKE) w )`.
var shellKeywords = []string{"if", "then", "else", "elif", "do", "while", "until", "!", "{", "("}

// A redirection operator that stands apart from its file, as in `> build.log`.
var bareRedirection = regexp.MustCompile(`^[0-9]*(?:>>?|<<?|&>>?|>&|<&|<>|>\|)$`)

// A variable reference in either spelling make accepts.
var makeReference = regexp.MustCompile(`\$[({]([A-Z][A-Z0-9_]*)[)}]`)

// workflowFile is as much of a workflow as this gate reads.
type workflowFile struct {
	Jobs map[string]struct {
		If    string `yaml:"if"`
		Uses  string `yaml:"uses"`
		Steps []struct {
			Uses string `yaml:"uses"`
			Run  string `yaml:"run"`
			With struct {
				Filters string `yaml:"filters"`
			} `yaml:"with"`
		} `yaml:"steps"`
	} `yaml:"jobs"`
}

func readWorkflow(t *testing.T, path string) workflowFile {
	t.Helper()
	body, err := gatekit.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	var parsed workflowFile
	if err := unmarshalYAML(body, &parsed); err != nil {
		t.Fatalf("parsing %s: %v", path, err)
	}
	return parsed
}

// filterScopes is the classifier's own declaration: scope name to the patterns
// a path is matched against. The `filters:` input is YAML inside YAML, and its
// anchors mean one scope can be spelled as another plus extras — which is why
// the value is flattened rather than read as a flat list.
func filterScopes(t *testing.T, workflow workflowFile) map[string][]string {
	t.Helper()
	for _, job := range workflow.Jobs {
		for _, step := range job.Steps {
			if !strings.Contains(step.Uses, pathsFilterAction) {
				continue
			}
			var declared map[string]yaml.Node
			if err := unmarshalYAML([]byte(step.With.Filters), &declared); err != nil {
				t.Fatalf("parsing the %s filters: %v", pathsFilterAction, err)
			}
			scopes := map[string][]string{}
			for name, patterns := range declared {
				scopes[name] = flattenPatterns(&patterns)
			}
			return scopes
		}
	}
	t.Fatalf("no step in %s uses %s — the classifier was renamed or removed, and this gate was about to compare nothing", classifierWorkflow, pathsFilterAction)
	return nil
}

// flattenPatterns reads a scope's value: a list of patterns, and where one scope
// is spelled as another plus extras, an ANCHOR standing for that other list.
// Read as nodes rather than as decoded values so the alias is followed. The
// `backend_lint` scope is `*backend_db` plus `tools/**`, and a reader that
// stopped at the alias would judge it against one path.
func flattenPatterns(node *yaml.Node) []string {
	switch node.Kind {
	case yaml.ScalarNode:
		return []string{node.Value}
	case yaml.AliasNode:
		return flattenPatterns(node.Alias)
	case yaml.SequenceNode:
		var out []string
		for _, item := range node.Content {
			out = append(out, flattenPatterns(item)...)
		}
		return out
	default:
		// A shape the classifier does not use today. Returning nothing leaves
		// the scope narrower than it is, which fails loudly against a lane
		// rather than quietly claiming a path.
		return nil
	}
}

// recipeTarget is one Makefile rule as this gate reads it: what it pulls in and
// the command lines it runs. parseMakefile next door keeps only WHETHER a target
// works, because that is all a leg census needs; this one needs the commands
// themselves, which is the whole question here.
type recipeTarget struct {
	pulls   []string
	recipes []string
}

func parseRecipes(t *testing.T, path string) (map[string]*recipeTarget, map[string]string) {
	t.Helper()
	body, err := gatekit.ReadText(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	vars := readLiteralVars(body)
	targets := map[string]*recipeTarget{}
	var current []string
	for line := range strings.SplitSeq(body, "\n") {
		if strings.HasPrefix(line, "\t") {
			for _, name := range current {
				targets[name].recipes = append(targets[name].recipes, line)
			}
			continue
		}
		match := makeRuleLine.FindStringSubmatch(line)
		if strings.HasPrefix(line, "#") || match == nil {
			continue
		}
		current = strings.Fields(match[1])
		// `verify-demo: SHELL := /bin/bash` sets a variable FOR that target; the
		// words after the colon are an assignment, not prerequisites, and reading
		// them as edges puts `SHELL`, `:=` and a path into the graph.
		prerequisites := strings.Fields(expandRefs(match[2], vars))
		if targetSpecificAssignment.MatchString(match[2]) {
			prerequisites = nil
		}
		for _, name := range current {
			if targets[name] == nil {
				targets[name] = &recipeTarget{}
			}
			targets[name].pulls = append(targets[name].pulls, prerequisites...)
		}
	}
	return targets, vars
}

// expandRefs substitutes every `$(NAME)` this Makefile assigns literally, and
// leaves the rest STANDING. Blanking an unknown reference is what make itself
// does, and it is the wrong answer here: `$(MAKE)` is set by make rather than by
// the file, so expanding it to nothing turned every `$(MAKE) fe-drift` line into
// a bare word and the walk stopped following delegations — a census reading a
// smaller graph and reporting a pass, which is the one way it must not break.
//
// The honest limit is a script named through a variable built from another
// variable: the ceiling is a few passes, and the top of this file says so.
func expandRefs(text string, vars map[string]string) string {
	for range 5 {
		next := makeReference.ReplaceAllStringFunc(text, func(ref string) string {
			name := makeVariable.FindStringSubmatch(ref)
			if value, ok := vars[nameOf(name)]; ok {
				return value
			}
			return ref
		})
		if next == text {
			return text
		}
		text = next
	}
	return text
}

// scriptsUnder walks a make target over its prerequisites and its sub-make
// delegations, collecting every repository script the recipes name.
func scriptsUnder(targets map[string]*recipeTarget, vars map[string]string, root string) []string {
	found := map[string]bool{}
	seen := map[string]bool{}
	var walk func(string)
	walk = func(name string) {
		if seen[name] {
			return
		}
		seen[name] = true
		target := targets[name]
		if target == nil {
			return
		}
		next := slices.Clone(target.pulls)
		for _, recipe := range target.recipes {
			command := expandRefs(recipe, vars)
			for _, script := range scriptReference.FindAllString(command, -1) {
				found[script] = true
			}
			next = append(next, delegatedTargets(command)...)
		}
		for _, name := range next {
			walk(name)
		}
	}
	walk(root)
	return sorted(found)
}

// delegatedTargets reads the targets a `$(MAKE) a b` line pulls in. A `-C` line
// runs a different Makefile, so it adds no edge to this graph.
func delegatedTargets(command string) []string {
	var targets []string
	for _, sub := range subMakes(command) {
		if sub.dir == "" {
			targets = append(targets, sub.targets...)
		}
	}
	return targets
}

// subMake is one `$(MAKE)` simple command: the directory `-C` sends it to, or
// "" for this Makefile, and the targets it names.
type subMake struct {
	dir     string
	targets []string
}

// subMakes strips the environment prefix first, because `make check` starts
// its lanes as `@CHECK_WRITERS_RAN=1 PHASE_TIMER_OWNED=1 $(MAKE) …`. A reader
// that required the line to open with $(MAKE) would follow no lane at all.
//
// Each simple command of the line counts on its own, because `make sbom-gate`
// runs `$(MAKE) sbom` inside a shell loop written on one line.
func subMakes(command string) []subMake {
	var found []subMake
	for _, simple := range simpleCommands(strings.TrimLeft(command, " \t@+-")) {
		// Words, not a split on " ": make separates a recipe's words with a tab
		// as readily as with a space.
		words := strings.Fields(simple)
		for len(words) > 0 && (slices.Contains(shellKeywords, words[0]) || environmentAssignment.MatchString(words[0])) {
			words = words[1:]
		}
		if len(words) == 0 || words[0] != "$(MAKE)" {
			continue
		}
		var sub subMake
		for i := 1; i < len(words); i++ {
			word := words[i]
			if word == "-C" && i+1 < len(words) {
				i++
				sub.dir = words[i]
				continue
			}
			if bareRedirection.MatchString(word) {
				i++ // the file after `>` is no target either
				continue
			}
			// A flag, a redirection with its file attached, a reference and a
			// `NAME=value` override all name no target.
			if strings.HasPrefix(word, "-") || strings.ContainsAny(word, "$()<>") || environmentAssignment.MatchString(word) {
				continue
			}
			sub.targets = append(sub.targets, word)
		}
		found = append(found, sub)
	}
	return found
}

// simpleCommands splits a recipe line where a shell ends one simple command:
// at `;`, `&&`, `||` and `|` outside quotes, so `echo "a; b"` stays one.
func simpleCommands(line string) []string {
	var texts []string
	for _, command := range shellList(line) {
		texts = append(texts, command.text)
	}
	return texts
}

// shellCommand is one simple command and the operator that comes before it,
// empty for the first.
type shellCommand struct {
	text, after string
}

func shellList(line string) []shellCommand {
	var commands []shellCommand
	var quote byte
	start, after := 0, ""
	for i := 0; i < len(line); i++ {
		switch c := line[i]; {
		case quote != 0:
			if c == quote {
				quote = 0
			} else if c == '\\' && quote == '"' {
				i++
			}
		case c == '\\':
			i++
		case c == '\'' || c == '"':
			quote = c
		case c == ';' || c == '|' || (c == '&' && i+1 < len(line) && line[i+1] == '&'):
			commands = append(commands, shellCommand{line[start:i], after})
			after = string(c)
			if c != ';' && i+1 < len(line) && line[i+1] == c {
				after += string(c)
				i++
			}
			start = i + 1
		}
	}
	return append(commands, shellCommand{line[start:], after})
}

func sorted(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for key := range set {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

// filteredLane is one CI job that runs only when the classifier says its scope
// changed, together with every repository input its steps name.
type filteredLane struct {
	name   string
	scopes []string
	inputs []string
}

// filteredLanes reads the merge gate for jobs guarded by a classifier scope. A
// job that delegates to a reusable lane workflow carries no steps of its own, so
// the callee's steps are read as the job's.
// filteredLanes takes the scopes read from the same workflow, so a job guarded
// only by an output that filters no path is left out.
func filteredLanes(t *testing.T, workflow workflowFile, scopes map[string][]string) []filteredLane {
	t.Helper()
	targets, vars := parseRecipes(t, rootMakefile)
	var lanes []filteredLane
	for name, job := range workflow.Jobs {
		lane := filteredLane{name: name}
		// An output the classifier derives from the event alone, such as
		// full_lane, filters no path, so a job it alone guards skips no edit.
		for _, match := range scopeGuard.FindAllStringSubmatch(job.If, -1) {
			if _, ok := scopes[match[1]]; ok {
				lane.scopes = append(lane.scopes, match[1])
			}
		}
		if lane.scopes == nil {
			continue
		}
		commands := jobCommands(t, workflow, job.Uses, name)
		inputs := map[string]bool{}
		for _, command := range commands {
			for _, script := range scriptReference.FindAllString(command, -1) {
				inputs[script] = true
			}
			for _, invocation := range makeInvocation.FindAllStringSubmatch(command, -1) {
				inputs[makefilePath] = true
				for _, script := range scriptsUnder(targets, vars, invocation[1]) {
					inputs[script] = true
				}
			}
		}
		lane.inputs = withSourcedHelpers(t, sorted(inputs))
		lanes = append(lanes, lane)
	}
	slices.SortFunc(lanes, func(a, b filteredLane) int { return strings.Compare(a.name, b.name) })
	return lanes
}

// withSourcedHelpers adds every scripts/ helper the inputs source, and the
// helpers those source in turn.
func withSourcedHelpers(t *testing.T, inputs []string) []string {
	t.Helper()
	found := map[string]bool{}
	queue := slices.Clone(inputs)
	for len(queue) > 0 {
		input := queue[0]
		queue = queue[1:]
		if found[input] {
			continue
		}
		found[input] = true
		if !strings.HasSuffix(input, ".sh") {
			continue
		}
		body, err := gatekit.ReadText(filepath.Join("..", input))
		if err != nil {
			t.Fatalf("reading %s, a script a lane runs: %v", input, err)
		}
		for _, match := range sourcedHelper.FindAllStringSubmatch(body, -1) {
			helper := scriptsDirPrefix + match[1]
			if _, err := os.Stat(filepath.Join("..", helper)); err == nil {
				queue = append(queue, helper)
			}
		}
	}
	return sorted(found)
}

// jobCommands is every `run:` in the job, following a `uses:` into the reusable
// lane workflow that holds the steps.
func jobCommands(t *testing.T, workflow workflowFile, uses, jobName string) []string {
	t.Helper()
	var commands []string
	for _, step := range workflow.Jobs[jobName].Steps {
		if step.Run != "" {
			commands = append(commands, step.Run)
		}
	}
	if !strings.HasPrefix(uses, "./") {
		return commands
	}
	lane := readWorkflow(t, filepath.Join("..", strings.TrimPrefix(uses, "./")))
	for _, job := range lane.Jobs {
		for _, step := range job.Steps {
			if step.Run != "" {
				commands = append(commands, step.Run)
			}
		}
	}
	return commands
}

// unscoped answers which of a lane's inputs no scope of its own claims.
func unscoped(lane filteredLane, scopes map[string][]string) []string {
	var missing []string
	for _, input := range lane.inputs {
		claimed := false
		for _, scope := range lane.scopes {
			claimed = claimed || scopeClaims(input, scopes[scope])
		}
		if !claimed {
			missing = append(missing, input)
		}
	}
	return missing
}

// scopeClaims answers the pattern shapes the classifier uses. They are the
// whole tree, a literal path, a tree with its directory, a glob in one
// directory, and a basename anywhere. An unknown shape
// claims nothing. This gate must not pass over patterns it never read.
func scopeClaims(path string, patterns []string) bool {
	for _, pattern := range patterns {
		pattern = strings.Trim(pattern, "'")
		switch {
		case pattern == "**", pattern == path:
			return true
		case strings.HasSuffix(pattern, "/**") &&
			(path == strings.TrimSuffix(pattern, "/**") || strings.HasPrefix(path, strings.TrimSuffix(pattern, "**"))):
			return true
		case globInOneDirectory(pattern, path):
			return true
		case strings.HasPrefix(pattern, "**/") &&
			(path == strings.TrimPrefix(pattern, "**/") ||
				strings.HasSuffix(path, strings.TrimPrefix(pattern, "**"))):
			return true
		}
	}
	return false
}

// globInOneDirectory matches `scripts/release*` the way paths-filter does: the
// star stops at a slash.
func globInOneDirectory(pattern, path string) bool {
	if strings.Contains(pattern, "**") {
		return false
	}
	matched, err := filepath.Match(pattern, path)
	return err == nil && matched
}

func TestEveryFilteredLaneRunsOnAChangeToTheScriptsItExecutes(t *testing.T) {
	t.Parallel()
	workflow := readWorkflow(t, classifierWorkflow)
	scopes := filterScopes(t, workflow)
	lanes := filteredLanes(t, workflow, scopes)

	// A classifier that stopped being recognised, or a workflow whose jobs
	// stopped being guarded, would leave nothing to judge and report a pass.
	if len(lanes) == 0 {
		t.Fatalf("%s has no job guarded by a classifier scope — this census read an empty tree", classifierWorkflow)
	}
	if len(scopes) == 0 {
		t.Fatalf("the %s step declares no scopes — this census had nothing to match against", pathsFilterAction)
	}
	for _, lane := range lanes {
		missing := unscoped(lane, scopes)
		if len(missing) == 0 {
			continue
		}
		t.Errorf("the %s job runs %s, and its scope %v claims none of them.\n"+
			"An edit to one of those files alone classifies as touching nothing this lane cares about: "+
			"the lane reports SKIPPED, the aggregate is content, and the change ships never once executed.\n"+
			"Add the paths to the scope in %s.",
			lane.name, strings.Join(missing, ", "), lane.scopes, classifierWorkflow)
	}
}

func TestAScriptReachedOnlyThroughMakeIsStillALaneInput(t *testing.T) {
	t.Parallel()
	workflow := readWorkflow(t, classifierWorkflow)
	lanes := filteredLanes(t, workflow, filterScopes(t, workflow))

	// The defect this gate was written for was reached through `make`, not named
	// in the workflow: live-boot's steps say `make seed-dev` and the seeder's
	// path appears nowhere in ci.yml. A walk that stopped at the make target
	// would judge that lane against the Makefile alone and pass it, so at least
	// one lane must owe a script no step spells out.
	// The EDGE, named: `make seed-dev` runs scripts/seed-dev.sh, `make
	// verify-boot` runs scripts/verify-boot.sh, and neither path appears in
	// ci.yml. Both halves are asserted from the Makefile, so this cannot be
	// satisfied by some unrelated lane happening to reach some unrelated script
	// — which is what "any lane owes any make-only script" allowed.
	targets, vars := parseRecipes(t, rootMakefile)
	for target, script := range map[string]string{
		"seed-dev":    "scripts/seed-dev.sh",
		"verify-boot": "scripts/verify-boot.sh",
		// Two delegations deep, the first from inside a shell loop on one line.
		"sbom-gate": "scripts/sbom-census.sh",
	} {
		found := scriptsUnder(targets, vars, target)
		if !slices.Contains(found, script) {
			t.Errorf("the walk from `make %s` does not reach %s, and the Makefile's recipe runs it: found %v.\n"+
				"A lane whose steps only say `make %s` is then judged against the Makefile alone, which is how a change to that script classified as touching nothing.",
				target, script, found, target)
		}
	}

	// And a lane actually owes one of those scripts without naming it, which is
	// the property the census depends on.
	owed := map[string][]string{}
	for _, lane := range lanes {
		named := strings.Join(jobCommands(t, workflow, workflow.Jobs[lane.name].Uses, lane.name), "\n")
		for _, input := range lane.inputs {
			if input != makefilePath && !strings.Contains(named, input) {
				owed[lane.name] = append(owed[lane.name], input)
			}
		}
	}
	if len(owed) == 0 {
		t.Errorf("no lane owes a script that only its make targets name, and live-boot owes two — the workflow reader stopped following `run: make …` into the Makefile")
	}
}

func TestTheCensusFailsOnAScopeThatOmitsAScriptItsLaneRuns(t *testing.T) {
	t.Parallel()
	workflow := readWorkflow(t, classifierWorkflow)
	scopes := filterScopes(t, workflow)
	lanes := filteredLanes(t, workflow, scopes)

	// The gate's own falsification, and the defect it shipped against: take the
	// live classifier, drop the scripts from one scope, and the lane that runs
	// them must come back unclaimed. Without this, a matcher that quietly
	// claimed everything would keep this file green forever.
	for _, lane := range lanes {
		narrowed := map[string][]string{}
		for name, patterns := range scopes {
			kept := make([]string, 0, len(patterns))
			for _, pattern := range patterns {
				claimsScripts := strings.HasPrefix(pattern, "scripts/") || pattern == "**"
				if !slices.Contains(lane.scopes, name) || !claimsScripts {
					kept = append(kept, pattern)
				}
			}
			narrowed[name] = kept
		}
		scripts := 0
		for _, input := range lane.inputs {
			if strings.HasPrefix(input, "scripts/") {
				scripts++
			}
		}
		if scripts == 0 {
			continue
		}
		if missing := unscoped(lane, narrowed); len(missing) == 0 {
			t.Errorf("%s: %d root script(s) this lane runs stayed claimed after every 'scripts/…' and '**' pattern was removed from its scope %v — the matcher claims paths no pattern covers, so the census cannot fail",
				lane.name, scripts, lane.scopes)
		}
	}
}

// A release script reaches lib-dist-version.sh only through its `source` line,
// so an edit to the helper alone must still count as an edit to the script.
func TestASourcedHelperIsStillALaneInput(t *testing.T) {
	t.Parallel()
	inputs := withSourcedHelpers(t, []string{"scripts/release-dist-version.sh"})
	if !slices.Contains(inputs, "scripts/lib-dist-version.sh") {
		t.Fatalf("the inputs of scripts/release-dist-version.sh are %v, want scripts/lib-dist-version.sh among them", inputs)
	}
}

func TestARecursiveMakeBehindAnEnvironmentPrefixIsStillAnEdge(t *testing.T) {
	t.Parallel()

	// `make check` starts its lanes behind an environment prefix, so a recursive
	// make after that prefix must count as an edge. A census that misses this
	// spelling undercounts the gates it starts.
	for command, want := range map[string][]string{
		"\t@PHASE_TIMER_OWNED=1 $(MAKE) check-backend":                         {"check-backend"},
		"\t@CHECK_WRITERS_RAN=1 PHASE_TIMER_OWNED=1 $(MAKE) -j4 check-lane-fe": {"check-lane-fe"},
		"\tPHASE_TIMER_OWNED=1 $(MAKE) -C backend check":                       nil,
		"\t$(MAKE) fe-drift":                   {"fe-drift"},
		"\t@bash scripts/phase-timer.sh reset": nil,
	} {
		if got := delegatedTargets(command); !slices.Equal(got, want) {
			t.Errorf("delegatedTargets(%q) = %v, want %v", command, got, want)
		}
	}
}

func TestARecursiveMakeInsideACompoundLineIsStillAnEdge(t *testing.T) {
	t.Parallel()

	// `make sbom-gate` retries `make sbom` inside a shell loop written on one
	// line, where no $(MAKE) opens the line. Each simple command counts on its
	// own, so the scripts behind such a line still reach the lane's scope.
	for command, want := range map[string][]string{
		"\t@set -e; \t for n in 1 2; do \t $(MAKE) sbom >/dev/null; \t if $(MAKE) sbom-check; then exit 0; fi; done": {"sbom", "sbom-check"},
		"\t@test -f gen.out || $(MAKE) gen 2>&1 | tee gen.log":                                                       {"gen"},
		"\t@test -d backend && $(MAKE) -C backend tools":                                                             nil,
		"\t@( $(MAKE) fe-lint )": {"fe-lint"},
		// A redirection can stand before a target, and only its file is not one.
		"\t@$(MAKE) >/dev/null fe-drift":   {"fe-drift"},
		"\t@$(MAKE) 2>&1 sbom-check":       {"sbom-check"},
		"\t@$(MAKE) > build.log gen check": {"gen", "check"},
		// A separator inside quotes joins nothing.
		"\t@$(MAKE) GO_TEST_FLAGS='-run=A|B' test-integration": {"test-integration"},
		"\t@echo \"run; $(MAKE) fe-lint by hand\"":             nil,
		// A `make check` lane: its log folder, the sub-make with its log, then
		// the script that reports the lane.
		"\t@mkdir -p .tmp/l && PHASE_LANE=fe $(MAKE) check-fe >.tmp/l/fe.log 2>&1; bash scripts/check-lane-end.sh fe $$? .tmp/l/fe.log": {"check-fe"},
	} {
		if got := delegatedTargets(command); !slices.Equal(got, want) {
			t.Errorf("delegatedTargets(%q) = %v, want %v", command, got, want)
		}
	}
}

func TestTheRecipeWalkReadsPrerequisitesAndDelegations(t *testing.T) {
	t.Parallel()
	targets, vars := parseRecipes(t, rootMakefile)

	// Two edges, both load-bearing, both invisible from a target's own recipe:
	// `make check` reaches its script gates through prerequisites, and the
	// frontend legs are pulled in by $(MAKE) lines. A walk that read only the
	// named target's own commands would find nothing behind either.
	for _, root := range []string{"check", "check-fe"} {
		if _, ok := targets[root]; !ok {
			t.Fatalf("%s declares no %q target — the walk was about to prove nothing", rootMakefile, root)
		}
		if scripts := scriptsUnder(targets, vars, root); len(scripts) == 0 {
			t.Errorf("the walk found no script behind `make %s`, which runs several: %s",
				root, fmt.Sprint(targets[root].pulls))
		}
	}
}
