// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind budget H3

package gates

// Every workflow job carries a wall-clock ceiling.
//
// A job with no `timeout-minutes` inherits GitHub's default of SIX HOURS. That
// is not a bound, it is an outage: a required check that hangs holds the merge
// for a working day, and while it hangs it is indistinguishable from a queue
// backlog — so it is not even read as a failure while it does the damage.
//
// The case that motivated this: a stalled dependency download in the `uat` job
// sat in_progress for 2h20m against a lane that normally finishes in five
// minutes, and had to be cancelled by hand (#1836). Nothing in the product was
// wrong; nothing reported anything.
//
// Derived from the workflow tree rather than a list of job names, so a job
// added later is covered the day it is committed — which is the whole reason
// this is a fitness test and not a one-time edit. It lives beside the other
// gates that read ci.yml (laneconnbudget, frontendlaneparity,
// contractfrontendlane) rather than as a script in a fourth language.

import (
	"cmp"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

// workflowDir holds every workflow this repository runs. The list of FILES is
// read from disk for the same reason the job list is: a workflow added later is
// covered without anyone remembering to name it here.
const workflowDir = "../.github/workflows"

// actionDir holds this repository's own composite actions, which run steps the
// workflow files no longer spell themselves.
const actionDir = "../.github/actions"

// workflowJobs is the shape this gate needs and nothing more — decoding the
// whole GitHub schema would couple the gate to fields it does not judge.
type workflowJobs struct {
	Env  map[string]string `yaml:"env"`
	Jobs map[string]struct {
		//nolint:tagliatelle // GitHub names this key, not us.
		TimeoutMinutes int               `yaml:"timeout-minutes"`
		Uses           string            `yaml:"uses"`
		Env            map[string]string `yaml:"env"`
		Steps          []workflowStep    `yaml:"steps"`
	} `yaml:"jobs"`
}

// workflowStep is one step, in a workflow job or a composite action: both
// spellings carry the same fields these gates judge.
type workflowStep struct {
	Name string            `yaml:"name"`
	Uses string            `yaml:"uses"`
	Run  string            `yaml:"run"`
	Env  map[string]string `yaml:"env"`
	//nolint:tagliatelle // GitHub names this key, not us.
	TimeoutMinutes int `yaml:"timeout-minutes"`
}

// workflowFiles lists every workflow this repository runs.
//
// Both extensions, because GitHub Actions honours both. Globbing one would
// leave a caller blind to a whole class of workflow — the precise hole a
// derived check exists to not have.
func workflowFiles(t *testing.T) []string {
	t.Helper()
	var files []string
	for _, ext := range []string{"*.yml", "*.yaml"} {
		found, err := gatekit.Glob(filepath.Join(workflowDir, ext))
		if err != nil {
			t.Fatalf("listing %s workflows: %v", ext, err)
		}
		files = append(files, found...)
	}
	// A scan over nothing reports exactly like a clean tree, which is the
	// failure mode every derived check here has to close explicitly.
	if len(files) == 0 {
		t.Fatalf("no workflows found under %s; a gate reading them would pass vacuously", workflowDir)
	}
	return files
}

// readWorkflowJobs decodes one workflow down to the jobs and steps THIS gate
// judges. Five other gates in this package decode a workflow too, each to the
// fields it reads and no further; the shared name is the reader, not the shape.
func readWorkflowJobs(t *testing.T, path string) workflowJobs {
	t.Helper()
	raw, err := gatekit.ReadFile(path) // #nosec G304 -- a repo-relative workflow path from the glob above
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	var wf workflowJobs
	if err := unmarshalYAML(raw, &wf); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	if len(wf.Jobs) == 0 {
		t.Fatalf("%s declares no jobs; either it is not a workflow or these gates cannot see its jobs",
			filepath.Base(path))
	}
	return wf
}

func TestEveryWorkflowJobCarriesATimeoutCeiling(t *testing.T) {
	t.Parallel()
	for _, path := range workflowFiles(t) {
		wf := readWorkflowJobs(t, path)
		for _, name := range slices.Sorted(maps.Keys(wf.Jobs)) {
			job := wf.Jobs[name]
			// A job that only CALLS a reusable workflow cannot carry a timeout
			// of its own; the called workflow's jobs own one, and they are
			// checked on their own pass through this loop.
			if job.Uses != "" && len(job.Steps) == 0 {
				continue
			}
			if job.TimeoutMinutes == 0 {
				t.Errorf("%s: job %q has no timeout-minutes, so it inherits GitHub's six-hour default — "+
					"a hang there holds a required check for a working day while reading as a queue backlog",
					filepath.Base(path), name)
			}
		}
	}
}

// The commands in this tree that install from somewhere the runner image does
// not pin. `install-deps` shells out to apt inside the runner, so it depends on
// a mirror nobody here controls, and a slow one hangs with no output at all;
// the browser download reaches Playwright's own CDN.
//
// Two entries because the install is SPLIT: one step that hangs is one fault a
// reader can name, where the combined `--with-deps` form could only report that
// something in it did (#6972).
// One prefix rather than the spellings: `playwright install`, `install-deps`,
// `install --with-deps` and `install chromium` all begin this way, and a list of
// variants would miss the next one somebody writes — a bare `playwright install`
// fetches every browser and would have escaped a list naming chromium.
var unpinnedInstalls = []string{"playwright install"}

// elevatedPrefix is what may stand before `timeout` without un-bounding the
// command: `sudo`, its flags and the environment assignments it is given.
var elevatedPrefix = regexp.MustCompile(`^sudo\s+(-\S+\s+|\w+=\S+\s+)*`)

// aptMirrorSubcommands are the apt subcommands that fetch from the mirror.
var aptMirrorSubcommands = []string{"install", "reinstall", "update", "upgrade", "dist-upgrade", "full-upgrade", "build-dep"}

// dpkgFinishingFlags are the dpkg flags that unpack or finish an install.
var dpkgFinishingFlags = []string{"--configure", "-i", "--install", "--unpack"}

// aptOptionsWithValue take the next token as their value, so it is not the subcommand.
var aptOptionsWithValue = []string{"-o", "-c", "-t"}

// mutatesPackages reads one command by its tokens, because options may stand
// between the program and its subcommand: `apt-get -y install` is an install.
func mutatesPackages(cmd string) bool {
	tokens := strings.Fields(elevatedPrefix.ReplaceAllString(strings.TrimSpace(cmd), ""))
	if len(tokens) == 0 {
		return false
	}
	switch tokens[0] {
	case "dpkg":
		return slices.ContainsFunc(tokens[1:], func(tok string) bool {
			return slices.Contains(dpkgFinishingFlags, tok)
		})
	case "apt", "apt-get":
		skip := false
		for _, tok := range tokens[1:] {
			switch {
			case skip:
				skip = false
			case slices.Contains(aptOptionsWithValue, tok):
				skip = true
			case strings.HasPrefix(tok, "-"):
			default:
				return slices.Contains(aptMirrorSubcommands, tok)
			}
		}
	}
	return false
}

// shellSeparators cut a run into the commands it actually executes. A line is
// not a command: `timeout 1m true; pnpm exec playwright install` bounds `true`
// and installs unbounded, and the same holds for an unbounded fallback after
// `||`.
var shellSeparators = regexp.MustCompile(`[;&|]+|\n`)

// boundedByCommand asks whether every command that installs carries the bound
// itself.
//
// `--kill-after` is required, not decoration: plain `timeout` sends TERM at the
// deadline and then waits, so a child that ignores it runs until the job's own
// ceiling and the failure reports as the lane rather than as the install. A
// bound that can be ignored is a request.
func boundedByCommand(run string) bool {
	for _, cmd := range shellSeparators.Split(run, -1) {
		if !isUnpinnedInstall(cmd) {
			continue
		}
		cmd = elevatedPrefix.ReplaceAllString(strings.TrimSpace(cmd), "")
		if !strings.HasPrefix(cmd, "timeout ") || !strings.Contains(cmd, "--kill-after") {
			return false
		}
	}
	return true
}

// isUnpinnedInstall is the predicate the scan applies. The table below calls it
// rather than re-deriving the match, so a change to the list is judged by those
// cases instead of by two spellings agreeing with each other.
func isUnpinnedInstall(run string) bool {
	if slices.ContainsFunc(unpinnedInstalls, func(cmd string) bool {
		return strings.Contains(run, cmd)
	}) {
		return true
	}
	return slices.ContainsFunc(shellSeparators.Split(run, -1), mutatesPackages)
}

// A job ceiling bounds the damage; a step ceiling says WHERE.
//
// Without one, a stalled mirror spends the job's whole budget and reports
// "the job was cancelled" — which reads as the lane being slow, and sends the
// next contact to the change under review. The change under review is never the
// cause, because this step runs before a single test does.
// Which bound counts depends on WHERE the step runs: GitHub refuses
// timeout-minutes on a composite action's steps, so only the command bounds one
// there, while a workflow step takes either. And the bound has to prefix the
// install itself — a run that merely mentions the word is not bounded.
func TestTheBoundThatCountsDependsOnWhereTheStepRuns(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		step      workflowStep
		composite bool
		bound     bool
	}{
		{"workflow, step key", workflowStep{Run: "pnpm exec playwright install chromium", TimeoutMinutes: 6}, false, true},
		{"workflow, command", workflowStep{Run: "timeout --kill-after=30s 5m pnpm exec playwright install chromium"}, false, true},
		// TERM with no escalation: a child ignoring it runs to the job's ceiling.
		{"a bound that can be ignored", workflowStep{Run: "timeout 5m pnpm exec playwright install chromium"}, false, false},
		{"workflow, neither", workflowStep{Run: "pnpm exec playwright install chromium"}, false, false},
		// The key GitHub refuses on a composite step: a file carrying it fails
		// to load, so the scan must not read it as a bound.
		{"composite, step key", workflowStep{Run: "pnpm exec playwright install chromium", TimeoutMinutes: 6}, true, false},
		{"composite, command", workflowStep{Run: "timeout --kill-after=30s 5m pnpm exec playwright install chromium"}, true, true},
		// The word is in the run, but not on the line that installs.
		{"the bound is on another line", workflowStep{Run: "timeout --kill-after=30s 3m true\npnpm exec playwright install chromium"}, true, false},
		// Same line, different command: the bound belongs to `true`.
		{"the bound is on another command", workflowStep{Run: "timeout --kill-after=30s 1m true; pnpm exec playwright install chromium"}, true, false},
		// sudo and its environment may stand before the bound; they do not remove it.
		{"sudo, bounded", workflowStep{Run: "sudo DEBIAN_FRONTEND=noninteractive timeout --kill-after=30s 2m dpkg --configure -a"}, true, true},
		{"sudo, unbounded", workflowStep{Run: "sudo DEBIAN_FRONTEND=noninteractive dpkg --configure -a"}, true, false},
		{"apt, unbounded", workflowStep{Run: "sudo apt-get install -y libnss3"}, true, false},
		// Options before the subcommand do not hide it.
		{"apt, options first", workflowStep{Run: "sudo apt-get -y install libnss3"}, true, false},
		{"apt, option with a value", workflowStep{Run: "sudo apt -o Acquire::Retries=3 update"}, true, false},
		{"apt, bounded with options", workflowStep{Run: "sudo timeout --kill-after=30s 2m apt-get -y install libnss3"}, true, true},
		// An unbounded fallback after a bounded attempt.
		{"the fallback is unbounded", workflowStep{Run: "timeout --kill-after=30s 1m pnpm exec playwright install chromium || pnpm exec playwright install chromium"}, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			probe := &testing.T{}
			boundedInstalls(probe, "action.yml", "(probe)", []workflowStep{tc.step}, tc.composite)
			if probe.Failed() == tc.bound {
				t.Errorf("step %+v (composite=%v): failed=%v, want bounded=%v",
					tc.step, tc.composite, probe.Failed(), tc.bound)
			}
		})
	}
}

func TestTheUnpinnedInstallIsBoundedWhereverItRuns(t *testing.T) {
	t.Parallel()

	found := 0
	for _, path := range workflowFiles(t) {
		wf := readWorkflowJobs(t, path)
		for _, name := range slices.Sorted(maps.Keys(wf.Jobs)) {
			found += boundedInstalls(t, path, name, wf.Jobs[name].Steps, false)
		}
	}
	// Composite actions too: a step that moves into one leaves the workflow
	// tree, and a scan that only reads workflows would report the move as a
	// clean tree rather than as the step it stopped watching.
	for _, path := range compositeActionFiles(t) {
		found += boundedInstalls(t, path, "(composite)", readCompositeSteps(t, path), true)
	}
	if found == 0 {
		t.Errorf("no step in the workflow or action tree runs any of %q. Either they are gone — delete "+
			"this gate with them — or the scan stopped matching, which reads exactly like a clean tree",
			unpinnedInstalls)
	}
}

// boundedInstalls checks one step list and returns how many unpinned installs
// it held, so the caller can tell an empty corpus from a clean one.
func boundedInstalls(t *testing.T, path, job string, steps []workflowStep, composite bool) int {
	t.Helper()
	found := 0
	for _, step := range steps {
		if !isUnpinnedInstall(step.Run) {
			continue
		}
		found++
		// timeout-minutes counts ONLY in a workflow. GitHub refuses the key on
		// a composite action's steps and the whole action then fails to load,
		// so accepting it here would pass a file that can never run.
		if composite {
			if !boundedByCommand(step.Run) {
				t.Errorf("%s: step %q installs from an unpinned package repository and the install is "+
					"not prefixed by a `timeout` command. A composite action's steps cannot carry "+
					"timeout-minutes — GitHub refuses the key and the action fails to load — so the "+
					"command is the only bound available here",
					filepath.Base(path), step.Name)
			}
			continue
		}
		if step.TimeoutMinutes == 0 && !boundedByCommand(step.Run) {
			t.Errorf("%s: job %q, step %q installs from an unpinned package repository with no bound "+
				"of its own, so a stalled mirror spends the job's whole budget and reports as the lane "+
				"timing out rather than as the install hanging. Either timeout-minutes on the step, or "+
				"a `timeout` command prefixing the install",
				filepath.Base(path), job, step.Name)
		}
	}
	return found
}

// compositeActionFiles lists this repository's own composite actions.
func compositeActionFiles(t *testing.T) []string {
	t.Helper()
	var found []string
	// Both spellings, as the workflow glob takes both and for the same reason:
	// GitHub honours either, so reading one would leave a whole class of action
	// unscanned.
	for _, name := range []string{"action.yml", "action.yaml"} {
		matched, err := gatekit.Glob(filepath.Join(actionDir, "*", name))
		if err != nil {
			t.Fatalf("listing composite actions: %v", err)
		}
		found = append(found, matched...)
	}
	if len(found) == 0 {
		t.Fatalf("no composite actions found under %s; a gate reading them would pass vacuously", actionDir)
	}
	return found
}

func readCompositeSteps(t *testing.T, path string) []workflowStep {
	t.Helper()
	raw, err := gatekit.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	var action struct {
		Runs struct {
			Steps []workflowStep `yaml:"steps"`
		} `yaml:"runs"`
	}
	if err := unmarshalYAML(raw, &action); err != nil {
		t.Fatalf("parsing %s: %v", path, err)
	}
	return action.Runs.Steps
}

// What the scan above cannot see is a step that reaches the same mirror by
// another spelling, so the matcher is asserted in both directions on the
// spellings it must and must not answer to.
func TestTheInstallScanMatchesTheCommandAndNotItsNeighbours(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		run   string
		bound bool
	}{
		{"pnpm exec playwright install --with-deps chromium", true},
		{"pnpm install --frozen-lockfile\npnpm exec playwright install --with-deps chromium", true},
		{"npx playwright install --with-deps", true},
		// The split spellings, each an unpinned install in its own right.
		{"pnpm exec playwright install-deps chromium", true},
		{"pnpm exec playwright install chromium", true},
		// A bare install fetches every browser, and is the spelling a list of
		// variants would have missed.
		{"pnpm exec playwright install", true},
		{"sudo dpkg --configure -a", true},
		{"sudo apt-get install -y libnss3", true},
		{"sudo apt-get -y install libnss3", true},
		{"sudo -E apt -y update", true},
		{"sudo apt -o Acquire::Retries=3 upgrade", true},
		{"apt-get --no-install-recommends -y install libnss3", true},
		{"apt list --installed", false},
		{"dpkg -l", false},
		// Names apt without installing: the process-clearing step.
		{"sudo pkill -KILL -x 'apt|apt-get|dpkg'", false},
		{"pnpm install --frozen-lockfile --ignore-scripts", false},
		{"make frontend-e2e", false},
	} {
		if got := isUnpinnedInstall(tc.run); got != tc.bound {
			t.Errorf("%q: matched=%v, want %v", tc.run, got, tc.bound)
		}
	}
}

const (
	lowSpeedLimit = "GIT_HTTP_LOW_SPEED_LIMIT"
	lowSpeedTime  = "GIT_HTTP_LOW_SPEED_TIME"

	// Two tries of actions/checkout and the wait between them must fit in a five-minute job.
	maxLowSpeedSeconds = 120

	// Lower it only in a change that removes a workflow that checks out code.
	minFetchingWorkflows = 22
)

var gitFetchCommand = regexp.MustCompile(`\bgit(\s+\\\n|\s+-\S+(\s+[^\s-]\S*)?)*\s+(fetch|clone|pull|(submodule|remote)(\s+-\S+)*\s+update)\b|\bgh\s+repo\s+clone\b`)

// What it cannot see: a fetch inside a script that a step calls, or inside a third-party action.
func TestEveryWorkflowThatFetchesGivesUpOnADeadTransfer(t *testing.T) {
	t.Parallel()
	actions := map[string][]workflowStep{}
	for _, file := range compositeActionFiles(t) {
		actions[".github/actions/"+filepath.Base(filepath.Dir(file))] = readCompositeSteps(t, file)
	}
	fetching := 0
	for _, file := range workflowFiles(t) {
		fetches, problems := deadTransferProblems(readWorkflowJobs(t, file), actions)
		if fetches {
			fetching++
		}
		if len(problems) > 0 {
			t.Errorf("%s:\n  %s\n\nA stalled git transfer sends no error, so it uses up the job's whole "+
				"timeout-minutes. Declare %s: \"1000\" and %s: \"60\" in the workflow's top-level env. "+
				"git then exits 128 and actions/checkout tries again. A called workflow does not inherit "+
				"its caller's env, so each file declares both",
				filepath.Base(file), strings.Join(problems, "\n  "), lowSpeedLimit, lowSpeedTime)
		}
	}
	if fetching < minFetchingWorkflows {
		t.Errorf("found %d workflows that fetch code, want at least %d: the scan no longer matches how they fetch",
			fetching, minFetchingWorkflows)
	}
}

func deadTransferProblems(wf workflowJobs, actions map[string][]workflowStep) (fetches bool, problems []string) {
	var overrides []string
	for _, name := range slices.Sorted(maps.Keys(wf.Jobs)) {
		job := wf.Jobs[name]
		overrides = append(overrides, weakLowSpeedEnv(fmt.Sprintf("job %q", name), job.Env)...)
		steps, unknown := withCompositeSteps(job.Steps, actions)
		for _, action := range unknown {
			problems = append(problems, fmt.Sprintf("job %q uses %s, which is not a composite action under .github/actions", name, action))
		}
		for _, step := range steps {
			fetches = fetches || fetchesCode(step)
			where := fmt.Sprintf("job %q, step %q", name, cmp.Or(step.Name, step.Uses))
			overrides = append(overrides, weakLowSpeedEnv(where, step.Env)...)
			if strings.Contains(step.Run, "GIT_HTTP_LOW_SPEED_") {
				overrides = append(overrides, where+" sets the bound in its script, where this gate cannot judge the value")
			}
		}
	}
	if !fetches {
		return false, problems
	}
	for _, name := range []string{lowSpeedLimit, lowSpeedTime} {
		if _, declared := wf.Env[name]; !declared {
			problems = append(problems, "the workflow-level env does not declare "+name)
		}
	}
	problems = append(problems, weakLowSpeedEnv("the workflow", wf.Env)...)
	return true, append(problems, overrides...)
}

func weakLowSpeedEnv(where string, env map[string]string) []string {
	var weak []string
	if value, ok := env[lowSpeedLimit]; ok {
		if n, err := strconv.Atoi(value); err != nil || n <= 0 {
			weak = append(weak, fmt.Sprintf("%s sets %s=%q, want a number above 0", where, lowSpeedLimit, value))
		}
	}
	if value, ok := env[lowSpeedTime]; ok {
		if n, err := strconv.Atoi(value); err != nil || n <= 0 || n > maxLowSpeedSeconds {
			weak = append(weak, fmt.Sprintf("%s sets %s=%q, want 1 to %d seconds", where, lowSpeedTime, value, maxLowSpeedSeconds))
		}
	}
	return weak
}

func withCompositeSteps(steps []workflowStep, actions map[string][]workflowStep) (all []workflowStep, unknown []string) {
	for _, step := range steps {
		all = append(all, step)
		if !strings.HasPrefix(step.Uses, "./") {
			continue
		}
		inner, known := actions[filepath.Clean(step.Uses)]
		if !known {
			unknown = append(unknown, step.Uses)
			continue
		}
		nested, nestedUnknown := withCompositeSteps(inner, actions)
		all, unknown = append(all, nested...), append(unknown, nestedUnknown...)
	}
	return all, unknown
}

func fetchesCode(step workflowStep) bool {
	return isCheckout(step.Uses) || gitFetchCommand.MatchString(step.Run)
}

func isCheckout(uses string) bool {
	return strings.HasPrefix(strings.ToLower(uses), "actions/checkout@")
}

func TestTheDeadTransferScanJudgesEachPlaceAFetchReadsItsEnv(t *testing.T) {
	t.Parallel()
	const (
		bounded  = "env: {GIT_HTTP_LOW_SPEED_LIMIT: 1000, GIT_HTTP_LOW_SPEED_TIME: \"60\"}\n"
		checkout = "jobs: {a: {steps: [{uses: actions/checkout@v7}]}}"
	)
	actions := map[string][]workflowStep{
		".github/actions/fetches": {{Uses: "actions/checkout@v7"}},
		".github/actions/nests":   {{Uses: "./.github/actions/fetches"}},
		".github/actions/weakens": {{Uses: "actions/checkout@v7", Env: map[string]string{lowSpeedTime: "0"}}},
		".github/actions/builds":  {{Run: "make build"}},
	}
	for _, tc := range []struct {
		name, workflow string
		fetches        bool
		problems       int
	}{
		{"both variables", bounded + checkout, true, 0},
		{"no env", checkout, true, 2},
		{"the limit only", "env: {GIT_HTTP_LOW_SPEED_LIMIT: 1000}\n" + checkout, true, 1},
		{"the time only", "env: {GIT_HTTP_LOW_SPEED_TIME: 60}\n" + checkout, true, 1},
		{"a zero limit", "env: {GIT_HTTP_LOW_SPEED_LIMIT: 0, GIT_HTTP_LOW_SPEED_TIME: 60}\n" + checkout, true, 1},
		{"a zero time", "env: {GIT_HTTP_LOW_SPEED_LIMIT: 1000, GIT_HTTP_LOW_SPEED_TIME: 0}\n" + checkout, true, 1},
		{"a time past the maximum", "env: {GIT_HTTP_LOW_SPEED_LIMIT: 1000, GIT_HTTP_LOW_SPEED_TIME: 121}\n" + checkout, true, 1},
		{"a value only the runner knows", "env: {GIT_HTTP_LOW_SPEED_LIMIT: 1000, GIT_HTTP_LOW_SPEED_TIME: \"${{ vars.T }}\"}\n" + checkout, true, 1},
		{"env on the job alone", "jobs: {a: {env: {GIT_HTTP_LOW_SPEED_LIMIT: 1000, GIT_HTTP_LOW_SPEED_TIME: 60}, steps: [{uses: actions/checkout@v7}]}}", true, 2},
		{"a job override", bounded + "jobs: {a: {env: {GIT_HTTP_LOW_SPEED_TIME: 0}, steps: [{uses: actions/checkout@v7}]}}", true, 1},
		{"a step override", bounded + "jobs: {a: {steps: [{uses: actions/checkout@v7, env: {GIT_HTTP_LOW_SPEED_LIMIT: 0}}]}}", true, 1},
		{"a step override within the maximum", bounded + "jobs: {a: {steps: [{uses: actions/checkout@v7, env: {GIT_HTTP_LOW_SPEED_TIME: 90}}]}}", true, 0},
		{"a script override", bounded + "jobs: {a: {steps: [{run: GIT_HTTP_LOW_SPEED_TIME=0 git fetch origin}]}}", true, 1},
		{"no fetch", "jobs: {a: {steps: [{run: gh issue list}, {uses: ./.github/actions/builds}]}}", false, 0},
		{"a checkout in a composite action", "jobs: {a: {steps: [{uses: ./.github/actions/fetches}]}}", true, 2},
		{"a checkout in a nested composite action", "jobs: {a: {steps: [{uses: ./.github/actions/nests/}]}}", true, 2},
		{"an override in a composite action", bounded + "jobs: {a: {steps: [{uses: ./.github/actions/weakens}]}}", true, 1},
		{"a local action the scan cannot read", "jobs: {a: {steps: [{uses: ./tools/action}]}}", false, 1},
		{"git fetch", "jobs: {a: {steps: [{run: \"if ! git fetch -q origin; then exit 1; fi\"}]}}", true, 2},
		{"git with options first", "jobs: {a: {steps: [{run: git -C dir --no-pager -c a=b pull}]}}", true, 2},
		{"git on a continued line", "jobs: {a: {steps: [{run: \"git \\\\\\n  clone url\"}]}}", true, 2},
		{"git submodule update", "jobs: {a: {steps: [{run: git submodule --quiet update --init}]}}", true, 2},
		{"git remote update", "jobs: {a: {steps: [{run: git remote update}]}}", true, 2},
		{"gh repo clone", "jobs: {a: {steps: [{run: gh repo clone owner/name}]}}", true, 2},
		{"a remote and a submodule only read", "jobs: {a: {steps: [{run: git remote -v && git submodule status}]}}", false, 0},
		{"a git command that transfers nothing", "jobs: {a: {steps: [{run: git -C dir log --grep fetch}]}}", false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var wf workflowJobs
			if err := unmarshalYAML([]byte(tc.workflow), &wf); err != nil {
				t.Fatalf("parsing the planted workflow: %v", err)
			}
			fetches, problems := deadTransferProblems(wf, actions)
			if fetches != tc.fetches || len(problems) != tc.problems {
				t.Errorf("fetches=%v with problems %q, want fetches=%v and %d problems", fetches, problems, tc.fetches, tc.problems)
			}
		})
	}
}

const (
	// Twice the slowest healthy checkout, and two tries fit in a ten-minute job.
	maxCheckoutMinutes = 4

	// Lower it only in a change that removes a checkout.
	minCheckoutSteps = 121

	mergeWorkflow = "ci.yml"

	// The merge rules require this job's check, and `ci` does not wait for it.
	scanJob = "sonarcloud"
)

// A failed release job means a second run of all jobs, and dist refuses a version that is already out.
var releaseEntryWorkflows = []string{"release-tag.yml", "release.yml"}

// The limits and continue-on-error stay text, so an expression is a finding and not a decode error.
type checkoutWorkflow struct {
	Jobs map[string]checkoutJob `yaml:"jobs"`
}

type checkoutJob struct {
	//nolint:tagliatelle // GitHub names this key, not us.
	TimeoutMinutes string         `yaml:"timeout-minutes"`
	Uses           string         `yaml:"uses"`
	Needs          stringList     `yaml:"needs"`
	Steps          []checkoutStep `yaml:"steps"`
}

type checkoutStep struct {
	ID   string            `yaml:"id"`
	If   string            `yaml:"if"`
	Uses string            `yaml:"uses"`
	With map[string]string `yaml:"with"`
	//nolint:tagliatelle // GitHub names this key, not us.
	TimeoutMinutes string `yaml:"timeout-minutes"`
	//nolint:tagliatelle // GitHub names this key, not us.
	ContinueOnError string `yaml:"continue-on-error"`
}

type workflowJob struct{ file, name string }

func TestEveryCheckoutIsBoundedAndAMergeOrReleaseTriesTwice(t *testing.T) {
	t.Parallel()
	workflows := map[string]checkoutWorkflow{}
	for _, file := range workflowFiles(t) {
		raw, err := gatekit.ReadFile(file) // #nosec G304 -- a repo-relative workflow path from the glob
		if err != nil {
			t.Fatalf("reading %s: %v", file, err)
		}
		var wf checkoutWorkflow
		if err := unmarshalYAML(raw, &wf); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		workflows[filepath.Base(file)] = wf
	}
	actions := map[string][]workflowStep{}
	for _, file := range compositeActionFiles(t) {
		actions[filepath.Base(filepath.Dir(file))] = readCompositeSteps(t, file)
	}
	checkouts, problems := checkoutProblems(workflows, actions)
	if len(problems) > 0 {
		t.Errorf("%s\n\nactions/checkout can hang in git fetch with no output. Give each checkout "+
			"timeout-minutes: %d. In a job that a merge or a release needs, also give it an id and continue-on-error: true, "+
			"and repeat it in the next step with the same `uses` and `with` (a YAML alias) and "+
			"if: steps.<id>.outcome == 'failure'",
			strings.Join(problems, "\n"), maxCheckoutMinutes)
	}
	if checkouts < minCheckoutSteps {
		t.Errorf("found %d checkout steps, want at least %d: the scan no longer matches how jobs check out code",
			checkouts, minCheckoutSteps)
	}
}

func checkoutProblems(workflows map[string]checkoutWorkflow, actions map[string][]workflowStep) (checkouts int, problems []string) {
	twoTries, problems := twoTryJobs(workflows)
	for _, file := range slices.Sorted(maps.Keys(workflows)) {
		for _, name := range slices.Sorted(maps.Keys(workflows[file].Jobs)) {
			job := workflows[file].Jobs[name]
			found, wrong := checkoutLimitProblems(job)
			if twoTries[workflowJob{file, name}] {
				wrong = append(wrong, secondTryProblems(job.Steps)...)
			}
			for _, problem := range wrong {
				problems = append(problems, fmt.Sprintf("%s: job %q %s", file, name, problem))
			}
			checkouts += found
		}
	}
	for _, action := range slices.Sorted(maps.Keys(actions)) {
		if slices.ContainsFunc(actions[action], func(step workflowStep) bool { return isCheckout(step.Uses) }) {
			problems = append(problems, fmt.Sprintf("composite action %s checks out code, and GitHub refuses timeout-minutes there", action))
		}
	}
	return checkouts, problems
}

// A name it cannot follow is a problem, or a broken reference would shrink this set with no sign.
func twoTryJobs(workflows map[string]checkoutWorkflow) (jobs map[workflowJob]bool, problems []string) {
	jobs = map[workflowJob]bool{}
	var follow func(file, name string)
	follow = func(file, name string) {
		if jobs[workflowJob{file, name}] {
			return
		}
		job, exists := workflows[file].Jobs[name]
		if !exists {
			problems = append(problems, fmt.Sprintf("%s: a merge or a release needs job %q, which does not exist", file, name))
			return
		}
		jobs[workflowJob{file, name}] = true
		for _, need := range job.Needs {
			follow(file, need)
		}
		if job.Uses == "" {
			return
		}
		called := strings.TrimPrefix(job.Uses, "./.github/workflows/")
		if len(workflows[called].Jobs) == 0 {
			problems = append(problems, fmt.Sprintf("%s: job %q calls %s, which has no jobs this gate can read", file, name, job.Uses))
		}
		for _, inner := range slices.Sorted(maps.Keys(workflows[called].Jobs)) {
			follow(called, inner)
		}
	}
	follow(mergeWorkflow, aggregateJob)
	follow(mergeWorkflow, scanJob)
	if len(workflows[mergeWorkflow].Jobs[aggregateJob].Needs) == 0 {
		problems = append(problems, fmt.Sprintf("%s: job %q needs no job, so no merge job can be derived", mergeWorkflow, aggregateJob))
	}
	for _, file := range releaseEntryWorkflows {
		if len(workflows[file].Jobs) == 0 {
			problems = append(problems, file+": no jobs here, so no release job can be derived")
		}
		for _, name := range slices.Sorted(maps.Keys(workflows[file].Jobs)) {
			follow(file, name)
		}
	}
	return jobs, problems
}

func checkoutLimitProblems(job checkoutJob) (checkouts int, problems []string) {
	total := 0
	for i, step := range job.Steps {
		if !isCheckout(step.Uses) {
			continue
		}
		checkouts++
		limit, err := strconv.Atoi(step.TimeoutMinutes)
		if err != nil || limit < 1 || limit > maxCheckoutMinutes {
			problems = append(problems, fmt.Sprintf("has a checkout (step %d) with timeout-minutes %q, want 1 to %d",
				i+1, step.TimeoutMinutes, maxCheckoutMinutes))
		}
		total += limit
	}
	if checkouts == 0 {
		return 0, nil
	}
	if limit, err := strconv.Atoi(job.TimeoutMinutes); err != nil || limit <= total {
		problems = append(problems, fmt.Sprintf("has timeout-minutes %q, want a number above the %d minutes its checkouts may take",
			job.TimeoutMinutes, total))
	}
	return checkouts, problems
}

func secondTryProblems(steps []checkoutStep) (problems []string) {
	for i := 0; i < len(steps); i++ {
		first := steps[i]
		if !isCheckout(first.Uses) {
			continue
		}
		if i+1 == len(steps) || !isCheckout(steps[i+1].Uses) {
			problems = append(problems, fmt.Sprintf("has a checkout (step %d) with no second try in the next step", i+1))
			continue
		}
		i++
		second := steps[i]
		if first.ID == "" || first.ContinueOnError != "true" {
			problems = append(problems, "has a first try without an id and continue-on-error: true, so the second never runs")
		}
		if want := fmt.Sprintf("steps.%s.outcome == 'failure'", first.ID); bareCondition(second.If) != want {
			problems = append(problems, fmt.Sprintf("has a second try with if: %q, want %q", second.If, want))
		}
		if second.ContinueOnError != "" && second.ContinueOnError != "false" {
			problems = append(problems, "has a second try with continue-on-error, so the job goes on without its code")
		}
		if second.Uses != first.Uses || !maps.Equal(second.With, first.With) {
			problems = append(problems, "has a second try whose `uses` or `with` differs from the first")
		}
	}
	return problems
}

func bareCondition(condition string) string {
	bare := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(condition), "${{"), "}}")
	return normalizeCondition(bare)
}

func TestTheCheckoutScanFindsEachWayACheckoutCanStopAMergeOrARelease(t *testing.T) {
	t.Parallel()
	const (
		first    = "{uses: actions/checkout@v7, id: code, timeout-minutes: 4, continue-on-error: true, with: {fetch-depth: 0}}"
		second   = "{uses: actions/checkout@v7, if: steps.code.outcome == 'failure', timeout-minutes: 4, with: {fetch-depth: 0}}"
		twoTries = "{timeout-minutes: 10, steps: [" + first + ", " + second + "]}"
		bounded  = "{timeout-minutes: 5, steps: [{uses: actions/checkout@v7, timeout-minutes: 4}]}"
	)
	// No merge and no release needs the job `other`.
	type planted struct{ needs, needed, calls, lane, scan, other, action, byTag, byHand, dist string }
	good := planted{
		needs: "[needed, called]", needed: twoTries, calls: "./.github/workflows/_lane.yml",
		lane: twoTries, scan: twoTries, other: bounded, action: "make build",
		byTag:  "jobs: {tag: " + twoTries + "}",
		byHand: "jobs: {hand: {uses: ./.github/workflows/_dist.yml}}",
		dist:   twoTries,
	}
	twoTriesWith := func(old, replacement string) string { return strings.Replace(twoTries, old, replacement, 1) }
	secondWith := func(old, replacement string) string {
		return "{timeout-minutes: 10, steps: [" + first + ", " + strings.Replace(second, old, replacement, 1) + "]}"
	}
	for _, tc := range []struct {
		name  string
		plant func(*planted)
		want  string
	}{
		{"a tree that keeps every rule", func(*planted) {}, ""},
		{"needs written as a string", func(p *planted) { p.needs = "called" }, ""},
		{"a condition in expression marks", func(p *planted) {
			p.needed = secondWith("steps.code.outcome == 'failure'", "\"${{ steps.code.outcome == 'failure' }}\"")
		}, ""},
		{"no limit", func(p *planted) { p.other = "{timeout-minutes: 5, steps: [{uses: actions/checkout@v7}]}" }, `timeout-minutes ""`},
		{"a limit past the maximum", func(p *planted) {
			p.other = "{timeout-minutes: 30, steps: [{uses: actions/checkout@v7, timeout-minutes: 5}]}"
		}, `timeout-minutes "5"`},
		{"a limit only the runner knows", func(p *planted) {
			p.other = "{timeout-minutes: 30, steps: [{uses: actions/checkout@v7, timeout-minutes: \"${{ vars.T }}\"}]}"
		}, "vars.T"},
		{"a job limit the checkout can use up", func(p *planted) {
			p.other = "{timeout-minutes: 4, steps: [{uses: actions/checkout@v7, timeout-minutes: 4}]}"
		}, "above the 4 minutes"},
		{"a job limit two tries can use up", func(p *planted) {
			p.needed = twoTriesWith("timeout-minutes: 10", "timeout-minutes: 8")
		}, "above the 8 minutes"},
		{"a checkout in a composite action", func(p *planted) { p.action = "actions/checkout@v7" }, "composite action planted"},
		{"one try in a needed job", func(p *planted) { p.needed = bounded }, `job "needed" has a checkout (step 1) with no second try`},
		{"one try in a called workflow", func(p *planted) { p.lane = bounded }, `job "lane" has a checkout (step 1) with no second try`},
		{"one try in the scan", func(p *planted) { p.scan = bounded }, `job "sonarcloud" has a checkout (step 1) with no second try`},
		{"one try in a job that a needed job needs", func(p *planted) {
			p.needed, p.other = "{needs: other, timeout-minutes: 5}", bounded
		}, `job "other" has a checkout (step 1) with no second try`},
		{"a step between the tries", func(p *planted) {
			p.needed = twoTriesWith(first, "{run: make}, "+first+", {run: make}")
		}, "no second try"},
		{"a first try that ends the job", func(p *planted) {
			p.needed = twoTriesWith("continue-on-error: true", "continue-on-error: false")
		}, "the second never runs"},
		{"a tolerant second try", func(p *planted) {
			p.needed = secondWith("timeout-minutes: 4", "timeout-minutes: 4, continue-on-error: true")
		}, "goes on without its code"},
		{"a second try with other inputs", func(p *planted) { p.needed = secondWith("fetch-depth: 0", "fetch-depth: 1") }, "differs from the first"},
		{"a second try at another version", func(p *planted) { p.needed = secondWith("checkout@v7", "checkout@v6") }, "differs from the first"},
		{"a second try with no condition", func(p *planted) { p.needed = secondWith("if: steps.code.outcome == 'failure', ", "") }, `if: ""`},
		{"a second try that reads the forgiven result", func(p *planted) { p.needed = secondWith("outcome", "conclusion") }, "conclusion"},
		{"a second try that waits for another step", func(p *planted) { p.needed = secondWith("steps.code", "steps.build") }, "steps.build"},
		{"no needs", func(p *planted) { p.needs = "[]" }, "no merge job can be derived"},
		{"a need that does not exist", func(p *planted) { p.needs = "[needed, called, gone]" }, `job "gone", which does not exist`},
		{"a called workflow that does not exist", func(p *planted) { p.calls = "./.github/workflows/gone.yml" }, "gone.yml, which has no jobs"},
		{"one try in a release job", func(p *planted) { p.byTag = "jobs: {tag: " + bounded + "}" }, `job "tag" has a checkout (step 1) with no second try`},
		{"one try in a workflow that a release job calls", func(p *planted) { p.dist = bounded }, `job "dist" has a checkout (step 1) with no second try`},
		{"a missing release workflow", func(p *planted) { p.byTag = "" }, "release-tag.yml: no jobs here"},
		{"a release workflow with no jobs", func(p *planted) { p.byHand = "jobs: {}" }, "release.yml: no jobs here"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tree := good
			tc.plant(&tree)
			workflows := map[string]checkoutWorkflow{}
			for file, text := range map[string]string{
				"ci.yml": fmt.Sprintf("jobs:\n  ci: {needs: %s}\n  needed: %s\n  called: {uses: %s}\n  sonarcloud: %s\n  other: %s\n",
					tree.needs, tree.needed, tree.calls, tree.scan, tree.other),
				"_lane.yml":       "jobs: {lane: " + tree.lane + "}",
				"release-tag.yml": tree.byTag,
				"release.yml":     tree.byHand,
				"_dist.yml":       "jobs: {dist: " + tree.dist + "}",
			} {
				if text == "" {
					continue
				}
				var wf checkoutWorkflow
				if err := unmarshalYAML([]byte(text), &wf); err != nil {
					t.Fatalf("parsing the planted %s: %v", file, err)
				}
				workflows[file] = wf
			}
			_, problems := checkoutProblems(workflows, map[string][]workflowStep{"planted": {{Uses: tree.action}}})
			if (len(problems) == 0) != (tc.want == "") {
				t.Fatalf("problems %q, want %q", problems, tc.want)
			}
			for _, problem := range problems {
				if !strings.Contains(problem, tc.want) {
					t.Errorf("problem %q, want one that holds %q", problem, tc.want)
				}
			}
		})
	}
}
