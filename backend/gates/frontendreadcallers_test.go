// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package gates

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// outsideRepository stands for a temporary or home directory. A path there is
// not in the tree, so the filter has nothing to cover.
const outsideRepository = "\x00outside"

var (
	processArgument = regexp.MustCompile(`^process\s*\.\s*(?:argv\s*\[\s*(\d+)\s*\]|env\s*\.\s*([A-Za-z_]\w*))$`)
	// outsideWord is a shell word that names a directory outside the checkout:
	// one the runner or the system sets, an absolute path, or home.
	outsideWord = regexp.MustCompile(`^(?:\$\{?(?:RUNNER_TEMP|RUNNER_TOOL_CACHE|TMPDIR|HOME)\b\}?|\$\{\{\s*runner\.(?:temp|tool_cache)\s*\}\}|/|~)`)
	callerFile  = regexp.MustCompile(`(?:^|/)(?:Makefile|GNUmakefile|makefile|[^/]+\.mk|package\.json|[^/]+\.sh)$|^\.github/.+\.ya?ml$`)
)

// callerArguments is what process.argv[n] or process.env.X holds in a script:
// what each caller in the tree hands it. A caller whose value the census
// cannot spell, or a script no caller runs, is refused.
func (r *tsReader) callerArguments(file string, input []string) []pathValue {
	key := "argv\x00" + file + "\x00" + input[0]
	if r.working[key] {
		return nil
	}
	r.working[key] = true
	defer delete(r.working, key)
	position, err := strconv.Atoi(input[1])
	switch {
	case input[2] == "" && err != nil:
		r.mark("an argument index the census cannot spell")
		return nil
	case input[2] == "" && position == 0:
		return []pathValue{{outsideRepository, true}}
	case input[2] == "" && position == 1:
		return []pathValue{{file, true}}
	}
	values, sites := r.shellCallerArguments(file, position, input[2])
	for _, site := range r.scriptCallSites(file) {
		sites++
		switch {
		case input[2] != "":
			r.mark("an environment variable a script caller sets out of the census's sight")
		case position-1 < len(site.words)-site.at:
			argument := site.words[site.at+position-1]
			if len(argument) == 0 {
				r.mark("an argument a caller passes that the census cannot spell")
			}
			values = append(values, argument...)
		}
	}
	if sites == 0 {
		r.mark("a script no caller runs reads its arguments or environment")
	}
	return values
}

// shellCallerArguments reads the callers in workflows, Makefiles, package.json
// scripts and shell scripts: argument n, or an X=value set before the command.
func (r *tsReader) shellCallerArguments(file string, position int, variable string) (values []pathValue, sites int) {
	for _, caller := range r.callerTexts() {
		for _, line := range commandLines(strings.Split(caller.text, "\n")) {
			if !strings.Contains(line, path.Base(file)) {
				continue
			}
			for _, command := range simpleCommands(withoutComment(line)) {
				words, err := shellWords(command)
				if err != nil {
					if strings.Contains(command, path.Base(file)) {
						sites++
						r.mark("a caller command the census cannot split into words")
					}
					continue
				}
				at, unsure := scriptRunAt(words, func(word string) bool { return callsScript(caller.file, word, file) })
				if unsure {
					sites++
					r.mark("a launcher option the census cannot tell from the script it runs")
				}
				if elsewhere, _ := scriptRunAt(words, r.unplacedScript(caller.file, file)); at < 0 && elsewhere >= 0 {
					sites++
					r.mark("a caller that runs a script of this name from a directory the census does not place")
				}
				if at < 0 {
					continue
				}
				sites++
				word, found := "", false
				if variable != "" {
					for _, prefix := range words[:at] {
						word, found = strings.CutPrefix(strings.TrimLeft(prefix, "-"), variable+"=")
						if found {
							break
						}
					}
				} else if position-1 >= len(words)-at {
					continue
				} else {
					word, found = words[at+position-1], true
				}
				values = append(values, r.callerWord(caller.file, word, found)...)
			}
		}
	}
	return values, sites
}

// scriptLaunchers run the script named after their own options.
var scriptLaunchers = []string{"node", "tsx", "ts-node", "vite-node", "bun", "deno", "bash", "sh", "zsh", "exec", "env", "npx", "time", "command", "nohup"}

// launcherFlags are launcher options known to take no value. Before any other
// option, a path may be that option's value and not the script run.
var launcherFlags = []string{"--no-warnings", "--test", "--enable-source-maps", "--experimental-strip-types"}

// assignmentWord sets a variable for the command after it.
var assignmentWord = regexp.MustCompile(`^[A-Za-z_]\w*=`)

// evalLaunchers run inline code that an evalOption hands them, and no script.
var (
	evalLaunchers = []string{"node", "tsx", "ts-node", "bun"}
	evalOption    = regexp.MustCompile(`^(?:-[A-Za-z]*[ep]|--eval|--print)(?:=|$)`)
)

// scriptRunAt is the word of a command that runs a script isScript matches. That
// is the command itself, or the script a chain of launchers from it runs. A path
// in any other word only names it. A workflow's "- run:" and a recipe's @ come
// before the command. The second result reports a path a launcher may run past
// an option's value.
func scriptRunAt(words []string, isScript func(string) bool) (int, bool) {
	at := 0
	for at < len(words) && (assignmentWord.MatchString(words[at]) || slices.Contains(shellKeywords, words[at]) ||
		words[at] == "-" || strings.HasSuffix(words[at], ":")) {
		at++
	}
	return launchedAt(words, at, func(word string) bool { return isScript(strings.TrimLeft(word, "@+")) })
}

// unplacedScript matches a word that may run file from a directory the census
// does not place, as after a cd. It ends in file's name and names no tracked
// file from its caller's directory or the root.
func (r *tsReader) unplacedScript(caller, file string) func(string) bool {
	return func(word string) bool {
		word = strings.Trim(word, `"'`)
		return path.Base(word) == path.Base(file) && !r.tree.files[path.Join(path.Dir(caller), word)] && !r.tree.files[path.Join(".", word)]
	}
}

// launchedAt is the first word from at that is the script, run as the command
// or by a chain of launchers and their options, or -1. "--" ends a launcher's
// options; inline code runs no script.
func launchedAt(words []string, at int, isScript func(string) bool) (int, bool) {
	launched, unsure := false, false
	for ; at < len(words); at++ {
		if isScript(words[at]) {
			if unsure {
				return -1, true
			}
			return at, false
		}
		if !isLauncher(words[at]) {
			break
		}
		launched = true
		launcher := path.Base(strings.TrimLeft(words[at], "@+"))
	options:
		for at+1 < len(words) && (strings.HasPrefix(words[at+1], "-") || assignmentWord.MatchString(words[at+1])) {
			at++
			switch option := words[at]; {
			case option == "--":
				break options
			case slices.Contains(evalLaunchers, launcher) && evalOption.MatchString(option):
				return -1, false
			case strings.HasPrefix(option, "-") && !strings.Contains(option, "=") && !slices.Contains(launcherFlags, option):
				unsure = true
			}
		}
	}
	return -1, launched && slices.ContainsFunc(words[min(at, len(words)):], isScript)
}

func isLauncher(word string) bool {
	return slices.Contains(scriptLaunchers, path.Base(strings.TrimLeft(word, "@+-")))
}

// callsScript reports a word that names file, from its caller's directory or
// the root.
func callsScript(caller, word, file string) bool {
	word = strings.Trim(word, `"'`)
	return path.Base(word) == path.Base(file) &&
		(path.Join(path.Dir(caller), word) == file || path.Join(".", word) == file)
}

func (r *tsReader) callerWord(caller, word string, found bool) []pathValue {
	word = strings.Trim(word, `"'`)
	switch {
	case !found:
		r.mark("an environment variable no caller sets on the command")
		return nil
	case outsideWord.MatchString(word):
		return []pathValue{{outsideRepository, true}}
	case strings.ContainsAny(word, "$`*?"):
		r.mark("an argument a caller passes that the census cannot spell")
		return nil
	}
	return []pathValue{{path.Join(path.Dir(caller), word), true}, {path.Clean(word), true}}
}

type callerText struct {
	file, text string
}

// callerTexts are the tracked workflows, Makefiles, package.json files and
// shell scripts, read once a census.
func (r *tsReader) callerTexts() []callerText {
	if r.callers != nil {
		return r.callers
	}
	r.callers = []callerText{}
	for _, file := range sortedKeys(r.tree.files) {
		if !callerFile.MatchString(file) {
			continue
		}
		if text, err := r.load(file); err == nil {
			r.callers = append(r.callers, callerText{file, text})
		}
	}
	return r.callers
}

// scriptCallSite is a subprocess call in a script that runs file: the values of
// its command and arguments, with file at position at.
type scriptCallSite struct {
	words [][]pathValue
	at    int
}

// scriptCallSites are the spawned commands that run file as a script, as
// launchedAt reads a command line. A word of many values or none runs nothing,
// and a script word that may name another path is refused.
func (r *tsReader) scriptCallSites(file string) []scriptCallSite {
	const script = "\x00script"
	var sites []scriptCallSite
	for _, words := range r.spawnedCommands() {
		at := slices.IndexFunc(words, func(values []pathValue) bool {
			return slices.Contains(values, pathValue{file, true})
		})
		if at < 0 {
			r.unplacedSpawn(words, file)
			continue
		}
		spelled := make([]string, at+1)
		for i, word := range words[:at] {
			if len(word) == 1 {
				spelled[i] = word[0].path
			}
		}
		if len(words[at]) != 1 {
			r.mark("a spawned script word that may name another path")
			continue
		}
		spelled[at] = script
		run, unsure := launchedAt(spelled, 0, func(word string) bool { return word == script })
		if unsure {
			r.mark("a launcher option the census cannot tell from the script it runs")
		}
		if run == at {
			sites = append(sites, scriptCallSite{words, at})
		}
	}
	return sites
}

// unplacedSpawn refuses a spawned command that runs a script of file's name by
// a relative path. The census does not place that path on the subprocess's cwd.
func (r *tsReader) unplacedSpawn(words [][]pathValue, file string) {
	const script = "\x00script"
	spelled := make([]string, len(words))
	for i, word := range words {
		if len(word) == 1 && !word[0].anchored && path.Base(word[0].path) == path.Base(file) {
			spelled[i] = script
		} else if len(word) == 1 {
			spelled[i] = word[0].path
		}
	}
	if run, _ := launchedAt(spelled, 0, func(word string) bool { return word == script }); run >= 0 {
		r.mark("a spawned script run by a path relative to a directory the census does not place")
	}
}

// spawnedCommands is each command a subprocess call in the parsed scripts runs,
// worked out again only when a script joins them.
func (r *tsReader) spawnedCommands() [][][]pathValue {
	if r.spawnedFrom == len(r.files) {
		return r.spawnedWords
	}
	r.spawnedFrom, r.spawnedWords = len(r.files), nil
	for _, caller := range sortedKeys(r.files) {
		for _, call := range r.files[caller].calls {
			sink, ok := r.sinkOf(caller, call.callee)
			if !ok || sink.kind != "process" {
				continue
			}
			commands, tail, _ := r.processCommands(caller, call.at, sink.function, r.files[caller].args(call.at))
			if len(commands) == 0 {
				commands = [][][]pathValue{append([][]pathValue{r.unspelledCommand(caller, call.at)}, tail...)}
			}
			r.spawnedWords = append(r.spawnedWords, commands...)
		}
	}
	return r.spawnedWords
}

// unspelledCommand is a command the census cannot spell: node for
// process.execPath, and no value for any other.
func (r *tsReader) unspelledCommand(file string, open int) []pathValue {
	if strings.TrimSpace(r.files[file].arg(open, 0)) == "process.execPath" {
		return []pathValue{{path: "node"}}
	}
	return nil
}

// shellWords splits a command as a shell does: a quoted span stays in its word,
// and a backslash escapes the next character. An unclosed quote is an error.
func shellWords(command string) ([]string, error) {
	var words []string
	var word strings.Builder
	var quote byte
	inWord := false
	for i := 0; i < len(command); i++ {
		c := command[i]
		switch {
		case quote != 0 && c == quote:
			quote = 0
		case c == '\\' && quote != '\'' && i+1 < len(command):
			i++
			word.WriteByte(command[i])
		case quote != 0:
			word.WriteByte(c)
		case c == '"' || c == '\'':
			quote, inWord = c, true
		case c == ' ' || c == '\t':
			if inWord {
				words, inWord = append(words, word.String()), false
				word.Reset()
			}
		default:
			word.WriteByte(c)
			inWord = true
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("%q leaves a quote open", command)
	}
	if inWord {
		words = append(words, word.String())
	}
	return words, nil
}
