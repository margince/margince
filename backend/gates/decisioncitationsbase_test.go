// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind budget H2

//go:build !integration

package gates

// The total of the decision record ledger only falls, and a line falls with its file.
//
// The ledger is held to the tree by decisioncitations_test.go. Here a branch fails
// when the ledger's total is above the one at the merge base. Citations may move
// between files at the same total, as in a rename or a split.
//
// A line above its file fails when the file's count or the line differs from the
// merge base. A gap the base already has is not this branch's.
//
// A branch that merged main can meet main's gap in a pull request into develop.
// Writing the number the message gives settles it.

import (
	"fmt"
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
	census := checkoutDecisionCitations(t)
	for _, finding := range ledgerFaultsSince(t, repoRoot, mergeBaseOrSkip(t), census) {
		t.Error(finding)
	}
}

func ledgerFaultsSince(t *testing.T, root, base string, census map[string]int) []string {
	t.Helper()
	text, err := gatekit.ReadText(filepath.Join(root, decisionLedgerFromRoot))
	if err != nil {
		t.Fatal(err)
	}
	now, err := parseCountLedger(decisionLedger, text)
	if err != nil {
		t.Fatal(err)
	}
	var then map[string]int
	if ledgerThen, held := showAtBase(t, root, base, decisionLedgerFromRoot); held {
		if then, err = parseCountLedger(decisionLedger+" at the merge base", string(ledgerThen)); err != nil {
			t.Fatal(err)
		}
	}
	return branchLedgerFaults(now, then, census, func(path string) int {
		textThen, _ := showAtBase(t, root, base, path)
		return decisionCitations(string(textThen))
	})
}

// A nil ledger then is a merge base with no ledger, which sets no total.
func branchLedgerFaults(now, then, census map[string]int, countThen func(path string) int) []string {
	var findings, raised []string
	totalNow, totalThen := 0, 0
	for _, held := range then {
		totalThen += held
	}
	for _, path := range slices.Sorted(maps.Keys(now)) {
		held := now[path]
		totalNow += held
		if held > then[path] {
			raised = append(raised, fmt.Sprintf("  %s: %d to %d", path, then[path], held))
		}
		count, exists := census[path]
		if !exists || count >= held || count == countThen(path) && held == then[path] {
			continue
		}
		findings = append(findings, fmt.Sprintf("%s: %d decision record citation(s), and this branch leaves %d in %s. "+
			"Lower the ledger in the same change:\n  %s", path, count, held, decisionLedger, decisionUpdate))
	}
	if then != nil && totalNow > totalThen {
		findings = append(findings, fmt.Sprintf("this branch raises the total of %s from %d to %d, and the total only falls:\n%s\n%s "+
			"After a revert, keep the lower number and state the rule in the restored text.",
			decisionLedger, totalThen, totalNow, strings.Join(raised, "\n"), decisionAdvice))
	}
	return findings
}

func TestTheDecisionCitationLedgerBlamesOnlyTheBranchAtFault(t *testing.T) {
	t.Parallel()
	type counts = map[string]int
	base := counts{"a.go": 4, "gap.go": 1}
	for _, planted := range []struct {
		name              string
		then, now, census counts
		want              []string
	}{
		{"a branch that changes neither", counts{"a.go": 4}, counts{"a.go": 4}, counts{"a.go": 4}, nil},
		{"a count lowered and its line left", counts{"a.go": 4}, counts{"a.go": 4}, counts{"a.go": 3}, []string{"a.go: 3 decision record citation(s), and this branch leaves 4"}},
		{"the last citations removed and the line left", counts{"a.go": 4}, counts{"a.go": 4}, counts{"a.go": 0}, []string{"a.go: 0 decision record citation(s), and this branch leaves 4"}},
		{"a count lowered with its line", counts{"a.go": 4}, counts{"a.go": 3}, counts{"a.go": 3}, nil},
		{"a gap the base already has", counts{"gap.go": 2}, counts{"gap.go": 2}, counts{"gap.go": 1}, nil},
		{"a line raised above its file", counts{"a.go": 4}, counts{"a.go": 6}, counts{"a.go": 4}, []string{"a.go: 4 decision record citation(s), and this branch leaves 6", "from 4 to 6, and the total only falls:\n  a.go: 4 to 6\n"}},
		{"a count raised with its line", counts{"a.go": 4}, counts{"a.go": 5}, counts{"a.go": 5}, []string{"  a.go: 4 to 5\n" + decisionAdvice + " After a revert, keep the lower number"}},
		{"a new file with a new line", counts{"a.go": 4}, counts{"a.go": 4, "b.go": 1}, counts{"a.go": 4, "b.go": 1}, []string{"from 4 to 5, and the total only falls:\n  b.go: 0 to 1\n"}},
		{"a renamed file", counts{"a.go": 4}, counts{"b.go": 4}, counts{"b.go": 4}, nil},
		{"a file split in two", counts{"a.go": 4}, counts{"b.go": 2, "c.go": 2}, counts{"b.go": 2, "c.go": 2}, nil},
		{"a split that adds one", counts{"a.go": 4}, counts{"b.go": 2, "c.go": 3}, counts{"b.go": 2, "c.go": 3}, []string{"from 4 to 5, and the total only falls:\n  b.go: 0 to 2\n  c.go: 0 to 3\n"}},
		{"a new line paid by a lower one", counts{"a.go": 4}, counts{"a.go": 3, "b.go": 1}, counts{"a.go": 3, "b.go": 1}, nil},
		{"a new ledger that matches the tree", nil, counts{"a.go": 4}, counts{"a.go": 4}, nil},
		{"a new ledger above the tree", nil, counts{"a.go": 5}, counts{"a.go": 4}, []string{"a.go: 4 decision record citation(s), and this branch leaves 5"}},
	} {
		findings := branchLedgerFaults(planted.now, planted.then, planted.census, func(path string) int { return base[path] })
		if !slices.EqualFunc(findings, planted.want, strings.Contains) {
			t.Errorf("%s: got findings %q, want one for each of %q", planted.name, findings, planted.want)
		}
	}
}

func TestTheDecisionCitationGapTwoEqualReductionsMergeToIsNotMainsFault(t *testing.T) {
	t.Parallel()
	const four = "cites ADR-0001\n\n\ncites ADR-0002\n\n\ncites ADR-0003\n\n\ncites ADR-0004\n"
	root := t.TempDir()
	run, write := gitFixture(t, root)
	run("init", "-q", "-b", "main")
	run("config", "user.name", "Fixture")
	run("config", "user.email", "fixture@example.test")
	write("a.go", four)
	write(decisionLedgerFromRoot, "a.go 4\n")
	run("add", "-A")
	run("commit", "-qm", "base")
	for _, record := range []string{"ADR-0001", "ADR-0004"} {
		run("switch", "-qc", record, "main")
		write("a.go", strings.Replace(four, "cites "+record, "states the rule", 1))
		write(decisionLedgerFromRoot, "a.go 3\n")
		run("commit", "-qam", record)
	}
	run("merge", "-q", "-m", "merge", "ADR-0001")
	if findings := ledgerFaultsSince(t, root, "HEAD", map[string]int{"a.go": 2}); len(findings) != 0 {
		t.Errorf("the merged gap was blamed on the commit that holds it: %q", findings)
	}
	want := []string{"a.go: 2 decision record citation(s), and this branch leaves 3"}
	if findings := ledgerFaultsSince(t, root, "main", map[string]int{"a.go": 2}); !slices.EqualFunc(findings, want, strings.Contains) {
		t.Errorf("the same gap against the commit before both: got findings %q, want one for each of %q", findings, want)
	}
}
