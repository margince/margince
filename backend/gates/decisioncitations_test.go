// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind budget H2

package gates

// The public contract cites no decision record, and the rest of the tree cites fewer over time.
//
// A record's number sends the reader to a file that is not in this repository.
// The contract and what is generated from it for clients hold none. Every other
// file holds at most the count in its ledger line, and a file with no line holds none.
// Shipped migrations can never be edited, so their lines stay as they are.
//
// What this cannot see:
//   - a number split from its prefix by a line break;
//   - a record named by its title, or by a section sign alone;
//   - a citation swapped for a different one in the same file.

import (
	"flag"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

var updateDecisionCitations = flag.Bool("update-decision-citations", false,
	"lower the counts in gates/testdata/decisioncitations.txt to the tree's; it never adds a line or raises a count")

const (
	decisionLedger = "gates/testdata/decisioncitations.txt"
	// Near 85% of the checkout, so a listing that stops early fails and never lowers the ledger.
	decisionCensusFloor = 20000
	decisionAdvice      = "State the rule itself; the record is not in this tree."
	decisionUpdate      = "go test ./gates -run TheDecisionCitationPopulation -update-decision-citations"
)

var (
	// The leading-zero tail counts each number of a list such as `ADR-0067/0068`.
	decisionCitation = regexp.MustCompile(`(?:\b(?:ADR|Adr|adr)s?[-_ ]?|[a-z]ADR)\d{2,}(?:(?:/|, | and )0\d{3}\b)*`)
	decisionNumber   = regexp.MustCompile(`\d{2,}`)
)

// contractSurface is what a client of the API reads: the sources and what is
// generated from them. An entry that ends in a slash is a folder.
var contractSurface = []string{
	"backend/api/",
	"backend/internal/compose/agentbundle/",
	"backend/internal/contracts/",
	"backend/pkg/extension/crm/crm_gen.go",
	"docs/reference/mcp-info.json",
	"docs/reference/webhook-events.md",
	"frontend/src/api/public-events.ts",
	"frontend/src/api/schema.d.ts",
}

// decisionExamples quote the spelling to state the rule about it.
var decisionExamples = map[string]string{
	"AGENTS.md": "the rulebook shows what a label looks like",
	"docs/principles/nothing-here-is-private.md": "the principle page shows what a label looks like",
	"docs/reference/docs-prose-style.md":         "the writing rules show what a label looks like",
	"backend/gates/decisioncitations_test.go":    "this gate plants the spellings it counts",
}

func TestTheDecisionCitationPopulationOnlyFalls(t *testing.T) {
	t.Parallel()

	census, err := decisionCitationCensus(sourceFilesEndingIn(t, ""), repoRoot, decisionCensusFloor)
	if err != nil {
		t.Fatal(err)
	}
	ledger, err := gatekit.ReadText(decisionLedger)
	if err != nil {
		t.Fatal(err)
	}
	frozen, err := parseCountLedger(decisionLedger, ledger)
	if err != nil {
		t.Fatal(err)
	}
	if *updateDecisionCitations {
		ledger, frozen = lowerCountLedger(ledger, frozen, census)
		if err := os.WriteFile(decisionLedger, []byte(ledger), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, finding := range decisionCitationFindings(frozen, census, contractSurface, decisionExamples) {
		t.Error(finding)
	}
}

// decisionCitationCensus counts the citations in each file, by its path from
// root. A file that holds none is in the answer with a zero.
func decisionCitationCensus(files []string, root string, floor int) (map[string]int, error) {
	census := map[string]int{}
	for _, file := range files {
		text, err := gatekit.ReadText(file)
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(root, file)
		if err != nil {
			return nil, err
		}
		census[filepath.ToSlash(rel)] = decisionCitations(text)
	}
	if len(census) < floor {
		return nil, fmt.Errorf("read %d files, under the floor of %d: the census has gone short. "+
			"Lower decisionCensusFloor only when that much of the tree is gone", len(census), floor)
	}
	return census, nil
}

func decisionCitations(text string) int {
	// Nearly every file names none of the three, and a substring test costs far less than the pattern.
	if !strings.Contains(text, "ADR") && !strings.Contains(text, "adr") && !strings.Contains(text, "Adr") {
		return 0
	}
	found := 0
	for _, citation := range decisionCitation.FindAllString(text, -1) {
		found += len(decisionNumber.FindAllString(citation, -1))
	}
	return found
}

// decisionCitationFindings names each way the tree, its ledger and the two
// lists of paths disagree.
func decisionCitationFindings(frozen, census map[string]int, contract []string, examples map[string]string) []string {
	var findings []string
	for _, path := range slices.Sorted(maps.Keys(census)) {
		count, was := census[path], frozen[path]
		switch {
		case count == 0 || examples[path] != "":
		case inContract(path, contract):
			findings = append(findings, fmt.Sprintf("%s: %d decision record citation(s) in the public contract, "+
				"which holds none. %s", path, count, decisionAdvice))
		case was == 0:
			findings = append(findings, fmt.Sprintf("%s: %d decision record citation(s) in a file that had none. %s "+
				"A renamed file keeps its count: change the path on its line in %s.", path, count, decisionAdvice, decisionLedger))
		case count > was:
			findings = append(findings, fmt.Sprintf("%s: %d decision record citation(s), up from the frozen %d. %s",
				path, count, was, decisionAdvice))
		case count < was:
			findings = append(findings, fmt.Sprintf("%s: %d decision record citation(s), down from the frozen %d. "+
				"Lower the ledger so the file cannot grow back:\n  %s", path, count, was, decisionUpdate))
		}
	}
	for _, path := range slices.Sorted(maps.Keys(frozen)) {
		if census[path] == 0 || examples[path] != "" {
			findings = append(findings, fmt.Sprintf("%s: the line for %s covers no citation, so a new one could hide "+
				"behind it. Remove the line:\n  %s", decisionLedger, path, decisionUpdate))
		}
	}
	for _, path := range slices.Sorted(maps.Keys(examples)) {
		if census[path] == 0 {
			findings = append(findings, fmt.Sprintf("%s is in decisionExamples and quotes no citation. Remove it there", path))
		}
	}
	for _, entry := range contract {
		if !slices.ContainsFunc(slices.Collect(maps.Keys(census)), func(path string) bool {
			return inContract(path, []string{entry})
		}) {
			findings = append(findings, fmt.Sprintf("contractSurface names %s, and the census read no such file. "+
				"Name where it went", entry))
		}
	}
	return findings
}

func inContract(path string, contract []string) bool {
	return slices.ContainsFunc(contract, func(entry string) bool {
		return path == entry || strings.HasSuffix(entry, "/") && strings.HasPrefix(path, entry)
	})
}

// parseCountLedger reads `<path> <count>` lines. It refuses a line it cannot
// read and a path listed twice, because either one hides what a file may hold.
func parseCountLedger(name, text string) (map[string]int, error) {
	frozen := map[string]int{}
	line := 0
	for entry := range strings.Lines(text) {
		line++
		entry = strings.TrimSpace(entry)
		if entry == "" || strings.HasPrefix(entry, "#") {
			continue
		}
		path, number, _ := strings.Cut(entry, " ")
		count, err := strconv.Atoi(number)
		if err != nil || count <= 0 {
			return nil, fmt.Errorf("%s:%d: %q is not `<path> <count>` with a positive count", name, line, entry)
		}
		if frozen[path] != 0 {
			return nil, fmt.Errorf("%s:%d: %s is listed twice. Keep one line for each file", name, line, path)
		}
		frozen[path] = count
	}
	return frozen, nil
}

// lowerCountLedger brings each line down to the census and drops a line that
// reaches zero. It leaves a count that rose, so a new citation still fails.
func lowerCountLedger(text string, frozen, census map[string]int) (string, map[string]int) {
	lowered := map[string]int{}
	var kept strings.Builder
	for entry := range strings.Lines(text) {
		path, _, _ := strings.Cut(strings.TrimSpace(entry), " ")
		was, listed := frozen[path]
		if !listed {
			kept.WriteString(entry)
			continue
		}
		if count := min(was, census[path]); count > 0 {
			lowered[path] = count
			fmt.Fprintf(&kept, "%s %d\n", path, count)
		}
	}
	return kept.String(), lowered
}

func TestTheDecisionCitationCensusCountsEverySpelling(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]int{
		"held by ADR-0054.":                        1,
		"ADR 0054, ADR0054 and ADR-54":             3,
		"adr-0054 and Adr_0054":                    2,
		"func TestADR0054Holds(t *testing.T) {":    1,
		"the ADR-0067/0068 unit rule":              2,
		"ADRs 0054, 0055 and 0056":                 3,
		"ADR-0085 §7 in 2026, and ADR-0085 again":  2,
		"an ADR with no number, QUADR-0054, ADR-x": 0,
	} {
		if got := decisionCitations(text); got != want {
			t.Errorf("%q: counted %d citation(s), want %d", text, got, want)
		}
	}
}

// Every kind of file is read, a new migration included.
func TestTheDecisionCitationCensusReadsEveryFileAndRefusesAShortTree(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	want := map[string]int{
		"clean.go": 0,
		"backend/migrations/core/1999999999_new.up.sql": 1,
		"Makefile":      1,
		"page.md":       1,
		"ci.yml":        1,
		"screen.tsx":    1,
		"scripts/go.sh": 1,
	}
	var files []string
	for path, count := range want {
		file := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(strings.Repeat("see ADR-0054\n", count)), 0o600); err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
	}
	census, err := decisionCitationCensus(files, root, len(files))
	if err != nil || !maps.Equal(census, want) {
		t.Errorf("counted %v (%v), want %v", census, err, want)
	}
	if _, err := decisionCitationCensus(files, root, len(files)+1); err == nil {
		t.Error("a census one file under its floor was accepted")
	}
}

func TestTheDecisionCitationLedgerAnswersEveryPlantedShape(t *testing.T) {
	t.Parallel()
	contract := []string{"api/", "client.ts"}
	examples := map[string]string{"RULES.md": "quotes the spelling"}
	for _, planted := range []struct {
		name           string
		frozen, census map[string]int
		want           []string
	}{
		{"a file at its count", map[string]int{"a.go": 2}, map[string]int{"a.go": 2, "b.go": 0}, nil},
		{"a new citation", nil, map[string]int{"a.go": 1}, []string{"State the rule itself; the record is not in this tree"}},
		{"a count that rose", map[string]int{"a.go": 2}, map[string]int{"a.go": 3}, []string{"up from the frozen 2. State the rule itself"}},
		{"a count that fell", map[string]int{"a.go": 5}, map[string]int{"a.go": 2}, []string{"down from the frozen 5"}},
		{"a file down to zero", map[string]int{"a.go": 1}, map[string]int{"a.go": 0}, []string{"the line for a.go covers no citation"}},
		{"a deleted file", map[string]int{"a.go": 1}, nil, []string{"the line for a.go covers no citation"}},
		{"a new migration", nil, map[string]int{"migrations/core/1999999999_new.up.sql": 1}, []string{"in a file that had none"}},
		{"a contract source", nil, map[string]int{"api/crm.yaml": 1}, []string{"in the public contract, which holds none. State the rule itself"}},
		{"a contract file with a ledger line", map[string]int{"client.ts": 1}, map[string]int{"client.ts": 1}, []string{"in the public contract"}},
		{"an example that quotes nothing", nil, map[string]int{"RULES.md": 0}, []string{"RULES.md is in decisionExamples"}},
		{"an example with a ledger line", map[string]int{"RULES.md": 1}, nil, []string{"the line for RULES.md covers no citation"}},
	} {
		census := map[string]int{"api/clean.yaml": 0, "client.ts": 0, "RULES.md": 1}
		maps.Copy(census, planted.census)
		findings := decisionCitationFindings(planted.frozen, census, contract, examples)
		if !slices.EqualFunc(findings, planted.want, strings.Contains) {
			t.Errorf("%s: got findings %q, want one for each of %q", planted.name, findings, planted.want)
		}
	}
	moved := decisionCitationFindings(nil, map[string]int{"client.ts": 0}, contract, nil)
	if want := []string{"contractSurface names api/"}; !slices.EqualFunc(moved, want, strings.Contains) {
		t.Errorf("a contract folder the census did not read: got findings %q, want one for each of %q", moved, want)
	}
}

func TestTheCountLedgerIsLoweredAndNeverRaised(t *testing.T) {
	t.Parallel()
	const before = "# header\n\nfell.go 5\ngone.go 1\nrose.go 2\nsame.go 3\n"
	frozen, err := parseCountLedger("ledger", before)
	if err != nil {
		t.Fatal(err)
	}
	census := map[string]int{"fell.go": 2, "rose.go": 4, "same.go": 3, "new.go": 1}
	after, lowered := lowerCountLedger(before, frozen, census)
	if want := "# header\n\nfell.go 2\nrose.go 2\nsame.go 3\n"; after != want {
		t.Errorf("the lowered ledger is %q, want %q", after, want)
	}
	if want := map[string]int{"fell.go": 2, "rose.go": 2, "same.go": 3}; !maps.Equal(lowered, want) {
		t.Errorf("the lowered counts are %v, want %v", lowered, want)
	}
	for _, malformed := range []string{"a.go", "a.go x", "a.go 0", "a.go 1 2", "a.go 1\na.go 2"} {
		if _, err := parseCountLedger("ledger", malformed); err == nil {
			t.Errorf("the ledger %q was accepted", malformed)
		}
	}
}
