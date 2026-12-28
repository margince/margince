// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind budget H2

//go:build !integration

package gates

// A branch that removes a decision record citation lowers its ledger line too.
//
// The ledger is held to the tree by decisioncitations_test.go. A line above its
// file fails here when the file's count or the line differs from the merge base.
// A gap the base already has is not this branch's.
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
	for _, finding := range ledgerLinesLeftAbove(t, repoRoot, mergeBaseOrSkip(t)) {
		t.Error(finding)
	}
}

func ledgerLinesLeftAbove(t *testing.T, root, base string) []string {
	t.Helper()
	text, err := gatekit.ReadText(filepath.Join(root, decisionLedgerFromRoot))
	if err != nil {
		t.Fatal(err)
	}
	frozen, err := parseCountLedger(decisionLedger, text)
	if err != nil {
		t.Fatal(err)
	}
	above := map[string]int{}
	for path, held := range frozen {
		text, err := gatekit.ReadText(filepath.Join(root, path))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if count := decisionCitations(text); count < held {
			above[path] = count
		}
	}
	if len(above) == 0 {
		return nil
	}
	// A base with no ledger reads as one with no lines.
	ledgerThen, _ := showAtBase(t, root, base, decisionLedgerFromRoot)
	frozenThen, err := parseCountLedger(decisionLedger+" at the merge base", string(ledgerThen))
	if err != nil {
		t.Fatal(err)
	}
	var findings []string
	for _, path := range slices.Sorted(maps.Keys(above)) {
		textThen, _ := showAtBase(t, root, base, path)
		if decisionCitations(string(textThen)) == above[path] && frozenThen[path] == frozen[path] {
			continue
		}
		findings = append(findings, fmt.Sprintf("%s: %d decision record citation(s), and this branch leaves %d in %s. "+
			"Lower the ledger in the same change:\n  %s", path, above[path], frozen[path], decisionLedger, decisionUpdate))
	}
	return findings
}

func TestTheDecisionCitationLedgerBlamesOnlyTheBranchThatLeftTheGap(t *testing.T) {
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
		}, []string{"a.go: 4 decision record citation(s), and this branch leaves 6"}},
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
			if findings := ledgerLinesLeftAbove(t, root, "main"); !slices.EqualFunc(findings, planted.want, strings.Contains) {
				t.Errorf("got findings %q, want one for each of %q", findings, planted.want)
			}
		})
	}
}
