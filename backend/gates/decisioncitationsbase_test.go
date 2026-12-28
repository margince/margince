// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind budget H2

//go:build !integration

package gates

// A branch only lowers the decision record ledger, and lowers it with the citations it removes.
//
// The ledger is held to the tree by decisioncitations_test.go. Here a line fails
// when its number is above the one at the merge base, or when the base has no such
// line. A renamed file takes its line along, at its old number or less.
//
// A line above its file fails when the file's count or the line differs from the
// merge base. A gap the base already has is not this branch's.
//
// A branch that merged main can meet main's gap in a pull request into develop.
// Writing the number the message gives settles it.

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

const decisionLedgerFromRoot = "backend/" + decisionLedger

func TestTheDecisionCitationLedgerFallsWithTheBranch(t *testing.T) {
	t.Parallel()
	for _, finding := range ledgerFaultsOfTheBranch(t, repoRoot, mergeBaseOrSkip(t)) {
		t.Error(finding)
	}
}

func ledgerFaultsOfTheBranch(t *testing.T, root, base string) []string {
	t.Helper()
	text, err := gatekit.ReadText(filepath.Join(root, decisionLedgerFromRoot))
	if err != nil {
		t.Fatal(err)
	}
	frozen, err := parseCountLedger(decisionLedger, text)
	if err != nil {
		t.Fatal(err)
	}
	ledgerThen, held := showAtBase(t, root, base, decisionLedgerFromRoot)
	frozenThen, err := parseCountLedger(decisionLedger+" at the merge base", string(ledgerThen))
	if err != nil {
		t.Fatal(err)
	}
	var findings []string
	for _, path := range slices.Sorted(maps.Keys(frozen)) {
		count, exists := citationsOnDisk(t, root, path)
		if !exists || count >= frozen[path] {
			continue
		}
		textThen, _ := showAtBase(t, root, base, path)
		if decisionCitations(string(textThen)) == count && frozenThen[path] == frozen[path] {
			continue
		}
		findings = append(findings, fmt.Sprintf("%s: %d decision record citation(s), and this branch leaves %d in %s. "+
			"Lower the ledger in the same change:\n  %s", path, count, frozen[path], decisionLedger, decisionUpdate))
	}
	if !held {
		return findings
	}
	return append(findings, ledgerLinesThatRose(frozenThen, frozen, func(path string) bool {
		_, exists := citationsOnDisk(t, root, path)
		return exists
	})...)
}

func citationsOnDisk(t *testing.T, root, path string) (count int, exists bool) {
	t.Helper()
	text, err := gatekit.ReadText(filepath.Join(root, path))
	if errors.Is(err, fs.ErrNotExist) {
		return 0, false
	}
	if err != nil {
		t.Fatal(err)
	}
	return decisionCitations(text), true
}

func ledgerLinesThatRose(then, now map[string]int, exists func(string) bool) []string {
	var findings, added, gone []string
	for _, path := range slices.Sorted(maps.Keys(now)) {
		was, listed := then[path]
		switch {
		case !listed:
			added = append(added, path)
		case now[path] > was:
			findings = append(findings, fmt.Sprintf("%s: this branch raises its line in %s from %d to %d, and a number "+
				"there only falls. %s", path, decisionLedger, was, now[path], decisionAdvice))
		}
	}
	for _, path := range slices.Sorted(maps.Keys(then)) {
		if _, listed := now[path]; !listed && !exists(path) {
			gone = append(gone, path)
		}
	}
	// Largest first on both sides, so the most new lines find a renamed file that covers them.
	slices.SortStableFunc(added, func(a, b string) int { return now[b] - now[a] })
	slices.SortStableFunc(gone, func(a, b string) int { return then[b] - then[a] })
	for _, path := range added {
		if len(gone) > 0 && now[path] <= then[gone[0]] {
			gone = gone[1:]
			continue
		}
		findings = append(findings, fmt.Sprintf("%s: this branch adds a line for %d to %s, which takes a new line only for "+
			"a renamed file, at its old number or less. %s", path, now[path], decisionLedger, decisionAdvice))
	}
	return findings
}

func TestTheDecisionCitationLedgerBlamesOnlyTheBranchAtFault(t *testing.T) {
	t.Parallel()
	const four = "cites ADR-0001\n\n\ncites ADR-0002\n\n\ncites ADR-0003\n\n\ncites ADR-0004\n"
	without := func(record string) string { return strings.Replace(four, "cites "+record, "states the rule", 1) }
	for _, planted := range []struct {
		name string
		// atBase is the ledger on main, empty when main has none.
		atBase string
		branch func(run func(...string), write func(rel, body string))
		want   []string
	}{
		{"a count lowered and its line left", "a.go 4\n", func(_ func(...string), write func(rel, body string)) {
			write("a.go", without("ADR-0001"))
		}, []string{"a.go: 3 decision record citation(s), and this branch leaves 4"}},
		{"the last citations removed and the line left", "a.go 4\n", func(_ func(...string), write func(rel, body string)) {
			write("a.go", "clean\n")
		}, []string{"a.go: 0 decision record citation(s), and this branch leaves 4"}},
		{"a count lowered with its line", "a.go 4\n", func(_ func(...string), write func(rel, body string)) {
			write("a.go", without("ADR-0001"))
			write(decisionLedgerFromRoot, "a.go 3\n")
		}, nil},
		{"two equal reductions, merged, seen from main", "a.go 4\n", func(run func(...string), write func(rel, body string)) {
			for branch, record := range map[string]string{"first": "ADR-0001", "second": "ADR-0004"} {
				run("switch", "-qc", branch, "main")
				write("a.go", without(record))
				write(decisionLedgerFromRoot, "a.go 3\n")
				run("commit", "-qam", branch)
			}
			run("switch", "-q", "main")
			run("merge", "-q", "--no-ff", "-m", "merge", "first")
			run("merge", "-q", "--no-ff", "-m", "merge", "second")
		}, nil},
		{"a gap the base already has", "a.go 5\n", func(_ func(...string), write func(rel, body string)) {
			write("b.go", "clean\n")
		}, nil},
		{"a line raised by hand", "a.go 4\n", func(_ func(...string), write func(rel, body string)) {
			write(decisionLedgerFromRoot, "a.go 6\n")
		}, []string{
			"a.go: 4 decision record citation(s), and this branch leaves 6",
			"a.go: this branch raises its line in " + decisionLedger + " from 4 to 6",
		}},
		{"a count raised with its line", "a.go 4\n", func(_ func(...string), write func(rel, body string)) {
			write("a.go", four+"cites ADR-0005\n")
			write(decisionLedgerFromRoot, "a.go 5\n")
		}, []string{"a.go: this branch raises its line in " + decisionLedger + " from 4 to 5"}},
		{"a new file with a new line", "a.go 4\n", func(_ func(...string), write func(rel, body string)) {
			write("b.go", "cites ADR-0001\n")
			write(decisionLedgerFromRoot, "a.go 4\nb.go 1\n")
		}, []string{"b.go: this branch adds a line for 1 to"}},
		{"a line removed while its file stays, and a new line", "a.go 4\n", func(_ func(...string), write func(rel, body string)) {
			write("a.go", "clean\n")
			write("b.go", four)
			write(decisionLedgerFromRoot, "b.go 4\n")
		}, []string{"b.go: this branch adds a line for 4 to"}},
		{"a file renamed at its number", "a.go 4\n", func(run func(...string), write func(rel, body string)) {
			run("mv", "a.go", "b.go")
			write(decisionLedgerFromRoot, "b.go 4\n")
		}, nil},
		{"a file renamed and raised", "a.go 4\n", func(run func(...string), write func(rel, body string)) {
			run("mv", "a.go", "b.go")
			write("b.go", four+"cites ADR-0005\n")
			write(decisionLedgerFromRoot, "b.go 5\n")
		}, []string{"b.go: this branch adds a line for 5 to"}},
		{"one renamed file and two new lines", "a.go 4\n", func(run func(...string), write func(rel, body string)) {
			run("mv", "a.go", "b.go")
			write("c.go", "cites ADR-0001\n")
			write(decisionLedgerFromRoot, "b.go 4\nc.go 1\n")
		}, []string{"c.go: this branch adds a line for 1 to"}},
		{"a new ledger that matches the tree", "", func(_ func(...string), write func(rel, body string)) {
			write(decisionLedgerFromRoot, "a.go 4\n")
		}, nil},
		{"a new ledger above the tree", "", func(_ func(...string), write func(rel, body string)) {
			write(decisionLedgerFromRoot, "a.go 5\n")
		}, []string{"a.go: 4 decision record citation(s), and this branch leaves 5"}},
	} {
		t.Run(planted.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			run, write := gitFixture(t, root)
			run("init", "-q", "-b", "main")
			run("config", "user.name", "Fixture")
			run("config", "user.email", "fixture@example.test")
			write("a.go", four)
			if planted.atBase != "" {
				write(decisionLedgerFromRoot, planted.atBase)
			}
			run("add", "-A")
			run("commit", "-qm", "base")
			planted.branch(run, write)
			if findings := ledgerFaultsOfTheBranch(t, root, "main"); !slices.EqualFunc(findings, planted.want, strings.Contains) {
				t.Errorf("got findings %q, want one for each of %q", findings, planted.want)
			}
		})
	}
}
